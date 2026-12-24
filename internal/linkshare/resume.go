package linkshare

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"strings"
	"time"

	"TropicalPeer/internal/transfer"
)

// Picking up a dropped download.
//
// The hello on the DataChannel gives the page a ticket, a random key only
// this page and we know. When the connection drops mid-download, the page
// keeps what it has, opens the link again and proves in its first message
// that it holds the ticket. It then continues as the same visitor, asking
// for the rest of the file ("get" with an offset and the hash of what it
// has). The ticket itself never goes through the server, and it only says
// who is back: the new connection still passes every check a first one does.
//
// On a FirstOnly link the person keeps their place for holdFor. After that
// someone else can take the link; until they do, the ticket still works.

// holdFor is how long a dropped download keeps its place (a variable for
// tests). The page tries by itself for as long (resumeFor in web/src/main.ts).
var holdFor = 10 * time.Minute

// errChanged: the file isn't the one the page has the first part of.
var errChanged = errors.New("the file changed since the download started")

// seat is a person whose download can continue.
type seat struct {
	ticket []byte
	v      *visitor // their latest connection
}

// ticket gives the visitor its seat, once through the key checks. Empty for
// a page that can't resume, or when there is nothing to download.
func (v *visitor) ticket() string {
	if !v.resumes || v.s.opts.Collect {
		return ""
	}
	v.s.mu.Lock()
	defer v.s.mu.Unlock()
	st := v.s.seats[v.info.Session]
	if st == nil {
		if v.turnedAway.Load() {
			return ""
		}
		st = &seat{ticket: make([]byte, 16), v: v}
		rand.Read(st.ticket)
		v.s.seats[v.info.Session] = st
	}
	return base64.RawURLEncoding.EncodeToString(st.ticket)
}

func (s *Share) dropSeat(id string) {
	s.mu.Lock()
	delete(s.seats, id)
	s.mu.Unlock()
}

func (s *Share) resumeMAC(ticket []byte, session string) []byte {
	m := hmac.New(sha256.New, ticket)
	m.Write([]byte(strings.Join([]string{authContext, "resume", s.ID, session}, "\n")))
	return m.Sum(nil)
}

// takeSeat makes v the new connection of the person whose ticket proof is
// for. Their old connection, if we haven't noticed it's dead, is closed.
func (s *Share) takeSeat(v *visitor, proof string) bool {
	got, err := base64.RawURLEncoding.DecodeString(proof)
	if err != nil {
		return false
	}
	var old *visitor
	s.mu.Lock()
	for _, st := range s.seats {
		if hmac.Equal(got, s.resumeMAC(st.ticket, v.session)) {
			old, st.v = st.v, v
			break
		}
	}
	s.mu.Unlock()
	if old == nil {
		return false
	}
	old.mu.Lock()
	old.replaced.Store(true)
	v.info = old.info
	old.mu.Unlock()
	old.cancel()
	v.info.Status, v.info.Error, v.info.Err, v.info.Relayed = Connecting, "", nil, false
	v.resumed = true
	return true
}

// expectBack reports whether a visitor whose connection failed was in the
// middle of a download it can continue. Callers hold v.mu.
func (v *visitor) expectBack() bool {
	if v.info.Status != Sending && !v.resumed {
		return false
	}
	v.s.mu.Lock()
	defer v.s.mu.Unlock()
	return v.s.seats[v.info.Session] != nil
}

// giveUp ends an interrupted visitor that hasn't come back, which frees a
// FirstOnly link. It reports whether the visitor was interrupted.
func (v *visitor) giveUp(st Status) bool {
	v.mu.Lock()
	if v.info.Status != Interrupted || v.replaced.Load() {
		v.mu.Unlock()
		return false
	}
	v.info.Status = st
	v.mu.Unlock()
	v.s.mu.Lock()
	if v.s.holder == v.info.Session {
		v.s.holder = ""
	}
	v.s.mu.Unlock()
	v.update()
	return true
}

// startFile marks the visitor as downloading file index from offset. Files
// are fetched in order, so everything before it has arrived.
func (v *visitor) startFile(index int, offset int64) {
	done := offset
	for _, f := range v.s.files[:index] {
		done += f.Size
	}
	v.mu.Lock()
	v.info.Done = done
	v.mu.Unlock()
	v.setStatus(Sending)
}

// skipPrefix reads the part of the file the page already has into h, and
// checks that it's still the same.
func (v *visitor) skipPrefix(ch *channel, f io.Reader, h hash.Hash, src transfer.Source, m pageMsg) error {
	buf := make([]byte, 1<<20)
	for left := m.Offset; left > 0; {
		k, err := io.ReadFull(f, buf[:min(int64(len(buf)), left)])
		if err != nil {
			return &UnreadableError{Name: src.Name, Err: err}
		}
		h.Write(buf[:k])
		left -= int64(k)
		if err := ch.stopped(v.ctx); err != nil {
			return err
		}
	}
	if hex.EncodeToString(h.Sum(nil)) != m.Prefix {
		return errChanged
	}
	return nil
}

// stopped reports why there's no point in going on, if so.
func (c *channel) stopped(ctx context.Context) error {
	select {
	case <-c.closed:
		return errClosed
	case <-c.cancelled:
		return errCancelled
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}
