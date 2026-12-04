package remoteserver

import (
	"strings"
	"testing"
	"time"
)

func TestBroadcasterEnforcesMaxBytesAndCompacts(t *testing.T) {
	b := NewBroadcaster(5000, time.Hour)
	b.SetMaxBytes(1024)

	payload := strings.Repeat("a", 400)
	for i := 0; i < 10; i++ {
		b.Emit("stream", payload)
	}

	b.mu.Lock()
	ringLen := len(b.ring)
	ringBytes := b.ringBytes
	b.mu.Unlock()

	if ringBytes > 1024 {
		t.Fatalf("ringBytes = %d, want <= 1024", ringBytes)
	}
	if ringLen >= 10 {
		t.Fatalf("expected old events pruned by byte limit, got ringLen=%d", ringLen)
	}
}
