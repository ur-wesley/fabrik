package remoteserver

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestControlIPCPendingAndDecide(t *testing.T) {
	approver := newFakeApprover()
	deps := approvalDeps(approver, nil)
	deps.HeadlessPairWithCode = true
	deps.EnableControlIPC = true
	ts := startTestServerWith(t, nil, deps)

	path := filepath.Join(ts.dir, controlFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read control.json: %v", err)
	}
	var cf controlFile
	if err := json.Unmarshal(raw, &cf); err != nil {
		t.Fatalf("parse control.json: %v", err)
	}
	if !strings.HasPrefix(cf.Addr, "127.0.0.1:") {
		t.Fatalf("control addr = %q, want loopback", cf.Addr)
	}
	if len(cf.Secret) != 64 {
		t.Fatalf("control secret length = %d, want 64", len(cf.Secret))
	}
	if _, err := hex.DecodeString(cf.Secret); err != nil {
		t.Fatalf("control secret is not hex: %v", err)
	}
	if cf.PID != os.Getpid() {
		t.Fatalf("control pid = %d, want %d", cf.PID, os.Getpid())
	}

	// Missing and wrong bearer secrets are refused.
	resp, err := http.Get("http://" + cf.Addr + "/control/pair/pending")
	if err != nil {
		t.Fatalf("GET control pending: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated pending status = %d, want 401", resp.StatusCode)
	}
	req, err := http.NewRequest(http.MethodGet, "http://"+cf.Addr+"/control/pair/pending", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+strings.Repeat("00", 32))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET control pending with wrong secret: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong-secret pending status = %d, want 401", resp.StatusCode)
	}

	// Open a headless pair request so there is something to approve.
	resp, body := ts.postJSON("/v1/pair/request", map[string]string{
		"device_name":  "Pixel 9",
		"device_id":    testDeviceID,
		"client_nonce": hex.EncodeToString(bytes.Repeat([]byte{7}, 32)),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pair request status %d: %s", resp.StatusCode, body)
	}
	pairReq := recvApproval(t, approver)

	ctx := context.Background()
	pending, err := ListPendingViaControl(ctx, ts.dir)
	if err != nil {
		t.Fatalf("ListPendingViaControl: %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending via control = %+v, want 1", pending)
	}
	p := pending[0]
	if p.ID != pairReq.ID || p.DeviceName != "Pixel 9" || p.DeviceID != testDeviceID ||
		p.Code != pairReq.Code || p.IP == "" || p.ExpiresAt.IsZero() {
		t.Fatalf("pending entry = %+v, want %+v", p, pairReq)
	}

	dec, err := DecideViaControl(ctx, ts.dir, pairReq.Code, true, "full")
	if err != nil {
		t.Fatalf("DecideViaControl: %v", err)
	}
	if dec.ID != pairReq.ID || dec.DeviceName != "Pixel 9" || dec.Code != pairReq.Code ||
		!dec.Allow || dec.Preset != "full" {
		t.Fatalf("decision = %+v", dec)
	}
	resp, body = ts.getPoll(pairReq.ID)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"status":"approved"`) {
		t.Fatalf("poll status %d: %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"preset":"full"`) {
		t.Fatalf("approved device does not have full preset: %s", body)
	}
	pending, err = ListPendingViaControl(ctx, ts.dir)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after decide = %+v, %v", pending, err)
	}

	// Close removes control.json and stops the control listener.
	if err := ts.srv.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("control.json still exists after Close: %v", err)
	}
	if _, err := ListPendingViaControl(ctx, ts.dir); err == nil {
		t.Fatal("ListPendingViaControl succeeded after Close")
	}
}

