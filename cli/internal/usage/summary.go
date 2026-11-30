package usage

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

type SummaryOptions struct {
	SessionID string
	Project   string
}

type KindNameCount struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Summary struct {
	ByKindName    []KindNameCount `json:"by_kind_name"`
	QuestionCount int             `json:"question_count"`
	ErrorCount    int             `json:"error_count"`
}

func SummaryQuery(ctx context.Context, opt SummaryOptions) (Summary, error) {
	db, err := memory.OpenReadOnly(ctx)
	if err != nil {
		return Summary{}, err
	}
	if db == nil {
		return Summary{}, nil
	}
	defer memory.CloseDB(db)

	where := []string{"1=1"}
	args := []any{}
	if sid := strings.TrimSpace(opt.SessionID); sid != "" {
		where = append(where, "session_id = ?")
		args = append(args, sid)
	}
	if proj := strings.TrimSpace(opt.Project); proj != "" {
		where = append(where, "project = ?")
		args = append(args, proj)
	}
	clause := strings.Join(where, " AND ")

	var out Summary
	err = db.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM usage_events WHERE %s AND kind = 'question'`, clause), args...).Scan(&out.QuestionCount)
	if err != nil {
		return Summary{}, err
	}
	err = db.QueryRowContext(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM usage_events WHERE %s AND status = 'error'`, clause), args...).Scan(&out.ErrorCount)
	if err != nil {
		return Summary{}, err
	}

	rows, err := db.QueryContext(ctx, fmt.Sprintf(`
		SELECT kind, name, COUNT(*) AS n FROM usage_events
		WHERE %s GROUP BY kind, name ORDER BY n DESC, kind, name`, clause), args...)
	if err != nil {
		return Summary{}, err
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort read cleanup; query results already collected.
		rows.Close()
	}()
	for rows.Next() {
		var row KindNameCount
		if err := rows.Scan(&row.Kind, &row.Name, &row.Count); err != nil {
			return Summary{}, err
		}
		out.ByKindName = append(out.ByKindName, row)
	}
	return out, rows.Err()
}

func PrintSummaryJSON(w io.Writer, s Summary) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(s)
}
