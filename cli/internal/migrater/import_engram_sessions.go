// Engram session reading and markdown summary parsing for `fabrik migrate`.
package migrater

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type engramSession struct {
	id           string
	startedAt    string
	goal         string
	discoveries  string
	accomplished string
	nextSteps    string
	files        string
	endedAt      sql.NullString
}

// readEngramSessions reads this repo's Engram sessions rows (project-scoped).
// A missing sessions table (older Engram DBs) yields no rows, never an error.
func readEngramSessions(ctx context.Context, sdb *sql.DB, candidates []string) ([]engramSession, error) {
	if !hasTable(ctx, sdb, "sessions") {
		return nil, nil
	}
	scols, err := sessionColumns(ctx, sdb)
	if err != nil {
		return nil, err
	}
	cols := []string{"id"}
	for _, c := range []string{"project", "started_at", "ended_at", "summary"} {
		if scols[c] {
			cols = append(cols, c)
		}
	}
	where := ""
	var args []any
	projectFilter(&where, &args, scols, candidates)
	//nolint:gosec // G202: cols are allowlisted fixed names; values stay bound args.
	rows, err := sdb.QueryContext(ctx, `SELECT `+strings.Join(cols, ", ")+` FROM sessions`+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	pos := map[string]int{}
	for i, c := range cols {
		pos[c] = i
	}
	now := time.Now().UTC().Format(time.RFC3339)
	var out []engramSession
	for rows.Next() {
		vals := make([]any, len(cols))
		cells := make([]sql.NullString, len(cols))
		for i := range cells {
			vals[i] = &cells[i]
		}
		if err := rows.Scan(vals...); err != nil {
			return nil, err
		}
		get := func(c string) string {
			if i, ok := pos[c]; ok && cells[i].Valid {
				return cells[i].String
			}
			return ""
		}
		id := strings.TrimSpace(get("id"))
		if id == "" {
			continue
		}
		started := firstNonEmpty(get("started_at"), now)
		var ended sql.NullString
		if e := get("ended_at"); e != "" {
			ended = sql.NullString{String: e, Valid: true}
		}
		goal, discoveries, accomplished, nextSteps, files := parseSessionSummary(get("summary"))
		out = append(out, engramSession{
			id: id, startedAt: started, endedAt: ended,
			goal: goal, discoveries: discoveries, accomplished: accomplished,
			nextSteps: nextSteps, files: files,
		})
	}
	return out, rows.Err()
}

func insertEngramSessions(
	ctx context.Context, tx *sql.Tx, sessions []engramSession,
) (sessIns, sessPresent int, err error) {
	for _, s := range sessions {
		var have string
		if err := tx.QueryRowContext(ctx, `SELECT id FROM sessions WHERE id = ?`, s.id).Scan(&have); err == nil {
			sessPresent++
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sessions (id, actor, started_at, ended_at, goal, discoveries, accomplished, next_steps, files)
			VALUES (?, '', ?, ?, ?, ?, ?, ?, ?)`,
			s.id, s.startedAt, s.endedAt, s.goal, s.discoveries, s.accomplished, s.nextSteps, s.files,
		); err != nil {
			return sessIns, sessPresent, fmt.Errorf("import engram session %s: %w", s.id, err)
		}
		sessIns++
	}
	return sessIns, sessPresent, nil
}

// parseSessionSummary splits an Engram session markdown summary into the
// Fabrik session fields. Text before the first ## heading becomes the goal;
// known headings (goal, discoveries, accomplished, next steps, files) fill
// their field; ## Instructions has no Fabrik column and folds into
// discoveries. Heading-less text is the goal as-is.
func parseSessionSummary(text string) (goal, discoveries, accomplished, nextSteps, files string) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		return "", "", "", "", ""
	}
	buckets := map[string]*string{
		"goal": &goal, "discoveries": &discoveries, "accomplished": &accomplished,
		"next steps": &nextSteps, "next_steps": &nextSteps, "next": &nextSteps,
		"files": &files, "instructions": &discoveries,
	}
	current := &goal
	flush := func(line string) {
		// Blank lines are skipped: buckets join with single newlines so
		// re-imports stay byte-stable regardless of source spacing.
		if strings.TrimSpace(line) == "" {
			return
		}
		if *current == "" {
			*current = line
		} else {
			*current += "\n" + line
		}
	}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if h, ok := strings.CutPrefix(trimmed, "##"); ok {
			name := strings.ToLower(strings.TrimSpace(strings.Trim(h, "# ")))
			if b, known := buckets[name]; known {
				current = b
				continue
			}
			// Unknown heading: keep its text in the current bucket so
			// nothing is silently dropped.
			flush(trimmed)
			continue
		}
		flush(strings.TrimRight(line, " \t"))
	}
	return strings.TrimSpace(goal), strings.TrimSpace(discoveries),
		strings.TrimSpace(accomplished), strings.TrimSpace(nextSteps), strings.TrimSpace(files)
}
