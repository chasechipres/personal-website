// Package trades receives fills from fine-print and stores each one exactly once.
package trades

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// Trade is one fill as fine-print reports it. Instrument is fine-print's position key: a stock
// symbol ("NVDA"), an option contract ("NVDA 2026-11-20 200C") or a debit spread
// ("NVDA 2026-11-20 200/210C").
type Trade struct {
	Instrument string    `json:"instrument"`
	Symbol     string    `json:"symbol"`
	Asset      string    `json:"asset"`
	Side       string    `json:"side"`
	Quantity   float64   `json:"quantity"`
	Price      float64   `json:"price"`
	Multiplier int       `json:"multiplier"`
	FilledAt   time.Time `json:"filled_at"`
	// Mode is "paper" (simulated account) or "live". Defaults to paper.
	Mode string `json:"mode"`
}

// Receipt is what the API returns for a stored trade, the same on every retry.
type Receipt struct {
	ID             int64     `json:"id"`
	IdempotencyKey string    `json:"idempotency_key"`
	ReceivedAt     time.Time `json:"received_at"`
}

// ErrKeyReused means an Idempotency-Key was sent again with a different trade.
var ErrKeyReused = errors.New("idempotency key already used for a different trade")

// Store saves trades. Insert stores t under key, or, if key was already stored with the same
// hash, returns the original receipt with created=false. A different hash returns ErrKeyReused.
type Store interface {
	Insert(ctx context.Context, key string, hash []byte, t Trade) (r Receipt, created bool, err error)
}

var (
	symbolRE   = regexp.MustCompile(`^[A-Z][A-Z.]{0,9}$`)
	contractRE = regexp.MustCompile(`^([A-Z][A-Z.]{0,9}) (\d{4}-\d{2}-\d{2}) \d+(\.\d+)?(/\d+(\.\d+)?)?[CP]$`)
	keyRE      = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
)

// ValidKey reports whether an Idempotency-Key is acceptable: 1 to 128 plain characters.
func ValidKey(k string) bool { return keyRE.MatchString(k) }

// Normalize fills defaults and checks every field. now bounds how far in the future a fill may be.
func (t *Trade) Normalize(now time.Time) error {
	t.Instrument = strings.TrimSpace(t.Instrument)
	t.Symbol = strings.TrimSpace(t.Symbol)
	if t.Mode == "" {
		t.Mode = "paper"
	}
	t.FilledAt = t.FilledAt.UTC()

	var problems []string
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }

	if !symbolRE.MatchString(t.Symbol) {
		bad("symbol: want 1-10 capital letters or dots")
	}
	switch t.Asset {
	case "stock":
		if t.Instrument != t.Symbol {
			bad("instrument: a stock's instrument is its symbol")
		}
		if t.Multiplier != 1 {
			bad("multiplier: a stock's multiplier is 1")
		}
	case "option":
		m := contractRE.FindStringSubmatch(t.Instrument)
		if m == nil || m[1] != t.Symbol {
			bad(`instrument: want "SYMBOL YYYY-MM-DD STRIKE{C|P}" or "SYMBOL YYYY-MM-DD LONG/SHORT{C|P}" for the same symbol`)
		} else if _, err := time.Parse("2006-01-02", m[2]); err != nil {
			bad("instrument: bad expiration date")
		}
		if t.Multiplier != 100 {
			bad("multiplier: an option's multiplier is 100")
		}
	default:
		bad("asset: want stock or option")
	}
	if t.Side != "buy" && t.Side != "sell" {
		bad("side: want buy or sell")
	}
	if !(t.Quantity > 0 && t.Quantity <= 1e6) || math.IsInf(t.Quantity, 0) {
		bad("quantity: want more than 0 and at most 1,000,000")
	}
	if !(t.Price >= 0 && t.Price <= 1e6) || math.IsInf(t.Price, 0) {
		bad("price: want 0 to 1,000,000")
	}
	if t.FilledAt.IsZero() {
		bad("filled_at: required, RFC 3339")
	} else if t.FilledAt.Before(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)) || t.FilledAt.After(now.Add(5*time.Minute)) {
		bad("filled_at: out of range")
	}
	if t.Mode != "paper" && t.Mode != "live" {
		bad("mode: want paper or live")
	}

	if len(problems) > 0 {
		return &ValidationError{Problems: problems}
	}
	return nil
}

// Hash identifies the trade's content, so a retry that differs only in JSON spacing or key order
// still counts as the same request.
func (t Trade) Hash() []byte {
	b, _ := json.Marshal(t)
	sum := sha256.Sum256(b)
	return sum[:]
}

// ValidationError lists every problem with a trade at once.
type ValidationError struct{ Problems []string }

func (e *ValidationError) Error() string { return strings.Join(e.Problems, "; ") }
