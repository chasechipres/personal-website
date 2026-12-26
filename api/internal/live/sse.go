package live

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/chasechipres/personal-website/api/internal/httpx"
)

// writeTimeout is how long one write may take before the client counts as gone.
const writeTimeout = 10 * time.Second

// Handler serves GET /api/live/trades as a Server-Sent Events stream. heartbeat is how often an
// idle stream gets a comment line: Cloudflare closes connections after about 100 seconds of
// silence, so it must stay well under that.
func Handler(h *Hub, heartbeat time.Duration, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := h.Subscribe(clientIP(r))
		if err != nil {
			status := http.StatusServiceUnavailable
			if errors.Is(err, ErrTooManyFromIP) {
				status = http.StatusTooManyRequests
			}
			log.WarnContext(r.Context(), "live stream refused", "err", err, "clients", h.Len(), "request_id", w.Header().Get("X-Request-ID"))
			w.Header().Set("Retry-After", "10")
			httpx.WriteError(w, status, err.Error())
			return
		}
		defer h.Unsubscribe(c)
		// The request log line only comes when the stream ends, which can be hours later.
		log.InfoContext(r.Context(), "live stream opened", "clients", h.Len(), "request_id", w.Header().Get("X-Request-ID"))

		rc := http.NewResponseController(w)
		// The server's read and write timeouts are for normal requests. A stream stays open, so
		// lift the read deadline and set a write deadline per write instead.
		if err := rc.SetReadDeadline(time.Time{}); err != nil {
			log.WarnContext(r.Context(), "live: read deadline", "err", err)
		}
		send := func(s string) bool {
			_ = rc.SetWriteDeadline(time.Now().Add(writeTimeout))
			if _, err := fmt.Fprint(w, s); err != nil {
				return false
			}
			return rc.Flush() == nil
		}

		hdr := w.Header()
		hdr.Set("Content-Type", "text/event-stream")
		hdr.Set("Cache-Control", "no-store")
		hdr.Set("X-Accel-Buffering", "no") // tell nginx not to buffer, whatever its config says
		w.WriteHeader(http.StatusOK)
		// retry: how long a browser waits before reconnecting after the stream ends.
		if !send("retry: 5000\n: connected\n\n") {
			return
		}

		tick := time.NewTicker(heartbeat)
		defer tick.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-tick.C:
				if !send(": ping\n\n") {
					return
				}
			case e, ok := <-c.C:
				if !ok {
					return // dropped for being slow, or the server is shutting down
				}
				if !send(fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", e.ID, e.Name, e.Data)) {
					return
				}
			}
		}
	})
}

// clientIP is the visitor's address. Behind nginx, X-Real-IP holds Cloudflare's
// CF-Connecting-IP; the API only listens on localhost, so nobody else can set it.
func clientIP(r *http.Request) string {
	if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
