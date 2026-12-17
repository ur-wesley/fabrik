package remoteserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	controlFileName = "control.json"
	controlTimeout  = 10 * time.Second
	maxControlBody  = 64 << 10
)

// controlFile is the discovery file written to <dir>/control.json while the
// loopback control server runs.
type controlFile struct {
	Addr   string `json:"addr"`
	Secret string `json:"secret"`
	PID    int    `json:"pid"`
}

// ControlPendingPair is one pending SAS approval as reported by the local
// control API.
type ControlPendingPair struct {
	ID             string    `json:"id"`
	DeviceName     string    `json:"device_name"`
	DeviceID       string    `json:"device_id"`
	IP             string    `json:"ip"`
	Code           string    `json:"code"`
	ExpiresAt      time.Time `json:"expires_at"`
	ReplacesDevice string    `json:"replaces_device"`
}

// ControlDecision reports the request a control decide call processed.
type ControlDecision struct {
	ID         string `json:"id"`
	DeviceName string `json:"device_name"`
	Code       string `json:"code"`
	Allow      bool   `json:"allow"`
	Preset     string `json:"preset"`
}

type controlPendingReply struct {
	Pending []ControlPendingPair `json:"pending"`
}

type controlDecideReply struct {
	Decided ControlDecision `json:"decided"`
}

type controlDecideRequest struct {
	ID     string `json:"id"`
	SAS    string `json:"sas"`
	Allow  bool   `json:"allow"`
	Preset string `json:"preset"`
}

// startControlLocked binds the loopback-only control server, writes
// <dir>/control.json and starts serving. Caller holds s.mu.
func (s *Server) startControlLocked() error {
	secretBytes, err := randomBytes(32)
	if err != nil {
		return fmt.Errorf("control ipc: %w", err)
	}
	secret := hex.EncodeToString(secretBytes)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("control ipc listen: %w", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/control/pair/pending", s.controlAuth(secret, s.handleControlPending))
	mux.HandleFunc("/control/pair/decide", s.controlAuth(secret, s.handleControlDecide))
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
	}
	raw, err := json.MarshalIndent(controlFile{
		Addr:   ln.Addr().String(),
		Secret: secret,
		PID:    os.Getpid(),
	}, "", "  ")
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("control ipc: %w", err)
	}
	raw = append(raw, '\n')
	if err := writeFileAtomic(filepath.Join(s.dir, controlFileName), raw, 0o600); err != nil {
		_ = ln.Close()
		return fmt.Errorf("write control.json: %w", err)
	}
	s.controlSrv = srv
	s.controlLn = ln
	s.controlSecret = secret
	s.controlAddr = ln.Addr().String()
	go func() {
		_ = srv.Serve(ln)
	}()
	return nil
}

// controlAuth wraps next with constant-time bearer secret verification.
func (s *Server) controlAuth(secret string, next http.HandlerFunc) http.HandlerFunc {
	want := sha256.Sum256([]byte(secret))
	return func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		ok := false
		const prefix = "Bearer "
		if strings.HasPrefix(auth, prefix) {
			token := strings.TrimSpace(auth[len(prefix):])
			got := sha256.Sum256([]byte(token))
			ok = subtle.ConstantTimeCompare(got[:], want[:]) == 1
		}
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (s *Server) handleControlPending(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	pending := s.ListPendingApprovals()
	out := make([]ControlPendingPair, 0, len(pending))
	for _, req := range pending {
		out = append(out, ControlPendingPair{
			ID:             req.ID,
			DeviceName:     req.DeviceName,
			DeviceID:       req.DeviceID,
			IP:             req.IP,
			Code:           req.Code,
			ExpiresAt:      req.ExpiresAt,
			ReplacesDevice: req.ReplacesDevice,
		})
	}
	writeJSON(w, http.StatusOK, controlPendingReply{Pending: out})
}

func (s *Server) handleControlDecide(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxControlBody)
	var body controlDecideRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request"})
		return
	}
	preset := strings.TrimSpace(body.Preset)
	if preset == "" {
		preset = "work"
	}
	perms, err := PresetPermissions(preset)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_preset"})
		return
	}

	var req PairApprovalRequest
	if id := strings.TrimSpace(body.ID); id != "" {
		snap, ok := s.pendingApprovalSnapshot(id)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_pair_request"})
			return
		}
		if err := s.DecidePairRequest(id, body.Allow, perms); err != nil {
			writeControlDecideError(w, err)
			return
		}
		req = snap
	} else {
		req, err = s.DecidePairRequestBySAS(body.SAS, body.Allow, perms)
		if err != nil {
			writeControlDecideError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, controlDecideReply{Decided: ControlDecision{
		ID:         req.ID,
		DeviceName: req.DeviceName,
		Code:       req.Code,
		Allow:      body.Allow,
		Preset:     preset,
	}})
}

