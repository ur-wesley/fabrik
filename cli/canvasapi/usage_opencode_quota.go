package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

//nolint:gochecknoglobals // endpoint URLs are overridable in tests, intentionally package-level.
var (
	openCodeZenGoUsageURL      = "https://opencode.ai/zen/go/v1/usage"
	openCodeConsoleGoStatusURL = "https://opencode.ai/console/api/go/status"
	openCodeConsoleBillingURL  = "https://opencode.ai/console/api/billing/status"
	openCodeConsoleAPIBase     = "https://opencode.ai/console/api"
)

const (
	openCodeConsoleServer       = "https://opencode.ai/console"
	openCodeSessionHeaderValue  = "fabrik-usage"
	openCodeMicroCentsPerDollar = 100_000_000
	openCodeZenModelPageSize    = 50
	openCodeGoExpiredKeyNote    = "OpenCode Go key expired. Create a new API key in OpenCode Console."
	openCodeZenExpiredKeyNote   = "OpenCode Zen key expired. Create a new API key in OpenCode Console."
)

//nolint:gochecknoglobals // runner is swappable in tests, intentionally package-level.
var openCodeQuotaRunner exec.Runner = exec.OSRunner{}

var openCodeOrgIDPattern = regexp.MustCompile(`^(?:org|wrk)_[A-Za-z0-9]+$`)

//nolint:gochecknoglobals // shared HTTP client, intentionally package-level.
var quotaHTTPClient = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type opencodeAuthMetadata struct {
	Server string `json:"server"`
	OrgID  string `json:"orgID"`
}

type openCodeConsoleCredential struct {
	Access  string
	OrgID   string
	Expires int64
}

type openCodeAPIKeyCredential struct {
	Key         string
	ConsoleMask bool
}

func openCodeEntryOrgID(entry opencodeAuthEntry, meta opencodeAuthMetadata) string {
	if v := strings.TrimSpace(meta.OrgID); v != "" {
		return v
	}
	return strings.TrimSpace(entry.OrgID)
}

func openCodeEntryServer(entry opencodeAuthEntry, meta opencodeAuthMetadata) string {
	if v := strings.TrimSpace(meta.Server); v != "" {
		return v
	}
	return strings.TrimSpace(entry.Server)
}

func parseOpenCodeAuthMetadata(entry opencodeAuthEntry) opencodeAuthMetadata {
	var meta opencodeAuthMetadata
	if len(entry.Metadata) > 0 {
		if uerr := json.Unmarshal(entry.Metadata, &meta); uerr != nil {
			return opencodeAuthMetadata{}
		}
	}
	return meta
}

func readOpenCodeAPIKey(entry opencodeAuthEntry) string {
	if v := strings.TrimSpace(entry.Key); v != "" {
		return v
	}
	if entry.Type != "oauth" {
		if v := strings.TrimSpace(entry.Access); v != "" {
			return v
		}
	}
	return ""
}

func resolveOpenCodeConsoleCredential(auth map[string]opencodeAuthEntry) (openCodeConsoleCredential, bool) {
	entry, ok := firstAuthKey(auth, "opencode")
	if !ok || !strings.EqualFold(strings.TrimSpace(entry.Type), "oauth") {
		return openCodeConsoleCredential{}, false
	}
	meta := parseOpenCodeAuthMetadata(entry)
	server := openCodeEntryServer(entry, meta)
	orgID := openCodeEntryOrgID(entry, meta)
	access := strings.TrimSpace(entry.Access)
	if access == "" || server != openCodeConsoleServer || !openCodeOrgIDPattern.MatchString(orgID) {
		return openCodeConsoleCredential{}, false
	}
	return openCodeConsoleCredential{Access: access, OrgID: orgID, Expires: entry.Expires}, true
}

func resolveOpenCodeGoAPIKey(auth map[string]opencodeAuthEntry) (openCodeAPIKeyCredential, bool) {
	if entry, ok := firstAuthKey(auth, "opencode-go"); ok {
		if key := readOpenCodeAPIKey(entry); key != "" {
			return openCodeAPIKeyCredential{Key: key, ConsoleMask: false}, true
		}
	}
	if entry, ok := firstAuthKey(auth, "opencode"); ok {
		if strings.EqualFold(strings.TrimSpace(entry.Type), "oauth") {
			return openCodeAPIKeyCredential{}, false
		}
		if key := readOpenCodeAPIKey(entry); key != "" {
			return openCodeAPIKeyCredential{Key: key, ConsoleMask: true}, true
		}
	}
	if v := firstNonEmptyEnv("OPENCODE_GO_API_KEY", "OPENCODE_API_KEY"); v != "" {
		return openCodeAPIKeyCredential{Key: v, ConsoleMask: false}, true
	}
	return openCodeAPIKeyCredential{}, false
}

