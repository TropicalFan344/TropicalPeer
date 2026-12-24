// Package linkshare shares files by link: a browser that opens the link
// downloads them straight from this device over a WebRTC DataChannel. The
// rendezvous server relays signaling (and, if needed, DTLS ciphertext
// through TURN). Each link has its own Ed25519 key, and its ID is a hash of
// the public key. The URL fragment holds a secret the server never sees:
//
//  1. Over the server, the browser first proves it has the secret ("hello").
//     Only then do we admit it: the server hands out STUN/TURN servers and
//     we start WebRTC, so someone who only knows the link ID learns nothing,
//     not even this device's addresses.
//  2. On the DataChannel the browser proves the secret again, and we sign
//     with the link's key; both are bound to the DTLS fingerprints. People
//     who had the link know the secret but not the key, so none of them can
//     pose as the sender, and a server in the middle fails both checks.
package linkshare

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"

	"TropicalPeer/internal/pairing"
	"TropicalPeer/internal/portmap"
	"TropicalPeer/internal/rendezvous"
	"TropicalPeer/internal/transfer"
)

const (
	chunkSize      = 64 * 1024 // Safari's limit on one message is the tightest
	highWater      = 4 << 20
	lowWater       = 1 << 20
	connectTimeout = 45 * time.Second
	authContext    = "tropicalpeer-link-v2"
)

// authTimeout is how long a page has to prove it has the link's secret
// (a variable for tests).
var authTimeout = 30 * time.Second

// Limit says how many people may download from a link.
type Limit string

const (
	FirstOnly Limit = "one"
	Unlimited Limit = "unlimited"
)

// Status of one visitor.
type Status string

const (
	Connecting Status = "connecting"
	Waiting    Status = "waiting" // connected; the person hasn't pressed Download yet
	Sending    Status = "sending"
	Done       Status = "done"
	Cancelled  Status = "cancelled"
	Failed     Status = "failed"
	Refused    Status = "refused" // came after the first person on a FirstOnly link
	// Interrupted: the connection dropped mid-download, and the page is
	// expected back for the rest (see resume.go).
	Interrupted Status = "interrupted"
	// With replies on, the page stays connected after a download.
	Downloaded Status = "downloaded" // has the files; the page is still open
	Asking     Status = "asking"     // offered files; waiting for the owner's answer
	Replying   Status = "replying"   // sending the accepted files
)

// Visitor is one browser that opened the link.
type Visitor struct {
	Session string
	Name    string
	Status  Status
	Done    int64
	Total   int64
	Error   string
	Err     error // the error behind Error, when there is one
	Relayed bool  // connected through the TURN relay rather than directly

	Downloaded bool  // has the shared files, whatever it is doing now
	ReplyDone  int64 // the batch being sent to us
	ReplyTotal int64
	SentFiles  int // files of theirs saved here so far
	SentBytes  int64
}

// UnreadableError: a shared file couldn't be read when someone asked for it
// (moved, deleted, or no longer allowed).
type UnreadableError struct {
	Name string
	Err  error
}

func (e *UnreadableError) Error() string { return "can't read " + e.Name + ": " + e.Err.Error() }
func (e *UnreadableError) Unwrap() error { return e.Err }

// Options for Start.
type Options struct {
	Limit      Limit
	SenderName string                        // shown on the page ("from Moon Laptop")
	OnUpdate   func(Visitor)                 // every status change and progress tick
	OnServer   func(connected bool)          // the link lost or regained the server
	Log        func(format string, a ...any) // optional
	OnCodeEnd  func(CodeEnd)                 // the short code stopped working by itself (see code.go)
	// PortMapping has the router forward the link's port (UPnP / NAT-PMP),
	// so browsers behind any router can connect directly (see direct.go).
	PortMapping bool
	// Replies lets people who opened the link send files back, while
	// AllowReplies (or SetReplies) has it on. See reply.go.
	Replies      *ReplyHooks
	AllowReplies bool
	// Collect makes a link that only asks for files: nothing to download,
	// and Replies are always on. Purpose says what for, on the page.
	Collect bool
	Purpose string
}

// How long a link keeps trying to get back to the server before it ends.
// Downloads already running don't need the server and carry on meanwhile.
var reconnectWaits = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 15 * time.Second, 30 * time.Second}

const reconnectFor = 15 * time.Minute

