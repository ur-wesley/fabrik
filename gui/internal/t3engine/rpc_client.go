package t3engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// ErrNotConnected is returned when an RPC is attempted without a live socket.
var ErrNotConnected = errors.New("t3 rpc client is not connected")

// ErrConnectionLost is returned to calls in flight when the WebSocket closes.
var ErrConnectionLost = errors.New("t3 rpc connection lost")

const (
	rpcReadLimit        = 64 << 20
	rpcCallQueueSize    = 64
	rpcWriteTimeout     = 10 * time.Second
	rpcCloseGracePeriod = 2 * time.Second
	rpcInterruptTimeout = 2 * time.Second
)

// RPCClient is a WebSocket Effect RPC client for the t3code orchestration
// protocol (JSON serialization). One shared read loop multiplexes Chunk/Exit
// frames to concurrent unary calls and streaming subscriptions.
type RPCClient struct {
	mu      sync.Mutex
	conn    *websocket.Conn
	pending map[string]*pendingCall
	seq     atomic.Uint64
	writeMu sync.Mutex
}

// NewRPCClient returns a disconnected client.
func NewRPCClient() *RPCClient {
	return &RPCClient{}
}

type rpcEvent struct {
	chunk *wireChunk
	exit  *wireExit
}

type pendingCall struct {
	events   chan rpcEvent
	failCh   chan error
	done     chan struct{}
	doneOnce sync.Once
}

func newPendingCall() *pendingCall {
	return &pendingCall{
		events: make(chan rpcEvent, rpcCallQueueSize),
		failCh: make(chan error, 1),
		done:   make(chan struct{}),
	}
}

func (p *pendingCall) fail(err error) {
	if err == nil {
		err = ErrConnectionLost
	}
	select {
	case p.failCh <- err:
	default:
	}
}

func (p *pendingCall) closeDone() {
	p.doneOnce.Do(func() {
		close(p.done)
	})
}

type wireRequest struct {
	Tag     string          `json:"_tag"`
	ID      string          `json:"id"`
	Method  string          `json:"tag"`
	Payload json.RawMessage `json:"payload"`
	Headers []any           `json:"headers"`
}

type wireChunk struct {
	Values []json.RawMessage `json:"values"`
}

type wireExit struct {
	Tag   string          `json:"_tag"`
	Value json.RawMessage `json:"value"`
	Cause json.RawMessage `json:"cause"`
}

type wireFrame struct {
	Tag       string            `json:"_tag"`
	RequestID string            `json:"requestId"`
	Values    []json.RawMessage `json:"values"`
	Exit      *wireExit         `json:"exit"`
}

// RPCError is returned when t3 responds with an Exit Failure frame.
type RPCError struct {
	Method  string
	Message string
	Cause   json.RawMessage
}

func (e *RPCError) Error() string {
	if e.Method != "" {
		return fmt.Sprintf("t3 rpc %s failed: %s", e.Method, e.Message)
	}
	return "t3 rpc failed: " + e.Message
}

// Connect dials the t3 WebSocket RPC endpoint with a bearer token.
func (c *RPCClient) Connect(ctx context.Context, wsURL, bearerToken string) error {
	if err := c.Close(); err != nil {
		return err
	}
	opts := &websocket.DialOptions{
		HTTPHeader: make(http.Header),
	}
	if token := strings.TrimSpace(bearerToken); token != "" {
		opts.HTTPHeader.Set("Authorization", "Bearer "+token)
	}
	conn, resp, err := websocket.Dial(ctx, wsURL, opts)
	if err != nil {
		if resp != nil {
			_ = resp.Body.Close()
			return fmt.Errorf("connect t3 rpc %s: HTTP %d: %w", wsURL, resp.StatusCode, err)
		}
		return fmt.Errorf("connect t3 rpc %s: %w", wsURL, err)
	}
	conn.SetReadLimit(rpcReadLimit)

	c.mu.Lock()
	c.conn = conn
	c.pending = make(map[string]*pendingCall)
	c.mu.Unlock()

	go c.readLoop(conn)
	return nil
}

// Close closes the WebSocket connection and fails any in-flight calls.
func (c *RPCClient) Close() error {
	c.mu.Lock()
	conn := c.conn
	c.conn = nil
	c.mu.Unlock()
	if conn == nil {
		return nil
	}
	c.failConn(conn, fmt.Errorf("%w: client closed", ErrConnectionLost))

	done := make(chan error, 1)
	go func() {
		done <- conn.Close(websocket.StatusNormalClosure, "fabrik rpc closing")
	}()
	select {
	case err := <-done:
		if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil
		}
		// The peer may already be gone; the socket is closed either way.
		return nil
	case <-time.After(rpcCloseGracePeriod):
		_ = conn.CloseNow()
		return nil
	}
}

