package selfupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewer(t *testing.T) {
	assert.True(t, newer("1.0.0", "v1.1.0"))
	assert.True(t, newer("v1.0.0", "v1.0.1"))
	assert.False(t, newer("v1.1.0", "v1.1.0"))
	assert.False(t, newer("v2.0.0", "v1.9.9"))
	assert.True(t, newer("dev", "v1.0.0"), "dev builds always update")
	assert.False(t, newer("v1.0.0", "nonsense"))
}

func TestAssetName(t *testing.T) {
	for _, tc := range [][2]string{
		{"windows_amd64", "fabrik-windows-amd64.exe"},
		{"linux_amd64", "fabrik-linux-amd64"},
		{"linux_arm64", "fabrik-linux-arm64"},
		{"darwin_arm64", "fabrik-darwin-arm64"},
	} {
		got, err := assetName(tc[0])
		require.NoError(t, err)
		assert.Equal(t, tc[1], got)
	}
	for _, unsupported := range []string{"windows_arm64", "darwin_amd64"} {
		_, err := assetName(unsupported)
		require.Error(t, err, unsupported)
		assert.Contains(t, err.Error(), "go install")
	}
}

// verifyReporting returns a VerifyRun seam whose `version` output reports v.
func verifyReporting(v string) func(context.Context, string) (string, error) {
	return func(context.Context, string) (string, error) {
		return "fabrik " + v + "\n", nil
	}
}

// writeBody best-effort writes a test response; errors mean client went away.
func writeBody(w http.ResponseWriter, body []byte) {
	if _, err := w.Write(body); err != nil {
		return
	}
}

// writeFprintf best-effort formats a test response; errors mean client went away.
func writeFprintf(w http.ResponseWriter, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return
	}
}

