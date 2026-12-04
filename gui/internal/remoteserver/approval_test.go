package remoteserver

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeApprover records approval callbacks. Calls are buffered so the server never blocks on the test.
type fakeApprover struct {
	requested chan PairApprovalRequest
	closed    chan string
}

func newFakeApprover() *fakeApprover {
	return &fakeApprover{requested: make(chan PairApprovalRequest, 16), closed: make(chan string, 16)}
}

func (a *fakeApprover) PairRequested(req PairApprovalRequest) { a.requested <- req }
func (a *fakeApprover) PairRequestClosed(id string)           { a.closed <- id }

// proofBody builds the body of a code-pairing request for code against fingerprint.
func proofBody(code, fingerprint, name, deviceID string) map[string]string {
	return map[string]string{"proof": CodeProof(code, fingerprint), "device_name": name, "device_id": deviceID}
}

// approvalDeps is testDeps with the given approver and clock. A nil clock means the real one.
func approvalDeps(approver Approver, clock func() time.Time) Deps {
	deps := testDeps(nil)
	deps.Approver = approver
	deps.Clock = clock
	return deps
}

// postJSON posts body to path on the test server and returns the response and its body.
func (ts *testServer) postJSON(path string, body any) (*http.Response, []byte) {
	ts.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		ts.t.Fatal(err)
	}
	resp, err := ts.cli.Post("https://"+ts.srv.Addr()+path, "application/json", bytes.NewReader(raw))
	if err != nil {
		ts.t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

// getPoll long-polls /v1/pair/request/{id} on the test server.
func (ts *testServer) getPoll(id string) (*http.Response, []byte) {
	ts.t.Helper()
	resp, err := ts.cli.Get("https://" + ts.srv.Addr() + "/v1/pair/request/" + id)
	if err != nil {
		ts.t.Fatalf("GET poll: %v", err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

type approvalReply struct {
	RequestID   string `json:"request_id"`
	ServerNonce string `json:"server_nonce"`
}

type pollReply struct {
	Status   string       `json:"status"`
	Token    string       `json:"token"`
	Device   PublicDevice `json:"device"`
	ServerID string       `json:"server_id"`
}

// startApproval posts a pair request with clientNonce and returns its reply and HTTP status.
func (ts *testServer) startApproval(name, deviceID string, clientNonce []byte) (approvalReply, int) {
	ts.t.Helper()
	resp, body := ts.postJSON("/v1/pair/request", map[string]string{
		"device_name":  name,
		"device_id":    deviceID,
		"client_nonce": hex.EncodeToString(clientNonce),
	})
	var out approvalReply
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &out); err != nil {
			ts.t.Fatal(err)
		}
	}
	return out, resp.StatusCode
}

// recvApproval waits for the approver to be told about a request.
func recvApproval(t *testing.T, a *fakeApprover) PairApprovalRequest {
	t.Helper()
	select {
	case req := <-a.requested:
		return req
	case <-time.After(5 * time.Second):
		t.Fatal("approver was not told about the request")
	}
	return PairApprovalRequest{}
}

func recvClosed(t *testing.T, a *fakeApprover, id string) {
	t.Helper()
	select {
	case got := <-a.closed:
		if got != id {
			t.Fatalf("PairRequestClosed(%q), want %q", got, id)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("approver was not told the request closed")
	}
}

type pollResult struct {
	status int
	body   []byte
}

// pollAsync starts a long-poll in the background and returns a channel that receives its response.
func (ts *testServer) pollAsync(id string) <-chan pollResult {
	ch := make(chan pollResult, 1)
	go func() {
		resp, err := ts.cli.Get("https://" + ts.srv.Addr() + "/v1/pair/request/" + id)
		if err != nil {
			ch <- pollResult{status: -1, body: []byte(err.Error())}
			return
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		ch <- pollResult{resp.StatusCode, out}
	}()
	return ch
}

func recvPoll(t *testing.T, ch <-chan pollResult) pollResult {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(10 * time.Second):
		t.Fatal("long poll did not return")
	}
	return pollResult{}
}

func TestCodeProofRedeem(t *testing.T) {
	ts := startTestServer(t, nil)
	code, _, err := ts.srv.CreatePairCode()
	if err != nil {
		t.Fatal(err)
	}
	resp, body := ts.postPair(proofBody(code, ts.srv.Fingerprint(), "Laptop", "proof-dev"))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("proof status %d: %s", resp.StatusCode, body)
	}
	var out pairResponse
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.Token, "fbt_") || out.Device.Permissions.Preset != "work" {
		t.Fatalf("reply = %+v", out)
	}
}

func TestCodeProofRedeemUnit(t *testing.T) {
	dir := t.TempDir()
	codes := OpenPairCodes(dir)
	code, _, err := codes.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	fp := strings.Repeat("ab", 32)
	devices := mustOpenDevices(t, dir)
	if _, _, err := codes.RedeemProof(CodeProof(code, fp), "laptop", testDeviceID, "10.0.5.1", fp, pairTestNow, devices); err != nil {
		t.Fatalf("RedeemProof: %v", err)
	}
}

func TestCodeProofWrongFingerprintFails(t *testing.T) {
	dir := t.TempDir()
	codes := OpenPairCodes(dir)
	code, _, err := codes.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	devices := mustOpenDevices(t, dir)
	fp := strings.Repeat("ab", 32)
	proof := CodeProof(code, strings.Repeat("cd", 32))
	_, _, err = codes.RedeemProof(proof, "laptop", testDeviceID, "10.0.5.2", fp, pairTestNow, devices)
	if !errors.Is(err, ErrPairInvalid) {
		t.Fatalf("RedeemProof with another fingerprint's proof: err = %v, want ErrPairInvalid", err)
	}
	// The failed proof must not consume the code.
	if _, _, err := codes.RedeemProof(CodeProof(code, fp), "laptop", testDeviceID, "10.0.5.2", fp, pairTestNow, devices); err != nil {
		t.Fatalf("correct proof after a failure: %v", err)
	}
}

func TestRawCodeRejected(t *testing.T) {
	ts := startTestServer(t, nil)
	code, _, err := ts.srv.CreatePairCode()
	if err != nil {
		t.Fatal(err)
	}
	resp, body := ts.postPair(map[string]string{"code": code, "device_name": "Laptop", "device_id": "raw-dev"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("raw code status = %d, want 400", resp.StatusCode)
	}
	if !strings.Contains(string(body), "raw codes are not accepted; update the client") {
		t.Fatalf("raw code body = %s", body)
	}
	if strings.Contains(ts.auditLog(), code) {
		t.Fatal("audit log leaked the raw code")
	}
	// A rejected raw code is not consumed, so the proof still redeems it.
	if resp, body := ts.postPair(proofBody(code, ts.srv.Fingerprint(), "Laptop", "raw-dev")); resp.StatusCode != http.StatusOK {
		t.Fatalf("proof after raw rejection = %d: %s", resp.StatusCode, body)
	}
}

func TestApprovalFlowApproved(t *testing.T) {
	approver := newFakeApprover()
	ts := startTestServerWith(t, nil, approvalDeps(approver, nil))
	clientNonce := seqNonce(0x00)

	reply, status := ts.startApproval("Phone", "phone-1", clientNonce)
	if status != http.StatusOK {
		t.Fatalf("request status = %d", status)
	}
	req := recvApproval(t, approver)
	if req.ID != reply.RequestID || req.DeviceName != "Phone" || req.DeviceID != "phone-1" {
		t.Fatalf("approver request = %+v, reply = %+v", req, reply)
	}
	serverNonce, err := hex.DecodeString(reply.ServerNonce)
	if err != nil || len(serverNonce) != 32 {
		t.Fatalf("server_nonce %q is not 32 bytes of hex", reply.ServerNonce)
	}
	if want := SAS(clientNonce, serverNonce, ts.srv.Fingerprint()); req.Code != want {
		t.Fatalf("approver shows SAS %q, client computes %q", req.Code, want)
	}

	poll := ts.pollAsync(reply.RequestID)
	view, err := PresetPermissions("view")
	if err != nil {
		t.Fatal(err)
	}
	if err := ts.srv.DecidePairRequest(reply.RequestID, true, view); err != nil {
		t.Fatalf("DecidePairRequest: %v", err)
	}
	got := recvPoll(t, poll)
	var out pollReply
	if err := json.Unmarshal(got.body, &out); err != nil {
		t.Fatal(err)
	}
	if got.status != http.StatusOK || out.Status != "approved" || !strings.HasPrefix(out.Token, "fbt_") {
		t.Fatalf("poll = %d %s", got.status, got.body)
	}
	if out.Device.ID != "phone-1" || out.Device.Permissions.Preset != "view" || out.ServerID != ts.srv.serverID {
		t.Fatalf("poll device/server = %+v / %q", out.Device, out.ServerID)
	}
	recvClosed(t, approver, reply.RequestID)

	// The token is shown once: the request is forgotten after the approved poll.
	if resp, _ := ts.getPoll(reply.RequestID); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("second poll = %d, want 404", resp.StatusCode)
	}
	list := ts.srv.Devices()
	if len(list) != 1 || list[0].Permissions.Preset != "view" || capsString(list[0].Permissions.Caps) != "view" {
		t.Fatalf("devices = %+v, want one view device", list)
	}
	if !strings.Contains(ts.auditLog(), `"event":"pair_approved"`) {
		t.Fatal("audit missing pair_approved")
	}
	if strings.Contains(ts.auditLog(), out.Token) {
		t.Fatal("audit log leaked the token")
	}
}

func TestApprovalDenied(t *testing.T) {
	approver := newFakeApprover()
	ts := startTestServerWith(t, nil, approvalDeps(approver, nil))
	reply, status := ts.startApproval("Phone", "phone-2", seqNonce(0x00))
	if status != http.StatusOK {
		t.Fatalf("request status = %d", status)
	}
	recvApproval(t, approver)
	poll := ts.pollAsync(reply.RequestID)
	if err := ts.srv.DecidePairRequest(reply.RequestID, false, Permissions{}); err != nil {
		t.Fatal(err)
	}
	got := recvPoll(t, poll)
	if got.status != http.StatusOK || !strings.Contains(string(got.body), `"status":"denied"`) {
		t.Fatalf("poll = %d %s, want denied", got.status, got.body)
	}
	recvClosed(t, approver, reply.RequestID)
	if len(ts.srv.Devices()) != 0 {
		t.Fatal("denied request created a device")
	}
	if !strings.Contains(ts.auditLog(), `"event":"pair_denied"`) {
		t.Fatal("audit missing pair_denied")
	}
}

func TestDeniedDeviceIgnored(t *testing.T) {
	approver := newFakeApprover()
	ts := startTestServerWith(t, nil, approvalDeps(approver, nil))
	reply, _ := ts.startApproval("Phone", "phone-3", seqNonce(0x00))
	recvApproval(t, approver)
	if err := ts.srv.DecidePairRequest(reply.RequestID, false, Permissions{}); err != nil {
		t.Fatal(err)
	}
	if _, status := ts.startApproval("Phone", "phone-3", seqNonce(0x01)); status != http.StatusTooManyRequests {
		t.Fatalf("second request from denied device = %d, want 429", status)
	}
	if _, status := ts.startApproval("Tablet", "tablet-1", seqNonce(0x01)); status != http.StatusOK {
		t.Fatalf("request from another device = %d, want 200", status)
	}
}

func TestApprovalExpires(t *testing.T) {
	approver := newFakeApprover()
	var mu sync.Mutex
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	ts := startTestServerWith(t, nil, approvalDeps(approver, clock))
	reply, status := ts.startApproval("Phone", "phone-4", seqNonce(0x00))
	if status != http.StatusOK {
		t.Fatalf("request status = %d", status)
	}
	recvApproval(t, approver)

	mu.Lock()
	now = now.Add(3 * time.Minute)
	mu.Unlock()

	got := recvPoll(t, ts.pollAsync(reply.RequestID))
	if got.status != http.StatusOK || !strings.Contains(string(got.body), `"status":"expired"`) {
		t.Fatalf("poll after expiry = %d %s, want expired", got.status, got.body)
	}
	recvClosed(t, approver, reply.RequestID)
	if err := ts.srv.DecidePairRequest(reply.RequestID, true, Permissions{}); err == nil {
		t.Fatal("DecidePairRequest succeeded on an expired request")
	}
	if !strings.Contains(ts.auditLog(), `"event":"pair_expired"`) {
		t.Fatal("audit missing pair_expired")
	}
}

func TestApprovalMaxPending(t *testing.T) {
	approver := newFakeApprover()
	ts := startTestServerWith(t, nil, approvalDeps(approver, nil))
	for i, id := range []string{"dev-a", "dev-b", "dev-c"} {
		if _, status := ts.startApproval("Phone", id, seqNonce(byte(i))); status != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i+1, status)
		}
	}
	if _, status := ts.startApproval("Phone", "dev-d", seqNonce(0x09)); status != http.StatusTooManyRequests {
		t.Fatalf("fourth pending request = %d, want 429", status)
	}
}

