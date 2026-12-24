package linkshare

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"filippo.io/cpace"

	"TropicalPeer/internal/pairing"
	"TropicalPeer/internal/rendezvous"
)

// A short code for a link, like 7-orchid-tiger, for someone who can't scan
// or click it: they type it on the server's page, which gets the link from
// us and opens it as usual. The number lets the server bring the page to us.
// The words are the secret, and never reach the server: the page and we run
// a PAKE (CPace) over them, the page proves it got the same key, and only
// then do we send the link's ID and secret, encrypted with that key.
//
// The words are far easier to guess than a link (62,500 combinations), so a
// code exists only once the owner asks for one, for codeTTL, and it ends
// after maxWrongCodes wrong tries. A page (or a server in the middle) learns
// whether a guess was right only from our reply, so every try is counted.

const maxWrongCodes = 3

// codeTTL is how long a code works (a variable for tests).
var codeTTL = 10 * time.Minute

// ErrNoCodes: the server is too old to give links codes.
var ErrNoCodes = errors.New("this rendezvous server doesn't support link codes; it needs an update")

// CodeEnd says why a code stopped working without the owner ending it.
type CodeEnd string

const (
	CodeExpired    CodeEnd = "expired"
	CodeWrongTries CodeEnd = "tries"
	CodeLostServer CodeEnd = "server"
)

type code struct {
	number  string
	text    string // the whole code, also the PAKE's password
	expires time.Time
	timer   *time.Timer
	wrong   int
	pages   map[string]*codePage // by session
}

// codePage is a page that asked for the code's number and hasn't answered yet.
type codePage struct {
	pake *cpace.State
	at   time.Time
}

type codeReq struct {
	id  string
	got chan *code // nil: the server has no number free
}

// codeMsg is what the page and we exchange through the server for a code.
// We send Pake; the page answers with its own and the proof it got the key;
// we send Box, the sealed codeLink.
type codeMsg struct {
	Pake  []byte `json:"pake,omitempty"`
	Proof []byte `json:"proof,omitempty"`
	Box   []byte `json:"box,omitempty"`
}

type codeLink struct {
	Link   string `json:"link"`
	Secret string `json:"secret"`
}

// CodesAvailable reports whether the server can give this link a code.
func (s *Share) CodesAvailable() bool { return s.currentHost().Codes }

// NewCode makes a code for the link, in place of any it has.
func (s *Share) NewCode(ctx context.Context) (text string, expires time.Time, err error) {
	host := s.currentHost()
	if !host.Codes {
		return "", time.Time{}, ErrNoCodes
	}
	s.dropCode(host, nil)
	b := make([]byte, 8)
	rand.Read(b)
	req := &codeReq{id: hex.EncodeToString(b), got: make(chan *code, 1)}
	s.mu.Lock()
	s.codeReq = req
	s.mu.Unlock()
	if err := host.RequestCode(req.id); err != nil {
		return "", time.Time{}, errors.New("lost the connection to the rendezvous server")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case c := <-req.got:
		if c == nil {
			return "", time.Time{}, errors.New("server busy, try again")
		}
		return c.text, c.expires, nil
	case <-s.ctx.Done():
		return "", time.Time{}, errors.New("the link was stopped")
	case <-ctx.Done():
		s.mu.Lock()
		if s.codeReq == req {
			s.codeReq = nil
		}
		s.mu.Unlock()
		return "", time.Time{}, errors.New("the rendezvous server didn't answer")
	}
}

// Code is the link's code that works now, "" when it has none.
func (s *Share) Code() (text string, expires time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == nil {
		return "", time.Time{}
	}
	return s.code.text, s.code.expires
}

// StopCode ends the link's code; the link itself carries on.
func (s *Share) StopCode() { s.dropCode(s.currentHost(), nil) }

// gotNumber completes the code NewCode is waiting for.
func (s *Share) gotNumber(req, number string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.codeReq
	if r == nil || r.id != req {
		return // nobody is waiting any more; the number lapses by itself
	}
	s.codeReq = nil
	if number == "" {
		r.got <- nil
		return
	}
	text, err := pairing.FormatCode(number)
	if err != nil {
		r.got <- nil
		return
	}
	c := &code{number: number, text: text, expires: time.Now().Add(codeTTL), pages: map[string]*codePage{}}
	c.timer = time.AfterFunc(codeTTL, func() { s.endCode(CodeExpired, c) })
	s.code = c
	r.got <- c
}

