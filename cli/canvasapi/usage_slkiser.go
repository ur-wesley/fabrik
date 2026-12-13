package canvasapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	osexec "os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

// QuotaWindow is one live quota meter for a supported plan provider.
type QuotaWindow struct {
	Label       string `json:"label"`
	ResetsAt    string `json:"resets_at,omitempty"`
	ValueLabel  string `json:"value_label,omitempty"`
	PercentLeft int    `json:"percent_left"`
	// WindowSeconds is the window length in seconds, 0 when unknown.
	WindowSeconds int64 `json:"window_seconds,omitempty"`
}

// inferQuotaWindowSeconds maps a well-known window label to its duration in seconds.
// It returns 0 for labels without a time-based meaning (credits, requests, etc.).
func inferQuotaWindowSeconds(label string) int64 {
	l := strings.ToLower(label)
	switch {
	case strings.Contains(l, "5h"):
		return 5 * 3600
	case strings.Contains(l, "weekly"), strings.Contains(l, "wk"), strings.Contains(l, "7d"):
		return 7 * 86400
	case strings.Contains(l, "monthly"):
		return 30 * 86400
	case strings.Contains(l, "daily"):
		return 86400
	default:
		return 0
	}
}

// applyInferredQuotaWindowSeconds fills WindowSeconds from the label when a probe did not set it.
func applyInferredQuotaWindowSeconds(windows []QuotaWindow) {
	for i := range windows {
		if windows[i].WindowSeconds == 0 {
			windows[i].WindowSeconds = inferQuotaWindowSeconds(windows[i].Label)
		}
	}
}

// QuotaProvider groups live quota windows and status for one supported provider.
type QuotaProvider struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Note      string        `json:"note,omitempty"`
	Windows   []QuotaWindow `json:"windows"`
	Supported bool          `json:"supported"`
	// AuthExpired is set when the provider rejected or pre-empted the stored
	// credentials as expired. Fabrik never refreshes tokens itself.
	AuthExpired bool `json:"auth_expired,omitempty"`
	// Stale is set when Windows are the last successful snapshot, not a fresh probe.
	Stale bool `json:"stale,omitempty"`
}

// Overridable URLs for httptest unit tests.
//
//nolint:gochecknoglobals // endpoint URLs are overridable in tests, intentionally package-level.
var (
	copilotInternalUserURL    = "https://api.github.com/copilot_internal/user"
	minimaxIntlQuotaURL       = "https://api.minimax.io/v1/api/openplatform/coding_plan/remains"
	minimaxChinaQuotaURL      = "https://api.minimaxi.com/v1/token_plan/remains"
	openaiUsageURL            = "https://chatgpt.com/backend-api/wham/usage"
	anthropicUsageURL         = "https://api.anthropic.com/api/oauth/usage"
	zaiQuotaURL               = "https://api.z.ai/api/monitor/usage/quota/limit"
	zhipuQuotaURL             = "https://bigmodel.cn/api/monitor/usage/quota/limit"
	kimiUsageURL              = "https://api.kimi.com/coding/v1/usages"
	mistralBudgetURL          = "https://api.mistral.ai/v1/billing/budget"
	syntheticQuotaURL         = "https://api.synthetic.new/v2/quotas"
	chutesQuotaURL            = "https://api.chutes.ai/users/me/quota_usage/me"
	antigravityFetchModelsURL = "https://daily-cloudcode-pa.googleapis.com/v1internal:fetchAvailableModels"
)

type opencodeAuthEntry struct {
	Type      string          `json:"type"`
	Access    string          `json:"access"`
	Refresh   string          `json:"refresh"`
	Key       string          `json:"key"`
	AccountID string          `json:"accountId"`
	Server    string          `json:"server"`
	OrgID     string          `json:"orgID"`
	Metadata  json.RawMessage `json:"metadata"`
	Expires   int64           `json:"expires"`
}

func opencodeAuthFilePaths() []string {
	if p := strings.TrimSpace(os.Getenv("FABRIK_OPENCODE_AUTH_FILE")); p != "" {
		return []string{p}
	}
	var paths []string
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		paths = append(paths, filepath.Join(xdg, "opencode", "auth.json"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".local", "share", "opencode", "auth.json"))
		if runtime.GOOS == "darwin" {
			paths = append(paths, filepath.Join(home, "Library", "Application Support", "opencode", "auth.json"))
		}
	}
	if runtime.GOOS == "windows" {
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			paths = append(paths, filepath.Join(appData, "opencode", "auth.json"))
		}
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			paths = append(paths, filepath.Join(localAppData, "opencode", "auth.json"))
		}
	}
	return paths
}

func opencodeDBFilePaths() []string {
	if p := strings.TrimSpace(os.Getenv("FABRIK_OPENCODE_DB_FILE")); p != "" {
		return []string{p}
	}
	// Keep auth.json-only unit tests isolated from the host OpenCode SQLite DB.
	if strings.TrimSpace(os.Getenv("FABRIK_OPENCODE_AUTH_FILE")) != "" {
		return nil
	}
	var paths []string
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		paths = append(paths, filepath.Join(xdg, "opencode", "opencode.db"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".local", "share", "opencode", "opencode.db"))
		if runtime.GOOS == "darwin" {
			paths = append(paths, filepath.Join(home, "Library", "Application Support", "opencode", "opencode.db"))
		}
	}
	if runtime.GOOS == "windows" {
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			paths = append(paths, filepath.Join(appData, "opencode", "opencode.db"))
		}
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			paths = append(paths, filepath.Join(localAppData, "opencode", "opencode.db"))
		}
	}
	return paths
}

func readOpenCodeDBCredentials(ctx context.Context, out map[string]opencodeAuthEntry) {
	for _, p := range opencodeDBFilePaths() {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		db, err := sql.Open("sqlite", p)
		if err != nil {
			continue
		}
		db.SetMaxOpenConns(1)
		if _, perr := db.ExecContext(ctx, "PRAGMA query_only = ON"); perr != nil {
			closeQuietly(db)
			continue
		}
		if _, perr := db.ExecContext(ctx, "PRAGMA busy_timeout = 2000"); perr != nil {
			closeQuietly(db)
			continue
		}
		rows, err := db.QueryContext(ctx, `SELECT integration_id, value FROM credential `+
			`WHERE integration_id IS NOT NULL AND integration_id != '' `+
			`AND (active IS NULL OR active = 1) ORDER BY time_updated ASC`)
		if err != nil {
			closeQuietly(db)
			continue
		}
		found := false
		for rows.Next() {
			var integrationID, valJSON string
			if err := rows.Scan(&integrationID, &valJSON); err != nil {
				continue
			}
			var entry opencodeAuthEntry
			if err := json.Unmarshal([]byte(valJSON), &entry); err != nil {
				continue
			}
			id := strings.TrimSpace(integrationID)
			if id != "" {
				out[id] = entry
				found = true
			}
		}
		if rerr := rows.Err(); rerr != nil {
			closeQuietly(rows)
			closeQuietly(db)
			continue
		}
		closeQuietly(rows)
		closeQuietly(db)
		if found {
			return
		}
	}
}

// closeQuietly best-effort closes third-party credential-DB handles; query
// errors already decide control flow, so close failures are not actionable.
func closeQuietly(c io.Closer) {
	//nolint:errcheck,gosec // best-effort: see above.
	c.Close()
}

func readOpenCodeAuthMap(ctx context.Context) map[string]opencodeAuthEntry {
	merged := map[string]opencodeAuthEntry{}
	for _, p := range opencodeAuthFilePaths() {
		//nolint:gosec // G304: path comes from our own config dir listing, not user input.
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var out map[string]opencodeAuthEntry
		if err := json.Unmarshal(b, &out); err == nil && len(out) > 0 {
			for k, v := range out {
				merged[k] = v
			}
			break
		}
	}
	readOpenCodeDBCredentials(ctx, merged)
	if len(merged) == 0 {
		return nil
	}
	return merged
}

func firstNonEmptyEnv(names ...string) string {
	for _, name := range names {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
	}
	return ""
}

func firstAuthKey(auth map[string]opencodeAuthEntry, keys ...string) (opencodeAuthEntry, bool) {
	for _, k := range keys {
		if entry, ok := auth[k]; ok {
			return entry, true
		}
	}
	return opencodeAuthEntry{}, false
}

func authAPIKey(auth map[string]opencodeAuthEntry, authKeys []string, envNames []string) string {
	if v := firstNonEmptyEnv(envNames...); v != "" {
		return v
	}
	if entry, ok := firstAuthKey(auth, authKeys...); ok {
		if v := strings.TrimSpace(entry.Key); v != "" {
			return v
		}
		if v := strings.TrimSpace(entry.Access); v != "" {
			return v
		}
	}
	return ""
}

