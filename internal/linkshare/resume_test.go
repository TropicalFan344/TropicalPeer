package linkshare

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"TropicalPeer/internal/transfer"
)

// startResumable opens the link as a page that can resume and downloads the
// first part of file 0. It returns the ticket and what arrived.
func startResumable(t *testing.T, s *Share, wsURL, secret string) (*browser, string, []byte) {
	t.Helper()
	helloExtra = func(string) map[string]any { return map[string]any{"resumes": true} }
	defer func() { helloExtra = nil }()
	b := openLink(t, wsURL, s.ID, secret)
	b.next("auth")
	h := b.next("hello")
	if h.Ticket == "" {
		t.Fatal("no ticket")
	}
	b.send(`{"type":"get","index":0}`)
	return b, h.Ticket, <-b.chunks
}

func reopen(t *testing.T, s *Share, wsURL, secret, ticket string) *browser {
	t.Helper()
	raw, _ := base64.RawURLEncoding.DecodeString(ticket)
	helloExtra = func(session string) map[string]any {
		return map[string]any{"resumes": true, "resume": base64.RawURLEncoding.EncodeToString(s.resumeMAC(raw, session))}
	}
	defer func() { helloExtra = nil }()
	return openLink(t, wsURL, s.ID, secret)
}

func visitorOf(s *Share) *visitor {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.visitors {
		return v
	}
	return nil
}

func (b *browser) getFrom(have []byte) {
	sum := sha256.Sum256(have)
	b.send(fmt.Sprintf(`{"type":"get","index":0,"offset":%d,"prefix":%q}`, len(have), hex.EncodeToString(sum[:])))
}

// The connection drops mid-file on a one-person link. Their place is kept,
// and they continue as the same person and get only the rest.
func TestResumeDownload(t *testing.T) {
	data := make([]byte, 16<<20)
	rand.Read(data)
	s, st, wsURL, secret := share(t, []transfer.Source{memFile("a.bin", data)}, FirstOnly)
	_, ticket, got := startResumable(t, s, wsURL, secret)
	first := st.waitFor(t, Sending)

	visitorOf(s).finish(Failed, "as when ICE fails")
	st.waitFor(t, Interrupted)

	other := openLink(t, wsURL, s.ID, secret)
	other.next("auth")
	if m := other.next("error"); m.Error != "used" {
		t.Fatalf("someone else on a held link: %+v", m)
	}

	b := reopen(t, s, wsURL, secret, ticket)
	b.next("auth")
	b.next("hello")
	b.getFrom(got)
	for len(got) < len(data) {
		select {
		case c := <-b.chunks:
			got = append(got, c...)
		case <-time.After(15 * time.Second):
			t.Fatalf("stalled at %d", len(got))
		}
	}
	want := sha256.Sum256(data)
	if m := b.next("end"); !bytes.Equal(got, data) || m.SHA256 != hex.EncodeToString(want[:]) {
		t.Fatal("the resumed file differs")
	}
	b.send(`{"type":"done"}`)
	v := st.waitFor(t, Done)
	if v.Session != first.Session || v.Name != first.Name || v.Done != v.Total {
		t.Fatalf("finished as %+v, started as %+v", v, first)
	}
}

// The page notices first and comes back while the old connection still
// looks alive here.
func TestResumeReplacesOldConnection(t *testing.T) {
	data := make([]byte, 64<<20)
	s, _, wsURL, secret := share(t, []transfer.Source{memFile("a.bin", data)}, FirstOnly)
	old, ticket, got := startResumable(t, s, wsURL, secret)
	b := reopen(t, s, wsURL, secret, ticket)
	b.next("auth")
	b.next("hello")
	select {
	case <-old.closed:
	case <-time.After(15 * time.Second):
		t.Fatal("the old connection is still up")
	}
	b.getFrom(got)
	<-b.chunks
}

func TestResumeChangedFile(t *testing.T) {
	data := make([]byte, 16<<20)
	s, _, wsURL, secret := share(t, []transfer.Source{memFile("a.bin", data)}, FirstOnly)
	_, ticket, got := startResumable(t, s, wsURL, secret)
	got[0] ^= 1
	b := reopen(t, s, wsURL, secret, ticket)
	b.next("auth")
	b.next("hello")
	b.getFrom(got)
	if m := b.next("error"); m.Error != "changed" {
		t.Fatalf("got %+v", m)
	}
}

// Cancelling here is final, whether they are connected or expected back.
func TestResumeAfterOwnerCancels(t *testing.T) {
	for _, lost := range []bool{false, true} {
		data := make([]byte, 64<<20)
		s, st, wsURL, secret := share(t, []transfer.Source{memFile("a.bin", data)}, FirstOnly)
		_, ticket, _ := startResumable(t, s, wsURL, secret)
		id := st.waitFor(t, Sending).Session
		if lost {
			visitorOf(s).finish(Failed, "as when ICE fails")
			st.waitFor(t, Interrupted)
		}
		s.CancelVisitor(id)
		st.waitFor(t, Cancelled)
		if m := reopen(t, s, wsURL, secret, ticket).next("error"); m.Error != "cancel" {
			t.Fatalf("lost=%v: came back after a cancel: %+v", lost, m)
		}
		// The link is free again for someone else.
		b := openLink(t, wsURL, s.ID, secret)
		b.next("auth")
		b.next("hello")
	}
}

// Someone who doesn't come back gives up their place.
func TestResumePlaceExpires(t *testing.T) {
	defer func(d time.Duration) { holdFor = d }(holdFor)
	holdFor = 50 * time.Millisecond
	s, st, wsURL, secret := share(t, []transfer.Source{memFile("a.bin", make([]byte, 64<<20))}, FirstOnly)
	startResumable(t, s, wsURL, secret)
	st.waitFor(t, Sending)
	visitorOf(s).finish(Failed, "as when ICE fails")
	st.waitFor(t, Failed)
	b := openLink(t, wsURL, s.ID, secret)
	b.next("auth")
	b.next("hello")
}
