package remoteclient

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// Pair approval outcomes. The text is shown to the user as-is, so it is a stable identifier.
var (
	ErrApprovalDenied      = errors.New("approval_denied")
	ErrApprovalExpired     = errors.New("approval_expired")
	ErrApprovalUnavailable = errors.New("approval_unavailable")
	// ErrApprovalCodeLogged is returned by a headless server that logged a one-time pair code to its console
	// instead of approving interactively. The user enters that code in the code-entry view.
	ErrApprovalCodeLogged = errors.New("approval_code_logged")
	ErrApprovalLimited    = errors.New("approval_limited")
)

const (
	// approvalLifetime is how long the server keeps a pair request, so Wait gives up after it.
	approvalLifetime = 2 * time.Minute
	// approvalPollTimeout bounds one long-poll. The server answers within 25 s on its own.
	approvalPollTimeout = 40 * time.Second
	approvalNonceBytes  = 32
	approvalRetryMin    = 250 * time.Millisecond
	approvalRetryMax    = 4 * time.Second
	// A pending reply that returns faster than approvalFastReply is paced by approvalPendingPace, so a
	// misbehaving server cannot turn Wait into a hot loop.
	approvalFastReply   = time.Second
	approvalPendingPace = 500 * time.Millisecond
	statusPending       = "pending"
	statusApproved      = "approved"
	statusDenied        = "denied"
	statusExpired       = "expired"
)

// errApprovalGone is a 404 from the poll endpoint: the server has forgotten the request.
var errApprovalGone = errors.New("pair request unknown to server")

// PairResult is the device token and server ID that a successful pairing returns.
type PairResult struct {
	Token    string
	ServerID string
}

// NormalizeServerURL accepts https://host:port or host:port and returns https://host:port. Anything else,
// including http://, is an error.
func NormalizeServerURL(raw string) (string, error) {
	const hint = "server address must be https://host:port or host:port"
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New(hint)
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.ForceQuery ||
			u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return "", errors.New(hint)
		}
		s = u.Host
	}
	host, port, err := net.SplitHostPort(s)
	if err != nil || host == "" || port == "" {
		return "", errors.New(hint)
	}
	return "https://" + net.JoinHostPort(host, port), nil
}

// tofuPin learns the server's certificate fingerprint from the first handshake and refuses any other
// certificate after that. The chain is never checked: the fingerprint is the trust anchor, as with link
// pairing.
type tofuPin struct {
	mu sync.Mutex
	fp string
}

func (p *tofuPin) verify(rawCerts [][]byte) error {
	if len(rawCerts) == 0 {
		return remoteserver.ErrPinMismatch
	}
	got := remoteserver.Fingerprint(rawCerts[0])
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fp == "" {
		p.fp = got
		return nil
	}
	if p.fp != got {
		return remoteserver.ErrPinMismatch
	}
	return nil
}

// seen returns the fingerprint learned so far, or "".
func (p *tofuPin) seen() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fp
}

func (p *tofuPin) tlsConfig() *tls.Config {
	return &tls.Config{
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true, // #nosec G402 -- verify below pins the leaf fingerprint
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			return p.verify(rawCerts)
		},
	}
}

// client returns an HTTP client that pins through p, and the func that releases its idle connections.
func (p *tofuPin) client(timeout time.Duration) (*http.Client, func()) {
	tr := &http.Transport{TLSClientConfig: p.tlsConfig(), DialContext: baseDialContext}
	return &http.Client{Timeout: timeout, Transport: tr}, tr.CloseIdleConnections
}

// learnFingerprint makes one TLS handshake with hostport and records the leaf fingerprint in p.
func learnFingerprint(ctx context.Context, p *tofuPin, hostport string) error {
	raw, err := baseDialContext(ctx, "tcp", hostport)
	if err != nil {
		return fmt.Errorf("pair: dial: %w", err)
	}
	conn := tls.Client(raw, p.tlsConfig())
	err = conn.HandshakeContext(ctx)
	_ = conn.Close()
	if err != nil {
		return fmt.Errorf("pair: tls: %w", err)
	}
	return nil
}

