package canvasapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const cursorGetPeriodUsageDefaultURL = "https://api2.cursor.sh/aiserver.v1.DashboardService/GetCurrentPeriodUsage"

// cursorGetPeriodUsageURL is overridden in tests via httptest.
//
//nolint:gochecknoglobals // overridable endpoint, intentionally package-level for tests.
var cursorGetPeriodUsageURL = cursorGetPeriodUsageDefaultURL

type cursorPeriodUsagePayload struct {
	BillingCycleEnd string `json:"billingCycleEnd"`
	DisplayMessage  string `json:"displayMessage"`
	PlanUsage       struct {
		IncludedSpend    jsonFlexNumber `json:"includedSpend"`
		Remaining        jsonFlexNumber `json:"remaining"`
		Limit            jsonFlexNumber `json:"limit"`
		AutoPercentUsed  jsonFlexNumber `json:"autoPercentUsed"`
		APIPercentUsed   jsonFlexNumber `json:"apiPercentUsed"`
		TotalPercentUsed jsonFlexNumber `json:"totalPercentUsed"`
	} `json:"planUsage"`
	SpendLimitUsage struct {
		IndividualLimit     jsonFlexNumber `json:"individualLimit"`
		IndividualUsed      jsonFlexNumber `json:"individualUsed"`
		IndividualRemaining jsonFlexNumber `json:"individualRemaining"`
		PooledLimit         jsonFlexNumber `json:"pooledLimit"`
		PooledUsed          jsonFlexNumber `json:"pooledUsed"`
		PooledRemaining     jsonFlexNumber `json:"pooledRemaining"`
	} `json:"spendLimitUsage"`
}

type jsonFlexNumber struct {
	Valid bool
	Float float64
}

func (n *jsonFlexNumber) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		n.Valid = false
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err == nil {
		n.Valid = true
		n.Float = f
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		n.Valid = false
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	n.Valid = true
	n.Float = v
	return nil
}

func (n jsonFlexNumber) intCents() int {
	if !n.Valid {
		return 0
	}
	return int(n.Float)
}

func (n jsonFlexNumber) float() float64 {
	if !n.Valid {
		return 0
	}
	return n.Float
}

func cursorAuthFilePaths() []string {
	var paths []string
	if p := strings.TrimSpace(os.Getenv("FABRIK_CURSOR_AUTH_FILE")); p != "" {
		return []string{p}
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".cursor", "auth.json"))
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		paths = append(paths, filepath.Join(cfg, "Cursor", "auth.json"))
		if runtime.GOOS != "windows" {
			paths = append(paths, filepath.Join(cfg, "cursor", "auth.json"))
		}
	}
	// Grok Build fallbacks.
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".grok-build", "auth.json"))
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		paths = append(paths, filepath.Join(cfg, "Grok Build", "auth.json"))
		if runtime.GOOS != "windows" {
			paths = append(paths, filepath.Join(cfg, "grok-build", "auth.json"))
		}
	}
	return paths
}

func cursorDPAPIFilePaths() []string {
	if strings.TrimSpace(os.Getenv("FABRIK_CURSOR_AUTH_FILE")) != "" {
		return nil
	}
	var paths []string
	if cfg, err := os.UserConfigDir(); err == nil {
		paths = append(paths, filepath.Join(cfg, "Cursor", "auth.dpapi"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".cursor", "auth.dpapi"))
	}
	// Grok Build fallbacks.
	if cfg, err := os.UserConfigDir(); err == nil {
		paths = append(paths, filepath.Join(cfg, "Grok Build", "auth.dpapi"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".grok-build", "auth.dpapi"))
	}
	return paths
}

func readCursorAccessToken() string {
	if t := strings.TrimSpace(os.Getenv("CURSOR_ACCESS_TOKEN")); t != "" {
		return t
	}
	if t := strings.TrimSpace(os.Getenv("GROK_BUILD_ACCESS_TOKEN")); t != "" {
		return t
	}
	for _, p := range cursorAuthFilePaths() {
		tok, ok := readCursorAccessTokenFile(p)
		if ok {
			return tok
		}
	}
	for _, p := range cursorDPAPIFilePaths() {
		tok, ok := readCursorDPAPIAccessTokenFile(p)
		if ok {
			return tok
		}
	}
	return ""
}

