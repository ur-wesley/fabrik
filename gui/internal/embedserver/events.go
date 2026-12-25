package embedserver

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/gatecore"

	"github.com/coder/websocket"
)

const (
	// eventBufferSize holds ~4096 queued events per page: chat streaming emits
	// many small patch events per turn, so 256 overflowed on a busy main thread.
	eventBufferSize = 4096
	eventWriteGrace = 10 * time.Second
)

type wireEvent struct {
	Name   string `json:"name"`
	Data   any    `json:"data"`
	Sender string `json:"sender,omitempty"`
}

type eventSub struct {
	mu       sync.Mutex
	conn     *websocket.Conn
	ch       chan []byte
	kicked   chan struct{}
	kickOnce sync.Once
}

func (s *eventSub) setConn(c *websocket.Conn) {
	s.mu.Lock()
	s.conn = c
	s.mu.Unlock()
}

// kick disconnects a subscriber whose buffer overflowed. Safe to call more
// than once and from Emit.
func (s *eventSub) kick() {
	s.kickOnce.Do(func() {
		close(s.kicked)
		s.mu.Lock()
		conn := s.conn
		s.mu.Unlock()
		if conn != nil {
			_ = conn.CloseNow()
		}
	})
}

// EventHub is the in-process fan-out for Fabrik backend events in embed mode.
// It implements the backend's events.Emitter seam (Emit(name, data)). Delivery
// is non-blocking and lossless per subscriber: a subscriber whose buffer is
// full is disconnected (so the page reconnects and resyncs) instead of having
// events silently dropped, and the engine is never held up.
type EventHub struct {
	mu     sync.Mutex
	subs   map[*eventSub]struct{}
	closed bool
	done   chan struct{}
	once   sync.Once
}

func newEventHub() *EventHub {
	return &EventHub{
		subs: make(map[*eventSub]struct{}),
		done: make(chan struct{}),
	}
}

func (h *EventHub) add(conn *websocket.Conn) *eventSub {
	sub := &eventSub{
		conn:   conn,
		ch:     make(chan []byte, eventBufferSize),
		kicked: make(chan struct{}),
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return sub
	}
	h.subs[sub] = struct{}{}
	h.mu.Unlock()
	return sub
}

func (h *EventHub) remove(sub *eventSub) {
	h.mu.Lock()
	delete(h.subs, sub)
	h.mu.Unlock()
}

// Emit implements the backend events.Emitter seam. It never blocks.
func (h *EventHub) Emit(name string, data any) {
	if h == nil {
		return
	}
	msg, err := json.Marshal(wireEvent{Name: name, Data: data})
	if err != nil {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	subs := make([]*eventSub, 0, len(h.subs))
	for sub := range h.subs {
		subs = append(subs, sub)
	}
	h.mu.Unlock()
	for _, sub := range subs {
		select {
		case sub.ch <- msg:
		default:
			// A full buffer means this page missed events. Disconnect it so
			// it reconnects and resyncs instead of continuing with a gap.
			sub.kick()
			h.remove(sub)
		}
	}
}

// Close stops all event WebSocket connections and refuses further emits.
func (h *EventHub) Close() {
	if h == nil {
		return
	}
	h.once.Do(func() {
		h.mu.Lock()
		h.closed = true
		subs := make([]*eventSub, 0, len(h.subs))
		for sub := range h.subs {
			subs = append(subs, sub)
		}
		h.subs = make(map[*eventSub]struct{})
		close(h.done)
		h.mu.Unlock()
		for _, sub := range subs {
			sub.kick()
		}
	})
}

func (s *Server) handleEventsWS(w http.ResponseWriter, r *http.Request) {
	if !gatecore.IsWebSocket(r) {
		gatecore.WritePlain(w, http.StatusUpgradeRequired, "websocket required")
		return
	}
	// Subscribe before Accept: once the client's dial returns, the
	// subscription exists and no Emit can slip through the handshake window.
	sub := s.hub.add(nil)
	defer s.hub.remove(sub)
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	sub.setConn(conn)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer func() { _ = conn.CloseNow() }()

	go func() {
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				cancel()
				return
			}
		}
	}()

	// An open events socket keeps its session alive (sliding TTL).
	key, _ := s.gate.SessionKeyForRequest(r)
	keepAlive := time.NewTicker(s.gate.SessionKeepAliveInterval())
	defer keepAlive.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.hub.done:
			return
		case <-sub.kicked:
			return
		case <-keepAlive.C:
			s.gate.TouchSession(key)
		case msg := <-sub.ch:
			wctx, wcancel := context.WithTimeout(ctx, eventWriteGrace)
			err := conn.Write(wctx, websocket.MessageText, msg)
			wcancel()
			if err != nil {
				return
			}
		}
	}
}