// Share is an open link.
type Share struct {
	ID  string
	URL string

	files  []transfer.Source
	total  int64
	opts   Options
	secret []byte
	key    ed25519.PrivateKey // the link's own key; ID is derived from it
	client *rendezvous.Client
	keep   func(net.IP) bool // the local addresses visitors are offered

	router atomic.Pointer[portmap.Router] // forwards visitors' ports, if it can (see direct.go)

	replies atomic.Bool  // people may send files back
	asking  atomic.Int32 // batches waiting for the owner's answer

	hostMu sync.Mutex
	host   *rendezvous.LinkHost

	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.Mutex
	visitors map[string]*visitor
	knocking map[string]time.Time // opened the link, haven't proved the secret yet
	holder   string               // session of the person a FirstOnly link is for ("" = free)
	used     bool                 // that person finished downloading: the link is spent
	names    map[string]bool
	seats    map[string]*seat // people whose download can continue, by Visitor.Session
	code     *code            // the short code people can type now, nil = none (see code.go)
	codeReq  *codeReq         // a number we're waiting for the server to give
}

// Start opens a link for files on the rendezvous server c talks to.
func Start(ctx context.Context, c *rendezvous.Client, files []transfer.Source, opts Options) (*Share, error) {
	if opts.Collect && opts.Replies == nil {
		return nil, errors.New("a link that asks for files needs somewhere to put them")
	}
	if len(files) == 0 && !opts.Collect {
		return nil, errors.New("no files to share")
	}
	if opts.Limit == "" {
		opts.Limit = FirstOnly
	}
	if opts.Log == nil {
		opts.Log = func(string, ...any) {}
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	host, err := c.HostLink(ctx, key)
	if err != nil {
		return nil, err
	}
	id := host.Link
	secret := make([]byte, 16)
	rand.Read(secret)

	sctxCtx, cancel := context.WithCancel(context.Background())
	s := &Share{
		ID:       id,
		URL:      host.WebURL + id + "#" + base64.RawURLEncoding.EncodeToString(secret),
		files:    files,
		opts:     opts,
		secret:   secret,
		key:      key,
		client:   c,
		host:     host,
		ctx:      sctxCtx,
		cancel:   cancel,
		visitors: map[string]*visitor{},
		knocking: map[string]time.Time{},
		names:    map[string]bool{},
		seats:    map[string]*seat{},
	}
	for _, f := range files {
		s.total += f.Size
	}
	s.SetReplies(opts.AllowReplies)
	s.keep = keepLocalIP()
	if opts.PortMapping {
		go s.findRouter()
	}
	go s.loop()
	return s, nil
}

// Stop closes the link and every visitor's connection.
func (s *Share) Stop() {
	s.cancel()
	s.currentHost().Close()
}

func (s *Share) currentHost() *rendezvous.LinkHost {
	s.hostMu.Lock()
	defer s.hostMu.Unlock()
	return s.host
}

// Done is closed once the link is closed: Stop, or the server stayed out
// of reach for reconnectFor.
func (s *Share) Done() <-chan struct{} { return s.ctx.Done() }

// SetLimit changes who may still download: switching to FirstOnly after
// someone already has the link turns everyone after them away.
func (s *Share) SetLimit(l Limit) {
	s.mu.Lock()
	s.opts.Limit = l
	s.mu.Unlock()
}

// CancelVisitor stops sending to one visitor (by Visitor.Session), who
// can't pick the download up again either.
func (s *Share) CancelVisitor(session string) {
	s.mu.Lock()
	var v *visitor
	if seat := s.seats[session]; seat != nil {
		v = seat.v
		delete(s.seats, session)
	}
	for _, o := range s.visitors {
		if o.info.Session == session && !o.replaced.Load() {
			v = o
		}
	}
	s.mu.Unlock()
	if v == nil {
		return
	}
	v.turnedAway.Store(true)
	if v.giveUp(Cancelled) {
		return // the connection was gone already
	}
	v.finish(Cancelled, "")
	if !v.started() {
		// Still waiting to connect: tell the page, and let it go.
		s.currentHost().Drop(v.session, "cancel")
		s.forget(v.session)
	}
}

// started reports whether WebRTC with the visitor began (it was admitted).
func (v *visitor) started() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.pc != nil
}

