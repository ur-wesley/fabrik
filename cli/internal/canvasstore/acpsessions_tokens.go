package canvasstore

import (
	"context"
	"fmt"
	"strings"
)

// SetACPSessionAgent updates the session's active primary agent and returns
// the updated session.
func SetACPSessionAgent(ctx context.Context, id, agent string) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	normalized, err := NormalizeCanvasAgent(agent)
	if err != nil {
		return ACPSession{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET agent = ? WHERE id = ?`, normalized, id)
	if err != nil {
		return ACPSession{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ACPSession{}, err
	}
	if n == 0 {
		return ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return GetACPSession(ctx, id)
}

// SetACPSessionAccessMode updates the session's directory access mode override
// ("" inherits the global default) and returns the updated session.
func SetACPSessionAccessMode(ctx context.Context, id, accessMode string) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	normalized, err := NormalizeOptionalAccessMode(accessMode)
	if err != nil {
		return ACPSession{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET access_mode = ? WHERE id = ?`, normalized, id)
	if err != nil {
		return ACPSession{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ACPSession{}, err
	}
	if n == 0 {
		return ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return GetACPSession(ctx, id)
}

// ACPSessionTurnUsage holds cumulative deltas and latest-turn context metrics for one chat turn.
type ACPSessionTurnUsage struct {
	TokensIn             int
	TokensOut            int
	ReasoningTokens      int
	CacheReadTokens      int
	CacheWriteTokens     int
	CostUSD              float64
	LastContextTokens    int
	LastInputTokens      int
	LastOutputTokens     int
	LastReasoning        int
	LastCacheRead        int
	LastCacheWrite       int
	PromptCacheExpiresAt string
	PromptCacheTTLMS     int
	AutoCompactThreshold int
	CompactedInTurn      bool
}

// RecordACPSessionUsage increments cumulative token/cost totals and records
// the latest turn's context window footprint on a session.
func RecordACPSessionUsage(ctx context.Context, id string, usage ACPSessionTurnUsage) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	tokensIn := max(0, usage.TokensIn)
	tokensOut := max(0, usage.TokensOut)
	reasoning := max(0, usage.ReasoningTokens)
	cacheRead := max(0, usage.CacheReadTokens)
	cacheWrite := max(0, usage.CacheWriteTokens)
	costUSD := max(0.0, usage.CostUSD)
	lastCtx := max(0, usage.LastContextTokens)
	lastIn := max(0, usage.LastInputTokens)
	lastOut := max(0, usage.LastOutputTokens)
	lastReason := max(0, usage.LastReasoning)
	lastCR := max(0, usage.LastCacheRead)
	lastCW := max(0, usage.LastCacheWrite)
	cacheExpires := strings.TrimSpace(usage.PromptCacheExpiresAt)
	cacheTTL := max(0, usage.PromptCacheTTLMS)
	compactThreshold := max(0, usage.AutoCompactThreshold)
	compacted := boolToInt(usage.CompactedInTurn)

	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	ts := nowRFC3339()
	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions
		SET tokens_in = tokens_in + ?,
			tokens_out = tokens_out + ?,
			reasoning_tokens = reasoning_tokens + ?,
			cache_read_tokens = cache_read_tokens + ?,
			cache_write_tokens = cache_write_tokens + ?,
			cost_usd = cost_usd + ?,
			last_context_tokens = CASE WHEN ? > 0 OR ? THEN ? ELSE last_context_tokens END,
			last_input_tokens = ?,
			last_output_tokens = ?,
			last_reasoning_tokens = ?,
			last_cache_read_tokens = ?,
			last_cache_write_tokens = ?,
			prompt_cache_expires_at = CASE WHEN ? != '' THEN ? WHEN ? THEN '' ELSE prompt_cache_expires_at END,
			prompt_cache_ttl_ms = CASE WHEN ? > 0 THEN ? ELSE prompt_cache_ttl_ms END,
			auto_compact_threshold = CASE WHEN ? > 0 THEN ? ELSE auto_compact_threshold END,
			last_compacted_at = CASE WHEN ? THEN ? ELSE last_compacted_at END,
			last_turn_at = ?
		WHERE id = ?`,
		tokensIn, tokensOut, reasoning, cacheRead, cacheWrite, costUSD,
		lastCtx, compacted, lastCtx, lastIn, lastOut, lastReason, lastCR, lastCW,
		cacheExpires, cacheExpires, compacted, cacheTTL, cacheTTL,
		compactThreshold, compactThreshold, compacted, ts, ts, id)
	if err != nil {
		return ACPSession{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ACPSession{}, err
	}
	if n == 0 {
		return ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return GetACPSession(ctx, id)
}

// RecordACPSessionCompacted stamps a compaction on the session and resets the
// latest-turn context snapshot to the post-compaction footprint.
func RecordACPSessionCompacted(ctx context.Context, id string, afterContextTokens int) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	afterCtx := max(0, afterContextTokens)
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	ts := nowRFC3339()
	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions
		SET last_compacted_at = ?,
			last_context_tokens = ?,
			last_input_tokens = ?,
			last_output_tokens = 0,
			last_reasoning_tokens = 0,
			last_cache_read_tokens = 0,
			last_cache_write_tokens = 0,
			prompt_cache_expires_at = '',
			prompt_cache_ttl_ms = 0,
			compaction_dismissed = 0
		WHERE id = ?`, ts, afterCtx, afterCtx, id)
	if err != nil {
		return ACPSession{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ACPSession{}, err
	}
	if n == 0 {
		return ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return GetACPSession(ctx, id)
}

// SetACPSessionCompactionDismissed sets whether the compaction prompt is
// dismissed for the session and returns the updated session.
func SetACPSessionCompactionDismissed(ctx context.Context, id string, dismissed bool) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET compaction_dismissed = ? WHERE id = ?`,
		boolToInt(dismissed), id)
	if err != nil {
		return ACPSession{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ACPSession{}, err
	}
	if n == 0 {
		return ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return GetACPSession(ctx, id)
}

// AddACPSessionTokens increments cumulative tokens_in / tokens_out on a
// session and stamps last_turn_at.
func AddACPSessionTokens(ctx context.Context, id string, tokensIn, tokensOut int) (ACPSession, error) {
	return RecordACPSessionUsage(ctx, id, ACPSessionTurnUsage{
		TokensIn:          tokensIn,
		TokensOut:         tokensOut,
		LastContextTokens: max(0, tokensIn),
		LastInputTokens:   max(0, tokensIn),
		LastOutputTokens:  max(0, tokensOut),
	})
}

// SetACPSessionToolsConfig validates toolsConfigJSON as a JSON object, stores
// it on the session, and returns the updated row.
func SetACPSessionToolsConfig(ctx context.Context, id, toolsConfigJSON string) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	cfg, err := normalizeJSONDoc(toolsConfigJSON, "{}")
	if err != nil {
		return ACPSession{}, fmt.Errorf("fabrik: invalid tools_config_json: %w", err)
	}
	if !strings.HasPrefix(cfg, "{") {
		return ACPSession{}, fmt.Errorf("fabrik: tools_config_json must be a JSON object")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET tools_config_json = ? WHERE id = ?`, cfg, id)
	if err != nil {
		return ACPSession{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ACPSession{}, err
	}
	if n == 0 {
		return ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return GetACPSession(ctx, id)
}

// SetACPSessionScope updates a session's scope_json and returns the updated row.
func SetACPSessionScope(ctx context.Context, id, scopeJSON string) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	scope, err := normalizeJSONDoc(scopeJSON, "{}")
	if err != nil {
		return ACPSession{}, fmt.Errorf("fabrik: invalid scope_json: %w", err)
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET scope_json = ? WHERE id = ?`, scope, id)
	if err != nil {
		return ACPSession{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ACPSession{}, err
	}
	if n == 0 {
		return ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return GetACPSession(ctx, id)
}

// ProviderTokenTotals summarizes Fabrik-local tokens across chat sessions and queue jobs.
type ProviderTokenTotals struct {
	Provider       string `json:"provider"`
	ChatSessions   int    `json:"chat_sessions"`
	ChatTokensIn   int    `json:"chat_tokens_in"`
	ChatTokensOut  int    `json:"chat_tokens_out"`
	QueueJobs      int    `json:"queue_jobs"`
	QueueTokensIn  int    `json:"queue_tokens_in"`
	QueueTokensOut int    `json:"queue_tokens_out"`
}

// AggregateTokenTotalsByProvider sums persisted chat session and queue job tokens per provider.
func AggregateTokenTotalsByProvider(ctx context.Context) (map[string]ProviderTokenTotals, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	out := map[string]ProviderTokenTotals{}
	ensure := func(p string) ProviderTokenTotals {
		k := strings.ToLower(strings.TrimSpace(p))
		if k == "" {
			k = "unknown"
		}
		cur := out[k]
		cur.Provider = k
		return cur
	}

	chatRows, err := db.QueryContext(ctx, `
		SELECT provider, COUNT(*), COALESCE(SUM(tokens_in), 0), COALESCE(SUM(tokens_out), 0)
		FROM canvas_acp_sessions
		GROUP BY provider`)
	if err != nil {
		return nil, err
	}
	for chatRows.Next() {
		var p string
		var cnt, tin, tout int
		if scanErr := chatRows.Scan(&p, &cnt, &tin, &tout); scanErr != nil {
			closeQuiet(chatRows)
			return nil, scanErr
		}
		cur := ensure(p)
		cur.ChatSessions += cnt
		cur.ChatTokensIn += tin
		cur.ChatTokensOut += tout
		out[cur.Provider] = cur
	}
	if rowsErr := chatRows.Err(); rowsErr != nil {
		closeQuiet(chatRows)
		return nil, rowsErr
	}
	closeQuiet(chatRows)

	queueRows, err := db.QueryContext(ctx, `
		SELECT provider, COUNT(*), COALESCE(SUM(tokens_in), 0), COALESCE(SUM(tokens_out), 0)
		FROM canvas_queue_jobs
		GROUP BY provider`)
	if err != nil {
		return nil, err
	}
	for queueRows.Next() {
		var p string
		var cnt, tin, tout int
		if scanErr := queueRows.Scan(&p, &cnt, &tin, &tout); scanErr != nil {
			closeQuiet(queueRows)
			return nil, scanErr
		}
		cur := ensure(p)
		cur.QueueJobs += cnt
		cur.QueueTokensIn += tin
		cur.QueueTokensOut += tout
		out[cur.Provider] = cur
	}
	if rowsErr := queueRows.Err(); rowsErr != nil {
		closeQuiet(queueRows)
		return nil, rowsErr
	}
	closeQuiet(queueRows)
	return out, nil
}
