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

// antigravityUsageProbeTimeout is more generous than usageProbeTimeout because
// `agy usage --json` can cold-start its auto-updater and refresh an expired
// OAuth token (~11s) before it emits JSON.
const antigravityUsageProbeTimeout = 15 * time.Second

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
// ProviderUsage is the usage/auth card for one provider. Fields are ordered for
// pointer-word packing.
type ProviderUsage struct {
	Error                      string           `json:"error,omitempty"`
	PlanDisplayMessage         string           `json:"plan_display_message,omitempty"`
	BillingCycleEnd            string           `json:"billing_cycle_end,omitempty"`
	Provider                   string           `json:"provider"`
	AccountLabel               string           `json:"account_label,omitempty"`
	PlanTier                   string           `json:"plan_tier,omitempty"`
	ActiveModel                string           `json:"active_model,omitempty"`
	FirstName                  string           `json:"first_name,omitempty"`
	TopModels                  []ModelUsageStat `json:"top_models,omitempty"`
	AuthProviders              []string         `json:"auth_providers,omitempty"`
	TodayTokensIn              int              `json:"today_tokens_in"`
	TodayTokensOut             int              `json:"today_tokens_out"`
	TodayCostUSD               float64          `json:"today_cost_usd"`
	WeekTokensIn               int              `json:"week_tokens_in"`
	WeekTokensOut              int              `json:"week_tokens_out"`
	WeekCostUSD                float64          `json:"week_cost_usd"`
	SessionsToday              int              `json:"sessions_today"`
	SessionsWeek               int              `json:"sessions_week"`
	FabrikChatSessions         int              `json:"fabrik_chat_sessions"`
	OnDemandRemainingCents     int              `json:"on_demand_remaining_cents,omitempty"`
	FabrikChatTokensIn         int              `json:"fabrik_chat_tokens_in"`
	FabrikChatTokensOut        int              `json:"fabrik_chat_tokens_out"`
	FabrikQueueJobs            int              `json:"fabrik_queue_jobs"`
	FabrikQueueTokensIn        int              `json:"fabrik_queue_tokens_in"`
	FabrikQueueTokensOut       int              `json:"fabrik_queue_tokens_out"`
	PlanIncludedLimitCents     int              `json:"plan_included_limit_cents,omitempty"`
	PlanIncludedUsedCents      int              `json:"plan_included_used_cents,omitempty"`
	PlanIncludedRemainingCents int              `json:"plan_included_remaining_cents,omitempty"`
	PlanTotalPercentUsed       float64          `json:"plan_total_percent_used,omitempty"`
	PlanAutoPercentUsed        float64          `json:"plan_auto_percent_used,omitempty"`
	PlanAPIPercentUsed         float64          `json:"plan_api_percent_used,omitempty"`
	OnDemandLimitCents         int              `json:"on_demand_limit_cents,omitempty"`
	OnDemandUsedCents          int              `json:"on_demand_used_cents,omitempty"`
	Authenticated              bool             `json:"authenticated"`
	Installed                  bool             `json:"installed"`
	IsDefault                  bool             `json:"is_default"`
	Enabled                    bool             `json:"enabled"`
}

// ProviderUsageReport aggregates usage across all configured ACP providers.
type ProviderUsageReport struct {
	CheckedAt      string          `json:"checked_at"`
	Providers      []ProviderUsage `json:"providers"`
	QuotaProviders []QuotaProvider `json:"quota_providers,omitempty"`
}

type usageReportCache struct {
	at       time.Time
	data     ProviderUsageReport
	mu       sync.Mutex
	hasQuota bool
}

//nolint:gochecknoglobals // usage cache is intentionally process-wide and mutex-guarded.
var defaultUsageCache = &usageReportCache{}

func (c *usageReportCache) clear() {
	c.mu.Lock()
	c.at = time.Time{}
	c.hasQuota = false
	c.data = ProviderUsageReport{}
	c.mu.Unlock()
}

func (c *usageReportCache) snapshot(
	includeQuota bool,
) (fresh ProviderUsageReport, ok bool, cachedQuota []QuotaProvider) {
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
	clearAuthCache()
}