func TestApprovalUnavailableHeadless(t *testing.T) {
	ts := startTestServerWith(t, nil, approvalDeps(nil, nil))
	resp, body := ts.postJSON("/v1/pair/request", map[string]string{
		"device_name":  "Phone",
		"device_id":    "phone-5",
		"client_nonce": hex.EncodeToString(seqNonce(0x00)),
	})
	if resp.StatusCode != http.StatusNotImplemented || !strings.Contains(string(body), "approval_unavailable") {
		t.Fatalf("headless request = %d %s, want 501 approval_unavailable", resp.StatusCode, body)
	}
}

// consolePairDeps is approvalDeps for a headless server that logs pair codes through notices.
func consolePairDeps(notices chan<- ConsolePairNotice, preset string) Deps {
	deps := approvalDeps(nil, nil)
	deps.ConsolePair = func(n ConsolePairNotice) { notices <- n }
	deps.ConsolePairPreset = preset
	return deps
}

// startConsolePair posts a /v1/pair/request for a headless server.
func (ts *testServer) startConsolePair(deviceID string) (*http.Response, []byte) {
	return ts.postJSON("/v1/pair/request", map[string]string{
		"device_name":  "Phone",
		"device_id":    deviceID,
		"client_nonce": hex.EncodeToString(seqNonce(0x00)),
	})
}

