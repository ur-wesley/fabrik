// Graphify detection and v3 .fabrik/graph.db import for `fabrik migrate`.
package migrater

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type graphNode struct {
	ID, Kind, Name, Path, Lang string
	Line                       int
}

type graphEdge struct {
	Src, Dst, Kind, Label string
}

type graphPayload struct {
	nodes []graphNode
	edges []graphEdge
}

func gstr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s := strings.TrimSpace(strOf(v)); s != "" {
				return s
			}
		}
	}
	return ""
}

func gint(m map[string]any, keys ...string) int {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch t := v.(type) {
			case float64:
				return int(t)
			case json.Number:
				if n, err := t.Int64(); err == nil {
					return int(n)
				}
			case string:
				if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
					return n
				}
			}
		}
	}
	return 0
}

// parseGraphifyBytes accepts Graphify's graph.json shape
// ({"nodes":[...],"edges":[...]}), tolerating a single {"graph":{...}}
// envelope and alias field names.
func parseGraphifyBytes(data []byte, origin string) (graphPayload, error) {
	var top map[string]any
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimSpace(data)))
	dec.UseNumber()
	if err := dec.Decode(&top); err != nil {
		return graphPayload{}, fmt.Errorf("%s: %w", origin, err)
	}
	if len(top) == 0 {
		return graphPayload{}, nil
	}
	if _, ok := top["nodes"]; !ok {
		if inner, ok := top["graph"].(map[string]any); ok {
			top = inner
		}
	}
	rawNodes, ok := top["nodes"].([]any)
	if !ok {
		rawNodes = nil
	}
	rawEdges, ok := top["edges"].([]any)
	if !ok {
		rawEdges = nil
	}
	var out graphPayload
	for _, rn := range rawNodes {
		m, ok := rn.(map[string]any)
		if !ok {
			continue
		}
		id := gstr(m, "id")
		if id == "" {
			continue
		}
		out.nodes = append(out.nodes, graphNode{
			ID:   id,
			Kind: gstr(m, "kind", "type"),
			Name: gstr(m, "name", "title", "label"),
			Path: gstr(m, "path", "file"),
			Line: gint(m, "line", "lineno"),
			Lang: gstr(m, "lang", "language"),
		})
	}
	for _, re := range rawEdges {
		m, ok := re.(map[string]any)
		if !ok {
			continue
		}
		src := gstr(m, "src", "from", "source", "source_id")
		dst := gstr(m, "dst", "to", "target", "target_id")
		if src == "" || dst == "" {
			continue
		}
		out.edges = append(out.edges, graphEdge{
			Src:   src,
			Dst:   dst,
			Kind:  gstr(m, "kind", "type", "relation"),
			Label: gstr(m, "label", "name"),
		})
	}
	return out, nil
}

func detectGraphify(abs string) (graphPayload, string, string, error) {
	rel := filepath.Join("graphify-out", "graph.json")
	//nolint:gosec // G304: rel is a fixed filename joined to the repo root, never user input.
	raw, err := os.ReadFile(filepath.Join(abs, rel))
	if err != nil {
		//nolint:nilerr // absent graph export means no graph import, not a migration failure.
		return graphPayload{}, "", "", nil
	}
	payload, err := parseGraphifyBytes(raw, filepath.ToSlash(rel))
	if err != nil {
		return graphPayload{}, "", "", err
	}
	if len(payload.nodes) == 0 && len(payload.edges) == 0 {
		return graphPayload{}, "", fmt.Sprintf(
			"%s holds no nodes or edges — skipped", filepath.ToSlash(rel)), nil
	}
	return payload, filepath.ToSlash(rel), "", nil
}

// importGraphify inserts Graphify nodes/edges into the v3 .fabrik/graph.db
// (INSERT OR IGNORE / NOT EXISTS: re-runs add nothing). Distinct node paths
// are recorded in files so `graph status` sees the imported files.
// Graphify edge labels have no v3 column and are dropped; the relation
// travels in kind.
func importGraphify(ctx context.Context, abs string, payload graphPayload) (nodes, edges int, err error) {
	dbPath := store.GraphDBPath(abs)
	if eerr := graph.EnsureV3(ctx, dbPath); eerr != nil {
		return 0, 0, eerr
	}
	db, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		return 0, 0, err
	}
	defer closeQuiet(db)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	rollback := func(e error) (int, int, error) {
		rollbackQuiet(tx)
		return 0, 0, e
	}
	now := time.Now().UTC().Unix()
	paths := map[string]string{}
	for _, n := range payload.nodes {
		res, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO nodes (id, kind, name, path, lang, line, endline)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			n.ID, n.Kind, n.Name, n.Path, n.Lang, n.Line, n.Line)
		if err != nil {
			return rollback(err)
		}
		if affected, rerr := res.RowsAffected(); rerr == nil && affected > 0 {
			nodes += int(affected)
		}
		if n.Path != "" {
			if _, ok := paths[n.Path]; !ok {
				paths[n.Path] = n.Lang
			}
		}
	}
	for _, e := range payload.edges {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO edges (src, dst, kind, confidence, weight, candidates, line)
			SELECT ?, ?, ?, 'imported', 1.0, 1, 0
			WHERE NOT EXISTS (
				SELECT 1 FROM edges WHERE src = ? AND dst = ? AND kind = ?)`,
			e.Src, e.Dst, e.Kind, e.Src, e.Dst, e.Kind)
		if err != nil {
			return rollback(err)
		}
		if affected, rerr := res.RowsAffected(); rerr == nil && affected > 0 {
			edges += int(affected)
		}
	}
	for p, lang := range paths {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO files (path, lang, mtime, size, dirty) VALUES (?, ?, ?, 0, 0)`,
			p, lang, now); err != nil {
			return rollback(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return nodes, edges, nil
}
