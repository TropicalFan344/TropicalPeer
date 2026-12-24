package appcore

import (
	"errors"
	"log"
	"net/url"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"

	"TropicalPeer/internal/linkshare"
	"TropicalPeer/internal/transfer"
)

// Share by link: files anyone with the link can download in a browser (see
// package linkshare). Links live while the app runs; they aren't saved.

// LinkDTO is one link, pushed as "link:update".
type LinkDTO struct {
	ID        string       `json:"id"`
	URL       string       `json:"url"`
	QR        []string     `json:"qr"` // rows of the QR code, "1" = dark module
	Files     []FileDTO    `json:"files"`
	Total     int64        `json:"total"`
	Unlimited bool         `json:"unlimited"` // anyone with the link, not just the first person
	Replies   bool         `json:"replies"`   // people who open it may offer files back
	Ask       bool         `json:"ask"`       // it only asks for files: nothing to download
	Purpose   string       `json:"purpose"`   // what it asks for, in the owner's words
	Ended     string       `json:"ended"`     // why the link stopped working ("" while it works)
	Offline   bool         `json:"offline"`   // lost the server for now; trying to get back
	CreatedAt int64        `json:"createdAt"` // unix ms
	Codes     bool         `json:"codes"`     // the server can give it a short code
	CodePage  string       `json:"codePage"`  // the address to type the code at, e.g. "link.example.com/r/"
	Code      string       `json:"code"`      // the short code that works now, "" = none
	CodeEnds  int64        `json:"codeEnds"`  // unix ms
	CodeEnded string       `json:"codeEnded"` // why the last code stopped working by itself
	Visitors  []VisitorDTO `json:"visitors"`  // oldest first
}

// VisitorDTO is one browser that opened a link.
type VisitorDTO struct {
	Session string  `json:"session"`
	Name    string  `json:"name"`   // generated, e.g. "Orchid Tiger"
	Status  string  `json:"status"` // connecting, waiting, sending, downloaded, asking, replying, done, cancelled, failed, refused, interrupted
	Done    int64   `json:"done"`
	Total   int64   `json:"total"`
	Speed   float64 `json:"speed"`
	Error   string  `json:"error"`
	SeenAt  int64   `json:"seenAt"`  // unix ms
	Relayed bool    `json:"relayed"` // connected through the server's relay

	GotFiles   bool  `json:"gotFiles"`   // downloaded the shared files, whatever it does now
	ReplyDone  int64 `json:"replyDone"`  // the batch it is sending us
	ReplyTotal int64 `json:"replyTotal"` //
	SentFiles  int   `json:"sentFiles"`  // its files saved here so far
	SentBytes  int64 `json:"sentBytes"`  //
}

type linkState struct {
	mu       sync.Mutex
	dto      LinkDTO
	share    *linkshare.Share
	speeds   map[string]*speedometer
	order    map[string]int
	emitted  time.Time
	pendingE bool
	removed  bool // stopped and forgotten: the UI has dropped it, so no more updates
}

type speedometer struct {
	at   time.Time
	done int64
	rate float64
}

type linkStore struct {
	mu    sync.Mutex
	links map[string]*linkState
}

// LinksAvailable reports whether the rendezvous server supports links.
func (c *Core) LinksAvailable() bool {
	n := c.n()
	return n != nil && n.LinksURL() != ""
}

// CreateLink opens a link for the files at paths. With replies, people who
// open it may offer files back.
func (c *Core) CreateLink(paths []string, unlimited, replies bool) (LinkDTO, error) {
	sources, err := c.describeFiles(paths)
	if err != nil {
		return LinkDTO{}, err
	}
	return c.CreateLinkSources(sources, unlimited, replies)
}

// maxLinkPurpose is how long "what are you asking for" can be, in characters.
const maxLinkPurpose = 120

