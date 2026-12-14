package graph

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// processMaxSteps caps BFS call steps per process (spec 3.5: 64 nodes).
const processMaxSteps = 64

type procEntry struct {
	node  string
	kind  string
	label string
}

type procNodeSym struct {
	name string
	kind string
	path string
}

func pathInGuiModule(rel string) bool {
	rel = filepath.ToSlash(strings.TrimPrefix(rel, "./"))
	return strings.HasPrefix(rel, "gui/") || strings.Contains(rel, "/gui/")
}

func pathInGuiFrontend(rel string) bool {
	rel = filepath.ToSlash(strings.TrimPrefix(rel, "./"))
	return strings.HasPrefix(rel, "gui/frontend/") || rel == "gui/frontend"
}

type extractedProcess struct {
	id    string
	kind  string
	entry string
	label string
	steps []string
}

// extractProcesses discovers entry points and walks BFS call flows capped at
// 64 steps into processes + process_members rows (spec 3.5).
func (d *DB) extractProcesses(ctx context.Context) error {
	syms, ids, err := d.loadProcessSyms(ctx)
	if err != nil {
		return err
	}
	calls, err := d.loadProcessCallEdges(ctx)
	if err != nil {
		return err
	}
	entries, err := d.discoverProcessEntries(ctx, syms, ids, calls)
	if err != nil {
		return err
	}
	var procs []extractedProcess
	for _, e := range entries {
		steps := bfsSteps(e.node, calls, processMaxSteps)
		if len(steps) < 2 {
			continue
		}
		procs = append(procs, extractedProcess{
			id: "proc:" + e.kind + ":" + e.node, kind: e.kind,
			entry: e.node, label: e.label, steps: steps,
		})
	}
	sort.Slice(procs, func(i, j int) bool { return procs[i].id < procs[j].id })
	return d.persistProcesses(ctx, procs)
}

func (d *DB) loadProcessSyms(ctx context.Context) (map[string]procNodeSym, []string, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT id, name, kind, path FROM nodes WHERE kind != 'file' ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	defer closeRows(rows)
	syms := map[string]procNodeSym{}
	var ids []string
	for rows.Next() {
		var id string
		var s procNodeSym
		if err := rows.Scan(&id, &s.name, &s.kind, &s.path); err != nil {
			return nil, nil, err
		}
		syms[id] = s
		ids = append(ids, id)
	}
	return syms, ids, rows.Err()
}