func resolveOpenCodeZenAPIKey(auth map[string]opencodeAuthEntry) (string, bool) {
	if entry, ok := firstAuthKey(auth, "opencode"); ok {
		if strings.EqualFold(strings.TrimSpace(entry.Type), "oauth") {
			return "", false
		}
		if key := readOpenCodeAPIKey(entry); key != "" {
			return key, true
		}
	}
	if v := firstNonEmptyEnv("OPENCODE_API_KEY"); v != "" {
		return v, true
	}
	return "", false
}

func resolveOpenCodeZenBearer(auth map[string]opencodeAuthEntry) (bearer string, orgID string, ok bool) {
	if cred, have := resolveOpenCodeConsoleCredential(auth); have && !openCodeConsoleSignInExpired(cred.Expires) {
		return cred.Access, cred.OrgID, true
	}
	if key, have := resolveOpenCodeZenAPIKey(auth); have {
		return key, "", true
	}
	return "", "", false
}

func openCodeConsoleSignInExpired(expires int64) bool {
	if expires <= 0 {
		return false
	}
	now := time.Now().UnixMilli()
	if expires > 1_000_000_000_000 {
		return expires <= now
	}
	return expires*1000 <= now
}

func parseJSONNumber(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

func parseOpenCodeResetISO(raw any) string {
	switch v := raw.(type) {
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return ""
		}
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
		if ms, err := strconv.ParseInt(s, 10, 64); err == nil {
			if ms < 1_000_000_000_000 {
				ms *= 1000
			}
			return time.UnixMilli(ms).UTC().Format(time.RFC3339)
		}
	case float64:
		ms := int64(v)
		if ms < 1_000_000_000_000 {
			ms *= 1000
		}
		return time.UnixMilli(ms).UTC().Format(time.RFC3339)
	case json.Number:
		if f, err := v.Float64(); err == nil {
			ms := int64(f)
			if ms < 1_000_000_000_000 {
				ms *= 1000
			}
			return time.UnixMilli(ms).UTC().Format(time.RFC3339)
		}
	}
	return ""
}

