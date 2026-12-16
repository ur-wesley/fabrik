package remoteserver

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	pairApprovalTTL     = 2 * time.Minute
	maxPendingApprovals = 3
	deniedDeviceIgnore  = 10 * time.Minute
	// maxApprovalRequestsPerIP and approvalRateWindow bound how often one IP may open pair requests. Valid requests
	// count too, so the limit is on attempts, not failures.
	maxApprovalRequestsPerIP = 5
	approvalRateWindow       = 10 * time.Minute
	approvalTick             = time.Second
	// approvalRecordKeep is how long an ended request stays in memory when nobody polls it.
	approvalRecordKeep  = time.Minute
	approvalNonceBytes  = 32
	approvalIDBytes     = 16
	rawCodeRefusal      = "raw codes are not accepted; update the client"
	approvalUnavailable = "approval_unavailable"
)

// approvalPollWait bounds one long-poll of GET /v1/pair/request/{id}. Tests shorten it.
var approvalPollWait = 25 * time.Second

// Request statuses as the poll endpoint reports them.
const (
	approvalPending  = "pending"
	approvalApproved = "approved"
	approvalDenied   = "denied"
	approvalExpired  = "expired"
)

var (
	// ErrApprovalUnknown is returned by DecidePairRequest for an ID that names no pending request.
	ErrApprovalUnknown = errors.New("unknown pair request")
	// ErrApprovalNotPending is returned by DecidePairRequest for a request that already ended or is being decided.
	ErrApprovalNotPending = errors.New("pair request is no longer pending")
	// errApprovalLimited is returned when a request is refused by the rate, pending, denied-device or IP limits.
	errApprovalLimited = errors.New("too many pair requests")
)

// PairApprovalRequest is a pair request that waits for the user. Code is the SAS both sides show.
// ReplacesDevice is the name of the paired device that approving this request replaces (same device ID), or
// empty when no device has the ID.
type PairApprovalRequest struct {
	ID             string
	DeviceName     string
	DeviceID       string
	IP             string
	Code           string
	ExpiresAt      time.Time
	ReplacesDevice string
	// ShortCode, PairCode and PairLink are set when the server runs with
	// Deps.HeadlessPairWithCode: the companion 6-digit PAKE code, the companion
	// fbk- pair code and the fabrik://pair link for that code.
	ShortCode string
	PairCode  string
	PairLink  string
}

// Approver is told about each pair request that waits for a decision, and when that request ends. Calls run on
// a goroutine of their own: they never block an HTTP handler, and no server lock is held during them. Each
// request gets PairRequested before PairRequestClosed. An Approver may call DecidePairRequest from either call.
type Approver interface {
	PairRequested(req PairApprovalRequest)
	PairRequestClosed(id string)
}

// ConsolePairNotice is what a headless server hands to Deps.ConsolePair when a client asks to pair without an
// Approver. Code is a fresh single-use pair code: it is shown only on the server's console, never sent back to
// the client and never written to the audit log.
type ConsolePairNotice struct {
	DeviceName string
	DeviceID   string
	IP         string
	Code       string
	Preset     string
	ExpiresAt  time.Time
}

// pairApproval is one pair request. Fields after done are guarded by approvalState.mu.
type pairApproval struct {
	req    PairApprovalRequest
	status string
	// deciding is set while DecidePairRequest creates the device. The request cannot expire meanwhile.
	deciding bool
	// bundleLink links the companion pair code and short code that must be removed when the request ends.
	bundleLink string
	// done is closed when status leaves pending.
	done   chan struct{}
	token  string
	device PublicDevice
}

// approvalState holds the pair requests in memory. A restart forgets them.
type approvalState struct {
	mu      sync.Mutex
	pending map[string]*pairApproval
	// denied maps a device ID to the time until which its requests are refused.
	denied map[string]time.Time
	// requests maps an IP to the times of its recent pair requests, for the per-IP rate limit.
	requests map[string][]time.Time
}

type pairRequestBody struct {
	DeviceName  string `json:"device_name"`
	DeviceID    string `json:"device_id"`
	ClientNonce string `json:"client_nonce"`
}

type pairRequestReply struct {
	RequestID          string `json:"request_id"`
	ServerNonce        string `json:"server_nonce"`
	ShortCodeAvailable bool   `json:"short_code_available,omitempty"`
	CodeLogged         bool   `json:"code_logged,omitempty"`
}

