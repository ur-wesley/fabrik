//go:build !server && !headless

package chatgate

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/gatecore"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

const (
	maxReplayBody     = 8 << 20
	wsReadLimit       = 256 << 20
	wsDialTimeout     = 10 * time.Second
	wsWriteGrace      = 10 * time.Second
	proxyWriteBufSize = 32 << 10
)

func (g *Gate) endpointFor(ctx context.Context) (t3engine.Endpoint, error) {
	if ep, ok := g.opts.Engine.CurrentEndpoint(); ok {
		return ep, nil
	}
	return g.opts.Engine.EnsureRunning(ctx)
}

// stripCredentialHeaders removes everything that could carry a T3 credential
// (or the gate's own session) before a request leaves Go.
func stripCredentialHeaders(h http.Header) {
	for k := range h {
		switch strings.ToLower(k) {
		case "authorization", "cookie", "dpop", "proxy-authorization", "referer":
			delete(h, k)
		}
	}
	stripHopByHop(h)
}

func stripHopByHop(h http.Header) {
	for _, conn := range h.Values("Connection") {
		for _, tok := range strings.Split(conn, ",") {
			if name := strings.TrimSpace(tok); name != "" {
				h.Del(name)
			}
		}
	}
	for _, k := range []string{
		"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
	} {
		h.Del(k)
	}
}

// upstreamQuery drops browser-supplied T3 credentials from the query.
func upstreamQuery(u *url.URL) string {
	q := u.Query()
	q.Del("wsTicket")
	q.Del("dpop")
	return q.Encode()
}

// handleProxy forwards one allowlisted HTTP request to T3 with the gate's own
// bearer token, retrying once after a 401 with a renewed token and once after a
// connection failure against a moved T3 endpoint.
func (g *Gate) handleProxy(w http.ResponseWriter, r *http.Request) {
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
	resp, err := g.forward(bufferForReplay(r), ep, tok)
	if errors.Is(err, errSessionRejected) {
		gatecore.WritePlain(w, http.StatusUnauthorized, "t3 session rejected")
		return
	}
	if err != nil {
		gatecore.WritePlain(w, http.StatusBadGateway, "t3 upstream unavailable")
		return
	}
	defer func() { _ = resp.Body.Close() }()
	copyResponse(w, r, resp)
}

var errSessionRejected = errors.New("chat gate: t3 rejected the session")

// upstreamRequest is a browser request prepared for T3. body holds the buffered
// payload when the request can be sent again.
type upstreamRequest struct {
	in         *http.Request
	body       []byte
	replayable bool
}

// bufferForReplay reads small bodies so a retry can send them again. Large or
// unsized uploads stream through once.
func bufferForReplay(r *http.Request) upstreamRequest {
	if r.Body == nil || r.Body == http.NoBody || r.Method == http.MethodGet || r.Method == http.MethodHead {
		return upstreamRequest{in: r, replayable: true}
	}
	if r.ContentLength <= 0 || r.ContentLength > maxReplayBody {
		return upstreamRequest{in: r}
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxReplayBody+1))
	if err != nil || len(body) > maxReplayBody {
		return upstreamRequest{in: r}
	}
	_ = r.Body.Close()
	return upstreamRequest{in: r, body: body, replayable: true}
}

// forward sends req and retries once after a 401 with a renewed token.
func (g *Gate) forward(req upstreamRequest, ep t3engine.Endpoint, tok string) (*http.Response, error) {
	resp, ep, err := g.roundTripFollowingRestart(req, ep, tok)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusUnauthorized {
		return resp, nil
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	renewed, err := g.tokens.refreshAfter401(req.in.Context(), tok)
	if err != nil || !req.replayable {
		return nil, errSessionRejected
	}
	return g.roundTrip(req, ep, renewed)
}

// roundTripFollowingRestart resolves T3 again after a connection failure, since
// a restarted T3 may listen on another port. It returns the endpoint that answered.
func (g *Gate) roundTripFollowingRestart(
	req upstreamRequest, ep t3engine.Endpoint, tok string,
) (*http.Response, t3engine.Endpoint, error) {
	resp, err := g.roundTrip(req, ep, tok)
	if err == nil || !req.replayable {
		return resp, ep, err
	}
	moved, startErr := g.opts.Engine.EnsureRunning(req.in.Context())
	if startErr != nil || moved.Origin == ep.Origin {
		return nil, ep, err
	}
	resp, err = g.roundTrip(req, moved, tok)
	return resp, moved, err
}

func (g *Gate) roundTrip(req upstreamRequest, ep t3engine.Endpoint, tok string) (*http.Response, error) {
	base, err := parseEndpoint(ep)
	if err != nil {
		return nil, err
	}
	r := req.in
	out := r.Clone(r.Context())
	out.RequestURI = ""
	out.URL.Scheme = base.Scheme
	out.URL.Host = base.Host
	out.URL.RawQuery = upstreamQuery(r.URL)
	out.Host = base.Host
	stripCredentialHeaders(out.Header)
	out.Header.Set("Authorization", "Bearer "+tok)
	out.Header.Del("Content-Length")
	switch {
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		out.Body = nil
		out.ContentLength = 0
	case len(req.body) > 0:
		out.Body = io.NopCloser(bytes.NewReader(req.body))
		out.ContentLength = int64(len(req.body))
	}
	return g.transport.RoundTrip(out)
}

func parseEndpoint(ep t3engine.Endpoint) (*url.URL, error) {
	base, err := url.Parse(ep.Origin)
	if err != nil || base.Host == "" {
		return nil, errors.New("chat gate: invalid upstream endpoint")
	}
	return base, nil
}

func copyResponse(w http.ResponseWriter, r *http.Request, resp *http.Response) {
	h := w.Header()
	for k, vals := range resp.Header {
		switch strings.ToLower(k) {
		case "set-cookie", "connection", "keep-alive", "proxy-authenticate",
			"proxy-authorization", "te", "trailer", "transfer-encoding", "upgrade":
			continue
		}
		// The gate has one origin; T3's CORS grants must not open it to other pages.
		if strings.HasPrefix(strings.ToLower(k), "access-control-") {
			continue
		}
		for _, v := range vals {
			h.Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	dst := io.Writer(w)
	if flusher, ok := w.(http.Flusher); ok {
		dst = &flushWriter{w: w, f: flusher}
	}
	_, _ = io.CopyBuffer(dst, resp.Body, make([]byte, proxyWriteBufSize))
}

type flushWriter struct {
	w http.ResponseWriter
	f http.Flusher
}

func (fw *flushWriter) Write(p []byte) (int, error) {
	n, err := fw.w.Write(p)
	if fw.f != nil {
		fw.f.Flush()
	}
	return n, err
}