func doOpenCodeQuotaHTTP(ctx context.Context, method, url string, headers map[string]string) ([]byte, int, error) {
	c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(c, method, url, nil)
	if err != nil {
		return nil, 0, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := quotaHTTPClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if cerr := resp.Body.Close(); cerr != nil && err == nil {
		return nil, resp.StatusCode, cerr
	}
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

func openCodeAuthHeaders(bearer, orgID string, includeSession bool) map[string]string {
	h := map[string]string{
		"Accept":        "application/json",
		"Authorization": "Bearer " + bearer,
		"User-Agent":    "fabrik-quota/1.0",
	}
	if orgID != "" {
		h["x-org-id"] = orgID
	}
	if includeSession {
		h["x-opencode-session"] = openCodeSessionHeaderValue
	}
	return h
}

func parseConsoleGoStatusJSON(body []byte) ([]QuotaWindow, string) {
	var payload struct {
		Access struct {
			Meters map[string]struct {
				LimitMicroCents any `json:"limitMicroCents"`
				UsedMicroCents  any `json:"usedMicroCents"`
				ResetsAt        any `json:"resetsAt"`
			} `json:"meters"`
		} `json:"access"`
		Product string `json:"product"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, "OpenCode Go status could not be parsed"
	}
	product := strings.TrimSpace(payload.Product)
	if product != "go" && product != "go-plus" && product != "go-teams" {
		return nil, "No active OpenCode Go subscription"
	}
	meterLabels := []struct {
		label string
		key   string
	}{
		{"5h", "fiveHour"},
		{"Weekly", "week"},
		{"Monthly", "month"},
	}
	var windows []QuotaWindow
	for _, m := range meterLabels {
		meter, ok := payload.Access.Meters[m.key]
		if !ok {
			continue
		}
		limit, lok := parseJSONNumber(meter.LimitMicroCents)
		used, uok := parseJSONNumber(meter.UsedMicroCents)
		reset := parseOpenCodeResetISO(meter.ResetsAt)
		if !lok || limit <= 0 || !uok || used < 0 || reset == "" {
			continue
		}
		usedPct := (used / limit) * 100
		windows = append(windows, QuotaWindow{
			Label:       m.label,
			PercentLeft: clampPercentInt(100 - usedPct),
			ResetsAt:    reset,
		})
	}
	if len(windows) == 0 {
		return nil, "OpenCode Go usage data could not be parsed"
	}
	return windows, ""
}

func parseZenGoUsageJSON(body []byte) ([]QuotaWindow, string) {
	var payload struct {
		Usage map[string]struct {
			Percent  any `json:"percent"`
			ResetsAt any `json:"resetsAt"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.Usage == nil {
		return nil, "OpenCode Go usage data could not be parsed"
	}
	fields := []struct {
		label string
		key   string
	}{
		{"5h", "rolling"},
		{"Weekly", "weekly"},
		{"Monthly", "monthly"},
	}
	var windows []QuotaWindow
	for _, f := range fields {
		entry, ok := payload.Usage[f.key]
		if !ok {
			continue
		}
		used, uok := parseJSONNumber(entry.Percent)
		reset := parseOpenCodeResetISO(entry.ResetsAt)
		if !uok || reset == "" {
			continue
		}
		windows = append(windows, QuotaWindow{
			Label:       f.label,
			PercentLeft: clampPercentInt(100 - used),
			ResetsAt:    reset,
		})
	}
	if len(windows) == 0 {
		return nil, "OpenCode Go usage data could not be parsed"
	}
	return windows, ""
}

func openCodeResponseAPIKeyExpired(body []byte) bool {
	var top struct {
		Code  string `json:"code"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &top) != nil {
		return false
	}
	return top.Code == "api_key_expired" || top.Error.Code == "api_key_expired"
}

func openCodeQuotaHTTPAuthNote(body []byte, expiredNote, defaultNote string) string {
	if openCodeResponseAPIKeyExpired(body) {
		return expiredNote
	}
	return defaultNote
}

func parseOpenCodeUsageLimitsJSON(body []byte) ([]QuotaWindow, bool) {
	var payload struct {
		Data *struct {
			Go map[string]struct {
				Percent  any `json:"percent"`
				ResetsAt any `json:"resetsAt"`
				Limited  any `json:"limited"`
			} `json:"go"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.Data == nil || payload.Data.Go == nil {
		return nil, false
	}
	fields := []struct {
		label string
		key   string
	}{
		{"5h", "rolling"},
		{"Weekly", "weekly"},
		{"Monthly", "monthly"},
	}
	var windows []QuotaWindow
	for _, f := range fields {
		entry, ok := payload.Data.Go[f.key]
		if !ok {
			continue
		}
		used, uok := parseJSONNumber(entry.Percent)
		reset := parseOpenCodeResetISO(entry.ResetsAt)
		if !uok || reset == "" {
			continue
		}
		windows = append(windows, QuotaWindow{
			Label:       f.label,
			PercentLeft: clampPercentInt(100 - used),
			ResetsAt:    reset,
		})
	}
	return windows, len(windows) > 0
}

func fetchOpenCodeGoWindowsFromCLI(ctx context.Context) ([]QuotaWindow, bool) {
	if _, err := openCodeQuotaRunner.LookPath(OpenCodeBinary); err != nil {
		return nil, false
	}
	c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
	defer cancel()
	raw, err := openCodeQuotaRunner.Run(c, OpenCodeBinary, "api", "get", "/api/experimental/usage/limits")
	if err != nil {
		return nil, false
	}
	windows, ok := parseOpenCodeUsageLimitsJSON([]byte(extractJSONObject(raw)))
	return windows, ok
}

func fetchConsoleGoStatus(ctx context.Context, bearer, orgID string) ([]byte, int, error) {
	return doOpenCodeQuotaHTTP(ctx, http.MethodGet, openCodeConsoleGoStatusURL, openCodeAuthHeaders(bearer, orgID, false))
}

func fetchZenGoUsage(ctx context.Context, apiKey string) ([]byte, int, error) {
	return doOpenCodeQuotaHTTP(ctx, http.MethodGet, openCodeZenGoUsageURL, openCodeAuthHeaders(apiKey, "", true))
}

func fetchConsoleBilling(ctx context.Context, bearer, orgID string) (string, bool) {
	body, status, err := doOpenCodeQuotaHTTP(
		ctx, http.MethodGet, openCodeConsoleBillingURL, openCodeAuthHeaders(bearer, orgID, false),
	)
	if err != nil || status < 200 || status >= 300 {
		return "", false
	}
	var payload struct {
		AvailableMicroCents any `json:"availableMicroCents"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return "", false
	}
	micro, ok := parseJSONNumber(payload.AvailableMicroCents)
	if !ok || micro < 0 {
		return "", false
	}
	usd := micro / openCodeMicroCentsPerDollar
	return fmt.Sprintf("$%.2f", usd), true
}

// tryConsoleGoWindows attempts the Console-credential path. done reports
// whether the result is definitive (no API-key fallback needed).
func tryConsoleGoWindows(
	ctx context.Context,
	consoleCred openCodeConsoleCredential,
	apiKey openCodeAPIKeyCredential,
) (windows []QuotaWindow, note string, done bool) {
	if openCodeConsoleSignInExpired(consoleCred.Expires) {
		if apiKey.Key == "" {
			return nil, "OpenCode Console sign-in expired", true
		}
		return nil, "", false
	}
	body, status, err := fetchConsoleGoStatus(ctx, consoleCred.Access, consoleCred.OrgID)
	if err == nil && status >= 200 && status < 300 {
		windows, note := parseConsoleGoStatusJSON(body)
		if len(windows) == 0 {
			return nil, "", false
		}
		if balance, ok := fetchConsoleBilling(ctx, consoleCred.Access, consoleCred.OrgID); ok {
			windows = append(windows, QuotaWindow{
				Label:      "Credit balance",
				ValueLabel: balance,
			})
		}
		return windows, note, true
	}
	if apiKey.Key != "" {
		return nil, "", false
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return nil, "OpenCode Console sign-in expired", true
	}
	if err != nil {
		return nil, err.Error(), true
	}
	return nil, fmt.Sprintf("OpenCode Console Go status HTTP %d", status), true
}

func fetchOpenCodeGoWindows(
	ctx context.Context,
	consoleCred openCodeConsoleCredential,
	apiKey openCodeAPIKeyCredential,
) ([]QuotaWindow, string) {
	if windows, ok := fetchOpenCodeGoWindowsFromCLI(ctx); ok && len(windows) > 0 {
		return windows, ""
	}
	if consoleCred.Access != "" {
		if windows, note, done := tryConsoleGoWindows(ctx, consoleCred, apiKey); done {
			return windows, note
		}
	}

	if apiKey.Key == "" {
		return nil, "OpenCode Go not configured"
	}

	body, status, err := fetchConsoleGoStatus(ctx, apiKey.Key, "")
	if err == nil && status >= 200 && status < 300 {
		if windows, note := parseConsoleGoStatusJSON(body); len(windows) > 0 {
			return windows, note
		}
	} else if err == nil && (status == http.StatusUnauthorized || status == http.StatusForbidden) &&
		openCodeResponseAPIKeyExpired(body) {
		return nil, openCodeGoExpiredKeyNote
	}

	body, status, err = fetchZenGoUsage(ctx, apiKey.Key)
	if err != nil {
		return nil, err.Error()
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return nil, openCodeQuotaHTTPAuthNote(body, openCodeGoExpiredKeyNote, "OpenCode Go authentication failed")
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Sprintf("OpenCode Go usage API HTTP %d", status)
	}
	return parseZenGoUsageJSON(body)
}

type zenModelPage struct {
	Requests  int
	PageCount int
}

func parseZenModelPage(body []byte) (zenModelPage, bool) {
	var payload struct {
		PageInfo struct {
			PageCount any `json:"pageCount"`
		} `json:"pageInfo"`
		Items []struct {
			TotalRequests any    `json:"totalRequests"`
			Provider      string `json:"provider"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return zenModelPage{}, false
	}
	pageCount := 1
	if pc, ok := parseJSONNumber(payload.PageInfo.PageCount); ok && pc >= 1 {
		pageCount = int(pc)
	} else if len(payload.Items) >= openCodeZenModelPageSize {
		return zenModelPage{}, false
	}
	total := 0
	for _, item := range payload.Items {
		if strings.TrimSpace(item.Provider) != "opencode" {
			continue
		}
		n, ok := parseJSONNumber(item.TotalRequests)
		if !ok || n < 0 {
			continue
		}
		total += int(n)
	}
	return zenModelPage{Requests: total, PageCount: pageCount}, true
}

func fetchZenModelsRange(ctx context.Context, bearer, orgID, rangeLabel string) (int, error) {
	total := 0
	for page := 1; page <= 32; page++ {
		url := fmt.Sprintf("%s/usage/models?range=%s&page=%d&pageSize=%d",
			openCodeConsoleAPIBase, rangeLabel, page, openCodeZenModelPageSize)
		body, status, err := doOpenCodeQuotaHTTP(ctx, http.MethodGet, url, openCodeAuthHeaders(bearer, orgID, true))
		if err != nil {
			return 0, err
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return 0, fmt.Errorf("%s",
				openCodeQuotaHTTPAuthNote(body, openCodeZenExpiredKeyNote, "OpenCode Zen authentication failed"))
		}
		if status < 200 || status >= 300 {
			return 0, fmt.Errorf("OpenCode Zen usage API HTTP %d", status)
		}
		parsed, ok := parseZenModelPage(body)
		if !ok {
			return 0, fmt.Errorf("OpenCode Zen usage data could not be parsed")
		}
		total += parsed.Requests
		if page >= parsed.PageCount {
			break
		}
	}
	return total, nil
}

func zenRequestLabel(n int) string {
	if n == 1 {
		return "1 request"
	}
	return fmt.Sprintf("%d requests", n)
}

func fetchOpenCodeZenWindows(ctx context.Context, bearer, orgID string) ([]QuotaWindow, string) {
	ranges := []struct {
		label    string
		rangeKey string
	}{
		{"Daily", "24h"},
		{"Weekly", "7d"},
		{"Monthly", "30d"},
	}
	var windows []QuotaWindow
	for _, r := range ranges {
		count, err := fetchZenModelsRange(ctx, bearer, orgID, r.rangeKey)
		if err != nil {
			return windows, err.Error()
		}
		windows = append(windows, QuotaWindow{
			Label:      r.label,
			ValueLabel: zenRequestLabel(count),
		})
	}
	return windows, ""
}

func openCodeGoConfigured(auth map[string]opencodeAuthEntry) bool {
	if _, ok := resolveOpenCodeConsoleCredential(auth); ok {
		return true
	}
	_, ok := resolveOpenCodeGoAPIKey(auth)
	return ok
}

func openCodeZenConfigured(auth map[string]opencodeAuthEntry) bool {
	_, _, ok := resolveOpenCodeZenBearer(auth)
	return ok
}

func hasNonZeroZenRequests(windows []QuotaWindow) bool {
	for _, w := range windows {
		v := strings.TrimSpace(w.ValueLabel)
		if v != "" && !strings.HasPrefix(v, "0 ") {
			return true
		}
	}
	return false
}

func probeOpenCodeGoQuotaNative(ctx context.Context, auth map[string]opencodeAuthEntry) (QuotaProvider, bool) {
	if auth == nil || !openCodeGoConfigured(auth) {
		return QuotaProvider{}, false
	}
	consoleCred, _ := resolveOpenCodeConsoleCredential(auth)
	apiKey, _ := resolveOpenCodeGoAPIKey(auth)
	windows, _ := fetchOpenCodeGoWindows(ctx, consoleCred, apiKey)
	if len(windows) == 0 {
		return QuotaProvider{}, false
	}
	return QuotaProvider{
		ID:        "opencode-go",
		Name:      "OpenCode Go",
		Supported: true,
		Windows:   windows,
	}, true
}

func probeOpenCodeZenQuotaNative(ctx context.Context, auth map[string]opencodeAuthEntry) (QuotaProvider, bool) {
	if auth == nil || !openCodeZenConfigured(auth) {
		return QuotaProvider{}, false
	}
	bearer, orgID, _ := resolveOpenCodeZenBearer(auth)
	windows, note := fetchOpenCodeZenWindows(ctx, bearer, orgID)
	if note != "" || len(windows) == 0 || !hasNonZeroZenRequests(windows) {
		return QuotaProvider{}, false
	}
	return QuotaProvider{
		ID:        "opencode-zen",
		Name:      "OpenCode Zen",
		Supported: true,
		Windows:   windows,
	}, true
}
