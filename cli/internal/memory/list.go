package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/clierr"
)

type KindCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

type ListOptions struct {
	Project string
	Kind    string
	Limit   int
	Offset  int
}

type ListResult struct {
	Observations []Observation `json:"observations"`
	Kinds        []KindCount   `json:"kinds"`
	Total        int           `json:"total"`
	SessionCount int           `json:"session_count"`
}

func List(ctx context.Context, opt ListOptions) (ListResult, error) {
	limit := opt.Limit
	if limit <= 0 {
		limit = 40
	}
	if limit < 1 || limit > 100 {
		return ListResult{}, clierr.Usage("fabrik: --limit must be between 1 and 100")
	}
	offset := opt.Offset
	if offset < 0 {
		return ListResult{}, clierr.Usage("fabrik: --offset must be >= 0")
	}

	db, _, err := openDB(ctx, false)
	if err != nil {
		return ListResult{}, err
	}
	if db == nil {
		return ListResult{Observations: []Observation{}, Kinds: []KindCount{}}, nil
	}
	defer releaseDB(db)

	var matchedProjects []string
	if opt.Project != "" {
		projects, listErr := listProjects(ctx, db)
		if listErr != nil {
			return ListResult{}, listErr
		}
		matchedProjects = matchProjects(projects, opt.Project)
		if len(matchedProjects) == 0 {
			return ListResult{}, fmt.Errorf("%w\nknown: %s", ErrProjectNotFound, strings.Join(projects, ", "))
		}
	}

	kinds, err := loadKindCounts(ctx, db, matchedProjects)
	if err != nil {
		return ListResult{}, err
	}

	where, args := listWhere(matchedProjects, opt.Kind)
	total, err := countObservations(ctx, db, where, args)
	if err != nil {
		return ListResult{}, err
	}

	var sessionCount int
	if countErr := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions`).Scan(&sessionCount); countErr != nil {
		return ListResult{}, countErr
	}

	//nolint:gosec // where/pClause use allowlisted columns; values are bound args.
	q := `
		SELECT id, session_id, project, kind, title, body, symbol_id, created_at, updated_at
		FROM observations WHERE deleted_at IS NULL` + where +
		` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`
	listArgs := append(append([]any{}, args...), limit, offset)

	rows, err := db.QueryContext(ctx, q, listArgs...)
	if err != nil {
		return ListResult{}, err
	}
	defer closeQuiet(rows)
	var obs []Observation
	for rows.Next() {
		o, scanErr := scanObservation(rows)
		if scanErr != nil {
			return ListResult{}, scanErr
		}
		obs = append(obs, o)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return ListResult{}, rowsErr
	}
	if obs == nil {
		obs = []Observation{}
	}

	return ListResult{
		Observations: obs,
		Total:        total,
		SessionCount: sessionCount,
		Kinds:        kinds,
	}, nil
}

func listWhere(projects []string, kind string) (clause string, args []any) {
	if pClause, pArgs := projectFilterSQL("project", projects); pClause != "" {
		clause += pClause
		args = append(args, pArgs...)
	}
	if kind != "" {
		clause += ` AND kind = ?`
		args = append(args, kind)
	}
	return clause, args
}

func countObservations(ctx context.Context, db *sql.DB, where string, args []any) (int, error) {
	var n int
	q := `SELECT COUNT(*) FROM observations WHERE deleted_at IS NULL` + where
	if err := db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func loadKindCounts(ctx context.Context, db *sql.DB, projects []string) ([]KindCount, error) {
	q := `SELECT kind, COUNT(*) FROM observations WHERE deleted_at IS NULL`
	pClause, args := projectFilterSQL("project", projects)
	q += pClause //nolint:gosec // clause uses allowlisted columns; values are bound args.
	q += ` GROUP BY kind ORDER BY kind`

	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []KindCount
	for rows.Next() {
		var k KindCount
		if scanErr := rows.Scan(&k.Kind, &k.Count); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, k)
	}
	if out == nil {
		out = []KindCount{}
	}
	return out, rows.Err()
}

func PrintListJSON(w io.Writer, r ListResult) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func PrintList(w io.Writer, r ListResult) {
	if len(r.Observations) == 0 {
		writeln(w, "no observations")
		return
	}
	for _, o := range r.Observations {
		writef(w, "%s  %s\n", o.ID, o.Title)
	}
}