// PairWithCode pairs with the server at baseURL using a one-time pair code. It learns the server's
// fingerprint on a first connection, binds the code proof to it, and pins every later request to it. It
// returns the fingerprint it saw, which the caller stores with the environment.
func PairWithCode(ctx context.Context, baseURL, code, deviceName, deviceID string) (PairResult, string, error) {
	if _, err := remoteserver.NormalizeShortCode(code); err == nil {
		return PairWithShortCode(ctx, baseURL, code, deviceName, deviceID)
	}
	base, err := NormalizeServerURL(baseURL)
	if err != nil {
		return PairResult{}, "", err
	}
	norm := strings.ToLower(strings.TrimSpace(code))
	if !pairCodePattern.MatchString(norm) {
		return PairResult{}, "", errors.New("pair code must be a fbk- pairing code")
	}
	hostport := strings.TrimPrefix(base, "https://")

	pin := &tofuPin{}
	if err := learnFingerprint(ctx, pin, hostport); err != nil {
		return PairResult{}, "", err
	}
	fp := pin.seen()
	if fp == "" {
		return PairResult{}, "", errors.New("pair: no server certificate seen")
	}

	client, closeIdle := pin.client(pairTimeout)
	defer closeIdle()
	token, serverID, err := pairWith(ctx, client, PairLink{URL: "wss://" + hostport, Fingerprint: fp, Code: norm}, deviceName, deviceID)
	if err != nil {
		return PairResult{}, "", err
	}
	return PairResult{Token: token, ServerID: serverID}, fp, nil
}

// PendingApproval is a pair request waiting for the user to approve or deny it on the server.
type PendingApproval struct {
	client    *http.Client
	closeIdle func()
	base      string
	id        string
	code      string
	// fingerprint is the server certificate fingerprint seen on the first connection.
	fingerprint string
	deadline    time.Time
	// codeLogged is set when the server logged a one-time pair code to its console instead of opening an
	// approval. There is nothing to poll: the user types the code in the code-entry view.
	codeLogged bool
	// ctx is cancelled by Close, and every poll is bound to it.
	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once
}

// approvalRequestBody is the body of POST /v1/pair/request.
type approvalRequestBody struct {
	DeviceName  string `json:"device_name"`
	DeviceID    string `json:"device_id"`
	ClientNonce string `json:"client_nonce"`
}

// approvalRequestReply is the 200 body of POST /v1/pair/request.
type approvalRequestReply struct {
	RequestID   string `json:"request_id"`
	ServerNonce string `json:"server_nonce"`
}

// approvalPollReply is the body of GET /v1/pair/request/{id}.
type approvalPollReply struct {
	Status   string `json:"status"`
	Token    string `json:"token"`
	ServerID string `json:"server_id"`
}

