package trades

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)

const token = "0123456789abcdef0123456789abcdef"

func validOption() Trade {
	return Trade{Instrument: "NVDA 2026-12-24 200C", Symbol: "NVDA", Asset: "option", Side: "buy",
		Quantity: 2, Price: 3.45, Multiplier: 100, FilledAt: now.Add(-time.Minute)}
}

func TestNormalizeAcceptsFinePrintKeys(t *testing.T) {
	for _, tr := range []Trade{
		validOption(),
		{Instrument: "NVDA 2026-12-24 200/210C", Symbol: "NVDA", Asset: "option", Side: "sell", Quantity: 1, Price: 4, Multiplier: 100, FilledAt: now},
		{Instrument: "BRK.B", Symbol: "BRK.B", Asset: "stock", Side: "buy", Quantity: 0.5, Price: 480.1, Multiplier: 1, FilledAt: now, Mode: "live"},
	} {
		if err := tr.Normalize(now); err != nil {
			t.Errorf("%s: %v", tr.Instrument, err)
		}
	}
	tr := validOption()
	_ = tr.Normalize(now)
	if tr.Mode != "paper" {
		t.Fatalf("mode should default to paper, got %q", tr.Mode)
	}
}

func TestNormalizeRejects(t *testing.T) {
	cases := map[string]func(*Trade){
		"bad side":            func(t *Trade) { t.Side = "short" },
		"zero quantity":       func(t *Trade) { t.Quantity = 0 },
		"negative price":      func(t *Trade) { t.Price = -1 },
		"huge quantity":       func(t *Trade) { t.Quantity = 2e6 },
		"bad asset":           func(t *Trade) { t.Asset = "crypto" },
		"symbol mismatch":     func(t *Trade) { t.Symbol = "AMD" },
		"bad contract":        func(t *Trade) { t.Instrument = "NVDA 200C" },
		"bad date":            func(t *Trade) { t.Instrument = "NVDA 2026-13-40 200C" },
		"option multiplier 1": func(t *Trade) { t.Multiplier = 1 },
		"future fill":         func(t *Trade) { t.FilledAt = now.Add(time.Hour) },
		"missing fill time":   func(t *Trade) { t.FilledAt = time.Time{} },
		"ancient fill":        func(t *Trade) { t.FilledAt = time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC) },
		"bad mode":            func(t *Trade) { t.Mode = "demo" },
		"lowercase symbol":    func(t *Trade) { t.Symbol = "nvda"; t.Instrument = "nvda 2026-12-24 200C" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			tr := validOption()
			mutate(&tr)
			if err := tr.Normalize(now); err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}
}

func TestHashIgnoresFormatting(t *testing.T) {
	a, b := validOption(), validOption()
	b.FilledAt = b.FilledAt.In(time.FixedZone("PT", -8*3600))
	_ = a.Normalize(now)
	_ = b.Normalize(now)
	if !bytes.Equal(a.Hash(), b.Hash()) {
		t.Fatal("same fill in another time zone should hash the same")
	}
	b.Price = 3.46
	if bytes.Equal(a.Hash(), b.Hash()) {
		t.Fatal("different price should hash differently")
	}
}

// memStore is an in-memory Store with the same rules as the Postgres one.
type memStore struct {
	mu   sync.Mutex
	rows map[string]memRow
	fail error
}

type memRow struct {
	r    Receipt
	hash string
}

func (m *memStore) Insert(_ context.Context, key string, hash []byte, _ Trade) (Receipt, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return Receipt{}, false, m.fail
	}
	if row, ok := m.rows[key]; ok {
		if row.hash != string(hash) {
			return Receipt{}, false, ErrKeyReused
		}
		return row.r, false, nil
	}
	r := Receipt{ID: int64(len(m.rows) + 1), IdempotencyKey: key, ReceivedAt: now}
	m.rows[key] = memRow{r, string(hash)}
	return r, true, nil
}

const body = `{"instrument":"NVDA 2026-12-24 200C","symbol":"NVDA","asset":"option","side":"buy",
	"quantity":2,"price":3.45,"multiplier":100,"filled_at":"2026-12-18T14:59:00Z"}`