func TestControlDecideByIDAndDeny(t *testing.T) {
	approver := newFakeApprover()
	deps := approvalDeps(approver, nil)
	deps.EnableControlIPC = true
	ts := startTestServerWith(t, nil, deps)

	resp, body := ts.postJSON("/v1/pair/request", map[string]string{
		"device_name":  "Laptop",
		"device_id":    "dev-deny",
		"client_nonce": hex.EncodeToString(bytes.Repeat([]byte{9}, 32)),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pair request status %d: %s", resp.StatusCode, body)
	}
	pairReq := recvApproval(t, approver)

	ctx := context.Background()
	if _, err := DecideViaControl(ctx, ts.dir, pairReq.ID, false, ""); err != nil {
		t.Fatalf("DecideViaControl deny: %v", err)
	}
	dec, err := DecideViaControl(ctx, ts.dir, pairReq.ID, true, "bogus")
	if err == nil {
		t.Fatal("invalid preset was accepted")
	}
	if dec.ID != "" {
		t.Fatalf("decision on failed call = %+v", dec)
	}
	// The denied request poll answers denied and created no device.
	resp, body = ts.getPoll(pairReq.ID)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"status":"denied"`) {
		t.Fatalf("poll denied status %d: %s", resp.StatusCode, body)
	}
	if len(ts.srv.Devices()) != 0 {
		t.Fatalf("devices = %+v, want none", ts.srv.Devices())
	}
}

func TestControlDecideUnknownID(t *testing.T) {
	approver := newFakeApprover()
	deps := approvalDeps(approver, nil)
	deps.EnableControlIPC = true
	ts := startTestServerWith(t, nil, deps)

	_, err := DecideViaControl(context.Background(), ts.dir, "does-not-exist", true, "work")
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("unknown id err = %v, want 404", err)
	}
}

func TestControlIPCDisabledWritesNoFile(t *testing.T) {
	ts := startTestServer(t, nil)
	if _, err := os.Stat(filepath.Join(ts.dir, controlFileName)); !os.IsNotExist(err) {
		t.Fatalf("control.json exists with EnableControlIPC off: %v", err)
	}
}

func TestRemoveControlFileOnlyOwnSecret(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, controlFileName)
	own := strings.Repeat("aa", 32)
	other := strings.Repeat("bb", 32)
	raw, err := json.Marshal(controlFile{Addr: "127.0.0.1:1234", Secret: own, PID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	removeControlFile(path, other)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("removeControlFile removed file with another server's secret: %v", err)
	}
	removeControlFile(path, own)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("removeControlFile did not remove own file: %v", err)
	}
}

func TestControlMethodAndMalformedRequests(t *testing.T) {
	approver := newFakeApprover()
	deps := approvalDeps(approver, nil)
	deps.EnableControlIPC = true
	ts := startTestServerWith(t, nil, deps)
	raw, err := os.ReadFile(filepath.Join(ts.dir, controlFileName))
	if err != nil {
		t.Fatal(err)
	}
	var cf controlFile
	if err := json.Unmarshal(raw, &cf); err != nil {
		t.Fatal(err)
	}
	auth := func(req *http.Request) *http.Request {
		req.Header.Set("Authorization", "Bearer "+cf.Secret)
		return req
	}
	do := func(req *http.Request) (*http.Response, string) {
		t.Helper()
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("control request: %v", err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		return resp, string(out)
	}
	// Wrong method on pending -> 405.
	req, _ := http.NewRequest(http.MethodPost, "http://"+cf.Addr+"/control/pair/pending", nil)
	resp, _ := do(auth(req))
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST pending status = %d, want 405", resp.StatusCode)
	}
	// Malformed decide body -> 400.
	req, _ = http.NewRequest(http.MethodPost, "http://"+cf.Addr+"/control/pair/decide", strings.NewReader("{"))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = do(auth(req))
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed decide status = %d, want 400", resp.StatusCode)
	}
	// Decide with no pending request and no id -> 404.
	_, err = DecideViaControl(context.Background(), ts.dir, "", true, "work")
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("empty decide err = %v, want 404", err)
	}
}

// TestCloseWithSilentConnection: a client may open a connection and never send a request, which net/http counts as
// busy for as long as the graceful shutdown may take. Close cuts it off, and that is a clean close.
func TestCloseWithSilentConnection(t *testing.T) {
	deps := approvalDeps(newFakeApprover(), nil)
	deps.EnableControlIPC = true
	ts := startTestServerWith(t, nil, deps)
	control, err := readControlFile(ts.dir)
	if err != nil {
		t.Fatal(err)
	}
	silent, err := net.Dial("tcp", control.Addr)
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	// A served request proves the server has accepted the silent connection before it.
	if _, err := ListPendingViaControl(context.Background(), ts.dir); err != nil {
		t.Fatal(err)
	}

	if err := ts.srv.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