func (s *Share) loop() {
	defer s.cancel()
	for {
		s.serveHost(s.currentHost())
		s.endCode(CodeLostServer, nil) // its number went with the connection
		if s.ctx.Err() != nil {
			return
		}
		s.opts.Log("link: lost the server; reconnecting")
		if s.opts.OnServer != nil {
			s.opts.OnServer(false)
		}
		host := s.reconnect()
		if host == nil {
			return
		}
		s.hostMu.Lock()
		s.host = host
		s.hostMu.Unlock()
		s.opts.Log("link: back on the server")
		if s.opts.OnServer != nil {
			s.opts.OnServer(true)
		}
	}
}

// reconnect hosts the same link again, or gives up (nil).
func (s *Share) reconnect() *rendezvous.LinkHost {
	deadline := time.Now().Add(reconnectFor)
	for i := 0; time.Now().Before(deadline); i++ {
		select {
		case <-s.ctx.Done():
			return nil
		case <-time.After(reconnectWaits[min(i, len(reconnectWaits)-1)]):
		}
		ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
		h, err := s.client.HostLink(ctx, s.key)
		cancel()
		if err == nil {
			return h
		}
	}
	return nil
}

// serveHost handles what the server sends until its connection ends.
func (s *Share) serveHost(host *rendezvous.LinkHost) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-tick.C:
			s.dropSilentKnocks(host)
		case ev, ok := <-host.Events:
			if !ok {
				return
			}
			switch ev.Type {
			case rendezvous.TypeLinkCode:
				s.gotNumber(ev.Req, ev.Nameplate)
			case rendezvous.TypeLinkVisitor:
				if ev.Nameplate != "" {
					s.codeKnock(host, ev.Session, ev.Nameplate)
					continue
				}
				// Someone opened the link. Nothing more happens until the
				// page proves it has the secret.
				s.mu.Lock()
				s.knocking[ev.Session] = time.Now()
				s.mu.Unlock()
			case rendezvous.TypeLinkSignal:
				if s.codeAnswer(host, ev.Session, ev.Data) {
					continue
				}
				s.mu.Lock()
				v := s.visitors[ev.Session]
				_, knocking := s.knocking[ev.Session]
				delete(s.knocking, ev.Session)
				s.mu.Unlock()
				switch {
				case v != nil:
					v.signal(ev.Data)
				case knocking:
					s.hello(host, ev.Session, ev.Data)
				}
			case rendezvous.TypeLinkAdmitted:
				s.mu.Lock()
				v := s.visitors[ev.Session]
				s.mu.Unlock()
				if v != nil {
					v.connect(ev.ICE)
				}
			case rendezvous.TypeLinkDrop:
				// The page closed its signaling socket. That's normal once
				// WebRTC is up; only a visitor still connecting is lost.
				s.mu.Lock()
				v := s.visitors[ev.Session]
				delete(s.knocking, ev.Session)
				if s.code != nil {
					delete(s.code.pages, ev.Session)
				}
				s.mu.Unlock()
				if v != nil && !v.opened.Load() {
					v.finish(Failed, "the page was closed")
					if !v.started() {
						s.forget(ev.Session)
					}
				}
			}
		}
	}
}

// dropSilentKnocks turns away pages that opened the link but never proved
// they have its secret.
func (s *Share) dropSilentKnocks(host *rendezvous.LinkHost) {
	var gone []string
	s.mu.Lock()
	for session, at := range s.knocking {
		if time.Since(at) > authTimeout {
			gone = append(gone, session)
			delete(s.knocking, session)
		}
	}
	var silent []string
	if s.code != nil {
		for session, p := range s.code.pages {
			if time.Since(p.at) > authTimeout {
				silent = append(silent, session)
				delete(s.code.pages, session)
			}
		}
	}
	s.mu.Unlock()
	for _, session := range gone {
		host.Drop(session, "auth")
	}
	for _, session := range silent {
		host.Drop(session, "codeGone")
	}
}

// helloMsg is the page's first message through the server: proof that it
// has the link's secret, before anything else happens.
type helloMsg struct {
	Hello string `json:"hello"`
	// Resumes: the page can pick up a dropped download.
	Resumes bool `json:"resumes,omitempty"`
	// Resume proves this is the page that lost its connection before.
	Resume string `json:"resume,omitempty"`
}

