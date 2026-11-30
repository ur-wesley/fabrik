package graph

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Rename implements `graph rename <symbol> --dry-run` (spec 4.6). v1 is
// dry-run ONLY: no --apply exists. Lists every definition, reference,
// call, route binding, and doc occurrence with file:line + confidence.
func (d *DB) Rename(ctx context.Context, symbol string, includeGods bool, opts ReadOpts) (RenameResult, error) {
	start := time.Now()
	budget, _ := NormReadOpts(opts.Budget, opts.Nodes)
	if err := d.requireIndexed(ctx); err != nil {
		return RenameResult{}, err
	}
	if err := d.RefreshStale(ctx); err != nil {
		return RenameResult{}, err
	}
	sid, err := d.resolveSymbolID(ctx, symbol)
	if err != nil {
		return RenameResult{}, err
	}
	node, err := d.loadNode(ctx, sid)
	if err != nil {
		return RenameResult{}, err
	}
	res := RenameResult{
		Nodes:  []CompactNode{compactNode(node)},
		Edges:  []EdgeTuple{},
		Extra:  RenameExtra{Symbol: sid},
		Budget: TrimBudget{Asked: budget, UsedEst: 16, Trimmed: false},
	}
	if node.Godnode == 1 && !includeGods {
		res.Extra.Refused = "godnode"
		res.Extra.Callers = d.topGodNodeCallers(ctx, sid)
		d.logRead(ctx, "rename", symbol, sinceMS(start), 0)
		return res, nil
	}
	occMap := map[string]RenameOccurrence{}
	addRenameOcc(occMap, node.Path, node.Line, "definition", 0)
	envEdges, err := d.collectRenameEdgeOccs(ctx, sid, node, occMap)
	if err != nil {
		return RenameResult{}, err
	}
	d.collectRenameRouteOccs(ctx, sid, occMap)
	for _, hit := range d.textOccurrences(ctx, node.Name, node.Path) {
		addRenameOcc(occMap, hit.path, hit.line, "text", 0)
	}
	occs, filesTouched := finalizeRenameOccs(occMap)
	res.Extra.Occurrences = occs
	res.Extra.FilesTouched = filesTouched
	res.Extra.StaleWarn = d.staleFlag(ctx)
	res.Edges = edgeTuples(envEdges)
	res.Budget.UsedEst = len(occs) * 8
	d.logRead(ctx, "rename", symbol, sinceMS(start), len(occs))
	return res, nil
}

