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
		mcpOK      bool
		snapshotOK bool
		wantStatus string
	}{
		{"matching", "2.1.0", "fabrik 2.1.0\n", true, true, "ok"},
		{"outdated", "2.1.0", "fabrik 2.0.0\n", true, true, "outdated"},
		{"newer_cli", "2.1.0", "fabrik 2.2.0\n", true, true, "mismatch"},
		{"dev_cli_with_release_gui", "2.1.0", "fabrik dev\n", true, true, "outdated"},
		{"release_cli_with_dev_gui", "dev", "fabrik 2.1.0\n", true, true, "ok"},
		{"missing_mcp", "2.1.0", "fabrik 2.1.0\n", false, true, "broken"},
		{"missing_snapshot", "2.1.0", "fabrik 2.1.0\n", true, false, "broken"},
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

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/ur-wesley/fabrik/releases/tags/v2.1.0", "/repos/ur-wesley/fabrik/releases/latest":
			fmt.Fprintf(
				w,
				`{"tag_name":"v2.1.0","assets":[{"name":%q,"browser_download_url":%q},{"name":%q,"browser_download_url":%q}]}`,
				asset, srv.URL+"/dl/"+asset,
				asset+".sha256", srv.URL+"/dl/"+asset+".sha256",
			)
		case "/dl/" + asset:
			_, _ = w.Write(payload)
		case "/dl/" + asset + ".sha256":
			fmt.Fprintf(w, "%s  %s\n", sumHex, asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	managed := filepath.Join(t.TempDir(), ".fabrik", "bin", clirunner.BinBaseName())
	runner := clirunner.New()
	opts := Options{
		APIBase:     srv.URL,
		HTTPClient:  srv.Client(),
		PlatformKey: func() (string, error) { return platKey, nil },
		ManagedPath: managed,
		ResolveCandidate: func(string) (string, string) {
			if _, err := os.Stat(managed); err == nil {
				return managed, "managed"
			}
			return "", "missing"
		},
		AttemptedPaths: func(string) []string { return []string{managed} },
		Probe: func(_ context.Context, _ string, args ...string) (string, error) {
			switch args[0] {
			case "version":
				return "fabrik 2.1.0\n", nil
			case "mcp":
				return "Stdio MCP server", nil
			case "graph":
				return "snapshot --json", nil
			}
			return "", nil
		},
	}

	st, err := InstallOrUpdateWithOptions(context.Background(), runner, "2.1.0", opts)
	if err != nil {
		t.Fatalf("InstallOrUpdate failed: %v", err)
	}
	if st.Status != "ok" || st.Source != "managed" || st.CLIVersion != "2.1.0" {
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
