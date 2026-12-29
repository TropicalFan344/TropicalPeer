package node

import (
	"context"
	"testing"
	"time"
)

// One lost probe must not leave the router type unknown.
func TestProbeSentAgainWhenLost(t *testing.T) {
	sent := 0
	if !probeUntil(context.Background(), func() { sent++ }, func() bool { return sent >= 2 }) {
		t.Fatal("gave up after one probe")
	}
	start := time.Now()
	if probeUntil(context.Background(), func() {}, func() bool { return false }) {
		t.Fatal("reported an answer that never came")
	}
	if d := time.Since(start); d > probeAckWait+time.Second {
		t.Fatalf("took %s to give up", d)
	}
}
