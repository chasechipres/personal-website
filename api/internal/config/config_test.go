package config

import (
	"log/slog"
	"testing"
	"time"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestDefaults(t *testing.T) {
	cfg, err := FromLookup(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":8080" || cfg.LogLevel != slog.LevelInfo || cfg.LogFormat != "json" || cfg.ShutdownTimeout != 10*time.Second {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestOverrides(t *testing.T) {
	cfg, err := FromLookup(env(map[string]string{
		"API_ADDR":         "127.0.0.1:9000",
		"LOG_LEVEL":        "debug",
		"LOG_FORMAT":       "TEXT",
		"SHUTDOWN_TIMEOUT": "3s",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "127.0.0.1:9000" || cfg.LogLevel != slog.LevelDebug || cfg.LogFormat != "text" || cfg.ShutdownTimeout != 3*time.Second {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestBlankUsesDefault(t *testing.T) {
	cfg, err := FromLookup(env(map[string]string{"API_ADDR": "  "}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":8080" {
		t.Fatalf("blank API_ADDR should fall back to the default, got %q", cfg.Addr)
	}
}

func TestInvalid(t *testing.T) {
	for name, m := range map[string]map[string]string{
		"level":       {"LOG_LEVEL": "loud"},
		"format":      {"LOG_FORMAT": "xml"},
		"timeout":     {"SHUTDOWN_TIMEOUT": "soon"},
		"negative":    {"SHUTDOWN_TIMEOUT": "-1s"},
		"short token": {"DATABASE_URL": "postgres://x", "INGEST_TOKEN": "short"},
		"token no db": {"INGEST_TOKEN": "0123456789abcdef0123456789abcdef"},
		"max clients": {"LIVE_MAX_CLIENTS": "lots"},
		"zero per ip": {"LIVE_MAX_PER_IP": "0"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := FromLookup(env(m)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestDatabaseAndToken(t *testing.T) {
	cfg, err := FromLookup(env(map[string]string{
		"DATABASE_URL": "postgres://u:p@db:5432/x",
		"INGEST_TOKEN": "0123456789abcdef0123456789abcdef",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL != "postgres://u:p@db:5432/x" || cfg.IngestToken == "" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestRedisAndLiveLimits(t *testing.T) {
	cfg, err := FromLookup(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RedisURL != "" || cfg.LiveMaxClients != 2000 || cfg.LiveMaxPerIP != 8 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	cfg, err = FromLookup(env(map[string]string{"REDIS_URL": "redis://redis:6379/0", "LIVE_MAX_CLIENTS": "500", "LIVE_MAX_PER_IP": "4"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RedisURL != "redis://redis:6379/0" || cfg.LiveMaxClients != 500 || cfg.LiveMaxPerIP != 4 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
