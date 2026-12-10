package hostipc

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// Client talks to the live host described by <canvasDir>/host.json.
type Client struct { //nolint:govet // fieldalignment: mirrors the host descriptor layout.
	desc  HostDescriptor
	token string
}

// LoadClient reads <canvasDir>/host.json (FABRIK_CANVAS_DIR via store.CanvasDir
// when dir is blank) and returns a client bound to it.
func LoadClient(dir string) (*Client, error) {
	if strings.TrimSpace(dir) == "" {
		resolved, err := store.CanvasDir()
		if err != nil {
			return nil, err
		}
		dir = resolved
	}
	//nolint:gosec // G304: path is our own host descriptor under the canvas dir.
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "host.json")))
	if err != nil {
		return nil, err
	}
	var desc HostDescriptor
	if err := json.Unmarshal(raw, &desc); err != nil {
		return nil, err
	}
	if strings.TrimSpace(desc.URL) == "" || strings.TrimSpace(desc.SecretHex) == "" {
		return nil, errInvalidDescriptor()
	}
	return &Client{desc: desc}, nil
}

// WithToken returns a copy of the client sending Authorization: Bearer <token>.
func (c *Client) WithToken(token string) *Client {
	cp := *c
	cp.token = token
	return &cp
}

// Available probes GET /v1/health with a 250ms timeout.
func (c *Client) Available(ctx context.Context) bool {
	probe, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(probe, http.MethodGet, c.desc.URL+"/v1/health", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer closeBody(resp)
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var out struct {
		OK  bool `json:"ok"`
		PID int  `json:"pid"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return false
	}
	return out.OK && out.PID == c.desc.PID
}

// Post sends an authenticated POST request and returns (body, status).
func (c *Client) Post(ctx context.Context, path string, body []byte) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.desc.URL+path, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer closeBody(resp)
	out, err := readAll(resp)
	return out, resp.StatusCode, err
}

// Available reports whether a live host is reachable for dir (default: store.CanvasDir()).
// It honors FABRIK_CANVAS_DIR for test isolation and never blocks longer than ~250ms.
func Available(ctx context.Context, dir string) bool {
	if strings.TrimSpace(dir) == "" {
		resolved, err := store.CanvasDir()
		if err != nil {
			return false
		}
		dir = resolved
	}
	c, err := LoadClient(dir)
	if err != nil {
		return false
	}
	return c.Available(ctx)
}

// DescriptorPath returns <canvasDir>/host.json for dir (default: store.CanvasDir()).
func DescriptorPath(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		resolved, err := store.CanvasDir()
		if err != nil {
			return "", err
		}
		dir = resolved
	}
	return filepath.Join(dir, "host.json"), nil
}
