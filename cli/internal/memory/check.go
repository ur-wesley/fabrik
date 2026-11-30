package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/listen"
	"github.com/ur-wesley/fabrik/cli/internal/sqlmigrate"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type CheckResult struct {
	Memory       string   `json:"memory"`
	MemoryPath   string   `json:"memory_path"`
	Projects     []string `json:"projects,omitempty"`
	SchemaMemory int      `json:"schema_memory,omitempty"`
	Observations int      `json:"observations,omitempty"`
	Sessions     int      `json:"sessions,omitempty"`
}

func Check(ctx context.Context) (CheckResult, error) {
	path, err := store.MemoryDBPath()
	if err != nil {
		return CheckResult{}, err
	}
	res := CheckResult{MemoryPath: path}
	if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
		res.Memory = "missing"
		return res, nil
	} else if statErr != nil {
		return CheckResult{}, statErr
	}

	changed, err := sqlmigrate.ApplySQLite(ctx, "memory", path)
	if err != nil {
		return CheckResult{}, err
	}
	if changed {
		listen.SignalMemory() //nolint:contextcheck // no ctx API.
	}

	res.Memory = "ok"

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return CheckResult{}, err
	}
	defer releaseDB(db)
	if v, verErr := sqlmigrate.CurrentVersion(ctx, db); verErr == nil {
		res.SchemaMemory = v
	}

	if pingErr := db.PingContext(ctx); pingErr != nil {
		return CheckResult{}, pingErr
	}
	if obsErr := countTable(ctx, db, "observations", &res.Observations); obsErr != nil {
		return CheckResult{}, obsErr
	}
	if sessErr := countTable(ctx, db, "sessions", &res.Sessions); sessErr != nil {
		return CheckResult{}, sessErr
	}
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT project FROM observations WHERE project != '' ORDER BY project`)
	if err != nil {
		return CheckResult{}, err
	}
	defer closeQuiet(rows)
	for rows.Next() {
		var p string
		if scanErr := rows.Scan(&p); scanErr != nil {
			return CheckResult{}, scanErr
		}
		res.Projects = append(res.Projects, p)
	}
	return res, rows.Err()
}

func countTable(ctx context.Context, db *sql.DB, table string, out *int) error {
	switch table {
	case "observations", "sessions":
	default:
		return fmt.Errorf("fabrik: invalid table %q", table)
	}
	return db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(out)
}

func PrintCheck(w io.Writer, r CheckResult) {
	if r.Memory == "missing" {
		writef(w, "memory missing\n")
		return
	}
	writef(w, "memory ok  observations %d  projects %d\n", r.Observations, len(r.Projects))
}

func PrintCheckJSON(w io.Writer, r CheckResult) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}
