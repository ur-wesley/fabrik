package canvasstore

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// UsageAnalyticsFilter scopes analytics queries.
type UsageAnalyticsFilter struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	Days        int
	RepoPath    string
	Attribution string // all | standalone | squad
	SquadID     string
}

// UsageErrorDailyPoint is one day/class error count.
type UsageErrorDailyPoint struct {
	Day   string `json:"day"`
	Class string `json:"class"`
	Count int    `json:"count"`
}

// UsageAgentStat aggregates usage per agent.
type UsageAgentStat struct {
	AgentID   string  `json:"agent_id"`
	TokensIn  int     `json:"tokens_in"`
	TokensOut int     `json:"tokens_out"`
	CostUSD   float64 `json:"cost_usd"`
	Events    int     `json:"events"`
}

// UsageSquadMemberStat is one member breakdown row.
type UsageSquadMemberStat struct {
	AgentID   string  `json:"agent_id"`
	IsLeader  bool    `json:"is_leader"`
	TokensIn  int     `json:"tokens_in"`
	TokensOut int     `json:"tokens_out"`
	CostUSD   float64 `json:"cost_usd"`
	Events    int     `json:"events"`
}

// UsageSquadStat aggregates usage per squad with member breakdown.
type UsageSquadStat struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	SquadID   string                 `json:"squad_id"`
	TokensIn  int                    `json:"tokens_in"`
	TokensOut int                    `json:"tokens_out"`
	CostUSD   float64                `json:"cost_usd"`
	Events    int                    `json:"events"`
	Members   []UsageSquadMemberStat `json:"members"`
}

// UsageErrorMix rows.
type UsageErrorMix struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// UsageErrorAnalytics is the error side of attribution analytics.
type UsageErrorAnalytics struct {
	DailyByClass []UsageErrorDailyPoint `json:"daily_by_class"`
	MixByClass   []UsageErrorMix        `json:"mix_by_class"`
	MixByCode    []UsageErrorMix        `json:"mix_by_code"`
	ByAgent      []UsageErrorMix        `json:"by_agent"`
	BySquad      []UsageErrorMix        `json:"by_squad"`
}

// UsageAndErrorTotals extends totals with run/failure stats.
type UsageAndErrorTotals struct {
	UsageTotals
	DurationMS   int64   `json:"duration_ms"`
	FinishedRuns int     `json:"finished_runs"`
	FailedRuns   int     `json:"failed_runs"`
	FailureRate  float64 `json:"failure_rate"`
}

// UsageAndErrorAnalytics is the full payload for Usage | Errors tabs.
type UsageAndErrorAnalytics struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	Totals  UsageAndErrorTotals `json:"totals"`
	Daily   []UsageDailyPoint   `json:"daily"`
	ByAgent []UsageAgentStat    `json:"by_agent"`
	BySquad []UsageSquadStat    `json:"by_squad"`
	Errors  UsageErrorAnalytics `json:"errors"`
}

// joinSQL concatenates SQL fragments. Every argument is a compile-time constant
// assembled in this package (WHERE / GROUP BY clauses), never caller input, so the
// concatenation carries no injection surface.
func joinSQL(parts ...string) string {
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts, "")
}

func nowMinusDays(days int) string {
	if days <= 0 {
		days = 30
	}
	return time.Now().UTC().AddDate(0, 0, -days).Format(tokenUsageTimeLayout)
}

func usageWhere(filter UsageAnalyticsFilter) (string, []any) {
	var conds []string
	var args []any
	conds = append(conds, "created_at >= ?")
	args = append(args, nowMinusDays(filter.Days))
	if strings.TrimSpace(filter.RepoPath) != "" {
		conds = append(conds, "repo_path = ?")
		args = append(args, strings.TrimSpace(filter.RepoPath))
	}
	switch strings.ToLower(strings.TrimSpace(filter.Attribution)) {
	case "standalone":
		conds = append(conds, "(squad_id = '' OR squad_id IS NULL)")
	case "squad":
		if strings.TrimSpace(filter.SquadID) != "" {
			conds = append(conds, "squad_id = ?")
			args = append(args, strings.TrimSpace(filter.SquadID))
		} else {
			conds = append(conds, "squad_id != ''")
		}
	}
	return "WHERE " + strings.Join(conds, " AND "), args
}

