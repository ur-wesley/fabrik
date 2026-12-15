package rtk

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/deps"
)

func TestResolvePrecedence(t *testing.T) {
	tmp := t.TempDir()
	envBin := filepath.Join(tmp, "env", BinBaseName())
	customBin := filepath.Join(tmp, "custom", BinBaseName())
	exePath := filepath.Join(tmp, "app", "fabrik-gui")
	bundledBin := filepath.Join(tmp, "app", BinBaseName())
	managedBin := filepath.Join(tmp, "managed", BinBaseName())
	pathBin := filepath.Join(tmp, "sys", BinBaseName())

	for _, p := range []string{envBin, customBin, bundledBin, managedBin, pathBin} {
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte("x"), 0o755))
	}

	got, src := ResolveCandidateWithOptions(ResolveOptions{
		EnvBin:         envBin,
		CustomPath:     customBin,
		ExecutablePath: exePath,
		ManagedPath:    managedBin,
		LookPath:       func(string) (string, error) { return pathBin, nil },
	})
	assert.Equal(t, envBin, got)
	assert.Equal(t, "env", src)

	got, src = ResolveCandidateWithOptions(ResolveOptions{
		CustomPath:     customBin,
		ExecutablePath: exePath,
		ManagedPath:    managedBin,
		LookPath:       func(string) (string, error) { return pathBin, nil },
	})
	assert.Equal(t, customBin, got)
	assert.Equal(t, "custom", src)

	got, src = ResolveCandidateWithOptions(ResolveOptions{
		ExecutablePath: exePath,
		ManagedPath:    managedBin,
		LookPath:       func(string) (string, error) { return pathBin, nil },
	})
	assert.Equal(t, bundledBin, got)
	assert.Equal(t, "bundled", src)

	require.NoError(t, os.Remove(bundledBin))
	got, src = ResolveCandidateWithOptions(ResolveOptions{
		ExecutablePath: exePath,
		ManagedPath:    managedBin,
		LookPath:       func(string) (string, error) { return pathBin, nil },
	})
	assert.Equal(t, managedBin, got)
	assert.Equal(t, "managed", src)

	require.NoError(t, os.Remove(managedBin))
	got, src = ResolveCandidateWithOptions(ResolveOptions{
		ExecutablePath: exePath,
		ManagedPath:    managedBin,
		LookPath:       func(string) (string, error) { return pathBin, nil },
	})
	assert.Equal(t, pathBin, got)
	assert.Equal(t, "path", src)
}

func TestPrependPathEnvCaseInsensitive(t *testing.T) {
	rtkDir := filepath.Join(t.TempDir(), "rtkbin")
	rtkBin := filepath.Join(rtkDir, BinBaseName())

	base := []string{"FOO=1", "Path=/usr/bin", "BAR=2"}
	merged := PrependPathEnv(base, rtkBin)

	var pathVals []string
	var rtkVals []string
	for _, kv := range merged {
		k, v, _ := strings.Cut(kv, "=")
		if strings.EqualFold(k, "PATH") {
			pathVals = append(pathVals, v)
		}
		if k == "RTK_BIN" {
			rtkVals = append(rtkVals, v)
		}
	}
	require.Len(t, pathVals, 1)
	assert.True(t, strings.HasPrefix(pathVals[0], rtkDir+string(os.PathListSeparator)))
	assert.Equal(t, []string{rtkBin}, rtkVals)

	// Calling again does not duplicate rtkDir.
	merged2 := PrependPathEnv(merged, rtkBin)
	for _, kv := range merged2 {
		k, v, _ := strings.Cut(kv, "=")
		if strings.EqualFold(k, "PATH") {
			assert.Equal(t, 1, strings.Count(v, rtkDir))
		}
	}
}

func TestRTKReleasePinsHaveSHA256ForEveryAsset(t *testing.T) {
	d, err := deps.Load()
	require.NoError(t, err)
	require.Len(t, d.RTK.SHA256, len(d.RTK.Assets), "every rtk asset needs a pinned sha256")
	for key := range d.RTK.Assets {
		raw, ok := d.RTK.SHA256[key]
		require.True(t, ok, "missing pinned sha256 for %s", key)
		decoded, derr := hex.DecodeString(raw)
		require.NoError(t, derr, "invalid hex sha256 for %s", key)
		assert.Len(t, decoded, sha256.Size, "sha256 for %s must be 32 bytes", key)
	}
}