// hello checks a page's proof of the secret; a page that has it becomes a
// visitor, and the server lets it connect.
func (s *Share) hello(host *rendezvous.LinkHost, session string, data json.RawMessage) {
	var m helloMsg
	got, err := []byte(nil), json.Unmarshal(data, &m)
	if err == nil {
		got, err = base64.RawURLEncoding.DecodeString(m.Hello)
	}
	if err != nil || !hmac.Equal(got, s.helloMAC(session)) {
		s.opts.Log("link: a page without this link's key was turned away")
		host.Drop(session, "auth")
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	v := &visitor{s: s, session: session, ctx: ctx, cancel: cancel, resumes: m.Resumes}
	if m.Resume != "" {
		if !s.takeSeat(v, m.Resume) {
			cancel()
			host.Drop(session, "cancel") // cancelled here meanwhile
			return
		}
	} else {
		v.info = Visitor{Session: session, Name: s.newName(), Status: Connecting, Total: s.total}
	}
	s.mu.Lock()
	spent := s.opts.Limit == FirstOnly && s.used && s.holder != v.info.Session
	if s.holder == v.info.Session {
		s.used = false // back for what didn't arrive
	}
	s.visitors[session] = v
	s.mu.Unlock()
	v.update()
	if spent {
		host.Drop(session, "used")
		v.finish(Refused, "")
		s.forget(session)
		return
	}
	if err := host.Admit(session); err != nil {
		v.finish(Failed, "lost the server")
		s.forget(session)
	}
}

func (s *Share) forget(session string) {
	s.mu.Lock()
	delete(s.visitors, session)
	s.mu.Unlock()
}

func (s *Share) newName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for range 20 {
		n := pairing.RandomName()
		if !s.names[n] {
			s.names[n] = true
			return n
		}
	}
	return pairing.RandomName()
}

// connect starts WebRTC with an admitted visitor, through the STUN/TURN
// servers the server gave for its session.
func (v *visitor) connect(servers []rendezvous.ICEServer) {
	// TURN over UDP only, here: the browser has TCP for networks that block
	// UDP, and each allocation takes one of the server's few relay ports.
	cfg := webrtc.Configuration{}
	for _, ice := range servers {
		var urls []string
		for _, u := range ice.URLs {
			if !strings.Contains(u, "transport=tcp") {
				urls = append(urls, u)
			}
		}
		if len(urls) > 0 {
			cfg.ICEServers = append(cfg.ICEServers, webrtc.ICEServer{URLs: urls, Username: ice.Username, Credential: ice.Credential})
		}
	}
	pc, err := v.newAPI(servers).NewPeerConnection(cfg)
	if err != nil {
		v.s.opts.Log("link: peer connection: %v", err)
		v.finish(Failed, "couldn't start a connection")
		return
	}
	v.mu.Lock()
	if v.pc != nil || v.ctx.Err() != nil {
		v.mu.Unlock()
		pc.Close()
		return
	}
	v.pc = pc
	v.mu.Unlock()
	go v.run()
}

type visitor struct {
	s *Share
	// session is this connection's on the server. info.Session stays the
	// same when the person reconnects to resume.
	session string

	resumes    bool        // the page can resume (set before anything else runs)
	resumed    bool        // this connection continues an earlier one (likewise)
	replaced   atomic.Bool // the page came back on a newer connection, which speaks for it now
	turnedAway atomic.Bool // the owner cancelled: the page is told

	pc     *webrtc.PeerConnection
	ctx    context.Context
	cancel context.CancelFunc

	opened atomic.Bool // the DataChannel opened; signaling isn't needed any more

	mapping *portmap.Mapping // the router's forward of this visitor's port; set before pc

	mu       sync.Mutex
	info     Visitor
	lastTick time.Time
	pending  []webrtc.ICECandidateInit // candidates that came before the offer (or while holding)
	haveSDP  bool
	holding  bool // keeping the browser's candidates back for mappedHeadStart

	ch atomic.Pointer[channel] // set once the page is through the key checks

	declined   int // batches of theirs the owner turned down
	unanswered int // batches of theirs whose prompt ran out
}

// relayed reports whether the connection runs through a TURN relay: either
// end of the pair ICE picked is a relay candidate.
func (v *visitor) relayed() bool {
	sctp := v.pc.SCTP()
	if sctp == nil {
		return false
	}
	p, err := sctp.Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || p == nil {
		return false
	}
	return p.Local.Typ == webrtc.ICECandidateTypeRelay || p.Remote.Typ == webrtc.ICECandidateTypeRelay
}

func (v *visitor) status() Status {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.info.Status
}

func (v *visitor) update() {
	if v.replaced.Load() {
		return
	}
	v.mu.Lock()
	info := v.info
	v.mu.Unlock()
	if v.s.opts.OnUpdate != nil {
		v.s.opts.OnUpdate(info)
	}
}