// stubRelease serves a fake GitHub API (latest) plus asset endpoints, both the
// API-advertised /dl/ URLs and the direct /releases/download/<tag>/ paths.
func stubRelease(t *testing.T, tag, binary string, corruptSum, omitSum bool) (*httptest.Server, string) {
	t.Helper()
	body := []byte("new-binary-" + tag)
	sum := sha256.Sum256(body)
	sumHex := hex.EncodeToString(sum[:])
	if corruptSum {
		sumHex = hex.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		direct := "/" + Owner + "/" + Repo + "/releases/download/" + tag + "/"
		switch r.URL.Path {
		case "/repos/ur-wesley/fabrik/releases/latest":
			assets := fmt.Sprintf(`[{"name":%q,"browser_download_url":%q},{"name":%q,"browser_download_url":%q}]`,
				binary, srv.URL+"/dl/"+binary, binary+".sha256", srv.URL+"/dl/"+binary+".sha256")
			if omitSum {
				assets = fmt.Sprintf(`[{"name":%q,"browser_download_url":%q}]`, binary, srv.URL+"/dl/"+binary)
			}
			writeFprintf(w, `{"tag_name":%q,"assets":%s}`, tag, assets)
		case "/dl/" + binary, direct + binary:
			writeBody(w, body)
		case "/dl/" + binary + ".sha256", direct + binary + ".sha256":
			writeFprintf(w, "%s  %s\n", sumHex, binary)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, string(body)
}

func fakeExe(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fabrik")
	require.NoError(t, os.WriteFile(p, []byte(content), 0o755))
	return p
}

func TestUpdateFullSwap(t *testing.T) {
	srv, wantBody := stubRelease(t, "v1.1.0", "fabrik-linux-amd64", false, false)
	var out bytes.Buffer
	exe := fakeExe(t, "old-binary")
	require.NoError(t, Update(context.Background(), Config{Yes: true}, Deps{
		Out:         &out,
		APIBase:     srv.URL,
		Client:      srv.Client(),
		ExecPath:    exe,
		PlatformKey: func() (string, error) { return "linux_amd64", nil },
		Current:     "1.0.0",
		VerifyRun:   verifyReporting("1.1.0"),
	}))
	got, err := os.ReadFile(exe)
	require.NoError(t, err)
	assert.Equal(t, wantBody, string(got))
	rollback, err := os.ReadFile(exe + ".old")
	require.NoError(t, err)
	assert.Equal(t, "old-binary", string(rollback))
	assert.Contains(t, out.String(), "Updated to v1.1.0")
}

func TestUpdateAlreadyCurrent(t *testing.T) {
	srv, _ := stubRelease(t, "v1.0.0", "fabrik-linux-amd64", false, false)
	var out bytes.Buffer
	exe := fakeExe(t, "old-binary")
	require.NoError(t, Update(context.Background(), Config{Yes: true}, Deps{
		Out:         &out,
		APIBase:     srv.URL,
		Client:      srv.Client(),
		ExecPath:    exe,
		PlatformKey: func() (string, error) { return "linux_amd64", nil },
		Current:     "1.0.0",
	}))
	assert.Contains(t, out.String(), "up to date")
	got, readErr := os.ReadFile(exe)
	require.NoError(t, readErr)
	assert.Equal(t, "old-binary", string(got))
}

func TestUpdateChecksumMismatchFailsClosed(t *testing.T) {
	srv, _ := stubRelease(t, "v1.1.0", "fabrik-linux-amd64", true, false)
	var out bytes.Buffer
	exe := fakeExe(t, "old-binary")
	err := Update(context.Background(), Config{Yes: true}, Deps{
		Out:         &out,
		APIBase:     srv.URL,
		Client:      srv.Client(),
		ExecPath:    exe,
		PlatformKey: func() (string, error) { return "linux_amd64", nil },
		Current:     "1.0.0",
		VerifyRun:   verifyReporting("1.1.0"),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "checksum mismatch")
	got, readErr := os.ReadFile(exe)
	require.NoError(t, readErr)
	assert.Equal(t, "old-binary", string(got), "binary must be untouched")
}

func TestUpdateMissingChecksumRefused(t *testing.T) {
	srv, _ := stubRelease(t, "v1.1.0", "fabrik-linux-amd64", false, true)
	var out bytes.Buffer
	exe := fakeExe(t, "old-binary")
	err := Update(context.Background(), Config{Yes: true}, Deps{
		Out:         &out,
		APIBase:     srv.URL,
		Client:      srv.Client(),
		ExecPath:    exe,
		PlatformKey: func() (string, error) { return "linux_amd64", nil },
		Current:     "1.0.0",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no checksum")
}

func TestUpdateCheckOnly(t *testing.T) {
	srv, _ := stubRelease(t, "v2.0.0", "fabrik-linux-amd64", false, false)
	var out bytes.Buffer
	exe := fakeExe(t, "old-binary")
	require.NoError(t, Update(context.Background(), Config{Yes: true, CheckOnly: true}, Deps{
		Out:         &out,
		APIBase:     srv.URL,
		Client:      srv.Client(),
		ExecPath:    exe,
		PlatformKey: func() (string, error) { return "linux_amd64", nil },
		Current:     "1.0.0",
	}))
	assert.Contains(t, out.String(), "1.0.0 -> v2.0.0")
	got, readErr := os.ReadFile(exe)
	require.NoError(t, readErr)
	assert.Equal(t, "old-binary", string(got))
}

func TestUpdateUnsupportedPlatform(t *testing.T) {
	srv, _ := stubRelease(t, "v1.1.0", "fabrik-linux-amd64", false, false)
	var out bytes.Buffer
	err := Update(context.Background(), Config{Yes: true}, Deps{
		Out:         &out,
		APIBase:     srv.URL,
		Client:      srv.Client(),
		ExecPath:    fakeExe(t, "x"),
		PlatformKey: func() (string, error) { return "windows_arm64", nil },
		Current:     "1.0.0",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "go install")
}

func TestUpdateFreshInstall(t *testing.T) {
	srv, wantBody := stubRelease(t, "v1.2.0", "fabrik-linux-amd64", false, false)
	var out bytes.Buffer
	exe := filepath.Join(t.TempDir(), "nested", "bin", "fabrik")
	require.NoError(t, Update(context.Background(), Config{Yes: true, AllowFreshInstall: true}, Deps{
		Out:         &out,
		APIBase:     srv.URL,
		Client:      srv.Client(),
		ExecPath:    exe,
		PlatformKey: func() (string, error) { return "linux_amd64", nil },
		Current:     "0.0.0",
		VerifyRun:   verifyReporting("1.2.0"),
	}))
	got, err := os.ReadFile(exe)
	require.NoError(t, err)
	assert.Equal(t, wantBody, string(got))
	assert.Contains(t, out.String(), "Installed v1.2.0")
}

func TestUpdateExactVersion(t *testing.T) {
	cases := []struct {
		name        string
		current     string
		want        string
		exact       bool
		wantInstall bool
	}{
		{"exact_downgrade_installs", "1.2.0", "v1.1.0", true, true},
		{"exact_same_is_noop", "1.1.0", "v1.1.0", true, false},
		{"exact_same_mixed_prefix_is_noop", "v1.1.0", "1.1.0", true, false},
		{"exact_dev_build_installs", "dev", "v1.1.0", true, true},
		{"pin_without_exact_skips_downgrade", "1.2.0", "v1.1.0", false, false},
		{"pin_without_exact_upgrades", "1.0.0", "v1.1.0", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, wantBody := stubRelease(t, tc.want, "fabrik-linux-amd64", false, false)
			var out bytes.Buffer
			exe := fakeExe(t, "old-binary")
			cfg := Config{Yes: true, WantVersion: tc.want, ExactVersion: tc.exact}
			require.NoError(t, Update(context.Background(), cfg, Deps{
				Out:          &out,
				APIBase:      srv.URL,
				DownloadBase: srv.URL,
				Client:       srv.Client(),
				ExecPath:     exe,
				PlatformKey:  func() (string, error) { return "linux_amd64", nil },
				Current:      tc.current,
				VerifyRun:    verifyReporting(strings.TrimPrefix(tc.want, "v")),
			}))
			got, err := os.ReadFile(exe)
			require.NoError(t, err)
			if tc.wantInstall {
				assert.Equal(t, wantBody, string(got))
				assert.Contains(t, out.String(), "Updated to "+tc.want)
			} else {
				assert.Equal(t, "old-binary", string(got))
				assert.Contains(t, out.String(), "up to date")
			}
		})
	}
}

func TestUpdateTypedErrors(t *testing.T) {
	cases := []struct {
		name    string
		want    string
		handler http.HandlerFunc
		target  error
		notIs   error
		errSub  string
	}{
		{
			name:    "latest_404_is_release_not_found",
			handler: func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
			target:  ErrReleaseNotFound,
		},
		{
			name: "direct_asset_404_is_release_not_found",
			want: "v9.9.9",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.NotFound(w, r)
			},
			target: ErrReleaseNotFound,
		},
		{
			name: "platform_asset_missing",
			handler: func(w http.ResponseWriter, r *http.Request) {
				writeFprintf(
					w,
					`{"tag_name":"v1.1.0","assets":`+
						`[{"name":"fabrik-darwin-arm64","browser_download_url":"x"}]}`,
				)
			},
			target: ErrAssetMissing,
		},
		{
			name: "missing_checksum_is_not_asset_missing",
			handler: func(w http.ResponseWriter, r *http.Request) {
				writeFprintf(
					w,
					`{"tag_name":"v1.1.0","assets":`+
						`[{"name":"fabrik-linux-amd64","browser_download_url":"%s/dl"}]}`,
					"http://x",
				)
			},
			notIs:  ErrAssetMissing,
			errSub: "no checksum",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			cfg := Config{Yes: true, WantVersion: tc.want}
			err := Update(context.Background(), cfg, Deps{
				Out:          &bytes.Buffer{},
				APIBase:      srv.URL,
				DownloadBase: srv.URL,
				Client:       srv.Client(),
				ExecPath:     fakeExe(t, "old-binary"),
				PlatformKey:  func() (string, error) { return "linux_amd64", nil },
				Current:      "1.0.0",
				VerifyRun:    verifyReporting("1.1.0"),
			})
			require.Error(t, err)
			if tc.target != nil {
				assert.ErrorIs(t, err, tc.target)
			}
			if tc.notIs != nil {
				assert.NotErrorIs(t, err, tc.notIs)
			}
			if tc.errSub != "" {
				assert.Contains(t, err.Error(), tc.errSub)
			}
		})
	}
}

func TestDirectDownloadSkipsAPI(t *testing.T) {
	const tag = "v1.1.0"
	const binary = "fabrik-linux-amd64"
	body := []byte("direct-binary")
	sum := sha256.Sum256(body)
	var apiHits atomic.Int32
	var gotPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/repos/") {
			apiHits.Add(1)
			http.Error(w, "must not be called", http.StatusInternalServerError)
			return
		}
		gotPaths = append(gotPaths, r.URL.Path)
		switch r.URL.Path {
		case "/ur-wesley/fabrik/releases/download/" + tag + "/" + binary:
			writeBody(w, body)
		case "/ur-wesley/fabrik/releases/download/" + tag + "/" + binary + ".sha256":
			writeFprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), binary)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	exe := fakeExe(t, "old-binary")
	require.NoError(t, Update(context.Background(), Config{Yes: true, WantVersion: tag, ExactVersion: true}, Deps{
		Out:          &bytes.Buffer{},
		APIBase:      srv.URL,
		DownloadBase: srv.URL,
		Client:       srv.Client(),
		ExecPath:     exe,
		PlatformKey:  func() (string, error) { return "linux_amd64", nil },
		Current:      "1.0.0",
		VerifyRun:    verifyReporting("1.1.0"),
	}))
	assert.Equal(t, int32(0), apiHits.Load(), "pinned install must not call the API")
	assert.Len(t, gotPaths, 2)
	got, readErr := os.ReadFile(exe)
	require.NoError(t, readErr)
	assert.Equal(t, string(body), string(got))
}

func TestAPIRequestHeadersAndToken(t *testing.T) {
	cases := []struct {
		name     string
		github   string
		ghToken  string
		wantAuth string
	}{
		{"github_token", "tok-github", "", "Bearer tok-github"},
		{"gh_token_fallback", "", "tok-gh", "Bearer tok-gh"},
		{"github_token_wins", "tok-github", "tok-gh", "Bearer tok-github"},
		{"no_token", "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GITHUB_TOKEN", tc.github)
			t.Setenv("GH_TOKEN", tc.ghToken)
			var apiAuth, apiAccept, apiUA string
			var dlAuth []string
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/repos/ur-wesley/fabrik/releases/latest" {
					apiAuth = r.Header.Get("Authorization")
					apiAccept = r.Header.Get("Accept")
					apiUA = r.Header.Get("User-Agent")
					writeFprintf(
						w,
						`{"tag_name":"v1.1.0","assets":`+
							`[{"name":"fabrik-linux-amd64","browser_download_url":%q},`+
							`{"name":"fabrik-linux-amd64.sha256","browser_download_url":%q}]}`,
						srv.URL+"/dl/bin",
						srv.URL+"/dl/sum",
					)
					return
				}
				dlAuth = append(dlAuth, r.Header.Get("Authorization"))
				switch r.URL.Path {
				case "/dl/bin":
					writeBody(w, []byte("bin"))
				case "/dl/sum":
					sum := sha256.Sum256([]byte("bin"))
					writeFprintf(w, "%s  x\n", hex.EncodeToString(sum[:]))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			require.NoError(t, Update(context.Background(), Config{Yes: true}, Deps{
				Out:         &bytes.Buffer{},
				APIBase:     srv.URL,
				Client:      srv.Client(),
				ExecPath:    fakeExe(t, "old-binary"),
				PlatformKey: func() (string, error) { return "linux_amd64", nil },
				Current:     "1.0.0",
				VerifyRun:   verifyReporting("1.1.0"),
			}))
			assert.Equal(t, tc.wantAuth, apiAuth)
			assert.Equal(t, "application/vnd.github+json", apiAccept)
			assert.Equal(t, "fabrik-selfupdate", apiUA)
			require.Len(t, dlAuth, 2)
			for _, a := range dlAuth {
				assert.Empty(t, a, "downloads must never carry the GitHub token")
			}
		})
	}
}