// TestConsolePairLogsCodeOnHeadless checks that a headless server with ConsolePair set issues a fresh code to
// the console, replies 202 with code_logged (and no error), keeps the code out of the HTTP reply and the audit
// log, and lets the code redeem a device with the configured preset.
func TestConsolePairLogsCodeOnHeadless(t *testing.T) {
	notices := make(chan ConsolePairNotice, 1)
	ts := startTestServerWith(t, nil, consolePairDeps(notices, "view"))
	resp, body := ts.startConsolePair("console-dev")
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("console pair status = %d, want 202: %s", resp.StatusCode, body)
	}
	var reply map[string]any
	if err := json.Unmarshal(body, &reply); err != nil {
		t.Fatal(err)
	}
	if _, hasError := reply["error"]; hasError {
		t.Fatalf("reply = %v, want no error field", reply)
	}
	if reply["code_logged"] != true {
		t.Fatalf("reply = %v, want code_logged", reply)
	}

	var notice ConsolePairNotice
	select {
	case notice = <-notices:
	case <-time.After(5 * time.Second):
		t.Fatal("ConsolePair was not called")
	}
	if !strings.HasPrefix(notice.Code, "fbk-") || notice.Preset != "view" ||
		notice.DeviceName != "Phone" || notice.DeviceID != "console-dev" || notice.IP != "127.0.0.1" {
		t.Fatalf("notice = %+v", notice)
	}
	if strings.Contains(string(body), notice.Code) {
		t.Fatal("HTTP reply leaked the pair code")
	}
	log := ts.auditLog()
	if strings.Contains(log, notice.Code) {
		t.Fatal("audit log leaked the pair code")
	}
	if !strings.Contains(log, `"event":"pair_code_requested"`) {
		t.Fatal("audit missing pair_code_requested")
	}

	resp, body = ts.postPair(proofBody(notice.Code, ts.srv.Fingerprint(), "Phone", "console-dev"))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("redeem status = %d: %s", resp.StatusCode, body)
	}
	var out pairResponse
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Device.Permissions.Preset != "view" {
		t.Fatalf("redeemed preset = %q, want view", out.Device.Permissions.Preset)
	}
}

