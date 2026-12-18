// Package config reads the API's settings from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"os"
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

	return cfg, nil
}
