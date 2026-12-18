package live

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestHubSlowClientIsDroppedOthersGetEverything(t *testing.T) {
	h := NewHub(10, 0, 4)
	fast, _ := h.Subscribe("a")
	slow, _ := h.Subscribe("b") // never reads

	for i := 1; i <= 100; i++ {
		h.Broadcast(Event{ID: int64(i), Name: "trade", Data: []byte("{}")})
		if e := <-fast.C; e.ID != int64(i) {
			t.Fatalf("fast client got event %d, want %d", e.ID, i)
		}
	}
	if h.Len() != 1 || h.Dropped() != 1 {
		t.Fatalf("len %d dropped %d, want 1 and 1", h.Len(), h.Dropped())
	}
	// The slow client got its buffer's worth, then its channel was closed.
	n := 0
	for range slow.C {
		n++
	}
	if n != 4 {
		t.Fatalf("slow client got %d events before the drop, want its buffer of 4", n)
	}
}

func TestHubLimits(t *testing.T) {
	h := NewHub(3, 2, 1)
	a1, _ := h.Subscribe("a")
	if _, err := h.Subscribe("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Subscribe("a"); err != ErrTooManyFromIP {
		t.Fatalf("third from one IP: %v", err)
	}
	if _, err := h.Subscribe("b"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Subscribe("c"); err != ErrFull {
		t.Fatalf("over the total: %v", err)
	}
	h.Unsubscribe(a1)
	h.Unsubscribe(a1) // twice is fine
	if _, err := h.Subscribe("a"); err != nil {
		t.Fatalf("after leaving: %v", err)
	}
	h.Close()
	if h.Len() != 0 {
		t.Fatalf("%d clients after close", h.Len())
	}
	if _, err := h.Subscribe("d"); err != ErrClosed {
		t.Fatalf("after close: %v", err)
	}
}

// newServer runs the handler on a real HTTP server with tight timeouts, like production's but
// shorter, to show a stream outlives them.
func newServer(t *testing.T, h *Hub, heartbeat time.Duration) *httptest.Server {
	srv := httptest.NewUnstartedServer(Handler(h, heartbeat, slog.New(slog.DiscardHandler)))
	// Small kernel send buffers, so a client that stops reading backs up after a few events
	// instead of after megabytes, like a phone on a bad connection.
	srv.Listener = smallBufListener{srv.Listener}
	srv.Config.ReadTimeout = 200 * time.Millisecond
	srv.Config.WriteTimeout = 200 * time.Millisecond
	srv.Config.RegisterOnShutdown(h.Close)
	srv.Start()
	t.Cleanup(func() { h.Close(); srv.Close() })
	return srv
}

type smallBufListener struct{ net.Listener }

func (l smallBufListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetWriteBuffer(16 << 10)
	}
	return c, err
}

func open(t *testing.T, url, ip string) (*http.Response, *bufio.Reader) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("X-Real-IP", ip)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp, bufio.NewReader(resp.Body)
}

// next reads one SSE block (up to a blank line).
func next(r *bufio.Reader) (string, error) {
	var b strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return b.String(), err
		}
		if line == "\n" {
			return b.String(), nil
		}
		b.WriteString(line)
	}
}

func TestStreamHeartbeatAndEventsOutliveServerTimeouts(t *testing.T) {
	h := NewHub(10, 2, 8)
	srv := newServer(t, h, 100*time.Millisecond)
	resp, r := open(t, srv.URL, "1.2.3.4")
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	if first, _ := next(r); !strings.Contains(first, "retry: 5000") {
		t.Fatalf("first block %q", first)
	}
	// Wait past the server's 200ms read and write timeouts: pings keep coming.
	pings := 0
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		b, err := next(r)
		if err != nil {
			t.Fatalf("stream ended after %d pings: %v", pings, err)
		}
		if b == ": ping\n" {
			pings++
		}
	}
	if pings < 3 {
		t.Fatalf("%d heartbeats in 600ms at 100ms", pings)
	}
	h.Broadcast(Event{ID: 42, Name: "trade", Data: []byte(`{"id":42}`)})
	for {
		b, err := next(r)
		if err != nil {
			t.Fatal(err)
		}
		if b == ": ping\n" {
			continue
		}
		if b != "id: 42\nevent: trade\ndata: {\"id\":42}\n" {
			t.Fatalf("event block %q", b)
		}
		break
	}
}

