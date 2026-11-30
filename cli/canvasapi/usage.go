package canvasapi

import (
	"context"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

const usageCacheTTL = 60 * time.Second
const usageProbeTimeout = 6 * time.Second

// ModelUsageStat captures per-model token/cost usage reported by a provider CLI.
type ModelUsageStat struct {
	Model     string  `json:"model"`
	TokensIn  int     `json:"tokens_in"`
	TokensOut int     `json:"tokens_out"`
	CostUSD   float64 `json:"cost_usd,omitempty"`
	Sessions  int     `json:"sessions,omitempty"`
}

// ProviderUsage describes live auth, tier, CLI stats, and Fabrik-local token
// totals for one configured ACP provider.
type ProviderUsage struct {
	// Identity & auth state
	Provider      string   `json:"provider"`
	Enabled       bool     `json:"enabled"`
	IsDefault     bool     `json:"is_default"`
	Installed     bool     `json:"installed"`
	Authenticated bool     `json:"authenticated"`
	AccountLabel  string   `json:"account_label,omitempty"`
	PlanTier      string   `json:"plan_tier,omitempty"`
	ActiveModel   string   `json:"active_model,omitempty"`
	AuthProviders []string `json:"auth_providers,omitempty"`

	// CLI token/cost stats
	TodayTokensIn  int              `json:"today_tokens_in"`
	TodayTokensOut int              `json:"today_tokens_out"`
	TodayCostUSD   float64          `json:"today_cost_usd"`
	WeekTokensIn   int              `json:"week_tokens_in"`
	WeekTokensOut  int              `json:"week_tokens_out"`
	WeekCostUSD    float64          `json:"week_cost_usd"`
	SessionsToday  int              `json:"sessions_today"`
	SessionsWeek   int              `json:"sessions_week"`
	TopModels      []ModelUsageStat `json:"top_models,omitempty"`

	// Fabrik local token totals
	FabrikChatSessions   int `json:"fabrik_chat_sessions"`
	FabrikChatTokensIn   int `json:"fabrik_chat_tokens_in"`
	FabrikChatTokensOut  int `json:"fabrik_chat_tokens_out"`
	FabrikQueueJobs      int `json:"fabrik_queue_jobs"`
	FabrikQueueTokensIn  int `json:"fabrik_queue_tokens_in"`
	FabrikQueueTokensOut int `json:"fabrik_queue_tokens_out"`

	// Cursor plan quota
	PlanIncludedLimitCents     int     `json:"plan_included_limit_cents,omitempty"`
	PlanIncludedUsedCents      int     `json:"plan_included_used_cents,omitempty"`
	PlanIncludedRemainingCents int     `json:"plan_included_remaining_cents,omitempty"`
	PlanTotalPercentUsed       float64 `json:"plan_total_percent_used,omitempty"`
	PlanAutoPercentUsed        float64 `json:"plan_auto_percent_used,omitempty"`
	PlanAPIPercentUsed         float64 `json:"plan_api_percent_used,omitempty"`
	OnDemandLimitCents         int     `json:"on_demand_limit_cents,omitempty"`
	OnDemandUsedCents          int     `json:"on_demand_used_cents,omitempty"`
	OnDemandRemainingCents     int     `json:"on_demand_remaining_cents,omitempty"`
	BillingCycleEnd            string  `json:"billing_cycle_end,omitempty"`
	PlanDisplayMessage         string  `json:"plan_display_message,omitempty"`
	Error                      string  `json:"error,omitempty"`
}

// ProviderUsageReport aggregates usage across all configured ACP providers.
type ProviderUsageReport struct {
	Providers      []ProviderUsage `json:"providers"`
	QuotaProviders []QuotaProvider `json:"quota_providers,omitempty"`
	CheckedAt      string          `json:"checked_at"`
}

type usageReportCache struct {
	mu       sync.Mutex
	at       time.Time
	hasQuota bool
	data     ProviderUsageReport
}

var defaultUsageCache = &usageReportCache{}

func (c *usageReportCache) clear() {
	c.mu.Lock()
	c.at = time.Time{}
	c.hasQuota = false
	c.data = ProviderUsageReport{}
	c.mu.Unlock()
}

func (c *usageReportCache) snapshot(includeQuota bool) (fresh ProviderUsageReport, ok bool, cachedQuota []QuotaProvider) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cachedQuota = append([]QuotaProvider(nil), c.data.QuotaProviders...)
	if !c.at.IsZero() && time.Since(c.at) < usageCacheTTL && len(c.data.Providers) > 0 {
		if includeQuota && !c.hasQuota {
			return ProviderUsageReport{}, false, cachedQuota
		}
		cached := c.data
		if !includeQuota && len(cached.QuotaProviders) == 0 && len(cachedQuota) > 0 {
			cached.QuotaProviders = cachedQuota
		}
		return cached, true, cachedQuota
	}
	return ProviderUsageReport{}, false, cachedQuota
}

