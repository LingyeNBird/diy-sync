package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// ServerEvent is one event pushed over GET /api/events to host apps and panels.
type ServerEvent struct {
	Type string    `json:"type"`
	At   time.Time `json:"at"`
	Data any       `json:"data,omitempty"`
}

// eventHub broadcasts server state changes to SSE subscribers.
type eventHub struct {
	mu     sync.Mutex
	subs   map[chan ServerEvent]struct{}
	closed bool
}

func newEventHub() *eventHub {
	return &eventHub{subs: map[chan ServerEvent]struct{}{}}
}

func (h *eventHub) publish(typ string, data any) {
	if h == nil {
		return
	}
	ev := ServerEvent{Type: typ, At: time.Now().UTC(), Data: data}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	for ch := range h.subs {
		select {
		case ch <- ev:
		default: // slow subscriber: next event triggers a refresh anyway
		}
	}
}

func (h *eventHub) subscribe() (chan ServerEvent, func()) {
	ch := make(chan ServerEvent, 64)
	h.mu.Lock()
	if h.closed {
		close(ch)
		h.mu.Unlock()
		return ch, func() {}
	}
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		if _, ok := h.subs[ch]; ok {
			delete(h.subs, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
}

func (h *eventHub) close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for ch := range h.subs {
		close(ch)
		delete(h.subs, ch)
	}
}

// apiEvents streams global server events (overview, clipboard, notes, pairing,
// gitdrop, notify) as Server-Sent Events for embedded hosts and panels.
func (s *Server) apiEvents(w http.ResponseWriter, r *http.Request) {
	ch, stop := s.events.subscribe()
	defer stop()
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	fmt.Fprint(w, "retry: 2000\n\nevent: ready\ndata: {}\n\n")
	if rc.Flush() != nil {
		return
	}
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			b, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, b)
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		}
		if rc.Flush() != nil {
			return
		}
	}
}
