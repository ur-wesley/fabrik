//go:build !server && !headless

package chatgate

import (
	"fmt"
	"net/url"
	"strings"
)

// WindowOrigins returns Fabrik's own Wails window origins. Wails v3.1.0 uses
// http://wails.localhost on Windows and wails://localhost on macOS and Linux.
// Dev builds add the port-qualified Wails origins and the Vite dev server.
func WindowOrigins(dev bool, devServerURL string) []string {
	origins := []string{"http://wails.localhost", "wails://localhost"}
	if dev {
		origins = append(origins, devWindowOrigins(devServerURL)...)
	}
	normalized, err := NormalizeOrigins(origins)
	if err != nil {
		return nil
	}
	return normalized
}

func devWindowOrigins(devServerURL string) []string {
	u, err := url.Parse(strings.TrimSpace(devServerURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil
	}
	server := u.Scheme + "://" + u.Host
	port := u.Port()
	if port == "" {
		return []string{server}
	}
	return []string{"http://wails.localhost:" + port, "wails://localhost:" + port, server}
}

// NormalizeOrigins validates and deduplicates origin strings.
func NormalizeOrigins(origins []string) ([]string, error) {
	seen := make(map[string]struct{}, len(origins))
	out := make([]string, 0, len(origins))
	for _, raw := range origins {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.ContainsAny(raw, " \t\r\n;'\"\\") {
			return nil, fmt.Errorf("chat gate: invalid parent origin %q", raw)
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil {
			return nil, fmt.Errorf("chat gate: invalid parent origin %q", raw)
		}
		if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("chat gate: parent origin %q must not have a path, query or fragment", raw)
		}
		scheme := strings.ToLower(u.Scheme)
		switch scheme {
		case "http", "https", "wails":
		default:
			return nil, fmt.Errorf("chat gate: parent origin %q has unsupported scheme", raw)
		}
		normalized := scheme + "://" + strings.ToLower(u.Host)
		if _, dup := seen[normalized]; dup {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out, nil
}