func TestDownloadSizeCap(t *testing.T) {
	// The binary is the largest download (the .sha256 is 84 bytes), so the
	// limit boundary is exercised on the binary itself.
	const binary = "fabrik-linux-amd64"
	body := strings.Repeat("x", 100)
	sum := sha256.Sum256([]byte(body))
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/ur-wesley/fabrik/releases/latest":
			writeFprintf(
				w,
				`{"tag_name":"v1.1.0","assets":`+
					`[{"name":%q,"browser_download_url":%q},`+
					`{"name":%q,"browser_download_url":%q}]}`,
				binary,
				srv.URL+"/dl/bin",
				binary+".sha256",
				srv.URL+"/dl/sum",
			)
		case "/dl/bin":
			writeBody(w, []byte(body))
		case "/dl/sum":
			writeFprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), binary)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	orig := maxDownloadBytes
	t.Cleanup(func() { maxDownloadBytes = orig })
	cases := []struct {
		name    string
		limit   int64
		wantErr bool
	}{
		{"exactly_at_limit_ok", int64(len(body)), false},
		{"one_byte_over_limit_rejected", int64(len(body)) - 1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			maxDownloadBytes = tc.limit
			exe := fakeExe(t, "old-binary")
			err := Update(context.Background(), Config{Yes: true}, Deps{
				Out:         &bytes.Buffer{},
				APIBase:     srv.URL,
				Client:      srv.Client(),
				ExecPath:    exe,
				PlatformKey: func() (string, error) { return "linux_amd64", nil },
				Current:     "1.0.0",
				VerifyRun:   verifyReporting("1.1.0"),
			})
			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "download too large")
				got, readErr := os.ReadFile(exe)
				require.NoError(t, readErr)
				assert.Equal(t, "old-binary", string(got))
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestVerifyRollback(t *testing.T) {
	cases := []struct {
		verify     func(context.Context, string) (string, error)
		name       string
		wantErr    bool
		wantNewBin bool
	}{
		{
			name:       "verified_keeps_new",
			verify:     verifyReporting("1.1.0"),
			wantNewBin: true,
		},
		{
			name: "run_error_rolls_back",
			verify: func(context.Context, string) (string, error) {
				return "", errors.New("exec format error")
			},
			wantErr: true,
		},
		{
			name:    "wrong_version_rolls_back",
			verify:  verifyReporting("1.0.0"),
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, body := stubRelease(t, "v1.1.0", "fabrik-linux-amd64", false, false)
			exe := fakeExe(t, "old-binary")
			err := Update(context.Background(), Config{Yes: true}, Deps{
				Out:         &bytes.Buffer{},
				APIBase:     srv.URL,
				Client:      srv.Client(),
				ExecPath:    exe,
				PlatformKey: func() (string, error) { return "linux_amd64", nil },
				Current:     "1.0.0",
				VerifyRun:   tc.verify,
			})
			got, rerr := os.ReadFile(exe)
			require.NoError(t, rerr)
			if !tc.wantErr {
				require.NoError(t, err)
				assert.Equal(t, body, string(got))
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), "rolled back")
			assert.Equal(t, "old-binary", string(got), "previous binary must be restored")
			assert.NoFileExists(t, exe+".old", "rollback moves exe.old back into place")
		})
	}
}