// IsConnected reports whether the client currently has an open WebSocket.
func (c *RPCClient) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil
}

// Call performs a unary RPC and decodes the Success exit value into out when
// out is non-nil.
func (c *RPCClient) Call(ctx context.Context, method string, payload any, out any) error {
	call, id, err := c.beginCall(ctx, method, payload)
	if err != nil {
		return err
	}
	defer c.endCall(id, call)

	for {
		select {
		case <-ctx.Done():
			c.sendInterrupt(id)
			return ctx.Err()
		case err := <-call.failCh:
			return err
		case ev := <-call.events:
			if ev.exit != nil {
				return decodeExit(method, ev.exit, out)
			}
			if ev.chunk != nil {
				// Unary methods normally return a single Exit, but ack chunks
				// if a streaming method was invoked through Call.
				c.sendAck(id)
			}
		}
	}
}

// Subscribe invokes a streaming RPC method and calls onItem for every item in
// each Chunk frame until ctx is cancelled, the stream exits, or the connection
// drops. Cancelling ctx (or returning an error from onItem) sends an Interrupt
// frame to the server.
func (c *RPCClient) Subscribe(ctx context.Context, method string, payload any, onItem func(raw json.RawMessage) error) error {
	call, id, err := c.beginCall(ctx, method, payload)
	if err != nil {
		return err
	}
	defer c.endCall(id, call)

	for {
		select {
		case <-ctx.Done():
			c.sendInterrupt(id)
			return ctx.Err()
		case err := <-call.failCh:
			return err
		case ev := <-call.events:
			if ev.exit != nil {
				return decodeExit(method, ev.exit, nil)
			}
			if ev.chunk != nil {
				for _, item := range ev.chunk.Values {
					if onItem != nil {
						if err := onItem(item); err != nil {
							c.sendInterrupt(id)
							return err
						}
					}
					if err := ctx.Err(); err != nil {
						c.sendInterrupt(id)
						return err
					}
				}
				c.sendAck(id)
			}
		}
	}
}

func (c *RPCClient) beginCall(ctx context.Context, method string, payload any) (*pendingCall, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	rawPayload, err := marshalPayload(payload)
	if err != nil {
		return nil, "", fmt.Errorf("encode t3 rpc %s payload: %w", method, err)
	}

	c.mu.Lock()
	if c.conn == nil {
		c.mu.Unlock()
		return nil, "", ErrNotConnected
	}
	if c.pending == nil {
		c.pending = make(map[string]*pendingCall)
	}
	id := strconv.FormatUint(c.seq.Add(1), 10)
	call := newPendingCall()
	c.pending[id] = call
	c.mu.Unlock()

	frame := wireRequest{
		Tag:     "Request",
		ID:      id,
		Method:  method,
		Payload: rawPayload,
		Headers: []any{},
	}
	if err := c.writeJSON(ctx, frame); err != nil {
		c.endCall(id, call)
		return nil, "", fmt.Errorf("send t3 rpc %s: %w", method, err)
	}
	return call, id, nil
}

func (c *RPCClient) endCall(id string, call *pendingCall) {
	call.closeDone()
	c.mu.Lock()
	if c.pending[id] == call {
		delete(c.pending, id)
	}
	c.mu.Unlock()
}

func marshalPayload(payload any) (json.RawMessage, error) {
	if payload == nil {
		return json.RawMessage(`{}`), nil
	}
	if raw, ok := payload.(json.RawMessage); ok {
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" || trimmed == "null" {
			return json.RawMessage(`{}`), nil
		}
		return append(json.RawMessage(nil), raw...), nil
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(data)) == "null" {
		return json.RawMessage(`{}`), nil
	}
	return json.RawMessage(data), nil
}

func (c *RPCClient) writeJSON(ctx context.Context, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.writeBytes(ctx, data)
}

func (c *RPCClient) writeBytes(ctx context.Context, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return ErrNotConnected
	}
	writeCtx, cancel := withMaxTimeout(ctx, rpcWriteTimeout)
	defer cancel()
	c.writeMu.Lock()
	err := conn.Write(writeCtx, websocket.MessageText, data)
	c.writeMu.Unlock()
	if err != nil {
		c.failConn(conn, fmt.Errorf("%w: %w", ErrConnectionLost, err))
		return err
	}
	return nil
}