type pairPollReply struct {
	Status   string        `json:"status"`
	Token    string        `json:"token,omitempty"`
	Device   *PublicDevice `json:"device,omitempty"`
	ServerID string        `json:"server_id,omitempty"`
}

// reqTag is the audit form of a request ID. The ID is the bearer credential for the token poll, so the log
// holds only a short hash of it.
func reqTag(id string) string {
	sum := sha256.Sum256([]byte(id))
	return "req:" + hex.EncodeToString(sum[:])[:12]
}

// auditApproval records a pair request event under its redacted request tag.
func (s *Server) auditApproval(event, id, deviceID, ip string) {
	s.audit.Log(event, map[string]any{"ip": ip, "device_id": deviceID, "request": reqTag(id)})
}

// approverAvailable reports whether a can be called. A typed nil (a nil pointer, map, func, ... stored in the
// interface) is not available: approval must answer approval_unavailable instead of calling into it.
func approverAvailable(a Approver) bool {
	if a == nil {
		return false
	}
	v := reflect.ValueOf(a)
	switch v.Kind() {
	case reflect.Ptr, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.Interface:
		return !v.IsNil()
	default:
		return true
	}
}

// handlePairRequest opens a pair request: POST /v1/pair/request.
func (s *Server) handlePairRequest(w http.ResponseWriter, r *http.Request) {
	ip := peerIP(r.RemoteAddr)
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	approver := s.deps.Approver
	if !approverAvailable(approver) {
		if s.deps.ConsolePair == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]string{"error": approvalUnavailable})
			return
		}
		s.handleConsolePairRequest(w, r, ip, s.deps.ConsolePair)
		return
	}
	now := s.now()
	if s.pairs.IPBlocked(ip, now) {
		s.failPair(w, ip, http.StatusTooManyRequests)
		return
	}
	setPairReadDeadline(w)
	r.Body = http.MaxBytesReader(w, r.Body, maxPairBodyBytes)
	var body pairRequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		status := http.StatusBadRequest
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			status = http.StatusRequestEntityTooLarge
		}
		s.refuseMalformed(w, ip, status)
		return
	}

	name, err := normalizeDeviceName(body.DeviceName)
	if err == nil {
		err = validateDeviceID(body.DeviceID)
	}
	if err != nil {
		s.refuseMalformed(w, ip, pairErrorStatus(err))
		return
	}
	clientNonce, err := hex.DecodeString(body.ClientNonce)
	if err != nil || len(clientNonce) != approvalNonceBytes {
		s.refuseMalformed(w, ip, http.StatusBadRequest)
		return
	}
	serverNonce, err := randomBytes(approvalNonceBytes)
	if err != nil {
		s.failPair(w, ip, http.StatusInternalServerError)
		return
	}
	idBytes, err := randomBytes(approvalIDBytes)
	if err != nil {
		s.failPair(w, ip, http.StatusInternalServerError)
		return
	}
	reqID := hex.EncodeToString(idBytes)

	ap, err := s.admitApproval(PairApprovalRequest{
		ID:         reqID,
		DeviceName: name,
		DeviceID:   body.DeviceID,
		IP:         ip,
		Code:       SAS(clientNonce, serverNonce, s.fingerprint),
		ExpiresAt:  now.Add(pairApprovalTTL),
	}, now)
	if err != nil {
		s.failPair(w, ip, http.StatusTooManyRequests)
		return
	}
	reply := pairRequestReply{RequestID: reqID, ServerNonce: hex.EncodeToString(serverNonce)}
	if s.deps.HeadlessPairWithCode {
		bundle, berr := s.pairs.CreatePairBundle(now, s.consolePairPermissions(), body.DeviceID)
		if berr != nil {
			s.dropPendingApproval(reqID)
			log.Printf("remoteserver: pair bundle: %v", berr)
			s.failPair(w, ip, http.StatusInternalServerError)
			return
		}
		ap.req.ShortCode = bundle.ShortCode
		ap.req.PairCode = bundle.PairCode
		ap.req.PairLink = s.PairLink(bundle.PairCode)
		ap.bundleLink = bundle.link
		reply.ShortCodeAvailable = true
		reply.CodeLogged = true
	}
	s.auditApproval("pair_request", reqID, body.DeviceID, ip)
	go s.watchApproval(ap, approver)

	writeJSON(w, http.StatusOK, reply)
}

