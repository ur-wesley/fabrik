package remoteclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// Status is the connection state shown in the GUI.
type Status string

const (
	StatusConnecting      Status = "connecting"
	StatusConnected       Status = "connected"
	StatusReconnecting    Status = "reconnecting"
	StatusOffline         Status = "offline"
	StatusVersionMismatch Status = "version-mismatch"
	StatusPinMismatch     Status = "pin-mismatch"
	StatusRevoked         Status = "revoked"
)

// ErrNotConnected is returned by Invoke when the environment is not connected.
var ErrNotConnected = errors.New("remote environment is not connected")

// ErrConnectionLost is returned to calls that were in flight when the socket dropped.
var ErrConnectionLost = errors.New("remote connection lost")

const (
	readLimit          = 32 << 20
	dialTimeout        = 15 * time.Second
	helloTimeout       = 10 * time.Second
	writeTimeout       = 10 * time.Second
	cancelWriteTimeout = 2 * time.Second
	pingInterval       = 30 * time.Second
	pingTimeout        = 10 * time.Second
	closeDispatchWait  = 2 * time.Second
)

// baseDialContext opens the TCP connection under every transport. Tests replace
// it to retry connects that the Windows test host drops (see TestMain).
var baseDialContext = (&net.Dialer{}).DialContext

// Reconnect backoff: starts at reconnectMin, doubles up to reconnectMax, and
// each wait is jittered by ±20%. A connection that stays up for stableAfter
// restarts the schedule from reconnectMin. Tests shorten these.
var (
	reconnectMin = 1 * time.Second
	reconnectMax = 30 * time.Second
	stableAfter  = 10 * time.Second
)

// terminalError stops the reconnect loop with the given status.
type terminalError struct {
	status Status
	detail string
}

func (e *terminalError) Error() string { return string(e.status) + ": " + e.detail }

// retryableError retries, reporting the given status instead of the default.
type retryableError struct {
	status Status
	err    error
}

func (e *retryableError) Error() string { return e.err.Error() }
func (e *retryableError) Unwrap() error { return e.err }

// frameEnvelope reads only the frame type.
type frameEnvelope struct {
	Type string `json:"type"`
}

// callResult is what a pending Invoke receives.
type callResult struct {
	value json.RawMessage
	err   error
}

// Conn is a pinned-TLS WebSocket to one remote environment. Dial starts a
// background loop that connects, reconnects with backoff and dispatches events.
//
// Callbacks never run on the socket's read goroutine. They are queued and run
// by one dispatcher goroutine, in order, so a callback may call Invoke.
type Conn struct {
	env        Environment
	token      string
	appVersion string
	onEvent    func(remoteserver.EventFrame)
	onStatus   func(Status, string)
	onResync   func()

	httpClient *http.Client
	transport  *http.Transport

	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	closeOnce sync.Once

	// queue carries callbacks to the dispatcher. It is unbounded, so the read
	// loop never waits on a slow callback. The run loop closes it when it ends.
	queue *callbackQueue
	// dispatched is closed when the dispatcher goroutine exits.
	dispatched chan struct{}
	// writeSem is a one-slot write lock. A select on it lets a waiting writer
	// give up when its context ends.
	writeSem chan struct{}

	// dials counts connection attempts. Tests read it.
	dials   atomic.Int32
	nextID  atomic.Uint64
	lastSeq atomic.Uint64

	// Fields below are guarded by mu.
	mu            sync.Mutex
	ws            *websocket.Conn
	status        Status
	serverVersion string
	pending       map[string]chan callResult

	// Fields below are only touched by the run goroutine.
	bootID        string
	everConnected bool
	upSince       time.Time
}

// Dial starts a connection to env with the device token.
//
// onEvent, onStatus and onResync run sequentially on one dedicated goroutine, in
// the order the client observed them. A callback may call Invoke. A callback
// must not block indefinitely: it stalls every later callback. Close returns
// within two seconds even if a callback is stuck. onResync means events were
// lost and the caller must reload its state. Nil callbacks are ignored.
func Dial(env Environment, token string, appVersion string, onEvent func(remoteserver.EventFrame), onStatus func(Status, string), onResync func()) *Conn {
	if onEvent == nil {
		onEvent = func(remoteserver.EventFrame) {}
	}
	if onStatus == nil {
		onStatus = func(Status, string) {}
	}
	if onResync == nil {
		onResync = func() {}
	}
	tr := &http.Transport{
		TLSClientConfig: remoteserver.PinnedClientTLSConfig(env.Fingerprint),
		DialContext:     baseDialContext,
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &Conn{
		env:        env,
		token:      token,
		appVersion: appVersion,
		onEvent:    onEvent,
		onStatus:   onStatus,
		onResync:   onResync,
		transport:  tr,
		httpClient: &http.Client{Transport: tr},
		ctx:        ctx,
		cancel:     cancel,
		done:       make(chan struct{}),
		queue:      newCallbackQueue(),
		dispatched: make(chan struct{}),
		writeSem:   make(chan struct{}, 1),
		status:     StatusConnecting,
		pending:    make(map[string]chan callResult),
	}
	go c.dispatch()
	go c.run()
	return c
}

// Status returns the current connection state.
func (c *Conn) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// LastSeq returns the newest event sequence number received.
func (c *Conn) LastSeq() uint64 {
	return c.lastSeq.Load()
}

// ServerVersion returns the app version from the server's last hello, or "".
func (c *Conn) ServerVersion() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.serverVersion
}