func readCursorAccessTokenFile(path string) (string, bool) {
	tok, _, ok := readCursorTokensFile(path)
	if !ok || strings.TrimSpace(tok) == "" {
		return "", false
	}
	return strings.TrimSpace(tok), true
}

func readCursorTokensFile(path string) (accessToken, refreshToken string, ok bool) {
	//nolint:gosec // G304: path comes from our own auth-file config, not user input.
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "", false
	}
	var raw struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return "", "", false
	}
	accessToken = strings.TrimSpace(raw.AccessToken)
	refreshToken = strings.TrimSpace(raw.RefreshToken)
	if accessToken == "" && refreshToken == "" {
		return "", "", false
	}
	return accessToken, refreshToken, true
}

// cursorTokenStatus captures local Cursor/Grok Build OAuth tokens plus expiry.
type cursorTokenStatus struct {
	AccessToken    string
	RefreshToken   string
	AccessExpired  bool
	RefreshExpired bool
	HasLocalTokens bool
}

// isCursorJWTExpired decodes the JWT payload segment (2nd dot-separated part,
// base64.RawURLEncoding) and checks numeric `exp` against now.Unix().
// Non-JWT / opaque tokens return (false, false).
func isCursorJWTExpired(token string, now time.Time) (expired bool, isJWT bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return false, false
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false, false
	}
	payloadB64 := strings.TrimSpace(parts[1])
	if payloadB64 == "" {
		return false, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		// Try padded URL encoding as fallback.
		payload, err = base64.URLEncoding.DecodeString(payloadB64)
		if err != nil {
			return false, false
		}
	}
	var claims struct {
		Exp json.RawMessage `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return false, false
	}
	if len(bytes.TrimSpace(claims.Exp)) == 0 || string(bytes.TrimSpace(claims.Exp)) == "null" {
		// Valid JWT without exp: treat as not expired.
		return false, true
	}
	var expFloat float64
	if err := json.Unmarshal(claims.Exp, &expFloat); err == nil {
		return int64(expFloat) <= now.Unix(), true
	}
	var expStr string
	if err := json.Unmarshal(claims.Exp, &expStr); err == nil {
		expStr = strings.TrimSpace(expStr)
		if expStr == "" {
			return false, true
		}
		if v, err := strconv.ParseFloat(expStr, 64); err == nil {
			return int64(v) <= now.Unix(), true
		}
		return false, true
	}
	return false, true
}

// readCursorTokenStatus scans cursorAuthFilePaths() then cursorDPAPIFilePaths()
// (respecting FABRIK_CURSOR_AUTH_FILE), populating tokens and expiry.
func readCursorTokenStatus() cursorTokenStatus {
	var st cursorTokenStatus
	now := time.Now()
	for _, p := range cursorAuthFilePaths() {
		if access, refresh, ok := readCursorTokensFile(p); ok {
			st.AccessToken = access
			st.RefreshToken = refresh
			break
		}
	}
	if strings.TrimSpace(st.AccessToken) == "" && strings.TrimSpace(st.RefreshToken) == "" {
		for _, p := range cursorDPAPIFilePaths() {
			if access, refresh, ok := readCursorDPAPITokensFile(p); ok {
				st.AccessToken = access
				st.RefreshToken = refresh
				break
			}
		}
	}
	st.HasLocalTokens = strings.TrimSpace(st.AccessToken) != "" || strings.TrimSpace(st.RefreshToken) != ""
	if strings.TrimSpace(st.AccessToken) != "" {
		if expired, _ := isCursorJWTExpired(st.AccessToken, now); expired {
			st.AccessExpired = true
		}
	}
	if strings.TrimSpace(st.RefreshToken) != "" {
		if expired, _ := isCursorJWTExpired(st.RefreshToken, now); expired {
			st.RefreshExpired = true
		}
	}
	return st
}

func parseCursorPeriodUsageJSON(raw []byte) (cursorPeriodUsagePayload, error) {
	var out cursorPeriodUsagePayload
	if err := json.Unmarshal(raw, &out); err != nil {
		return cursorPeriodUsagePayload{}, err
	}
	return out, nil
}

func parseBillingCycleEnd(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var ms int64
	if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
		ms = v
	} else if f, err := strconv.ParseFloat(raw, 64); err == nil {
		ms = int64(f)
	} else {
		return raw
	}
	if ms < 1_000_000_000_000 {
		ms *= 1000
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func applyCursorPeriodPayload(u *ProviderUsage, payload cursorPeriodUsagePayload) {
	pu := payload.PlanUsage
	if pu.Limit.Valid {
		u.PlanIncludedLimitCents = pu.Limit.intCents()
	}
	if pu.IncludedSpend.Valid {
		u.PlanIncludedUsedCents = pu.IncludedSpend.intCents()
	}
	if pu.Remaining.Valid {
		u.PlanIncludedRemainingCents = pu.Remaining.intCents()
	} else if pu.Limit.Valid {
		rem := pu.Limit.intCents() - pu.IncludedSpend.intCents()
		if rem < 0 {
			rem = 0
		}
		u.PlanIncludedRemainingCents = rem
	}
	if pu.TotalPercentUsed.Valid {
		u.PlanTotalPercentUsed = pu.TotalPercentUsed.float()
	}
	if pu.AutoPercentUsed.Valid {
		u.PlanAutoPercentUsed = pu.AutoPercentUsed.float()
	}
	if pu.APIPercentUsed.Valid {
		u.PlanAPIPercentUsed = pu.APIPercentUsed.float()
	}

	su := payload.SpendLimitUsage
	if su.IndividualLimit.intCents() > 0 {
		u.OnDemandLimitCents = su.IndividualLimit.intCents()
		u.OnDemandUsedCents = su.IndividualUsed.intCents()
		u.OnDemandRemainingCents = su.IndividualRemaining.intCents()
	} else if su.PooledLimit.intCents() > 0 {
		u.OnDemandLimitCents = su.PooledLimit.intCents()
		u.OnDemandUsedCents = su.PooledUsed.intCents()
		u.OnDemandRemainingCents = su.PooledRemaining.intCents()
	}

	u.BillingCycleEnd = parseBillingCycleEnd(payload.BillingCycleEnd)
	u.PlanDisplayMessage = strings.TrimSpace(payload.DisplayMessage)
}

func fetchCursorPeriodUsage(ctx context.Context, accessToken string) (cursorPeriodUsagePayload, error) {
	url := strings.TrimSpace(os.Getenv("FABRIK_CURSOR_GET_PERIOD_USAGE_URL"))
	if url == "" {
		url = cursorGetPeriodUsageURL
	}
	//nolint:gosec // G704: URL is a compile-time constant or explicit test override, never user input.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("{}"))
	if err != nil {
		return cursorPeriodUsagePayload{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")

	//nolint:gosec // G704: same fixed/test-override URL as above, never user input.
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return cursorPeriodUsagePayload{}, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if cerr := resp.Body.Close(); cerr != nil && err == nil {
		return cursorPeriodUsagePayload{}, cerr
	}
	if err != nil {
		return cursorPeriodUsagePayload{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return cursorPeriodUsagePayload{}, fmt.Errorf("cursor period usage: HTTP %d", resp.StatusCode)
	}
	return parseCursorPeriodUsageJSON(body)
}

func probeCursorPlanUsage(ctx context.Context, u *ProviderUsage) {
	if !u.Authenticated {
		return
	}
	tok := readCursorAccessToken()
	if tok == "" {
		return
	}
	c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
	defer cancel()
	payload, err := fetchCursorPeriodUsage(c, tok)
	if err != nil {
		return
	}
	applyCursorPeriodPayload(u, payload)
}
