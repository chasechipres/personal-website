package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/chasechipres/personal-website/api/internal/trades"
)

// These tests need a real Postgres. CI starts one; locally:
//
//	docker run -d --rm -p 127.0.0.1:55432:5432 -e POSTGRES_PASSWORD=test postgres:18-alpine
//	TEST_DATABASE_URL=postgres://postgres:test@127.0.0.1:55432/postgres?sslmode=disable go test ./...
func testDB(t *testing.T) *Postgres {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err := db.pool.Exec(ctx, "DROP TABLE IF EXISTS trades, schema_migrations"); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return db
}

func trade() trades.Trade {
	tr := trades.Trade{Instrument: "NVDA 2026-12-24 200C", Symbol: "NVDA", Asset: "option", Side: "buy",
		Quantity: 2, Price: 3.45, Multiplier: 100, FilledAt: time.Date(2026, 12, 18, 14, 59, 0, 0, time.UTC)}
	if err := tr.Normalize(time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)); err != nil {
		panic(err)
	}
	return tr
}

func count(t *testing.T, db *Postgres) int {
	t.Helper()
	var n int
	if err := db.pool.QueryRow(context.Background(), "SELECT count(*) FROM trades").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMigrateTwiceIsSafe(t *testing.T) {
	db := testDB(t)
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}

// Queries have a time limit, and Migrate, which lifts it for itself, puts it back.
func TestStatementTimeout(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	conns := db.pool.AcquireAllIdle(ctx) // includes the one Migrate just used
	if len(conns) == 0 {
		t.Fatal("no idle connection to check")
	}
	for _, c := range conns {
		var got string
		if err := c.QueryRow(ctx, "SHOW statement_timeout").Scan(&got); err != nil || got != "5s" {
			t.Errorf("statement_timeout %q, err %v, want 5s", got, err)
		}
		c.Release()
	}
}

func TestInsertOnce(t *testing.T) {
	db, ctx, tr := testDB(t), context.Background(), trade()

	first, created, err := db.Insert(ctx, "k1", tr.Hash(), tr)
	if err != nil || !created {
		t.Fatalf("first insert: created=%v err=%v", created, err)
	}
	again, created, err := db.Insert(ctx, "k1", tr.Hash(), tr)
	if err != nil || created {
		t.Fatalf("retry: created=%v err=%v", created, err)
	}
	if again != first {
		t.Fatalf("retry receipt %+v differs from original %+v", again, first)
	}

	other := tr
	other.Price = 9.99
	if _, _, err := db.Insert(ctx, "k1", other.Hash(), other); !errors.Is(err, trades.ErrKeyReused) {
		t.Fatalf("reused key: got %v", err)
	}
	if n := count(t, db); n != 1 {
		t.Fatalf("%d rows, want 1", n)
	}

	var price string
	if err := db.pool.QueryRow(ctx, "SELECT price::text FROM trades").Scan(&price); err != nil || price != "3.450000" {
		t.Fatalf("stored price %q, err %v", price, err)
	}
}

// Many identical requests at once, as a retrying client might send: exactly one row, one
// "created", and every caller gets the same receipt.
func TestInsertConcurrent(t *testing.T) {
	db, ctx, tr := testDB(t), context.Background(), trade()
	const n = 25
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		created  int
		receipts = map[trades.Receipt]bool{}
		errs     []error
	)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, c, err := db.Insert(ctx, "same-key", tr.Hash(), tr)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
				return
			}
			if c {
				created++
			}
			receipts[r] = true
		}()
	}
	wg.Wait()
	if len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	if created != 1 || len(receipts) != 1 {
		t.Fatalf("created=%d distinct receipts=%d, want 1 and 1", created, len(receipts))
	}
	if c := count(t, db); c != 1 {
		t.Fatalf("%d rows, want 1", c)
	}

	// Different keys at once all land.
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := db.Insert(ctx, fmt.Sprintf("key-%d", i), tr.Hash(), tr); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if c := count(t, db); c != n+1 {
		t.Fatalf("%d rows, want %d", c, n+1)
	}
}

func TestConstraintsBackUpValidation(t *testing.T) {
	db, ctx, tr := testDB(t), context.Background(), trade()
	tr.Side = "hold" // skips Normalize on purpose
	if _, _, err := db.Insert(ctx, "k2", tr.Hash(), tr); err == nil {
		t.Fatal("database accepted an invalid side")
	}
}

func TestFillsInOrderPerMode(t *testing.T) {
	db, ctx := testDB(t), context.Background()
	at := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	add := func(key, side, mode string, minute int) {
		tr := trade()
		tr.Side, tr.Mode, tr.FilledAt = side, mode, at.Add(time.Duration(minute)*time.Minute)
		if _, _, err := db.Insert(ctx, key, tr.Hash(), tr); err != nil {
			t.Fatal(err)
		}
	}
	// Inserted out of order: the sell arrives before the buy it closes.
	add("sell", "sell", "paper", 10)
	add("buy", "buy", "paper", 0)
	add("live", "buy", "live", 5)

	fills, err := db.Fills(ctx, "paper")
	if err != nil {
		t.Fatal(err)
	}
	if len(fills) != 2 || fills[0].Side != "buy" || fills[1].Side != "sell" {
		t.Fatalf("fills %+v", fills)
	}
	f := fills[0]
	if f.Instrument != "NVDA 2026-12-24 200C" || f.Quantity != 2 || f.Price != 3.45 || f.Multiplier != 100 || !f.FilledAt.Equal(at) {
		t.Fatalf("fill %+v", f)
	}
}