// Invoke calls method with args on the server and returns its result. It fails
// immediately with ErrNotConnected when offline. If ctx ends first, a cancel
// frame is sent in the background and ctx.Err is returned.
func (c *Conn) Invoke(ctx context.Context, method string, args []json.RawMessage) (json.RawMessage, error) {
	if args == nil {
		args = []json.RawMessage{}
	}
	id := strconv.FormatUint(c.nextID.Add(1), 10)
	ch := make(chan callResult, 1)

	c.mu.Lock()
	ws := c.ws
	if ws == nil {
		c.mu.Unlock()
		return nil, ErrNotConnected
	}
	c.pending[id] = ch
	c.mu.Unlock()

	call := remoteserver.Call{Type: remoteserver.FrameCall, ID: id, Method: method, Args: args}
	if err := c.writeJSON(ctx, ws, call); err != nil {
		c.removePending(id)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", ErrConnectionLost, err)
	}

	select {
	case r := <-ch:
		return r.value, r.err
	case <-ctx.Done():
		c.removePending(id)
		go c.sendCancel(ws, id)
		return nil, ctx.Err()
	}
}

// sendCancel is best effort. It runs in its own goroutine so the caller
// returns without waiting for the write lock.
func (c *Conn) sendCancel(ws *websocket.Conn, id string) {
	ctx, cancel := context.WithTimeout(context.Background(), cancelWriteTimeout)
	defer cancel()
	_ = c.writeJSON(ctx, ws, remoteserver.Cancel{Type: remoteserver.FrameCancel, ID: id})
}

// Close stops reconnecting, closes the socket and fails pending calls. It
// cancels the client context before closing the socket, so a blocked read
// unblocks. It waits for the connection loop to stop, then up to two seconds
// for the dispatcher to exit. A callback that is still running after that is
// left to finish, but no further callbacks are delivered. Close is idempotent.
// Calling it from a callback is allowed, but then it waits the full two seconds.
func (c *Conn) Close() {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		ws := c.ws
		c.ws = nil
		c.failPendingLocked(ErrConnectionLost)
		c.mu.Unlock()

		c.cancel()
		if ws != nil {
			_ = ws.Close(websocket.StatusNormalClosure, "")
		}
		<-c.done
		select {
		case <-c.dispatched:
		case <-time.After(closeDispatchWait):
		}
		c.transport.CloseIdleConnections()
	})
}

// dispatch runs queued callbacks in FIFO order on this goroutine. It exits when
// the queue is closed and drained, or as soon as Close cancels the client. It
// checks for Close before each callback, so none run after Close returns.
func (c *Conn) dispatch() {
	defer close(c.dispatched)
	for {
		fn, ok := c.queue.pop(c.ctx.Done())
		if !ok || c.ctx.Err() != nil {
			return
		}
		fn()
	}
}

// enqueue schedules a callback. It never blocks.
func (c *Conn) enqueue(fn func()) {
	c.queue.push(fn)
}

// run is the connection loop. It is the only producer on c.queue.
func (c *Conn) run() {
	defer close(c.done)
	defer c.queue.close()
	delay := reconnectMin
	for {
		c.upSince = time.Time{}
		err := c.session()
		var uptime time.Duration
		if !c.upSince.IsZero() {
			uptime = time.Since(c.upSince)
		}
		c.teardown()
		if c.ctx.Err() != nil {
			return
		}
		var term *terminalError
		if errors.As(err, &term) {
			c.notify(term.status, term.detail)
			return
		}
		c.notify(retryStatusFor(err, c.everConnected), err.Error())
		var wait time.Duration
		wait, delay = planRetry(delay, uptime, stableAfter)
		if !c.sleep(jitter(wait)) {
			return
		}
	}
}

// planRetry returns the base wait before the next attempt and the delay to use
// after it. A connection that stayed up for stable restarts from reconnectMin.
func planRetry(delay, uptime, stable time.Duration) (wait, next time.Duration) {
	if uptime >= stable {
		delay = reconnectMin
	}
	return delay, min(2*delay, reconnectMax)
}

