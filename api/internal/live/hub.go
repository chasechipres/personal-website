// Package live streams new trades to dashboards over Server-Sent Events.
//
// One goroutine (the Redis listener) calls Hub.Broadcast for each event. Broadcast never blocks:
// every client has a small buffer, and a client whose buffer is full is disconnected rather than
// waited for, so one slow phone can't hold up everyone else. Its browser reconnects on its own.
package live

import (
	"errors"
	"sync"
	"sync/atomic"
)

// Event is one message for dashboards.
type Event struct {
	ID   int64
	Name string
	Data []byte // JSON, one line
}

var (
	// ErrFull means the hub already has its maximum number of clients.
	ErrFull = errors.New("live feed is full")
	// ErrTooManyFromIP means one address already holds its share of connections.
	ErrTooManyFromIP = errors.New("too many live connections from this address")
	// ErrClosed means the server is shutting down.
	ErrClosed = errors.New("live feed is closed")
)

// Client is one connected dashboard. C is closed when the client is dropped or the hub closes.
type Client struct {
	C   <-chan Event
	c   chan Event
	key string
}

// Hub tracks connected clients and hands each event to all of them.
type Hub struct {
	max, perKey, buf int

	mu      sync.Mutex
	clients map[*Client]struct{}
	byKey   map[string]int
	closed  bool

	dropped atomic.Int64
}

// NewHub makes a hub for at most max clients, at most perKey from one address, each buffering
// up to buf events.
func NewHub(max, perKey, buf int) *Hub {
	return &Hub{max: max, perKey: perKey, buf: buf, clients: map[*Client]struct{}{}, byKey: map[string]int{}}
}

// Subscribe adds a client. key identifies where it connects from (the client's IP).
func (h *Hub) Subscribe(key string) (*Client, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case h.closed:
		return nil, ErrClosed
	case len(h.clients) >= h.max:
		return nil, ErrFull
	case h.perKey > 0 && h.byKey[key] >= h.perKey:
		return nil, ErrTooManyFromIP
	}
	c := &Client{c: make(chan Event, h.buf), key: key}
	c.C = c.c
	h.clients[c] = struct{}{}
	h.byKey[key]++
	return c, nil
}

// Unsubscribe removes a client. Safe to call more than once, and after the hub dropped it.
func (h *Hub) Unsubscribe(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.remove(c)
}

// remove must be called with mu held. Only the call that deletes the client closes its channel,
// so a channel is never closed twice.
func (h *Hub) remove(c *Client) {
	if _, ok := h.clients[c]; !ok {
		return
	}
	delete(h.clients, c)
	if h.byKey[c.key]--; h.byKey[c.key] <= 0 {
		delete(h.byKey, c.key)
	}
	close(c.c)
}

// Broadcast hands e to every client without waiting. Clients whose buffer is full are dropped.
// It returns how many clients got the event and how many were dropped.
func (h *Hub) Broadcast(e Event) (delivered, dropped int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c.c <- e:
			delivered++
		default:
			h.remove(c)
			dropped++
		}
	}
	h.dropped.Add(int64(dropped))
	return delivered, dropped
}

// Close disconnects every client and refuses new ones. Used on shutdown so open streams end and
// the server can stop.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for c := range h.clients {
		h.remove(c)
	}
}

// Len is the number of connected clients.
func (h *Hub) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// Dropped is how many slow clients have been disconnected since start.
func (h *Hub) Dropped() int64 { return h.dropped.Load() }
