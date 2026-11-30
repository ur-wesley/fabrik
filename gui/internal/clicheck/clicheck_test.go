package clicheck

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

func TestCheckMissing(t *testing.T) {
	st := CheckWithOptions(context.Background(), "2.1.0", Options{
		ManagedPath:      filepath.Join(t.TempDir(), "fabrik"),
		ResolveCandidate: func(string) (string, string) { return "", "missing" },
		AttemptedPaths:   func(string) []string { return []string{"FABRIK_BIN=(unset)"} },
	})
	if st.Status != "missing" {
		t.Fatalf("got status %q, want missing", st.Status)
	}
	if st.GUIVersion != "2.1.0" {
		t.Fatalf("got gui_version %q, want 2.1.0", st.GUIVersion)
	}
}

func TestCheckVersionMatrix(t *testing.T) {
	cases := []struct {
		name       string
		guiVer     string
		cliOut     string
		wantStatus string
		mcpOK      bool
		snapshotOK bool
	}{
		{"matching", "2.1.0", "fabrik 2.1.0\n", "ok", true, true},
		{"outdated", "2.1.0", "fabrik 2.0.0\n", "outdated", true, true},
		{"newer_cli", "2.1.0", "fabrik 2.2.0\n", "mismatch", true, true},
		{"dev_cli_with_release_gui", "2.1.0", "fabrik dev\n", "outdated", true, true},
		{"release_cli_with_dev_gui", "dev", "fabrik 2.1.0\n", "ok", true, true},
		{"missing_mcp", "2.1.0", "fabrik 2.1.0\n", "broken", false, true},
		{"missing_snapshot", "2.1.0", "fabrik 2.1.0\n", "broken", true, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := CheckWithOptions(context.Background(), tc.guiVer, Options{
				ManagedPath:      filepath.Join(t.TempDir(), "fabrik"),
				ResolveCandidate: func(string) (string, string) { return "/tmp/fabrik", "path" },
				AttemptedPaths:   func(string) []string { return []string{"/tmp/fabrik"} },
				Probe: func(_ context.Context, _ string, args ...string) (string, error) {
					switch args[0] {
					case "version":
						return tc.cliOut, nil
					case "mcp":
						if !tc.mcpOK {
							return "unknown command mcp", errors.New("exit 1")
						}
						return "Stdio MCP server", nil
					case "graph":
						if !tc.snapshotOK {
							return "unknown command snapshot", errors.New("exit 1")
						}
						return "snapshot --json", nil
					}
					return "", nil
				},
			})
			if st.Status != tc.wantStatus {
				t.Fatalf("got status %q (err=%q), want %q", st.Status, st.Error, tc.wantStatus)
			}
		})
	}
}

// installProbe reports a healthy CLI at version cliVer for any install.
func installProbe(cliVer string) ProbeFn {
	return func(_ context.Context, _ string, args ...string) (string, error) {
		switch args[0] {
		case "version":
			return "fabrik " + cliVer + "\n", nil
		case "mcp":
			return "Stdio MCP server", nil
		case "graph":
			return "snapshot --json", nil
		}
		return "", nil
	}
}

