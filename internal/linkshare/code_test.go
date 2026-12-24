package linkshare

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"filippo.io/cpace"
	"github.com/gorilla/websocket"

	"TropicalPeer/internal/pairing"
	"TropicalPeer/internal/rendezvous"
	"TropicalPeer/internal/transfer"
)

// codeShare is a link whose code's end is reported on the channel.
func codeShare(t *testing.T) (*Share, *rendezvous.Client, string, chan CodeEnd) {
	t.Helper()
	c, wsURL := startServer(t)
	ended := make(chan CodeEnd, 4)
	s, err := Start(context.Background(), c, []transfer.Source{memFile("a.bin", []byte("hello"))},
		Options{Limit: Unlimited, OnCodeEnd: func(e CodeEnd) { ended <- e }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	return s, c, wsURL, ended
}

func newCode(t *testing.T, s *Share) string {
	t.Helper()
	text, expires, err := s.NewCode(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(expires); d <= 0 || d > codeTTL {
		t.Fatalf("expires in %v", d)
	}
	return text
}

type codePageMsg struct {
	Type, Error string
	Data        codeMsg
}

func dialCode(t *testing.T, wsURL, number string) *websocket.Conn {
	t.Helper()
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	ws.SetReadDeadline(time.Now().Add(15 * time.Second))
	ws.WriteJSON(map[string]string{"type": "code", "number": number})
	return ws
}

// readCode is the next message that isn't "opened".
func readCode(t *testing.T, ws *websocket.Conn) codePageMsg {
	t.Helper()
	for {
		var m codePageMsg
		if err := ws.ReadJSON(&m); err != nil {
			t.Fatal(err)
		}
		if m.Type != "opened" {
			return m
		}
	}
}

// answerCode finishes the exchange with text as the code; it returns the
// link, or the error the page was given.
func answerCode(t *testing.T, ws *websocket.Conn, text string) (codeLink, string) {
	t.Helper()
	m := readCode(t, ws)
	if m.Type == "error" {
		return codeLink{}, m.Error
	}
	number, text, err := pairing.ParseCode(text)
	if err != nil {
		t.Fatal(err)
	}
	msgB, key, err := cpace.Exchange(text, codeContext(number), m.Data.Pake)
	if err != nil {
		t.Fatal(err)
	}
	proof, _ := codeKey(key, "page proof")
	ws.WriteJSON(map[string]any{"type": "signal", "data": codeMsg{Pake: msgB, Proof: proof}})
	m = readCode(t, ws)
	if m.Type == "error" {
		return codeLink{}, m.Error
	}
	k, _ := codeKey(key, "link")
	block, _ := aes.NewCipher(k)
	aead, _ := cipher.NewGCM(block)
	plain, err := aead.Open(nil, make([]byte, aead.NonceSize()), m.Data.Box, nil)
	if err != nil {
		t.Fatal(err)
	}
	var l codeLink
	json.Unmarshal(plain, &l)
	return l, ""
}

func redeemCode(t *testing.T, wsURL, text string) (codeLink, string) {
	t.Helper()
	number, _, _ := strings.Cut(text, "-")
	return answerCode(t, dialCode(t, wsURL, number), text)
}

// wrongWords is the code's number with words that aren't its own.
func wrongWords(code string) string {
	number, words, _ := strings.Cut(code, "-")
	if words == "acorn-acorn" {
		return number + "-agave-agave"
	}
	return number + "-acorn-acorn"
}

func wantEnd(t *testing.T, ended chan CodeEnd, want CodeEnd) {
	t.Helper()
	select {
	case got := <-ended:
		if got != want {
			t.Fatalf("code ended with %q, want %q", got, want)
		}
	case <-time.After(15 * time.Second):
		t.Fatalf("the code didn't end (%s)", want)
	}
}

// The code gives the page the link, which then opens as usual; several
// people can use the same code.
func TestCodeGivesLink(t *testing.T) {
	s, _, wsURL, _ := codeShare(t)
	text := newCode(t, s)
	for range 2 {
		l, code := redeemCode(t, wsURL, text)
		if code != "" || !strings.HasSuffix(s.URL, "/"+l.Link+"#"+l.Secret) {
			t.Fatalf("got %+v (%s), want %s", l, code, s.URL)
		}
		b := openLink(t, wsURL, l.Link, l.Secret)
		b.next("auth")
		b.next("hello")
	}
}

func TestWrongCodesEndIt(t *testing.T) {
	s, _, wsURL, ended := codeShare(t)
	text := newCode(t, s)
	number, _, _ := strings.Cut(text, "-")
	// Asked for up front, so many tries can't be under way at once.
	early := dialCode(t, wsURL, number)
	for i := range maxWrongCodes {
		if _, code := redeemCode(t, wsURL, wrongWords(text)); code != "codeWrong" {
			t.Fatalf("wrong try %d: %q", i+1, code)
		}
	}
	wantEnd(t, ended, CodeWrongTries)
	if m := readCode(t, early); m.Data.Pake == nil {
		t.Fatalf("got %+v", m)
	}
	if m := readCode(t, early); m.Error != "codeGone" {
		t.Fatalf("a page left over from before the end got %+v", m)
	}
	if _, code := redeemCode(t, wsURL, text); code != "codeGone" {
		t.Fatalf("the right code after the end: %q", code)
	}
	// The link itself carries on, and can get a new code.
	if _, code := redeemCode(t, wsURL, newCode(t, s)); code != "" {
		t.Fatalf("new code: %q", code)
	}
}

func TestMalformedAnswerCounts(t *testing.T) {
	s, _, wsURL, ended := codeShare(t)
	number, _, _ := strings.Cut(newCode(t, s), "-")
	for range maxWrongCodes {
		ws := dialCode(t, wsURL, number)
		readCode(t, ws)
		ws.WriteJSON(map[string]any{"type": "signal", "data": map[string]string{"pake": "AAAA"}})
		if m := readCode(t, ws); m.Error != "codeWrong" {
			t.Fatalf("got %+v", m)
		}
	}
	wantEnd(t, ended, CodeWrongTries)
}

func TestCodeExpiresAndStops(t *testing.T) {
	old := codeTTL
	codeTTL = 300 * time.Millisecond
	t.Cleanup(func() { codeTTL = old })
	s, _, wsURL, ended := codeShare(t)
	text := newCode(t, s)
	wantEnd(t, ended, CodeExpired)
	if now, _ := s.Code(); now != "" {
		t.Fatalf("still has %q after it expired", now)
	}
	if _, code := redeemCode(t, wsURL, text); code != "codeGone" {
		t.Fatalf("expired code: %q", code)
	}

	codeTTL = time.Minute
	first := newCode(t, s)
	second := newCode(t, s) // replaces it
	if first == second {
		t.Skip("drew the same code twice")
	}
	if now, ends := s.Code(); now != second || time.Until(ends) <= 0 {
		t.Fatalf("has %q until %v, want %q", now, ends, second)
	}
	if _, code := redeemCode(t, wsURL, second); code != "" {
		t.Fatalf("second code: %q", code)
	}
	s.StopCode()
	s.StopCode()
	time.Sleep(100 * time.Millisecond)
	if _, code := redeemCode(t, wsURL, second); code != "codeGone" {
		t.Fatalf("stopped code: %q", code)
	}
	select {
	case e := <-ended:
		t.Fatalf("the owner was told of an end they chose: %q", e)
	default:
	}
}

// A page that came with a code can't pass for one that has the link.
func TestCodePageIsNotAVisitor(t *testing.T) {
	s, _, wsURL, _ := codeShare(t)
	number, _, _ := strings.Cut(newCode(t, s), "-")
	ws := dialCode(t, wsURL, number)
	readCode(t, ws)
	ws.WriteJSON(map[string]any{"type": "signal", "data": map[string]string{"hello": "AAAA"}})
	if m := readCode(t, ws); m.Type != "error" || m.Error != "codeWrong" {
		t.Fatalf("got %+v", m)
	}
}

// A code typed in the wrong place is told apart from a wrong one.
func TestCodesMixedUp(t *testing.T) {
	s, c, wsURL, _ := codeShare(t)
	number, _, _ := strings.Cut(newCode(t, s), "-")
	if _, err := c.JoinPair(context.Background(), number); err == nil || !strings.Contains(err.Error(), rendezvous.ErrLinkCode) {
		t.Fatalf("pairing with a link's code: %v", err)
	}
	sess, err := c.CreatePair(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	if m := readCode(t, dialCode(t, wsURL, sess.Nameplate)); m.Error != "codePair" {
		t.Fatalf("a pairing code on the page: %+v", m)
	}
}

func TestCodeTriesLimited(t *testing.T) {
	_, _, wsURL, _ := codeShare(t)
	for range 10 {
		if m := readCode(t, dialCode(t, wsURL, "99999")); m.Error != "codeGone" {
			t.Fatalf("got %+v", m)
		}
	}
	if m := readCode(t, dialCode(t, wsURL, "99999")); m.Error != "codeLimit" {
		t.Fatalf("got %+v", m)
	}
}
