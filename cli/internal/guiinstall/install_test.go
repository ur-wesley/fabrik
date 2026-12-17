package guiinstall

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

func isolateEnv(t *testing.T) (canvasDir, dataDir string) {
	t.Helper()
	canvasDir = t.TempDir()
	dataDir = t.TempDir()
	t.Setenv("FABRIK_GUI_BIN", "")
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)
	t.Setenv("FABRIK_DATA_DIR", dataDir)
	return canvasDir, dataDir
}

func writeFakeExe(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fabrik-gui")
	if runtime.GOOS == "windows" {
		p += ".exe"
	}
	require.NoError(t, os.WriteFile(p, []byte("fake"), 0o755))
	if runtime.GOOS != "windows" {
		require.NoError(t, os.Chmod(p, 0o755))
	}
	return p
}

func startHost(t *testing.T, kind, exePath string) (string, *hostipc.Server) {
	t.Helper()
	dir := t.TempDir()
	srv, err := hostipc.NewServerWithOptions(dir, hostipc.ServerOptions{HostKind: kind, ExePath: exePath}, &hostipc.Handlers{
		CLIChatOpen: func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			return http.StatusOK, map[string]any{"ok": true, "admin": admin}
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = srv.Close() //nolint:errcheck // test teardown.
	})
	return dir, srv
}

func writeEngineLock(t *testing.T, globalDir, body string) {
	t.Helper()
	serverDir := filepath.Join(globalDir, "server")
	require.NoError(t, os.MkdirAll(serverDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(serverDir, "engine.lock"), []byte(body), 0o600))
}

func TestInstallRecordRoundTrip(t *testing.T) {
	dir := t.TempDir()
	rec := InstallRecord{
		ExePath:    filepath.Join(dir, "fabrik-gui.exe"),
		AppImage:   "",
		AppVersion: "0.9.0",
		Platform:   "windows",
		UpdatedAt:  "2026-12-14T00:00:00Z",
	}
	require.NoError(t, WriteInstallRecord(dir, rec))

	got, err := ReadInstallRecord(dir)
	require.NoError(t, err)
	assert.Equal(t, rec, got)

	fi, err := os.Stat(filepath.Join(dir, "gui-install.json"))
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
	}

	// Empty dir resolves via FABRIK_DATA_DIR.
	dataDir := t.TempDir()
	t.Setenv("FABRIK_DATA_DIR", dataDir)
	require.NoError(t, WriteInstallRecord("", rec))
	got2, err := ReadInstallRecord("")
	require.NoError(t, err)
	assert.Equal(t, rec, got2)

	// Missing record is an error.
	_, err = ReadInstallRecord(t.TempDir())
	require.Error(t, err)
}

func TestDetectEnv(t *testing.T) {
	isolateEnv(t)
	exe := writeFakeExe(t)
	t.Setenv("FABRIK_GUI_BIN", "  "+exe+"  ")

	info, err := DetectWithDeps(context.Background(), DetectDeps{
		DefaultGlobalDir: func() (string, error) { return t.TempDir(), nil },
		CandidatePaths:   func() []string { return nil },
	})
	require.NoError(t, err)
	assert.True(t, info.Installed)
	assert.Equal(t, exe, info.ExePath)
	assert.Equal(t, "env", info.Source)
	assert.False(t, info.Running)
}

func TestDetectEnvDisabledValues(t *testing.T) {
	for _, v := range []string{"none", "NONE", "0", "false", "False"} {
		isolateEnv(t)
		exe := writeFakeExe(t)
		t.Setenv("FABRIK_GUI_BIN", v)
		info, err := DetectWithDeps(context.Background(), DetectDeps{
			DefaultGlobalDir: func() (string, error) { return t.TempDir(), nil },
			CandidatePaths:   func() []string { return []string{exe} },
		})
		require.ErrorIs(t, err, ErrGUINotInstalled, "value %q", v)
		assert.Equal(t, InstallInfo{}, info)
	}
}

func TestDetectEnvMissingFallsThrough(t *testing.T) {
	isolateEnv(t)
	t.Setenv("FABRIK_GUI_BIN", filepath.Join(t.TempDir(), "missing-gui"))
	osExe := writeFakeExe(t)
	info, err := DetectWithDeps(context.Background(), DetectDeps{
		DefaultGlobalDir: func() (string, error) { return t.TempDir(), nil },
		CandidatePaths:   func() []string { return []string{osExe} },
	})
	require.NoError(t, err)
	assert.Equal(t, "os", info.Source)
	assert.Equal(t, osExe, info.ExePath)
}

