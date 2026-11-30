// Engram observation detection and migration into ~/.fabrik/memory.db.
package migrater

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/sqlmigrate"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func mapMemoryKind(k string) string {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "session_summary":
		// Engram's per-session markdown summaries become Fabrik handoffs,
		// the kind `fabrik mem session-summary` writes.
		return "handoff"
	case "decision", "bugfix", "pattern", "discovery", "handoff", "prompt":
		return strings.ToLower(strings.TrimSpace(k))
	default:
		return "discovery"
	}
}

// engramSourcePath is ~/.engram/engram.db, overridable for tests via
// FABRIK_ENGRAM_DB (mirrors FABRIK_MEMORY_DIR for the target).
func engramSourcePath() string {
	if p := strings.TrimSpace(os.Getenv("FABRIK_ENGRAM_DB")); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".engram", "engram.db")
}

func engramRODSN(path string) string {
	return "file:" + path + "?mode=ro&_pragma=busy_timeout(5000)"
}

func tableColumns(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	return pragmaTableColumns(ctx, db, "observations")
}

func pragmaTableColumns(ctx context.Context, db *sql.DB, table string) (map[string]bool, error) {
	// NOTE: table comes only from fixed internal literals ("observations" /
	// "sessions"), never user input (PRAGMA does not take bound parameters).
	var query string
	switch table {
	case "observations":
		query = `SELECT name FROM pragma_table_info('observations')`
	case "sessions":
		query = `SELECT name FROM pragma_table_info('sessions')`
	default:
		return nil, fmt.Errorf("unsupported table %q", table)
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	cols := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

// engramProjectCandidates returns the Engram project names that belong to
// repoAbs: the absolute path itself (Fabrik stores absolute repo roots as
// project), plus the directory base name in both cases (Engram short names
// like "fabrik" for C:\Arbeit\fabrik). Only rows matching a candidate
// import; other projects' rows stay untouched in the global Engram DB.
func engramProjectCandidates(repoAbs string) []string {
	var out []string
	add := func(s string) {
		if s == "" {
			return
		}
		for _, have := range out {
			if have == s {
				return
			}
		}
		out = append(out, s)
	}
	add(repoAbs)
	base := filepath.Base(repoAbs)
	add(base)
	add(strings.ToLower(base))
	return out
}

func projectFilter(where *string, args *[]any, cols map[string]bool, candidates []string) {
	if !cols["project"] || len(candidates) == 0 {
		return
	}
	place := make([]string, len(candidates))
	for i := range candidates {
		place[i] = "?"
		*args = append(*args, candidates[i])
	}
	if strings.TrimSpace(*where) == "" {
		*where = " WHERE project IN (" + strings.Join(place, ", ") + ")"
	} else {
		*where += " AND project IN (" + strings.Join(place, ", ") + ")"
	}
}

// detectEngram counts live (non-deleted) Engram observations and sessions for
// this repo's project, read-only. A missing source is absent, not an error.
func detectEngram(repoAbs string) (src, target string, obs, sess int, notice string, err error) {
	src = engramSourcePath()
	if src == "" {
		return "", "", 0, 0, "", nil
	}
	if _, serr := os.Stat(src); serr != nil {
		return "", "", 0, 0, "", nil
	}
	ctx := context.Background()
	db, err := sql.Open("sqlite", engramRODSN(src))
	if err != nil {
		return "", "", 0, 0, "", err
	}
	defer closeQuiet(db)
	cols, err := tableColumns(ctx, db)
	if err != nil {
		return "", "", 0, 0, "", err
	}
	if !cols["id"] || !cols["title"] || !cols["content"] {
		return "", "", 0, 0, "", fmt.Errorf("%s: not an Engram observations table", src)
	}
	candidates := engramProjectCandidates(repoAbs)
	where := ""
	var args []any
	if cols["deleted_at"] {
		where = " WHERE deleted_at IS NULL"
	}
	projectFilter(&where, &args, cols, candidates)
	if serr := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM observations`+where, args...).Scan(&obs); serr != nil {
		return "", "", 0, 0, "", serr
	}
	if hasTable(ctx, db, "sessions") {
		scols, serr := sessionColumns(ctx, db)
		if serr != nil {
			return "", "", 0, 0, "", serr
		}
		swhere := ""
		var sargs []any
		projectFilter(&swhere, &sargs, scols, candidates)
		if serr := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions`+swhere, sargs...).Scan(&sess); serr != nil {
			return "", "", 0, 0, "", serr
		}
	}
	target, err = store.MemoryDBPath()
	if err != nil {
		return "", "", 0, 0, "", err
	}
	return src, target, obs, sess, "", nil
}

func hasTable(ctx context.Context, db *sql.DB, name string) bool {
	var have string
	if err := db.QueryRowContext(ctx,
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&have); err != nil {
		return false
	}
	return true
}

// sessionColumns lists columns of the Engram sessions table.
func sessionColumns(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	return pragmaTableColumns(ctx, db, "sessions")
}

type engramObservation struct {
	id        string
	kind      string
	title     string
	body      string
	project   string
	createdAt string
	sessionID sql.NullString
	topicKey  sql.NullString
}

