package remoteserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

var approvalTestStart = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// testClock is a clock the test sets. It is safe to read from server goroutines.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// admitTestRequest puts a pending request straight into the approval state, so one test can hold several
// requests from distinct IPs without tripping the HTTP rate limit.
func admitTestRequest(t *testing.T, s *Server, id, deviceID, ip string, now time.Time) {
	t.Helper()
	if _, err := s.admitApproval(PairApprovalRequest{
		ID:         id,
		DeviceName: "Phone",
		DeviceID:   deviceID,
		IP:         ip,
		ExpiresAt:  now.Add(pairApprovalTTL),
	}, now); err != nil {
		t.Fatalf("admitApproval(%s): %v", id, err)
	}
}

// terminalAuditEvents counts the approved and expired audit lines written for the request tag.
func terminalAuditEvents(log, tag string) (approved, expired int) {
	for _, line := range strings.Split(log, "\n") {
		if !strings.Contains(line, tag) {
			continue
		}
		if strings.Contains(line, `"event":"pair_approved"`) {
			approved++
		}
		if strings.Contains(line, `"event":"pair_expired"`) {
			expired++
		}
	}
	return approved, expired
}

func TestMalformedRequestsBlockIP(t *testing.T) {
	ts := startTestServerWith(t, nil, approvalDeps(newFakeApprover(), nil))
	for i := 0; i < 3; i++ {
		if _, status := ts.startApproval("Phone", "bad id!", seqNonce(0x00)); status != http.StatusForbidden {
			t.Fatalf("malformed device id %d = %d, want 403", i+1, status)
		}
	}
	// Bad JSON counts too: two more refusals make five failures in the window.
	for i := 0; i < 2; i++ {
		resp, err := ts.cli.Post("https://"+ts.srv.Addr()+"/v1/pair/request", "application/json", strings.NewReader("{not json"))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("bad JSON %d = %d, want 400", i+1, resp.StatusCode)
		}
	}
	if _, status := ts.startApproval("Phone", "phone-ok", seqNonce(0x00)); status != http.StatusTooManyRequests {
		t.Fatalf("valid request from blocked IP = %d, want 429", status)
	}
	if !strings.Contains(ts.auditLog(), `"event":"pair_ip_blocked"`) {
		t.Fatal("audit missing pair_ip_blocked")
	}
}