func (c *RPCClient) sendInterrupt(requestID string) {
	ctx, cancel := context.WithTimeout(context.Background(), rpcInterruptTimeout)
	defer cancel()
	_ = c.writeJSON(ctx, map[string]string{
		"_tag":      "Interrupt",
		"requestId": requestID,
	})
}

func (c *RPCClient) sendAck(requestID string) {
	ctx, cancel := context.WithTimeout(context.Background(), rpcInterruptTimeout)
	defer cancel()
	_ = c.writeJSON(ctx, map[string]string{
		"_tag":      "Ack",
		"requestId": requestID,
	})
}

func (c *RPCClient) readLoop(conn *websocket.Conn) {
	for {
		_, data, err := conn.Read(context.Background())
		if err != nil {
			c.failConn(conn, fmt.Errorf("%w: %w", ErrConnectionLost, err))
			return
		}
		c.handleFrame(data)
	}
}

func (c *RPCClient) handleFrame(data []byte) {
	var frame wireFrame
	if err := json.Unmarshal(data, &frame); err != nil {
		return
	}
	switch frame.Tag {
	case "Ping":
		ctx, cancel := context.WithTimeout(context.Background(), rpcInterruptTimeout)
		_ = c.writeJSON(ctx, map[string]string{"_tag": "Pong"})
		cancel()
	case "Chunk":
		if frame.RequestID == "" {
			return
		}
		c.deliver(frame.RequestID, rpcEvent{chunk: &wireChunk{Values: frame.Values}})
	case "Exit":
		if frame.RequestID == "" || frame.Exit == nil {
			return
		}
		c.deliver(frame.RequestID, rpcEvent{exit: frame.Exit})
	default:
		// Pong, Ack, Interrupt, Eof, Defect, ClientProtocolError, server
		// reverse requests, and future control tags are ignored.
	}
}

func (c *RPCClient) deliver(requestID string, ev rpcEvent) {
	c.mu.Lock()
	call := c.pending[requestID]
	c.mu.Unlock()
	if call == nil {
		return
	}
	select {
	case call.events <- ev:
	case <-call.done:
	}
}

func (c *RPCClient) failConn(conn *websocket.Conn, err error) {
	c.mu.Lock()
	if c.conn != conn {
		c.mu.Unlock()
		return
	}
	c.conn = nil
	pending := c.pending
	c.pending = nil
	c.mu.Unlock()
	for _, call := range pending {
		call.fail(err)
	}
}

func decodeExit(method string, exit *wireExit, out any) error {
	switch exit.Tag {
	case "Success":
		if out == nil {
			return nil
		}
		trimmed := strings.TrimSpace(string(exit.Value))
		if trimmed == "" || trimmed == "null" {
			return nil
		}
		if err := json.Unmarshal(exit.Value, out); err != nil {
			return fmt.Errorf("decode t3 rpc %s result: %w", method, err)
		}
		return nil
	case "Failure":
		return &RPCError{
			Method:  method,
			Message: failureMessage(exit.Cause),
			Cause:   exit.Cause,
		}
	default:
		return fmt.Errorf("t3 rpc %s: unexpected exit tag %q", method, exit.Tag)
	}
}

func failureMessage(cause json.RawMessage) string {
	if len(cause) == 0 {
		return "unknown failure"
	}
	var decoded any
	if err := json.Unmarshal(cause, &decoded); err == nil {
		if msg := findFailureMessage(decoded); msg != "" {
			return msg
		}
	}
	raw := strings.TrimSpace(string(cause))
	if raw == "" {
		return "unknown failure"
	}
	if len(raw) > 300 {
		return raw[:300] + "..."
	}
	return raw
}

func findFailureMessage(value any) string {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if msg := findFailureMessage(item); msg != "" {
				return msg
			}
		}
	case map[string]any:
		for _, key := range []string{"message", "defect", "reason", "description"} {
			if s, ok := v[key].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		for _, key := range []string{"error", "cause", "data"} {
			if nested, ok := v[key]; ok {
				if msg := findFailureMessage(nested); msg != "" {
					return msg
				}
			}
		}
	case string:
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func withMaxTimeout(ctx context.Context, max time.Duration) (context.Context, context.CancelFunc) {
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= max {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, max)
}
