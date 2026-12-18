// Package server holds the API's HTTP routes and middleware.
package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"time"

	"github.com/chasechipres/personal-website/api/internal/httpx"
)

// Check reports whether a dependency (a database, a cache) is usable. A nil error means ready.
type Check func(ctx context.Context) error

// Options configures the handler.
type Options struct {
	Logger  *slog.Logger
	Version string
	// Checks run on GET /api/ready, by name (postgres, redis).
	Checks map[string]Check
	// IngestTrades serves POST /api/ingest/trades. Nil until a database is configured.
	IngestTrades http.Handler
	// Summary serves GET /api/summary. Nil without a database.
	Summary http.Handler
	// LiveTrades serves the GET /api/live/trades event stream. Nil without Redis.
	LiveTrades http.Handler
}

// New returns the API's root handler with every route and middleware attached.
func New(opts Options) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": opts.Version})
	})

	mux.HandleFunc("GET /api/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		status, results := http.StatusOK, map[string]string{}
		for name, check := range opts.Checks {
			if err := check(ctx); err != nil {
				status = http.StatusServiceUnavailable
				results[name] = "unavailable"
				opts.Logger.WarnContext(r.Context(), "readiness check failed", "check", name, "err", err, "request_id", RequestID(r.Context()))
				continue
			}
			results[name] = "ok"
		}
		state := "ready"
		if status != http.StatusOK {
			state = "not ready"
		}
		httpx.WriteJSON(w, status, map[string]any{"status": state, "checks": results})
	})

	if opts.IngestTrades != nil {
		mux.Handle("POST /api/ingest/trades", opts.IngestTrades)
	}
	if opts.Summary != nil {
		mux.Handle("GET /api/summary", opts.Summary)
	}
	if opts.LiveTrades != nil {
		mux.Handle("GET /api/live/trades", opts.LiveTrades)
	}

	// Unknown paths and wrong methods get the standard library's plain-text 404 and 405,
	// which keep the right status and Allow header.
	return withRequestID(withLogging(opts.Logger, withRecover(opts.Logger, mux)))
}

type ctxKey struct{}

// RequestID returns the request's ID, set by the request ID middleware.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// A caller-supplied ID is kept only if it's short and plain, so it's safe to log and echo.
var validID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !validID.MatchString(id) {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			id = hex.EncodeToString(b)
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer (flushing, deadlines).
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func withLogging(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		level := slog.LevelInfo
		switch {
		case rec.status >= 500:
			level = slog.LevelError
		case r.URL.Path == "/api/health" && rec.status < 400:
			// Docker checks health every 30s; keep those out of the normal log.
			level = slog.LevelDebug
		}
		log.LogAttrs(r.Context(), level, "request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", rec.status),
			slog.Int("bytes", rec.bytes),
			slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000),
			slog.String("request_id", RequestID(r.Context())),
		)
	})
}

func withRecover(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				log.ErrorContext(r.Context(), "panic", "value", v, "stack", string(debug.Stack()), "request_id", RequestID(r.Context()))
				httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
