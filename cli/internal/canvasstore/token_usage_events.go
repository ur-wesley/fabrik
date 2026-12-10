package canvasstore

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// tokenUsageTimeLayout is fixed-width UTC so created_at sorts lexically and
// substr(created_at, 1, 10) yields the UTC day.
const tokenUsageTimeLayout = "2006-01-02T15:04:05.000Z07:00"

const (
	TokenUsageSourceChat  = "chat"
	TokenUsageSourceQueue = "queue"
)

// TokenUsageEvent is one completed chat turn or queue job. All token and cost
// fields are per-event deltas. TokensIn includes CacheRead and CacheWrite.
type TokenUsageEvent struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	Provider   string
	Model      string
	Source     string
	SessionID  string
	TokensIn   int
	TokensOut  int
	CacheRead  int
	CacheWrite int
	CostUSD    float64
	// Phase 4A attribution (canvas 034).
	AgentProfileID string
	SquadID        string
	IssueID        string
	JobID          string
	DurationMS     int64
	RepoPath       string
	// CreatedAt overrides the capture time; zero means now.
	CreatedAt time.Time
}

// UsageDailyPoint is one provider's token usage for one UTC day.
type UsageDailyPoint struct {
	Day        string  `json:"day"`
	Provider   string  `json:"provider"`
	TokensIn   int     `json:"tokens_in"`
	TokensOut  int     `json:"tokens_out"`
	CacheRead  int     `json:"cache_read"`
	CacheWrite int     `json:"cache_write"`
	CostUSD    float64 `json:"cost_usd"`
}

// UsageModelStat aggregates usage for one provider/model pair.
type UsageModelStat struct {
	Provider   string  `json:"provider"`
	Model      string  `json:"model"`
	TokensIn   int     `json:"tokens_in"`
	TokensOut  int     `json:"tokens_out"`
	CacheRead  int     `json:"cache_read"`
	CacheWrite int     `json:"cache_write"`
	CostUSD    float64 `json:"cost_usd"`
	Events     int     `json:"events"`
}

// UsageSourceStat aggregates usage for one provider and source ("chat" or "queue").
type UsageSourceStat struct {
	Provider  string  `json:"provider"`
	Source    string  `json:"source"`
	TokensIn  int     `json:"tokens_in"`
	TokensOut int     `json:"tokens_out"`
	CostUSD   float64 `json:"cost_usd"`
	Events    int     `json:"events"`
}

// UsageTotals sums usage over the whole queried window.
//
// CacheHitRate = cache_read / tokens_in. tokens_in already includes cache reads
// (see canvasacp stream_metrics: TokensIn = input + cacheRead + cacheWrite), so
// the denominator is not tokens_in + cache_read. It is 0 when tokens_in is 0.
type UsageTotals struct {
	TokensIn     int     `json:"tokens_in"`
	TokensOut    int     `json:"tokens_out"`
	CacheRead    int     `json:"cache_read"`
	CacheWrite   int     `json:"cache_write"`
	CostUSD      float64 `json:"cost_usd"`
	CacheHitRate float64 `json:"cache_hit_rate"`
}

// UsageInsights is the time-series payload behind the usage insights view.
type UsageInsights struct {
	Daily   []UsageDailyPoint `json:"daily"`
	Models  []UsageModelStat  `json:"models"`
	Sources []UsageSourceStat `json:"sources"`
	Totals  UsageTotals       `json:"totals"`
}

// RecordTokenUsageEvent appends one usage event. Events with zero tokens and zero
// cost are skipped. Negative values are clamped to zero.
func RecordTokenUsageEvent(ctx context.Context, ev TokenUsageEvent) error {
	tokensIn := max(0, ev.TokensIn)
	tokensOut := max(0, ev.TokensOut)
	cacheRead := max(0, ev.CacheRead)
	cacheWrite := max(0, ev.CacheWrite)
	cost := max(0.0, ev.CostUSD)
	if tokensIn == 0 && tokensOut == 0 && cacheRead == 0 && cacheWrite == 0 && cost == 0 {
		return nil
	}
	source := strings.ToLower(strings.TrimSpace(ev.Source))
	if source != TokenUsageSourceChat && source != TokenUsageSourceQueue {
		return fmt.Errorf("fabrik: token usage source must be chat or queue, got %q", ev.Source)
	}
	provider := strings.ToLower(strings.TrimSpace(ev.Provider))
	if provider == "" {
		provider = "unknown"
	}
	createdAt := ev.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}

	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	_, err = execWrite(ctx, db, `
		INSERT INTO canvas_token_usage_events (
			provider, model, source, session_id, tokens_in, tokens_out,
			cache_read, cache_write, cost_usd, created_at,
			agent_profile_id, squad_id, issue_id, job_id, duration_ms, repo_path
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		provider, strings.TrimSpace(ev.Model), source, strings.TrimSpace(ev.SessionID),
		tokensIn, tokensOut, cacheRead, cacheWrite, cost,
		createdAt.UTC().Format(tokenUsageTimeLayout),
		strings.TrimSpace(ev.AgentProfileID), strings.TrimSpace(ev.SquadID),
		strings.TrimSpace(ev.IssueID), strings.TrimSpace(ev.JobID),
		max(0, int(ev.DurationMS)), strings.TrimSpace(ev.RepoPath),
	)
	if err != nil && strings.Contains(err.Error(), "no such column") {
		// Pre-034 DB handle: fall back to the legacy column set.
		_, err = execWrite(ctx, db, `
		INSERT INTO canvas_token_usage_events (
			provider, model, source, session_id, tokens_in, tokens_out,
			cache_read, cache_write, cost_usd, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			provider, strings.TrimSpace(ev.Model), source, strings.TrimSpace(ev.SessionID),
			tokensIn, tokensOut, cacheRead, cacheWrite, cost,
			createdAt.UTC().Format(tokenUsageTimeLayout),
		)
	}
	return err
}

