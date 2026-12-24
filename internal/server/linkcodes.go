package server

import (
	"time"

	"TropicalPeer/internal/rendezvous"
)

// Short codes for links. Someone who can't scan or click a link types a code
// like 7-orchid-tiger on the page instead. The server knows only the number:
// it brings the page to the link's owner, and the two run a PAKE over the
// words through the usual signal messages, after which the owner's app sends
// the page the link, encrypted (internal/linkshare/code.go). The owner's app
// counts wrong tries and decides when a code ends.

const (
	// linkCodeTTL frees a number whose owner never gave it back. The owner's
	// app ends the code sooner (codeTTL in internal/linkshare).
	linkCodeTTL    = 11 * time.Minute
	codesPerMinute = 10 // tries per IP
)

type linkCode struct {
	host    *linkHost
	expires time.Time
}

// linkCodeLocked is the link code with that number, nil if there's none.
func (s *Server) linkCodeLocked(number string) *linkCode {
	c := s.linkCodes[number]
	if c != nil && time.Now().After(c.expires) {
		s.endLinkCodeLocked(c.host)
		return nil
	}
	return c
}

// linkCodeHostLocked finds the link a code's number belongs to, or says why
// it can't: "codeGone", or "codePair" when it's for pairing two devices.
func (s *Server) linkCodeHostLocked(number string) (*linkHost, string) {
	if c := s.linkCodeLocked(number); c != nil {
		return c.host, ""
	}
	if _, pairing := s.nameplates[number]; pairing {
		return nil, "codePair"
	}
	return nil, "codeGone"
}

// newLinkCode gives h a number, in place of any it had, and returns the
// answer to send.
func (s *Server) newLinkCode(h *linkHost, req string) rendezvous.Msg {
	s.mu.Lock()
	s.endLinkCodeLocked(h)
	number := s.allocNameplateLocked()
	if number != "" {
		if s.linkCodes == nil {
			s.linkCodes = map[string]*linkCode{}
		}
		s.linkCodes[number] = &linkCode{host: h, expires: time.Now().Add(linkCodeTTL)}
		h.code = number
	}
	s.mu.Unlock()
	s.Logger.Printf("link    %s code %s", h.link, number)
	return rendezvous.Msg{Type: rendezvous.TypeLinkCode, Req: req, Nameplate: number}
}

func (s *Server) endLinkCodeLocked(h *linkHost) {
	if h.code != "" {
		delete(s.linkCodes, h.code)
		h.code = ""
	}
}

// allowCode limits how often one address may try codes.
func (s *Server) allowCode(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.codeTries == nil || now.Sub(s.codeReset) > time.Minute {
		s.codeTries = map[string]int{}
		s.codeReset = now
	}
	s.codeTries[ip]++
	return s.codeTries[ip] <= codesPerMinute
}
