package t3engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type capturedRequest struct {
	Raw     map[string]json.RawMessage
	Tag     string
	ID      string
	Method  string
	Payload json.RawMessage
	Headers []json.RawMessage
	Header  http.Header
}

type fakeRPCServer struct {
	t      *testing.T
	token  string
	server *httptest.Server

	mu         sync.Mutex
	requests   []capturedRequest
	interrupts []string
	acks       []string
	pongs      int
}

func newFakeRPCServer(t *testing.T, token string) *fakeRPCServer {
	t.Helper()
	s := &fakeRPCServer{t: t, token: token}
	s.server = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.server.Close)
	return s
}

func (s *fakeRPCServer) wsURL() string {
	return "ws" + strings.TrimPrefix(s.server.URL, "http") + "/ws?orchestrationProtocol=2"
}

func (s *fakeRPCServer) handle(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/ws" || r.URL.Query().Get("orchestrationProtocol") != "2" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if s.token != "" && r.Header.Get("Authorization") != "Bearer "+s.token {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)

	var writeMu sync.Mutex
	write := func(value any) error {
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.Write(ctx, websocket.MessageText, data)
	}

	for {
		_, data, err := conn.Read(context.Background())
		if err != nil {
			return
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			continue
		}
		switch rawString(raw["_tag"]) {
		case "Request":
			req := capturedRequest{
				Raw:     raw,
				Tag:     rawString(raw["_tag"]),
				ID:      rawString(raw["id"]),
				Method:  rawString(raw["tag"]),
				Payload: raw["payload"],
			}
			_ = json.Unmarshal(raw["headers"], &req.Headers)
			s.mu.Lock()
			s.requests = append(s.requests, req)
			s.mu.Unlock()
			go s.respond(conn, write, req)
		case "Interrupt":
			id := rawString(raw["requestId"])
			s.mu.Lock()
			s.interrupts = append(s.interrupts, id)
			s.mu.Unlock()
		case "Ack":
			id := rawString(raw["requestId"])
			s.mu.Lock()
			s.acks = append(s.acks, id)
			s.mu.Unlock()
		case "Pong":
			s.mu.Lock()
			s.pongs++
			s.mu.Unlock()
		}
	}
}

func (s *fakeRPCServer) respond(conn *websocket.Conn, write func(any) error, req capturedRequest) {
	send := func(value any) {
		_ = write(value)
	}
	chunk := func(values ...any) {
		send(map[string]any{
			"_tag":      "Chunk",
			"requestId": req.ID,
			"values":    values,
		})
	}
	exitSuccess := func(value any) {
		send(map[string]any{
			"_tag":      "Exit",
			"requestId": req.ID,
			"exit": map[string]any{
				"_tag":  "Success",
				"value": value,
			},
		})
	}
	exitFailure := func(message string) {
		send(map[string]any{
			"_tag":      "Exit",
			"requestId": req.ID,
			"exit": map[string]any{
				"_tag": "Failure",
				"cause": []any{
					map[string]any{
						"_tag":  "Fail",
						"error": map[string]any{"message": message, "code": "bad"},
					},
				},
			},
		})
	}

	switch req.Method {
	case "test.echo":
		var payload struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(req.Payload, &payload)
		exitSuccess(map[string]any{"echo": payload.Message, "server": "fake"})
	case "test.nil-payload":
		exitSuccess(map[string]any{"ok": true})
	case "test.fail":
		exitFailure("boom")
	case "test.die":
		send(map[string]any{
			"_tag":      "Exit",
			"requestId": req.ID,
			"exit": map[string]any{
				"_tag": "Failure",
				"cause": []any{
					map[string]any{"_tag": "Die", "defect": "Expected object | array"},
				},
			},
		})
	case "test.stream":
		for i := 1; i <= 3; i++ {
			chunk(map[string]any{"n": i})
		}
		exitSuccess(map[string]any{"done": true})
	case "test.stream-fail":
		chunk(map[string]any{"n": 1})
		exitFailure("stream exploded")
	case "test.slow-stream":
		chunk(map[string]any{"n": 1})
	case "test.large":
		exitSuccess(map[string]any{"blob": strings.Repeat("x", 128<<10)})
	case "test.ping":
		send(map[string]any{"_tag": "Ping"})
		send(map[string]any{"_tag": "MysteryControl", "value": 1})
		deadline := time.Now().Add(3 * time.Second)
		for {
			s.mu.Lock()
			pongs := s.pongs
			s.mu.Unlock()
			if pongs > 0 {
				break
			}
			if time.Now().After(deadline) {
				exitFailure("timed out waiting for pong")
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		exitSuccess(map[string]any{"pong": true})
	case "test.drop":
		_ = conn.CloseNow()
	case "test.hang":
		// Wait for the client to cancel (Interrupt) and then exit the handler.
	}
}

func (s *fakeRPCServer) capturedRequests() []capturedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]capturedRequest(nil), s.requests...)
}