func clampPercentInt(v float64) int {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	r := int(math.Round(v))
	if r < 0 {
		return 0
	}
	if r > 100 {
		return 100
	}
	return r
}

func doQuotaHTTP(
	ctx context.Context,
	method, url string,
	bodyBytes []byte,
	headers map[string]string,
) ([]byte, int, error) {
	c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
	defer cancel()
	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequestWithContext(c, method, url, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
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

func doQuotaHTTPGet(ctx context.Context, url string, headers map[string]string) ([]byte, int, error) {
	return doQuotaHTTP(ctx, http.MethodGet, url, nil, headers)
}

func probeCopilotQuotaNative(ctx context.Context, auth map[string]opencodeAuthEntry) (QuotaProvider, bool) {
	entry, ok := firstAuthKey(auth, "github-copilot", "copilot", "copilot-chat", "github-copilot-chat")
	if !ok {
		return QuotaProvider{}, false
	}
	tok := strings.TrimSpace(entry.Access)
	if tok == "" {
		return QuotaProvider{}, false
	}
	body, status, err := doQuotaHTTPGet(ctx, copilotInternalUserURL, map[string]string{
		"Accept":               "application/vnd.github+json",
		"Authorization":        "Bearer " + tok,
		"X-GitHub-Api-Version": "2022-11-28",
		"User-Agent":           "fabrik-quota/1.0",
	})
	if err != nil || status < 200 || status >= 300 {
		return QuotaProvider{}, false
	}
	windows, _ := parseCopilotInternalUserJSON(body)
	if len(windows) == 0 {
		return QuotaProvider{}, false
	}
	return QuotaProvider{
		ID:        "copilot",
		Name:      "GitHub Copilot",
		Supported: true,
		Windows:   windows,
	}, true
}

type copilotSnapshot struct {
	PercentRemaining *float64 `json:"percent_remaining"`
	Entitlement      float64  `json:"entitlement"`
	Remaining        float64  `json:"remaining"`
	QuotaRemaining   float64  `json:"quota_remaining"`
	HasQuota         bool     `json:"has_quota"`
	Unlimited        bool     `json:"unlimited"`
}

func parseCopilotInternalUserJSON(body []byte) ([]QuotaWindow, string) {
	var payload struct {
		QuotaSnapshots    map[string]copilotSnapshot `json:"quota_snapshots"`
		CopilotPlan       string                     `json:"copilot_plan"`
		AccessTypeSKU     string                     `json:"access_type_sku"`
		QuotaResetDateUTC string                     `json:"quota_reset_date_utc"`
		QuotaResetDate    string                     `json:"quota_reset_date"`
		LimitedResetDate  string                     `json:"limited_user_reset_date"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, "Failed to parse GitHub Copilot quota response"
	}
	plan := strings.ToLower(strings.TrimSpace(payload.CopilotPlan))
	sku := strings.ToLower(strings.TrimSpace(payload.AccessTypeSKU))
	if plan == "free" || strings.HasPrefix(sku, "free_") {
		return nil, "Copilot Free tier (no paid plan)"
	}
	resetAt := normalizeCopilotResetISO(payload.QuotaResetDateUTC)
	if resetAt == "" {
		resetAt = normalizeCopilotResetISO(payload.QuotaResetDate)
	}
	if resetAt == "" {
		resetAt = normalizeCopilotResetISO(payload.LimitedResetDate)
	}
	ordered := []struct {
		key   string
		label string
	}{
		{key: "premium_interactions", label: "Premium requests"},
		{key: "chat", label: "Chat"},
		{key: "completions", label: "Completions"},
	}
	var windows []QuotaWindow
	for _, spec := range ordered {
		snap, ok := payload.QuotaSnapshots[spec.key]
		if !ok {
			continue
		}
		if !snap.Unlimited && !snap.HasQuota && snap.Entitlement <= 0 {
			continue
		}
		pctLeft := 100
		if !snap.Unlimited {
			if snap.PercentRemaining != nil {
				pctLeft = clampPercentInt(*snap.PercentRemaining)
			} else if snap.Entitlement > 0 {
				rem := snap.Remaining
				if rem == 0 && snap.QuotaRemaining > 0 {
					rem = snap.QuotaRemaining
				}
				pctLeft = clampPercentInt((rem / snap.Entitlement) * 100)
			}
		}
		windows = append(windows, QuotaWindow{
			Label:       spec.label,
			PercentLeft: pctLeft,
			ResetsAt:    resetAt,
		})
	}
	if len(windows) == 0 {
		return nil, "No active Copilot quota snapshots"
	}
	return windows, ""
}

func normalizeCopilotResetISO(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if len(raw) == 10 && raw[4] == '-' && raw[7] == '-' {
		return raw + "T00:00:00Z"
	}
	return raw
}

func probeMiniMaxQuotaNative(ctx context.Context, auth map[string]opencodeAuthEntry, china bool) (QuotaProvider, bool) {
	id := "minimax-coding-plan"
	name := "MiniMax Coding Plan"
	url := minimaxIntlQuotaURL
	authKeys := []string{"minimax-coding-plan", "minimax"}
	envNames := []string{"MINIMAX_CODING_PLAN_API_KEY", "MINIMAX_API_KEY"}
	if china {
		id = "minimax-china-coding-plan"
		name = "MiniMax Coding Plan (CN)"
		url = minimaxChinaQuotaURL
		authKeys = []string{"minimax-china-coding-plan", "minimax-cn-coding-plan", "minimax-cn"}
		envNames = []string{"MINIMAX_CHINA_CODING_PLAN_API_KEY"}
	}
	key := authAPIKey(auth, authKeys, envNames)
	if key == "" {
		return QuotaProvider{}, false
	}
	body, status, err := doQuotaHTTPGet(ctx, url, map[string]string{
		"Authorization": "Bearer " + key,
		"User-Agent":    "fabrik-quota/1.0",
	})
	if err != nil || status < 200 || status >= 300 {
		return QuotaProvider{}, false
	}
	windows, _ := parseMiniMaxQuotaJSON(body, china)
	if len(windows) == 0 {
		return QuotaProvider{}, false
	}
	return QuotaProvider{ID: id, Name: name, Supported: true, Windows: windows}, true
}

func parseMiniMaxQuotaJSON(body []byte, countIsUsed bool) ([]QuotaWindow, string) {
	var payload struct {
		BaseResp struct {
			StatusMsg  string `json:"status_msg"`
			StatusCode int    `json:"status_code"`
		} `json:"base_resp"`
		ModelRemains []struct {
			ModelName            string `json:"model_name"`
			CurrentIntervalTotal int    `json:"current_interval_total_count"`
			CurrentIntervalCount int    `json:"current_interval_usage_count"`
			RemainsTimeMs        int64  `json:"remains_time"`
			CurrentWeeklyTotal   int    `json:"current_weekly_total_count"`
			CurrentWeeklyCount   int    `json:"current_weekly_usage_count"`
			WeeklyRemainsTimeMs  int64  `json:"weekly_remains_time"`
		} `json:"model_remains"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, "Failed to parse MiniMax quota response"
	}
	if payload.BaseResp.StatusCode != 0 {
		msg := strings.TrimSpace(payload.BaseResp.StatusMsg)
		if msg == "" {
			msg = fmt.Sprintf("MiniMax status %d", payload.BaseResp.StatusCode)
		}
		return nil, msg
	}
	for _, m := range payload.ModelRemains {
		lower := strings.ToLower(strings.TrimSpace(m.ModelName))
		if !strings.HasPrefix(lower, "minimax-m") {
			continue
		}
		var windows []QuotaWindow
		if m.CurrentIntervalTotal > 0 {
			rem := m.CurrentIntervalCount
			if countIsUsed {
				rem = m.CurrentIntervalTotal - m.CurrentIntervalCount
			}
			windows = append(windows, QuotaWindow{
				Label:       "5h",
				PercentLeft: clampPercentInt((float64(rem) / float64(m.CurrentIntervalTotal)) * 100),
				ResetsAt:    msOffsetToISO(m.RemainsTimeMs),
			})
		}
		if m.CurrentWeeklyTotal > 0 {
			rem := m.CurrentWeeklyCount
			if countIsUsed {
				rem = m.CurrentWeeklyTotal - m.CurrentWeeklyCount
			}
			windows = append(windows, QuotaWindow{
				Label:       "Weekly",
				PercentLeft: clampPercentInt((float64(rem) / float64(m.CurrentWeeklyTotal)) * 100),
				ResetsAt:    msOffsetToISO(m.WeeklyRemainsTimeMs),
			})
		}
		if len(windows) > 0 {
			return windows, ""
		}
	}
	return nil, "No MiniMax coding plan quota windows"
}

func msOffsetToISO(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.Now().UTC().Add(time.Duration(ms) * time.Millisecond).Format(time.RFC3339)
}

func extractChatGPTAccountIDFromJWT(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Auth struct {
			AccountID string `json:"chatgpt_account_id"`
		} `json:"https://api.openai.com/auth"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil {
		return ""
	}
	return strings.TrimSpace(claims.Auth.AccountID)
}

func probeOpenAIQuotaNative(ctx context.Context, auth map[string]opencodeAuthEntry) (QuotaProvider, bool) {
	var found *opencodeAuthEntry
	for _, k := range []string{"openai", "codex", "chatgpt"} {
		if e, ok := auth[k]; ok && e.Type == "oauth" && strings.TrimSpace(e.Access) != "" {
			copyE := e
			found = &copyE
			break
		}
	}
	if found == nil {
		return QuotaProvider{}, false
	}
	if found.Expires > 0 && found.Expires < time.Now().UnixMilli() {
		return QuotaProvider{}, false
	}
	headers := map[string]string{
		"Authorization": "Bearer " + strings.TrimSpace(found.Access),
		"User-Agent":    "fabrik-quota/1.0",
	}
	acctID := extractChatGPTAccountIDFromJWT(found.Access)
	if acctID == "" {
		acctID = strings.TrimSpace(found.AccountID)
	}
	if acctID != "" {
		headers["ChatGPT-Account-Id"] = acctID
	}
	body, status, err := doQuotaHTTPGet(ctx, openaiUsageURL, headers)
	if err != nil || status < 200 || status >= 300 {
		return QuotaProvider{}, false
	}
	windows, _ := parseOpenAIUsageJSON(body)
	if len(windows) == 0 {
		return QuotaProvider{}, false
	}
	return QuotaProvider{ID: "openai", Name: "OpenAI", Supported: true, Windows: windows}, true
}

type openaiRateWindow struct {
	UsedPercent        float64 `json:"used_percent"`
	ResetAt            int64   `json:"reset_at"`
	ResetAfterSeconds  int64   `json:"reset_after_seconds"`
	LimitWindowSeconds int64   `json:"limit_window_seconds"`
}

func (w openaiRateWindow) resetISO() string {
	if w.ResetAt > 0 {
		return time.Unix(w.ResetAt, 0).UTC().Format(time.RFC3339)
	}
	if w.ResetAfterSeconds > 0 {
		return time.Now().UTC().Add(time.Duration(w.ResetAfterSeconds) * time.Second).Format(time.RFC3339)
	}
	return ""
}

func parseOpenAIUsageJSON(body []byte) ([]QuotaWindow, string) {
	var payload struct {
		RateLimit struct {
			PrimaryWindow   *openaiRateWindow `json:"primary_window"`
			SecondaryWindow *openaiRateWindow `json:"secondary_window"`
		} `json:"rate_limit"`
		CodeReviewRateLimit struct {
			PrimaryWindow *openaiRateWindow `json:"primary_window"`
		} `json:"code_review_rate_limit"`
		PlanType string `json:"plan_type"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, "Failed to parse OpenAI usage response"
	}
	if strings.EqualFold(strings.TrimSpace(payload.PlanType), "free") {
		return nil, "OpenAI Free tier (no active plan)"
	}
	var windows []QuotaWindow
	if p := payload.RateLimit.PrimaryWindow; p != nil {
		windows = append(windows, QuotaWindow{
			Label: "5h", PercentLeft: clampPercentInt(100 - p.UsedPercent), ResetsAt: p.resetISO(),
			WindowSeconds: p.LimitWindowSeconds,
		})
	}
	if s := payload.RateLimit.SecondaryWindow; s != nil {
		windows = append(windows, QuotaWindow{
			Label: "Weekly", PercentLeft: clampPercentInt(100 - s.UsedPercent), ResetsAt: s.resetISO(),
			WindowSeconds: s.LimitWindowSeconds,
		})
	}
	if c := payload.CodeReviewRateLimit.PrimaryWindow; c != nil {
		windows = append(windows, QuotaWindow{
			Label: "Code Review", PercentLeft: clampPercentInt(100 - c.UsedPercent), ResetsAt: c.resetISO(),
		})
	}
	if len(windows) == 0 {
		return nil, "No OpenAI quota windows"
	}
	return windows, ""
}

type claudeCredentialsInfo struct {
	AccessToken      string
	SubscriptionType string
	// RefreshToken is the OAuth refresh token, empty when the file has none.
	RefreshToken string
	// FilePath is the credentials file the token was read from, empty for
	// keychain reads (which cannot be refreshed by re-reading a file).
	FilePath string
	// ExpiresAt is the OAuth access-token expiry as unix millis, 0 when unknown.
	ExpiresAt int64
}

// claudeTokenExpired reports whether info carries a known expiry that has
// passed (with a 30s clock-skew grace). Unknown expiries never count as expired.
func claudeTokenExpired(info claudeCredentialsInfo, now time.Time) bool {
	if info.ExpiresAt <= 0 {
		return false
	}
	return now.UnixMilli()+30_000 >= info.ExpiresAt
}

// normalizeClaudeExpiresAt converts millis-epoch, seconds-epoch, numeric
// strings, or RFC3339 timestamps to unix millis. Unknown shapes return 0.
func normalizeClaudeExpiresAt(v any) int64 {
	switch t := v.(type) {
	case float64:
		return normalizeClaudeExpiresInt(int64(t))
	case float32:
		return normalizeClaudeExpiresInt(int64(t))
	case int:
		return normalizeClaudeExpiresInt(int64(t))
	case int64:
		return normalizeClaudeExpiresInt(t)
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return normalizeClaudeExpiresInt(n)
		}
		return 0
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return 0
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return normalizeClaudeExpiresInt(n)
		}
		if parsed, err := time.Parse(time.RFC3339, s); err == nil {
			return parsed.UnixMilli()
		}
		return 0
	default:
		return 0
	}
}

