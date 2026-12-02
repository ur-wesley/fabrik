package remoteserver

import (
	"encoding/json"
	"testing"
	"time"
)

func seqsOf(evs []Event) []uint64 {
	out := make([]uint64, len(evs))
	for i, e := range evs {
		out[i] = e.Seq
	}
	return out
}

func equalSeqs(a []uint64, b ...uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestBroadcastSeqMonotonic(t *testing.T) {
	b := NewBroadcaster(100, time.Hour)
	_, live, _, cancel := b.Subscribe(0)
	defer cancel()

	for i := 0; i < 5; i++ {
		b.Emit("tick", map[string]int{"i": i})
	}
	if got := b.LastSeq(); got != 5 {
		t.Fatalf("LastSeq = %d, want 5", got)
	}
	for want := uint64(1); want <= 5; want++ {
		ev := <-live
		if ev.Seq != want {
			t.Fatalf("live seq = %d, want %d", ev.Seq, want)
		}
		if ev.Name != "tick" {
			t.Fatalf("live name = %q, want tick", ev.Name)
		}
		if ev.At.IsZero() {
			t.Fatalf("At not set")
		}
	}
}

func TestBroadcastEventJSONExcludesAt(t *testing.T) {
	b := NewBroadcaster(10, time.Hour)
	_, live, _, cancel := b.Subscribe(0)
	defer cancel()
	b.Emit("progress", map[string]string{"job": "y"})
	ev := <-live
	raw, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["At"]; ok {
		t.Fatalf("At leaked into JSON: %s", raw)
	}
	if len(m) != 3 {
		t.Fatalf("expected exactly seq/name/data keys, got %s", raw)
	}
	for _, k := range []string{"seq", "name", "data"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("missing key %q in %s", k, raw)
		}
	}
	if string(m["data"]) != `{"job":"y"}` {
		t.Fatalf("data = %s", m["data"])
	}
}

func TestBroadcastReplayAfterN(t *testing.T) {
	b := NewBroadcaster(100, time.Hour)
	for i := 0; i < 5; i++ {
		b.Emit("e", i)
	}
	replay, live, resync, cancel := b.Subscribe(2)
	defer cancel()
	if resync {
		t.Fatal("unexpected resync")
	}
	if !equalSeqs(seqsOf(replay), 3, 4, 5) {
		t.Fatalf("replay seqs = %v, want [3 4 5]", seqsOf(replay))
	}
	b.Emit("e", 5)
	ev := <-live
	if ev.Seq != 6 {
		t.Fatalf("live seq = %d, want 6", ev.Seq)
	}
}

func TestBroadcastSinceZeroNoReplay(t *testing.T) {
	b := NewBroadcaster(100, time.Hour)
	b.Emit("e", 1)
	replay, live, resync, cancel := b.Subscribe(0)
	defer cancel()
	if resync || len(replay) != 0 {
		t.Fatalf("sinceSeq=0: replay=%v resync=%v", seqsOf(replay), resync)
	}
	b.Emit("e", 2)
	if ev := <-live; ev.Seq != 2 {
		t.Fatalf("live seq = %d, want 2", ev.Seq)
	}
}

func TestBroadcastSinceAtOrBeyondLastSeq(t *testing.T) {
	b := NewBroadcaster(100, time.Hour)
	for i := 0; i < 3; i++ {
		b.Emit("e", i)
	}
	for _, since := range []uint64{3, 10} {
		replay, _, resync, cancel := b.Subscribe(since)
		if resync || len(replay) != 0 {
			t.Fatalf("since=%d: replay=%v resync=%v", since, seqsOf(replay), resync)
		}
		cancel()
	}
}

func TestBroadcastResyncWhenRingOverflowed(t *testing.T) {
	b := NewBroadcaster(3, time.Hour)
	for i := 0; i < 5; i++ {
		b.Emit("e", i)
	} // ring holds seq 3,4,5

	replay, _, resync, cancel := b.Subscribe(1)
	cancel()
	if !resync || len(replay) != 0 {
		t.Fatalf("since=1: replay=%v resync=%v, want resync", seqsOf(replay), resync)
	}

	replay, _, resync, cancel = b.Subscribe(2)
	defer cancel()
	if resync {
		t.Fatal("since=2: unexpected resync (seq 3 still retained)")
	}
	if !equalSeqs(seqsOf(replay), 3, 4, 5) {
		t.Fatalf("since=2 replay = %v, want [3 4 5]", seqsOf(replay))
	}
}