// PruneTokenUsageEvents deletes events created before olderThan and returns the row count removed.
func PruneTokenUsageEvents(ctx context.Context, olderThan time.Time) (int64, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		DELETE FROM canvas_token_usage_events WHERE created_at < ?`,
		olderThan.UTC().Format(tokenUsageTimeLayout))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// QueryUsageInsights aggregates usage events created at or after since.
func QueryUsageInsights(ctx context.Context, since time.Time) (UsageInsights, error) {
	out := UsageInsights{
		Daily:   []UsageDailyPoint{},
		Models:  []UsageModelStat{},
		Sources: []UsageSourceStat{},
	}
	db, err := OpenReadOnly(ctx)
	if err != nil {
		return out, err
	}
	if db == nil {
		return out, nil
	}
	defer releaseDB(db)

	sinceKey := since.UTC().Format(tokenUsageTimeLayout)

	dailyRows, err := db.QueryContext(ctx, `
		SELECT substr(created_at, 1, 10), provider,
			SUM(tokens_in), SUM(tokens_out), SUM(cache_read), SUM(cache_write), SUM(cost_usd)
		FROM canvas_token_usage_events
		WHERE created_at >= ?
		GROUP BY 1, 2
		ORDER BY 1, 2`, sinceKey)
	if err != nil {
		return out, err
	}
	defer closeQuiet(dailyRows)
	for dailyRows.Next() {
		var p UsageDailyPoint
		if err4 := dailyRows.Scan(&p.Day, &p.Provider, &p.TokensIn, &p.TokensOut,
			&p.CacheRead, &p.CacheWrite, &p.CostUSD); err4 != nil {
			return out, err4
		}
		out.Daily = append(out.Daily, p)
	}
	if err4 := dailyRows.Err(); err4 != nil {
		return out, err4
	}

	modelRows, err := db.QueryContext(ctx, `
		SELECT provider, model,
			SUM(tokens_in), SUM(tokens_out), SUM(cache_read), SUM(cache_write), SUM(cost_usd), COUNT(*)
		FROM canvas_token_usage_events
		WHERE created_at >= ?
		GROUP BY provider, model
		ORDER BY SUM(tokens_in) + SUM(tokens_out) DESC, provider, model`, sinceKey)
	if err != nil {
		return out, err
	}
	defer closeQuiet(modelRows)
	for modelRows.Next() {
		var m UsageModelStat
		if err3 := modelRows.Scan(&m.Provider, &m.Model, &m.TokensIn, &m.TokensOut,
			&m.CacheRead, &m.CacheWrite, &m.CostUSD, &m.Events); err3 != nil {
			return out, err3
		}
		out.Models = append(out.Models, m)
	}
	if err2 := modelRows.Err(); err2 != nil {
		return out, err2
	}

	sourceRows, err := db.QueryContext(ctx, `
		SELECT provider, source, SUM(tokens_in), SUM(tokens_out), SUM(cost_usd), COUNT(*)
		FROM canvas_token_usage_events
		WHERE created_at >= ?
		GROUP BY provider, source
		ORDER BY provider, source`, sinceKey)
	if err != nil {
		return out, err
	}
	defer closeQuiet(sourceRows)
	for sourceRows.Next() {
		var s UsageSourceStat
		if err := sourceRows.Scan(&s.Provider, &s.Source, &s.TokensIn, &s.TokensOut,
			&s.CostUSD, &s.Events); err != nil {
			return out, err
		}
		out.Sources = append(out.Sources, s)
	}
	if err := sourceRows.Err(); err != nil {
		return out, err
	}

	totalRow := db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(tokens_in), 0), COALESCE(SUM(tokens_out), 0),
			COALESCE(SUM(cache_read), 0), COALESCE(SUM(cache_write), 0), COALESCE(SUM(cost_usd), 0)
		FROM canvas_token_usage_events
		WHERE created_at >= ?`, sinceKey)
	t := &out.Totals
	if err := totalRow.Scan(&t.TokensIn, &t.TokensOut, &t.CacheRead, &t.CacheWrite, &t.CostUSD); err != nil {
		return out, err
	}
	if t.TokensIn > 0 {
		t.CacheHitRate = float64(t.CacheRead) / float64(t.TokensIn)
	}
	return out, nil
}