func normalizeClaudeExpiresInt(n int64) int64 {
	if n <= 0 {
		return 0
	}
	if n >= 1_000_000_000_000 {
		return n // millis epoch
	}
	if n >= 1_000_000_000 {
		return n * 1000 // seconds epoch
	}
	return 0
}

func parseClaudeCredentialsBytes(data []byte, sourcePath string) claudeCredentialsInfo {
	var raw struct {
		ClaudeAiOauth struct {
			ExpiresAt        any    `json:"expiresAt"`
			AccessToken      string `json:"accessToken"`
			SubscriptionType string `json:"subscriptionType"`
			RefreshToken     string `json:"refreshToken"`
		} `json:"claudeAiOauth"`
		OAuth struct {
			ExpiresAt        any    `json:"expiresAt"`
			AccessToken      string `json:"accessToken"`
			SubscriptionType string `json:"subscriptionType"`
			RefreshToken     string `json:"refreshToken"`
		} `json:"oauth"`
		ExpiresAt        any    `json:"expiresAt"`
		ExpiresAtAlt     any    `json:"expires_at"`
		AccessToken      string `json:"accessToken"`
		SubscriptionType string `json:"subscriptionType"`
		RefreshToken     string `json:"refreshToken"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return claudeCredentialsInfo{}
	}
	sub := strings.TrimSpace(raw.ClaudeAiOauth.SubscriptionType)
	if sub == "" {
		sub = strings.TrimSpace(raw.OAuth.SubscriptionType)
	}
	if sub == "" {
		sub = strings.TrimSpace(raw.SubscriptionType)
	}
	expiry := normalizeClaudeExpiresAt(raw.ClaudeAiOauth.ExpiresAt)
	if expiry == 0 {
		expiry = normalizeClaudeExpiresAt(raw.OAuth.ExpiresAt)
	}
	if expiry == 0 {
		expiry = normalizeClaudeExpiresAt(raw.ExpiresAt)
	}
	if expiry == 0 {
		expiry = normalizeClaudeExpiresAt(raw.ExpiresAtAlt)
	}
	refresh := strings.TrimSpace(raw.ClaudeAiOauth.RefreshToken)
	if refresh == "" {
		refresh = strings.TrimSpace(raw.OAuth.RefreshToken)
	}
	if refresh == "" {
		refresh = strings.TrimSpace(raw.RefreshToken)
	}
	for _, s := range []string{raw.ClaudeAiOauth.AccessToken, raw.OAuth.AccessToken, raw.AccessToken} {
		if t := strings.TrimSpace(s); t != "" {
			return claudeCredentialsInfo{
				AccessToken: t, SubscriptionType: sub,
				ExpiresAt: expiry, RefreshToken: refresh, FilePath: sourcePath,
			}
		}
	}
	return claudeCredentialsInfo{}
}

func readClaudeCredentialsInfo(path string) claudeCredentialsInfo {
	//nolint:gosec // G304: path comes from our own auth-file config, not user input.
	b, err := os.ReadFile(path)
	if err != nil {
		return claudeCredentialsInfo{}
	}
	return parseClaudeCredentialsBytes(b, path)
}

// readClaudeKeychainCredentials falls back to the macOS Keychain entry that
// Claude Code uses when the token is not on disk. Other platforms return false.
func readClaudeKeychainCredentials(ctx context.Context) (claudeCredentialsInfo, bool) {
	if runtime.GOOS != "darwin" {
		return claudeCredentialsInfo{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	//nolint:gosec // G204: fixed security-tool invocation for the Claude Code keychain entry.
	cmd := osexec.CommandContext(ctx, "security", "find-generic-password", "-s", "Claude Code-credentials", "-w")
	exec.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return claudeCredentialsInfo{}, false
	}
	info := parseClaudeCredentialsBytes([]byte(strings.TrimSpace(string(out))), "")
	if info.AccessToken == "" {
		return claudeCredentialsInfo{}, false
	}
	return info, true
}

func readClaudeOAuthInfoForSources(
	ctx context.Context,
	auth map[string]opencodeAuthEntry,
	allowClaudeCLI, allowOpenCodeAuth bool,
) claudeCredentialsInfo {
	if allowClaudeCLI {
		if info, ok := readClaudeCLICredentials(ctx); ok {
			return info
		}
	}
	if allowOpenCodeAuth {
		if e, ok := auth["anthropic"]; ok && e.Type == "oauth" {
			return claudeCredentialsInfo{AccessToken: strings.TrimSpace(e.Access)}
		}
	}
	return claudeCredentialsInfo{}
}

// readClaudeCLICredentials reads the Claude CLI credentials file from the
// explicit env override, CLAUDE_CONFIG_DIR, or the default ~/.claude location,
// with a macOS Keychain fallback when no file yields a token.
func readClaudeCLICredentials(ctx context.Context) (claudeCredentialsInfo, bool) {
	if p := strings.TrimSpace(os.Getenv("FABRIK_CLAUDE_CREDENTIALS_FILE")); p != "" {
		if info := readClaudeCredentialsInfo(p); info.AccessToken != "" {
			return info, true
		}
		return claudeCredentialsInfo{}, false
	}
	var candidates []string
	if dir := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); dir != "" {
		dir = filepath.Clean(dir)
		//nolint:gosec // G703: CLAUDE_CONFIG_DIR is the operator's explicit config path, honored by design.
		if info, err := os.Stat(dir); err == nil && !info.IsDir() {
			candidates = append(candidates, dir)
		} else {
			candidates = append(candidates, filepath.Join(dir, ".credentials.json"))
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".claude", ".credentials.json"))
	}
	for _, p := range candidates {
		if info := readClaudeCredentialsInfo(p); info.AccessToken != "" {
			return info, true
		}
	}
	if info, ok := readClaudeKeychainCredentials(ctx); ok {
		return info, true
	}
	return claudeCredentialsInfo{}, false
}

// anthropicOAuthTokenAvailable reports whether any readable OAuth token exists
// for Anthropic, independent of provider enablement or auth-status shape.
func anthropicOAuthTokenAvailable(ctx context.Context, auth map[string]opencodeAuthEntry) bool {
	if info, ok := readClaudeCLICredentials(ctx); ok && info.AccessToken != "" {
		return true
	}
	if e, ok := auth["anthropic"]; ok && e.Type == "oauth" && strings.TrimSpace(e.Access) != "" {
		return true
	}
	return false
}

func anthropicQuotaHeaders(token string) map[string]string {
	return map[string]string{
		"Authorization":  "Bearer " + token,
		"anthropic-beta": "oauth-2025-04-20",
		"User-Agent":     "fabrik-quota/1.0",
	}
}

func probeAnthropicQuotaNative(
	ctx context.Context,
	auth map[string]opencodeAuthEntry,
	allowClaudeCLI, allowOpenCodeAuth bool,
) (QuotaProvider, bool) {
	info := readClaudeOAuthInfoForSources(ctx, auth, allowClaudeCLI, allowOpenCodeAuth)
	if info.AccessToken == "" {
		return QuotaProvider{
			ID: "anthropic", Name: "Anthropic",
			Supported: false, Note: "no credentials",
		}, true
	}
	if strings.EqualFold(info.SubscriptionType, "free") {
		return QuotaProvider{}, false
	}
	if claudeTokenExpired(info, time.Now()) {
		return anthropicAuthExpiredQuota(), true
	}
	body, status, err := doQuotaHTTPGet(ctx, anthropicUsageURL, anthropicQuotaHeaders(info.AccessToken))
	if err != nil {
		return QuotaProvider{
			ID: "anthropic", Name: "Anthropic",
			Supported: false, Note: "request failed",
		}, true
	}
	if status == http.StatusUnauthorized {
		return anthropicAuthExpiredQuota(), true
	}
	if status < 200 || status >= 300 {
		return QuotaProvider{
			ID: "anthropic", Name: "Anthropic",
			Supported: false, Note: fmt.Sprintf("HTTP %d", status),
		}, true
	}
	windows, note := parseAnthropicUsageJSON(body)
	if len(windows) == 0 {
		if strings.TrimSpace(note) == "" {
			note = "unexpected response"
		}
		return QuotaProvider{
			ID: "anthropic", Name: "Anthropic",
			Supported: false, Note: note,
		}, true
	}
	lastGoodAnthropic.set(windows)
	return QuotaProvider{ID: "anthropic", Name: "Anthropic", Supported: true, Windows: windows}, true
}

// lastGoodAnthropicQuota holds the most recent successful Anthropic windows so
// an expired-token state can still show the last known numbers, marked stale.
type lastGoodAnthropicQuota struct {
	windows []QuotaWindow
	mu      sync.Mutex
}

//nolint:gochecknoglobals // process-wide last-good snapshot shared across probes by design.
var lastGoodAnthropic lastGoodAnthropicQuota

func (l *lastGoodAnthropicQuota) set(windows []QuotaWindow) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.windows = append([]QuotaWindow(nil), windows...)
}

func (l *lastGoodAnthropicQuota) get() []QuotaWindow {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.windows) == 0 {
		return nil
	}
	return append([]QuotaWindow(nil), l.windows...)
}

// resetLastGoodAnthropicQuota clears the last-good Anthropic snapshot. Tests only.
func resetLastGoodAnthropicQuota() {
	lastGoodAnthropic.set(nil)
}

// anthropicAuthExpiredQuota reports an expired Claude session. When a previous
// successful snapshot exists it is returned as stale data.
func anthropicAuthExpiredQuota() QuotaProvider {
	q := QuotaProvider{
		ID: "anthropic", Name: "Anthropic", Supported: true, AuthExpired: true,
		Note: "Session expired — open Claude Code to refresh",
	}
	if windows := lastGoodAnthropic.get(); len(windows) > 0 {
		q.Windows = windows
		q.Stale = true
	}
	return q
}

type anthropicQuotaWindow struct {
	Utilization *float64 `json:"utilization"`
	ResetsAt    string   `json:"resets_at"`
}

func parseAnthropicUsageJSON(body []byte) ([]QuotaWindow, string) {
	var payload struct {
		FiveHour       *anthropicQuotaWindow `json:"five_hour"`
		SevenDay       *anthropicQuotaWindow `json:"seven_day"`
		SevenDaySonnet *anthropicQuotaWindow `json:"seven_day_sonnet"`
		SevenDayOpus   *anthropicQuotaWindow `json:"seven_day_opus"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, "Failed to parse Anthropic usage response"
	}
	specs := []struct {
		w     *anthropicQuotaWindow
		label string
	}{
		{label: "5h", w: payload.FiveHour},
		{label: "Weekly", w: payload.SevenDay},
		{label: "Weekly Sonnet", w: payload.SevenDaySonnet},
		{label: "Weekly Opus", w: payload.SevenDayOpus},
	}
	var windows []QuotaWindow
	for _, s := range specs {
		if s.w == nil || s.w.Utilization == nil {
			continue
		}
		windows = append(windows, QuotaWindow{
			Label:       s.label,
			PercentLeft: clampPercentInt(100 - *s.w.Utilization),
			ResetsAt:    strings.TrimSpace(s.w.ResetsAt),
		})
	}
	if len(windows) == 0 {
		return nil, "No Anthropic quota windows"
	}
	return windows, ""
}