// QueryUsageAndErrorAnalytics aggregates usage + error analytics.
func QueryUsageAndErrorAnalytics(ctx context.Context, filter UsageAnalyticsFilter) (UsageAndErrorAnalytics, error) {
	out := UsageAndErrorAnalytics{
		Daily:   []UsageDailyPoint{},
		ByAgent: []UsageAgentStat{},
		BySquad: []UsageSquadStat{},
		Errors: UsageErrorAnalytics{
			DailyByClass: []UsageErrorDailyPoint{},
			MixByClass:   []UsageErrorMix{},
			MixByCode:    []UsageErrorMix{},
			ByAgent:      []UsageErrorMix{},
			BySquad:      []UsageErrorMix{},
		},
	}
	db, err := OpenReadOnly(ctx)
	if err != nil {
		return out, err
	}
	if db == nil {
		return out, nil
	}
	defer releaseDB(db)

	where, args := usageWhere(filter)

	var t UsageAndErrorTotals
	var finished int
	if rerr := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(tokens_in),0), COALESCE(SUM(tokens_out),0),
		COALESCE(SUM(cache_read),0), COALESCE(SUM(cache_write),0), COALESCE(SUM(cost_usd),0),
		COALESCE(SUM(duration_ms),0), COUNT(*) FROM canvas_token_usage_events `+where,
		args...).Scan(&t.TokensIn, &t.TokensOut, &t.CacheRead, &t.CacheWrite, &t.CostUSD,
		&t.DurationMS, &finished); rerr != nil {
		if strings.Contains(rerr.Error(), "no such column") || strings.Contains(rerr.Error(), "no such table") {
			return out, nil
		}
		return out, rerr
	}
	if t.TokensIn > 0 {
		t.CacheHitRate = float64(t.CacheRead) / float64(t.TokensIn)
	}
	t.FinishedRuns = finished
	out.Totals = t

	if rows, rerr := db.QueryContext(ctx, joinSQL(`SELECT substr(created_at,1,10), SUM(tokens_in), SUM(tokens_out),
		SUM(cache_read), SUM(cache_write), SUM(cost_usd) FROM canvas_token_usage_events `, where,
		` GROUP BY 1 ORDER BY 1`), args...); rerr == nil {
		func() {
			defer closeQuiet(rows)
			for rows.Next() {
				var p UsageDailyPoint
				if serr := rows.Scan(&p.Day, &p.TokensIn, &p.TokensOut, &p.CacheRead, &p.CacheWrite, &p.CostUSD); serr != nil {
					return
				}
				p.Provider = "all"
				out.Daily = append(out.Daily, p)
			}
			if rerr := rows.Err(); rerr != nil {
				// Best-effort analytics: a partial read is still reported.
				return
			}
		}()
	}

	if rows, rerr := db.QueryContext(ctx,
		joinSQL(`SELECT agent_profile_id, SUM(tokens_in), SUM(tokens_out), SUM(cost_usd), COUNT(*)
		FROM canvas_token_usage_events `, where,
			` GROUP BY agent_profile_id ORDER BY SUM(tokens_in)+SUM(tokens_out) DESC`), args...); rerr == nil {
		func() {
			defer closeQuiet(rows)
			for rows.Next() {
				var s UsageAgentStat
				if serr := rows.Scan(&s.AgentID, &s.TokensIn, &s.TokensOut, &s.CostUSD, &s.Events); serr != nil {
					return
				}
				out.ByAgent = append(out.ByAgent, s)
			}
			if rerr := rows.Err(); rerr != nil {
				// Best-effort analytics: a partial read is still reported.
				return
			}
		}()
	}

	out.BySquad = querySquadUsage(ctx, db, where, args)

	out.Errors = queryJobErrorAnalytics(ctx, db, filter)
	failed := 0
	for _, m := range out.Errors.MixByCode {
		failed += m.Count
	}
	out.Totals.FailedRuns = failed
	if out.Totals.FinishedRuns > 0 {
		out.Totals.FailureRate = float64(failed) / float64(max(1, out.Totals.FinishedRuns))
	}
	return out, nil
}

// querySquadUsage rolls token usage up per squad and member and flags each squad's
// leader row. It is best-effort: a failed read yields no squad rows.
func querySquadUsage(ctx context.Context, db *sql.DB, where string, args []any) []UsageSquadStat {
	rows, rerr := db.QueryContext(ctx,
		joinSQL(`SELECT squad_id, agent_profile_id, SUM(tokens_in), SUM(tokens_out), SUM(cost_usd), COUNT(*)
		FROM canvas_token_usage_events `, where, ` GROUP BY squad_id, agent_profile_id`), args...)
	if rerr != nil {
		return nil
	}
	defer closeQuiet(rows)
	totals := map[string]*UsageSquadStat{}
	for rows.Next() {
		var sq, ag string
		var ti, to, ev int
		var cost float64
		if serr := rows.Scan(&sq, &ag, &ti, &to, &cost, &ev); serr != nil {
			return nil
		}
		if strings.TrimSpace(sq) == "" {
			continue
		}
		st := totals[sq]
		if st == nil {
			st = &UsageSquadStat{SquadID: sq, Members: []UsageSquadMemberStat{}}
			totals[sq] = st
		}
		st.TokensIn += ti
		st.TokensOut += to
		st.CostUSD += cost
		st.Events += ev
		st.Members = append(st.Members, UsageSquadMemberStat{AgentID: ag, TokensIn: ti, TokensOut: to,
			CostUSD: cost, Events: ev})
	}
	if serr := rows.Err(); serr != nil {
		return nil
	}
	out := make([]UsageSquadStat, 0, len(totals))
	for _, st := range totals {
		if sq, gerr := GetSquad(ctx, st.SquadID); gerr == nil {
			for i := range st.Members {
				if st.Members[i].AgentID == sq.LeaderID {
					st.Members[i].IsLeader = true
				}
			}
		}
		out = append(out, *st)
	}
	return out
}

func queryJobErrorAnalytics(ctx context.Context, db *sql.DB, filter UsageAnalyticsFilter) UsageErrorAnalytics {
	out := UsageErrorAnalytics{
		DailyByClass: []UsageErrorDailyPoint{},
		MixByClass:   []UsageErrorMix{},
		MixByCode:    []UsageErrorMix{},
		ByAgent:      []UsageErrorMix{},
		BySquad:      []UsageErrorMix{},
	}
	since := nowMinusDays(filter.Days)
	var repoCond string
	var repoArgs []any
	if strings.TrimSpace(filter.RepoPath) != "" {
		repoCond = "AND repo_path = ?"
		repoArgs = append(repoArgs, strings.TrimSpace(filter.RepoPath))
	}
	query := func(label, group string) []UsageErrorMix {
		args := append([]any{since}, repoArgs...)
		rows, err := db.QueryContext(ctx, joinSQL(`SELECT `, group,
			`, COUNT(*) FROM canvas_queue_jobs
			WHERE status = 'failed' AND failure_code != '' AND created_at >= ? `, repoCond,
			` GROUP BY `, group, ` ORDER BY COUNT(*) DESC`), args...)
		if err != nil {
			return []UsageErrorMix{}
		}
		defer closeQuiet(rows)
		_ = label
		var res []UsageErrorMix
		for rows.Next() {
			var k string
			var n int
			if serr := rows.Scan(&k, &n); serr != nil {
				break
			}
			if strings.TrimSpace(k) == "" {
				k = "unknown"
			}
			res = append(res, UsageErrorMix{Key: k, Count: n})
		}
		if serr := rows.Err(); serr != nil {
			return []UsageErrorMix{}
		}
		if res == nil {
			res = []UsageErrorMix{}
		}
		return res
	}
	out.MixByCode = query("code", "failure_code")
	out.ByAgent = query("agent", "agent_profile_id")
	out.BySquad = query("squad", "squad_id")
	// Class mix derived from code prefixes (text before '.').
	classCounts := map[string]int{}
	for _, m := range out.MixByCode {
		class := m.Key
		if idx := strings.Index(class, "."); idx > 0 {
			class = class[:idx]
		}
		classCounts[class] += m.Count
	}
	for k, n := range classCounts {
		out.MixByClass = append(out.MixByClass, UsageErrorMix{Key: k, Count: n})
	}
	if out.MixByClass == nil {
		out.MixByClass = []UsageErrorMix{}
	}
	// Daily by class: group by day + code prefix is expensive; approximate with daily failed counts.
	if rows, err := db.QueryContext(ctx,
		joinSQL(`SELECT substr(created_at,1,10), failure_code, COUNT(*) FROM canvas_queue_jobs
		WHERE status = 'failed' AND failure_code != '' AND created_at >= ? `, repoCond,
			` GROUP BY 1, 2 ORDER BY 1`),
		append([]any{since}, repoArgs...)...); err == nil {
		func() {
			defer closeQuiet(rows)
			for rows.Next() {
				var day, code string
				var n int
				if serr := rows.Scan(&day, &code, &n); serr != nil {
					return
				}
				class := code
				if idx := strings.Index(class, "."); idx > 0 {
					class = class[:idx]
				}
				out.DailyByClass = append(out.DailyByClass, UsageErrorDailyPoint{Day: day, Class: class, Count: n})
			}
			if rerr := rows.Err(); rerr != nil {
				// Best-effort analytics: a partial read is still reported.
				return
			}
			if rerr := rows.Err(); rerr != nil {
				// Best-effort analytics: a partial read is still reported.
				return
			}
		}()
	}
	return out
}