// CreateAskLink opens a link that asks for files: people who open it can only
// offer files to this device. purpose (may be empty) says what for.
func (c *Core) CreateAskLink(purpose string, unlimited bool) (LinkDTO, error) {
	purpose = strings.Join(strings.Fields(purpose), " ")
	if r := []rune(purpose); len(r) > maxLinkPurpose {
		purpose = string(r[:maxLinkPurpose])
	}
	return c.openLink(nil, unlimited, linkshare.Options{Collect: true, Purpose: purpose, Replies: c.replyHooks(true), AllowReplies: true})
}

// CreateLinkSources is CreateLink for files that aren't paths on disk.
func (c *Core) CreateLinkSources(sources []transfer.Source, unlimited, replies bool) (LinkDTO, error) {
	if len(sources) == 0 {
		return LinkDTO{}, c.errT("transfer.chooseFile")
	}
	return c.openLink(sources, unlimited, linkshare.Options{Replies: c.replyHooks(false), AllowReplies: replies})
}

// openLink starts a link with what opts already says about replies.
func (c *Core) openLink(sources []transfer.Source, unlimited bool, opts linkshare.Options) (LinkDTO, error) {
	n := c.n()
	if n == nil {
		return LinkDTO{}, c.errT("links.notReady")
	}
	if n.LinksURL() == "" {
		return LinkDTO{}, c.errT("links.unsupported")
	}
	// A link for a file this app can't read would only fail later, in
	// someone else's browser: say so now.
	for _, s := range sources {
		rc, err := s.Open()
		if err != nil {
			return LinkDTO{}, c.errT("links.cantRead", "name", s.Name)
		}
		rc.Close()
	}
	ls := &linkState{speeds: map[string]*speedometer{}, order: map[string]int{}}
	limit := linkshare.FirstOnly
	if unlimited {
		limit = linkshare.Unlimited
	}
	opts.Limit = limit
	opts.OnUpdate = func(v linkshare.Visitor) { c.onVisitor(ls, v) }
	opts.Log = log.Printf
	opts.OnServer = func(connected bool) {
		ls.mu.Lock()
		ls.dto.Offline = !connected
		if connected && ls.share != nil {
			ls.dto.Codes = ls.share.CodesAvailable() // the server may have been updated
		}
		ls.mu.Unlock()
		c.emitLink(ls, true)
	}
	opts.OnCodeEnd = func(why linkshare.CodeEnd) {
		ls.mu.Lock()
		ls.dto.Code, ls.dto.CodeEnds = "", 0
		ls.dto.CodeEnded = c.T("links.codeEnded." + string(why))
		ls.mu.Unlock()
		c.emitLink(ls, true)
	}
	share, err := n.ShareLink(c.ctx, sources, opts)
	if err != nil {
		return LinkDTO{}, errors.New(c.T("links.createFailed", "error", c.friendlyServerError(err)))
	}
	dto := LinkDTO{
		ID: share.ID, URL: share.URL, Unlimited: unlimited, Replies: opts.AllowReplies, Ask: opts.Collect, Purpose: opts.Purpose,
		Files: []FileDTO{}, CreatedAt: time.Now().UnixMilli(),
		Codes: share.CodesAvailable(), CodePage: codePage(share.URL),
	}
	for _, s := range sources {
		dto.Files = append(dto.Files, FileDTO{Name: transfer.SafePath(s.Name), Size: s.Size})
		dto.Total += s.Size
	}
	if code, err := qr.Encode(share.URL, qr.M); err == nil {
		for y := 0; y < code.Size; y++ {
			var row strings.Builder
			for x := 0; x < code.Size; x++ {
				if code.Black(x, y) {
					row.WriteByte('1')
				} else {
					row.WriteByte('0')
				}
			}
			dto.QR = append(dto.QR, row.String())
		}
	}
	ls.dto, ls.share = dto, share

	c.lk.mu.Lock()
	if c.lk.links == nil {
		c.lk.links = map[string]*linkState{}
	}
	c.lk.links[dto.ID] = ls
	c.lk.mu.Unlock()
	c.emitLink(ls, true)

	go func() {
		<-share.Done()
		ls.mu.Lock()
		if ls.dto.Ended == "" {
			ls.dto.Ended = c.T("links.endedServer")
		}
		ls.mu.Unlock()
		c.emitLink(ls, true)
	}()
	return c.linkSnapshot(ls), nil
}