func (c *usageReportCache) set(report ProviderUsageReport, includeQuota bool) {
	c.mu.Lock()
	c.at = time.Now()
	c.hasQuota = includeQuota
	c.data = report
	c.mu.Unlock()
}

func clearUsageCache() {
	defaultUsageCache.clear()
}

// computeChatTurnTokens derives turn input/output tokens from streamed events
// with a deterministic rune/4 fallback when a backend does not emit usage.
func computeChatTurnTokens(userMsg, replyBody string, events []PatchEvent) (int, int) {
	stepIn, stepOut := 0, 0
	sumIn, sumOut := 0, 0
	for _, ev := range events {
		if ev.Kind == canvasacp.EventKindActivity && ev.Status == "finish" {
			stepIn += ev.TokensIn
			stepOut += ev.TokensOut
		} else {
			if ev.TokensIn > sumIn {
				sumIn = ev.TokensIn
			}
			if ev.TokensOut > sumOut {
				sumOut = ev.TokensOut
			}
		}
	}
	inTok := max(stepIn, sumIn)
	outTok := max(stepOut, sumOut)
	if inTok == 0 && strings.TrimSpace(userMsg) != "" {
		inTok = max(1, (len(userMsg)+3)/4)
	}
	if outTok == 0 && strings.TrimSpace(replyBody) != "" {
		outTok = max(1, (len(replyBody)+3)/4)
	}
	return inTok, outTok
}

// GetACPProviderUsage probes configured ACP providers (opencode, cursor,
// antigravity, claude) for auth/tier/CLI usage stats and merges Fabrik-local session +
// queue token totals.
func GetACPProviderUsage(force bool, includeQuota bool) (ProviderUsageReport, error) {
	return getACPProviderUsageWithRunner(background(), exec.OSRunner{}, force, includeQuota)
}

func getACPProviderUsageWithRunner(ctx context.Context, runner exec.Runner, force, includeQuota bool) (ProviderUsageReport, error) {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return fakeProviderUsageReport(), nil
	}
	cached, ok, cachedQuota := defaultUsageCache.snapshot(includeQuota)
	if !force && ok {
		return cached, nil
	}

	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	totals, _ := canvasstore.AggregateTokenTotalsByProvider(ctx)

	list := []canvasacp.Provider{canvasacp.ProviderOpenCode, canvasacp.ProviderCursor, canvasacp.ProviderAntigravity, canvasacp.ProviderClaude}
	results := make([]ProviderUsage, len(list))
	var wg sync.WaitGroup
	for i, p := range list {
		key := string(p)
		pc, bin, _ := canvasstore.ACPProviderSettings(cfg, key)
		if bin == "" {
			bin = binaryFor(p)
		}
		t := totals[key]
		results[i] = ProviderUsage{
			Provider:             key,
			Enabled:              pc.Enabled,
			IsDefault:            strings.EqualFold(cfg.ACP.DefaultProvider, key),
			ActiveModel:          strings.TrimSpace(pc.DefaultModel),
			FabrikChatSessions:   t.ChatSessions,
			FabrikChatTokensIn:   t.ChatTokensIn,
			FabrikChatTokensOut:  t.ChatTokensOut,
			FabrikQueueJobs:      t.QueueJobs,
			FabrikQueueTokensIn:  t.QueueTokensIn,
			FabrikQueueTokensOut: t.QueueTokensOut,
		}
		if !pc.Enabled {
			continue
		}
		wg.Add(1)
		go func(idx int, prov canvasacp.Provider, binary string) {
			defer wg.Done()
			switch prov {
			case canvasacp.ProviderCursor:
				probeCursorUsage(ctx, runner, binary, &results[idx], includeQuota)
			case canvasacp.ProviderAntigravity:
				probeAntigravityUsage(ctx, runner, binary, &results[idx])
			case canvasacp.ProviderClaude:
				probeClaudeUsage(ctx, runner, binary, &results[idx])
			default:
				probeOpenCodeUsage(ctx, runner, binary, &results[idx])
			}
		}(i, p, bin)
	}

	var quota []QuotaProvider
	if includeQuota {
		wg.Wait()
		quota = probeNativeQuotas(ctx, results)
	} else {
		wg.Wait()
		if len(cachedQuota) > 0 {
			quota = cachedQuota
		}
	}

	report := ProviderUsageReport{
		Providers:      results,
		QuotaProviders: quota,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}
	defaultUsageCache.set(report, includeQuota)
	return report, nil
}