func (d *DB) loadProcessCallEdges(ctx context.Context) (map[string][]string, error) {
	crows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst FROM edges WHERE kind = 'calls' ORDER BY src, dst`)
	if err != nil {
		return nil, err
	}
	defer closeRows(crows)
	calls := map[string][]string{}
	for crows.Next() {
		var src, dst string
		if err := crows.Scan(&src, &dst); err != nil {
			return nil, err
		}
		calls[src] = append(calls[src], dst)
	}
	return calls, crows.Err()
}

func (d *DB) discoverProcessEntries(
	ctx context.Context, syms map[string]procNodeSym, ids []string, calls map[string][]string,
) ([]procEntry, error) {
	claimed := map[string]bool{}
	var entries []procEntry
	claim := func(node, kind, label string) {
		if node == "" || claimed[node] {
			return
		}
		if _, ok := syms[node]; !ok {
			return
		}
		claimed[node] = true
		entries = append(entries, procEntry{node: node, kind: kind, label: label})
	}
	if err := d.claimRouteEntries(ctx, claim); err != nil {
		return nil, err
	}
	cobra, err := d.cobraEntries(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range cobra {
		claim(e.node, e.kind, e.label)
	}
	claimMainFuncs(syms, ids, claim)
	claimTestEntries(syms, ids, claim)
	claimHandlerEntries(syms, ids, calls, claim)
	return entries, nil
}

func claimMainFuncs(syms map[string]procNodeSym, ids []string, claim func(string, string, string)) {
	for _, id := range ids {
		s := syms[id]
		if s.kind == "func" && s.name == "main" {
			claim(id, "cli-command", "main")
		}
	}
}

func claimTestEntries(syms map[string]procNodeSym, ids []string, claim func(string, string, string)) {
	for _, id := range ids {
		s := syms[id]
		if s.kind == "test" || isTestName(s.name) {
			claim(id, "test", s.name)
		}
	}
}

func claimHandlerEntries(
	syms map[string]procNodeSym, ids []string, calls map[string][]string,
	claim func(string, string, string),
) {
	for _, id := range ids {
		s := syms[id]
		claimHandlerForSym(id, s, calls, claim)
	}
}

func claimHandlerForSym(
	id string, s procNodeSym, calls map[string][]string, claim func(string, string, string),
) {
	if (strings.HasPrefix(s.name, "Handle") || strings.HasPrefix(s.name, "On")) && len(calls[id]) > 0 {
		claim(id, "handler", s.name)
	}
	if (s.kind == "method" || s.kind == "func") && len(s.name) > 0 {
		claimWailsHandler(id, s, claim)
		claimFrontendHandler(id, s, claim)
	}
}

func claimWailsHandler(id string, s procNodeSym, claim func(string, string, string)) {
	if pathInGuiModule(s.path) && strings.Contains(s.path, "service.go") &&
		strings.ToUpper(s.name[:1]) == s.name[:1] {
		claim(id, "handler", "Wails:"+s.name)
	}
}

func claimFrontendHandler(id string, s procNodeSym, claim func(string, string, string)) {
	if pathInGuiFrontend(s.path) && (strings.HasSuffix(s.name, "View") || s.name == "App") {
		claim(id, "handler", s.name)
	}
}

func (d *DB) claimRouteEntries(ctx context.Context, claim func(string, string, string)) error {
	rrows, err := d.sql.QueryContext(ctx, `
		SELECT method, path_pattern, handler_id FROM routes ORDER BY path_pattern, method`)
	if err != nil {
		return err
	}
	defer closeRows(rrows)
	for rrows.Next() {
		var method, pattern, handler string
		if err := rrows.Scan(&method, &pattern, &handler); err != nil {
			return err
		}
		claim(handler, "http-route", method+" "+pattern)
	}
	return rrows.Err()
}

func (d *DB) persistProcesses(ctx context.Context, procs []extractedProcess) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackTx(tx)
	if _, execErr := tx.ExecContext(ctx, `DELETE FROM processes`); execErr != nil {
		return execErr
	}
	if _, execErr := tx.ExecContext(ctx, `DELETE FROM process_members`); execErr != nil {
		return execErr
	}
	pins, err := tx.PrepareContext(ctx, `
		INSERT INTO processes (id, kind, entry, label, steps) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer closeStmt(pins)
	mins, err := tx.PrepareContext(ctx, `
		INSERT INTO process_members (process_id, node_id, ord) VALUES (?, ?, ?)`)
	if err != nil {
		return err
	}
	defer closeStmt(mins)
	for _, p := range procs {
		raw, err := json.Marshal(p.steps)
		if err != nil {
			return err
		}
		if _, err := pins.ExecContext(ctx, p.id, p.kind, p.entry, p.label, string(raw)); err != nil {
			return err
		}
		for ord, node := range p.steps {
			if _, err := mins.ExecContext(ctx, p.id, node, ord); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// bfsSteps walks calls edges in BFS emission order with a visited set.
func bfsSteps(entry string, calls map[string][]string, max int) []string {
	visited := map[string]bool{entry: true}
	steps := []string{entry}
	queue := []string{entry}
	for len(queue) > 0 && len(steps) < max {
		cur := queue[0]
		queue = queue[1:]
		for _, nxt := range calls[cur] {
			if len(steps) >= max {
				break
			}
			if visited[nxt] {
				continue
			}
			visited[nxt] = true
			steps = append(steps, nxt)
			queue = append(queue, nxt)
		}
	}
	return steps
}

var cobraUseRe = regexp.MustCompile(`Use:\s*"((?:[^"\\\n]|\\.)*)"`)

func (d *DB) cobraEntries(ctx context.Context) ([]procEntry, error) {
	// Candidate files come from the captured import binds: a cobra command
	// table always imports cobra, so files whose imports are all known and
	// cobra-free can be skipped without reading them again. Files with no
	// recorded imports stay candidates (small, and they predate the bind
	// table on older stores).
	rows, err := d.sql.QueryContext(ctx, `
		SELECT f.path FROM files f
		WHERE f.lang = 'go'
		  AND (
			NOT EXISTS (SELECT 1 FROM file_imports fi WHERE fi.path = f.path)
			OR EXISTS (
				SELECT 1 FROM file_imports fi
				WHERE fi.path = f.path
				  AND (fi.target LIKE '%cobra%' OR fi.alias LIKE '%cobra%' OR fi.orig LIKE '%cobra%')
			)
		  )
		ORDER BY f.path`)
	if err != nil {
		return nil, err
	}
	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			closeRows(rows)
			return nil, err
		}
		paths = append(paths, p)
	}
	if err := rows.Err(); err != nil {
		closeRows(rows)
		return nil, err
	}
	closeRows(rows)
	var out []procEntry
	for _, rel := range paths {
		//nolint:gosec // G304: rel is a repo scan result.
		data, err := os.ReadFile(filepath.Join(d.Repo, rel))
		if err != nil {
			continue
		}
		text := string(data)
		for _, m := range cobraUseRe.FindAllStringSubmatchIndex(text, -1) {
			if len(m) < 4 {
				continue
			}
			lit := text[m[2]:m[3]]
			line := 1 + strings.Count(text[:m[0]], "\n")
			var symID string
			if err := d.sql.QueryRowContext(ctx, `
				SELECT id FROM nodes WHERE path = ? AND kind != 'file' AND line <= ?
				ORDER BY line DESC LIMIT 1`, rel, line).Scan(&symID); err == nil {
				out = append(out, procEntry{node: symID, kind: "cli-command", label: lit})
			}
		}
	}
	return out, nil
}