func (c *Core) onVisitor(ls *linkState, v linkshare.Visitor) {
	ls.mu.Lock()
	now := time.Now()
	i, ok := ls.order[v.Session]
	if !ok {
		i = len(ls.dto.Visitors)
		ls.order[v.Session] = i
		ls.dto.Visitors = append(ls.dto.Visitors, VisitorDTO{Session: v.Session, SeenAt: now.UnixMilli()})
	}
	sp := ls.speeds[v.Session]
	if sp == nil {
		sp = &speedometer{at: now}
		ls.speeds[v.Session] = sp
	}
	if dt := now.Sub(sp.at).Seconds(); dt >= 0.25 {
		r := float64(v.Done-sp.done) / dt
		if sp.rate == 0 {
			sp.rate = r
		} else {
			sp.rate = 0.7*sp.rate + 0.3*r
		}
		sp.at, sp.done = now, v.Done
	}
	vd := &ls.dto.Visitors[i]
	vd.Name, vd.Status, vd.Done, vd.Total = v.Name, string(v.Status), v.Done, v.Total
	vd.Error = visitorError(c, v)
	vd.Relayed = v.Relayed
	vd.GotFiles, vd.ReplyDone, vd.ReplyTotal = v.Downloaded, v.ReplyDone, v.ReplyTotal
	vd.SentFiles, vd.SentBytes = v.SentFiles, v.SentBytes
	vd.Speed = 0
	if v.Status == linkshare.Sending {
		vd.Speed = sp.rate
	}
	final := v.Status != linkshare.Sending && v.Status != linkshare.Replying
	ls.mu.Unlock()
	c.emitLink(ls, final)
}

func visitorError(c *Core, v linkshare.Visitor) string {
	switch v.Status {
	case linkshare.Failed:
		var ue *linkshare.UnreadableError
		if errors.As(v.Err, &ue) {
			return c.T("links.visitorCantRead", "name", ue.Name)
		}
		return c.T("links.visitorFailed")
	case linkshare.Cancelled:
		switch {
		case strings.Contains(v.Error, "receiver cancelled"):
			return c.T("links.visitorCancelled")
		case strings.Contains(v.Error, "receiver"):
			return c.T("links.visitorLeft")
		}
	}
	return ""
}

// emitLink pushes a link to the UI, at most every progressEvery unless now.
func (c *Core) emitLink(ls *linkState, now bool) {
	ls.mu.Lock()
	if ls.removed {
		ls.mu.Unlock()
		return
	}
	if !now && time.Since(ls.emitted) < progressEvery {
		if !ls.pendingE {
			ls.pendingE = true
			time.AfterFunc(progressEvery, func() {
				ls.mu.Lock()
				ls.pendingE = false
				ls.mu.Unlock()
				c.emitLink(ls, true)
			})
		}
		ls.mu.Unlock()
		return
	}
	ls.emitted = time.Now()
	ls.mu.Unlock()
	c.emit("link:update", c.linkSnapshot(ls))
}

func (c *Core) linkSnapshot(ls *linkState) LinkDTO {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	d := ls.dto
	d.Visitors = append([]VisitorDTO{}, ls.dto.Visitors...) // [] not null for the UI
	return d
}