func (s *fakeRPCServer) interruptIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.interrupts...)
}

func (s *fakeRPCServer) ackIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.acks...)
}

func (s *fakeRPCServer) pongCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pongs
}

func rawString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}

func waitFor(t *testing.T, timeout time.Duration, condition func() bool, description string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if condition() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRPCClientNotConnected(t *testing.T) {
	client := NewRPCClient()
	if client.IsConnected() {
		t.Fatal("new client should not be connected")
	}
	if err := client.Call(context.Background(), MethodServerProbe, nil, nil); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("Call error = %v, want ErrNotConnected", err)
	}
	if err := client.Subscribe(context.Background(), MethodOrchestrationSubscribeShell, nil, nil); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("Subscribe error = %v, want ErrNotConnected", err)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("Close on disconnected client = %v", err)
	}
}

func TestRPCClientConnectRejectsBadToken(t *testing.T) {
	srv := newFakeRPCServer(t, "secret-token")
	client := NewRPCClient()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := client.Connect(ctx, srv.wsURL(), "wrong-token")
	if err == nil {
		t.Fatal("Connect with wrong token succeeded, want error")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Fatalf("Connect error = %v, want HTTP 401 detail", err)
	}
	if client.IsConnected() {
		t.Fatal("client should not be connected after failed dial")
	}
}

func TestRPCClientUnaryCallAndWireFormat(t *testing.T) {
	srv := newFakeRPCServer(t, "secret-token")
	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx, srv.wsURL(), "secret-token"); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if !client.IsConnected() {
		t.Fatal("client should be connected")
	}

	var out struct {
		Echo   string `json:"echo"`
		Server string `json:"server"`
	}
	if err := client.Call(ctx, "test.echo", map[string]any{"message": "hello"}, &out); err != nil {
		t.Fatalf("Call: %v", err)
	}
	if out.Echo != "hello" || out.Server != "fake" {
		t.Fatalf("Call decoded %+v, want echo=hello server=fake", out)
	}

	if err := client.Call(ctx, "test.nil-payload", nil, nil); err != nil {
		t.Fatalf("Call nil payload: %v", err)
	}

	reqs := srv.capturedRequests()
	if len(reqs) != 2 {
		t.Fatalf("captured %d requests, want 2", len(reqs))
	}
	first := reqs[0]
	if first.Tag != "Request" || first.Method != "test.echo" || first.ID == "" {
		t.Fatalf("unexpected first request: %+v", first)
	}
	if rawString(first.Raw["_tag"]) != "Request" || rawString(first.Raw["tag"]) != "test.echo" {
		t.Fatalf("unexpected first raw frame: %s", string(first.Raw["_tag"]))
	}
	if !strings.HasPrefix(string(first.Raw["id"]), `"`) {
		t.Fatalf("request id must be a JSON string, got %s", string(first.Raw["id"]))
	}
	if got := strings.TrimSpace(string(first.Raw["headers"])); got != "[]" {
		t.Fatalf("headers = %s, want []", got)
	}
	if first.Headers == nil || len(first.Headers) != 0 {
		t.Fatalf("decoded headers = %#v, want empty array", first.Headers)
	}
	if !strings.HasPrefix(strings.TrimSpace(string(first.Payload)), "{") {
		t.Fatalf("first payload = %s, want JSON object", string(first.Payload))
	}
	second := reqs[1]
	if got := strings.TrimSpace(string(second.Payload)); got != "{}" {
		t.Fatalf("nil payload encoded as %s, want {}", got)
	}
	firstID, err1 := strconv.ParseUint(first.ID, 10, 64)
	secondID, err2 := strconv.ParseUint(second.ID, 10, 64)
	if err1 != nil || err2 != nil || secondID <= firstID {
		t.Fatalf("request ids %q then %q are not monotonic strings", first.ID, second.ID)
	}

	if err := client.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if client.IsConnected() {
		t.Fatal("client should be disconnected after Close")
	}
}

