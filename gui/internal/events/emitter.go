package events

import "sync"

// Emitter delivers named backend events to subscribers (e.g. Wails event bus or test spies).
type Emitter interface {
	Emit(name string, data any)
}

// Func adapts a function into an Emitter. Nil functions are safe no-ops.
type Func func(name string, data any)

// Emit invokes f when non-nil.
func (f Func) Emit(name string, data any) {
	if f != nil {
		f(name, data)
	}
}

// Nop returns an Emitter that discards all events.
func Nop() Emitter {
	return Func(nil)
}

// Hub is a concurrency-safe Emitter whose target can be bound after service construction.
type Hub struct {
	mu     sync.RWMutex
	target Emitter
}

// NewHub returns a Hub initialized with target (or a no-op emitter if nil).
func NewHub(target Emitter) *Hub {
	h := &Hub{}
	h.Set(target)
	return h
}

// Set replaces the underlying event target safely across concurrent emitters.
func (h *Hub) Set(target Emitter) {
	h.mu.Lock()
	h.target = target
	h.mu.Unlock()
}

// Emit forwards the event to the currently configured target, if any.
func (h *Hub) Emit(name string, data any) {
	h.mu.RLock()
	target := h.target
	h.mu.RUnlock()
	if target != nil {
		target.Emit(name, data)
	}
}
