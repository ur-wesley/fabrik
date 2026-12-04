package terminal

import (
	"bytes"
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/aymanbagabas/go-pty"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

type pipeStubPTY struct {
	r *io.PipeReader
}

func (p *pipeStubPTY) Read(b []byte) (int, error)                                 { return p.r.Read(b) }
func (p *pipeStubPTY) Write(b []byte) (int, error)                                { return len(b), nil }
func (p *pipeStubPTY) Close() error                                               { return p.r.Close() }
func (p *pipeStubPTY) Name() string                                               { return "stub-pty" }
func (p *pipeStubPTY) Command(name string, args ...string) *pty.Cmd               { return nil }
func (p *pipeStubPTY) CommandContext(context.Context, string, ...string) *pty.Cmd { return nil }
func (p *pipeStubPTY) Resize(int, int) error                                      { return nil }
func (p *pipeStubPTY) Fd() uintptr                                                { return 0 }

func TestPumpOutputCapsEmittedChunkAndCoalescesBursts(t *testing.T) {
	pr, pw := io.Pipe()
	sess := &session{
		pty:     &pipeStubPTY{r: pr},
		done:    make(chan struct{}),
		readyCh: make(chan struct{}),
		ring:    newRingBuffer(ringBufferBytes),
		info: SessionInfo{
			ID:     "term-flood",
			Status: "running",
		},
	}

	var mu sync.Mutex
	var emitted []OutputEvent
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		pumpOutput(sess, events.Func(func(name string, data any) {
			if name == EventOutput {
				if ev, ok := data.(OutputEvent); ok {
					mu.Lock()
					emitted = append(emitted, ev)
					mu.Unlock()
				}
			}
		}))
	}()

	// Write > 160 KiB rapidly before closing pipe.
	chunk := bytes.Repeat([]byte("A"), 16*1024)
	for i := 0; i < 12; i++ {
		if _, err := pw.Write(chunk); err != nil {
			t.Fatalf("pipe write: %v", err)
		}
	}
	_ = pw.Close()

	select {
	case <-doneCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for pumpOutput to finish")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(emitted) == 0 {
		t.Fatal("expected emitted output events")
	}
	for i, ev := range emitted {
		if len(ev.Data) > maxBatchBytes {
			t.Fatalf("event %d exceeded maxBatchBytes: got %d > %d", i, len(ev.Data), maxBatchBytes)
		}
	}
}