// retryStatusFor is the status to show after a retryable failure. A failure
// that carries its own status wins. Otherwise it is offline until the first
// successful connection, then reconnecting.
func retryStatusFor(err error, everConnected bool) Status {
	var re *retryableError
	if errors.As(err, &re) {
		return re.status
	}
	if everConnected {
		return StatusReconnecting
	}
	return StatusOffline
}

// session makes one connection attempt and serves it until it ends.
func (c *Conn) session() error {
	c.dials.Add(1)
	dctx, cancel := context.WithTimeout(c.ctx, dialTimeout)
	ws, resp, err := websocket.Dial(dctx, c.env.URL+"/v1/ws", &websocket.DialOptions{
		HTTPClient: c.httpClient,
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + c.token}},
	})
	cancel()
	if err != nil {
		return classifyDialError(err, resp)
	}
	defer ws.CloseNow()
	ws.SetReadLimit(readLimit)

	hello, err := c.handshake(ws)
	if err != nil {
		return err
	}

	// Publish the socket and the connected status before the resync callback is
	// queued. A resync handler reloads state and may call Invoke, which reads
	// c.ws: with the old order it could observe the previous session and fail
	// with ErrNotConnected while this connection was already live.
	c.mu.Lock()
	c.ws = ws
	c.serverVersion = hello.AppVersion
	c.mu.Unlock()
	c.upSince = time.Now()
	c.notify(StatusConnected, "")

	// A new boot ID means a restarted server whose sequence numbers started
	// over. Report the resync once here and suppress the server's resync frame
	// that follows the hello. A fresh process has no remembered boot ID, so its
	// first connect does not resync.
	suppressResync := false
	if hello.BootID != "" {
		if c.bootID != "" && hello.BootID != c.bootID {
			c.lastSeq.Store(0)
			suppressResync = true
			c.enqueue(func() { c.onResync() })
		}
		c.bootID = hello.BootID
	}
	c.everConnected = true

	sctx, scancel := context.WithCancel(c.ctx)
	defer scancel()
	go keepAlive(sctx, ws)

	return c.readLoop(ws, suppressResync)
}

// handshake sends our hello (carrying since_seq) and reads the server's reply.
func (c *Conn) handshake(ws *websocket.Conn) (remoteserver.Hello, error) {
	hello := remoteserver.Hello{
		Type:       remoteserver.FrameHello,
		Protocol:   remoteserver.ProtocolVersion,
		AppVersion: c.appVersion,
		SinceSeq:   c.lastSeq.Load(),
	}
	if err := c.writeJSON(c.ctx, ws, hello); err != nil {
		return remoteserver.Hello{}, fmt.Errorf("send hello: %w", err)
	}

	hctx, cancel := context.WithTimeout(c.ctx, helloTimeout)
	defer cancel()
	_, data, err := ws.Read(hctx)
	if err != nil {
		return remoteserver.Hello{}, fmt.Errorf("read server hello: %w", err)
	}
	var env frameEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return remoteserver.Hello{}, fmt.Errorf("decode server frame: %w", err)
	}
	switch env.Type {
	case remoteserver.FrameBye:
		var bye remoteserver.Bye
		_ = json.Unmarshal(data, &bye)
		if bye.AppVersion != "" {
			c.mu.Lock()
			c.serverVersion = bye.AppVersion
			c.mu.Unlock()
		}
		return remoteserver.Hello{}, byeError(bye.Reason)
	case remoteserver.FrameHello:
	default:
		return remoteserver.Hello{}, fmt.Errorf("server sent %q before hello", env.Type)
	}

	var sh remoteserver.Hello
	if err := json.Unmarshal(data, &sh); err != nil {
		return remoteserver.Hello{}, fmt.Errorf("decode server hello: %w", err)
	}
	if sh.Protocol != remoteserver.ProtocolVersion || !remoteserver.CompatibleVersions(sh.AppVersion, c.appVersion) {
		c.mu.Lock()
		c.serverVersion = sh.AppVersion
		c.mu.Unlock()
		return remoteserver.Hello{}, &terminalError{
			status: StatusVersionMismatch,
			detail: fmt.Sprintf("server runs %s (protocol %d), this app runs %s", sh.AppVersion, sh.Protocol, c.appVersion),
		}
	}
	return sh, nil
}

