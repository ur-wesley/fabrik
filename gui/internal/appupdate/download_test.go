package appupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func serveBody(t *testing.T, body []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestDownloadSuccess(t *testing.T) {
	payload := bytes.Repeat([]byte("installer-"), 40000) // several read chunks
	srv := serveBody(t, payload)
	dest := filepath.Join(t.TempDir(), "nested", "asset.exe")

	var mu sync.Mutex
	var calls [][2]int64
	err := Download(context.Background(), srv.URL, dest, sha256Hex(payload), int64(len(payload)), 0, srv.Client(),
		func(done, total int64) {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, [2]int64{done, total})
		})
	require.NoError(t, err)

	got, err := os.ReadFile(dest)
	require.NoError(t, err)
	assert.Equal(t, payload, got)
	assert.NoFileExists(t, dest+".part")

	require.NotEmpty(t, calls)
	last := calls[len(calls)-1]
	assert.Equal(t, int64(len(payload)), last[0], "final callback must report done == total")
	assert.Equal(t, int64(len(payload)), last[1])
	for i := 1; i < len(calls); i++ {
		assert.GreaterOrEqual(t, calls[i][0], calls[i-1][0], "progress must be monotonic")
	}
}

func TestDownloadFailures(t *testing.T) {
	payload := []byte("the real installer bytes")
	srv := serveBody(t, payload)
	missing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	t.Cleanup(missing.Close)

	cases := []struct {
		name    string
		url     string
		sha     string
		size    int64
		maxSize int64
		want    error
	}{
		{"checksum_mismatch", srv.URL, sha256Hex([]byte("other")), int64(len(payload)), 0, ErrChecksumMismatch},
		{"size_mismatch_short", srv.URL, sha256Hex(payload), int64(len(payload)) + 1, 0, ErrSizeMismatch},
		{"size_mismatch_long", srv.URL, sha256Hex(payload[:5]), 5, 0, ErrSizeMismatch},
		{"exceeds_max_bytes", srv.URL, sha256Hex(payload), int64(len(payload)), 4, ErrTooLarge},
		{"http_404", missing.URL, sha256Hex(payload), int64(len(payload)), 0, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "asset.exe")
			err := Download(context.Background(), tc.url, dest, tc.sha, tc.size, tc.maxSize, srv.Client(), nil)
			require.Error(t, err)
			if tc.want != nil {
				assert.True(t, errors.Is(err, tc.want), "got %v", err)
			} else {
				assert.Contains(t, err.Error(), "HTTP 404")
			}
			assert.NoFileExists(t, dest, "a failed download must not produce the destination")
			assert.NoFileExists(t, dest+".part", "a failed download must remove the .part file")
		})
	}
}

func TestDownloadRejectsMalformedHash(t *testing.T) {
	srv := serveBody(t, []byte("x"))
	err := Download(context.Background(), srv.URL, filepath.Join(t.TempDir(), "a"), "abc", 1, 0, srv.Client(), nil)
	assert.Error(t, err)
}

func TestStagingDirAndCleanup(t *testing.T) {
	root := t.TempDir()
	opts := Options{StagingRoot: root}

	dir, err := StagingDir("v3.2.0", opts)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(root, "3.2.0"), dir)

	for _, bad := range []string{"", "..", "../escape", `a\b`, "3.2.0/../x"} {
		_, err := StagingDir(bad, opts)
		assert.Error(t, err, "version %q must be rejected", bad)
	}

	for _, v := range []string{"3.1.0", "3.2.0", "3.3.0"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, v), 0o755))
	}
	require.NoError(t, CleanupStaging("v3.2.0", opts))
	assert.DirExists(t, filepath.Join(root, "3.2.0"))
	assert.NoDirExists(t, filepath.Join(root, "3.1.0"))
	assert.NoDirExists(t, filepath.Join(root, "3.3.0"))

	require.NoError(t, CleanupStaging("3.2.0", Options{StagingRoot: filepath.Join(root, "missing")}))
}

func TestFileMatches(t *testing.T) {
	payload := []byte("staged")
	path := filepath.Join(t.TempDir(), "f")
	require.NoError(t, os.WriteFile(path, payload, 0o644))

	ok, err := fileMatches(path, sha256Hex(payload), int64(len(payload)))
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = fileMatches(path, sha256Hex([]byte("other")), int64(len(payload)))
	require.NoError(t, err)
	assert.False(t, ok)

	_, err = fileMatches(filepath.Join(t.TempDir(), "absent"), sha256Hex(payload), 1)
	assert.True(t, errors.Is(err, os.ErrNotExist))
}