func (v *visitor) setStatus(st Status) {
	v.mu.Lock()
	if v.ended() {
		v.mu.Unlock()
		return
	}
	v.info.Status = st
	v.mu.Unlock()
	v.update()
}

// ended reports whether the visitor has its final status. Callers hold v.mu.
func (v *visitor) ended() bool {
	switch v.info.Status {
	case Done, Cancelled, Failed, Refused, Interrupted:
		return true
	}
	return false
}

// finish ends the visitor with a final status (the first one wins).
func (v *visitor) finish(st Status, msg string) {
	v.mu.Lock()
	if v.ended() {
		v.mu.Unlock()
		return
	}
	if v.info.Downloaded || (v.s.opts.Collect && v.info.SentFiles > 0) {
		st, msg = Done, "" // it did what the link is for, however the page ended
	}
	if v.replaced.Load() {
		v.info.Status = st
		v.mu.Unlock()
		v.cancel()
		return // the newer connection holds the link and the row
	}
	if st == Failed && v.expectBack() {
		st = Interrupted
	}
	v.info.Status, v.info.Error = st, msg
	v.mu.Unlock()
	v.s.mu.Lock()
	if v.s.holder == v.info.Session && st != Interrupted {
		if st == Done {
			v.s.used = true
		} else {
			v.s.holder = ""
		}
	}
	v.s.mu.Unlock()
	if st == Interrupted {
		time.AfterFunc(holdFor, func() { v.giveUp(Failed) })
	}
	v.cancel()
	v.update()
	v.s.opts.Log("link: %s %s %s", v.info.Name, st, msg)
}

// markDownloaded records a finished download on a page that stays open: for
// a FirstOnly link it counts as finished now.
func (v *visitor) markDownloaded() {
	if v.s.opts.Collect {
		return // nothing to download here
	}
	v.mu.Lock()
	v.info.Downloaded = true
	if !v.ended() {
		v.info.Status = Downloaded
	}
	v.mu.Unlock()
	v.s.mu.Lock()
	if v.s.holder == v.info.Session {
		v.s.used = true
	}
	v.s.mu.Unlock()
	v.s.dropSeat(v.info.Session)
	v.update()
}

// leaveReplying goes back to what the visitor was doing before, unless it
// ended meanwhile.
func (v *visitor) leaveReplying(was Status) {
	v.mu.Lock()
	v.info.ReplyDone, v.info.ReplyTotal = 0, 0
	if v.info.Status != Asking && v.info.Status != Replying {
		v.mu.Unlock()
		return
	}
	v.info.Status = was
	v.mu.Unlock()
	v.update()
}

// startReceiving: the owner accepted a batch of total bytes.
func (v *visitor) startReceiving(total int64) {
	v.mu.Lock()
	v.info.ReplyDone, v.info.ReplyTotal = 0, total
	if !v.ended() {
		v.info.Status = Replying
	}
	v.mu.Unlock()
	v.update()
}

func (v *visitor) replyProgress(done int64) {
	v.mu.Lock()
	v.info.ReplyDone = done
	v.mu.Unlock()
	v.update()
}

// fileDelivered counts one of their files saved here.
func (v *visitor) fileDelivered(size int64) {
	v.mu.Lock()
	v.info.SentFiles++
	v.info.SentBytes += size
	v.mu.Unlock()
	v.update()
}

// signalMsg is what the page and we exchange through the server.
type signalMsg struct {
	SDP       *webrtc.SessionDescription `json:"sdp,omitempty"`
	Candidate *webrtc.ICECandidateInit   `json:"candidate,omitempty"`
}