// computeChatTurnUsage derives cumulative turn usage deltas and latest-step
// context footprint from streamed events, falling back to rune/4 estimates
// when a provider does not emit telemetry.
func computeChatTurnUsage(userMsg, replyBody string, events []PatchEvent) canvasstore.ACPSessionTurnUsage {
	var acc turnUsageAcc
	for _, ev := range events {
		acc.add(ev)
	}

	inTok := max(acc.stepIn, acc.sumIn)
	outTok := max(acc.stepOut, acc.sumOut)
	if inTok == 0 && strings.TrimSpace(userMsg) != "" && !acc.compactedInTurn {
		inTok = max(1, (len(userMsg)+3)/4)
		acc.lastCtx = inTok
		acc.lastIn = inTok
	}
	if outTok == 0 && strings.TrimSpace(replyBody) != "" {
		outTok = max(1, (len(replyBody)+3)/4)
		acc.lastOut = outTok
	}
	return canvasstore.ACPSessionTurnUsage{
		TokensIn:             inTok,
		TokensOut:            outTok,
		ReasoningTokens:      max(acc.stepReason, acc.sumReason),
		CacheReadTokens:      max(acc.stepCR, acc.sumCR),
		CacheWriteTokens:     max(acc.stepCW, acc.sumCW),
		CostUSD:              max(acc.stepCost, acc.sumCost),
		LastContextTokens:    acc.lastCtx,
		LastInputTokens:      acc.lastIn,
		LastOutputTokens:     acc.lastOut,
		LastReasoning:        acc.lastReason,
		LastCacheRead:        acc.lastCR,
		LastCacheWrite:       acc.lastCW,
		PromptCacheExpiresAt: acc.promptCacheExpiresAt,
		PromptCacheTTLMS:     acc.promptCacheTTLMS,
		AutoCompactThreshold: acc.autoCompactThreshold,
		CompactedInTurn:      acc.compactedInTurn,
	}
}

// turnUsageAcc accumulates streamed usage telemetry into turn totals.
type turnUsageAcc struct {
	stepIn, stepOut, stepReason, stepCR, stepCW int
	stepCost                                    float64
	sumIn, sumOut, sumReason, sumCR, sumCW      int
	sumCost                                     float64
	lastCtx, lastIn, lastOut                    int
	lastReason, lastCR, lastCW                  int
	promptCacheExpiresAt                        string
	promptCacheTTLMS                            int
	autoCompactThreshold                        int
	hasStepFinish                               bool
	compactedInTurn                             bool
}

func (a *turnUsageAcc) add(ev PatchEvent) {
	if exp := strings.TrimSpace(ev.PromptCacheExpiresAt); exp != "" {
		a.promptCacheExpiresAt = exp
	}
	if ev.PromptCacheTTLMS > 0 {
		a.promptCacheTTLMS = ev.PromptCacheTTLMS
	}
	if ev.AutoCompactThreshold > 0 {
		a.autoCompactThreshold = ev.AutoCompactThreshold
	}
	if ev.Kind == canvasacp.EventKindCompaction &&
		canvasacp.NormalizeStatus(ev.Kind, ev.Status) == canvasacp.StatusCompleted {
		a.compactedInTurn = true
		a.resetFootprint()
		// Compaction invalidates the warm prompt cache; a later usage event can
		// record a new expiry.
		a.promptCacheExpiresAt = ""
		a.promptCacheTTLMS = 0
		if ev.PostCompactTokens > 0 {
			a.lastCtx = ev.PostCompactTokens
		}
		return
	}
	if ev.Kind == canvasacp.EventKindActivity && ev.Status == "finish" {
		a.addFinish(ev)
		return
	}
	a.addRunning(ev)
}

// resetFootprint clears the latest-step context footprint so the next usage
// after a compaction describes the post-compaction context, not the peak.
func (a *turnUsageAcc) resetFootprint() {
	a.lastCtx, a.lastIn, a.lastOut = 0, 0, 0
	a.lastReason, a.lastCR, a.lastCW = 0, 0, 0
	a.hasStepFinish = false
}

func (a *turnUsageAcc) addFinish(ev PatchEvent) {
	a.hasStepFinish = true
	a.stepIn += ev.TokensIn
	a.stepOut += ev.TokensOut
	a.stepReason += ev.ReasoningTokens
	a.stepCR += ev.CacheReadTokens
	a.stepCW += ev.CacheWriteTokens
	a.stepCost += ev.CostUSD

	ctxTok := ev.ContextTokens
	if ctxTok <= 0 {
		ctxTok = ev.TokensIn
	}
	if ctxTok > 0 || ev.TokensOut > 0 {
		applyEventFootprint(a, ev, ctxTok)
	}
}

