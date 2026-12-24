package server

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebRoutes(t *testing.T) {
	h := New(log.New(io.Discard, "", 0)).WebHandler()
	for path, want := range map[string]int{
		"/r/ABCDEFGHIJKLMNOP": http.StatusOK,       // a link's page
		"/r/sw.js":            http.StatusOK,       // the service worker
		"/r/dl/0123abcd":      http.StatusNotFound, // a retried download must not get the page
		"/r/nothing.js":       http.StatusNotFound,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
}

// With links on, the short address leads to the page.
func TestRootGoesToPage(t *testing.T) {
	s := New(log.New(io.Discard, "", 0))
	s.Links = &Links{}
	rec := httptest.NewRecorder()
	s.WebHandler().ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/r/" {
		t.Fatalf("got %d to %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestVisitorIP(t *testing.T) {
	for _, c := range []struct{ remote, cf, want string }{
		{"203.0.113.5:4000", "198.51.100.7", "203.0.113.5"}, // not from a local proxy: header ignored
		{"127.0.0.1:4000", "198.51.100.7", "198.51.100.7"},  // through cloudflared
		{"[::1]:4000", "2001:db8::1", "2001:db8::1"},
		{"127.0.0.1:4000", "", "127.0.0.1"},
		{"127.0.0.1:4000", "junk", "127.0.0.1"},
	} {
		r := httptest.NewRequest("GET", "/ws", nil)
		r.RemoteAddr = c.remote
		if c.cf != "" {
			r.Header.Set("CF-Connecting-IP", c.cf)
		}
		if got := visitorIP(r); got != c.want {
			t.Errorf("visitorIP(%s, %q) = %s, want %s", c.remote, c.cf, got, c.want)
		}
	}
}