func post(h http.Handler, hdr map[string]string, b string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/ingest/trades", strings.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "fill-1")
	for k, v := range hdr {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func newHandler(s Store, tok string) http.Handler {
	return Handler(s, tok, slog.New(slog.DiscardHandler), func() time.Time { return now }, nil)
}

type recNotifier struct {
	ids  []int64
	fail error
}

func (n *recNotifier) TradeStored(ctx context.Context, id int64, t Trade) error {
	n.ids = append(n.ids, id)
	return n.fail
}

func TestIngestNotifiesNewTradesOnly(t *testing.T) {
	for _, fail := range []error{nil, errors.New("redis down")} {
		s := &memStore{rows: map[string]memRow{}}
		n := &recNotifier{fail: fail}
		h := Handler(s, token, slog.New(slog.DiscardHandler), func() time.Time { return now }, n)
		for i := 0; i < 3; i++ { // one new trade, two retries
			if rec := post(h, nil, body); rec.Code != http.StatusCreated {
				t.Fatalf("fail=%v: %d %s", fail, rec.Code, rec.Body)
			}
		}
		if len(n.ids) != 1 || n.ids[0] != 1 {
			t.Fatalf("fail=%v: notified %v, want [1]", fail, n.ids)
		}
	}
}

func TestIngestStoresOnceAndReplays(t *testing.T) {
	s := &memStore{rows: map[string]memRow{}}
	h := newHandler(s, token)

	first := post(h, nil, body)
	if first.Code != http.StatusCreated {
		t.Fatalf("first: %d %s", first.Code, first.Body)
	}
	// Same trade, different spacing and key order: a retry, not a conflict.
	retry := post(h, nil, `{"symbol":"NVDA","instrument":"NVDA 2026-12-24 200C","asset":"option","side":"buy","quantity":2.0,"price":3.45,"multiplier":100,"filled_at":"2026-12-18T06:59:00-08:00"}`)
	if retry.Code != http.StatusCreated || retry.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("retry: %d replayed=%q", retry.Code, retry.Header().Get("Idempotent-Replayed"))
	}
	if retry.Body.String() != first.Body.String() {
		t.Fatalf("retry body differs:\n%s\n%s", first.Body, retry.Body)
	}
	if len(s.rows) != 1 {
		t.Fatalf("stored %d rows, want 1", len(s.rows))
	}

	changed := post(h, nil, strings.Replace(body, `"price":3.45`, `"price":9.99`, 1))
	if changed.Code != http.StatusUnprocessableEntity {
		t.Fatalf("reused key with a different trade: %d", changed.Code)
	}
}

func TestIngestRejects(t *testing.T) {
	s := &memStore{rows: map[string]memRow{}}
	h := newHandler(s, token)
	cases := []struct {
		name string
		hdr  map[string]string
		body string
		want int
	}{
		{"no token", map[string]string{"Authorization": ""}, body, 401},
		{"wrong token", map[string]string{"Authorization": "Bearer nope"}, body, 401},
		{"basic auth", map[string]string{"Authorization": "Basic " + token}, body, 401},
		{"no key", map[string]string{"Idempotency-Key": ""}, body, 400},
		{"bad key", map[string]string{"Idempotency-Key": "has spaces"}, body, 400},
		{"long key", map[string]string{"Idempotency-Key": strings.Repeat("k", 129)}, body, 400},
		{"not json", map[string]string{"Content-Type": "text/plain"}, body, 415},
		{"malformed", nil, `{"symbol":`, 400},
		{"unknown field", nil, strings.Replace(body, `"side"`, `"account_number":"1","side"`, 1), 400},
		{"two objects", nil, body + body, 400},
		{"array", nil, "[" + body + "]", 400},
		{"wrong type", nil, strings.Replace(body, `"quantity":2`, `"quantity":"2"`, 1), 400},
		{"invalid", nil, strings.Replace(body, `"buy"`, `"hold"`, 1), 422},
		{"too big", nil, `{"symbol":"` + strings.Repeat("A", MaxBody) + `"}`, 413},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := post(h, c.hdr, c.body)
			if rec.Code != c.want {
				t.Fatalf("got %d, want %d: %s", rec.Code, c.want, rec.Body)
			}
		})
	}
	if len(s.rows) != 0 {
		t.Fatalf("rejected requests stored %d rows", len(s.rows))
	}
}

func TestIngestOffWithoutToken(t *testing.T) {
	rec := post(newHandler(&memStore{rows: map[string]memRow{}}, ""), map[string]string{"Authorization": "Bearer "}, body)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestIngestStoreErrorHidesDetails(t *testing.T) {
	h := newHandler(&memStore{rows: map[string]memRow{}, fail: errors.New("password authentication failed for user x")}, token)
	rec := post(h, nil, body)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "password") {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}