func TestApprovalRateLimitPerIP(t *testing.T) {
	ts := startTestServerWith(t, nil, approvalDeps(newFakeApprover(), nil))
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("rate-dev-%d", i)
		reply, status := ts.startApproval("Phone", id, seqNonce(byte(i)))
		if status != http.StatusOK {
			t.Fatalf("request %d = %d, want 200", i+1, status)
		}
		// Deny so the pending slot is free; the rate limit is what is under test.
		if err := ts.srv.DecidePairRequest(reply.RequestID, false, Permissions{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, status := ts.startApproval("Phone", "rate-dev-6", seqNonce(0x06)); status != http.StatusTooManyRequests {
		t.Fatalf("sixth request from one IP = %d, want 429", status)
	}
}

func TestReplacingDeviceIsFlaggedAndReplaced(t *testing.T) {
	approver := newFakeApprover()
	ts := startTestServerWith(t, nil, approvalDeps(approver, nil))
	oldToken := ts.pair("Old phone", "phone-r")

	reply, status := ts.startApproval("New phone", "phone-r", seqNonce(0x00))
	if status != http.StatusOK {
		t.Fatalf("request status = %d", status)
	}
	if req := recvApproval(t, approver); req.ReplacesDevice != "Old phone" {
		t.Fatalf("ReplacesDevice = %q, want %q", req.ReplacesDevice, "Old phone")
	}
	work, err := PresetPermissions("work")
	if err != nil {
		t.Fatal(err)
	}
	poll := ts.pollAsync(reply.RequestID)
	if err := ts.srv.DecidePairRequest(reply.RequestID, true, work); err != nil {
		t.Fatal(err)
	}
	var out pollReply
	if err := json.Unmarshal(recvPoll(t, poll).body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Status != "approved" || !strings.HasPrefix(out.Token, "fbt_") {
		t.Fatalf("poll after approve = %+v", out)
	}
	if _, ok := ts.srv.devices.Verify(oldToken); ok {
		t.Fatal("old token still works after the device was replaced")
	}
	if _, ok := ts.srv.devices.Verify(out.Token); !ok {
		t.Fatal("new token does not verify")
	}
	if list := ts.srv.Devices(); len(list) != 1 || list[0].Name != "New phone" {
		t.Fatalf("devices = %+v, want one replaced device named New phone", list)
	}

	// A request with an unknown device ID replaces nothing.
	if _, status := ts.startApproval("Tablet", "tablet-r", seqNonce(0x01)); status != http.StatusOK {
		t.Fatalf("second request = %d", status)
	}
	if req := recvApproval(t, approver); req.ReplacesDevice != "" {
		t.Fatalf("ReplacesDevice for a new device = %q, want empty", req.ReplacesDevice)
	}
}

func TestAuditNeverHoldsRequestID(t *testing.T) {
	approver := newFakeApprover()
	ts := startTestServerWith(t, nil, approvalDeps(approver, nil))
	work, err := PresetPermissions("work")
	if err != nil {
		t.Fatal(err)
	}

	approved, status := ts.startApproval("Phone", "audit-a", seqNonce(0x00))
	if status != http.StatusOK {
		t.Fatalf("request status = %d", status)
	}
	poll := ts.pollAsync(approved.RequestID)
	if err := ts.srv.DecidePairRequest(approved.RequestID, true, work); err != nil {
		t.Fatal(err)
	}
	recvPoll(t, poll)

	denied, status := ts.startApproval("Phone", "audit-b", seqNonce(0x01))
	if status != http.StatusOK {
		t.Fatalf("second request status = %d", status)
	}
	recvApproval(t, approver)
	if err := ts.srv.DecidePairRequest(denied.RequestID, false, Permissions{}); err != nil {
		t.Fatal(err)
	}

	log := ts.auditLog()
	for _, id := range []string{approved.RequestID, denied.RequestID} {
		if strings.Contains(log, id) {
			t.Fatalf("audit log holds raw request id %s", id)
		}
		if !strings.Contains(log, reqTag(id)) {
			t.Fatalf("audit log lacks the redacted tag %s", reqTag(id))
		}
	}
	for _, event := range []string{"pair_request", "pair_approved", "pair_denied"} {
		if !strings.Contains(log, `"event":"`+event+`"`) {
			t.Fatalf("audit missing %s", event)
		}
	}
}

func TestDecideAtExpiryBoundary(t *testing.T) {
	clock := &testClock{now: approvalTestStart}
	ts := startTestServerWith(t, nil, approvalDeps(nil, clock.Now))
	s := ts.srv
	work, err := PresetPermissions("work")
	if err != nil {
		t.Fatal(err)
	}

	// One nanosecond before the deadline the request is still live and can be approved.
	admitTestRequest(t, s, "bnd-before-id", "bnd-before", "10.2.0.1", approvalTestStart)
	clock.Set(approvalTestStart.Add(pairApprovalTTL - time.Nanosecond))
	if err := s.DecidePairRequest("bnd-before-id", true, work); err != nil {
		t.Fatalf("decide before expiry: %v", err)
	}
	var before pollReply
	if err := json.Unmarshal(recvPoll(t, ts.pollAsync("bnd-before-id")).body, &before); err != nil {
		t.Fatal(err)
	}
	if before.Status != "approved" || !strings.HasPrefix(before.Token, "fbt_") {
		t.Fatalf("poll before expiry = %+v, want approved with token", before)
	}

	// At the deadline the request has expired: no decision, no token.
	admitTestRequest(t, s, "bnd-at-id", "bnd-at", "10.2.0.2", approvalTestStart)
	clock.Set(approvalTestStart.Add(pairApprovalTTL))
	if err := s.DecidePairRequest("bnd-at-id", true, work); !errors.Is(err, ErrApprovalNotPending) {
		t.Fatalf("decide at expiry = %v, want ErrApprovalNotPending", err)
	}
	var at pollReply
	if err := json.Unmarshal(recvPoll(t, ts.pollAsync("bnd-at-id")).body, &at); err != nil {
		t.Fatal(err)
	}
	if at.Status != "expired" || at.Token != "" {
		t.Fatalf("poll at expiry = %+v, want expired without token", at)
	}
	if list := s.Devices(); len(list) != 1 {
		t.Fatalf("devices = %d, want only the one approved before expiry", len(list))
	}
}

// TestDecideRacingExpiryNeverBoth races DecidePairRequest against the clock passing the deadline. Each round
// must end either approved (with a token and one pair_approved line) or expired (no token, one pair_expired
// line, decide refused), never both.
func TestDecideRacingExpiryNeverBoth(t *testing.T) {
	clock := &testClock{now: approvalTestStart}
	ts := startTestServerWith(t, nil, approvalDeps(nil, clock.Now))
	s := ts.srv
	work, err := PresetPermissions("work")
	if err != nil {
		t.Fatal(err)
	}

	const rounds = 40
	approvedRounds, expiredRounds := 0, 0
	for i := 0; i < rounds; i++ {
		id := fmt.Sprintf("race-req-%d", i)
		admitTestRequest(t, s, id, fmt.Sprintf("race-dev-%d", i), fmt.Sprintf("10.3.%d.1", i), approvalTestStart)
		clock.Set(approvalTestStart.Add(pairApprovalTTL - time.Millisecond))

		var decideErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			decideErr = s.DecidePairRequest(id, true, work)
		}()
		go func() {
			defer wg.Done()
			clock.Set(approvalTestStart.Add(pairApprovalTTL))
		}()
		wg.Wait()

		resp, body := ts.getPoll(id)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("round %d poll = %d %s", i, resp.StatusCode, body)
		}
		var out pollReply
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatal(err)
		}
		approved, expired := terminalAuditEvents(ts.auditLog(), reqTag(id))
		switch {
		case decideErr == nil:
			approvedRounds++
			if out.Status != "approved" || !strings.HasPrefix(out.Token, "fbt_") {
				t.Fatalf("round %d: decide allowed but poll = %+v", i, out)
			}
			if approved != 1 || expired != 0 {
				t.Fatalf("round %d: audit approved=%d expired=%d, want 1 and 0", i, approved, expired)
			}
		case errors.Is(decideErr, ErrApprovalNotPending):
			expiredRounds++
			if out.Status != "expired" || out.Token != "" {
				t.Fatalf("round %d: decide refused but poll = %+v", i, out)
			}
			if approved != 0 || expired != 1 {
				t.Fatalf("round %d: audit approved=%d expired=%d, want 0 and 1", i, approved, expired)
			}
		default:
			t.Fatalf("round %d: DecidePairRequest = %v", i, decideErr)
		}
	}
	t.Logf("rounds approved=%d expired=%d", approvedRounds, expiredRounds)
}
