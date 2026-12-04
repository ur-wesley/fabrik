package remoteclient

import "testing"

func TestCallbackQueueBoundsAndReleasesSlice(t *testing.T) {
	q := newCallbackQueue()
	total := maxCallbackQueueItems + 250
	for i := 0; i < total; i++ {
		v := i
		q.push(func() { _ = v })
	}

	q.mu.Lock()
	gotLen := len(q.items)
	q.mu.Unlock()
	if gotLen != maxCallbackQueueItems {
		t.Fatalf("queued len = %d, want %d", gotLen, maxCallbackQueueItems)
	}

	stop := make(chan struct{})
	q.close()
	drained := 0
	for {
		fn, ok := q.pop(stop)
		if !ok {
			break
		}
		fn()
		drained++
	}
	if drained != maxCallbackQueueItems {
		t.Fatalf("drained = %d, want %d", drained, maxCallbackQueueItems)
	}
	q.mu.Lock()
	itemsNil := q.items == nil
	q.mu.Unlock()
	if !itemsNil {
		t.Fatal("expected q.items to be reset to nil after draining")
	}
}
