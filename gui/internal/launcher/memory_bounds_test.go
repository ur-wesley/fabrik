package launcher

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/events"
)

func TestPipeStreamTruncatesLinesAndCoalescesBursts(t *testing.T) {
	var mu sync.Mutex
	var emitted []LogEvent
	mgr := NewManager(events.Func(func(name string, data any) {
		if name == "launcher:log" {
			if ev, ok := data.(LogEvent); ok {
				mu.Lock()
				emitted = append(emitted, ev)
				mu.Unlock()
			}
		}
	}))

	// Build 1000 lines (~120 bytes each = ~120 KB) + 1 oversized line (>32 KB).
	var input bytes.Buffer
	input.WriteString(strings.Repeat("X", maxLauncherLogLineBytes+2048))
	input.WriteByte('\n')
	for i := 0; i < 1000; i++ {
		input.WriteString(strings.Repeat("y", 100))
		input.WriteByte('\n')
	}

	var wg sync.WaitGroup
	wg.Add(1)
	mgr.pipeStream(&wg, &input, "info", LaunchRequest{RunID: "r1", StackID: "s1"}, nil)
	wg.Wait()

	mu.Lock()
	defer mu.Unlock()
	if len(emitted) == 0 {
		t.Fatal("expected emitted launcher:log events")
	}
	// Should coalesce well below 1001 events.
	if len(emitted) > 20 {
		t.Fatalf("expected burst coalescing (<= 20 events), got %d events", len(emitted))
	}
	if !strings.Contains(emitted[0].Message, "… [truncated]") {
		t.Fatalf("expected oversized first line to be truncated, got len=%d", len(emitted[0].Message))
	}
}