func TestStreamLimitsAndShutdown(t *testing.T) {
	h := NewHub(10, 1, 8)
	srv := newServer(t, h, time.Second)
	resp, r := open(t, srv.URL, "5.6.7.8")
	defer resp.Body.Close()
	next(r)

	again, _ := open(t, srv.URL, "5.6.7.8")
	again.Body.Close()
	if again.StatusCode != http.StatusTooManyRequests || again.Header.Get("Retry-After") == "" {
		t.Fatalf("second stream from one IP: %d", again.StatusCode)
	}

	// Shutdown closes the hub, which ends the open stream, so Shutdown returns promptly.
	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		done <- srv.Config.Shutdown(ctx)
	}()
	if _, err := r.ReadString('\x00'); err == nil {
		t.Fatal("stream still open after shutdown")
	}
	if err := <-done; err != nil {
		t.Fatalf("shutdown waited on the stream: %v", err)
	}
}

// TestLoadManyClients is the load test: 1,000 real HTTP streams plus 20 clients that connect and
// never read. Every reader must get every event, quickly, and the stalled ones must not hold
// anyone up. Skipped with -short.
func TestLoadManyClients(t *testing.T) {
	if testing.Short() {
		t.Skip("load test")
	}
	const readers, stalled, events = 1000, 20, 100
	h := NewHub(readers+stalled, 0, 32)
	srv := newServer(t, h, time.Second)

	tr := &http.Transport{MaxIdleConnsPerHost: readers}
	defer tr.CloseIdleConnections()
	// Stalled clients also get a tiny receive buffer.
	stalledTr := &http.Transport{DialContext: (&net.Dialer{Control: func(_, _ string, c syscall.RawConn) error {
		return c.Control(func(fd uintptr) {
			_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 4<<10)
		})
	}}).DialContext}
	defer stalledTr.CloseIdleConnections()
	connect := func(tr *http.Transport, i int) (*http.Response, error) {
		req, _ := http.NewRequest("GET", srv.URL, nil)
		req.Header.Set("X-Real-IP", fmt.Sprintf("10.0.%d.%d", i/250, i%250))
		return (&http.Client{Transport: tr}).Do(req)
	}

	// Stalled clients: connected, never read. Their sockets fill, the hub drops them.
	for i := 0; i < stalled; i++ {
		resp, err := connect(stalledTr, readers+i)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
	}

	type result struct {
		got  int
		lags []time.Duration
	}
	sent := make([]time.Time, events+1)
	var sentMu sync.RWMutex
	results := make(chan result, readers)
	ready := make(chan struct{}, readers)
	for i := 0; i < readers; i++ {
		resp, err := connect(tr, i)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			defer resp.Body.Close()
			r := bufio.NewReader(resp.Body)
			next(r) // "retry" block
			ready <- struct{}{}
			res := result{}
			for res.got < events {
				b, err := next(r)
				if err != nil {
					break
				}
				var id int
				if _, err := fmt.Sscanf(b, "id: %d\n", &id); err != nil {
					continue // heartbeat
				}
				sentMu.RLock()
				res.lags = append(res.lags, time.Since(sent[id]))
				sentMu.RUnlock()
				res.got++
			}
			results <- res
		}()
	}
	for i := 0; i < readers; i++ {
		<-ready
	}

	// A real trade event is about 200 bytes; 2 KB events fill the stalled clients' buffers sooner.
	payload := `{"pad":"` + strings.Repeat("x", 2<<10) + `"}`
	start := time.Now()
	for id := 1; id <= events; id++ {
		sentMu.Lock()
		sent[id] = time.Now()
		sentMu.Unlock()
		h.Broadcast(Event{ID: int64(id), Name: "trade", Data: []byte(payload)})
		time.Sleep(20 * time.Millisecond) // 50 trades a second: far more than fine-print ever sends
	}

	var lags []time.Duration
	for i := 0; i < readers; i++ {
		res := <-results
		if res.got != events {
			t.Fatalf("a reader got %d of %d events", res.got, events)
		}
		lags = append(lags, res.lags...)
	}
	sort.Slice(lags, func(i, j int) bool { return lags[i] < lags[j] })
	p := func(q float64) time.Duration { return lags[int(q*float64(len(lags)-1))].Round(time.Microsecond) }
	t.Logf("%d readers x %d events (2 KB each) in %v: delivery p50 %v, p99 %v, max %v; stalled clients dropped: %d of %d",
		readers, events, time.Since(start).Round(time.Millisecond), p(0.5), p(0.99), p(1), h.Dropped(), stalled)
	if h.Dropped() != stalled {
		t.Fatalf("dropped %d clients, want exactly the %d stalled ones", h.Dropped(), stalled)
	}
	if p(0.99) > 5*time.Second { // generous: the race detector makes everything ~10x slower

		t.Fatalf("p99 delivery %v", p(0.99))
	}
}
