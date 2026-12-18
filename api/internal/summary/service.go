package summary

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/chasechipres/personal-website/api/internal/httpx"
)

// Cache stores computed summaries. Generation returns a counter that goes up whenever a new
// trade arrives for the mode; cached summaries are keyed by it, so a new trade makes the old
// entry unreachable at once and a summary computed from older data can never be served as new.
type Cache interface {
	Generation(ctx context.Context, mode string) (string, error)
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, val []byte, ttl time.Duration) error
}

// FillsFunc loads every fill for a mode in the order they happened.
type FillsFunc func(ctx context.Context, mode string) ([]Fill, error)

// Service computes summaries and caches them. Cache may be nil (no Redis): every request then
// computes from the database.
type Service struct {
	Fills FillsFunc
	Cache Cache
	// TTL bounds how long an entry lives even if no trade arrives. Default 10 minutes.
	TTL time.Duration
	Log *slog.Logger
	Now func() time.Time

	mu       sync.Mutex
	inflight map[string]*call
}

type call struct {
	done chan struct{}
	val  []byte
	err  error
}

// Get returns the summary for mode as JSON, and whether it came from the cache.
func (s *Service) Get(ctx context.Context, mode string) ([]byte, bool, error) {
	key := "summary:v1:" + mode
	if s.Cache != nil {
		gen, err := s.Cache.Generation(ctx, mode)
		if err == nil {
			key += ":" + gen
			if val, ok, err := s.Cache.Get(ctx, key); err == nil && ok {
				return val, true, nil
			} else if err != nil {
				s.log().WarnContext(ctx, "summary cache read", "err", err)
			}
		} else {
			// Redis is down: still answer, from the database.
			s.log().WarnContext(ctx, "summary cache generation", "err", err)
		}
	}
	val, err := s.once(ctx, key, mode)
	return val, false, err
}

// once makes sure that when many requests miss the cache together (every dashboard refetching
// right after a new trade), only one of them queries the database and the rest wait for it.
func (s *Service) once(ctx context.Context, key, mode string) ([]byte, error) {
	s.mu.Lock()
	if c, ok := s.inflight[key]; ok {
		s.mu.Unlock()
		select {
		case <-c.done:
			return c.val, c.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if s.inflight == nil {
		s.inflight = map[string]*call{}
	}
	c := &call{done: make(chan struct{})}
	s.inflight[key] = c
	s.mu.Unlock()

	// Detach from the first caller's request so its disconnect doesn't fail everyone waiting.
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	c.val, c.err = s.compute(cctx, key, mode)

	s.mu.Lock()
	delete(s.inflight, key)
	s.mu.Unlock()
	close(c.done)
	return c.val, c.err
}

func (s *Service) compute(ctx context.Context, key, mode string) ([]byte, error) {
	fills, err := s.Fills(ctx, mode)
	if err != nil {
		return nil, err
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	val, err := json.Marshal(Compute(mode, fills, now()))
	if err != nil {
		return nil, err
	}
	if s.Cache != nil {
		ttl := s.TTL
		if ttl <= 0 {
			ttl = 10 * time.Minute
		}
		if err := s.Cache.Set(ctx, key, val, ttl); err != nil {
			s.log().WarnContext(ctx, "summary cache write", "err", err)
		}
	}
	return val, nil
}

func (s *Service) log() *slog.Logger {
	if s.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.Log
}

// Handler serves GET /api/summary?mode=paper|live (paper by default).
func (s *Service) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mode := r.URL.Query().Get("mode")
		if mode == "" {
			mode = "paper"
		}
		if mode != "paper" && mode != "live" {
			httpx.WriteError(w, http.StatusBadRequest, "mode must be paper or live")
			return
		}
		val, hit, err := s.Get(r.Context(), mode)
		if err != nil {
			s.log().ErrorContext(r.Context(), "summary", "mode", mode, "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "could not load the summary")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// Public and safe to share briefly: a few seconds of edge or browser caching is fine.
		w.Header().Set("Cache-Control", "public, max-age=5")
		if hit {
			w.Header().Set("X-Cache", "hit")
		} else {
			w.Header().Set("X-Cache", "miss")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(append(val, '\n'))
	})
}
