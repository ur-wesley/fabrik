package memory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/clierr"
)

type SearchOptions struct {
	Query   string
	Project string
	Kind    string
	Limit   int
	Offset  int
	// AllProjects mirrors the mem_search all_projects argument
	// (default true when Project is omitted). When Project is set,
	// results narrow to that project regardless of this flag.
	AllProjects bool
}

func Search(ctx context.Context, opt SearchOptions) ([]Observation, error) {
	ftsQ, err := buildFTSQuery(opt.Query)
	if err != nil {
		return nil, err
	}
	limit := opt.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 {
		return nil, clierr.Usage("fabrik: --limit must be between 1 and 100")
	}
	offset := opt.Offset
	if offset < 0 {
		return nil, clierr.Usage("fabrik: --offset must be >= 0")
	}

	db, _, err := openDB(ctx, false)
	if err != nil {
		return nil, err
	}
	if db == nil {
		if opt.Project != "" {
			return nil, fmt.Errorf("%w\nknown: ", ErrProjectNotFound)
		}
		return []Observation{}, nil
	}
	defer releaseDB(db)

	var matchedProjects []string
	if opt.Project != "" {
		projects, listErr := listProjects(ctx, db)
		if listErr != nil {
			return nil, listErr
		}
		matchedProjects = matchProjects(projects, opt.Project)
		if len(matchedProjects) == 0 {
			return nil, fmt.Errorf("%w\nknown: %s", ErrProjectNotFound, strings.Join(projects, ", "))
		}
	}

	q := `
		SELECT o.id, o.session_id, o.project, o.kind, o.title, o.body, o.symbol_id, o.created_at, o.updated_at
		FROM observations o
		INNER JOIN observations_fts fts ON o.rowid = fts.rowid
		WHERE observations_fts MATCH ? AND o.deleted_at IS NULL`
	args := []any{ftsQ}
	if pClause, pArgs := projectFilterSQL("o.project", matchedProjects); pClause != "" {
		q += pClause //nolint:gosec // clause uses allowlisted columns; values are bound args.
		args = append(args, pArgs...)
	}
	if opt.Kind != "" {
		q += ` AND o.kind = ?`
		args = append(args, opt.Kind)
	}
	q += ` ORDER BY bm25(observations_fts), o.created_at DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)

	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []Observation
	for rows.Next() {
		o, scanErr := scanObservation(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func buildFTSQuery(q string) (string, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return "", clierr.Usage("fabrik: search query is required")
	}
	if strings.Contains(q, `"`) {
		return "", errors.New(`fabrik: search query must not contain "`)
	}
	if utf8.RuneCountInString(q) > 200 {
		return "", errors.New("fabrik: search query must be at most 200 runes")
	}
	words := strings.Fields(q)
	if len(words) == 0 {
		return "", clierr.Usage("fabrik: search query is required")
	}
	parts := make([]string, 0, len(words))
	for _, w := range words {
		parts = append(parts, ftsQuoteToken(w)+"*")
	}
	return strings.Join(parts, " "), nil
}

func ftsQuoteToken(s string) string {
	s = strings.ReplaceAll(s, `"`, `""`)
	return `"` + s + `"`
}

func PrintSearchJSON(w io.Writer, obs []Observation) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(obs)
}

func PrintSearch(w io.Writer, obs []Observation) {
	if len(obs) == 0 {
		writeln(w, "no matches")
		return
	}
	for _, o := range obs {
		writef(w, "%s  %s\n", o.ID, o.Title)
	}
}