// ListLinks returns the open links, newest first.
func (c *Core) ListLinks() []LinkDTO {
	c.lk.mu.Lock()
	all := make([]*linkState, 0, len(c.lk.links))
	for _, ls := range c.lk.links {
		all = append(all, ls)
	}
	c.lk.mu.Unlock()
	out := make([]LinkDTO, len(all))
	for i, ls := range all {
		out[i] = c.linkSnapshot(ls)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

// StopLink closes a link (cancelling downloads in progress) and forgets it.
func (c *Core) StopLink(id string) {
	c.lk.mu.Lock()
	ls := c.lk.links[id]
	delete(c.lk.links, id)
	c.lk.mu.Unlock()
	if ls == nil {
		return
	}
	// Mark it first: stopping wakes the link's own goroutines, and an update
	// from them after link:removed would bring the card back, unremovable.
	ls.mu.Lock()
	ls.removed = true
	ls.mu.Unlock()
	ls.share.Stop()
	c.emit("link:removed", id)
}

// SetLinkUnlimited switches a link between the first person only and
// anyone with the link.
func (c *Core) SetLinkUnlimited(id string, unlimited bool) {
	c.lk.mu.Lock()
	ls := c.lk.links[id]
	c.lk.mu.Unlock()
	if ls == nil {
		return
	}
	l := linkshare.FirstOnly
	if unlimited {
		l = linkshare.Unlimited
	}
	ls.share.SetLimit(l)
	ls.mu.Lock()
	ls.dto.Unlimited = unlimited
	ls.mu.Unlock()
	c.emitLink(ls, true)
}

// SetLinkReplies turns files sent back through a link on or off.
func (c *Core) SetLinkReplies(id string, on bool) {
	c.lk.mu.Lock()
	ls := c.lk.links[id]
	c.lk.mu.Unlock()
	if ls == nil {
		return
	}
	ls.share.SetReplies(on)
	ls.mu.Lock()
	ls.dto.Replies = on
	ls.mu.Unlock()
	c.emitLink(ls, true)
}

// codePage is the address people type to enter a link's code: the page's own,
// without what a browser fills in. Not just the host, though our server sends
// / on to /r/: a proxy in front of it may only forward /r/.
func codePage(linkURL string) string {
	u, err := url.Parse(linkURL)
	if err != nil {
		return ""
	}
	page := u.Host + strings.TrimSuffix(path.Dir(u.Path), "/") + "/"
	if u.Scheme != "https" || u.Port() != "" {
		page = u.Scheme + "://" + page // a browser would guess wrong
	}
	return page
}

// NewLinkCode gives a link a short code to type on the server's page, in
// place of any it has.
func (c *Core) NewLinkCode(id string) error {
	c.lk.mu.Lock()
	ls := c.lk.links[id]
	c.lk.mu.Unlock()
	if ls == nil {
		return nil
	}
	_, _, err := ls.share.NewCode(c.ctx)
	// Shown is what the link has now: a failed request may have ended the old
	// code, and a new one can end before we get here (OnCodeEnd says why).
	ls.mu.Lock()
	ls.dto.Code, ls.dto.CodeEnds = "", 0
	if code, ends := ls.share.Code(); code != "" {
		ls.dto.Code, ls.dto.CodeEnds, ls.dto.CodeEnded = code, ends.UnixMilli(), ""
	}
	ls.mu.Unlock()
	c.emitLink(ls, true)
	if errors.Is(err, linkshare.ErrNoCodes) {
		return c.errT("links.codeUnsupported")
	}
	if err != nil {
		return c.errT("links.codeFailed")
	}
	return nil
}

// StopLinkCode ends a link's code; the link itself carries on.
func (c *Core) StopLinkCode(id string) {
	c.lk.mu.Lock()
	ls := c.lk.links[id]
	c.lk.mu.Unlock()
	if ls == nil {
		return
	}
	ls.share.StopCode()
	ls.mu.Lock()
	ls.dto.Code, ls.dto.CodeEnds, ls.dto.CodeEnded = "", 0, ""
	ls.mu.Unlock()
	c.emitLink(ls, true)
}

// CancelLinkVisitor stops sending to one person.
func (c *Core) CancelLinkVisitor(id, session string) {
	c.lk.mu.Lock()
	ls := c.lk.links[id]
	c.lk.mu.Unlock()
	if ls != nil {
		ls.share.CancelVisitor(session)
	}
}

// stopLinks closes every link (the app is quitting).
func (c *Core) stopLinks() {
	c.lk.mu.Lock()
	all := c.lk.links
	c.lk.links = nil
	c.lk.mu.Unlock()
	for _, ls := range all {
		ls.share.Stop()
	}
}
