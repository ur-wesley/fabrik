package remoteserver

import (
	"encoding/json"
	"log"
	"sync"
	"time"
)

// subscriberBuffer is the live channel capacity per subscriber. A subscriber
// whose buffer is full is dropped so Emit never blocks.
const (
	subscriberBuffer        = 1024
	defaultBroadcasterBytes = 16 << 20
)

// Event is a named backend event with a per-Broadcaster sequence number.
type Event struct {
	Seq  uint64          `json:"seq"`
	Name string          `json:"name"`
	Data json.RawMessage `json:"data"`
	At   time.Time       `json:"-"`
	// scope is shared by every copy of this event, so its attribution is computed once.
	scope *eventScope
}

type subscriber struct {
	ch chan Event
}

// Broadcaster fans out emitted events to all subscribers and keeps a bounded
// replay ring so a reconnecting client can resume from its last seen seq.
type Broadcaster struct {
	mu        sync.Mutex
	maxEvents int
	maxAge    time.Duration
	maxBytes  int
	ringBytes int
	now       func() time.Time
	seq       uint64
	ring      []Event
	subs      map[*subscriber]struct{}
}

// NewBroadcaster returns a Broadcaster retaining at most maxEvents events and
// events no older than maxAge (plus a default 16 MiB byte cap).
func NewBroadcaster(maxEvents int, maxAge time.Duration) *Broadcaster {
	return &Broadcaster{
		maxEvents: maxEvents,
		maxAge:    maxAge,
		maxBytes:  defaultBroadcasterBytes,
		now:       time.Now,
		subs:      make(map[*subscriber]struct{}),
	}
}

// SetMaxBytes configures the maximum total payload bytes retained in the replay ring.
func (b *Broadcaster) SetMaxBytes(n int) {
	b.mu.Lock()
	b.maxBytes = n
	b.prune(b.now())
	b.mu.Unlock()
}

// Emit marshals data, assigns the next sequence number, appends the event to
// the replay ring and delivers it to every live subscriber. It never blocks:
// subscribers whose buffer is full are closed and removed.
func (b *Broadcaster) Emit(name string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		log.Printf("remoteserver: drop event %s: %v", name, err)
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.seq++
	now := b.now()
	ev := Event{Seq: b.seq, Name: name, Data: raw, At: now, scope: &eventScope{}}
	b.ring = append(b.ring, ev)
	b.ringBytes += len(raw) + len(name)
	b.prune(now)

	for s := range b.subs {
		select {
		case s.ch <- ev:
		default:
			delete(b.subs, s)
			close(s.ch)
		}
	}
}

// Subscribe returns the events after sinceSeq still retained in the ring
// (replay), a live channel for later events, and whether the client must
// resync because the events it needs were already discarded. The replay
// snapshot and live registration happen under one lock, so no event is
// missed or duplicated. cancel removes the subscriber and closes its channel;
// it is idempotent and safe after a slow-subscriber drop.
func (b *Broadcaster) Subscribe(sinceSeq uint64) (replay []Event, live <-chan Event, resync bool, cancel func()) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.prune(b.now())

	s := &subscriber{ch: make(chan Event, subscriberBuffer)}
	b.subs[s] = struct{}{}

	switch {
	case sinceSeq == 0:
		// no replay, live only
	case sinceSeq >= b.seq:
		// nothing missed
	case len(b.ring) == 0 || b.ring[0].Seq > sinceSeq+1:
		resync = true
	default:
		for _, ev := range b.ring {
			if ev.Seq > sinceSeq {
				replay = append(replay, ev)
			}
		}
	}

	cancel = func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, ok := b.subs[s]; ok {
			delete(b.subs, s)
			close(s.ch)
		}
	}
	return replay, s.ch, resync, cancel
}

// LastSeq returns the sequence number of the most recently emitted event, or
// 0 if nothing has been emitted.
func (b *Broadcaster) LastSeq() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.seq
}

// prune drops events from the front of the ring while it exceeds maxEvents,
// maxBytes, or the oldest event is older than maxAge. Caller must hold b.mu.
func (b *Broadcaster) prune(now time.Time) {
	for len(b.ring) > 0 && (len(b.ring) > b.maxEvents ||
		(b.maxBytes > 0 && b.ringBytes > b.maxBytes && len(b.ring) > 1) ||
		now.Sub(b.ring[0].At) > b.maxAge) {
		b.ringBytes -= len(b.ring[0].Data) + len(b.ring[0].Name)
		if b.ringBytes < 0 {
			b.ringBytes = 0
		}
		b.ring[0] = Event{}
		b.ring = b.ring[1:]
	}
	if len(b.ring) == 0 {
		b.ring = nil
		b.ringBytes = 0
	} else if cap(b.ring) > 64 && len(b.ring) < cap(b.ring)/4 {
		compacted := make([]Event, len(b.ring))
		copy(compacted, b.ring)
		b.ring = compacted
	}
}
