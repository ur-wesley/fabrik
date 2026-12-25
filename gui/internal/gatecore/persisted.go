package gatecore

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ReadSecret reads and validates the persisted secret.
func ReadSecret(dir, file string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return "", fmt.Errorf("gate: read secret: %w", err)
	}
	secret := strings.ToLower(strings.TrimSpace(string(raw)))
	decoded, err := hex.DecodeString(secret)
	if err != nil || len(decoded) != 32 {
		return "", fmt.Errorf("gate: invalid secret file %s", filepath.Join(dir, file))
	}
	return secret, nil
}

// LoadOrCreateSecret reads the persisted secret, creating it once with mode
// 0600 when absent. A corrupt file is an error, never silently replaced.
func LoadOrCreateSecret(dir, file string) (secret string, created bool, err error) {
	secret, err = ReadSecret(dir, file)
	if err == nil {
		return secret, false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", false, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", false, fmt.Errorf("gate: generate secret: %w", err)
	}
	secret = hex.EncodeToString(raw)
	f, err := os.OpenFile(filepath.Join(dir, file), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		// Another process created it first.
		existing, rerr := ReadSecret(dir, file)
		return existing, false, rerr
	}
	if err != nil {
		return "", false, fmt.Errorf("gate: create secret: %w", err)
	}
	if _, err := f.WriteString(secret + "\n"); err != nil {
		_ = f.Close()
		return "", false, fmt.Errorf("gate: write secret: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", false, fmt.Errorf("gate: close secret: %w", err)
	}
	_ = os.Chmod(filepath.Join(dir, file), 0o600)
	return secret, true, nil
}

// TokenMatches compares two tokens in constant time.
func TokenMatches(secret, token string) bool {
	if secret == "" || token == "" {
		return false
	}
	a := sha256.Sum256([]byte(secret))
	b := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// ReadPort reads the persisted loopback port.
func ReadPort(dir, file string) (int, error) {
	raw, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return 0, fmt.Errorf("gate: read port: %w", err)
	}
	port, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("gate: invalid port file %s", filepath.Join(dir, file))
	}
	return port, nil
}

// ListenPersisted binds 127.0.0.1 on the saved port, or picks and saves a free
// port on first start. A saved port that is no longer available fails loudly.
func ListenPersisted(dir, file string) (int, net.Listener, error) {
	saved, err := ReadPort(dir, file)
	if err == nil {
		return listenSaved(saved, filepath.Join(dir, file))
	}
	if !errors.Is(err, os.ErrNotExist) {
		return 0, nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, nil, fmt.Errorf("gate: bind loopback: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := os.WriteFile(filepath.Join(dir, file), []byte(strconv.Itoa(port)+"\n"), 0o600); err != nil {
		_ = ln.Close()
		return 0, nil, fmt.Errorf("gate: save port: %w", err)
	}
	_ = os.Chmod(filepath.Join(dir, file), 0o600)
	return port, ln, nil
}

func listenSaved(port int, portFile string) (int, net.Listener, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return 0, nil, fmt.Errorf("gate: saved port %d is not available (in use or blocked): %w; stop the process using it or delete %s to pick a new port", port, err, portFile)
	}
	return port, ln, nil
}

// LoginURL builds the login URL carrying the secret and next redirect.
func LoginURL(port int, secret, loginPath, next string) string {
	u := url.URL{
		Scheme: "http",
		Host:   fmt.Sprintf("127.0.0.1:%d", port),
		Path:   loginPath,
	}
	q := url.Values{}
	q.Set("token", secret)
	q.Set("next", next)
	u.RawQuery = q.Encode()
	return u.String()
}

// ReadLoginURL builds the login URL from the persisted secret and port without
// starting or mutating anything.
func ReadLoginURL(dir, secretFile, portFile, loginPath string) (string, error) {
	secret, err := ReadSecret(dir, secretFile)
	if err != nil {
		return "", err
	}
	port, err := ReadPort(dir, portFile)
	if err != nil {
		return "", err
	}
	return LoginURL(port, secret, loginPath, "/"), nil
}