func TestFreshInstallVerifyFailureRemovesBinary(t *testing.T) {
	srv, _ := stubRelease(t, "v1.2.0", "fabrik-linux-amd64", false, false)
	exe := filepath.Join(t.TempDir(), "bin", "fabrik")
	err := Update(context.Background(), Config{Yes: true, AllowFreshInstall: true}, Deps{
		Out:         &bytes.Buffer{},
		APIBase:     srv.URL,
		Client:      srv.Client(),
		ExecPath:    exe,
		PlatformKey: func() (string, error) { return "linux_amd64", nil },
		Current:     "0.0.0",
		VerifyRun:   verifyReporting("0.9.0"),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rolled back")
	assert.NoFileExists(t, exe)
}

func TestPendingSwapInvokesOnPendingAndSkipsVerify(t *testing.T) {
	srv, _ := stubRelease(t, "v1.1.0", "fabrik-linux-amd64", false, false)
	orig := swapFn
	t.Cleanup(func() { swapFn = orig })
	const note = "update staged, will apply on exit (backup at x.old)"
	swapFn = func(string, string) (string, error) { return note, nil }

	var pending []string
	verified := false
	var out bytes.Buffer
	require.NoError(t, Update(context.Background(), Config{Yes: true}, Deps{
		Out:         &out,
		APIBase:     srv.URL,
		Client:      srv.Client(),
		ExecPath:    fakeExe(t, "old-binary"),
		PlatformKey: func() (string, error) { return "linux_amd64", nil },
		Current:     "1.0.0",
		VerifyRun: func(context.Context, string) (string, error) {
			verified = true
			return "", nil
		},
		OnPending: func(n string) { pending = append(pending, n) },
	}))
	assert.Equal(t, []string{note}, pending)
	assert.False(t, verified, "a deferred replace cannot be verified yet")
	assert.Contains(t, out.String(), note)
	assert.Contains(t, out.String(), "Update to v1.1.0 pending")
	assert.NotContains(t, out.String(), "Updated to v1.1.0")
}

func TestIsPackageManagerInstall(t *testing.T) {
	cases := []struct {
		name string
		path string
		want bool
	}{
		{"plain_install", "/usr/local/bin/fabrik", false},
		{"fabrik_home_bin", `C:\Users\me\.fabrik\bin\fabrik.exe`, false},
		{"npm_global_unix", "/home/u/.npm/lib/node_modules/@ur-wesley/fabrik/bin/fabrik", true},
		{"npm_global_windows", `C:\Users\me\AppData\Roaming\npm\node_modules\@ur-wesley\fabrik\fabrik.exe`, true},
		{"bun_global", "C:/Users/me/.bun/install/global/node_modules/fabrik/fabrik.exe", true},
		{"case_insensitive", "/opt/NODE_MODULES/fabrik", true},
		{"lookalike_dir_not_matched", "/home/u/node_modules_backup/fabrik", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, isPackageManagerInstall(tc.path))
		})
	}
}

