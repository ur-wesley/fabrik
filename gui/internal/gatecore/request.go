package gatecore

import (
	"io"
	"net/http"
	"strings"
)

// IsUnsafeMethod reports whether method changes state and needs an Origin check.
func IsUnsafeMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// IsWebSocket reports an Upgrade: websocket request.
func IsWebSocket(r *http.Request) bool {
	return HeaderHasToken(r, "Upgrade", "websocket")
}

// HeaderHasToken reports whether a comma-separated header contains token.
func HeaderHasToken(r *http.Request, name, token string) bool {
	for _, v := range r.Header.Values(name) {
		for _, part := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

// WritePlain writes a short no-store text response.
func WritePlain(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, message+"\n")
}

// ValidNext accepts only local absolute paths (no scheme, no //, no backslash,
// no control characters).
func ValidNext(next string) bool {
	if next == "" {
		return false
	}
	if next[0] != '/' || strings.HasPrefix(next, "//") {
		return false
	}
	if strings.Contains(next, "\\") || strings.Contains(next, "://") {
		return false
	}
	for _, r := range next {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
