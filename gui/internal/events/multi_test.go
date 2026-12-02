package events

import (
	"sync"
	"testing"
)

type spy struct {
	mu    sync.Mutex
	names []string
}

func (s *spy) Emit(name string, _ any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.names = append(s.names, name)
}

func (s *spy) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.names)
}

func TestMultiFansOutToAllEmitters(t *testing.T) {
	m := NewMulti()
	a, b := &spy{}, &spy{}
	m.Add(a)
	m.Add(b)

	m.Emit("x", 1)

	if a.count() != 1 || b.count() != 1 {
		t.Fatalf("fan-out counts a=%d b=%d, want 1 each", a.count(), b.count())
	}
}

func TestMultiRemoveStopsDeliveryAndIsIdempotent(t *testing.T) {
	m := NewMulti()
	a, b := &spy{}, &spy{}
	remove := m.Add(a)
	m.Add(b)

	remove()
	remove()
	m.Emit("x", nil)

	if a.count() != 0 {
		t.Fatalf("removed emitter got %d events, want 0", a.count())
	}
	if b.count() != 1 {
		t.Fatalf("remaining emitter got %d events, want 1", b.count())
	}
}

func TestMultiEmitWithNoEmittersIsNoop(t *testing.T) {
	NewMulti().Emit("x", nil)
}

func TestMultiEmitterMayAddDuringEmit(t *testing.T) {
	m := NewMulti()
	added := &spy{}
	m.Add(Func(func(string, any) {
		m.Add(added)
	}))
	m.Emit("x", nil)
	if added.count() != 0 {
		t.Fatalf("emitter added during Emit received the in-flight event")
	}
}

func TestMultiConcurrentUse(t *testing.T) {
	m := NewMulti()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			remove := m.Add(&spy{})
			m.Emit("x", nil)
			remove()
		}()
	}
	wg.Wait()
}
