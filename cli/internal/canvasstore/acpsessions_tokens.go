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

	res, err := db.ExecContext(ctx, `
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

	res, err := db.ExecContext(ctx, `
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

// AddACPSessionTokens increments cumulative tokens_in / tokens_out on a
// session and stamps last_turn_at.
func AddACPSessionTokens(ctx context.Context, id string, tokensIn, tokensOut int) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	tokensIn = max(0, tokensIn)
	tokensOut = max(0, tokensOut)
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	ts := nowRFC3339()
	res, err := db.ExecContext(ctx, `
		UPDATE canvas_acp_sessions
		SET tokens_in = tokens_in + ?, tokens_out = tokens_out + ?, last_turn_at = ?
		WHERE id = ?`, tokensIn, tokensOut, ts, id)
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

	res, err := db.ExecContext(ctx, `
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
		if err := chatRows.Scan(&p, &cnt, &tin, &tout); err != nil {
			chatRows.Close()
			return nil, err
		}
		cur := ensure(p)
		cur.ChatSessions += cnt
		cur.ChatTokensIn += tin
		cur.ChatTokensOut += tout
		out[cur.Provider] = cur
	}
	if err := chatRows.Err(); err != nil {
		chatRows.Close()
		return nil, err
	}
	chatRows.Close()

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
		if err := queueRows.Scan(&p, &cnt, &tin, &tout); err != nil {
			queueRows.Close()
			return nil, err
		}
		cur := ensure(p)
		cur.QueueJobs += cnt
		cur.QueueTokensIn += tin
		cur.QueueTokensOut += tout
		out[cur.Provider] = cur
	}
	if err := queueRows.Err(); err != nil {
		queueRows.Close()
		return nil, err
	}
	queueRows.Close()
	return out, nil
}
