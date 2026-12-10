// Package hostipc owns the loopback control-plane channel between MCP
// subprocesses and the live Fabrik host (GUI or headless server).
//
// The host writes <canvasDir>/host.json (0600, atomic tmp+rename) with its
// pid, URL and a random 32-byte secret. MCP subprocesses receive a scoped
// per-session HMAC bearer token (FABRIK_HOST_TOKEN) bound to
// (session_id, board_id); the host re-verifies it before any mutating call.
package hostipc

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
)

type sessionTokenPayload struct {
	SessionID string `json:"s"`
	BoardID   string `json:"b"`
}

// MintSessionToken mints a scoped bearer token binding sessionID to boardID.
func MintSessionToken(secret []byte, sessionID, boardID string) string {
	//nolint:errcheck // a two-string payload cannot fail to marshal.
	payload, _ := json.Marshal(sessionTokenPayload{SessionID: sessionID, BoardID: boardID})
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	sig := mac.Sum(nil)
	return base64.RawURLEncoding.EncodeToString(payload) + "." +
		base64.RawURLEncoding.EncodeToString(sig)
}

// VerifySessionToken verifies a scoped bearer token.
func VerifySessionToken(secret []byte, token string) (sessionID, boardID string, ok bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return "", "", false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", "", false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", "", false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	if !hmac.Equal(mac.Sum(nil), sig) {
		return "", "", false
	}
	var p sessionTokenPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return "", "", false
	}
	if strings.TrimSpace(p.SessionID) == "" {
		return "", "", false
	}
	return p.SessionID, p.BoardID, true
}

const adminTokenMarker = "host-admin-v1"

// MintAdminToken mints a host-admin token for non-session internal calls.
func MintAdminToken(secret []byte) string {
	payload := []byte(adminTokenMarker)
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	sig := mac.Sum(nil)
	return base64.RawURLEncoding.EncodeToString(payload) + "." +
		base64.RawURLEncoding.EncodeToString(sig)
}

// VerifyAdminToken reports whether token is a valid host-admin token.
func VerifyAdminToken(secret []byte, token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	if string(payload) != adminTokenMarker {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	return hmac.Equal(mac.Sum(nil), sig)
}
