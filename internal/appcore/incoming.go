package appcore

import (
	"context"
	"errors"
	"log"
	"sort"
	"time"

	"TropicalPeer/internal/peers"
	"TropicalPeer/internal/protocol"
	"TropicalPeer/internal/transfer"
)

// offerTimeout is how long an "accept these files?" prompt stays open.
const offerTimeout = 3 * time.Minute

// OfferDTO is an incoming offer waiting for the user, pushed as "offer:new".
type OfferDTO struct {
	ID        string    `json:"id"`
	PeerID    string    `json:"peerId"`
	PeerName  string    `json:"peerName"`
	Files     []FileDTO `json:"files"`
	Total     int64     `json:"total"`
	SaveDir   string    `json:"saveDir"`
	ExpiresAt int64     `json:"expiresAt"` // unix ms; 0 = waits as long as the other side does
	Note      string    `json:"note"`      // the sender's words with the files
	FromLink  bool      `json:"fromLink"`  // someone who opened a share link, not a paired device
	// VisitorNote: who someone on a link says they are. Plain words that
	// prove nothing, kept apart from a paired device's Note.
	VisitorNote string `json:"visitorNote"`
}

// OfferClosed tells the frontend a prompt went away, as "offer:closed".
// Reason is empty when it was answered: maybe somewhere else than the
// window showing it, such as a phone notification's Accept button.
type OfferClosed struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

type pendingOffer struct {
	dto      OfferDTO
	decision chan bool
}

func incomingKey(peerID, transferID string) string { return peerID + "/" + transferID }

// onOffer runs on the node's goroutine and blocks until the user answers,
// the sender gives up, or the prompt expires.
func (c *Core) onOffer(ctx context.Context, peer peers.Peer, offer protocol.Offer) bool {
	accept, _ := c.askOffer(ctx, OfferDTO{
		ID:       transfer.NewTransferID(),
		PeerID:   peer.ID,
		PeerName: peer.Name,
		Files:    toFileDTOs(offer.Files),
		Total:    offer.TotalSize(),
		SaveDir:  c.saveDirFor(peer),
		Note:     offer.Note,
	}, offerTimeout)
	return accept
}

// askOffer shows an offer and waits for the answer, for at most wait
// (0 = until ctx ends). expired says nobody answered in time.
func (c *Core) askOffer(ctx context.Context, dto OfferDTO, wait time.Duration) (accept, expired bool) {
	var timeout <-chan time.Time
	if wait > 0 {
		dto.ExpiresAt = time.Now().Add(wait).UnixMilli()
		timer := time.NewTimer(wait)
		defer timer.Stop()
		timeout = timer.C
	}
	po := &pendingOffer{dto: dto, decision: make(chan bool, 1)}
	c.mu.Lock()
	c.offers[po.dto.ID] = po
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.offers, po.dto.ID)
		c.mu.Unlock()
	}()

	c.emit("offer:new", po.dto)

	select {
	case accept := <-po.decision:
		c.emit("offer:closed", OfferClosed{ID: po.dto.ID})
		return accept, false
	case <-ctx.Done():
		// Someone on a link may have cancelled, or just closed the page.
		gone := "offer.peerCancelled"
		if dto.FromLink {
			gone = "offer.linkLeft"
		}
		c.emit("offer:closed", OfferClosed{ID: po.dto.ID, Reason: c.T(gone, "name", dto.PeerName)})
	case <-timeout:
		c.emit("offer:closed", OfferClosed{ID: po.dto.ID, Reason: c.T("offer.timedOut", "name", dto.PeerName)})
		return false, true
	}
	return false, false
}

// RespondOffer accepts or declines an incoming offer.
func (c *Core) RespondOffer(id string, accept bool) error {
	c.mu.RLock()
	po, ok := c.offers[id]
	c.mu.RUnlock()
	if !ok {
		return c.errT("offer.gone")
	}
	select {
	case po.decision <- accept:
	default: // already answered
	}
	return nil
}

// ListOffers returns the offers waiting for an answer, oldest first.
func (c *Core) ListOffers() []OfferDTO {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]OfferDTO, 0, len(c.offers))
	for _, po := range c.offers {
		out = append(out, po.dto)
	}
	sortOffers(out)
	return out
}