func TestInstallOrUpdateFromMockRelease(t *testing.T) {
	platKey, err := canvasapi.CurrentPlatformKey()
	if err != nil || !canvasapi.IsReleaseTarget(platKey) {
		platKey = "linux_amd64"
	}
	asset, err := canvasapi.SelfUpdateAssetName(platKey)
	if err != nil {
		t.Fatalf("asset name: %v", err)
	}
	payload := []byte("fake-fabrik-binary-v2.1.0")
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])

	// A pinned install downloads directly (no API call), so only the
	// releases/download path is served; the API is deliberately absent.
	dlPrefix := "/ur-wesley/fabrik/releases/download/v2.1.0/"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case dlPrefix + asset:
			if _, writeErr := w.Write(payload); writeErr != nil {
				t.Errorf("write payload: %v", writeErr)
			}
		case dlPrefix + asset + ".sha256":
			if _, writeErr := fmt.Fprintf(w, "%s  %s\n", sumHex, asset); writeErr != nil {
				t.Errorf("write checksum: %v", writeErr)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	managed := filepath.Join(t.TempDir(), ".fabrik", "bin", clirunner.BinBaseName())
	runner := clirunner.New()
	opts := Options{
		APIBase:      srv.URL,
		DownloadBase: srv.URL,
		HTTPClient:   srv.Client(),
		PlatformKey:  func() (string, error) { return platKey, nil },
		ManagedPath:  managed,
		// The payload is not a runnable binary; verification is stubbed to report 2.1.0.
		VerifyRun: func(context.Context, string) (string, error) { return "fabrik 2.1.0\n", nil },
		ResolveCandidate: func(string) (string, string) {
			if _, statErr := os.Stat(managed); statErr == nil {
				return managed, "managed"
			}
			return "", "missing"
		},
		AttemptedPaths: func(string) []string { return []string{managed} },
		Probe:          installProbe("2.1.0"),
	}

	st, err := InstallOrUpdateWithOptions(context.Background(), runner, "2.1.0", opts)
	if err != nil {
		t.Fatalf("InstallOrUpdate failed: %v", err)
	}
	if st.Status != "ok" || st.Source != "managed" || st.CLIVersion != "2.1.0" || st.Warning != "" {
		t.Fatalf("unexpected status after install: %+v", st)
	}
	got, err := os.ReadFile(managed)
	if err != nil {
		t.Fatalf("read installed binary: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("binary content mismatch: got %q", string(got))
	}
}

// stubUpdateCLI replaces updateCLI for the test. The first call (pinned tag)
// returns firstErr and may call onPending; later calls return nil. It records
// every config it receives.
func stubUpdateCLI(t *testing.T, firstErr error, onPending string) *[]canvasapi.CLIUpdateConfig {
	t.Helper()
	var cfgs []canvasapi.CLIUpdateConfig
	orig := updateCLI
	t.Cleanup(func() { updateCLI = orig })
	updateCLI = func(ctx context.Context, cfg canvasapi.CLIUpdateConfig, deps canvasapi.CLIUpdateDeps) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Errorf("install context must carry a deadline")
		}
		cfgs = append(cfgs, cfg)
		if len(cfgs) == 1 {
			if onPending != "" && deps.OnPending != nil {
				deps.OnPending(onPending)
			}
			return firstErr
		}
		return nil
	}
	return &cfgs
}

func TestInstallOrUpdateFallbackWarning(t *testing.T) {
	cases := []struct {
		firstErr     error
		name         string
		wantFallback bool
	}{
		{fmt.Errorf("GET x: %w", canvasapi.ErrCLIReleaseNotFound), "release_not_found_falls_back", true},
		{fmt.Errorf("release v2.1.0 has no asset: %w", canvasapi.ErrCLIAssetMissing), "asset_missing_falls_back", true},
		{errors.New("checksum mismatch — refusing to update"), "checksum_mismatch_does_not_fall_back", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfgs := stubUpdateCLI(t, tc.firstErr, "")
			managed := filepath.Join(t.TempDir(), "fabrik")
			st, err := InstallOrUpdateWithOptions(context.Background(), nil, "2.1.0", Options{
				ManagedPath:      managed,
				ResolveCandidate: func(string) (string, string) { return managed, "managed" },
				AttemptedPaths:   func(string) []string { return []string{managed} },
				Probe:            installProbe("2.2.0"),
			})
			if !tc.wantFallback {
				if err == nil {
					t.Fatalf("expected error to surface without fallback")
				}
				if len(*cfgs) != 1 || st.Warning != "" {
					t.Fatalf("no fallback expected: calls=%d warning=%q", len(*cfgs), st.Warning)
				}
				return
			}
			if err != nil {
				t.Fatalf("fallback install failed: %v", err)
			}
			if len(*cfgs) != 2 || (*cfgs)[0].WantVersion != "v2.1.0" || (*cfgs)[1].WantVersion != "" {
				t.Fatalf("want pinned then latest, got %+v", *cfgs)
			}
			if !(*cfgs)[0].ExactVersion {
				t.Fatalf("pinned install must set ExactVersion")
			}
			want := "CLI v2.1.0 not published yet; installed latest (v2.2.0) instead"
			if st.Warning != want {
				t.Fatalf("warning = %q, want %q", st.Warning, want)
			}
			if st.Status != "mismatch" {
				t.Fatalf("status = %q, want mismatch (cli 2.2.0 vs gui 2.1.0)", st.Status)
			}
		})
	}
}

func TestInstallOrUpdatePendingRestart(t *testing.T) {
	const note = "update staged, will apply on exit (backup at x.old)"
	stubUpdateCLI(t, nil, note)
	managed := filepath.Join(t.TempDir(), "fabrik")
	st, err := InstallOrUpdateWithOptions(context.Background(), nil, "2.1.0", Options{
		ManagedPath:      managed,
		ResolveCandidate: func(string) (string, string) { return managed, "managed" },
		AttemptedPaths:   func(string) []string { return []string{managed} },
		Probe:            installProbe("2.1.0"),
	})
	if err != nil {
		t.Fatalf("pending install must not be an error: %v", err)
	}
	if st.Status != "pending_restart" {
		t.Fatalf("status = %q, want pending_restart", st.Status)
	}
	if st.Warning != note {
		t.Fatalf("warning = %q, want %q", st.Warning, note)
	}
}
