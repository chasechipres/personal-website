package summary

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 18, 14, 30, 0, 0, time.UTC)

func fill(inst, side string, qty, price float64, mult, minute int) Fill {
	return Fill{Instrument: inst, Side: side, Quantity: qty, Price: price, Multiplier: mult, FilledAt: t0.Add(time.Duration(minute) * time.Minute)}
}

func ptr(f float64) *float64 { return &f }

func eq(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func TestCompute(t *testing.T) {
	cases := []struct {
		name          string
		fills         []Fill
		closed, open  int
		winRate, retP *float64
	}{
		{"nothing", nil, 0, 0, nil, nil},
		{"only opens", []Fill{fill("NVDA", "buy", 10, 100, 1, 0)}, 0, 1, nil, nil},
		{
			// Buy 10 at 100, sell 10 at 110: +100 on a 1000 basis.
			"stock round trip", []Fill{fill("NVDA", "buy", 10, 100, 1, 0), fill("NVDA", "sell", 10, 110, 1, 1)},
			1, 0, ptr(1), ptr(10),
		},
		{
			// FIFO: the sell of 15 closes the 10 at 100 then 5 of the lot at 120.
			// P&L = 10*(110-100) + 5*(110-120) = 50 on basis 1000+600 = 1600 → 3.13%.
			"partial close across lots", []Fill{
				fill("AAPL", "buy", 10, 100, 1, 0), fill("AAPL", "buy", 10, 120, 1, 1), fill("AAPL", "sell", 15, 110, 1, 2),
			},
			1, 1, ptr(1), ptr(3.13),
		},
		{
			// Options use the multiplier: 2 contracts bought at 3.45, sold at 2.00.
			"option loss", []Fill{
				fill("NVDA 2026-12-24 200C", "buy", 2, 3.45, 100, 0), fill("NVDA 2026-12-24 200C", "sell", 2, 2, 100, 5),
			},
			1, 0, ptr(0), ptr(-42.03),
		},
		{
			// Sell first (short), buy back lower: a win.
			"short", []Fill{fill("TSLA", "sell", 5, 200, 1, 0), fill("TSLA", "buy", 5, 180, 1, 1)},
			1, 0, ptr(1), ptr(10),
		},
		{
			// A sell bigger than the long flips to short; the flip opens a new lot.
			"flip", []Fill{fill("AMD", "buy", 5, 100, 1, 0), fill("AMD", "sell", 8, 90, 1, 1)},
			1, 1, ptr(0), ptr(-10),
		},
		{
			"two instruments, one win one loss", []Fill{
				fill("A", "buy", 1, 100, 1, 0), fill("B", "buy", 1, 100, 1, 1),
				fill("A", "sell", 1, 150, 1, 2), fill("B", "sell", 1, 90, 1, 3),
			},
			2, 0, ptr(0.5), ptr(20),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Compute("paper", c.fills, t0)
			if s.Trades != len(c.fills) || s.ClosedTrades != c.closed || s.OpenPositions != c.open {
				t.Fatalf("counts: trades %d closed %d open %d", s.Trades, s.ClosedTrades, s.OpenPositions)
			}
			if !eq(s.WinRate, c.winRate) || !eq(s.RealizedReturnPct, c.retP) {
				t.Fatalf("win rate %v return %v", deref(s.WinRate), deref(s.RealizedReturnPct))
			}
		})
	}
}

func deref(f *float64) any {
	if f == nil {
		return nil
	}
	return *f
}

func TestSummaryHasNoDollarFields(t *testing.T) {
	b, _ := json.Marshal(Compute("paper", []Fill{fill("A", "buy", 3, 100, 1, 0), fill("A", "sell", 3, 120, 1, 1)}, t0))
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	allowed := map[string]bool{"mode": true, "trades": true, "closed_trades": true, "open_positions": true,
		"win_rate": true, "realized_return_pct": true, "last_trade_at": true, "computed_at": true}
	for k := range m {
		if !allowed[k] {
			t.Fatalf("summary has field %q: only normalized values may be public", k)
		}
	}
}

type memCache struct {
	mu   sync.Mutex
	gen  map[string]int
	vals map[string][]byte
	fail error
}

