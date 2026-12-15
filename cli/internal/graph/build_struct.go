package graph

import (
	"context"
	"database/sql"
	"sort"
	"strings"
)

// persistStruct writes inherits/implements/member edges (textual targets
// bound via the symbol index; unresolvable dropped). scope mirrors
// persistCalls.
func (d *DB) persistStruct(
	ctx context.Context, extracts map[string]fileExtract, idx *resolveIndex,
	_ map[string]*LangStats, scope map[string]bool,
) error {
	type row struct {
		src, dst, kind, conf string
		line                 int
	}
	var rows []row
	seen := map[string]bool{}
	for rel, fe := range extracts {
		for _, e := range fe.Struct {
			dst := resolveStructTarget(idx, e.To)
			if dst == "" {
				continue
			}
			src := symID(rel, e.From)
			key := src + "|" + dst + "|" + e.Kind
			if seen[key] {
				continue
			}
			seen[key] = true
			rows = append(rows, row{src, dst, e.Kind, "extracted", e.Line})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].src != rows[j].src {
			return rows[i].src < rows[j].src
		}
		if rows[i].dst != rows[j].dst {
			return rows[i].dst < rows[j].dst
		}
		return rows[i].kind < rows[j].kind
	})
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackTx(tx)
	if scope == nil {
		const delStruct = `DELETE FROM edges WHERE kind IN ('inherits','implements','member')`
		if _, err := tx.ExecContext(ctx, delStruct); err != nil {
			return err
		}
	} else {
		for _, kind := range []string{"inherits", "implements", "member"} {
			if err := deleteScopedEdgesExec(ctx, tx, scope, kind); err != nil {
				return err
			}
		}
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO edges (src, dst, kind, confidence, weight, candidates, line)
		VALUES (?, ?, ?, ?, ?, 1, ?)`)
	if err != nil {
		return err
	}
	defer closeStmt(stmt)
	for _, r := range rows {
		if _, err := stmt.ExecContext(ctx, r.src, r.dst, r.kind, r.conf, edgeWeight(r.conf), 1, r.line); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func resolveStructTarget(idx *resolveIndex, target string) string {
	if ids := idx.byQualified[target]; len(ids) > 0 {
		return ids[0]
	}
	if ids := idx.byShort[lastSegRef(target)]; len(ids) > 0 {
		return ids[0]
	}
	return ""
}

// persistRoutes writes the routes table (static literals only).
func (d *DB) persistRoutes(ctx context.Context, extracts map[string]fileExtract, scope map[string]bool) error {
	type row struct {
		pattern, method, handler, fw string
	}
	var rows []row
	for rel, fe := range extracts {
		for _, r := range fe.Routes {
			if r.Pattern == "" || r.Handler == "" {
				continue
			}
			rows = append(rows, row{r.Pattern, r.Method, symID(rel, r.Handler), r.Framework})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].pattern != rows[j].pattern {
			return rows[i].pattern < rows[j].pattern
		}
		return rows[i].method < rows[j].method
	})
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackTx(tx)
	if scope == nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM routes`); err != nil {
			return err
		}
	} else if err := deleteScopedRoutesExec(ctx, tx, scope); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO routes (path_pattern, method, handler_id, framework)
		VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer closeStmt(stmt)
	for _, r := range rows {
		if _, err := stmt.ExecContext(ctx, r.pattern, r.method, r.handler, r.fw); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func inClauseArgs(batch []string) (string, []any) {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",")
	args := make([]any, 0, len(batch))
	for _, s := range batch {
		args = append(args, s)
	}
	return ph, args
}

type sqlExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// deleteScopedEdges removes edges of kind whose src is in scope, plus
// their edge_candidates rows.
func (d *DB) deleteScopedEdges(ctx context.Context, scope map[string]bool, kind string) error {
	return deleteScopedEdgesExec(ctx, d.sql, scope, kind)
}

func deleteScopedEdgesExec(ctx context.Context, ex sqlExecer, scope map[string]bool, kind string) error {
	if len(scope) == 0 {
		return nil
	}
	srcs := make([]string, 0, len(scope))
	for id := range scope {
		srcs = append(srcs, id)
	}
	for _, batch := range chunkStrings(srcs, 900) {
		ph, args := inClauseArgs(batch)
		prefixed := append([]any{kind}, args...)
		const delCand = `DELETE FROM edge_candidates WHERE kind = ? AND src IN (`
		if _, err := ex.ExecContext(ctx, delCand+ph+`)`, prefixed...); err != nil {
			return err
		}
		const delEdge = `DELETE FROM edges WHERE kind = ? AND src IN (`
		if _, err := ex.ExecContext(ctx, delEdge+ph+`)`, prefixed...); err != nil {
			return err
		}
	}
	return nil
}

// deleteScopedRoutes removes routes rows whose handler is in scope.
func (d *DB) deleteScopedRoutes(ctx context.Context, scope map[string]bool) error {
	return deleteScopedRoutesExec(ctx, d.sql, scope)
}

func deleteScopedRoutesExec(ctx context.Context, ex sqlExecer, scope map[string]bool) error {
	if len(scope) == 0 {
		return nil
	}
	handlers := make([]string, 0, len(scope))
	for id := range scope {
		handlers = append(handlers, id)
	}
	for _, batch := range chunkStrings(handlers, 900) {
		ph, args := inClauseArgs(batch)
		//nolint:gosec // G202: ph is a generated placeholder list.
		if _, err := ex.ExecContext(ctx, `DELETE FROM routes WHERE handler_id IN (`+ph+`)`, args...); err != nil {
			return err
		}
	}
	return nil
}

func chunkStrings(in []string, n int) [][]string {
	var out [][]string
	for i := 0; i < len(in); i += n {
		end := i + n
		if end > len(in) {
			end = len(in)
		}
		out = append(out, in[i:end])
	}
	if out == nil {
		return [][]string{}
	}
	return out
}
