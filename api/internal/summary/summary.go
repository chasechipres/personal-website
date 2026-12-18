// Package summary turns stored fills into the dashboard's P&L summary and caches it.
//
// The summary is deliberately normalized: counts, a win rate and a percent return. It never
// includes dollar amounts, position sizes or prices, so it's safe to serve publicly.
package summary

import (
	"math"
	"time"
)

// Fill is one stored trade, as much of it as the P&L math needs.
type Fill struct {
	Instrument string
	Side       string // "buy" or "sell"
	Quantity   float64
	Price      float64
	Multiplier int
	FilledAt   time.Time
}

// Summary is the public P&L summary for one mode (paper or live).
type Summary struct {
	Mode string `json:"mode"`
	// Trades counts every stored fill.
	Trades int `json:"trades"`
	// ClosedTrades counts fills that closed (part of) a position.
	ClosedTrades int `json:"closed_trades"`
	// OpenPositions counts instruments with an open position.
	OpenPositions int `json:"open_positions"`
	// WinRate is the share of closing fills with a positive result, 0 to 1. Null until something closes.
	WinRate *float64 `json:"win_rate"`
	// RealizedReturnPct is realized P&L over the cost basis of what was closed, in percent.
	RealizedReturnPct *float64   `json:"realized_return_pct"`
	LastTradeAt       *time.Time `json:"last_trade_at"`
	ComputedAt        time.Time  `json:"computed_at"`
}

// eps absorbs float noise when quantities are matched against each other.
const eps = 1e-9

type lot struct {
	qty   float64 // positive for long, negative for short
	price float64
}

// Compute matches fills first-in, first-out per instrument. A sell against a long lot (or a buy
// against a short one) realizes P&L; anything left over opens a new lot. fills must be in the
// order they happened.
func Compute(mode string, fills []Fill, now time.Time) Summary {
	s := Summary{Mode: mode, Trades: len(fills), ComputedAt: now.UTC()}
	books := map[string][]lot{}
	var pnl, basis float64
	wins := 0

	for _, f := range fills {
		sign := 1.0
		if f.Side == "sell" {
			sign = -1
		}
		mult := float64(f.Multiplier)
		book := books[f.Instrument]
		left := f.Quantity
		var fillPnL, fillBasis float64
		for left > eps && len(book) > 0 && book[0].qty*sign < 0 {
			m := math.Min(left, math.Abs(book[0].qty))
			if book[0].qty > 0 { // closing a long
				fillPnL += (f.Price - book[0].price) * m * mult
			} else { // closing a short
				fillPnL += (book[0].price - f.Price) * m * mult
			}
			fillBasis += book[0].price * m * mult
			book[0].qty += m * sign
			left -= m
			if math.Abs(book[0].qty) <= eps {
				book = book[1:]
			}
		}
		if left > eps {
			book = append(book, lot{qty: left * sign, price: f.Price})
		}
		books[f.Instrument] = book

		if fillBasis > 0 {
			s.ClosedTrades++
			if fillPnL > 0 {
				wins++
			}
			pnl += fillPnL
			basis += fillBasis
		}
		at := f.FilledAt.UTC()
		if s.LastTradeAt == nil || at.After(*s.LastTradeAt) {
			s.LastTradeAt = &at
		}
	}

	for _, book := range books {
		if len(book) > 0 {
			s.OpenPositions++
		}
	}
	if s.ClosedTrades > 0 {
		wr := round(float64(wins)/float64(s.ClosedTrades), 3)
		s.WinRate = &wr
	}
	if basis > 0 {
		r := round(pnl/basis*100, 2)
		s.RealizedReturnPct = &r
	}
	return s
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}
