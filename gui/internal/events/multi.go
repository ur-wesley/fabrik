package events

import "sync"

// Multi fans each event out to every registered Emitter. It is safe for
// concurrent use. Emit delivers to a snapshot taken under the lock, so an
// Emitter may call Add or the returned remove func without deadlocking.
type Multi struct {
	mu       sync.Mutex
	emitters []*entry
}

type entry struct {
	e Emitter
}

// NewMulti returns an empty Multi.
func NewMulti() *Multi {
	return &Multi{}
}

// Add registers e and returns an idempotent func that unregisters it.
func (m *Multi) Add(e Emitter) (remove func()) {
	ent := &entry{e: e}
	m.mu.Lock()
	m.emitters = append(m.emitters, ent)
	m.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			for i, cur := range m.emitters {
				if cur == ent {
					m.emitters = append(m.emitters[:i:i], m.emitters[i+1:]...)
					return
				}
			}
		})
	}
}

// Emit forwards the event to every registered Emitter.
func (m *Multi) Emit(name string, data any) {
	m.mu.Lock()
	snapshot := make([]Emitter, len(m.emitters))
	for i, ent := range m.emitters {
		snapshot[i] = ent.e
	}
	m.mu.Unlock()

	for _, e := range snapshot {
		e.Emit(name, data)
	}
}
