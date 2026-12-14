package hostipc

import (
	"bytes"
	"context"
	"encoding/hex"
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

// Descriptor returns the host descriptor this client was loaded from.
func (c *Client) Descriptor() HostDescriptor { return c.desc }

// MintAdmin mints a host-admin token from the descriptor secret.
func (c *Client) MintAdmin() (string, error) {
	secret, err := hex.DecodeString(c.desc.SecretHex)
	if err != nil {
		return "", err
	}
	return MintAdminToken(secret), nil
}

// HealthInfo is the decoded GET /v1/health response.
type HealthInfo struct {
	OK        bool   `json:"ok"`
	PID       int    `json:"pid"`
	CanvasDir string `json:"canvas_dir"`
	Kind      string `json:"kind"`
	ExePath   string `json:"exe_path"`
}

// Health probes GET /v1/health with a 500ms timeout and validates that the
// responder is the host described by this client (ok && pid match).
func (c *Client) Health(ctx context.Context) (HealthInfo, error) {
	probe, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(probe, http.MethodGet, c.desc.URL+"/v1/health", nil)
	if err != nil {
		return HealthInfo{}, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return HealthInfo{}, err
	}
	defer closeBody(resp)
	if resp.StatusCode != http.StatusOK {
		return HealthInfo{}, errHealthStatus(resp.StatusCode)
	}
	var out HealthInfo
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return HealthInfo{}, err
	}
	if !out.OK || out.PID != c.desc.PID {
		return HealthInfo{}, errHealthMismatch()
	}
	return out, nil
}

// WithToken returns a copy of the client sending Authorization: Bearer <token>.
func (c *Client) WithToken(token string) *Client {
	cp := *c
	cp.token = token
	return &cp
}

// Available probes GET /v1/health with a short timeout.
func (c *Client) Available(ctx context.Context) bool {
	_, err := c.Health(ctx)
	return err == nil
}

// StreamPost sends an authenticated POST request and returns the raw response
// for the caller to stream and close. It sets no client timeout; ctx controls
// the lifetime of the request.
func (c *Client) StreamPost(ctx context.Context, path string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.desc.URL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	streamClient := &http.Client{}
	return streamClient.Do(req)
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