func newMemCache() *memCache { return &memCache{gen: map[string]int{}, vals: map[string][]byte{}} }

func (m *memCache) Generation(ctx context.Context, mode string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return strconv.Itoa(m.gen[mode]), m.fail
}

func (m *memCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.vals[key]
	return v, ok, m.fail
}

func (m *memCache) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail == nil {
		m.vals[key] = val
	}
	return m.fail
}

func (m *memCache) bump(mode string) {
	m.mu.Lock()
	m.gen[mode]++
	m.mu.Unlock()
}

func countingFills(n *atomic.Int32, delay time.Duration) FillsFunc {
	return func(ctx context.Context, mode string) ([]Fill, error) {
		n.Add(1)
		time.Sleep(delay)
		return []Fill{fill("A", "buy", 1, 100, 1, 0)}, nil
	}
}

func TestServiceCachesUntilANewTrade(t *testing.T) {
	var queries atomic.Int32
	c := newMemCache()
	s := &Service{Fills: countingFills(&queries, 0), Cache: c}
	ctx := context.Background()

	if _, hit, _ := s.Get(ctx, "paper"); hit {
		t.Fatal("first read was a hit")
	}
	if _, hit, _ := s.Get(ctx, "paper"); !hit {
		t.Fatal("second read missed the cache")
	}
	if queries.Load() != 1 {
		t.Fatalf("%d queries, want 1", queries.Load())
	}
	c.bump("paper") // a new paper trade
	if _, hit, _ := s.Get(ctx, "paper"); hit {
		t.Fatal("read after a new trade was served from the cache")
	}
	if _, hit, _ := s.Get(ctx, "live"); hit {
		t.Fatal("live shares paper's cache entry")
	}
	if queries.Load() != 3 {
		t.Fatalf("%d queries, want 3", queries.Load())
	}
}

func TestServiceQueriesOnceForAStampede(t *testing.T) {
	var queries atomic.Int32
	s := &Service{Fills: countingFills(&queries, 50*time.Millisecond), Cache: newMemCache()}
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := s.Get(context.Background(), "paper"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if queries.Load() != 1 {
		t.Fatalf("200 concurrent misses ran %d queries, want 1", queries.Load())
	}
}

func TestServiceWorksWithoutRedis(t *testing.T) {
	var queries atomic.Int32
	c := newMemCache()
	c.fail = errors.New("connection refused")
	for _, cache := range []Cache{c, nil} {
		s := &Service{Fills: countingFills(&queries, 0), Cache: cache}
		if v, _, err := s.Get(context.Background(), "paper"); err != nil || len(v) == 0 {
			t.Fatalf("cache %v: %v", cache, err)
		}
	}
}

func TestHandler(t *testing.T) {
	var queries atomic.Int32
	s := &Service{Fills: countingFills(&queries, 0), Cache: newMemCache(), Now: func() time.Time { return t0 }}
	h := s.Handler()

	get := func(q string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/summary"+q, nil))
		return rec
	}
	if rec := get("?mode=both"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad mode: %d", rec.Code)
	}
	first, second := get(""), get("?mode=paper")
	if first.Code != 200 || first.Header().Get("X-Cache") != "miss" || second.Header().Get("X-Cache") != "hit" {
		t.Fatalf("codes %d, cache %q then %q", first.Code, first.Header().Get("X-Cache"), second.Header().Get("X-Cache"))
	}
	if first.Body.String() != second.Body.String() {
		t.Fatal("cached body differs")
	}
	var got Summary
	if err := json.Unmarshal(first.Body.Bytes(), &got); err != nil || got.Mode != "paper" || got.Trades != 1 {
		t.Fatalf("body %s: %v", first.Body, err)
	}

	s.Fills = func(context.Context, string) ([]Fill, error) { return nil, errors.New("pq: secret detail") }
	s.Cache = nil
	if rec := get("?mode=live"); rec.Code != 500 || rec.Body.String() != "{\"error\":\"could not load the summary\"}\n" {
		t.Fatalf("db error: %d %s", rec.Code, rec.Body)
	}
}