func (v *visitor) signal(data json.RawMessage) {
	var m signalMsg
	if json.Unmarshal(data, &m) != nil {
		return
	}
	v.mu.Lock()
	started := v.pc != nil
	v.mu.Unlock()
	if !started {
		return // not admitted yet: the page has no business signaling
	}
	switch {
	case m.SDP != nil && m.SDP.Type == webrtc.SDPTypeOffer:
		if err := v.pc.SetRemoteDescription(*m.SDP); err != nil {
			v.finish(Failed, "bad offer: "+err.Error())
			return
		}
		answer, err := v.pc.CreateAnswer(nil)
		if err == nil {
			err = v.pc.SetLocalDescription(answer)
		}
		if err != nil {
			v.finish(Failed, err.Error())
			return
		}
		v.s.currentHost().Signal(v.session, signalMsg{SDP: v.pc.LocalDescription()})
		v.mu.Lock()
		v.haveSDP = true
		if v.mapping != nil {
			// Let the browser reach the forwarded port first (see direct.go).
			v.holding = true
			time.AfterFunc(mappedHeadStart, v.stopHolding)
		}
		v.mu.Unlock()
		v.addPending()
	case m.Candidate != nil:
		v.mu.Lock()
		if !v.haveSDP || v.holding {
			v.pending = append(v.pending, *m.Candidate)
			v.mu.Unlock()
			return
		}
		v.mu.Unlock()
		v.pc.AddICECandidate(*m.Candidate)
	}
}

// addPending adds the browser's candidates that waited, unless they still must.
func (v *visitor) addPending() {
	v.mu.Lock()
	if !v.haveSDP || v.holding {
		v.mu.Unlock()
		return
	}
	pending := v.pending
	v.pending = nil
	v.mu.Unlock()
	for _, c := range pending {
		v.pc.AddICECandidate(c)
	}
}

func (v *visitor) stopHolding() {
	v.mu.Lock()
	v.holding = false
	v.mu.Unlock()
	v.addPending()
}

func (v *visitor) run() {
	defer v.pc.Close()
	defer func() { v.s.currentHost().Drop(v.session, "") }() // the host may change meanwhile
	defer func() {
		v.s.mu.Lock()
		delete(v.s.visitors, v.session)
		v.s.mu.Unlock()
	}()
	var sentMapped sync.Once
	v.pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		init := c.ToJSON()
		v.s.currentHost().Signal(v.session, signalMsg{Candidate: &init})
		sentMapped.Do(func() {
			if v.mapping != nil {
				mc := mappedCandidate(v.mapping, init)
				v.s.currentHost().Signal(v.session, signalMsg{Candidate: &mc})
			}
		})
	})
	v.pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		v.s.opts.Log("link: %s connection %s", v.info.Name, st)
		if st == webrtc.PeerConnectionStateConnected {
			relayed := v.relayed()
			v.mu.Lock()
			changed := v.info.Relayed != relayed
			v.info.Relayed = relayed
			v.mu.Unlock()
			if changed {
				v.update()
			}
		}
		if st == webrtc.PeerConnectionStateFailed {
			v.finish(Failed, "couldn't connect to the browser")
		}
	})
	// The handlers go on in the callback itself: the page sends its key
	// check the moment the channel opens, and a message that arrives before
	// OnMessage is set is lost.
	chans := make(chan *channel, 1)
	v.pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		select {
		case chans <- newChannel(dc):
		default:
		}
	})

	var ch *channel
	select {
	case ch = <-chans:
	case <-time.After(connectTimeout):
		v.finish(Failed, "couldn't connect to the browser")
		return
	case <-v.ctx.Done():
		return
	}
	select {
	case <-ch.open:
	case <-time.After(connectTimeout):
		v.finish(Failed, "couldn't connect to the browser")
		return
	case <-v.ctx.Done():
		return
	}
	v.opened.Store(true)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		<-v.ctx.Done()
		if v.turnedAway.Load() || v.s.ctx.Err() != nil {
			// Say so, or the page takes it for a lost connection and
			// keeps trying to come back.
			ch.sendJSON(pageMsg{Type: "cancel"})
			ch.flush()
		}
		ch.dc.Close()
	}()
	defer func() { v.cancel(); <-closed }()

	err := v.serve(ch)
	if errors.Is(err, errCancelled) {
		v.finish(Cancelled, err.Error())
		return
	}
	if err != nil {
		if v.ctx.Err() != nil {
			return // already finished (cancelled or link stopped)
		}
		v.mu.Lock()
		v.info.Err = err
		v.mu.Unlock()
		v.finish(Failed, err.Error())
		return
	}
}