func TestDetectLiveGUI(t *testing.T) {
	_, dataDir := isolateEnv(t)
	exe := writeFakeExe(t)
	canvasDir, _ := startHost(t, "gui", exe)
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)

	info, err := DetectWithDeps(context.Background(), DetectDeps{
		DefaultGlobalDir: func() (string, error) { return dataDir, nil },
		CandidatePaths:   func() []string { return nil },
	})
	require.NoError(t, err)
	assert.True(t, info.Installed)
	assert.True(t, info.Running)
	assert.Equal(t, "live", info.Source)
	assert.Equal(t, os.Getpid(), info.PID)
	assert.Equal(t, exe, info.ExePath)
	assert.Equal(t, "gui", info.HostKind)
}

func TestDetectEnvPopulatesRunningFromLiveGUI(t *testing.T) {
	_, dataDir := isolateEnv(t)
	liveExe := writeFakeExe(t)
	envExe := writeFakeExe(t)
	canvasDir, _ := startHost(t, "gui", liveExe)
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)
	t.Setenv("FABRIK_GUI_BIN", envExe)

	info, err := DetectWithDeps(context.Background(), DetectDeps{
		DefaultGlobalDir: func() (string, error) { return dataDir, nil },
		CandidatePaths:   func() []string { return nil },
	})
	require.NoError(t, err)
	assert.Equal(t, "env", info.Source)
	assert.Equal(t, envExe, info.ExePath)
	assert.True(t, info.Running)
	assert.Equal(t, os.Getpid(), info.PID)
}

func TestDetectServerHostIsNotGUI(t *testing.T) {
	_, dataDir := isolateEnv(t)
	exe := writeFakeExe(t)
	canvasDir, _ := startHost(t, "server", exe)
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)

	_, err := DetectWithDeps(context.Background(), DetectDeps{
		DefaultGlobalDir: func() (string, error) { return dataDir, nil },
		CandidatePaths:   func() []string { return nil },
	})
	require.ErrorIs(t, err, ErrGUINotInstalled)
}

func TestDetectLiveWithMissingExeIgnored(t *testing.T) {
	_, dataDir := isolateEnv(t)
	canvasDir, _ := startHost(t, "gui", filepath.Join(t.TempDir(), "gone.exe"))
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)

	_, err := DetectWithDeps(context.Background(), DetectDeps{
		DefaultGlobalDir: func() (string, error) { return dataDir, nil },
		CandidatePaths:   func() []string { return nil },
	})
	require.ErrorIs(t, err, ErrGUINotInstalled)
}

func TestDetectRecord(t *testing.T) {
	_, dataDir := isolateEnv(t)
	exe := writeFakeExe(t)
	require.NoError(t, WriteInstallRecord(dataDir, InstallRecord{
		ExePath:    exe,
		AppVersion: "1.2.3",
		UpdatedAt:  "2026-12-14T00:00:00Z",
	}))

	info, err := DetectWithDeps(context.Background(), DetectDeps{
		CandidatePaths: func() []string { return nil },
	})
	require.NoError(t, err)
	assert.True(t, info.Installed)
	assert.Equal(t, "record", info.Source)
	assert.Equal(t, exe, info.ExePath)
	assert.Equal(t, "1.2.3", info.AppVersion)
}

func TestDetectRecordPrefersAppImage(t *testing.T) {
	_, dataDir := isolateEnv(t)
	exe := writeFakeExe(t)
	appImage := writeFakeExe(t)
	require.NoError(t, WriteInstallRecord(dataDir, InstallRecord{
		ExePath:    exe,
		AppImage:   appImage,
		AppVersion: "2.0.0",
		UpdatedAt:  "2026-12-14T00:00:00Z",
	}))

	info, err := DetectWithDeps(context.Background(), DetectDeps{
		CandidatePaths: func() []string { return nil },
	})
	require.NoError(t, err)
	assert.Equal(t, "record", info.Source)
	assert.Equal(t, appImage, info.ExePath)
}

func TestDetectStaleRecordIgnored(t *testing.T) {
	_, dataDir := isolateEnv(t)
	deleted := filepath.Join(t.TempDir(), "deleted-gui.exe")
	require.NoError(t, WriteInstallRecord(dataDir, InstallRecord{
		ExePath:    deleted,
		AppVersion: "1.2.3",
		UpdatedAt:  "2026-12-14T00:00:00Z",
	}))
	osExe := writeFakeExe(t)

	info, err := DetectWithDeps(context.Background(), DetectDeps{
		CandidatePaths: func() []string { return []string{osExe} },
	})
	require.NoError(t, err)
	assert.Equal(t, "os", info.Source)
	assert.Equal(t, osExe, info.ExePath)

	// Without OS candidates the stale record yields not installed.
	_, err = DetectWithDeps(context.Background(), DetectDeps{
		CandidatePaths: func() []string { return nil },
	})
	require.ErrorIs(t, err, ErrGUINotInstalled)
}

