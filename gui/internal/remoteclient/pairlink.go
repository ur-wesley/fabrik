package remoteclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// ErrPairCodeInvalid is returned when the server rejects a pair code (403).
var ErrPairCodeInvalid = errors.New("pairing code invalid or expired")

// ErrPairRateLimited is returned when this IP is locked out of pairing (429).
var ErrPairRateLimited = errors.New("too many attempts, wait 15 minutes")

const (
	pairTimeout   = 15 * time.Second
	maxPairReply  = 64 << 10
	pairLinkHost  = "pair"
	pairLinkProto = "fabrik"
)

var (
	fingerprintPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	pairCodePattern    = regexp.MustCompile(`^fbk-[a-z2-7]{26}$`)
)

// PairLink is a parsed fabrik://pair link.
type PairLink struct {
	URL         string // wss://host:port
	Fingerprint string // lowercase hex SHA-256 of the server certificate
	Code        string // fbk-<base32>
}

// ParsePairLink parses and validates a fabrik://pair?u=&fp=&c= link.
func ParsePairLink(s string) (PairLink, error) {
	link, err := url.Parse(s)
	if err != nil {
		// url.Parse errors quote the input, which carries the pair code. Do not wrap them.
		return PairLink{}, errors.New("pair link: not a valid URL")
	}
	if link.Scheme != pairLinkProto || link.Host != pairLinkHost {
		return PairLink{}, errors.New("pair link must start with fabrik://pair")
	}
	q := link.Query()

	raw := q.Get("u")
	server, err := url.Parse(raw)
	if err != nil || server.Scheme != "wss" || server.Hostname() == "" || server.Port() == "" ||
		(server.Path != "" && server.Path != "/") ||
		server.User != nil || server.RawQuery != "" || server.ForceQuery ||
		server.Fragment != "" || strings.Contains(raw, "#") {
		return PairLink{}, errors.New("pair link needs u=wss://host:port with no path, query, fragment or userinfo")
	}

	fp := strings.ToLower(q.Get("fp"))
	if !fingerprintPattern.MatchString(fp) {
		return PairLink{}, errors.New("pair link fp must be a 64-character hex SHA-256 fingerprint")
	}

	code := q.Get("c")
	if !pairCodePattern.MatchString(code) {
		return PairLink{}, errors.New("pair link c must be a fbk- pairing code")
	}

	return PairLink{URL: "wss://" + server.Host, Fingerprint: fp, Code: code}, nil
}

// pairRequest is the body of POST /v1/pair. The raw code is never sent: Proof answers for it.
type pairRequest struct {
	Proof      string `json:"proof"`
	DeviceName string `json:"device_name"`
	DeviceID   string `json:"device_id"`
}

// pairReply is the 200 body of POST /v1/pair.
type pairReply struct {
	Token    string `json:"token"`
	ServerID string `json:"server_id"`
}

// Pair redeems link.Code over the pinned TLS connection and returns the device
// token (shown once) and the server ID. A certificate that does not match
// link.Fingerprint fails with an error that wraps remoteserver.ErrPinMismatch.
func Pair(ctx context.Context, link PairLink, deviceName, deviceID string) (token string, serverID string, err error) {
	tr := &http.Transport{
		TLSClientConfig: remoteserver.PinnedClientTLSConfig(link.Fingerprint),
		DialContext:     baseDialContext,
	}
	defer tr.CloseIdleConnections()
	return pairWith(ctx, &http.Client{Timeout: pairTimeout, Transport: tr}, link, deviceName, deviceID)
}

// pairWith is Pair over a caller-supplied client. The client must pin
// link.Fingerprint. Tests use it to reuse one connection pool.
func pairWith(ctx context.Context, client *http.Client, link PairLink, deviceName, deviceID string) (string, string, error) {
	host, ok := strings.CutPrefix(link.URL, "wss://")
	if !ok {
		return "", "", errors.New("pair: server URL must use wss://")
	}
	proof := remoteserver.CodeProof(link.Code, link.Fingerprint)
	body, err := json.Marshal(pairRequest{Proof: proof, DeviceName: deviceName, DeviceID: deviceID})
	if err != nil {
		return "", "", fmt.Errorf("pair: encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+host+"/v1/pair", bytes.NewReader(body))
	if err != nil {
		return "", "", fmt.Errorf("pair: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("pair: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPairReply))
		if err != nil {
			return "", "", fmt.Errorf("pair: read reply: %w", err)
		}
		var out pairReply
		if err := json.Unmarshal(raw, &out); err != nil {
			return "", "", fmt.Errorf("pair: decode reply: %w", err)
		}
		if out.Token == "" || out.ServerID == "" {
			return "", "", errors.New("pair: reply is missing token or server_id")
		}
		return out.Token, out.ServerID, nil
	case http.StatusForbidden:
		return "", "", ErrPairCodeInvalid
	case http.StatusTooManyRequests:
		return "", "", ErrPairRateLimited
	default:
		return "", "", fmt.Errorf("pair: server returned HTTP %d", resp.StatusCode)
	}
}
