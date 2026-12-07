package providerauth

import (
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

type spyEvent struct {
	name string
	data any
}

type spy struct {
	mu     sync.Mutex
	events []spyEvent
}

func (s *spy) Emit(name string, data any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, spyEvent{name: name, data: data})
}

func (s *spy) names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.events))
	for _, e := range s.events {
		out = append(out, e.name)
	}
	return out
}

func (s *spy) outputData() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b strings.Builder
	for _, e := range s.events {
		if e.name != EventOutput {
			continue
		}
		if oe, ok := e.data.(OutputEvent); ok {
			b.WriteString(oe.Data)
		}
	}
	return b.String()
}

// echoSpec returns a trivial spec that prints hi and exits, on any platform.
func echoSpec() canvasapi.ProviderAuthCommandSpec {
	if runtime.GOOS == "windows" {
		return canvasapi.ProviderAuthCommandSpec{
			Provider: "test",
			Binary:   "cmd.exe",
			Args:     []string{"/C", "echo hi"},
		}
	}
	return canvasapi.ProviderAuthCommandSpec{
		Provider: "test",
		Binary:   "sh",
		Args:     []string{"-c", "echo hi"},
	}
}

// idleSpec returns a spec whose process stays alive until killed, on any platform.
func idleSpec() canvasapi.ProviderAuthCommandSpec {
	if runtime.GOOS == "windows" {
		return canvasapi.ProviderAuthCommandSpec{
			Provider: "test",
			Binary:   "cmd.exe",
			Args:     []string{},
		}
	}
	return canvasapi.ProviderAuthCommandSpec{
		Provider: "test",
		Binary:   "sleep",
		Args:     []string{"30"},
	}
}

func TestClampDims(t *testing.T) {
	if c, r := clampDims(0, 0); c != 80 || r != 24 {
		t.Fatalf("clampDims(0,0) = %d,%d, want 80,24", c, r)
	}
	if c, r := clampDims(1, 1); c != 20 || r != 5 {
		t.Fatalf("clampDims(1,1) = %d,%d, want 20,5", c, r)
	}
	if c, r := clampDims(1000, 1000); c != 500 || r != 200 {
		t.Fatalf("clampDims(1000,1000) = %d,%d, want 500,200", c, r)
	}
}

func TestStartSpecRejectsBadInput(t *testing.T) {
	mgr := NewManager(nil, nil)
	defer mgr.Shutdown()

	if _, err := mgr.StartSpec(echoSpec(), "bogus", 80, 24); err == nil {
		t.Fatal("StartSpec with bad mode: want error")
	}
	bad := echoSpec()
	bad.Binary = ""
	if _, err := mgr.StartSpec(bad, "login", 80, 24); err == nil {
		t.Fatal("StartSpec with empty binary: want error")
	}
	if _, err := mgr.StartSpec(echoSpec(), "LOGIN", 0, 0); err != nil {
		t.Fatalf("StartSpec normalizes mode case: %v", err)
	}
}

func TestStartSpecLifecycle(t *testing.T) {
	em := &spy{}
	exited := make(chan string, 1)
	mgr := NewManager(em, func(provider string) { exited <- provider })
	defer mgr.Shutdown()

	info, err := mgr.StartSpec(echoSpec(), "login", 0, 0)
	if err != nil {
		t.Fatalf("StartSpec: %v", err)
	}
	if info.ID == "" || info.Status != "running" {
		t.Fatalf("unexpected session info: %+v", info)
	}
	if info.Cols != 80 || info.Rows != 24 {
		t.Fatalf("default dims = %d,%d, want 80,24", info.Cols, info.Rows)
	}
	if info.Mode != "login" || info.Provider != "test" {
		t.Fatalf("unexpected session info: %+v", info)
	}

	select {
	case provider := <-exited:
		if provider != "test" {
			t.Fatalf("onExit provider = %q, want test", provider)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for session exit")
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		snap, err := mgr.Info(info.ID)
		if err != nil {
			t.Fatalf("Info: %v", err)
		}
		if snap.Status == "exited" {
			if snap.ExitCode == nil {
				t.Fatalf("exited session has no exit code: %+v", snap)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for exited status: %+v", snap)
		}
		time.Sleep(50 * time.Millisecond)
	}

	deadline = time.Now().Add(10 * time.Second)
	for {
		if strings.Contains(em.outputData(), "hi") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("did not observe echoed output, events = %v", em.names())
		}
		time.Sleep(50 * time.Millisecond)
	}

	sawState := false
	for _, n := range em.names() {
		if n == EventState {
			sawState = true
		}
	}
	if !sawState {
		t.Fatal("no provider-auth-state event emitted")
	}

	if err := mgr.Write(info.ID, "x"); err == nil {
		t.Fatal("Write to exited session: want error")
	}
	if err := mgr.Close(info.ID); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := mgr.Info(info.ID); err == nil {
		t.Fatal("Info after Close: want error")
	}
}

func TestWriteResizeCloseUnknown(t *testing.T) {
	mgr := NewManager(nil, nil)
	defer mgr.Shutdown()

	if err := mgr.Write("nope", "x"); err == nil {
		t.Fatal("Write unknown: want error")
	}
	if err := mgr.Resize("nope", 80, 24); err == nil {
		t.Fatal("Resize unknown: want error")
	}
	if err := mgr.Close("nope"); err != nil {
		t.Fatalf("Close unknown should be nil: %v", err)
	}
}

func TestShutdownClosesRunning(t *testing.T) {
	mgr := NewManager(nil, nil)

	info, err := mgr.StartSpec(idleSpec(), "logout", 80, 24)
	if err != nil {
		t.Fatalf("StartSpec: %v", err)
	}
	if info.Mode != "logout" {
		t.Fatalf("mode = %q, want logout", info.Mode)
	}
	if err := mgr.Resize(info.ID, 100, 30); err != nil {
		t.Fatalf("Resize running: %v", err)
	}
	snap, err := mgr.Info(info.ID)
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if snap.Cols != 100 || snap.Rows != 30 {
		t.Fatalf("dims = %d,%d, want 100,30", snap.Cols, snap.Rows)
	}

	mgr.Shutdown()
	if _, err := mgr.Info(info.ID); err == nil {
		t.Fatal("Info after Shutdown: want error")
	}
}