// readLoop dispatches frames until the socket ends. suppressResync drops a
// resync frame that is the first frame of this connection.
func (c *Conn) readLoop(ws *websocket.Conn, suppressResync bool) error {
	for {
		_, data, err := ws.Read(c.ctx)
		if err != nil {
			if c.ctx.Err() != nil {
				return c.ctx.Err()
			}
			return fmt.Errorf("connection read: %w", err)
		}
		suppress := suppressResync
		suppressResync = false

		var env frameEnvelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}
		switch env.Type {
		case remoteserver.FrameEvent:
			var ev remoteserver.EventFrame
			if err := json.Unmarshal(data, &ev); err != nil {
				continue
			}
			c.lastSeq.Store(ev.Seq)
			c.enqueue(func() { c.onEvent(ev) })
		case remoteserver.FrameResync:
			var rs remoteserver.Resync
			if err := json.Unmarshal(data, &rs); err != nil {
				continue
			}
			c.lastSeq.Store(rs.LastSeq)
			if !suppress {
				c.enqueue(func() { c.onResync() })
			}
		case remoteserver.FrameResult:
			var res remoteserver.Result
			if err := json.Unmarshal(data, &res); err != nil {
				continue
			}
			c.deliver(res)
		case remoteserver.FrameBye:
			var bye remoteserver.Bye
			_ = json.Unmarshal(data, &bye)
			return byeError(bye.Reason)
		}
	}
}

// byeError maps a server bye reason to the loop's decision.
func byeError(reason string) error {
	switch reason {
	case remoteserver.ByeRevoked:
		return &terminalError{status: StatusRevoked, detail: reason}
	case remoteserver.ByeVersionMismatch:
		return &terminalError{status: StatusVersionMismatch, detail: reason}
	case remoteserver.ByeShutdown:
		// The server is restarting, so this is always reconnecting.
		return &retryableError{
			status: StatusReconnecting,
			err:    fmt.Errorf("server closed the connection: %s", reason),
		}
	default:
		return fmt.Errorf("server closed the connection: %s", reason)
	}
}

// classifyDialError maps a failed WebSocket dial to a status.
func classifyDialError(err error, resp *http.Response) error {
	if errors.Is(err, remoteserver.ErrPinMismatch) {
		return &terminalError{status: StatusPinMismatch, detail: "server certificate does not match the paired fingerprint"}
	}
	if resp != nil && resp.StatusCode == http.StatusUnauthorized {
		return &terminalError{status: StatusRevoked, detail: "server rejected this device token"}
	}
	return fmt.Errorf("dial: %w", err)
}

// deliver hands a result to the Invoke waiting on its ID, if any.
func (c *Conn) deliver(res remoteserver.Result) {
	c.mu.Lock()
	ch, ok := c.pending[res.ID]
	if ok {
		delete(c.pending, res.ID)
	}
	c.mu.Unlock()
	if !ok {
		return
	}
	if res.OK {
		ch <- callResult{value: res.Value}
		return
	}
	ch <- callResult{err: errors.New(res.Error)}
}

func (c *Conn) removePending(id string) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

// failPendingLocked fails every in-flight call. Caller must hold mu.
func (c *Conn) failPendingLocked(err error) {
	for id, ch := range c.pending {
		ch <- callResult{err: err}
		delete(c.pending, id)
	}
}

// teardown clears the live socket and fails calls that were waiting on it.
func (c *Conn) teardown() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ws = nil
	c.failPendingLocked(ErrConnectionLost)
}

// notify updates the status and queues onStatus if the status value changed.
// Run goroutine only.
func (c *Conn) notify(s Status, detail string) {
	c.mu.Lock()
	if c.status == s {
		c.mu.Unlock()
		return
	}
	c.status = s
	c.mu.Unlock()
	c.enqueue(func() { c.onStatus(s, detail) })
}

// writeJSON serializes writes. Waiting for the write lock ends when ctx does,
// so a cancelled caller returns promptly. The write itself is bounded by
// writeTimeout and uses c.ctx, not ctx: coder/websocket closes the connection
// if a write's context ends mid-write.
func (c *Conn) writeJSON(ctx context.Context, ws *websocket.Conn, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	select {
	case c.writeSem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-c.writeSem }()
	wctx, cancel := context.WithTimeout(c.ctx, writeTimeout)
	defer cancel()
	return ws.Write(wctx, websocket.MessageText, b)
}

// keepAlive pings the server every pingInterval and closes the socket when a
// pong does not arrive within pingTimeout.
func keepAlive(ctx context.Context, ws *websocket.Conn) {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		pctx, cancel := context.WithTimeout(ctx, pingTimeout)
		err := ws.Ping(pctx)
		cancel()
		if err != nil {
			_ = ws.CloseNow()
			return
		}
	}
}

// sleep waits for d or until the client is closed. It reports whether the
// full wait elapsed.
func (c *Conn) sleep(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-c.ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// jitter scales d by a random factor in [0.8, 1.2).
func jitter(d time.Duration) time.Duration {
	return time.Duration(float64(d) * (0.8 + 0.4*rand.Float64()))
}
