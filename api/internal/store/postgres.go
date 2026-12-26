// Package store keeps the API's data in Postgres.
package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chasechipres/personal-website/api/internal/summary"
	"github.com/chasechipres/personal-website/api/internal/trades"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Postgres is the API's database.
type Postgres struct {
	pool *pgxpool.Pool
}

// Open connects to url (a postgres:// URL) and checks the connection.
func Open(ctx context.Context, url string) (*Postgres, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	// One small VM, one API process: a handful of connections is plenty.
	cfg.MaxConns = 8
	cfg.MaxConnIdleTime = 5 * time.Minute
	// Every query here takes milliseconds. A stuck one gives its connection back after 5 seconds.
	// Migrate lifts the limit for itself.
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "5000" // ms
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}
	return &Postgres{pool: pool}, nil
}

// Close closes every connection.
func (p *Postgres) Close() { p.pool.Close() }

// Ping is the readiness check.
func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

// Migrate applies every migration in migrations/ that hasn't run yet, in order, each in its own
// transaction. An advisory lock keeps two starting processes from migrating at once.
func (p *Postgres) Migrate(ctx context.Context) error {
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	// Building an index on a big table, or waiting for another process's migrations, can take longer
	// than a normal query may. RESET goes back to the limit the connection was opened with.
	if _, err := conn.Exec(ctx, "SET statement_timeout = 0"); err != nil {
		return err
	}
	defer conn.Exec(context.WithoutCancel(ctx), "RESET statement_timeout") //nolint:errcheck

	const lockID = 7_301_984_211 // any fixed number unique to this app
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", lockID); err != nil {
		return fmt.Errorf("migration lock: %w", err)
	}
	defer conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", lockID) //nolint:errcheck

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    integer PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`); err != nil {
		return err
	}

	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, f := range files {
		name := strings.TrimPrefix(f, "migrations/")
		version, err := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if err != nil {
			return fmt.Errorf("migration %s: name must start with a number", name)
		}
		var done bool
		if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", version).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		sql, err := migrations.ReadFile(f)
		if err != nil {
			return err
		}
		err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", version)
			return err
		})
		if err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

// Insert stores a trade once per idempotency key. See trades.Store.
func (p *Postgres) Insert(ctx context.Context, key string, hash []byte, t trades.Trade) (trades.Receipt, bool, error) {
	r := trades.Receipt{IdempotencyKey: key}
	// ON CONFLICT DO NOTHING waits for a concurrent insert of the same key to commit, so exactly
	// one request creates the row and the others fall through to the lookup below.
	err := p.pool.QueryRow(ctx, `
		INSERT INTO trades (idempotency_key, request_hash, instrument, symbol, asset, side,
		                    quantity, price, multiplier, filled_at, mode)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING id, received_at`,
		key, hash, t.Instrument, t.Symbol, t.Asset, t.Side, t.Quantity, t.Price, t.Multiplier, t.FilledAt, t.Mode,
	).Scan(&r.ID, &r.ReceivedAt)
	if err == nil {
		r.ReceivedAt = r.ReceivedAt.UTC()
		return r, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return trades.Receipt{}, false, err
	}

	var stored []byte
	err = p.pool.QueryRow(ctx, "SELECT id, received_at, request_hash FROM trades WHERE idempotency_key = $1", key).
		Scan(&r.ID, &r.ReceivedAt, &stored)
	if err != nil {
		return trades.Receipt{}, false, err
	}
	if string(stored) != string(hash) {
		return trades.Receipt{}, false, trades.ErrKeyReused
	}
	r.ReceivedAt = r.ReceivedAt.UTC()
	return r, false, nil
}

// Fills loads every trade for mode in the order it happened, for the P&L summary.
func (p *Postgres) Fills(ctx context.Context, mode string) ([]summary.Fill, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT instrument, side, quantity::float8, price::float8, multiplier, filled_at
		FROM trades WHERE mode = $1 ORDER BY filled_at, id`, mode)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (summary.Fill, error) {
		var f summary.Fill
		err := row.Scan(&f.Instrument, &f.Side, &f.Quantity, &f.Price, &f.Multiplier, &f.FilledAt)
		return f, err
	})
}
