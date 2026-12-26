package trades

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// maxPending caps how many trades wait for Redis to come back. Past it the oldest is given up:
// it stays in Postgres, it just never appears as a live event.
const maxPending = 1000

// Announcer is a Notifier that doesn't give up. fine-print sees a 201 as soon as a trade is stored,
// so it never sends that trade again: if announcing it fails (a Redis hiccup), nothing else would
// ever announce it. Announcer keeps such trades in memory, in order, and retries in the background.
type Announcer struct {
	ctx      context.Context
	next     Notifier
	log      *slog.Logger
	min, max time.Duration // wait between tries: min, doubling up to max

	mu      sync.Mutex
	pending []announcement
}

type announcement struct {
	id int64
	t  Trade
}

// NewAnnouncer wraps next. Retries stop when ctx ends.
func NewAnnouncer(ctx context.Context, next Notifier, log *slog.Logger) *Announcer {
	return &Announcer{ctx: ctx, next: next, log: log, min: 500 * time.Millisecond, max: 30 * time.Second}
}

// TradeStored implements Notifier. It returns nil once the trade is announced or queued.
func (a *Announcer) TradeStored(ctx context.Context, id int64, t Trade) error {
	a.mu.Lock()
	waiting := len(a.pending) > 0
	a.mu.Unlock()
	// With older trades still waiting, join the queue so events keep their order.
	if !waiting {
		err := a.next.TradeStored(ctx, id, t)
		if err == nil {
			return nil
		}
		a.log.ErrorContext(ctx, "announce trade failed, will retry", "id", id, "err", err)
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.pending) == maxPending {
		a.log.ErrorContext(ctx, "too many trades waiting to be announced, dropping the oldest", "id", a.pending[0].id)
		a.pending = a.pending[1:]
	}
	a.pending = append(a.pending, announcement{id, t})
	if len(a.pending) == 1 {
		go a.drain()
	}
	return nil
}

// drain announces waiting trades, oldest first, until none are left. One runs at a time: it's
// started when the queue stops being empty and returns when it's empty again.
func (a *Announcer) drain() {
	wait := a.min
	for {
		select {
		case <-a.ctx.Done():
			a.mu.Lock()
			a.log.Warn("stopping with trades not announced", "count", len(a.pending))
			a.mu.Unlock()
			return
		case <-time.After(wait):
		}
		for {
			a.mu.Lock()
			head := a.pending[0]
			a.mu.Unlock()

			ctx, cancel := context.WithTimeout(a.ctx, 2*time.Second)
			err := a.next.TradeStored(ctx, head.id, head.t)
			cancel()
			if err != nil {
				wait = min(wait*2, a.max)
				a.log.Warn("announce trade failed again", "id", head.id, "retry_in", wait.String(), "err", err)
				break
			}
			a.log.Info("announced a waiting trade", "id", head.id)
			wait = a.min

			a.mu.Lock()
			// The head may have been dropped for space while it was being announced.
			if len(a.pending) > 0 && a.pending[0].id == head.id {
				a.pending = a.pending[1:]
			}
			empty := len(a.pending) == 0
			a.mu.Unlock()
			if empty {
				return
			}
		}
	}
}