// pageMsg is a control message on the DataChannel.
type pageMsg struct {
	Type   string     `json:"type"` // auth, hello, get, end, cancel, error; replies: see reply.go
	MAC    string     `json:"mac,omitempty"`
	Pub    string     `json:"pub,omitempty"` // auth from us: the link's public key
	Sig    string     `json:"sig,omitempty"` // auth from us: its signature
	Name   string     `json:"name,omitempty"`
	From   string     `json:"from,omitempty"`
	Files  []fileInfo `json:"files,omitempty"`
	Total  int64      `json:"total,omitempty"`
	Index  int        `json:"index"`
	Offset int64      `json:"offset,omitempty"` // get: the page has this much of the file already
	Prefix string     `json:"prefix,omitempty"` // get: the SHA-256 of that part
	Ticket string     `json:"ticket,omitempty"` // hello: for coming back after a lost connection (see resume.go)
	SHA256 string     `json:"sha256,omitempty"`
	Error  string     `json:"error,omitempty"`
	Reply  bool       `json:"reply,omitempty"` // hello, replies: the page may offer files back
	OK     bool       `json:"ok,omitempty"`    // replyAnswer: send them

	Ask     bool   `json:"ask,omitempty"`     // hello: this link only asks for files
	Purpose string `json:"purpose,omitempty"` // hello: what for, in the owner's words
	Note    string `json:"note,omitempty"`    // offer: who they say they are
	Seconds int    `json:"seconds,omitempty"` // replyAsking: how long the owner has (0 = no limit)

	binary bool   // file data rather than a control message
	data   []byte // the file data
}

type fileInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

func (v *visitor) serve(ch *channel) error {
	// The page proves it knows the link's secret and we sign with the link's
	// key, both bound to the DTLS fingerprints each side actually sees, so a
	// relay in the middle fails. Ours is the certificate in our own
	// description; the page's is the certificate DTLS actually got, not what
	// its description says (one with several fingerprints could pass DTLS
	// with one and the check with another).
	localFP, err1 := fingerprint(v.pc.LocalDescription())
	remoteFP, err2 := remoteFingerprint(v.pc)
	if err1 != nil || err2 != nil {
		return errors.New("no DTLS fingerprint to check")
	}
	m, err := ch.recv(v.ctx, authTimeout)
	if err != nil {
		return err
	}
	want := v.s.mac("browser", v.session, localFP, remoteFP)
	got, _ := base64.RawURLEncoding.DecodeString(m.MAC)
	if m.Type != "auth" || !hmac.Equal(got, want) {
		ch.sendJSON(pageMsg{Type: "error", Error: "auth"})
		ch.flush()
		return errors.New("the browser doesn't have this link's key")
	}
	sig := ed25519.Sign(v.s.key, v.s.authPayload("sender", v.session, localFP, remoteFP))
	pub := v.s.key.Public().(ed25519.PublicKey)
	if err := ch.sendJSON(pageMsg{Type: "auth", Pub: base64.RawURLEncoding.EncodeToString(pub), Sig: base64.RawURLEncoding.EncodeToString(sig)}); err != nil {
		return err
	}

	// First person only: the first to get here holds the link. If they
	// leave or fail before finishing, it's free for the next one.
	v.s.mu.Lock()
	taken := v.s.opts.Limit == FirstOnly && v.s.holder != v.info.Session && (v.s.used || v.s.holder != "")
	if !taken && v.s.holder == "" {
		v.s.holder = v.info.Session
	}
	v.s.mu.Unlock()
	{
		if taken {
			ch.sendJSON(pageMsg{Type: "error", Error: "used"})
			ch.flush()
			v.finish(Refused, "")
			return nil
		}
	}

	v.ch.Store(ch)
	hello := pageMsg{
		Type: "hello", Name: v.info.Name, From: v.s.opts.SenderName, Total: v.s.total, Reply: v.s.replies.Load(),
		Ask: v.s.opts.Collect, Purpose: v.s.opts.Purpose, Ticket: v.ticket(),
	}
	for _, f := range v.s.files {
		hello.Files = append(hello.Files, fileInfo{Name: f.Name, Size: f.Size})
	}
	if err := ch.sendJSON(hello); err != nil {
		return err
	}
	v.setStatus(Waiting)

	sent := map[int]bool{}
	left := func() error {
		if len(sent) == len(v.s.files) && !v.s.opts.Collect {
			v.finish(Done, "")
			return nil
		}
		v.finish(Cancelled, "the receiver closed the page")
		return nil
	}
	for {
		m, err := ch.recv(v.ctx, 0)
		if err != nil {
			if errors.Is(err, errClosed) {
				return left()
			}
			return err
		}
		if m.binary {
			return errUnasked
		}
		switch m.Type {
		case "get":
			if m.Index < 0 || m.Index >= len(v.s.files) {
				return fmt.Errorf("asked for file %d of %d", m.Index, len(v.s.files))
			}
			if m.Offset < 0 || m.Offset > v.s.files[m.Index].Size {
				return fmt.Errorf("asked for file %d from byte %d", m.Index, m.Offset)
			}
			v.startFile(m.Index, m.Offset)
			if err := v.sendFile(ch, m); err != nil {
				var ue *UnreadableError
				switch {
				case errors.As(err, &ue):
					ch.sendJSON(pageMsg{Type: "error", Error: "unreadable"})
					ch.flush()
				case errors.Is(err, errChanged):
					ch.sendJSON(pageMsg{Type: "error", Error: "changed"})
					ch.flush()
				}
				return err
			}
			sent[m.Index] = true
		case "offer":
			if err := v.reply(ch, m); err != nil {
				if errors.Is(err, errClosed) {
					return left()
				}
				return err
			}
		case "downloaded":
			v.markDownloaded()
		case "done":
			v.s.dropSeat(v.info.Session)
			v.finish(Done, "")
			time.Sleep(500 * time.Millisecond)
			return nil
		case "cancel":
			v.s.dropSeat(v.info.Session)
			v.finish(Cancelled, "the receiver cancelled")
			return nil
		}
	}
}