// importEngram is the one-time legacy path (`fabrik migrate` only): it copies
// live Engram observations for this repo's project into the
// Fabrik memory.db (created on demand, FABRIK_MEMORY_DIR-aware),
// preserving ids for stable re-runs, plus Engram sessions rows whose markdown
// summaries are parsed into the Fabrik session fields. The source stays
// read-only and is never modified. Returns (obsInserted, obsPresent,
// sessInserted, sessPresent, err).
func importEngram(ctx context.Context, src, target, repoAbs string) (int, int, int, int, error) {
	if _, err := sqlmigrate.ApplySQLite(ctx, "memory", target); err != nil {
		return 0, 0, 0, 0, err
	}
	candidates := engramProjectCandidates(repoAbs)
	sdb, err := sql.Open("sqlite", engramRODSN(src))
	if err != nil {
		return 0, 0, 0, 0, err
	}
	defer closeQuiet(sdb)
	obs, err := readEngramObservations(ctx, sdb, candidates)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	sessions, err := readEngramSessions(ctx, sdb, candidates)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	return writeEngramToMemory(ctx, target, obs, sessions)
}

func readEngramObservations(ctx context.Context, sdb *sql.DB, candidates []string) ([]engramObservation, error) {
	cols, err := tableColumns(ctx, sdb)
	if err != nil {
		return nil, err
	}
	var optCols []string
	for _, c := range []string{"session_id", "type", "project", "topic_key", "created_at"} {
		if cols[c] {
			optCols = append(optCols, c)
		}
	}
	query := "SELECT id"
	for _, c := range optCols {
		query += ", " + c
	}
	query += ", title, content"
	where := ""
	var args []any
	if cols["deleted_at"] {
		where = " WHERE deleted_at IS NULL"
	}
	projectFilter(&where, &args, cols, candidates)
	rows, err := sdb.QueryContext(ctx, query+" FROM observations"+where+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	idx := map[string]int{}
	for i, c := range optCols {
		idx[c] = i
	}
	now := time.Now().UTC().Format(time.RFC3339)
	var obs []engramObservation
	for rows.Next() {
		o, ok, serr := scanEngramObservation(rows, optCols, idx, now)
		if serr != nil {
			return nil, serr
		}
		if ok {
			obs = append(obs, o)
		}
	}
	return obs, rows.Err()
}

func scanEngramObservation(
	rows *sql.Rows, optCols []string, idx map[string]int, now string,
) (engramObservation, bool, error) {
	vals := make([]any, 1+len(optCols)+2)
	var id, title, body sql.NullString
	optVals := make([]sql.NullString, len(optCols))
	vals[0] = &id
	for i := range optVals {
		vals[1+i] = &optVals[i]
	}
	vals[1+len(optCols)] = &title
	vals[2+len(optCols)] = &body
	if err := rows.Scan(vals...); err != nil {
		return engramObservation{}, false, err
	}
	if !id.Valid || !title.Valid || !body.Valid {
		return engramObservation{}, false, nil
	}
	get := func(c string) string {
		if i, ok := idx[c]; ok && optVals[i].Valid {
			return optVals[i].String
		}
		return ""
	}
	var session, topic sql.NullString
	if s := get("session_id"); s != "" {
		session = sql.NullString{String: s, Valid: true}
	}
	if t := get("topic_key"); t != "" {
		topic = sql.NullString{String: t, Valid: true}
	}
	created := firstNonEmpty(get("created_at"), now)
	return engramObservation{
		id:        strings.TrimSpace(id.String),
		sessionID: session,
		kind:      mapMemoryKind(get("type")),
		title:     title.String,
		body:      body.String,
		project:   get("project"),
		topicKey:  topic,
		createdAt: created,
	}, true, nil
}

func writeEngramToMemory(
	ctx context.Context, target string, obs []engramObservation, sessions []engramSession,
) (int, int, int, int, error) {
	tdb, err := sql.Open("sqlite", sqliteutil.DSN(target))
	if err != nil {
		return 0, 0, 0, 0, err
	}
	defer closeQuiet(tdb)
	tx, err := tdb.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	rollback := func() { rollbackQuiet(tx) }
	inserted, present, err := insertEngramObservations(ctx, tx, obs)
	if err != nil {
		rollback()
		return inserted, present, 0, 0, err
	}
	sessIns, sessPresent, err := insertEngramSessions(ctx, tx, sessions)
	if err != nil {
		rollback()
		return inserted, present, sessIns, sessPresent, err
	}
	if err := tx.Commit(); err != nil {
		return inserted, present, sessIns, sessPresent, err
	}
	return inserted, present, sessIns, sessPresent, nil
}

func insertEngramObservations(
	ctx context.Context, tx *sql.Tx, obs []engramObservation,
) (inserted, present int, err error) {
	for _, o := range obs {
		var have string
		if err := tx.QueryRowContext(ctx, `SELECT id FROM observations WHERE id = ?`, o.id).Scan(&have); err == nil {
			present++
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO observations (id, session_id, project, kind, title, body, topic_key, symbol_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, NULL, ?)`,
			o.id, o.sessionID, o.project, o.kind, o.title, o.body, o.topicKey, o.createdAt,
		); err != nil {
			return inserted, present, fmt.Errorf("import engram observation %s: %w", o.id, err)
		}
		var rowid int64
		if err := tx.QueryRowContext(ctx, `SELECT rowid FROM observations WHERE id = ?`, o.id).Scan(&rowid); err != nil {
			return inserted, present, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO observations_fts (rowid, title, body) VALUES (?, ?, ?)`,
			rowid, o.title, o.body); err != nil {
			return inserted, present, err
		}
		inserted++
	}
	return inserted, present, nil
}