// dropCode ends the code (only if it is still c, when given) and reports
// whether there was one.
func (s *Share) dropCode(host *rendezvous.LinkHost, c *code) bool {
	s.mu.Lock()
	old := s.code
	if old == nil || (c != nil && old != c) {
		s.mu.Unlock()
		return false
	}
	s.code = nil
	old.timer.Stop()
	s.mu.Unlock()
	host.EndCode()
	for session := range old.pages {
		host.Drop(session, "codeGone")
	}
	return true
}

// endCode is dropCode for a code that ends by itself: the owner is told.
func (s *Share) endCode(why CodeEnd, c *code) {
	if s.dropCode(s.currentHost(), c) && s.ctx.Err() == nil && s.opts.OnCodeEnd != nil {
		s.opts.OnCodeEnd(why)
	}
}

func codeContext(number string) *cpace.ContextInfo {
	return cpace.NewContextInfo("tropicalpeer-link-owner", "tropicalpeer-link-page", []byte("tropicalpeer-link-code/1 "+number))
}

// codeKnock starts the PAKE with a page that asked for the code's number.
func (s *Share) codeKnock(host *rendezvous.LinkHost, session, number string) {
	s.mu.Lock()
	c := s.code
	if c == nil || c.number != number {
		s.mu.Unlock()
		host.Drop(session, "codeGone")
		return
	}
	msg, state, err := cpace.Start(c.text, codeContext(number))
	if err == nil {
		c.pages[session] = &codePage{pake: state, at: time.Now()}
	}
	s.mu.Unlock()
	if err != nil {
		host.Drop(session, "codeGone")
		return
	}
	host.Signal(session, codeMsg{Pake: msg})
}

// codeAnswer handles a page's answer to codeKnock: the link if it has the
// code, one wrong try if not. False when session isn't a code's page.
func (s *Share) codeAnswer(host *rendezvous.LinkHost, session string, data json.RawMessage) bool {
	s.mu.Lock()
	c := s.code
	var p *codePage
	if c != nil {
		p = c.pages[session]
	}
	if p == nil {
		s.mu.Unlock()
		return false
	}
	delete(c.pages, session) // one try each
	key := p.check(data)
	if key == nil {
		c.wrong++
	}
	spent := c.wrong >= maxWrongCodes
	s.mu.Unlock()
	if key == nil {
		s.opts.Log("link: a page with a wrong code was turned away")
		host.Drop(session, "codeWrong")
		if spent {
			s.endCode(CodeWrongTries, c)
		}
		return true
	}
	box, err := sealLink(key, codeLink{Link: s.ID, Secret: base64.RawURLEncoding.EncodeToString(s.secret)})
	if err != nil {
		host.Drop(session, "codeGone")
		return true
	}
	host.Signal(session, codeMsg{Box: box})
	host.Drop(session, "") // it opens the link now, on a new connection
	return true
}

// check returns the PAKE's key if the page proved it has the same one.
func (p *codePage) check(data json.RawMessage) []byte {
	var m codeMsg
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	key, err := p.pake.Finish(m.Pake)
	if err != nil {
		return nil
	}
	want, err := codeKey(key, "page proof")
	if err != nil || !hmac.Equal(m.Proof, want) {
		return nil
	}
	return key
}

// codeKey derives a one-purpose key from the PAKE's.
func codeKey(pakeKey []byte, purpose string) ([]byte, error) {
	return hkdf.Key(sha256.New, pakeKey, nil, "tropicalpeer link code "+purpose, 32)
}

func sealLink(pakeKey []byte, l codeLink) ([]byte, error) {
	k, err := codeKey(pakeKey, "link")
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	// The key encrypts exactly one message, so a zero nonce is safe.
	return aead.Seal(nil, make([]byte, aead.NonceSize()), plain, nil), nil
}
