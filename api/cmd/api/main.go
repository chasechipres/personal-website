// Command api is the backend for chasechipres.com. It runs behind nginx, which proxies /api/ to it.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/chasechipres/personal-website/api/internal/config"
	"github.com/chasechipres/personal-website/api/internal/live"
	"github.com/chasechipres/personal-website/api/internal/rdb"
	"github.com/chasechipres/personal-website/api/internal/server"
	"github.com/chasechipres/personal-website/api/internal/store"
	"github.com/chasechipres/personal-website/api/internal/summary"
	"github.com/chasechipres/personal-website/api/internal/trades"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// heartbeat keeps idle live streams open: Cloudflare drops a connection after about 100 seconds
// without data.
const heartbeat = 25 * time.Second

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(2)
	}
	// The container image has no shell or curl, so Docker's health check runs the binary itself.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		if err := healthcheck(cfg.Addr); err != nil {
			fmt.Fprintln(os.Stderr, "unhealthy:", err)
			os.Exit(1)
		}
		return
	}
	log := newLogger(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		log.Error("listen", "addr", cfg.Addr, "err", err)
		os.Exit(1)
	}
	opts := server.Options{Logger: log, Version: version, Checks: map[string]server.Check{}}
	var onShutdown []func()

	// Redis first, so new trades can be announced as soon as ingestion starts.
	var cache *rdb.Redis
	if cfg.RedisURL != "" {
		cache, err = rdb.Open(cfg.RedisURL)
		if err != nil {
			log.Error("redis", "err", err)
			os.Exit(1)
		}
		defer cache.Close()
		opts.Checks["redis"] = cache.Ping
		// Redis is optional at runtime (summaries fall back to Postgres), so it is at startup too.
		pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if err := cache.Ping(pctx); err != nil {
			log.Error("redis is down, starting without it; the client keeps trying", "err", err)
		}
		cancel()

		hub := live.NewHub(cfg.LiveMaxClients, cfg.LiveMaxPerIP, 32)
		go cache.Listen(ctx, hub, log)
		opts.LiveTrades = live.Handler(hub, heartbeat, log)
		// Open streams never finish on their own: end them so shutdown doesn't wait them out.
		onShutdown = append(onShutdown, hub.Close)
		log.Info("live feed on", "live_max_clients", cfg.LiveMaxClients)
	}

	if cfg.DatabaseURL != "" {
		db, err := store.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Error("database", "err", err)
			os.Exit(1)
		}
		defer db.Close()
		if err := db.Migrate(ctx); err != nil {
			log.Error("migrate", "err", err)
			os.Exit(1)
		}
		opts.Checks["postgres"] = db.Ping
		var notify trades.Notifier
		sum := &summary.Service{Fills: db.Fills, Log: log}
		if cache != nil {
			notify = trades.NewAnnouncer(ctx, cache, log)
			sum.Cache = cache
		}
		opts.IngestTrades = trades.Handler(db, cfg.IngestToken, log, time.Now, notify)
		opts.Summary = sum.Handler()
		log.Info("database ready", "ingest", cfg.IngestToken != "")
	}

	if err := run(ctx, cfg, opts, ln, onShutdown...); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// healthcheck asks the API listening on addr for /api/health and fails unless it answers 200.
func healthcheck(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/api/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

func newLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.LogFormat == "text" {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}

// run serves until ctx is cancelled (SIGINT or SIGTERM), then gives in-flight requests
// cfg.ShutdownTimeout to finish.
func run(ctx context.Context, cfg config.Config, opts server.Options, ln net.Listener, onShutdown ...func()) error {
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
		opts.Logger = log
	}
	srv := &http.Server{
		Handler: server.New(opts),
		// Timeouts stop slow or stuck clients from holding connections open.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	for _, f := range onShutdown {
		srv.RegisterOnShutdown(f)
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	log.Info("listening", "addr", ln.Addr().String(), "version", version)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down", "timeout", cfg.ShutdownTimeout.String())
	sctx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("stopped")
	return nil
}