// handleConsolePairRequest answers a headless server's POST /v1/pair/request: it validates and rate-limits the
// request, issues a fresh single-use pair code and hands it to consolePair so the operator can read it from the
// server's logs. The code is never returned over HTTP and never written to the audit log. The reply is a 202
// with code_logged: logging a code is a normal success on a headless server, not an error. Older clients that
// only understand 501 fall back to code entry.
func (s *Server) handleConsolePairRequest(
	w http.ResponseWriter,
	r *http.Request,
	ip string,
	consolePair func(ConsolePairNotice),
) {
	now := s.now()
	if s.pairs.IPBlocked(ip, now) {
		s.failPair(w, ip, http.StatusTooManyRequests)
		return
	}
	if !s.allowApprovalRequest(ip, now) {
		s.failPair(w, ip, http.StatusTooManyRequests)
		return
	}
	setPairReadDeadline(w)
	r.Body = http.MaxBytesReader(w, r.Body, maxPairBodyBytes)
	var body pairRequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		status := http.StatusBadRequest
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			status = http.StatusRequestEntityTooLarge
		}
		s.refuseMalformed(w, ip, status)
		return
	}

	name, err := normalizeDeviceName(body.DeviceName)
	if err == nil {
		err = validateDeviceID(body.DeviceID)
	}
	if err != nil {
		s.refuseMalformed(w, ip, pairErrorStatus(err))
		return
	}
	perms := s.consolePairPermissions()
	code, expires, err := s.pairs.Create(now, perms)
	if err != nil {
		s.failPair(w, ip, http.StatusInternalServerError)
		return
	}
	consolePair(ConsolePairNotice{
		DeviceName: name,
		DeviceID:   body.DeviceID,
		IP:         ip,
		Code:       code,
		Preset:     perms.Preset,
		ExpiresAt:  expires,
	})
	s.audit.Log("pair_code_requested", map[string]any{
		"ip": ip, "device_id": body.DeviceID, "device_name": name,
	})
	writeJSON(w, http.StatusAccepted, map[string]any{"code_logged": true})
}

// allowApprovalRequest enforces the per-IP pair-request rate limit and records the attempt when it passes. It
// is the limiter admitApproval applies, exposed for the console-pair path, which opens no pending approval.
func (s *Server) allowApprovalRequest(ip string, now time.Time) bool {
	st := &s.approvals
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.admitRequestLocked(ip, now)
}

// consolePairPermissions returns the preset used for headless issued codes:
// Deps.ConsolePairPreset when valid, otherwise the work preset.
func (s *Server) consolePairPermissions() Permissions {
	if preset := s.deps.ConsolePairPreset; preset != "" {
		if p, err := PresetPermissions(preset); err == nil {
			return p
		}
	}
	return defaultPairPermissions()
}

// handlePairPoll long-polls GET /v1/pair/request/{id}. It answers as soon as the request is decided, expires or
// the server closes, or with "pending" after approvalPollWait. The token of an approved request is sent once:
// the request is forgotten after any terminal answer.
func (s *Server) handlePairPoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/pair/request/")
	wait := time.NewTimer(approvalPollWait)
	defer wait.Stop()

	st := &s.approvals
	for {
		st.mu.Lock()
		ap, ok := st.pending[id]
		if !ok {
			st.mu.Unlock()
			writeJSON(w, http.StatusNotFound, map[string]string{"status": "unknown"})
			return
		}
		s.settleLocked(ap, s.now())
		if ap.status != approvalPending {
			reply := pairPollReply{Status: ap.status}
			if ap.status == approvalApproved {
				dev := ap.device
				reply.Token = ap.token
				reply.Device = &dev
				reply.ServerID = s.serverID
			}
			delete(st.pending, id)
			link := ap.bundleLink
			st.mu.Unlock()
			s.cleanupBundle(link, s.now())
			writeJSON(w, http.StatusOK, reply)
			return
		}
		done := ap.done
		st.mu.Unlock()

		select {
		case <-done:
		case <-wait.C:
			writeJSON(w, http.StatusOK, pairPollReply{Status: approvalPending})
			return
		case <-r.Context().Done():
			return
		}
	}
}