func fakeProviderUsageReport() ProviderUsageReport {
	return ProviderUsageReport{
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
		Providers: []ProviderUsage{
			{
				Provider:            "opencode",
				Enabled:             true,
				IsDefault:           true,
				Installed:           true,
				Authenticated:       true,
				AccountLabel:        "anthropic, openai",
				AuthProviders:       []string{"anthropic", "openai"},
				TodayTokensIn:       12400,
				TodayTokensOut:      3100,
				TodayCostUSD:        0.18,
				WeekTokensIn:        84200,
				WeekTokensOut:       21500,
				WeekCostUSD:         1.24,
				SessionsToday:       4,
				SessionsWeek:        19,
				FabrikChatSessions:  3,
				FabrikChatTokensIn:  6200,
				FabrikChatTokensOut: 1800,
			},
			{
				Provider:                   "cursor",
				Enabled:                    true,
				Installed:                  true,
				Authenticated:              true,
				AccountLabel:               "dev@example.com",
				PlanTier:                   "Pro",
				ActiveModel:                "composer-1",
				PlanIncludedLimitCents:     40000,
				PlanIncludedUsedCents:      6180,
				PlanIncludedRemainingCents: 33820,
				PlanTotalPercentUsed:       15.45,
				PlanAutoPercentUsed:        8,
				PlanAPIPercentUsed:         7.45,
				OnDemandLimitCents:         10000,
				OnDemandRemainingCents:     10000,
				BillingCycleEnd:            time.Now().UTC().Add(7 * 24 * time.Hour).Format(time.RFC3339),
				PlanDisplayMessage:         "You've used 15% of your included usage",
			},
			{
				Provider:            "antigravity",
				Enabled:             true,
				Installed:           true,
				Authenticated:       true,
				AccountLabel:        "Google Antigravity",
				ActiveModel:         "gemini-4-hydrogen-high",
				AuthProviders:       []string{"google-antigravity"},
				FabrikChatSessions:  2,
				FabrikChatTokensIn:  4100,
				FabrikChatTokensOut: 950,
			},
			{
				Provider:            "claude",
				Enabled:             true,
				Installed:           true,
				Authenticated:       true,
				AccountLabel:        "Claude Code",
				PlanTier:            "Max",
				ActiveModel:         "sonnet",
				AuthProviders:       []string{"anthropic"},
				FabrikChatSessions:  1,
				FabrikChatTokensIn:  2800,
				FabrikChatTokensOut: 640,
			},
		},
		QuotaProviders: []QuotaProvider{
			{
				ID:        "copilot",
				Name:      "GitHub Copilot",
				Supported: true,
				Windows:   []QuotaWindow{{Label: "Premium requests", PercentLeft: 72}},
			},
			{
				ID:        "cursor",
				Name:      "Cursor",
				Supported: true,
				Windows:   []QuotaWindow{{Label: "Included usage", PercentLeft: 85}},
			},
		},
	}
}
