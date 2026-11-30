package listen

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func NotifyBestEffort(configPath string, e Event) {
	cleanPath := filepath.Clean(configPath)
	b, err := os.ReadFile(cleanPath) //nolint:gosec // G304: config path comes from our own store paths
	if err != nil {
		return
	}
	var cfg Config
	if unmarshalErr := json.Unmarshal(b, &cfg); unmarshalErr != nil {
		return
	}
	notifyURL := strings.TrimSuffix(cfg.URL, "/events") + "/notify"
	if e.At == "" {
		e.At = time.Now().UTC().Format(time.RFC3339)
	}
	body, marshalErr := json.Marshal(e)
	if marshalErr != nil {
		return
	}
	req, reqErr := http.NewRequestWithContext(context.Background(), http.MethodPost, notifyURL, bytes.NewReader(body))
	if reqErr != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			return
		}
	}()
}

// closeResponseBody drains best-effort cleanup errors (errcheck clean).
func closeResponseBody(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		return
	}
}