func (a *turnUsageAcc) addRunning(ev PatchEvent) {
	if ev.TokensIn > a.sumIn {
		a.sumIn = ev.TokensIn
	}
	if ev.TokensOut > a.sumOut {
		a.sumOut = ev.TokensOut
	}
	if ev.ReasoningTokens > a.sumReason {
		a.sumReason = ev.ReasoningTokens
	}
	if ev.CacheReadTokens > a.sumCR {
		a.sumCR = ev.CacheReadTokens
	}
	if ev.CacheWriteTokens > a.sumCW {
		a.sumCW = ev.CacheWriteTokens
	}
	if ev.CostUSD > a.sumCost {
		a.sumCost = ev.CostUSD
	}
	if !a.hasStepFinish && (ev.ContextTokens > 0 || ev.TokensIn > 0) {
		ctxTok := ev.ContextTokens
		if ctxTok <= 0 {
			ctxTok = ev.TokensIn
		}
		applyEventFootprint(a, ev, ctxTok)
	}
}

// applyEventFootprint records the latest context footprint from one event.
func applyEventFootprint(a *turnUsageAcc, ev PatchEvent, ctxTok int) {
	a.lastCtx = ctxTok
	a.lastCR = ev.CacheReadTokens
	a.lastCW = ev.CacheWriteTokens
	a.lastReason = ev.ReasoningTokens
	a.lastOut = max(0, ev.TokensOut-ev.ReasoningTokens)
	a.lastIn = max(0, ctxTok-a.lastCR-a.lastCW)
}

// computeChatTurnTokens derives turn input/output tokens from streamed events
// with a deterministic rune/4 fallback when a backend does not emit usage.
func computeChatTurnTokens(userMsg, replyBody string, events []PatchEvent) (int, int) {
	u := computeChatTurnUsage(userMsg, replyBody, events)
	return u.TokensIn, u.TokensOut
}

// GetACPProviderUsage probes configured ACP providers (opencode, cursor,
// antigravity, claude, acp) for auth/tier/CLI usage stats and merges Fabrik-local session +
// queue token totals.
func GetACPProviderUsage(force bool, includeQuota bool) (ProviderUsageReport, error) {
	return getACPProviderUsageWithRunner(background(), exec.OSRunner{}, force, includeQuota)
}

func getACPProviderUsageWithRunner(
	ctx context.Context,
	runner exec.Runner,
	force, includeQuota bool,
) (ProviderUsageReport, error) {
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
	totals, terr := canvasstore.AggregateTokenTotalsByProvider(ctx)
	if terr != nil {
		totals = map[string]canvasstore.ProviderTokenTotals{}
	}

	results, agyBin, agProbe := probeAllProviderUsage(ctx, runner, cfg, totals, includeQuota)
	quota := resolveQuotaProviders(ctx, runner, agyBin, agProbe, results, includeQuota, cachedQuota)
	report := ProviderUsageReport{
		Providers:      results,
		QuotaProviders: quota,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}
	defaultUsageCache.set(report, includeQuota)
	return report, nil
}

