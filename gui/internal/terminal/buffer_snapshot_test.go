package terminal

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestBufferSnapshotSeqMatchesLastRecordedChunk(t *testing.T) {
	sess := &session{ring: newRingBuffer(1024)}
	first := sess.recordOutput([]byte("a"))
	last := sess.recordOutput([]byte("bc"))

	if first != 1 || last != 2 {
		t.Fatalf("seq = %d, %d; want 1, 2", first, last)
	}
	snap := sess.bufferSnapshot()
	if snap.Data != "abc" {
		t.Fatalf("snapshot data = %q, want %q", snap.Data, "abc")
	}
	if snap.Seq != last {
		t.Fatalf("snapshot seq = %d, want the last emitted chunk seq %d", snap.Seq, last)
	}
}

func TestBufferSnapshotIsEmptyBeforeAnyOutput(t *testing.T) {
	sess := &session{ring: newRingBuffer(64)}
	snap := sess.bufferSnapshot()
	if snap.Data != "" || snap.Seq != 0 {
		t.Fatalf("empty snapshot = %+v, want zero value", snap)
	}
}

// Concurrent writes and snapshots must agree: a snapshot holds exactly the chunks 1..Seq in order.
func TestBufferSnapshotConcurrentWritesStayConsistent(t *testing.T) {
	const chunks = 2000
	sess := &session{ring: newRingBuffer(1 << 20)}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 1; i <= chunks; i++ {
			sess.recordOutput([]byte(fmt.Sprintf("%d;", i)))
		}
	}()

	for n := 0; n < 200; n++ {
		snap := sess.bufferSnapshot()
		var want strings.Builder
		for i := int64(1); i <= snap.Seq; i++ {
			fmt.Fprintf(&want, "%d;", i)
		}
		if snap.Data != want.String() {
			t.Fatalf("snapshot with seq %d holds %q, want chunks 1..%d", snap.Seq, snap.Data, snap.Seq)
		}
	}
	wg.Wait()

	final := sess.bufferSnapshot()
	if final.Seq != chunks {
		t.Fatalf("final seq = %d, want %d", final.Seq, chunks)
	}
}