func probeZaiOrZhipuNative(ctx context.Context, auth map[string]opencodeAuthEntry, zhipu bool) (QuotaProvider, bool) {
	id, name, url := "zai", "Z.ai", zaiQuotaURL
	authKeys := []string{"zai-coding-plan", "zai"}
	envNames := []string{"ZAI_API_KEY", "ZAI_CODING_PLAN_API_KEY"}
	if zhipu {
		id, name, url = "zhipu", "Zhipu", zhipuQuotaURL
		authKeys = []string{"zhipu-coding-plan", "zhipu"}
		envNames = []string{"ZHIPU_API_KEY"}
	}
	key := authAPIKey(auth, authKeys, envNames)
	if key == "" {
		return QuotaProvider{}, false
	}
	body, status, err := doQuotaHTTPGet(ctx, url, map[string]string{
		"Authorization": key,
		"Content-Type":  "application/json",
		"User-Agent":    "fabrik-quota/1.0",
	})
	if err != nil || status < 200 || status >= 300 {
		return QuotaProvider{}, false
	}
	var payload struct {
		Data struct {
			Limits []struct {
				Type          string  `json:"type"`
				Unit          int     `json:"unit"`
				Percentage    float64 `json:"percentage"`
				NextResetTime int64   `json:"nextResetTime"`
			} `json:"limits"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return QuotaProvider{}, false
	}
	var windows []QuotaWindow
	for _, l := range payload.Data.Limits {
		label := ""
		switch {
		case l.Type == "TOKENS_LIMIT" && l.Unit == 3:
			label = "5h"
		case l.Type == "TOKENS_LIMIT" && l.Unit == 6:
			label = "Weekly"
		case l.Type == "TIME_LIMIT":
			label = "MCP"
		default:
			continue
		}
		var resetISO string
		if l.NextResetTime > 0 {
			resetISO = time.UnixMilli(l.NextResetTime).UTC().Format(time.RFC3339)
		}
		windows = append(windows, QuotaWindow{
			Label:       label,
			PercentLeft: clampPercentInt(100 - l.Percentage),
			ResetsAt:    resetISO,
		})
	}
	if len(windows) == 0 {
		return QuotaProvider{}, false
	}
	return QuotaProvider{ID: id, Name: name, Supported: true, Windows: windows}, true
}

type mistralBudgetDetail struct {
	InitialBudget   *float64 `json:"initial_budget"`
	ResetAt         string   `json:"reset_at"`
	UsagePercentage float64  `json:"usage_percentage"`
}

func parseMistralBudgetJSON(body []byte) ([]QuotaWindow, string) {
	var payload struct {
		APIBudget  *mistralBudgetDetail `json:"api_budget"`
		VibeBudget *mistralBudgetDetail `json:"vibe_budget"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, "Failed to parse Mistral budget response"
	}
	var windows []QuotaWindow
	appendBudget := func(label string, detail *mistralBudgetDetail) {
		if detail == nil {
			return
		}
		if detail.InitialBudget != nil && *detail.InitialBudget <= 0 && detail.UsagePercentage <= 0 {
			return
		}
		windows = append(windows, QuotaWindow{
			Label:       label,
			PercentLeft: clampPercentInt(100 - detail.UsagePercentage),
			ResetsAt:    strings.TrimSpace(detail.ResetAt),
		})
	}
	appendBudget("API", payload.APIBudget)
	appendBudget("Vibe", payload.VibeBudget)
	if len(windows) == 0 {
		return nil, "No Mistral budget exposed for this account"
	}
	return windows, ""
}

func probeMistralQuotaNative(ctx context.Context, auth map[string]opencodeAuthEntry) (QuotaProvider, bool) {
	key := authAPIKey(auth, []string{"mistral"}, []string{"MISTRAL_API_KEY"})
	if key == "" {
		return QuotaProvider{}, false
	}
	body, status, err := doQuotaHTTPGet(ctx, mistralBudgetURL, map[string]string{
		"Authorization": "Bearer " + key,
		"User-Agent":    "fabrik-quota/1.0",
	})
	if err != nil || status < 200 || status >= 300 {
		return QuotaProvider{}, false
	}
	windows, _ := parseMistralBudgetJSON(body)
	if len(windows) == 0 {
		return QuotaProvider{}, false
	}
	return QuotaProvider{ID: "mistral", Name: "Mistral", Supported: true, Windows: windows}, true
}

func probeKimiNative(ctx context.Context, auth map[string]opencodeAuthEntry) (QuotaProvider, bool) {
	key := authAPIKey(auth,
		[]string{"kimi-for-coding", "kimi-code", "kimi"},
		[]string{"KIMI_API_KEY", "KIMI_CODE_API_KEY"})
	if key == "" {
		return QuotaProvider{}, false
	}
	body, status, err := doQuotaHTTPGet(ctx, kimiUsageURL, map[string]string{
		"Authorization": "Bearer " + key,
		"User-Agent":    "fabrik-quota/1.0",
	})
	if err != nil || status < 200 || status >= 300 {
		return QuotaProvider{}, false
	}
	var payload struct {
		Usage *struct {
			Reset string  `json:"reset_at"`
			Limit float64 `json:"limit"`
			Used  float64 `json:"used"`
		} `json:"usage"`
		Limits []struct {
			Detail *struct {
				Reset string  `json:"reset_at"`
				Limit float64 `json:"limit"`
				Used  float64 `json:"used"`
			} `json:"detail"`
			Name string `json:"name"`
		} `json:"limits"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return QuotaProvider{}, false
	}
	var windows []QuotaWindow
	if payload.Usage != nil && payload.Usage.Limit > 0 {
		windows = append(windows, QuotaWindow{
			Label:       "Weekly",
			PercentLeft: clampPercentInt(((payload.Usage.Limit - payload.Usage.Used) / payload.Usage.Limit) * 100),
			ResetsAt:    payload.Usage.Reset,
		})
	}
	for _, l := range payload.Limits {
		if l.Detail != nil && l.Detail.Limit > 0 {
			label := strings.TrimSpace(l.Name)
			if label == "" {
				label = "Limit"
			}
			windows = append(windows, QuotaWindow{
				Label:       label,
				PercentLeft: clampPercentInt(((l.Detail.Limit - l.Detail.Used) / l.Detail.Limit) * 100),
				ResetsAt:    l.Detail.Reset,
			})
		}
	}
	if len(windows) == 0 {
		return QuotaProvider{}, false
	}
	return QuotaProvider{ID: "kimi-for-coding", Name: "Kimi Code", Supported: true, Windows: windows}, true
}

func probeSyntheticNative(ctx context.Context, auth map[string]opencodeAuthEntry) (QuotaProvider, bool) {
	key := authAPIKey(auth, []string{"synthetic"}, []string{"SYNTHETIC_API_KEY"})
	if key == "" {
		return QuotaProvider{}, false
	}
	body, status, err := doQuotaHTTPGet(ctx, syntheticQuotaURL, map[string]string{
		"Authorization": "Bearer " + key,
		"User-Agent":    "fabrik-quota/1.0",
	})
	if err != nil || status < 200 || status >= 300 {
		return QuotaProvider{}, false
	}
	var payload struct {
		RollingFiveHourLimit *struct {
			NextTick  string  `json:"nextTickAt"`
			Max       float64 `json:"max"`
			Remaining float64 `json:"remaining"`
		} `json:"rollingFiveHourLimit"`
		WeeklyTokenLimit *struct {
			PercentRemaining *float64 `json:"percentRemaining"`
			NextTick         string   `json:"nextTickAt"`
		} `json:"weeklyTokenLimit"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return QuotaProvider{}, false
	}
	var windows []QuotaWindow
	if r := payload.RollingFiveHourLimit; r != nil && r.Max > 0 {
		windows = append(windows, QuotaWindow{
			Label:       "5h",
			PercentLeft: clampPercentInt((r.Remaining / r.Max) * 100),
			ResetsAt:    strings.TrimSpace(r.NextTick),
		})
	}
	if w := payload.WeeklyTokenLimit; w != nil && w.PercentRemaining != nil {
		windows = append(windows, QuotaWindow{
			Label:       "Weekly",
			PercentLeft: clampPercentInt(*w.PercentRemaining),
			ResetsAt:    strings.TrimSpace(w.NextTick),
		})
	}
	if len(windows) == 0 {
		return QuotaProvider{}, false
	}
	return QuotaProvider{ID: "synthetic", Name: "Synthetic", Supported: true, Windows: windows}, true
}

func probeChutesNative(ctx context.Context, auth map[string]opencodeAuthEntry) (QuotaProvider, bool) {
	key := authAPIKey(auth, []string{"chutes", "chutes-ai"}, []string{"CHUTES_API_KEY"})
	if key == "" {
		return QuotaProvider{}, false
	}
	body, status, err := doQuotaHTTPGet(ctx, chutesQuotaURL, map[string]string{
		"Authorization": "Bearer " + key,
		"User-Agent":    "fabrik-quota/1.0",
	})
	if err != nil || status < 200 || status >= 300 {
		return QuotaProvider{}, false
	}
	var payload struct {
		Used  float64 `json:"used"`
		Quota float64 `json:"quota"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.Quota <= 0 {
		return QuotaProvider{}, false
	}
	return QuotaProvider{
		ID:        "chutes",
		Name:      "Chutes",
		Supported: true,
		Windows: []QuotaWindow{{
			Label:       "Daily",
			PercentLeft: clampPercentInt(((payload.Quota - payload.Used) / payload.Quota) * 100),
		}},
	}, true
}

func findACPUsage(acpProviders []ProviderUsage, provider string) (ProviderUsage, bool) {
	for _, p := range acpProviders {
		if strings.EqualFold(p.Provider, provider) {
			return p, true
		}
	}
	return ProviderUsage{}, false
}

func isClaudeNonPlanAuth(u ProviderUsage) bool {
	tier := strings.ToLower(strings.TrimSpace(u.PlanTier))
	if tier == "free" {
		return true
	}
	if len(u.AuthProviders) > 0 && tier == "" {
		method := strings.ToLower(strings.TrimSpace(u.AuthProviders[0]))
		if method == "api_key" || method == "apikey" {
			return true
		}
	}
	return false
}

func buildCursorQuotaProvider(acpProviders []ProviderUsage) (QuotaProvider, bool) {
	p, ok := findACPUsage(acpProviders, "cursor")
	if !ok || !p.Enabled || !p.Installed || !p.Authenticated {
		return QuotaProvider{}, false
	}
	tier := strings.ToLower(strings.TrimSpace(p.PlanTier))
	if p.PlanIncludedLimitCents <= 0 && (tier == "free" || tier == "hobby") {
		return QuotaProvider{}, false
	}
	var windows []QuotaWindow
	if p.PlanTotalPercentUsed > 0 || p.PlanIncludedLimitCents > 0 {
		pctLeft := 100 - p.PlanTotalPercentUsed
		if p.PlanTotalPercentUsed == 0 && p.PlanIncludedLimitCents > 0 {
			pctLeft = (float64(p.PlanIncludedRemainingCents) / float64(p.PlanIncludedLimitCents)) * 100
		}
		windows = append(windows, QuotaWindow{
			Label:       "Included usage",
			PercentLeft: clampPercentInt(pctLeft),
			ResetsAt:    p.BillingCycleEnd,
		})
	}
	if p.PlanAutoPercentUsed > 0 {
		windows = append(windows, QuotaWindow{
			Label:       "Auto models",
			PercentLeft: clampPercentInt(100 - p.PlanAutoPercentUsed),
			ResetsAt:    p.BillingCycleEnd,
		})
	}
	if p.PlanAPIPercentUsed > 0 {
		windows = append(windows, QuotaWindow{
			Label:       "API models",
			PercentLeft: clampPercentInt(100 - p.PlanAPIPercentUsed),
			ResetsAt:    p.BillingCycleEnd,
		})
	}
	if len(windows) == 0 {
		return QuotaProvider{}, false
	}
	return QuotaProvider{
		ID:        "cursor",
		Name:      "Grok Build",
		Supported: true,
		Windows:   windows,
	}, true
}

// antigravityTokenInfo is the structured form of an Antigravity OAuth token
// blob: access token + expiry plus the id_token email and auth method used
// for account labels in usage/auth probes.
type antigravityTokenInfo struct {
	AccessToken string
	Email       string
	AuthMethod  string
	Expired     bool
}

// parseAntigravityTokenInfo extracts access_token, expiry, id_token_email and
// auth_method (top-level and nested token shapes, camelCase included) from a
// raw token blob.
func parseAntigravityTokenInfo(raw string) antigravityTokenInfo {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return antigravityTokenInfo{}
	}
	var payload antigravityTokenPayload
	if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
		return antigravityTokenInfo{}
	}
	tok, expStr := antigravityTokenAndExpiry(payload)
	if tok == "" {
		return antigravityTokenInfo{}
	}
	return antigravityTokenInfo{
		AccessToken: tok,
		Email:       antigravityTokenEmail(payload),
		AuthMethod:  antigravityTokenAuthMethod(payload),
		Expired:     antigravityExpiryPassed(expStr),
	}
}

// antigravityTokenPayload is the token-file shape Antigravity writes. Both
// snake_case and camelCase spellings exist across CLI versions, and the token
// block is absent in older files.
type antigravityTokenPayload struct {
	AccessToken      string `json:"access_token"`
	AccessTokenCamel string `json:"accessToken"`
	Expiry           string `json:"expiry"`
	ExpiryAt         string `json:"expires_at"`
	IDTokenEmail     string `json:"id_token_email"`
	IDTokenEmailAlt  string `json:"idTokenEmail"`
	Email            string `json:"email"`
	UserEmail        string `json:"user_email"`
	UserEmailCamel   string `json:"userEmail"`
	AuthMethod       string `json:"auth_method"`
	AuthMethodCamel  string `json:"authMethod"`
	IDToken          string `json:"id_token"`
	IDTokenCamel     string `json:"idToken"`
	Token            struct {
		AccessToken     string `json:"access_token"`
		AccessTokenAlt  string `json:"accessToken"`
		Expiry          string `json:"expiry"`
		ExpiryAt        string `json:"expires_at"`
		IDTokenEmail    string `json:"id_token_email"`
		IDTokenEmailAlt string `json:"idTokenEmail"`
		Email           string `json:"email"`
		AuthMethod      string `json:"auth_method"`
		AuthMethodCamel string `json:"authMethod"`
	} `json:"token"`
}

// antigravityTokenAndExpiry picks the access token and its expiry string,
// preferring the nested `token` block over the top-level aliases.
func antigravityTokenAndExpiry(p antigravityTokenPayload) (token, expiry string) {
	token = firstNonBlank(p.Token.AccessToken, p.Token.AccessTokenAlt)
	expiry = firstNonBlank(p.Token.Expiry, p.Token.ExpiryAt)
	if token == "" {
		token = p.AccessToken
		expiry = firstNonBlank(expiry, p.Expiry, p.ExpiryAt)
	}
	if token == "" {
		token = p.AccessTokenCamel
	}
	return token, expiry
}

// antigravityTokenEmail resolves the account email, falling back to the id_token
// claim when no plain email field is set.
func antigravityTokenEmail(p antigravityTokenPayload) string {
	email := firstNonBlank(p.Token.IDTokenEmail, p.Token.IDTokenEmailAlt, p.Token.Email,
		p.IDTokenEmail, p.IDTokenEmailAlt, p.Email, p.UserEmail, p.UserEmailCamel)
	if email != "" {
		return email
	}
	return emailFromAntigravityIDToken(firstNonBlank(p.IDToken, p.IDTokenCamel))
}

// antigravityTokenAuthMethod resolves the recorded auth method, preferring the
// nested `token` block.
func antigravityTokenAuthMethod(p antigravityTokenPayload) string {
	return firstNonBlank(p.Token.AuthMethod, p.Token.AuthMethodCamel, p.AuthMethod, p.AuthMethodCamel)
}

// antigravityExpiryPassed reports whether an RFC3339 expiry is at most 30s away.
func antigravityExpiryPassed(expiry string) bool {
	if expiry == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, expiry)
	if err != nil {
		return false
	}
	return time.Now().After(t.Add(-30 * time.Second))
}

// firstNonBlank returns the first trimmed value that is not empty.
func firstNonBlank(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// emailFromAntigravityIDToken best-effort decodes the email claim from a JWT
// id_token payload segment.
func emailFromAntigravityIDToken(idToken string) string {
	parts := strings.Split(strings.TrimSpace(idToken), ".")
	if len(parts) < 2 || strings.TrimSpace(parts[1]) == "" {
		return ""
	}
	seg := strings.TrimSpace(parts[1])
	decoded, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		//nolint:errcheck // fallback pad variant; empty email on failure.
		decoded, _ = base64.URLEncoding.DecodeString(seg)
		if len(decoded) == 0 {
			return ""
		}
	}
	var claims struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(decoded, &claims); err != nil {
		return ""
	}
	return strings.TrimSpace(claims.Email)
}

func parseAntigravityTokenJSON(raw string) (accessToken string, expired bool) {
	info := parseAntigravityTokenInfo(raw)
	return info.AccessToken, info.Expired
}

// antigravityDefaultTokenPath is ~/.gemini/antigravity-cli/antigravity-oauth-token.
func antigravityDefaultTokenPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".gemini", "antigravity-cli", "antigravity-oauth-token")
}

// antigravityConfiguredTokenPath reports the FABRIK_ANTIGRAVITY_AUTH_FILE
// override when set, else the default token path.
func antigravityConfiguredTokenPath() string {
	if p := strings.TrimSpace(os.Getenv("FABRIK_ANTIGRAVITY_AUTH_FILE")); p != "" {
		return p
	}
	return antigravityDefaultTokenPath()
}

// readAntigravityAuthInfo returns the token, expiry, email and auth method.
// When FABRIK_ANTIGRAVITY_AUTH_FILE is set it is the only file source (a
// missing/unreadable override means unauthenticated, never a keyring
// fallback); otherwise ~/.gemini/antigravity-cli/antigravity-oauth-token and
// then the system keyring are checked.
func readAntigravityAuthInfo(ctx context.Context) antigravityTokenInfo {
	if p := strings.TrimSpace(os.Getenv("FABRIK_ANTIGRAVITY_AUTH_FILE")); p != "" {
		//nolint:gosec // G304: path comes from explicit env config, not user input.
		if b, err := os.ReadFile(p); err == nil {
			return parseAntigravityTokenInfo(string(b))
		}
		return antigravityTokenInfo{}
	}
	if def := antigravityDefaultTokenPath(); strings.TrimSpace(def) != "" {
		//nolint:gosec // G304: default token path under the user home dir.
		if b, err := os.ReadFile(def); err == nil {
			if info := parseAntigravityTokenInfo(string(b)); info.AccessToken != "" {
				return info
			}
		}
	}
	return parseAntigravityTokenInfo(readSystemAntigravityKeyring(ctx))
}

func readAntigravityAccessToken(ctx context.Context) (string, bool) {
	info := readAntigravityAuthInfo(ctx)
	return info.AccessToken, info.Expired
}

func antigravityQuotaBucket(modelID string) string {
	id := strings.ToLower(strings.TrimSpace(modelID))
	switch {
	case strings.HasPrefix(id, "claude-") || strings.HasPrefix(id, "gpt-"):
		return "Claude / GPT-OSS"
	case strings.HasPrefix(id, "gemini-") && strings.Contains(id, "flash"):
		return "Gemini Flash"
	case strings.HasPrefix(id, "gemini-") && (strings.Contains(id, "pro") || strings.Contains(id, "hydrogen") ||
		strings.Contains(id, "neon") || strings.Contains(id, "carbon") || strings.Contains(id, "orchestrator")):
		return "Gemini Pro"
	default:
		return ""
	}
}

func parseAntigravityModelsQuotaJSON(body []byte) []QuotaWindow {
	var payload struct {
		Models map[string]struct {
			QuotaInfo *struct {
				RemainingFraction *float64 `json:"remainingFraction"`
				ResetTime         string   `json:"resetTime"`
			} `json:"quotaInfo"`
			DisplayName string `json:"displayName"`
			IsInternal  bool   `json:"isInternal"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || len(payload.Models) == 0 {
		return nil
	}
	type bucketAgg struct {
		resetTime   string
		minFraction float64
		seen        bool
	}
	buckets := map[string]*bucketAgg{}
	for id, m := range payload.Models {
		if m.IsInternal || strings.HasPrefix(strings.ToLower(id), "tab_") || strings.TrimSpace(m.DisplayName) == "" {
			continue
		}
		if m.QuotaInfo == nil || m.QuotaInfo.RemainingFraction == nil {
			continue
		}
		bucket := antigravityQuotaBucket(id)
		if bucket == "" {
			continue
		}
		frac := *m.QuotaInfo.RemainingFraction
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		reset := strings.TrimSpace(m.QuotaInfo.ResetTime)
		agg, ok := buckets[bucket]
		if !ok {
			buckets[bucket] = &bucketAgg{minFraction: frac, resetTime: reset, seen: true}
			continue
		}
		if frac < agg.minFraction {
			agg.minFraction = frac
		}
		if agg.resetTime == "" && reset != "" {
			agg.resetTime = reset
		}
	}
	ordered := []string{"Gemini Pro", "Gemini Flash", "Claude / GPT-OSS"}
	var windows []QuotaWindow
	for _, label := range ordered {
		agg, ok := buckets[label]
		if !ok || !agg.seen {
			continue
		}
		windows = append(windows, QuotaWindow{
			Label:       label,
			PercentLeft: clampPercentInt(agg.minFraction * 100),
			ResetsAt:    agg.resetTime,
		})
	}
	return windows
}

type antigravityUsageBucket struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Window            string  `json:"window"`
	ResetTime         string  `json:"reset_time"`
	RemainingFraction float64 `json:"remaining_fraction"`
}

type antigravityUsageGroup struct {
	Name    string                   `json:"name"`
	Buckets []antigravityUsageBucket `json:"buckets"`
}

// parseAntigravityUsageJSON reads `agy usage --json` output into ordered quota
// windows. It returns ok=false when the payload is not a SUCCESS usage report or
// carries no groups.
func parseAntigravityUsageJSON(body []byte) ([]QuotaWindow, bool) {
	var payload struct {
		Status  string `json:"status"`
		Command struct {
			Name string `json:"name"`
			Data struct {
				Groups []antigravityUsageGroup `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, false
	}
	if !strings.EqualFold(strings.TrimSpace(payload.Status), "SUCCESS") ||
		len(payload.Command.Data.Groups) == 0 {
		return nil, false
	}
	var windows []QuotaWindow
	for _, g := range payload.Command.Data.Groups {
		for _, b := range orderAntigravityBuckets(g.Buckets) {
			frac := b.RemainingFraction
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			windows = append(windows, QuotaWindow{
				Label:       antigravityBucketLabel(b.ID, g.Name, b.Window),
				PercentLeft: clampPercentInt(frac * 100),
				ResetsAt:    normalizeAntigravityReset(b.ResetTime),
			})
		}
	}
	if len(windows) == 0 {
		return nil, false
	}
	return windows, true
}

// orderAntigravityBuckets puts 5h buckets before weekly ones, then keeps any
// remaining windows in their original order.
func orderAntigravityBuckets(buckets []antigravityUsageBucket) []antigravityUsageBucket {
	var fiveHour, weekly, other []antigravityUsageBucket
	for _, b := range buckets {
		switch strings.ToLower(strings.TrimSpace(b.Window)) {
		case "5h":
			fiveHour = append(fiveHour, b)
		case "weekly":
			weekly = append(weekly, b)
		default:
			other = append(other, b)
		}
	}
	out := make([]antigravityUsageBucket, 0, len(buckets))
	out = append(out, fiveHour...)
	out = append(out, weekly...)
	out = append(out, other...)
	return out
}

// antigravityBucketLabel maps a usage bucket to a concise label for the w-24 UI
// column, preferring the bucket id and falling back to the group's model family.
func antigravityBucketLabel(id, groupName, window string) string {
	lowerID := strings.ToLower(strings.TrimSpace(id))
	group := strings.ToLower(strings.TrimSpace(groupName))
	win := strings.ToLower(strings.TrimSpace(window))
	isGemini := strings.Contains(group, "gemini")
	is3p := strings.Contains(group, "claude") || strings.Contains(group, "gpt")
	switch lowerID {
	case "gemini-5h":
		return "Gemini 5h"
	case "gemini-weekly":
		return "Gemini Weekly"
	case "3p-5h":
		return "Claude/GPT 5h"
	case "3p-weekly":
		return "Claude/GPT Wk"
	}
	switch win {
	case "5h":
		if isGemini {
			return "Gemini 5h"
		}
		if is3p {
			return "Claude/GPT 5h"
		}
	case "weekly":
		if isGemini {
			return "Gemini Weekly"
		}
		if is3p {
			return "Claude/GPT Wk"
		}
	}
	fallback := strings.TrimSpace(groupName + " " + strings.TrimSpace(window))
	if fallback == "" {
		return "Quota"
	}
	return fallback
}

// normalizeAntigravityReset drops epoch-zero reset times so unused 100% buckets
// do not render a bogus "now" reset.
func normalizeAntigravityReset(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil && t.Year() <= 1970 {
		return ""
	}
	return raw
}

func probeAntigravityQuotaNative(
	ctx context.Context,
	runner exec.Runner,
	agyBin string,
	acpProviders []ProviderUsage,
) (QuotaProvider, bool) {
	return probeAntigravityQuotaWithPrefetch(ctx, runner, agyBin, acpProviders, nil)
}

// probeAntigravityQuotaWithPrefetch builds the Antigravity quota card. When the
// auth probe already parsed `agy usage --json`, it reuses those windows so the
// CLI runs at most once per report.
func probeAntigravityQuotaWithPrefetch(
	ctx context.Context,
	runner exec.Runner,
	agyBin string,
	acpProviders []ProviderUsage,
	prefetch *antigravityProbeResult,
) (QuotaProvider, bool) {
	ag, ok := findACPUsage(acpProviders, "antigravity")
	if !ok || !ag.Enabled || !ag.Installed {
		return QuotaProvider{}, false
	}
	note := func(s string) (QuotaProvider, bool) {
		return QuotaProvider{
			ID:        "antigravity",
			Name:      "Antigravity",
			Supported: false,
			Note:      s,
		}, true
	}
	if prefetch != nil && len(prefetch.windows) > 0 {
		return QuotaProvider{
			ID:        "antigravity",
			Name:      "Antigravity",
			Supported: true,
			Windows:   prefetch.windows,
		}, true
	}
	if !ag.Authenticated {
		if isAntigravityTimeoutErr(prefetch, ag.Error) {
			return note("quota check timed out — refresh to retry")
		}
		return note("not authenticated, run `agy`")
	}
	if strings.TrimSpace(os.Getenv("FABRIK_ANTIGRAVITY_AUTH_FILE")) == "" && runner != nil &&
		(prefetch == nil || !prefetch.ranCLI) {
		bin := strings.TrimSpace(agyBin)
		if bin == "" {
			bin = "agy"
		}
		c, cancel := context.WithTimeout(ctx, antigravityUsageProbeTimeout)
		raw, err := runner.Run(c, bin, "usage", "--json")
		cancel()
		if err == nil {
			windows, parsed := parseAntigravityUsageJSON([]byte(extractJSONObject(raw)))
			if parsed && len(windows) > 0 {
				return QuotaProvider{
					ID:        "antigravity",
					Name:      "Antigravity",
					Supported: true,
					Windows:   windows,
				}, true
			}
		}
	}
	tok, expired := readAntigravityAccessToken(ctx)
	if tok == "" {
		return note("no credentials")
	}
	if expired {
		return note("token expired, run `agy`")
	}
	body, status, err := doQuotaHTTP(ctx, http.MethodPost, antigravityFetchModelsURL, []byte("{}"), map[string]string{
		"Authorization": "Bearer " + tok,
		"Content-Type":  "application/json",
		"User-Agent":    "antigravity/1.15.8 windows/amd64",
	})
	if err != nil {
		return note("request failed")
	}
	if status < 200 || status >= 300 {
		return note(fmt.Sprintf("HTTP %d", status))
	}
	windows := parseAntigravityModelsQuotaJSON(body)
	if len(windows) == 0 {
		return note("unexpected response")
	}
	return QuotaProvider{
		ID:        "antigravity",
		Name:      "Antigravity",
		Supported: true,
		Windows:   windows,
	}, true
}

// isAntigravityTimeoutErr reports whether the auth probe timed out, checking
// both the recorded CLI error and the provider's surfaced error string.
func isAntigravityTimeoutErr(prefetch *antigravityProbeResult, errMsg string) bool {
	if prefetch != nil && errors.Is(prefetch.cliErr, context.DeadlineExceeded) {
		return true
	}
	msg := strings.ToLower(strings.TrimSpace(errMsg))
	if msg == "" && prefetch != nil && prefetch.cliErr != nil {
		msg = strings.ToLower(prefetch.cliErr.Error())
	}
	return strings.Contains(msg, "context deadline exceeded") || strings.Contains(msg, "timed out")
}

// appendOpenCodeProbers registers the policy-gated native quota probers.
func appendOpenCodeProbers(
	probers *[]func(context.Context) (QuotaProvider, bool),
	policy openCodeProviderPolicy,
	auth map[string]opencodeAuthEntry,
) {
	add := func(names []string, probe func(context.Context) (QuotaProvider, bool)) {
		if policy.isAllowed(names...) {
			*probers = append(*probers, probe)
		}
	}
	bind := func(
		names []string,
		probe func(context.Context, map[string]opencodeAuthEntry, bool) (QuotaProvider, bool),
		flag bool,
	) {
		add(names, func(c context.Context) (QuotaProvider, bool) { return probe(c, auth, flag) })
	}
	add([]string{"github-copilot", "copilot", "copilot-chat", "github-copilot-chat"},
		func(c context.Context) (QuotaProvider, bool) { return probeCopilotQuotaNative(c, auth) })
	bind([]string{"minimax-coding-plan", "minimax"}, probeMiniMaxQuotaNative, false)
	bind([]string{"minimax-china-coding-plan", "minimax-cn-coding-plan", "minimax-cn"}, probeMiniMaxQuotaNative, true)
	add([]string{"openai", "codex", "chatgpt"},
		func(c context.Context) (QuotaProvider, bool) { return probeOpenAIQuotaNative(c, auth) })
	bind([]string{"zai-coding-plan", "zai"}, probeZaiOrZhipuNative, false)
	bind([]string{"zhipu-coding-plan", "zhipu"}, probeZaiOrZhipuNative, true)
	add([]string{"mistral"},
		func(c context.Context) (QuotaProvider, bool) { return probeMistralQuotaNative(c, auth) })
	add([]string{"kimi-for-coding", "kimi-code", "kimi"},
		func(c context.Context) (QuotaProvider, bool) { return probeKimiNative(c, auth) })
	add([]string{"synthetic"},
		func(c context.Context) (QuotaProvider, bool) { return probeSyntheticNative(c, auth) })
	add([]string{"chutes", "chutes-ai"},
		func(c context.Context) (QuotaProvider, bool) { return probeChutesNative(c, auth) })
	add([]string{"opencode-go"},
		func(c context.Context) (QuotaProvider, bool) { return probeOpenCodeGoQuotaNative(c, auth) })
	add([]string{"opencode", "opencode-zen"},
		func(c context.Context) (QuotaProvider, bool) { return probeOpenCodeZenQuotaNative(c, auth) })
}

func probeNativeQuotas(ctx context.Context, acpProviders []ProviderUsage) []QuotaProvider {
	return probeNativeQuotasWithRunner(ctx, exec.OSRunner{}, "", acpProviders)
}

func probeNativeQuotasWithRunner(
	ctx context.Context,
	runner exec.Runner,
	agyBin string,
	acpProviders []ProviderUsage,
) []QuotaProvider {
	return probeNativeQuotasWithPrefetch(ctx, runner, agyBin, acpProviders, nil)
}

func probeNativeQuotasWithPrefetch(
	ctx context.Context,
	runner exec.Runner,
	agyBin string,
	acpProviders []ProviderUsage,
	agPrefetch *antigravityProbeResult,
) []QuotaProvider {
	openCodeUsage, hasOpenCode := findACPUsage(acpProviders, "opencode")
	openCodeEnabled := hasOpenCode && openCodeUsage.Enabled
	claudeUsage, hasClaude := findACPUsage(acpProviders, "claude")
	allowClaudeCLI := hasClaude && claudeUsage.Enabled &&
		((claudeUsage.Authenticated && !isClaudeNonPlanAuth(claudeUsage)) ||
			(!claudeUsage.Installed || claudeUsage.Error != ""))

	var auth map[string]opencodeAuthEntry
	var policy openCodeProviderPolicy
	if openCodeEnabled {
		auth = readOpenCodeAuthMap(ctx)
		policy = readOpenCodeProviderPolicy()
	}

	var probers []func(context.Context) (QuotaProvider, bool)
	if openCodeEnabled {
		appendOpenCodeProbers(&probers, policy, auth)
	}

	allowOpenCodeAnthropic := openCodeEnabled && policy.isAllowed("anthropic")
	// Relaxed Claude gate: the `auth status` shape changes over time, so an
	// enabled Claude provider with a readable OAuth token always probes,
	// even when the status payload looks unfamiliar.
	if hasClaude && claudeUsage.Enabled && !allowClaudeCLI && anthropicOAuthTokenAvailable(ctx, auth) {
		allowClaudeCLI = true
	}
	if allowClaudeCLI || allowOpenCodeAnthropic {
		probers = append(probers, func(c context.Context) (QuotaProvider, bool) {
			return probeAnthropicQuotaNative(c, auth, true, allowOpenCodeAnthropic)
		})
	}
	probers = append(probers, func(_ context.Context) (QuotaProvider, bool) {
		return buildCursorQuotaProvider(acpProviders)
	})
	probers = append(probers, func(c context.Context) (QuotaProvider, bool) {
		return probeAntigravityQuotaWithPrefetch(c, runner, agyBin, acpProviders, agPrefetch)
	})

	results := make([]QuotaProvider, len(probers))
	okFlags := make([]bool, len(probers))
	var wg sync.WaitGroup
	for i, fn := range probers {
		wg.Add(1)
		go func(idx int, probe func(context.Context) (QuotaProvider, bool)) {
			defer wg.Done()
			results[idx], okFlags[idx] = probe(ctx)
		}(i, fn)
	}
	wg.Wait()

	var out []QuotaProvider
	for i, ok := range okFlags {
		if !ok {
			continue
		}
		applyInferredQuotaWindowSeconds(results[i].Windows)
		if results[i].Supported && len(results[i].Windows) > 0 {
			out = append(out, results[i])
			continue
		}
		// Keep surfaced failure notes (e.g. Anthropic "HTTP 401") so the GUI
		// can render the reason instead of silently dropping the card.
		if strings.TrimSpace(results[i].Note) != "" && strings.TrimSpace(results[i].ID) != "" {
			out = append(out, results[i])
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}
