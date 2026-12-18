// Package config reads the API's settings from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every setting the API reads at startup.
type Config struct {
	// Addr is the host:port the HTTP server listens on.
	Addr string
	// LogLevel is the minimum level written to the log.
	LogLevel slog.Level
	// LogFormat is "json" (default, for production) or "text" (easier to read locally).
	LogFormat string
	// ShutdownTimeout is how long in-flight requests get to finish after SIGTERM.
	ShutdownTimeout time.Duration
	// DatabaseURL is a postgres:// URL. Empty runs the API without a database (health only).
	DatabaseURL string
	// IngestToken is the bearer token fine-print sends to POST /api/ingest/trades. Empty turns
	// ingestion off.
	IngestToken string
	// RedisURL is a redis:// URL. Empty runs without the summary cache and the live feed.
	RedisURL string
	// LiveMaxClients caps open live-feed connections in total.
	LiveMaxClients int
	// LiveMaxPerIP caps open live-feed connections from one visitor address.
	LiveMaxPerIP int
}

// Load reads the config from the environment, using defaults for anything unset.
func Load() (Config, error) {
	return FromLookup(os.LookupEnv)
}

// FromLookup reads the config through lookup, so tests can pass a fake environment.
func FromLookup(lookup func(string) (string, bool)) (Config, error) {
	get := func(key, def string) string {
		if v, ok := lookup(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return def
	}

	cfg := Config{
		Addr:      get("API_ADDR", ":8080"),
		LogFormat: strings.ToLower(get("LOG_FORMAT", "json")),
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("LOG_LEVEL: %w", err)
	}
	if cfg.LogFormat != "json" && cfg.LogFormat != "text" {
		return Config{}, fmt.Errorf("LOG_FORMAT: want json or text, got %q", cfg.LogFormat)
	}

	d, err := time.ParseDuration(get("SHUTDOWN_TIMEOUT", "10s"))
	if err != nil || d <= 0 {
		return Config{}, fmt.Errorf("SHUTDOWN_TIMEOUT: want a positive duration like 10s, got %q", get("SHUTDOWN_TIMEOUT", ""))
	}
	cfg.ShutdownTimeout = d

	cfg.DatabaseURL = get("DATABASE_URL", "")
	cfg.IngestToken = get("INGEST_TOKEN", "")
	if cfg.IngestToken != "" && len(cfg.IngestToken) < 32 {
		return Config{}, fmt.Errorf("INGEST_TOKEN: use at least 32 characters (openssl rand -hex 32)")
	}
	if cfg.IngestToken != "" && cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("INGEST_TOKEN is set but DATABASE_URL isn't: ingestion needs the database")
	}

	cfg.RedisURL = get("REDIS_URL", "")
	if cfg.LiveMaxClients, err = positiveInt(get("LIVE_MAX_CLIENTS", "2000")); err != nil {
		return Config{}, fmt.Errorf("LIVE_MAX_CLIENTS: %w", err)
	}
	if cfg.LiveMaxPerIP, err = positiveInt(get("LIVE_MAX_PER_IP", "8")); err != nil {
		return Config{}, fmt.Errorf("LIVE_MAX_PER_IP: %w", err)
	}

	return cfg, nil
}

func positiveInt(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("want a positive whole number, got %q", s)
	}
	return n, nil
}
