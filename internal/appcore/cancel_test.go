package appcore

import (
	"context"
	"testing"

	"TropicalPeer/internal/node"
	"TropicalPeer/internal/transfer"
)

// Cancel pressed before a pause has taken effect still cancels
// instead of leaving the row paused.
func TestCancelRightAfterPause(t *testing.T) {
	c := New(t.TempDir(), nil)
	ctx, stop := context.WithCancel(context.Background())
	stop() // nobody to tell
	c.ctx = ctx
	c.emitFn = (&recorder{}).emit
	n, err := node.New(t.TempDir(), node.Events{})
	if err != nil {
		t.Fatal(err)
	}
	c.node = n

	st := &transferState{dto: TransferDTO{ID: "s", Direction: string(transfer.Sending), Status: StatusSending}, cancel: func() {}}
	c.transfers["s"] = st
	c.CancelTransfer("s")
	c.finishSend(st, transfer.ErrPaused)
	if got := c.snapshot(st).Status; got != StatusCancelled {
		t.Fatalf("send ended %q", got)
	}

	// Without a cancel it stays paused.
	st2 := &transferState{dto: TransferDTO{ID: "p", Direction: string(transfer.Sending), Status: StatusSending}, cancel: func() {}}
	c.transfers["p"] = st2
	c.finishSend(st2, transfer.ErrPaused)
	if got := c.snapshot(st2).Status; got != StatusPaused {
		t.Fatalf("paused send ended %q", got)
	}
}
