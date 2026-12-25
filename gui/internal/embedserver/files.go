package embedserver

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/gatecore"
)

const (
	// SecretFile holds the per-install 32-byte login secret (hex, mode 0600) in the server dir.
	SecretFile = "embed.secret"
	// PortFile holds the persisted loopback port the gate listens on.
	PortFile = "embed.port"
)

const (
	// SessionCookieName is the HttpOnly session cookie exchanged for the secret.
	SessionCookieName = "fabrik_embed_session"
	// ConfigScriptTag is injected as the first element of <head> in index.html.
	ConfigScriptTag = `<script src="/embed/config.js"></script>`
	// ConfigJS is the shared contract's embedded-mode config script.
	ConfigJS = "window.__FABRIK_EMBED__ = { host: \"t3\", v: 1, parentOrigins: [\"t3code://app\"] };\n"
)

func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}

// NewInnerCredentials returns a per-process random header name and token for
// the gate -> inner Wails listener hop.
func NewInnerCredentials() (headerName, token string, err error) {
	nameBytes, err := randomBytes(12)
	if err != nil {
		return "", "", fmt.Errorf("embed server: generate inner header name: %w", err)
	}
	tokenBytes, err := randomBytes(32)
	if err != nil {
		return "", "", fmt.Errorf("embed server: generate inner token: %w", err)
	}
	return "X-Fabrik-Inner-" + hex.EncodeToString(nameBytes), hex.EncodeToString(tokenBytes), nil
}

// ReadLoginURL builds the login URL from the persisted secret and port without
// starting or mutating anything. Used by the `url` command.
func ReadLoginURL(dir string) (string, error) {
	u, err := gatecore.ReadLoginURL(dir, SecretFile, PortFile, "/embed/login")
	if err != nil {
		return "", fmt.Errorf("embed server: %s (start the embed server first)", strings.TrimPrefix(err.Error(), "gate: "))
	}
	return u, nil
}