// StartApproval opens a pair request with the server at baseURL. The server shows the user a code; the
// same code is computed here from the nonces and the server's fingerprint, so the user can compare them.
// ctx bounds only this request. Call Wait to block until the user decides.
//
// A headless server that has no approver logs a one-time pair code to its console instead. That is a normal
// success: StartApproval returns a handle with CodeLogged true and a nil error, and the user types the code.
func StartApproval(ctx context.Context, baseURL, deviceName, deviceID string) (*PendingApproval, error) {
	base, err := NormalizeServerURL(baseURL)
	if err != nil {
		return nil, err
	}
	clientNonce, err := randomNonce()
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(approvalRequestBody{
		DeviceName:  deviceName,
		DeviceID:    deviceID,
		ClientNonce: hex.EncodeToString(clientNonce),
	})
	if err != nil {
		return nil, fmt.Errorf("approval: encode request: %w", err)
	}

	pin := &tofuPin{}
	// No client timeout: a long-poll is bounded by its own context, and a client timeout shorter than the
	// server's wait would cut the poll and could lose the one-time token. The POST gets its own deadline.
	client, closeIdle := pin.client(0)
	started := time.Now()
	postCtx, cancelPost := context.WithTimeout(ctx, pairTimeout)
	reply, codeLogged, err := postApprovalRequest(postCtx, client, base+"/v1/pair/request", body)
	cancelPost()
	if err != nil {
		closeIdle()
		return nil, err
	}
	fp := pin.seen()
	if fp == "" {
		closeIdle()
		return nil, errors.New("approval: no server certificate seen")
	}
	pctx, cancel := context.WithCancel(context.Background())
	pending := &PendingApproval{
		client:      client,
		closeIdle:   closeIdle,
		base:        base,
		fingerprint: fp,
		deadline:    started.Add(approvalLifetime),
		codeLogged:  codeLogged,
		ctx:         pctx,
		cancel:      cancel,
	}
	if codeLogged {
		// No request to poll: the code lives only on the server's console. The fingerprint is still pinned,
		// so the caller can show it alongside the code-entry form.
		return pending, nil
	}
	serverNonce, err := hex.DecodeString(reply.ServerNonce)
	if err != nil || len(serverNonce) != approvalNonceBytes || reply.RequestID == "" {
		pending.Close()
		return nil, errors.New("approval: reply is missing request_id or server_nonce")
	}
	pending.id = reply.RequestID
	pending.code = remoteserver.SAS(clientNonce, serverNonce, fp)
	return pending, nil
}

// postApprovalRequest sends POST /v1/pair/request and maps its replies. codeLogged reports a headless server
// that logged a one-time pair code to its console: 202 on current servers, and 501 with code_logged from older
// ones. A plain 501 without code_logged means approval is unavailable.
func postApprovalRequest(ctx context.Context, client *http.Client, endpoint string, body []byte) (approvalRequestReply, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return approvalRequestReply{}, false, fmt.Errorf("approval: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return approvalRequestReply{}, false, fmt.Errorf("approval: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPairReply))
		if err != nil {
			return approvalRequestReply{}, false, fmt.Errorf("approval: read reply: %w", err)
		}
		var out approvalRequestReply
		if err := json.Unmarshal(raw, &out); err != nil {
			return approvalRequestReply{}, false, fmt.Errorf("approval: decode reply: %w", err)
		}
		return out, false, nil
	case http.StatusAccepted, http.StatusNotImplemented:
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxPairReply))
		var out struct {
			CodeLogged bool `json:"code_logged"`
		}
		if len(raw) > 0 && json.Unmarshal(raw, &out) == nil && out.CodeLogged {
			return approvalRequestReply{}, true, nil
		}
		if resp.StatusCode == http.StatusNotImplemented {
			return approvalRequestReply{}, false, ErrApprovalUnavailable
		}
		return approvalRequestReply{}, false, fmt.Errorf("approval: server returned HTTP %d", resp.StatusCode)
	case http.StatusTooManyRequests:
		return approvalRequestReply{}, false, ErrApprovalLimited
	default:
		return approvalRequestReply{}, false, fmt.Errorf("approval: server returned HTTP %d", resp.StatusCode)
	}
}

// Code is the short authentication string the user compares with the server's screen, as "482 913".
func (p *PendingApproval) Code() string { return p.code }

// ID is the server's identifier for this pair request.
func (p *PendingApproval) ID() string { return p.id }

// Fingerprint is the server certificate fingerprint this request is pinned to.
func (p *PendingApproval) Fingerprint() string { return p.fingerprint }

// CodeLogged reports whether the server logged a one-time pair code to its console instead of opening an
// approval. Such a handle has no request to poll: the user types the code in the code-entry view.
func (p *PendingApproval) CodeLogged() bool { return p.codeLogged }