func TestRPCClientFailureErrors(t *testing.T) {
	srv := newFakeRPCServer(t, "tok")
	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx, srv.wsURL(), "tok"); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	err := client.Call(ctx, "test.fail", map[string]any{}, nil)
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) {
		t.Fatalf("error = %v, want *RPCError", err)
	}
	if rpcErr.Method != "test.fail" || !strings.Contains(rpcErr.Message, "boom") || len(rpcErr.Cause) == 0 {
		t.Fatalf("unexpected RPCError: %+v", rpcErr)
	}
	if !strings.Contains(err.Error(), "test.fail") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error string = %q, want method and message", err.Error())
	}

	err = client.Call(ctx, "test.die", map[string]any{}, nil)
	if err == nil || !strings.Contains(err.Error(), "Expected object | array") {
		t.Fatalf("die error = %v, want defect message", err)
	}
}

func TestRPCClientConcurrentCalls(t *testing.T) {
	srv := newFakeRPCServer(t, "tok")
	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx, srv.wsURL(), "tok"); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	const workers = 10
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			msg := "message-" + strconv.Itoa(n)
			var out struct {
				Echo string `json:"echo"`
			}
			if err := client.Call(ctx, "test.echo", map[string]any{"message": msg}, &out); err != nil {
				errs <- err
				return
			}
			if out.Echo != msg {
				errs <- errors.New("echo mismatch: got " + out.Echo + " want " + msg)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent call: %v", err)
	}
	reqs := srv.capturedRequests()
	if len(reqs) != workers {
		t.Fatalf("captured %d requests, want %d", len(reqs), workers)
	}
	seen := make(map[string]bool, workers)
	for _, req := range reqs {
		if seen[req.ID] {
			t.Fatalf("duplicate request id %q", req.ID)
		}
		seen[req.ID] = true
	}
}

func TestRPCClientSubscribeStreamAndAck(t *testing.T) {
	srv := newFakeRPCServer(t, "tok")
	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx, srv.wsURL(), "tok"); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	var mu sync.Mutex
	var got []int
	err := client.Subscribe(ctx, "test.stream", map[string]any{}, func(raw json.RawMessage) error {
		var item struct {
			N int `json:"n"`
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			return err
		}
		mu.Lock()
		got = append(got, item.N)
		mu.Unlock()
		return nil
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("items = %v, want [1 2 3]", got)
	}
	reqs := srv.capturedRequests()
	if len(reqs) != 1 || reqs[0].Method != "test.stream" {
		t.Fatalf("unexpected requests: %+v", reqs)
	}
	waitFor(t, 2*time.Second, func() bool {
		acks := srv.ackIDs()
		return len(acks) >= 1 && acks[0] == reqs[0].ID
	}, "ack for streamed chunk")
}

func TestRPCClientSubscribeCancelSendsInterrupt(t *testing.T) {
	srv := newFakeRPCServer(t, "tok")
	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx, srv.wsURL(), "tok"); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	subCtx, subCancel := context.WithCancel(context.Background())
	gotItem := make(chan struct{})
	releaseItem := make(chan struct{})
	var closeOnce sync.Once
	closeGot := func() { closeOnce.Do(func() { close(gotItem) }) }

	done := make(chan error, 1)
	go func() {
		done <- client.Subscribe(subCtx, "test.slow-stream", map[string]any{}, func(json.RawMessage) error {
			closeGot()
			<-releaseItem
			return nil
		})
	}()
	select {
	case <-gotItem:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for first stream item")
	}
	subCancel()
	close(releaseItem)
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Subscribe error = %v, want context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Subscribe did not return after cancel")
	}
	reqs := srv.capturedRequests()
	if len(reqs) != 1 {
		t.Fatalf("captured %d requests, want 1", len(reqs))
	}
	waitFor(t, 2*time.Second, func() bool {
		for _, id := range srv.interruptIDs() {
			if id == reqs[0].ID {
				return true
			}
		}
		return false
	}, "interrupt frame for cancelled subscription")
}