func TestBroadcastResyncByAge(t *testing.T) {
	b := NewBroadcaster(100, 10*time.Minute)
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }

	b.Emit("old", 1)
	b.Emit("old", 2)
	clock = clock.Add(11 * time.Minute)
	b.Emit("new", 3) // prunes seq 1 and 2 by age; ring holds only seq 3

	replay, _, resync, cancel := b.Subscribe(1)
	cancel()
	if !resync || len(replay) != 0 {
		t.Fatalf("since=1 after age prune: replay=%v resync=%v, want resync", seqsOf(replay), resync)
	}

	replay, _, resync, cancel = b.Subscribe(2)
	cancel()
	if resync || !equalSeqs(seqsOf(replay), 3) {
		t.Fatalf("since=2 after age prune: replay=%v resync=%v, want [3]", seqsOf(replay), resync)
	}

	replay, _, resync, cancel = b.Subscribe(0)
	cancel()
	if resync || len(replay) != 0 {
		t.Fatalf("since=0: replay=%v resync=%v", seqsOf(replay), resync)
	}
}

func TestBroadcastAgeRetainsRecent(t *testing.T) {
	b := NewBroadcaster(100, 10*time.Minute)
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }

	b.Emit("a", 1)
	clock = clock.Add(5 * time.Minute)
	b.Emit("b", 2)
	clock = clock.Add(6 * time.Minute) // seq1 is 11m old, seq2 is 6m old
	b.Emit("c", 3)

	replay, _, resync, cancel := b.Subscribe(1)
	cancel()
	if resync {
		t.Fatal("unexpected resync for retained events")
	}
	if !equalSeqs(seqsOf(replay), 2, 3) {
		t.Fatalf("replay = %v, want [2 3]", seqsOf(replay))
	}
}

func TestBroadcastSlowSubscriberDropped(t *testing.T) {
	b := NewBroadcaster(5000, time.Hour)
	_, live, _, cancel := b.Subscribe(0)
	defer cancel()

	done := make(chan struct{})
	go func() {
		for i := 0; i < 1100; i++ { // never blocks, even though nobody reads
			b.Emit("e", i)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Emit blocked on slow subscriber")
	}

	count := 0
	timeout := time.After(5 * time.Second)
drain:
	for {
		select {
		case _, ok := <-live:
			if !ok {
				break drain
			}
			count++
		case <-timeout:
			t.Fatal("slow subscriber channel never closed")
		}
	}
	if count != 1024 {
		t.Fatalf("buffered events before close = %d, want 1024", count)
	}

	// cancel after slow-drop close must not panic, and further emits must work
	cancel()
	cancel()
	b.Emit("e", "after")
	if got := b.LastSeq(); got != 1101 {
		t.Fatalf("LastSeq = %d, want 1101", got)
	}
}

func TestBroadcastCancelIdempotent(t *testing.T) {
	b := NewBroadcaster(10, time.Hour)
	_, live, _, cancel := b.Subscribe(0)
	cancel()
	cancel()
	if _, ok := <-live; ok {
		t.Fatal("live channel should be closed after cancel")
	}
	b.Emit("e", 1) // must not panic sending to removed subscriber
}

func TestBroadcastMarshalErrorDropped(t *testing.T) {
	b := NewBroadcaster(10, time.Hour)
	_, live, _, cancel := b.Subscribe(0)
	defer cancel()

	b.Emit("bad", make(chan int)) // unsupported type
	if got := b.LastSeq(); got != 0 {
		t.Fatalf("LastSeq after marshal error = %d, want 0 (no seq consumed)", got)
	}
	select {
	case ev := <-live:
		t.Fatalf("unexpected event delivered: %+v", ev)
	default:
	}
	b.Emit("good", 1)
	if ev := <-live; ev.Seq != 1 {
		t.Fatalf("next seq = %d, want 1", ev.Seq)
	}
}

func TestBroadcastConcurrentEmitSubscribe(t *testing.T) {
	const total = 2000
	const mid = 1000
	b := NewBroadcaster(5000, time.Hour)

	midReached := make(chan struct{})
	go func() {
		for i := 1; i <= total; i++ {
			b.Emit("e", i)
			if i == mid {
				close(midReached)
			}
		}
	}()
	<-midReached
	since := b.LastSeq()
	replay, live, resync, cancel := b.Subscribe(since)
	defer cancel()
	if resync {
		t.Fatal("unexpected resync")
	}

	got := seqsOf(replay)
	last := since
	if n := len(got); n > 0 {
		last = got[n-1]
	}
	timeout := time.After(10 * time.Second)
	for last < total {
		select {
		case ev, ok := <-live:
			if !ok {
				t.Fatal("live channel closed unexpectedly")
			}
			got = append(got, ev.Seq)
			last = ev.Seq
		case <-timeout:
			t.Fatalf("timed out at seq %d", last)
		}
	}

	if len(got) != int(total-since) {
		t.Fatalf("received %d events, want %d", len(got), total-since)
	}
	for i, s := range got {
		if want := since + uint64(i) + 1; s != want {
			t.Fatalf("event %d: seq %d, want %d (lost or duplicated)", i, s, want)
		}
	}
}