// Wait long-polls the server until the request is approved, denied or expired, or ctx ends. Approval returns
// the token and server ID. Denial returns ErrApprovalDenied and a lapsed request returns ErrApprovalExpired.
// Network errors are retried with a short backoff until the request lifetime ends. A certificate that differs
// from the fingerprint seen at start fails at once with an error wrapping remoteserver.ErrPinMismatch.
// A handle from a console-logged code has nothing to wait for and returns ErrApprovalCodeLogged.
func (p *PendingApproval) Wait(ctx context.Context) (PairResult, error) {
	if p.codeLogged {
		return PairResult{}, ErrApprovalCodeLogged
	}
	backoff := approvalRetryMin
	for {
		if err := p.done(ctx); err != nil {
			return PairResult{}, err
		}
		pollStart := time.Now()
		reply, err := p.poll(ctx)
		switch {
		case err == nil:
			switch reply.Status {
			case statusPending:
				backoff = approvalRetryMin
				if time.Since(pollStart) < approvalFastReply {
					if err := p.sleep(ctx, approvalPendingPace); err != nil {
						return PairResult{}, err
					}
				}
				continue
			case statusApproved:
				if reply.Token == "" || reply.ServerID == "" {
					return PairResult{}, errors.New("approval: approved reply is missing token or server_id")
				}
				return PairResult{Token: reply.Token, ServerID: reply.ServerID}, nil
			case statusDenied:
				return PairResult{}, ErrApprovalDenied
			case statusExpired:
				return PairResult{}, ErrApprovalExpired
			default:
				return PairResult{}, fmt.Errorf("approval: unknown status %q", reply.Status)
			}
		case errors.Is(err, errApprovalGone):
			return PairResult{}, ErrApprovalExpired
		case errors.Is(err, remoteserver.ErrPinMismatch):
			return PairResult{}, err
		}
		if err := p.done(ctx); err != nil {
			return PairResult{}, err
		}

		// Transient failure: back off and retry while the request can still be approved.
		if time.Now().Add(backoff).After(p.deadline) {
			return PairResult{}, ErrApprovalExpired
		}
		if err := p.sleep(ctx, backoff); err != nil {
			return PairResult{}, err
		}
		backoff = min(2*backoff, approvalRetryMax)
	}
}

// Close stops any wait in progress, cancels the in-flight poll and releases idle connections. It is idempotent.
// A Wait that is cut short returns context.Canceled.
func (p *PendingApproval) Close() {
	p.closeOnce.Do(func() {
		p.cancel()
		p.closeIdle()
	})
}

// done returns why waiting must stop: the caller's context ended or Close was called.
func (p *PendingApproval) done(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.ctx.Err() != nil {
		return context.Canceled
	}
	return nil
}

// sleep waits for d, or returns early when the caller's context ends or Close is called.
func (p *PendingApproval) sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-p.ctx.Done():
		return context.Canceled
	case <-t.C:
		return nil
	}
}

// poll makes one long-poll of the request. The client has no timeout of its own, so the poll lasts as long as
// the server holds it, bounded by approvalPollTimeout and by Close.
func (p *PendingApproval) poll(ctx context.Context) (approvalPollReply, error) {
	pctx, cancel := context.WithTimeout(ctx, approvalPollTimeout)
	defer cancel()
	stop := context.AfterFunc(p.ctx, cancel)
	defer stop()
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, p.base+"/v1/pair/request/"+url.PathEscape(p.id), nil)
	if err != nil {
		return approvalPollReply{}, fmt.Errorf("approval poll: build request: %w", err)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return approvalPollReply{}, fmt.Errorf("approval poll: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return approvalPollReply{}, errApprovalGone
	default:
		return approvalPollReply{}, fmt.Errorf("approval poll: server returned HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPairReply))
	if err != nil {
		return approvalPollReply{}, fmt.Errorf("approval poll: read reply: %w", err)
	}
	var out approvalPollReply
	if err := json.Unmarshal(raw, &out); err != nil {
		return approvalPollReply{}, fmt.Errorf("approval poll: decode reply: %w", err)
	}
	return out, nil
}

// randomNonce returns approvalNonceBytes of cryptographic randomness.
func randomNonce() ([]byte, error) {
	buf := make([]byte, approvalNonceBytes)
	if _, err := rand.Read(buf); err != nil {
		return nil, fmt.Errorf("approval: random nonce: %w", err)
	}
	return buf, nil
}