func TestRPCClientSubscribeCallbackErrorSendsInterrupt(t *testing.T) {
	srv := newFakeRPCServer(t, "tok")
	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx, srv.wsURL(), "tok"); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	sentinel := errors.New("stop streaming")
	err := client.Subscribe(ctx, "test.stream", map[string]any{}, func(json.RawMessage) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("Subscribe error = %v, want sentinel", err)
	}
	reqs := srv.capturedRequests()
	if len(reqs) != 1 {
		t.Fatalf("captured %d requests, want 1", len(reqs))
	}
	waitFor(t, 2*time.Second, func() bool {
		for _, id := range srv.interruptIDs() {
			if id == reqs[0].ID {
				return true
			}
		}
		return false
	}, "interrupt frame after callback error")
}

func TestRPCClientSubscribeExitFailure(t *testing.T) {
	srv := newFakeRPCServer(t, "tok")
	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx, srv.wsURL(), "tok"); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	items := 0
	err := client.Subscribe(ctx, "test.stream-fail", map[string]any{}, func(json.RawMessage) error {
		items++
		return nil
	})
	if items != 1 {
		t.Fatalf("items = %d, want 1", items)
	}
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) || !strings.Contains(err.Error(), "stream exploded") {
		t.Fatalf("Subscribe error = %v, want RPCError with stream exploded", err)
	}
}

func TestRPCClientPingPongAndUnknownControlIgnored(t *testing.T) {
	srv := newFakeRPCServer(t, "tok")
	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx, srv.wsURL(), "tok"); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	var out struct {
		Pong bool `json:"pong"`
	}
	if err := client.Call(ctx, "test.ping", map[string]any{}, &out); err != nil {
		t.Fatalf("Call ping: %v", err)
	}
	if !out.Pong {
		t.Fatalf("response = %+v, want pong true", out)
	}
	if srv.pongCount() == 0 {
		t.Fatal("server did not receive Pong frame")
	}
}

func TestRPCClientLargeFrame(t *testing.T) {
	srv := newFakeRPCServer(t, "tok")
	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx, srv.wsURL(), "tok"); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	var out struct {
		Blob string `json:"blob"`
	}
	if err := client.Call(ctx, "test.large", map[string]any{}, &out); err != nil {
		t.Fatalf("Call large: %v", err)
	}
	if len(out.Blob) != 128<<10 {
		t.Fatalf("blob length = %d, want %d", len(out.Blob), 128<<10)
	}
}

func TestRPCClientConnectionDropFailsCall(t *testing.T) {
	srv := newFakeRPCServer(t, "tok")
	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx, srv.wsURL(), "tok"); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	err := client.Call(ctx, "test.drop", map[string]any{}, nil)
	if err == nil {
		t.Fatal("Call succeeded after server dropped connection")
	}
	if !errors.Is(err, ErrConnectionLost) {
		t.Fatalf("Call error = %v, want ErrConnectionLost", err)
	}
	waitFor(t, 2*time.Second, func() bool { return !client.IsConnected() }, "client disconnected")
	if err := client.Call(ctx, "test.echo", map[string]any{}, nil); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("Call after drop = %v, want ErrNotConnected", err)
	}
}

func TestRPCClientCallCancelSendsInterrupt(t *testing.T) {
	srv := newFakeRPCServer(t, "tok")
	client := NewRPCClient()
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx, srv.wsURL(), "tok"); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	callCtx, callCancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- client.Call(callCtx, "test.hang", map[string]any{}, nil)
	}()
	waitFor(t, 2*time.Second, func() bool { return len(srv.capturedRequests()) == 1 }, "hang request")
	callCancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Call error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Call did not return after cancel")
	}
	reqID := srv.capturedRequests()[0].ID
	waitFor(t, 2*time.Second, func() bool {
		for _, id := range srv.interruptIDs() {
			if id == reqID {
				return true
			}
		}
		return false
	}, "interrupt frame for cancelled call")
}
