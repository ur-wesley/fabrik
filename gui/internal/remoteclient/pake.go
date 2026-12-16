package remoteclient

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

type pakeStartRequestBody struct {
	DeviceName  string `json:"device_name"`
	DeviceID    string `json:"device_id"`
	ClientShare string `json:"client_share"`
}

type pakeStartReply struct {
	PakeID      string `json:"pake_id"`
	ServerShare string `json:"server_share"`
}

type pakeFinishRequestBody struct {
	PakeID        string `json:"pake_id"`
	ClientConfirm string `json:"client_confirm"`
}

type pakeFinishReply struct {
	ServerConfirm string `json:"server_confirm"`
	Token         string `json:"token"`
	ServerID      string `json:"server_id"`
}

// PairWithShortCode pairs with the server at baseURL using a 6-digit PAKE short code
// ("739-418", "739418" and similar forms are accepted). It learns the server certificate
// fingerprint on first contact, pins every request to it, runs SPAKE2 over TLS, verifies
// the server's key confirmation in constant time before returning the token, and returns
// the fingerprint it saw.
func PairWithShortCode(ctx context.Context, baseURL, shortCode, deviceName, deviceID string) (PairResult, string, error) {
	base, err := NormalizeServerURL(baseURL)
	if err != nil {
		return PairResult{}, "", err
	}
	norm, err := remoteserver.NormalizeShortCode(shortCode)
	if err != nil {
		return PairResult{}, "", errors.New("pair: short code must be 6 digits")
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
	res, err := pairShortCodeWith(ctx, client, "https://"+hostport, norm, fp, deviceName, deviceID)
	if err != nil {
		return PairResult{}, "", err
	}
	return res, fp, nil
}

// pairShortCodeWith runs the PAKE start and finish requests over a pinned client.
func pairShortCodeWith(ctx context.Context, client *http.Client, baseURL, shortCode, fingerprint, deviceName, deviceID string) (PairResult, error) {
	state, err := remoteserver.Spake2ClientStart(shortCode, fingerprint, nil)
	if err != nil {
		return PairResult{}, fmt.Errorf("pair: %w", err)
	}
	var start pakeStartReply
	if err := postPakeJSON(ctx, client, baseURL+"/v1/pair/pake/start", pakeStartRequestBody{
		DeviceName:  deviceName,
		DeviceID:    deviceID,
		ClientShare: hex.EncodeToString(state.ClientShare),
	}, &start); err != nil {
		return PairResult{}, err
	}
	if start.PakeID == "" {
		return PairResult{}, errors.New("pair: start reply is missing pake_id")
	}
	serverShare, err := hex.DecodeString(strings.TrimSpace(start.ServerShare))
	if err != nil {
		return PairResult{}, errors.New("pair: start reply has a malformed server_share")
	}
	result, err := remoteserver.Spake2ClientFinish(state, serverShare)
	if err != nil {
		return PairResult{}, fmt.Errorf("pair: %w", err)
	}

	var finish pakeFinishReply
	if err := postPakeJSON(ctx, client, baseURL+"/v1/pair/pake/finish", pakeFinishRequestBody{
		PakeID:        start.PakeID,
		ClientConfirm: hex.EncodeToString(result.ClientConfirm),
	}, &finish); err != nil {
		return PairResult{}, err
	}
	// Verify the server's key confirmation before the token is ever returned. A
	// man-in-the-middle cannot produce the right confirmation for the pinned
	// fingerprint and short code.
	gotConfirm, err := hex.DecodeString(strings.TrimSpace(finish.ServerConfirm))
	if err != nil || len(gotConfirm) != len(result.ServerConfirm) ||
		subtle.ConstantTimeCompare(gotConfirm, result.ServerConfirm) != 1 {
		return PairResult{}, errors.New("pair: server confirmation mismatch")
	}
	if finish.Token == "" || finish.ServerID == "" {
		return PairResult{}, errors.New("pair: finish reply is missing token or server_id")
	}
	return PairResult{Token: finish.Token, ServerID: finish.ServerID}, nil
}

// postPakeJSON sends one JSON PAKE request and decodes the 200 reply into out. 401
// means the code was wrong, burned or expired; 429 means this IP is rate limited.
func postPakeJSON(ctx context.Context, client *http.Client, endpoint string, payload, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("pair: encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("pair: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("pair: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return ErrPairCodeInvalid
	case http.StatusTooManyRequests:
		return ErrPairRateLimited
	default:
		return fmt.Errorf("pair: server returned HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPairReply))
	if err != nil {
		return fmt.Errorf("pair: read reply: %w", err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("pair: decode reply: %w", err)
	}
	return nil
}