func writeControlDecideError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrApprovalUnknown):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_pair_request"})
	case errors.Is(err, ErrApprovalNotPending):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "not_pending"})
	case strings.Contains(err.Error(), "pending pair requests"):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
}

// removeControlFile deletes path only when it still belongs to the server with
// the given secret.
func removeControlFile(path, secret string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var f controlFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return
	}
	want := sha256.Sum256([]byte(secret))
	got := sha256.Sum256([]byte(f.Secret))
	if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		return
	}
	_ = os.Remove(path)
}

func readControlFile(dir string) (controlFile, error) {
	raw, err := os.ReadFile(filepath.Join(dir, controlFileName))
	if err != nil {
		return controlFile{}, fmt.Errorf("read control.json: %w", err)
	}
	var f controlFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return controlFile{}, fmt.Errorf("parse control.json: %w", err)
	}
	if f.Addr == "" || f.Secret == "" {
		return controlFile{}, errors.New("control.json: missing addr or secret")
	}
	return f, nil
}

func controlRequest(ctx context.Context, dir, method, path string, payload any) ([]byte, error) {
	f, err := readControlFile(dir)
	if err != nil {
		return nil, err
	}
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+f.Addr+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+f.Secret)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := controlHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("control %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(io.LimitReader(resp.Body, maxControlBody))
	if err != nil {
		return nil, fmt.Errorf("control %s: %w", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("control %s: status %d: %s", path, resp.StatusCode, strings.TrimSpace(string(out)))
	}
	return out, nil
}

var controlHTTPClient = &http.Client{Timeout: controlTimeout}

// ListPendingViaControl returns the pending pair approvals of the server whose
// control.json is in dir. It is the client helper for the CLI and container
// operator flows.
func ListPendingViaControl(ctx context.Context, dir string) ([]ControlPendingPair, error) {
	raw, err := controlRequest(ctx, dir, http.MethodGet, "/control/pair/pending", nil)
	if err != nil {
		return nil, err
	}
	var reply controlPendingReply
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, fmt.Errorf("parse control pending reply: %w", err)
	}
	if reply.Pending == nil {
		reply.Pending = []ControlPendingPair{}
	}
	return reply.Pending, nil
}

// DecideViaControl decides a pending pair request on the server whose
// control.json is in dir. sasOrID may be a 6-digit SAS code or a request ID;
// empty sasOrID selects the only pending request and fails if several are
// pending. preset defaults to work when empty.
func DecideViaControl(ctx context.Context, dir, sasOrID string, allow bool, preset string) (ControlDecision, error) {
	body := controlDecideRequest{Allow: allow, Preset: preset}
	trimmed := strings.TrimSpace(sasOrID)
	if trimmed != "" {
		if _, err := NormalizeShortCode(trimmed); err == nil {
			body.SAS = trimmed
		} else {
			body.ID = trimmed
		}
	}
	raw, err := controlRequest(ctx, dir, http.MethodPost, "/control/pair/decide", body)
	if err != nil {
		return ControlDecision{}, err
	}
	var reply controlDecideReply
	if err := json.Unmarshal(raw, &reply); err != nil {
		return ControlDecision{}, fmt.Errorf("parse control decide reply: %w", err)
	}
	return reply.Decided, nil
}