func TestDetectOSCandidatesOrder(t *testing.T) {
	_, dataDir := isolateEnv(t)
	exe := writeFakeExe(t)
	info, err := DetectWithDeps(context.Background(), DetectDeps{
		DefaultGlobalDir: func() (string, error) { return dataDir, nil },
		CandidatePaths: func() []string {
			return []string{
				filepath.Join(t.TempDir(), "nope.exe"),
				"",
				exe,
			}
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "os", info.Source)
	assert.Equal(t, exe, info.ExePath)
}

func TestDetectNotInstalled(t *testing.T) {
	_, dataDir := isolateEnv(t)
	info, err := DetectWithDeps(context.Background(), DetectDeps{
		DefaultGlobalDir: func() (string, error) { return dataDir, nil },
		CandidatePaths:   func() []string { return nil },
	})
	require.ErrorIs(t, err, ErrGUINotInstalled)
	assert.Equal(t, InstallInfo{}, info)
}

func TestCheckEngineConflictNoLock(t *testing.T) {
	isolateEnv(t)
	require.NoError(t, CheckEngineConflict(t.TempDir()))
}

func TestCheckEngineConflictStaleHost(t *testing.T) {
	isolateEnv(t)
	globalDir := t.TempDir()
	writeEngineLock(t, globalDir, fmt.Sprintf(`{"pid":4242,"host":"h","kind":"server","since":%q}`, time.Now().UTC().Format(time.RFC3339)))
	// No live host in FABRIK_CANVAS_DIR -> stale lock, no conflict.
	require.NoError(t, CheckEngineConflict(globalDir))
}

func TestCheckEngineConflictLiveServer(t *testing.T) {
	canvasDir, _ := isolateEnv(t)
	exe := writeFakeExe(t)
	liveCanvasDir, _ := startHost(t, "server", exe)
	t.Setenv("FABRIK_CANVAS_DIR", liveCanvasDir)
	_ = canvasDir
	globalDir := t.TempDir()
	writeEngineLock(t, globalDir, fmt.Sprintf(`{"pid":4242,"host":"h","kind":"server","since":%q}`, time.Now().UTC().Format(time.RFC3339)))

	err := CheckEngineConflict(globalDir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "fabrik-server (pid 4242) holds the local engine lock")
	assert.Contains(t, err.Error(), "stop fabrik-server before starting the desktop GUI")

	// Empty globalDir resolves via store.DefaultGlobalDir (FABRIK_DATA_DIR).
	t.Setenv("FABRIK_DATA_DIR", globalDir)
	err = CheckEngineConflict("")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "pid 4242")
}

func TestCheckEngineConflictKindGUIOrCorrupt(t *testing.T) {
	_, _ = isolateEnv(t)
	exe := writeFakeExe(t)
	liveCanvasDir, _ := startHost(t, "server", exe)
	t.Setenv("FABRIK_CANVAS_DIR", liveCanvasDir)

	globalDir := t.TempDir()
	writeEngineLock(t, globalDir, fmt.Sprintf(`{"pid":123,"host":"h","kind":"gui","since":%q}`, time.Now().UTC().Format(time.RFC3339)))
	require.NoError(t, CheckEngineConflict(globalDir))

	writeEngineLock(t, globalDir, "{not json")
	require.NoError(t, CheckEngineConflict(globalDir))
}

func TestEnsureRunningAlreadyLive(t *testing.T) {
	_, _ = isolateEnv(t)
	exe := writeFakeExe(t)
	canvasDir, _ := startHost(t, "gui", exe)
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)

	deps := ensureDeps{
		detect: func(context.Context) (InstallInfo, error) {
			return InstallInfo{Installed: true, ExePath: exe, Source: "env"}, nil
		},
		spawn: func(string, []string, bool) (func() error, error) {
			t.Fatal("spawn must not be called when the GUI is already running")
			return nil, nil
		},
		checkConflict: func(string) error {
			t.Fatal("conflict check must not run for a live GUI")
			return nil
		},
	}

	client, info, err := ensureRunning(context.Background(), LaunchOptions{}, deps)
	require.NoError(t, err)
	require.NotNil(t, client)
	assert.True(t, info.Running)
	assert.Equal(t, os.Getpid(), info.PID)
	assert.Equal(t, "gui", info.HostKind)

	raw, status, err := client.Post(context.Background(), "/v1/cli/chat/open", []byte(`{}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, string(raw), `"admin":true`)
}

func TestEnsureRunningDetectError(t *testing.T) {
	_, _ = isolateEnv(t)
	deps := ensureDeps{
		detect: func(context.Context) (InstallInfo, error) {
			return InstallInfo{}, ErrGUINotInstalled
		},
	}
	client, info, err := ensureRunning(context.Background(), LaunchOptions{}, deps)
	require.ErrorIs(t, err, ErrGUINotInstalled)
	assert.Nil(t, client)
	assert.Equal(t, InstallInfo{}, info)
}

func TestEnsureRunningConflict(t *testing.T) {
	_, _ = isolateEnv(t)
	exe := writeFakeExe(t)
	conflictErr := errors.New("engine locked by server")
	spawned := false
	deps := ensureDeps{
		detect: func(context.Context) (InstallInfo, error) {
			return InstallInfo{Installed: true, ExePath: exe, Source: "env"}, nil
		},
		loadClient: func(string) (*hostipc.Client, error) {
			return nil, errors.New("no host")
		},
		checkConflict: func(string) error { return conflictErr },
		spawn: func(string, []string, bool) (func() error, error) {
			spawned = true
			return nil, nil
		},
	}
	client, _, err := ensureRunning(context.Background(), LaunchOptions{}, deps)
	require.ErrorIs(t, err, conflictErr)
	assert.Nil(t, client)
	assert.False(t, spawned, "must not spawn when the engine lock conflicts")
}

func TestEnsureRunningSpawnError(t *testing.T) {
	_, _ = isolateEnv(t)
	exe := writeFakeExe(t)
	deps := ensureDeps{
		detect: func(context.Context) (InstallInfo, error) {
			return InstallInfo{Installed: true, ExePath: exe, Source: "env"}, nil
		},
		loadClient: func(string) (*hostipc.Client, error) {
			return nil, errors.New("no host")
		},
		checkConflict: func(string) error { return nil },
		spawn: func(string, []string, bool) (func() error, error) {
			return nil, errors.New("boom")
		},
	}
	client, _, err := ensureRunning(context.Background(), LaunchOptions{}, deps)
	require.Error(t, err)
	assert.Nil(t, client)
	assert.Contains(t, err.Error(), "start fabrik desktop GUI")
	assert.Contains(t, err.Error(), "boom")
}

func TestEnsureRunningChildExitsNonZeroFailsFast(t *testing.T) {
	_, _ = isolateEnv(t)
	exe := writeFakeExe(t)
	deps := ensureDeps{
		detect: func(context.Context) (InstallInfo, error) {
			return InstallInfo{Installed: true, ExePath: exe, Source: "env"}, nil
		},
		loadClient: func(string) (*hostipc.Client, error) {
			return nil, errors.New("no host")
		},
		checkConflict: func(string) error { return nil },
		spawn: func(string, []string, bool) (func() error, error) {
			return func() error { return errors.New("exit status 1") }, nil
		},
	}
	start := time.Now()
	client, _, err := ensureRunning(context.Background(), LaunchOptions{Timeout: 5 * time.Second}, deps)
	require.Error(t, err)
	assert.Nil(t, client)
	assert.Contains(t, err.Error(), "exited before becoming ready")
	assert.Less(t, time.Since(start), 2*time.Second, "non-zero exit must fail fast")
}

func TestEnsureRunningSpawnThenReadyWithHandoff(t *testing.T) {
	_, _ = isolateEnv(t)
	exe := writeFakeExe(t)
	canvasDir, _ := startHost(t, "gui", exe)
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)

	var spawned int32
	var loadCalls int32
	var gotExe string
	var gotArgs []string
	var gotBackground bool

	deps := ensureDeps{
		detect: func(context.Context) (InstallInfo, error) {
			return InstallInfo{Installed: true, ExePath: exe, Source: "env"}, nil
		},
		loadClient: func(string) (*hostipc.Client, error) {
			if atomic.LoadInt32(&spawned) == 0 {
				return nil, errors.New("no host yet")
			}
			if atomic.AddInt32(&loadCalls, 1) == 1 {
				return nil, errors.New("still starting")
			}
			return hostipc.LoadClient(canvasDir)
		},
		checkConflict: func(string) error { return nil },
		spawn: func(exePath string, args []string, background bool) (func() error, error) {
			gotExe = exePath
			gotArgs = append([]string(nil), args...)
			gotBackground = background
			atomic.StoreInt32(&spawned, 1)
			// Exit 0 simulates single-instance handoff; caller keeps polling.
			return func() error { return nil }, nil
		},
	}

	client, info, err := ensureRunning(context.Background(), LaunchOptions{Background: true, Timeout: 3 * time.Second}, deps)
	require.NoError(t, err)
	require.NotNil(t, client)
	assert.Equal(t, exe, gotExe)
	assert.Equal(t, []string{"--background"}, gotArgs)
	assert.True(t, gotBackground)
	assert.True(t, info.Running)
	assert.Equal(t, os.Getpid(), info.PID)
	assert.Equal(t, "gui", info.HostKind)

	raw, status, err := client.Post(context.Background(), "/v1/cli/chat/open", []byte(`{}`))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, string(raw), `"admin":true`)
}

func TestEnsureRunningNoBackgroundArg(t *testing.T) {
	_, _ = isolateEnv(t)
	exe := writeFakeExe(t)
	canvasDir, _ := startHost(t, "gui", exe)
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)

	var gotArgs []string
	var gotBackground bool
	var spawned int32
	var loadCalls int32
	deps := ensureDeps{
		detect: func(context.Context) (InstallInfo, error) {
			return InstallInfo{Installed: true, ExePath: exe, Source: "env"}, nil
		},
		loadClient: func(string) (*hostipc.Client, error) {
			if atomic.LoadInt32(&spawned) == 0 {
				return nil, errors.New("no host yet")
			}
			atomic.AddInt32(&loadCalls, 1)
			return hostipc.LoadClient(canvasDir)
		},
		checkConflict: func(string) error { return nil },
		spawn: func(exePath string, args []string, background bool) (func() error, error) {
			gotArgs = append([]string(nil), args...)
			gotBackground = background
			atomic.StoreInt32(&spawned, 1)
			return func() error { return nil }, nil
		},
	}
	client, _, err := ensureRunning(context.Background(), LaunchOptions{Timeout: 3 * time.Second}, deps)
	require.NoError(t, err)
	require.NotNil(t, client)
	assert.Empty(t, gotArgs)
	assert.False(t, gotBackground)
}

func TestEnsureRunningTimeout(t *testing.T) {
	_, _ = isolateEnv(t)
	exe := writeFakeExe(t)
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	deps := ensureDeps{
		detect: func(context.Context) (InstallInfo, error) {
			return InstallInfo{Installed: true, ExePath: exe, Source: "env"}, nil
		},
		loadClient: func(string) (*hostipc.Client, error) {
			return nil, errors.New("never ready")
		},
		checkConflict: func(string) error { return nil },
		spawn: func(string, []string, bool) (func() error, error) {
			return func() error {
				<-block
				return nil
			}, nil
		},
	}
	client, _, err := ensureRunning(context.Background(), LaunchOptions{Timeout: 80 * time.Millisecond}, deps)
	require.Error(t, err)
	assert.Nil(t, client)
	assert.Contains(t, err.Error(), "timed out waiting for fabrik desktop GUI")
}

func TestEnsureRunningContextCanceled(t *testing.T) {
	_, _ = isolateEnv(t)
	exe := writeFakeExe(t)
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	deps := ensureDeps{
		detect: func(context.Context) (InstallInfo, error) {
			return InstallInfo{Installed: true, ExePath: exe, Source: "env"}, nil
		},
		loadClient: func(string) (*hostipc.Client, error) {
			return nil, errors.New("never ready")
		},
		checkConflict: func(string) error { return nil },
		spawn: func(string, []string, bool) (func() error, error) {
			return func() error {
				<-block
				return nil
			}, nil
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	client, _, err := ensureRunning(ctx, LaunchOptions{Timeout: 5 * time.Second}, deps)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Nil(t, client)
}

func TestInstallRecordJSONShape(t *testing.T) {
	raw, err := json.Marshal(InstallInfo{
		Installed:  true,
		ExePath:    "/x/fabrik-gui",
		Source:     "live",
		Running:    true,
		PID:        7,
		HostKind:   "gui",
		AppVersion: "1.0.0",
	})
	require.NoError(t, err)
	var m map[string]any
	require.NoError(t, json.Unmarshal(raw, &m))
	assert.Equal(t, true, m["installed"])
	assert.Equal(t, "/x/fabrik-gui", m["exe_path"])
	assert.Equal(t, "live", m["source"])
	assert.Equal(t, true, m["running"])
	assert.Equal(t, float64(7), m["pid"])
}