// sendFile answers a "get": the file, or what's left of it after m.Offset.
func (v *visitor) sendFile(ch *channel, m pageMsg) error {
	src := v.s.files[m.Index]
	f, err := src.Open()
	if err != nil {
		return &UnreadableError{Name: src.Name, Err: err}
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, chunkSize)
	n := m.Offset
	if n > 0 {
		if err := v.skipPrefix(ch, f, h, src, m); err != nil {
			return err
		}
	}
	for n < src.Size {
		k, err := io.ReadFull(f, buf[:min(int64(chunkSize), src.Size-n)])
		if err != nil {
			return &UnreadableError{Name: src.Name, Err: err}
		}
		h.Write(buf[:k])
		if err := ch.sendBinary(v.ctx, buf[:k]); err != nil {
			return err
		}
		n += int64(k)
		v.progress(int64(k))
	}
	v.update()
	return ch.sendJSON(pageMsg{Type: "end", Index: m.Index, SHA256: hex.EncodeToString(h.Sum(nil))})
}

func (v *visitor) progress(n int64) {
	v.mu.Lock()
	v.info.Done += n
	tick := time.Since(v.lastTick) >= 100*time.Millisecond
	if tick {
		v.lastTick = time.Now()
	}
	v.mu.Unlock()
	if tick {
		v.update()
	}
}

// authPayload is what each side's DataChannel check covers.
func (s *Share) authPayload(role, session, senderFP, browserFP string) []byte {
	return []byte(strings.Join([]string{authContext, role, s.ID, session, senderFP, browserFP}, "\n"))
}

// mac is the page's proof of the secret on the DataChannel.
func (s *Share) mac(role, session, senderFP, browserFP string) []byte {
	m := hmac.New(sha256.New, s.secret)
	m.Write(s.authPayload(role, session, senderFP, browserFP))
	return m.Sum(nil)
}

// helloMAC is the page's proof of the secret through the server, before
// anything else.
func (s *Share) helloMAC(session string) []byte {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(strings.Join([]string{authContext, "hello", s.ID, session}, "\n")))
	return m.Sum(nil)
}

// remoteFingerprint is the sha-256 fingerprint of the certificate the page
// presented in the DTLS handshake.
func remoteFingerprint(pc *webrtc.PeerConnection) (string, error) {
	sctp := pc.SCTP()
	if sctp == nil {
		return "", errors.New("no SCTP transport")
	}
	der := sctp.Transport().GetRemoteCertificate()
	if len(der) == 0 {
		return "", errors.New("no remote certificate")
	}
	sum := sha256.Sum256(der)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":"), nil
}

// fingerprint returns the sha-256 DTLS fingerprint in a description,
// upper-case hex with colons.
func fingerprint(d *webrtc.SessionDescription) (string, error) {
	if d == nil {
		return "", errors.New("no description")
	}
	for _, line := range strings.Split(d.SDP, "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "a=fingerprint:"); ok {
			alg, fp, ok := strings.Cut(v, " ")
			if ok && strings.EqualFold(alg, "sha-256") {
				return strings.ToUpper(strings.TrimSpace(fp)), nil
			}
		}
	}
	return "", errors.New("no sha-256 fingerprint")
}