func (d *DB) topGodNodeCallers(ctx context.Context, sid string) []CompactNode {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT src FROM edges WHERE dst = ? AND kind = 'calls' ORDER BY src LIMIT 50`, sid)
	if err != nil {
		return nil
	}
	defer closeRows(rows)
	type pc struct {
		id string
		pr float64
	}
	var all []pc
	for rows.Next() {
		var src string
		if err := rows.Scan(&src); err != nil {
			break
		}
		pr, _, _ := d.nodePR(ctx, src)
		all = append(all, pc{src, pr})
	}
	if err := rows.Err(); err != nil {
		return nil
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].pr != all[j].pr {
			return all[i].pr > all[j].pr
		}
		return all[i].id < all[j].id
	})
	var callers []CompactNode
	for i, c := range all {
		if i >= 5 {
			break
		}
		if n, lerr := d.loadNode(ctx, c.id); lerr == nil {
			callers = append(callers, compactNode(n))
		}
	}
	return callers
}

func addRenameOcc(occMap map[string]RenameOccurrence, path string, line int, conf string, amb int) {
	key := path + "\x00" + strconv.Itoa(line) + "\x00" + conf
	if _, ok := occMap[key]; !ok {
		occMap[key] = RenameOccurrence{Path: path, Line: line, Conf: conf, Amb: amb}
	} else if amb == 0 {
		o := occMap[key]
		o.Amb = 0
		occMap[key] = o
	}
}

func (d *DB) collectRenameEdgeOccs(
	ctx context.Context, sid string, node Node, occMap map[string]RenameOccurrence,
) ([]Edge, error) {
	rows, err := d.sql.QueryContext(ctx, `
		SELECT src, dst, kind, confidence, line FROM edges
		WHERE src = ? OR dst = ?`, sid, sid)
	if err != nil {
		return nil, err
	}
	defer closeRows(rows)
	var envEdges []Edge
	for rows.Next() {
		var src, dst, kind, conf string
		var line int
		if scanErr := rows.Scan(&src, &dst, &kind, &conf, &line); scanErr != nil {
			return nil, scanErr
		}
		line = resolveRenameLine(ctx, d, sid, src, dst, node, line)
		otherPath := resolveRenamePath(ctx, d, sid, src, dst, node)
		addRenameOcc(occMap, otherPath, line, kind+"/"+conf, ambFlag(conf))
		envEdges = append(envEdges, Edge{Src: src, Dst: dst, Kind: kind, Confidence: conf, Line: line})
	}
	return envEdges, rows.Err()
}

func resolveRenamePath(
	ctx context.Context, d *DB, sid, src, dst string, node Node,
) string {
	other := renameOther(sid, src, dst)
	if other == "" {
		return node.Path
	}
	n, lerr := d.loadNode(ctx, other)
	if lerr != nil || n.Path == "" {
		return node.Path
	}
	return n.Path
}

func resolveRenameLine(
	ctx context.Context, d *DB, sid, src, dst string, node Node, line int,
) int {
	other := renameOther(sid, src, dst)
	if other != "" {
		if n, lerr := d.loadNode(ctx, other); lerr == nil {
			if line <= 0 && n.Line > 0 {
				line = n.Line
			}
		}
	}
	if line <= 0 {
		return node.Line
	}
	return line
}

func renameOther(sid, src, dst string) string {
	if src == sid {
		return dst
	}
	return src
}

func ambFlag(conf string) int {
	if conf == "ambiguous" {
		return 1
	}
	return 0
}

func (d *DB) collectRenameRouteOccs(ctx context.Context, sid string, occMap map[string]RenameOccurrence) {
	rrows, err := d.sql.QueryContext(ctx, `
		SELECT path_pattern, method FROM routes WHERE handler_id = ?`, sid)
	if err != nil {
		return
	}
	defer closeRows(rrows)
	for rrows.Next() {
		var pat, method string
		if err := rrows.Scan(&pat, &method); err != nil {
			break
		}
		addRenameOcc(occMap, "routes:"+method+" "+pat, 0, "route", 0)
	}
	if err := rrows.Err(); err != nil {
		return
	}
}

func finalizeRenameOccs(occMap map[string]RenameOccurrence) ([]RenameOccurrence, int) {
	occs := make([]RenameOccurrence, 0, len(occMap))
	fileSet := map[string]bool{}
	for _, o := range occMap {
		occs = append(occs, o)
		fileSet[o.Path] = true
	}
	sort.Slice(occs, func(i, j int) bool {
		if occs[i].Path != occs[j].Path {
			return occs[i].Path < occs[j].Path
		}
		if occs[i].Line != occs[j].Line {
			return occs[i].Line < occs[j].Line
		}
		return occs[i].Conf < occs[j].Conf
	})
	return occs, len(fileSet)
}

type textHit struct {
	path string
	line int
}

// textOccurrences greps indexed source files for the short name (word
// boundary, case-sensitive), capped at 500 hits.
func (d *DB) textOccurrences(ctx context.Context, short, _ string) []textHit {
	if short == "" {
		return nil
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT path, lang FROM files ORDER BY path`)
	if err != nil {
		return nil
	}
	defer closeRows(rows)
	var files []string
	for rows.Next() {
		var p, lang string
		if err := rows.Scan(&p, &lang); err != nil {
			break
		}
		if lang != "" {
			files = append(files, p)
		}
	}
	if err := rows.Err(); err != nil {
		return nil
	}
	var out []textHit
	for _, rel := range files {
		//nolint:gosec // G304: rel is from our text index.
		data, err := os.ReadFile(filepath.Join(d.Repo, rel))
		if err != nil {
			continue
		}
		for i, line := range strings.Split(string(data), "\n") {
			if containsWord(line, short) {
				out = append(out, textHit{rel, i + 1})
				if len(out) >= 500 {
					return out
				}
			}
		}
	}
	return out
}

func containsWord(line, word string) bool {
	for i := 0; i+len(word) <= len(line); i++ {
		if line[i:i+len(word)] != word {
			continue
		}
		before, after := byte(0), byte(0)
		if i > 0 {
			before = line[i-1]
		}
		if i+len(word) < len(line) {
			after = line[i+len(word)]
		}
		if isWordChar(before) || isWordChar(after) {
			continue
		}
		return true
	}
	return false
}

func isWordChar(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
