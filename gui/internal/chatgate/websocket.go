//go:build !server && !headless

package chatgate

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/ur-wesley/fabrik/gui/internal/gatecore"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

// handleWS terminates the browser WebSocket, dials T3 with the gate's bearer
// token and pipes frames both ways. Client credentials and tickets never reach
// T3; T3 Set-Cookie headers never reach the browser.
func (g *Gate) handleWS(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ep, err := g.endpointFor(ctx)
	if err != nil {
		gatecore.WritePlain(w, http.StatusBadGateway, "t3 upstream unavailable")
		return
	}
	tok, err := g.tokens.get(ctx)
	if err != nil {
		gatecore.WritePlain(w, http.StatusServiceUnavailable, "t3 session unavailable")
		return
	}
	upstream, err := g.connectUpstreamWS(r, ep, tok)
	if err != nil {
		gatecore.WritePlain(w, http.StatusBadGateway, "t3 upstream unavailable")
		return
	}
	defer func() { _ = upstream.CloseNow() }()
	// The Origin was checked before routing.
	client, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer func() { _ = client.CloseNow() }()

	pipeCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if key, ok := g.core.SessionKeyForRequest(r); ok {
		go g.keepSessionAlive(pipeCtx, key)
	}
	pipeWS(pipeCtx, cancel, client, upstream)
}

// connectUpstreamWS dials T3, renewing the token after a 401 and following T3 to
// a new port after a restart.
func (g *Gate) connectUpstreamWS(r *http.Request, ep t3engine.Endpoint, tok string) (*websocket.Conn, error) {
	ctx := r.Context()
	conn, status, err := g.dialWS(r, ep, tok)
	if err != nil && status == http.StatusUnauthorized {
		if renewed, tokErr := g.tokens.refreshAfter401(ctx, tok); tokErr == nil {
			conn, _, err = g.dialWS(r, ep, renewed)
		}
	}
	if err == nil {
		return conn, nil
	}
	moved, startErr := g.opts.Engine.EnsureRunning(ctx)
	if startErr != nil || moved.Origin == ep.Origin {
		return nil, err
	}
	fresh, tokErr := g.tokens.get(ctx)
	if tokErr != nil {
		return nil, tokErr
	}
	conn, _, err = g.dialWS(r, moved, fresh)
	return conn, err
}

// pipeWS copies frames both ways until one side closes, then closes the other
// with the same code.
func pipeWS(ctx context.Context, cancel context.CancelFunc, client, upstream *websocket.Conn) {
	client.SetReadLimit(wsReadLimit)
	upstream.SetReadLimit(wsReadLimit)
	var once sync.Once
	closeBoth := func(code websocket.StatusCode, reason string) {
		once.Do(func() {
			cancel()
			_ = client.Close(code, reason)
			_ = upstream.Close(code, reason)
		})
	}
	var wg sync.WaitGroup
	wg.Go(func() { closeBoth(copyFrames(ctx, upstream, client, "client closed")) })
	wg.Go(func() { closeBoth(copyFrames(ctx, client, upstream, "upstream closed")) })
	wg.Wait()
}

// copyFrames forwards frames from src to dst and returns how to close both.
func copyFrames(ctx context.Context, dst, src *websocket.Conn, srcClosed string) (websocket.StatusCode, string) {
	for {
		typ, data, err := src.Read(ctx)
		if err != nil {
			return forwardedClose(err, srcClosed)
		}
		writeCtx, cancel := context.WithTimeout(ctx, wsWriteGrace)
		err = dst.Write(writeCtx, typ, data)
		cancel()
		if err != nil {
			return websocket.StatusInternalError, "write failed"
		}
	}
}

// keepSessionAlive extends the gate session while its WebSocket is open, so an
// idle chat is not logged out.
func (g *Gate) keepSessionAlive(ctx context.Context, key string) {
	ticker := time.NewTicker(g.core.SessionKeepAliveInterval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			g.core.TouchSession(key)
		}
	}
}

// forwardedClose passes a peer's close code on. Codes that may not be sent
// (no status, abnormal, TLS) and plain connection loss become "going away".
func forwardedClose(err error, fallback string) (websocket.StatusCode, string) {
	var closeErr websocket.CloseError
	if !errors.As(err, &closeErr) {
		return websocket.StatusGoingAway, fallback
	}
	switch closeErr.Code {
	case websocket.StatusNoStatusRcvd, websocket.StatusAbnormalClosure, websocket.StatusTLSHandshake:
		return websocket.StatusGoingAway, fallback
	default:
		return closeErr.Code, closeErr.Reason
	}
}

func (g *Gate) dialWS(r *http.Request, ep t3engine.Endpoint, tok string) (*websocket.Conn, int, error) {
	base, err := parseEndpoint(ep)
	if err != nil {
		return nil, 0, err
	}
	wsScheme := "ws"
	if strings.EqualFold(base.Scheme, "https") {
		wsScheme = "wss"
	}
	upURL := url.URL{Scheme: wsScheme, Host: base.Host, Path: r.URL.Path, RawPath: r.URL.RawPath, RawQuery: upstreamQuery(r.URL)}
	headers := make(http.Header)
	headers.Set("Authorization", "Bearer "+tok)
	if origin := r.Header.Get("Origin"); origin != "" {
		headers.Set("Origin", origin)
	}
	if ua := r.Header.Get("User-Agent"); ua != "" {
		headers.Set("User-Agent", ua)
	}
	dialCtx, cancel := context.WithTimeout(r.Context(), wsDialTimeout)
	defer cancel()
	conn, resp, err := websocket.Dial(dialCtx, upURL.String(), &websocket.DialOptions{
		HTTPHeader: headers,
		Host:       base.Host,
	})
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
			_ = resp.Body.Close()
		}
		return nil, status, err
	}
	return conn, resp.StatusCode, nil
}