func (c *Core) onAccepted(peer peers.Peer, offer protocol.Offer, saveDir string, relayed bool, cancel, pause func()) {
	key := incomingKey(peer.ID, offer.TransferID)
	c.mu.Lock()
	st := c.incoming[key]
	if st == nil {
		st = c.stopped[key]
	}
	if st != nil {
		// The sender picked an interrupted transfer up again: carry on in
		// the same row.
		delete(c.stopped, key)
		d := &st.dto
		d.PeerName, d.SaveDir, d.Relayed, d.Upgraded = peer.Name, saveDir, relayed, false
		d.Status, d.Error, d.EndedAt, d.Speed, d.Saved, d.PausedByPeer, d.CanResume = StatusReceiving, "", 0, 0, nil, false, false
		st.cancel, st.pause, st.lastAt, st.cancelled = cancel, pause, time.Time{}, false
		c.transfers[d.ID] = st
		c.incoming[key] = st
		c.mu.Unlock()
		c.emitTransfer(st)
		return
	}
	c.mu.Unlock()
	st = &transferState{
		dto: TransferDTO{
			ID:        transfer.NewTransferID(),
			PeerID:    peer.ID,
			PeerName:  peer.Name,
			Direction: string(transfer.Receiving),
			Status:    StatusReceiving,
			Files:     toFileDTOs(offer.Files),
			Total:     offer.TotalSize(),
			SaveDir:   saveDir,
			Relayed:   relayed,
			StartedAt: time.Now().UnixMilli(),
			Note:      offer.Note,
		},
		cancel:   cancel,
		pause:    pause,
		remoteID: offer.TransferID,
	}
	c.mu.Lock()
	c.transfers[st.dto.ID] = st
	c.incoming[incomingKey(peer.ID, offer.TransferID)] = st
	c.mu.Unlock()
	c.emitTransfer(st)
}

func (c *Core) onIncomingProgress(peer peers.Peer, p transfer.Progress) {
	st := c.incomingState(peer.ID, p.TransferID)
	if st == nil {
		return
	}
	c.updateProgress(st, func(d *TransferDTO) { applyProgress(st, d, p) })
}

func (c *Core) onReceived(peer peers.Peer, offer protocol.Offer, files []transfer.Result, err error) {
	st := c.incomingState(peer.ID, offer.TransferID)
	if st == nil {
		return // declined before it started; nothing to show
	}
	key := incomingKey(peer.ID, offer.TransferID)
	paused := errors.Is(err, transfer.ErrPaused) || transfer.IsPausedByPeer(err)
	interrupted := err != nil && !errors.Is(err, context.Canceled) && !transfer.IsCancelledByPeer(err) && !errors.Is(err, transfer.ErrCorrupted)
	c.mu.Lock()
	delete(c.incoming, key)
	if interrupted {
		c.stopped[key] = st
	}
	c.mu.Unlock()

	defer func() {
		d := c.snapshot(st)
		log.Printf("transfer %s: receive from %s ended %s (paused by peer %v, relayed %v): %s", d.ID, d.PeerName, d.Status, d.PausedByPeer, d.Relayed, transfer.Describe(err))
	}()
	c.updateTransfer(st, func(d *TransferDTO) {
		d.EndedAt = time.Now().UnixMilli()
		d.Speed = 0
		for _, f := range files {
			d.Saved = append(d.Saved, f.Path)
		}
		switch {
		case err == nil:
			d.Status, d.Done = StatusDone, d.Total
		case paused:
			d.Status, d.PausedByPeer = StatusPaused, transfer.IsPausedByPeer(err)
		case errors.Is(err, context.Canceled):
			d.Status = StatusCancelled
		case transfer.IsCancelledByPeer(err):
			d.Status, d.Error = StatusFailed, c.T("transfer.peerCancelled", "name", d.PeerName)
		case interrupted:
			d.Status, d.Error, d.CanResume = StatusFailed, c.T("transfer.willResume", "name", d.PeerName), true
		default:
			d.Status, d.Error = StatusFailed, c.friendlyTransferError(err)
		}
	})
	c.cancelIfAsked(st)
}

func (c *Core) incomingState(peerID, transferID string) *transferState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.incoming[incomingKey(peerID, transferID)]
}

func (c *Core) saveDirFor(p peers.Peer) string {
	if p.SaveDir != "" {
		return p.SaveDir
	}
	return c.n().Settings().DownloadDir
}

func toFileDTOs(files []protocol.FileInfo) []FileDTO {
	out := make([]FileDTO, len(files))
	for i, f := range files {
		out[i] = FileDTO{Name: transfer.SafePath(f.Name), Size: f.Size}
	}
	return out
}

// onPathChanged notes an incoming transfer moving to another connection.
func (c *Core) onPathChanged(peer peers.Peer, transferID string, relayed bool) {
	st := c.incomingState(peer.ID, transferID)
	if st == nil {
		return
	}
	c.updateTransfer(st, func(d *TransferDTO) {
		if d.Relayed && !relayed {
			d.Upgraded = true
		}
		d.Relayed = relayed
	})
}

func sortOffers(o []OfferDTO) {
	// Those that run out first; the ones that can wait go last.
	at := func(x OfferDTO) int64 {
		if x.ExpiresAt == 0 {
			return 1<<63 - 1
		}
		return x.ExpiresAt
	}
	sort.Slice(o, func(i, j int) bool { return at(o[i]) < at(o[j]) })
}
