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
		"level":    {"LOG_LEVEL": "loud"},
		"format":   {"LOG_FORMAT": "xml"},
		"timeout":  {"SHUTDOWN_TIMEOUT": "soon"},
		"negative": {"SHUTDOWN_TIMEOUT": "-1s"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := FromLookup(env(m)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
