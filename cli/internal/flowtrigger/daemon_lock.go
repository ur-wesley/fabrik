package flowtrigger

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

var ErrDaemonAlreadyRunning = errors.New("fabrik: flow trigger daemon already running")

type DaemonInfo struct {
	Token     string `json:"token"`
	Host      string `json:"host"`
	StartedAt string `json:"started_at"`
	PID       int    `json:"pid"`
	Port      int    `json:"port"`
}

func randomDaemonToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func writeDaemonInfo(path string, info DaemonInfo) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), fileutil.DirPerm); err != nil {
		return err
	}
	b, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp." + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(tmp, b, fileutil.ConfigPerm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp) //nolint:errcheck // best-effort temp cleanup after a failed rename.
		return err
	}
	return nil
}

func removeOwnDaemonInfo(path, token string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	// #nosec G304 -- path is the internal FlowDaemonJSONPath discovery file.
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var cur DaemonInfo
	if json.Unmarshal(b, &cur) == nil && cur.Token != "" && cur.Token != token {
		return
	}
	_ = os.Remove(path) //nolint:errcheck // best-effort removal of our own discovery file.
}

// ReadDaemonInfo loads the active daemon discovery file and verifies it answers /internal/health.
func ReadDaemonInfo() (DaemonInfo, bool) {
	path, err := store.FlowDaemonJSONPath()
	if err != nil {
		return DaemonInfo{}, false
	}
	// #nosec G304 -- path is the internal FlowDaemonJSONPath discovery file.
	b, err := os.ReadFile(path)
	if err != nil {
		return DaemonInfo{}, false
	}
	var info DaemonInfo
	if json.Unmarshal(b, &info) != nil || info.Port <= 0 || info.Token == "" {
		return DaemonInfo{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("http://127.0.0.1:%d/internal/health", info.Port), nil)
	if err != nil {
		return DaemonInfo{}, false
	}
	req.Header.Set("X-Fabrik-Flow-Token", info.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return DaemonInfo{}, false
	}
	_ = resp.Body.Close() //nolint:errcheck // response body already consumed; close error is irrelevant.
	return info, resp.StatusCode == http.StatusOK
}

// PostDaemonJSON calls an internal token-protected endpoint on the active flow trigger daemon.
func PostDaemonJSON(ctx context.Context, info DaemonInfo, endpoint string, payload any) ([]byte, int, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	if !strings.HasPrefix(endpoint, "/") {
		endpoint = "/" + endpoint
	}
	url := fmt.Sprintf("http://127.0.0.1:%d%s", info.Port, endpoint)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Fabrik-Flow-Token", info.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // deferred close after read; error is irrelevant.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return body, resp.StatusCode, err
}
