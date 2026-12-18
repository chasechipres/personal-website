package rdb

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/chasechipres/personal-website/api/internal/live"
	"github.com/chasechipres/personal-website/api/internal/trades"
)

// These tests need a Redis to talk to. CI runs one; locally:
//
//	docker run --rm -d -p 6379:6379 redis:8-alpine
//	TEST_REDIS_URL=redis://127.0.0.1:6379/15 go test ./internal/rdb/
func open(t *testing.T) *Redis {
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("TEST_REDIS_URL not set")
	}
	r, err := Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	if err := r.c.FlushDB(context.Background()).Err(); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCacheAndGeneration(t *testing.T) {
	r := open(t)
	ctx := context.Background()
	if g, err := r.Generation(ctx, "paper"); err != nil || g != "0" {
		t.Fatalf("fresh generation %q %v", g, err)
	}
	if _, ok, err := r.Get(ctx, "nope"); ok || err != nil {
		t.Fatalf("missing key: ok=%v err=%v", ok, err)
	}
	if err := r.Set(ctx, "k", []byte(`{"a":1}`), time.Minute); err != nil {
		t.Fatal(err)
	}
	if v, ok, err := r.Get(ctx, "k"); !ok || err != nil || string(v) != `{"a":1}` {
		t.Fatalf("get: %q %v %v", v, ok, err)
	}
	if ttl := r.c.TTL(ctx, "k").Val(); ttl <= 0 || ttl > time.Minute {
		t.Fatalf("ttl %v", ttl)
	}
}

func TestTradeStoredBumpsGenerationAndReachesTheHub(t *testing.T) {
	r := open(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	hub := live.NewHub(10, 0, 8)
	c, _ := hub.Subscribe("test")
	go r.Listen(ctx, hub, slog.New(slog.DiscardHandler))
	// Wait for the subscription before publishing: pub/sub doesn't keep messages for later.
	for r.c.PubSubNumSub(ctx, Channel).Val()[Channel] == 0 {
		time.Sleep(10 * time.Millisecond)
	}

	tr := trades.Trade{Instrument: "NVDA 2026-12-24 200C", Symbol: "NVDA", Asset: "option", Side: "buy",
		Quantity: 2, Price: 3.45, Multiplier: 100, FilledAt: time.Date(2026, 12, 18, 14, 59, 0, 0, time.UTC), Mode: "paper"}
	if err := r.TradeStored(ctx, 7, tr); err != nil {
		t.Fatal(err)
	}
	if g, _ := r.Generation(ctx, "paper"); g != "1" {
		t.Fatalf("paper generation %q after a trade", g)
	}
	if g, _ := r.Generation(ctx, "live"); g != "0" {
		t.Fatalf("live generation %q after a paper trade", g)
	}

	select {
	case e := <-c.C:
		if e.ID != 7 || e.Name != "trade" {
			t.Fatalf("event %+v", e)
		}
		var got map[string]any
		if err := json.Unmarshal(e.Data, &got); err != nil {
			t.Fatal(err)
		}
		// Size and price stay private.
		for _, k := range []string{"quantity", "price", "multiplier"} {
			if _, ok := got[k]; ok {
				t.Fatalf("event includes %q: %s", k, e.Data)
			}
		}
		if got["instrument"] != "NVDA 2026-12-24 200C" || got["side"] != "buy" {
			t.Fatalf("event %s", e.Data)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event reached the hub")
	}
}
