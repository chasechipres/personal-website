package trades

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"
)

// flakyNotifier fails while down is set, and records what it announced.
type flakyNotifier struct {
	mu    sync.Mutex
	down  bool
	ids   []int64
	tries int
}

func (n *flakyNotifier) TradeStored(_ context.Context, id int64, _ Trade) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.tries++
	if n.down {
		return errors.New("redis down")
	}
	n.ids = append(n.ids, id)
	return nil
}

func (n *flakyNotifier) set(down bool) { n.mu.Lock(); n.down = down; n.mu.Unlock() }

func (n *flakyNotifier) state() ([]int64, int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.ids), n.tries
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting: %s", what)
}

func newTestAnnouncer(ctx context.Context, n Notifier) *Announcer {
	a := NewAnnouncer(ctx, n, slog.New(slog.DiscardHandler))
	a.min, a.max = 5*time.Millisecond, 20*time.Millisecond
	return a
}

func TestAnnouncerRetriesInOrderAfterAnOutage(t *testing.T) {
	n := &flakyNotifier{}
	a := newTestAnnouncer(t.Context(), n)
	send := func(id int64) {
		if err := a.TradeStored(t.Context(), id, validOption()); err != nil {
			t.Fatal(err)
		}
	}
	send(1)
	n.set(true)
	send(2)
	send(3)
	send(4)
	eventually(t, "a few failed tries", func() bool { _, tries := n.state(); return tries >= 4 })
	if ids, _ := n.state(); !slices.Equal(ids, []int64{1}) {
		t.Fatalf("announced %v while down", ids)
	}
	n.set(false)
	eventually(t, "the waiting trades", func() bool { ids, _ := n.state(); return len(ids) == 4 })
	eventually(t, "an empty queue", func() bool { a.mu.Lock(); defer a.mu.Unlock(); return len(a.pending) == 0 })
	send(5) // back to announcing directly

	// A second outage starts a new round of retries.
	n.set(true)
	send(6)
	n.set(false)
	eventually(t, "the trade from the second outage", func() bool { ids, _ := n.state(); return len(ids) == 6 })
	if ids, _ := n.state(); !slices.Equal(ids, []int64{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("announced %v, want each trade once, in order", ids)
	}
}

func TestAnnouncerQueueIsBounded(t *testing.T) {
	n := &flakyNotifier{down: true}
	a := newTestAnnouncer(t.Context(), n)
	for id := int64(1); id <= maxPending+5; id++ {
		_ = a.TradeStored(t.Context(), id, validOption())
	}
	a.mu.Lock()
	got, oldest := len(a.pending), a.pending[0].id
	a.mu.Unlock()
	if got != maxPending || oldest != 6 {
		t.Fatalf("%d waiting from id %d, want %d from id 6", got, oldest, maxPending)
	}
}

func TestAnnouncerStopsOnShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	n := &flakyNotifier{down: true}
	a := newTestAnnouncer(ctx, n)
	_ = a.TradeStored(t.Context(), 1, validOption())
	eventually(t, "a retry", func() bool { _, tries := n.state(); return tries >= 2 })
	cancel()
	time.Sleep(50 * time.Millisecond) // longer than the longest wait between tries
	_, before := n.state()
	time.Sleep(50 * time.Millisecond)
	if _, after := n.state(); after != before {
		t.Fatal("still retrying after shutdown")
	}
}