func TestCheckNotPackageManaged(t *testing.T) {
	require.NoError(t, CheckNotPackageManaged("/usr/local/bin/fabrik"))
	err := CheckNotPackageManaged("/x/node_modules/@ur-wesley/fabrik/fabrik")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "npm i -g @ur-wesley/fabrik@latest")
}

func TestLatestRelease(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/ur-wesley/fabrik/releases/latest" {
			http.NotFound(w, r)
			return
		}
		writeFprintf(w,
			`{"tag_name":"v3.2.0","html_url":"https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0",`+
				`"published_at":"2026-12-01T00:00:00Z","assets":`+
				`[{"name":"fabrik-linux-amd64","browser_download_url":%q}]}`,
			srv.URL+"/dl/fabrik-linux-amd64")
	}))
	defer srv.Close()

	rel, err := LatestRelease(context.Background(), Deps{APIBase: srv.URL, Client: srv.Client()})
	require.NoError(t, err)
	assert.Equal(t, "v3.2.0", rel.Tag)
	assert.Equal(t, "https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0", rel.HTMLURL)
	assert.Equal(t, "2026-12-01T00:00:00Z", rel.PublishedAt)
	assert.Equal(t, srv.URL+"/dl/fabrik-linux-amd64", rel.Assets["fabrik-linux-amd64"])
}

func TestLatestReleaseNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()
	_, err := LatestRelease(context.Background(), Deps{APIBase: srv.URL, Client: srv.Client()})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrReleaseNotFound)
}

func TestIsNewerSemver(t *testing.T) {
	assert.True(t, IsNewerSemver("1.0.0", "v1.1.0"))
	assert.True(t, IsNewerSemver("v1.0.0", "v1.0.1"))
	assert.False(t, IsNewerSemver("v1.1.0", "v1.1.0"), "equal is not newer")
	assert.False(t, IsNewerSemver("v2.0.0", "v1.9.9"), "older cur is not newer")
	assert.False(t, IsNewerSemver("dev", "v1.0.0"), "dev builds never nag")
	assert.False(t, IsNewerSemver("", "v1.0.0"), "empty cur never nags")
	assert.False(t, IsNewerSemver("not-a-version", "v1.0.0"), "invalid cur never nags")
	assert.False(t, IsNewerSemver("v1.0.0", "nonsense"), "invalid want is not newer")
	assert.False(t, IsNewerSemver("dev", "dev"))
}

func TestUpdateExpectedSHA256Pinning(t *testing.T) {
	srv, wantBody := stubRelease(t, "v1.1.0", "fabrik-linux-amd64", false, false)
	goodSum := sha256.Sum256([]byte(wantBody))
	goodHex := hex.EncodeToString(goodSum[:])
	deps := func(exe string, out *bytes.Buffer) Deps {
		return Deps{
			Out:         out,
			APIBase:     srv.URL,
			Client:      srv.Client(),
			ExecPath:    exe,
			PlatformKey: func() (string, error) { return "linux_amd64", nil },
			Current:     "1.0.0",
			VerifyRun:   verifyReporting("1.1.0"),
		}
	}

	t.Run("matching pin installs, case-insensitive", func(t *testing.T) {
		var out bytes.Buffer
		exe := fakeExe(t, "old-binary")
		cfg := Config{Yes: true, ExpectedSHA256: strings.ToUpper(goodHex)}
		require.NoError(t, Update(context.Background(), cfg, deps(exe, &out)))
		got, err := os.ReadFile(exe)
		require.NoError(t, err)
		assert.Equal(t, wantBody, string(got))
	})

	t.Run("mismatched pin fails before swap", func(t *testing.T) {
		var out bytes.Buffer
		exe := fakeExe(t, "old-binary")
		wrong := strings.Repeat("ab", sha256.Size)
		err := Update(context.Background(), Config{Yes: true, ExpectedSHA256: wrong}, deps(exe, &out))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "pinned sha256 mismatch")
		got, readErr := os.ReadFile(exe)
		require.NoError(t, readErr)
		assert.Equal(t, "old-binary", string(got))
		_, statErr := os.Stat(exe + ".old")
		assert.True(t, os.IsNotExist(statErr), "no swap may happen on pin mismatch")
	})

	t.Run("malformed pin is refused", func(t *testing.T) {
		var out bytes.Buffer
		exe := fakeExe(t, "old-binary")
		err := Update(context.Background(), Config{Yes: true, ExpectedSHA256: "not-hex"}, deps(exe, &out))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "malformed pinned sha256")
		got, readErr := os.ReadFile(exe)
		require.NoError(t, readErr)
		assert.Equal(t, "old-binary", string(got))
	})
}