// TestConsolePairRateLimited checks that the per-IP request limiter also guards console pairing, so an
// unauthenticated peer cannot flood stdout or pending-pairs.json.
func TestConsolePairRateLimited(t *testing.T) {
	notices := make(chan ConsolePairNotice, 8)
	ts := startTestServerWith(t, nil, consolePairDeps(notices, "work"))
	for i := 0; i < maxApprovalRequestsPerIP; i++ {
		resp, _ := ts.startConsolePair(fmt.Sprintf("console-dev-%d", i))
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("console pair %d = %d, want 202", i+1, resp.StatusCode)
		}
	}
	if resp, _ := ts.startConsolePair("console-dev-over"); resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("console pair over the limit = %d, want 429", resp.StatusCode)
	}
	if got := len(notices); got != maxApprovalRequestsPerIP {
		t.Fatalf("ConsolePair calls = %d, want %d", got, maxApprovalRequestsPerIP)
	}
}

func TestApprovalRejectsBadInput(t *testing.T) {
	ts := startTestServerWith(t, nil, approvalDeps(newFakeApprover(), nil))
	if _, status := ts.startApproval("   ", "phone-6", seqNonce(0x00)); status != http.StatusForbidden {
		t.Fatalf("empty name = %d, want 403", status)
	}
	if _, status := ts.startApproval("Phone", "bad id!", seqNonce(0x00)); status != http.StatusForbidden {
		t.Fatalf("bad device id = %d, want 403", status)
	}
	resp, _ := ts.postJSON("/v1/pair/request", map[string]string{"device_name": "Phone", "device_id": "phone-7", "client_nonce": "zz"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad nonce = %d, want 400", resp.StatusCode)
	}
}

func TestApprovalPollUnknownAndTimeout(t *testing.T) {
	old := approvalPollWait
	approvalPollWait = 50 * time.Millisecond
	t.Cleanup(func() { approvalPollWait = old })

	approver := newFakeApprover()
	ts := startTestServerWith(t, nil, approvalDeps(approver, nil))
	if resp, body := ts.getPoll("nope"); resp.StatusCode != http.StatusNotFound || !strings.Contains(string(body), `"status":"unknown"`) {
		t.Fatalf("unknown poll = %d %s", resp.StatusCode, body)
	}
	reply, _ := ts.startApproval("Phone", "phone-8", seqNonce(0x00))
	recvApproval(t, approver)
	got := recvPoll(t, ts.pollAsync(reply.RequestID))
	if got.status != http.StatusOK || !strings.Contains(string(got.body), `"status":"pending"`) {
		t.Fatalf("timed-out poll = %d %s, want pending", got.status, got.body)
	}
}

func TestApprovalEndsOnServerClose(t *testing.T) {
	approver := newFakeApprover()
	ts := startTestServerWith(t, nil, approvalDeps(approver, nil))
	reply, _ := ts.startApproval("Phone", "phone-9", seqNonce(0x00))
	recvApproval(t, approver)
	poll := ts.pollAsync(reply.RequestID)
	time.Sleep(50 * time.Millisecond)
	if err := ts.srv.Close(); err != nil {
		t.Logf("Close: %v", err)
	}
	got := recvPoll(t, poll)
	if got.status != http.StatusOK || !strings.Contains(string(got.body), `"status":"expired"`) {
		t.Fatalf("poll across Close = %d %s, want expired", got.status, got.body)
	}
	recvClosed(t, approver, reply.RequestID)
}

// nilPtrApprover is an Approver held as a nil pointer: a typed nil in the interface.
type nilPtrApprover struct{}

func (*nilPtrApprover) PairRequested(PairApprovalRequest) {}
func (*nilPtrApprover) PairRequestClosed(string)          {}

// A typed-nil Approver is no approver: the request is refused as approval_unavailable, not admitted.
func TestApprovalTypedNilApproverUnavailable(t *testing.T) {
	var typed *nilPtrApprover
	if approverAvailable(typed) {
		t.Fatal("typed nil approver reported as available")
	}
	ts := startTestServerWith(t, nil, approvalDeps(typed, nil))
	resp, body := ts.postJSON("/v1/pair/request", map[string]string{
		"device_name":  "Phone",
		"device_id":    "phone-6",
		"client_nonce": hex.EncodeToString(seqNonce(0x00)),
	})
	if resp.StatusCode != http.StatusNotImplemented || !strings.Contains(string(body), "approval_unavailable") {
		t.Fatalf("typed-nil approver request = %d %s, want 501 approval_unavailable", resp.StatusCode, body)
	}
}