// DecidePairRequest allows or denies the pending request id. An allowed request creates the device with perms,
// normalized first, and the token is then held for its next poll. An allowed request with an existing device ID
// replaces that device, and its old token stops working. A denial ignores the device ID for ten minutes.
// It returns ErrApprovalUnknown for an unknown ID and ErrApprovalNotPending for a request that already ended.
func (s *Server) DecidePairRequest(id string, allow bool, perms Permissions) error {
	st := &s.approvals
	now := s.now()
	st.mu.Lock()
	ap, ok := st.pending[id]
	if !ok {
		st.mu.Unlock()
		return ErrApprovalUnknown
	}
	if ap.deciding {
		st.mu.Unlock()
		return ErrApprovalNotPending
	}
	s.settleLocked(ap, now)
	if ap.status != approvalPending {
		link := ap.bundleLink
		st.mu.Unlock()
		s.cleanupBundle(link, now)
		return ErrApprovalNotPending
	}
	if !allow {
		st.denied[ap.req.DeviceID] = now.Add(deniedDeviceIgnore)
		s.finishLocked(ap, approvalDenied)
		s.auditApproval("pair_denied", id, ap.req.DeviceID, ap.req.IP)
		link := ap.bundleLink
		st.mu.Unlock()
		s.cleanupBundle(link, now)
		return nil
	}
	norm, err := perms.Normalize()
	if err != nil {
		st.mu.Unlock()
		return err
	}
	ap.deciding = true
	st.mu.Unlock()

	// Device creation does file I/O under its own lock, so it runs without approvals.mu held.
	token, dev, err := s.devices.addWith(ap.req.DeviceName, ap.req.DeviceID, norm)

	st.mu.Lock()
	ap.deciding = false
	if err != nil {
		st.mu.Unlock()
		return err
	}
	ap.status = approvalApproved
	ap.token = token
	ap.device = publicDevice(dev)
	close(ap.done)
	s.auditApproval("pair_approved", id, dev.ID, ap.req.IP)
	link := ap.bundleLink
	st.mu.Unlock()
	s.cleanupBundle(link, now)
	return nil
}

