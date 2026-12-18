package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func do(t *testing.T, h http.Handler, method, path string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	return m
}

func TestHealth(t *testing.T) {
	rec := do(t, New(Options{Version: "abc123"}), "GET", "/api/health", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type %q", ct)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("health must not be cached")
	}
	m := decode(t, rec)
	if m["status"] != "ok" || m["version"] != "abc123" {
		t.Fatalf("body %v", m)
	}
}

func TestHealthWrongMethod(t *testing.T) {
	rec := do(t, New(Options{}), "POST", "/api/health", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("got %d", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); !strings.Contains(allow, "GET") {
		t.Fatalf("Allow header %q", allow)
	}
}

func TestReady(t *testing.T) {
	ok := func(context.Context) error { return nil }
	bad := func(context.Context) error { return errors.New("connection refused") }

	rec := do(t, New(Options{}), "GET", "/api/ready", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("no checks: got %d", rec.Code)
	}

	rec = do(t, New(Options{Checks: map[string]Check{"postgres": ok}}), "GET", "/api/ready", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("passing check: got %d", rec.Code)
	}

	rec = do(t, New(Options{Checks: map[string]Check{"postgres": ok, "redis": bad}}), "GET", "/api/ready", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("failing check: got %d", rec.Code)
	}
	m := decode(t, rec)
	checks := m["checks"].(map[string]any)
	if checks["postgres"] != "ok" || checks["redis"] != "unavailable" {
		t.Fatalf("checks %v", checks)
	}
	if strings.Contains(rec.Body.String(), "connection refused") {
		t.Fatal("error details must stay in the log, not the response")
	}
}

func TestUnknownPath(t *testing.T) {
	rec := do(t, New(Options{}), "GET", "/api/nope", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestRequestID(t *testing.T) {
	h := New(Options{})

	rec := do(t, h, "GET", "/api/health", map[string]string{"X-Request-ID": "abc-123"})
	if got := rec.Header().Get("X-Request-ID"); got != "abc-123" {
		t.Fatalf("caller's ID not kept: %q", got)
	}

	rec = do(t, h, "GET", "/api/health", nil)
	if got := rec.Header().Get("X-Request-ID"); len(got) != 16 {
		t.Fatalf("want a generated 16-char ID, got %q", got)
	}

	rec = do(t, h, "GET", "/api/health", map[string]string{"X-Request-ID": "bad id\nwith newline"})
	if got := rec.Header().Get("X-Request-ID"); strings.ContainsAny(got, " \n") || len(got) != 16 {
		t.Fatalf("unsafe ID should be replaced, got %q", got)
	}
}

func TestPanicRecovered(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	h := withRequestID(withLogging(log, withRecover(log, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))))

	rec := do(t, h, "GET", "/api/x", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "boom") {
		t.Fatal("panic value leaked to the client")
	}
	if !strings.Contains(logs.String(), `"msg":"panic"`) || !strings.Contains(logs.String(), `"status":500`) {
		t.Fatalf("panic and 500 not logged: %s", logs.String())
	}
}

func TestAccessLog(t *testing.T) {
	var logs bytes.Buffer
	h := New(Options{Logger: slog.New(slog.NewJSONHandler(&logs, nil))})
	do(t, h, "GET", "/api/health", nil)
	if logs.Len() != 0 {
		t.Fatalf("successful health checks should log at debug only: %s", logs.String())
	}
	do(t, h, "GET", "/api/ready", map[string]string{"X-Request-ID": "req-1"})

	var line map[string]any
	if err := json.Unmarshal(logs.Bytes(), &line); err != nil {
		t.Fatalf("log is not one JSON line: %q", logs.String())
	}
	for k, want := range map[string]any{"msg": "request", "method": "GET", "path": "/api/ready", "status": float64(200), "request_id": "req-1"} {
		if line[k] != want {
			t.Fatalf("log %s = %v, want %v", k, line[k], want)
		}
	}
	if _, ok := line["duration_ms"].(float64); !ok {
		t.Fatalf("log has no duration_ms: %v", line)
	}
}