// probeAllProviderUsage probes every provider in parallel and returns its usage
// cards plus the resolved Antigravity binary, which the quota prober reuses.
func probeAllProviderUsage(
	ctx context.Context,
	runner exec.Runner,
	cfg canvasstore.CanvasConfig,
	totals map[string]canvasstore.ProviderTokenTotals,
	includeQuota bool,
) ([]ProviderUsage, string, antigravityProbeResult) {
	list := []canvasacp.Provider{
		canvasacp.ProviderOpenCode, canvasacp.ProviderCursor,
		canvasacp.ProviderAntigravity, canvasacp.ProviderClaude,
		canvasacp.ProviderACP,
	}
	results := make([]ProviderUsage, len(list))
	agyBin := ""
	var agProbe antigravityProbeResult
	var wg sync.WaitGroup
	for i, p := range list {
		key := string(p)
		pc, bin, serr := canvasstore.ACPProviderSettings(cfg, key)
		if serr != nil {
			pc = canvasstore.ACPProviderConfig{}
			bin = ""
		}
		// Resolve PATH names to installed candidate locations (e.g.
		// %LOCALAPPDATA%\agy\bin\agy.exe) so a binary missing from PATH
		// still probes as installed. With stub runners this degrades to
		// a plain LookPath (no OS filesystem probing), keeping tests hermetic.
		effectiveBin, _, _ := resolveProviderBinary(runner, p, bin, defaultProviderVersionDeps())
		if effectiveBin == "" {
			effectiveBin = binaryFor(p)
		}
		if p == canvasacp.ProviderAntigravity {
			agyBin = effectiveBin
		}
		results[i] = providerUsageCard(key, pc, cfg, totals[key])
		if !pc.Enabled {
			continue
		}
		wg.Add(1)
		go func(idx int, prov canvasacp.Provider, binary string, pccfg canvasstore.ACPProviderConfig) {
			defer wg.Done()
			probeProviderUsageInto(ctx, runner, prov, binary, pccfg, &results[idx], includeQuota, &agProbe)
		}(i, p, effectiveBin, pc)
	}
	wg.Wait()
	return results, agyBin, agProbe
}

// providerUsageCard is the usage card of a provider before its probe runs.
func providerUsageCard(
	key string,
	pc canvasstore.ACPProviderConfig,
	cfg canvasstore.CanvasConfig,
	t canvasstore.ProviderTokenTotals,
) ProviderUsage {
	return ProviderUsage{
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
}

// probeProviderUsageInto runs the provider-specific usage probe into u.
func probeProviderUsageInto(
	ctx context.Context,
	runner exec.Runner,
	prov canvasacp.Provider,
	binary string,
	pc canvasstore.ACPProviderConfig,
	u *ProviderUsage,
	includeQuota bool,
	agProbe *antigravityProbeResult,
) {
	switch prov {
	case canvasacp.ProviderCursor:
		probeCursorUsageWithEnv(ctx, runner, binary, providerAuthEnvForProbe(ctx, runner, pc),
			pc.ExtraArgs, u, includeQuota)
	case canvasacp.ProviderAntigravity:
		*agProbe = probeAntigravityUsageWithQuota(ctx, runner, binary, u, includeQuota)
	case canvasacp.ProviderClaude:
		probeClaudeUsage(ctx, runner, binary, u)
	case canvasacp.ProviderACP:
		probeACPGenericUsage(ctx, runner, binary, u)
	case canvasacp.ProviderOpenCode:
		probeOpenCodeUsage(ctx, runner, binary, u)
	}
}

// resolveQuotaProviders returns fresh quota windows when asked for them, else the
// cached ones.
func resolveQuotaProviders(
	ctx context.Context,
	runner exec.Runner,
	agyBin string,
	agProbe antigravityProbeResult,
	results []ProviderUsage,
	includeQuota bool,
	cachedQuota []QuotaProvider,
) []QuotaProvider {
	if !includeQuota {
		if len(cachedQuota) > 0 {
			return cachedQuota
		}
		return nil
	}
	quota := probeNativeQuotasWithPrefetch(ctx, runner, agyBin, results, &agProbe)
	recordQuotaHistory(ctx, quota, time.Now().UTC())
	return quota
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
			{
				Provider: "acp",
				Enabled:  false,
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
				Name:      "Grok Build",
				Supported: true,
				Windows:   []QuotaWindow{{Label: "Included usage", PercentLeft: 85}},
			},
		},
	}
}

// probeACPGenericUsage fills Installed/Authenticated for the generic ACP provider.
// The binary is user-configured; without a resolvable binary the row stays
// uninstalled (never an error) so the GUI shows an offline fallback card.
func probeACPGenericUsage(ctx context.Context, runner exec.Runner, binary string, out *ProviderUsage) {
	bin := strings.TrimSpace(binary)
	if bin == "" {
		out.Installed = false
		return
	}
	if _, err := runner.LookPath(bin); err != nil {
		// Accept an explicit file path that exists but is not on PATH.
		if info, serr := os.Stat(bin); serr != nil || info.IsDir() {
			out.Installed = false
			return
		}
	}
	out.Installed = true
	out.Authenticated = true
}