// ListPendingApprovals returns the pair requests still waiting for a decision,
// sorted by expiry then ID. Expired requests are settled first.
func (s *Server) ListPendingApprovals() []PairApprovalRequest {
	st := &s.approvals
	now := s.now()
	st.mu.Lock()
	out := make([]PairApprovalRequest, 0)
	var links []string
	for id, ap := range st.pending {
		s.settleLocked(ap, now)
		if ap.status == approvalPending {
			out = append(out, ap.req)
			continue
		}
		links = append(links, ap.bundleLink)
		if now.After(ap.req.ExpiresAt.Add(approvalRecordKeep)) {
			delete(st.pending, id)
		}
	}
	st.mu.Unlock()
	for _, link := range links {
		s.cleanupBundle(link, now)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].ExpiresAt.Equal(out[j].ExpiresAt) {
			return out[i].ExpiresAt.Before(out[j].ExpiresAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// DecidePairRequestBySAS decides a pending request by its 6-digit SAS code
// (spaces, dashes and middle dots are ignored). When sas is empty and exactly
// one request is pending, that request is chosen; with several pending requests
// it returns an error asking for the code.
func (s *Server) DecidePairRequestBySAS(sas string, allow bool, perms Permissions) (PairApprovalRequest, error) {
	st := &s.approvals
	now := s.now()

	normSAS := ""
	if strings.TrimSpace(sas) != "" {
		code, err := NormalizeShortCode(sas)
		if err != nil {
			return PairApprovalRequest{}, err
		}
		normSAS = code
	}

	st.mu.Lock()
	var candidates []*pairApproval
	var links []string
	for id, ap := range st.pending {
		s.settleLocked(ap, now)
		if ap.status == approvalPending {
			candidates = append(candidates, ap)
			continue
		}
		links = append(links, ap.bundleLink)
		if now.After(ap.req.ExpiresAt.Add(approvalRecordKeep)) {
			delete(st.pending, id)
		}
	}
	var chosen *pairApproval
	if normSAS == "" {
		switch len(candidates) {
		case 0:
			st.mu.Unlock()
			for _, link := range links {
				s.cleanupBundle(link, now)
			}
			return PairApprovalRequest{}, ErrApprovalUnknown
		case 1:
			chosen = candidates[0]
		default:
			st.mu.Unlock()
			for _, link := range links {
				s.cleanupBundle(link, now)
			}
			return PairApprovalRequest{}, fmt.Errorf("%d pending pair requests; specify the 6-digit SAS code", len(candidates))
		}
	} else {
		for _, ap := range candidates {
			code, err := NormalizeShortCode(ap.req.Code)
			if err == nil && code == normSAS {
				chosen = ap
			}
		}
		if chosen == nil {
			st.mu.Unlock()
			for _, link := range links {
				s.cleanupBundle(link, now)
			}
			return PairApprovalRequest{}, ErrApprovalUnknown
		}
	}
	req := chosen.req
	st.mu.Unlock()
	for _, link := range links {
		s.cleanupBundle(link, now)
	}
	if err := s.DecidePairRequest(req.ID, allow, perms); err != nil {
		return PairApprovalRequest{}, err
	}
	return req, nil
}

// pendingApprovalSnapshot returns the request with id when it is still pending.
func (s *Server) pendingApprovalSnapshot(id string) (PairApprovalRequest, bool) {
	st := &s.approvals
	now := s.now()
	st.mu.Lock()
	ap, ok := st.pending[id]
	if !ok {
		st.mu.Unlock()
		return PairApprovalRequest{}, false
	}
	s.settleLocked(ap, now)
	if ap.status != approvalPending {
		link := ap.bundleLink
		st.mu.Unlock()
		s.cleanupBundle(link, now)
		return PairApprovalRequest{}, false
	}
	req := ap.req
	st.mu.Unlock()
	return req, true
}

// cancelPendingApprovalForDevice ends any pending SAS approval for deviceID. It
// is called when the device pairs through a companion code instead, so the
// operator's approval prompt closes cleanly.
func (s *Server) cancelPendingApprovalForDevice(deviceID string) {
	st := &s.approvals
	now := s.now()
	st.mu.Lock()
	var links []string
	for _, ap := range st.pending {
		if ap.status == approvalPending && ap.req.DeviceID == deviceID && !ap.deciding {
			if s.finishLocked(ap, approvalExpired) {
				s.auditApproval("pair_cancelled", ap.req.ID, ap.req.DeviceID, ap.req.IP)
				links = append(links, ap.bundleLink)
			}
		}
	}
	st.mu.Unlock()
	for _, link := range links {
		s.cleanupBundle(link, now)
	}
}

// cleanupBundle removes the companion pair code and short code linked by link.
func (s *Server) cleanupBundle(link string, now time.Time) {
	if link == "" {
		return
	}
	if err := s.pairs.RemoveLink(link, now); err != nil {
		log.Printf("remoteserver: cleanup pair bundle: %v", err)
	}
}

// dropPendingApproval removes a just-admitted approval that was never reported
// to the approver (its watch goroutine has not started yet).
func (s *Server) dropPendingApproval(id string) {
	st := &s.approvals
	st.mu.Lock()
	delete(st.pending, id)
	st.mu.Unlock()
}

// admitApproval adds a pending request. It refuses the request when its IP has opened maxApprovalRequestsPerIP
// requests in approvalRateWindow, when the device is in its denial window, or when maxPendingApprovals requests
// are already waiting. A request that passes the rate limit counts toward it, valid or not.
func (s *Server) admitApproval(req PairApprovalRequest, now time.Time) (*pairApproval, error) {
	st := &s.approvals
	req.ReplacesDevice = s.deviceNameFor(req.DeviceID)
	st.mu.Lock()
	defer st.mu.Unlock()

	if st.requests == nil {
		st.requests = make(map[string][]time.Time)
	}
	if !st.admitRequestLocked(req.IP, now) {
		return nil, errApprovalLimited
	}

	for id, until := range st.denied {
		if !now.Before(until) {
			delete(st.denied, id)
		}
	}
	if until, ok := st.denied[req.DeviceID]; ok && now.Before(until) {
		return nil, errApprovalLimited
	}
	live := 0
	for id, ap := range st.pending {
		s.settleLocked(ap, now)
		switch {
		case ap.status == approvalPending:
			live++
		case now.After(ap.req.ExpiresAt.Add(approvalRecordKeep)):
			delete(st.pending, id)
		}
	}
	if live >= maxPendingApprovals {
		return nil, errApprovalLimited
	}
	ap := &pairApproval{req: req, status: approvalPending, done: make(chan struct{})}
	st.pending[req.ID] = ap
	return ap, nil
}

// admitRequestLocked enforces the per-IP pair-request rate limit, recording the attempt when it passes. A
// request that passes counts toward the limit, valid or not. Caller holds st.mu.
func (st *approvalState) admitRequestLocked(ip string, now time.Time) bool {
	if st.requests == nil {
		st.requests = make(map[string][]time.Time)
	}
	cutoff := now.Add(-approvalRateWindow)
	for key, times := range st.requests {
		kept := pruneTimes(times, cutoff)
		if len(kept) == 0 {
			delete(st.requests, key)
		} else {
			st.requests[key] = kept
		}
	}
	if len(st.requests[ip]) >= maxApprovalRequestsPerIP {
		return false
	}
	st.requests[ip] = append(st.requests[ip], now)
	return true
}

// deviceNameFor returns the name of the paired device with id, or "" when none has it.
func (s *Server) deviceNameFor(id string) string {
	for _, d := range s.devices.List() {
		if d.ID == id {
			return d.Name
		}
	}
	return ""
}

// pruneTimes returns the entries of ts after cutoff.
func pruneTimes(ts []time.Time, cutoff time.Time) []time.Time {
	out := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}

// watchApproval reports ap to the approver and then reports its end. It runs on its own goroutine.
func (s *Server) watchApproval(ap *pairApproval, approver Approver) {
	approver.PairRequested(ap.req)
	tick := time.NewTicker(approvalTick)
	defer tick.Stop()
	stop := s.stop
	for {
		select {
		case <-ap.done:
			s.approvals.mu.Lock()
			expired := ap.status == approvalExpired
			link := ap.bundleLink
			s.approvals.mu.Unlock()
			if expired {
				s.cleanupBundle(link, s.now())
			}
			approver.PairRequestClosed(ap.req.ID)
			return
		case <-tick.C:
			now := s.now()
			s.approvals.mu.Lock()
			s.settleLocked(ap, now)
			expired := ap.status == approvalExpired
			link := ap.bundleLink
			s.approvals.mu.Unlock()
			if expired {
				s.cleanupBundle(link, now)
			}
		case <-stop:
			// The server is closing. A request being decided is left to finish, and the ticker then
			// expires it at its deadline, so stop is taken once.
			stop = nil
			now := s.now()
			s.approvals.mu.Lock()
			expired := s.finishLocked(ap, approvalExpired)
			if expired {
				s.auditApproval("pair_expired", ap.req.ID, ap.req.DeviceID, ap.req.IP)
			}
			link := ap.bundleLink
			s.approvals.mu.Unlock()
			if expired {
				s.cleanupBundle(link, now)
			}
		}
	}
}

// settleLocked expires ap once its deadline has passed. Caller holds approvals.mu.
func (s *Server) settleLocked(ap *pairApproval, now time.Time) {
	if now.Before(ap.req.ExpiresAt) {
		return
	}
	if s.finishLocked(ap, approvalExpired) {
		s.auditApproval("pair_expired", ap.req.ID, ap.req.DeviceID, ap.req.IP)
	}
}

// finishLocked ends a pending request that is not being decided and wakes its waiters. It reports whether it
// ended the request. Caller holds approvals.mu.
func (s *Server) finishLocked(ap *pairApproval, status string) bool {
	if ap.status != approvalPending || ap.deciding {
		return false
	}
	ap.status = status
	close(ap.done)
	return true
}

// failPair answers a refused pair request with status, without counting it against the IP.
func (s *Server) failPair(w http.ResponseWriter, ip string, status int) {
	s.audit.Log("pair_fail", map[string]any{"ip": ip, "status": status})
	http.Error(w, http.StatusText(status), status)
}

// refuseMalformed answers a malformed pair request and counts it against ip exactly as a wrong pair code is
// counted, so repeated malformed requests block the IP.
func (s *Server) refuseMalformed(w http.ResponseWriter, ip string, status int) {
	if err := s.pairs.RecordFailure(ip, s.now()); err != nil {
		log.Printf("remoteserver: pair request failure: %v", err)
	}
	s.failPair(w, ip, status)
}

// setPairReadDeadline bounds how long a slow client may hold a pair request body open. Not every
// ResponseWriter supports deadlines, so ErrNotSupported is ignored.
func setPairReadDeadline(w http.ResponseWriter) {
	if err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(pairReadTimeout)); err != nil &&
		!errors.Is(err, http.ErrNotSupported) {
		log.Printf("remoteserver: pair read deadline: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func randomBytes(n int) ([]byte, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return nil, fmt.Errorf("generate random bytes: %w", err)
	}
	return buf, nil
}