func TestInstallOrUpdateUsesPinnedSHA256AndIgnoresUpstreamChecksums(t *testing.T) {
	d, err := deps.Load()
	require.NoError(t, err)
	var key string
	switch runtime.GOOS {
	case "windows":
		key = "windows_amd64"
	case "darwin":
		key = "darwin_arm64"
	default:
		key = "linux_amd64"
	}
	asset := d.RTK.Assets[key]
	require.NotEmpty(t, asset)

	binName := "rtk"
	if strings.HasPrefix(key, "windows") {
		binName = "rtk.exe"
	}
	payload := buildTestArchive(t, asset, binName, []byte("fake-rtk-binary"))
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	var upstreamChecksumRequested bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/checksums.txt"):
			upstreamChecksumRequested = true
			// A malicious upstream checksum file must be ignored: verification is
			// against the repo-pinned digest only.
			if _, writeErr := fmt.Fprintf(w, "%s  %s\n", strings.Repeat("0", 64), asset); writeErr != nil {
				t.Errorf("write upstream checksum: %v", writeErr)
			}
		case strings.HasSuffix(r.URL.Path, "/"+asset):
			if _, writeErr := w.Write(payload); writeErr != nil {
				t.Errorf("write payload: %v", writeErr)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	managed := filepath.Join(t.TempDir(), "bin", binName)
	baseOpts := func(pins map[string]string, target string) InstallOptions {
		return InstallOptions{
			DownloadBase: srv.URL,
			HTTPClient:   srv.Client(),
			PlatformKey:  func() (string, error) { return key, nil },
			ManagedPath:  target,
			PinnedSHA256: pins,
		}
	}

	// Matching pinned hash succeeds even though upstream checksums.txt is bogus.
	st, err := InstallOrUpdate(context.Background(), baseOpts(map[string]string{key: hexSum}, managed))
	require.NoError(t, err)
	assert.True(t, st.Installed)
	assert.Equal(t, managed, st.ResolvedPath)
	assert.False(t, upstreamChecksumRequested, "install must not fetch upstream checksums.txt")
	raw, err := os.ReadFile(managed)
	require.NoError(t, err)
	assert.Equal(t, []byte("fake-rtk-binary"), raw)

	// A mismatched pinned hash fails closed and installs nothing.
	badTarget := filepath.Join(t.TempDir(), "bin", binName)
	_, err = InstallOrUpdate(context.Background(), baseOpts(map[string]string{key: strings.Repeat("0", 64)}, badTarget))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "checksum mismatch")
	_, statErr := os.Stat(badTarget)
	assert.True(t, os.IsNotExist(statErr))

	// A missing pin fails closed before downloading.
	missingTarget := filepath.Join(t.TempDir(), "bin", binName)
	_, err = InstallOrUpdate(context.Background(), baseOpts(map[string]string{}, missingTarget))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no pinned sha256")
	_, statErr = os.Stat(missingTarget)
	assert.True(t, os.IsNotExist(statErr))

	// An invalid pin fails closed.
	_, err = InstallOrUpdate(context.Background(), baseOpts(map[string]string{key: "not-a-sha256"}, missingTarget))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid pinned sha256")
}

func TestRewriteCommandAndGainWithFakeScript(t *testing.T) {
	dir := t.TempDir()
	fakeBin := writeFakeRTK(t, dir)

	got, changed := RewriteCommand(context.Background(), fakeBin, "git status", false)
	assert.True(t, changed)
	assert.Equal(t, "rtk git status", got)

	got, changed = RewriteCommand(context.Background(), fakeBin, "go test ./...", true)
	assert.True(t, changed)
	assert.Equal(t, "rtk --ultra-compact go test ./...", got)

	got, changed = RewriteCommand(context.Background(), fakeBin, "echo hello", false)
	assert.False(t, changed)
	assert.Equal(t, "echo hello", got)

	got, changed = RewriteCommand(context.Background(), fakeBin, "rtk git status", false)
	assert.False(t, changed)
	assert.Equal(t, "rtk git status", got)

	gain := GetGain(context.Background(), fakeBin, "")
	assert.True(t, gain.Available)
	assert.Equal(t, 42, gain.TotalCommands)
	assert.Equal(t, int64(8000), gain.TotalSaved)
	assert.InDelta(t, 80.0, gain.AvgSavingsPct, 0.01)
}

func buildTestArchive(t *testing.T, assetName, innerName string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	if strings.HasSuffix(assetName, ".zip") {
		zw := zip.NewWriter(&buf)
		w, err := zw.Create(innerName)
		require.NoError(t, err)
		_, err = w.Write(content)
		require.NoError(t, err)
		require.NoError(t, zw.Close())
		return buf.Bytes()
	}
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	require.NoError(t, tw.WriteHeader(&tar.Header{
		Name: innerName,
		Mode: 0o755,
		Size: int64(len(content)),
	}))
	_, err := tw.Write(content)
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gw.Close())
	return buf.Bytes()
}

func writeFakeRTK(t *testing.T, dir string) string {
	t.Helper()
	gainJSON := `{"summary":{"total_commands":42,"total_input":10000,` +
		`"total_output":2000,"total_saved":8000,"avg_savings_pct":80.0,` +
		`"total_time_ms":500,"avg_time_ms":12}}`
	if runtime.GOOS == "windows" {
		p := filepath.Join(dir, "rtk.cmd")
		script := `@echo off
setlocal enabledelayedexpansion
if "%~1"=="--version" (
  echo rtk 0.48.0
  exit /b 0
)
if "%~1"=="gain" (
  echo ` + gainJSON + `
  exit /b 0
)
set "ultra="
if "%~1"=="--ultra-compact" (
  set "ultra=--ultra-compact "
  shift
)
if "%~1"=="rewrite" (
  if "%~2"=="git status" (
    echo rtk !ultra!git status
    exit /b 3
  )
  if "%~2"=="go test ./..." (
    echo rtk !ultra!go test ./...
    exit /b 3
  )
  exit /b 1
)
exit /b 0
`
		require.NoError(t, os.WriteFile(p, []byte(script), 0o755))
		return p
	}
	p := filepath.Join(dir, "rtk")
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "rtk 0.48.0"
  exit 0
fi
if [ "$1" = "gain" ]; then
  echo '` + gainJSON + `'
  exit 0
fi
ultra=""
if [ "$1" = "--ultra-compact" ]; then
  ultra="--ultra-compact "
  shift
fi
if [ "$1" = "rewrite" ]; then
  case "$2" in
    "git status"|"go test ./...")
      echo "rtk ${ultra}$2"
      exit 3
      ;;
    *)
      exit 1
      ;;
  esac
fi
exit 0
`
	require.NoError(t, os.WriteFile(p, []byte(script), 0o755))
	return p
}
