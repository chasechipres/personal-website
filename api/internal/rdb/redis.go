// Package rdb connects the API to Redis: the summary cache, and the channel that carries new
// trades to the live feed. Postgres stays the source of truth; losing Redis loses nothing.
package rdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/chasechipres/personal-website/api/internal/live"
	"github.com/chasechipres/personal-website/api/internal/trades"
)

// Channel is the pub/sub channel new trades are published on.
const Channel = "trades:new"

// Redis is the API's Redis client.
type Redis struct {
	c *redis.Client
}

// Open connects to url (redis://host:port/db) and checks the connection.
func Open(ctx context.Context, url string) (*Redis, error) {
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	opt.DialTimeout = 5 * time.Second
	opt.ReadTimeout = 2 * time.Second
	opt.WriteTimeout = 2 * time.Second
	c := redis.NewClient(opt)
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := c.Ping(pctx).Err(); err != nil {
		c.Close()
		return nil, fmt.Errorf("connect to redis: %w", err)
	}
	return &Redis{c: c}, nil
}

// Close closes the client.
func (r *Redis) Close() error { return r.c.Close() }

// Ping is the readiness check.
func (r *Redis) Ping(ctx context.Context) error { return r.c.Ping(ctx).Err() }

func genKey(mode string) string { return "summary:gen:" + mode }

// Generation implements summary.Cache.
func (r *Redis) Generation(ctx context.Context, mode string) (string, error) {
	v, err := r.c.Get(ctx, genKey(mode)).Result()
	if errors.Is(err, redis.Nil) {
		return "0", nil
	}
	return v, err
}

// Get implements summary.Cache.
func (r *Redis) Get(ctx context.Context, key string) ([]byte, bool, error) {
	v, err := r.c.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	return v, err == nil, err
}

// Set implements summary.Cache.
func (r *Redis) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	return r.c.Set(ctx, key, val, ttl).Err()
}

// TradeEvent is what dashboards receive for a new trade: what was traded and when, never the
// size or price.
type TradeEvent struct {
	ID         int64     `json:"id"`
	Instrument string    `json:"instrument"`
	Symbol     string    `json:"symbol"`
	Asset      string    `json:"asset"`
	Side       string    `json:"side"`
	Mode       string    `json:"mode"`
	FilledAt   time.Time `json:"filled_at"`
}

// TradeStored implements trades.Notifier: it moves the mode's summary to a new generation (so
// the cached summary stops being served) and publishes the trade, in one round trip.
func (r *Redis) TradeStored(ctx context.Context, id int64, t trades.Trade) error {
	data, err := json.Marshal(TradeEvent{
		ID: id, Instrument: t.Instrument, Symbol: t.Symbol, Asset: t.Asset,
		Side: t.Side, Mode: t.Mode, FilledAt: t.FilledAt.UTC(),
	})
	if err != nil {
		return err
	}
	_, err = r.c.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Incr(ctx, genKey(t.Mode))
		p.Publish(ctx, Channel, data)
		return nil
	})
	return err
}

// Listen subscribes to new trades and broadcasts each one to the hub until ctx ends. It is the
// single goroutine that fans events out. The client reconnects and resubscribes by itself if
// Redis restarts; events published while it's away are missed, and a dashboard catches up by
// refetching the summary when its stream reconnects.
func (r *Redis) Listen(ctx context.Context, hub *live.Hub, log *slog.Logger) {
	sub := r.c.Subscribe(ctx, Channel)
	defer sub.Close()
	ch := sub.Channel(redis.WithChannelSize(256))
	for {
		select {
		case <-ctx.Done():
			return
		case m, ok := <-ch:
			if !ok {
				return
			}
			var ev struct {
				ID int64 `json:"id"`
			}
			if err := json.Unmarshal([]byte(m.Payload), &ev); err != nil {
				log.Warn("live: bad event", "err", err)
				continue
			}
			delivered, dropped := hub.Broadcast(live.Event{ID: ev.ID, Name: "trade", Data: []byte(m.Payload)})
			if dropped > 0 {
				log.Warn("live: dropped slow clients", "dropped", dropped, "delivered", delivered)
			}
		}
	}
}
