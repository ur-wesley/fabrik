package main

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

// newTestCoreServices returns a coreServices with every remote-capable service populated.
func newTestCoreServices() *coreServices {
	return &coreServices{
		Workspace:     &WorkspaceService{},
		Issues:        &IssueService{},
		Memory:        &MemoryService{},
		Graph:         &GraphService{},
		Git:           &GitService{},
		Terminal:      &TerminalService{},
		Canvas:        &CanvasService{},
		Chat:          &ChatService{},
		Scheduler:     &SchedulerService{},
		Workflows:     &WorkflowService{},
		Home:          &HomeService{},
		Files:         &FilesService{},
		ProjectConfig: &ProjectConfigService{},
		Sync:          &SyncService{},
		Team:          &TeamService{},
	}
}

func TestRemoteServiceMapNames(t *testing.T) {
	c := newTestCoreServices()

	got := make([]string, 0)
	for k := range c.remoteServiceMap(true) {
		got = append(got, k)
	}
	sort.Strings(got)
	want := []string{
		"CanvasService", "ChatService", "FilesService", "GitService", "GraphService", "HomeService",
		"IssueService", "MemoryService", "ProjectConfigService", "SchedulerService", "SyncService",
		"TeamService", "TerminalService", "WorkflowService", "WorkspaceService",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("remoteServiceMap(true) keys = %v, want %v", got, want)
	}

	disabled := c.remoteServiceMap(false)
	if _, ok := disabled["TerminalService"]; ok {
		t.Fatal("remoteServiceMap(false) must omit TerminalService")
	}
	if len(disabled) != len(want)-1 {
		t.Fatalf("remoteServiceMap(false) has %d keys, want %d", len(disabled), len(want)-1)
	}
}

func TestRemoteDeniedMethodsExist(t *testing.T) {
	m := newTestCoreServices().remoteServiceMap(true)
	if len(remoteDeniedMethods) == 0 {
		t.Fatal("remoteDeniedMethods is empty")
	}
	for entry := range remoteDeniedMethods {
		svcName, method, ok := strings.Cut(entry, ".")
		if !ok {
			t.Fatalf("denied entry %q is not Svc.Method", entry)
		}
		svc, found := m[svcName]
		if !found {
			t.Fatalf("denied entry %q: no service %q in remoteServiceMap", entry, svcName)
		}
		if _, found := reflect.TypeOf(svc).MethodByName(method); !found {
			t.Fatalf("denied entry %q: method %q not found on %T", entry, method, svc)
		}
	}
	for _, must := range []string{
		"WorkspaceService.SelectDirectory",
		"WorkspaceService.SelectCLIBinary",
		"WorkspaceService.ClearCustomCLIPath",
		"WorkspaceService.SuggestDirectories",
		"SchedulerService.RecoverOrphans",
	} {
		if !remoteDeniedMethods[must] {
			t.Fatalf("remoteDeniedMethods must include %s", must)
		}
	}
}

// daemonEnsureCall records one startup handshake the MCP daemon hook performed.
type daemonEnsureCall struct {
	binPath  string
	deadline time.Time
	bounded  bool
}

// stubDaemonEnsure swaps the startup handshake and reports it on the returned
// channel. The stub never spawns a daemon.
func stubDaemonEnsure(t *testing.T, err error) <-chan daemonEnsureCall {
	t.Helper()
	calls := make(chan daemonEnsureCall, 4)
	restore := ensureMCPDaemon
	ensureMCPDaemon = func(ctx context.Context, binPath string) (canvasapi.MCPDaemonInfo, error) {
		deadline, ok := ctx.Deadline()
		select {
		case calls <- daemonEnsureCall{binPath: binPath, deadline: deadline, bounded: ok}:
		default:
		}
		return canvasapi.MCPDaemonInfo{}, err
	}
	t.Cleanup(func() { ensureMCPDaemon = restore })
	return calls
}

// TestStartMCPDaemonBestEffortRunsAsyncAndBounded covers the startup handshake:
// it returns immediately, resolves the CLI binary in the goroutine, and gives
// the ensure call a bounded context so a hung daemon cannot stall startup.
func TestStartMCPDaemonBestEffortRunsAsyncAndBounded(t *testing.T) {
	calls := stubDaemonEnsure(t, errors.New("no daemon in this test"))
	t.Setenv("FABRIK_CANVAS_FAKE", "")
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	if skipBackgroundHostRuntime() {
		t.Fatal("background host runtime must be active for this test")
	}

	started := time.Now()
	startMCPDaemonBestEffort(context.Background(), clirunner.New())
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("startMCPDaemonBestEffort blocked for %v", elapsed)
	}

	select {
	case call := <-calls:
		if !call.bounded {
			t.Fatal("daemon ensure ran without a deadline")
		}
		if remaining := time.Until(call.deadline); remaining <= 0 || remaining > mcpDaemonEnsureTimeout {
			t.Fatalf("daemon ensure deadline %v outside (0, %v]", remaining, mcpDaemonEnsureTimeout)
		}
		if call.binPath == "" {
			t.Fatal("daemon ensure ran without a resolved fabrik binary path")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("daemon ensure never ran")
	}
}

// TestStartMCPDaemonBestEffortSkipsBackgroundHostRuntime covers the safety
// gates: a nil runner and the disabled background runtime never reach the
// daemon and never panic.
func TestStartMCPDaemonBestEffortSkipsBackgroundHostRuntime(t *testing.T) {
	calls := stubDaemonEnsure(t, nil)
	t.Setenv("FABRIK_CANVAS_FAKE", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")

	// A nil runner must return instead of panicking.
	startMCPDaemonBestEffort(context.Background(), nil)
	// The test process itself runs with the background host runtime off.
	if !skipBackgroundHostRuntime() {
		t.Fatal("background host runtime must be off in unit tests")
	}
	startMCPDaemonBestEffort(context.Background(), clirunner.New())
	startMCPDaemonBestEffort(nil, clirunner.New())

	select {
	case call := <-calls:
		t.Fatalf("daemon ensure ran with the background runtime off: %+v", call)
	case <-time.After(200 * time.Millisecond):
	}
}

// TestEnsureMCPDaemonMissingBinaryFailsFast proves the handshake the GUI fires
// in the background tolerates a missing or invalid CLI binary: it reports an
// error promptly instead of hanging or spawning anything.
func TestEnsureMCPDaemonMissingBinaryFailsFast(t *testing.T) {
	root := t.TempDir()
	t.Setenv("FABRIK_MCP_DAEMON_JSON", filepath.Join(root, "mcp-daemon.json"))
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(root, "memory"))
	t.Setenv("FABRIK_CANVAS_DIR", filepath.Join(root, "canvas"))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	started := time.Now()
	if _, err := canvasapi.EnsureMCPDaemon(ctx, filepath.Join(root, "missing-fabrik")); err == nil {
		t.Fatal("expected a missing fabrik binary to fail the daemon handshake")
	}
	if elapsed := time.Since(started); elapsed > mcpDaemonEnsureTimeout {
		t.Fatalf("daemon handshake with a missing binary took %v", elapsed)
	}
}
