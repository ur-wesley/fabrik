package canvasdecide

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
)

type fileRefObject map[string]any

// ParseFileRefs extracts file paths and symbol ids from file_refs_json.
func ParseFileRefs(raw string) (paths []string, symbols []string) {
	return parseFileRefs(raw)
}

func parseFileRefs(raw string) (paths []string, symbols []string) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "null" {
		return nil, nil
	}
	var strs []string
	if err := json.Unmarshal([]byte(s), &strs); err == nil {
		for _, r := range strs {
			r = strings.TrimSpace(r)
			if r == "" {
				continue
			}
			if strings.HasPrefix(r, "sym:") || strings.HasPrefix(r, "file:") {
				symbols = append(symbols, r)
			} else {
				paths = append(paths, r)
			}
		}
		return dedup(paths), dedup(symbols)
	}
	var objs []fileRefObject
	if err := json.Unmarshal([]byte(s), &objs); err == nil {
		for _, m := range objs {
			appendRefObject(m, &paths, &symbols)
		}
		return dedup(paths), dedup(symbols)
	}
	var single fileRefObject
	if err := json.Unmarshal([]byte(s), &single); err == nil && len(single) > 0 {
		path := firstString(single, "path", "file", "filepath", "pattern")
		sym := firstString(single, "symbol_id", "symbol", "node_id", "handler", "id")
		if path != "" {
			paths = append(paths, path)
		}
		if sym != "" {
			symbols = append(symbols, sym)
		}
	}
	return dedup(paths), dedup(symbols)
}

func appendRefObject(m fileRefObject, paths, symbols *[]string) {
	path := firstString(m, "path", "file", "filepath", "pattern")
	sym := firstString(m, "symbol_id", "symbol", "node_id", "handler", "id")
	if path != "" && !strings.HasPrefix(path, "sym:") {
		*paths = append(*paths, path)
	}
	if sym == "" {
		return
	}
	if strings.HasPrefix(sym, "sym:") || strings.HasPrefix(sym, "file:") {
		*symbols = append(*symbols, sym)
	} else if path == "" {
		*paths = append(*paths, sym)
	} else {
		*symbols = append(*symbols, sym)
	}
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func dedup(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func migrationRefsWithPatterns(paths []string, patterns []string) []string {
	if len(patterns) == 0 {
		patterns = canvasstore.DefaultCanvasConfig().Classifier.MigrationPathPatterns
	}
	var out []string
	for _, p := range paths {
		lp := strings.ToLower(strings.TrimSpace(p))
		if lp == "" {
			continue
		}
		slash := strings.ReplaceAll(lp, "\\", "/")
		for _, pat := range patterns {
			pat = strings.ToLower(strings.TrimSpace(pat))
			if pat == "" {
				continue
			}
			if (strings.HasPrefix(pat, ".") && strings.HasSuffix(slash, pat)) || strings.Contains(slash, pat) {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

func matchedKeywords(lower string, kws []string) []string {
	var out []string
	for _, kw := range kws {
		if textHas(lower, kw) {
			out = append(out, kw)
		}
	}
	return out
}

func textHas(lower, kw string) bool {
	kw = strings.ToLower(kw)
	if len([]rune(kw)) > 3 || strings.Contains(kw, " ") || strings.Contains(kw, ".") || strings.Contains(kw, "-") {
		return strings.Contains(lower, kw)
	}
	for _, w := range strings.FieldsFunc(lower, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_'
	}) {
		if w == kw {
			return true
		}
	}
	return false
}

func heuristicConfidence(multiStrong bool, _ bool) int {
	if multiStrong {
		return 80
	}
	return 75
}

func heuristicReasons(isType1 bool, t1hits, migrationPaths []string) []string {
	if !isType1 {
		return []string{"heuristic: no irreversible signals"}
	}
	var out []string
	if len(migrationPaths) > 0 {
		out = append(out, "schema/migration file touched: "+strings.Join(migrationPaths, ", "))
	}
	if len(t1hits) > 0 {
		out = append(out, "heuristic type-1 keywords: "+strings.Join(t1hits, ", "))
	}
	if len(out) == 0 {
		out = append(out, "heuristic one-way-door wording")
	}
	return out
}

func virtualReasons(isType1 bool, t1hits, migrationPaths, t2hits []string) []string {
	out := []string{"virtual project; heuristic only"}
	out = append(out, heuristicReasons(isType1, t1hits, migrationPaths)...)
	if !isType1 && len(t2hits) > 0 {
		out = append(out, "heuristic type-2 wording: "+strings.Join(t2hits, ", "))
	}
	return out
}

func ungroundedReasons(isType1 bool, dbPath string, t1hits, migrationPaths []string) []string {
	out := []string{"no graph.db at " + dbPath + "; heuristic only"}
	return append(out, heuristicReasons(isType1, t1hits, migrationPaths)...)
}

type groundedSig struct {
	godIDs       []string
	routeIDs     []string
	communities  int
	impacted     int
	touchesGod   bool
	touchesRoute bool
}

func groundedSignals(ctx context.Context, repoPath string, paths, symbols []string) (groundedSig, bool) {
	var sig groundedSig
	dbPath := filepath.Join(repoPath, ".fabrik", "graph.db")
	db, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		return sig, false
	}
	sig, ok := groundedSignalsFromDB(ctx, db, paths, symbols)
	if err := db.Close(); err != nil {
		return sig, false
	}
	return sig, ok
}

func groundedSignalsFromDB(ctx context.Context, db *sql.DB, paths, symbols []string) (groundedSig, bool) {
	var sig groundedSig
	if err := db.PingContext(ctx); err != nil {
		return sig, false
	}
	var nodesTable int
	const nodesTableQuery = `SELECT COUNT(*) FROM sqlite_master WHERE name = 'nodes'`
	if err := db.QueryRowContext(ctx, nodesTableQuery).Scan(&nodesTable); err != nil || nodesTable == 0 {
		return sig, false
	}

	godSet := queryStringSet(ctx, db, `SELECT id FROM nodes WHERE godnode = 1 ORDER BY pagerank DESC, id LIMIT 200`)
	routeSet := queryStringSet(ctx, db, `SELECT handler_id FROM routes`)
	godHits, routeHits, seeds := resolveGraphSeedsAndDirectHits(ctx, db, paths, symbols)

	visited := bfsReverseEdges(ctx, db, seeds, 3)
	sig.impacted = max(0, len(visited)-len(seeds))
	sig.communities = countVisitedCommunities(ctx, db, visited)

	for id := range visited {
		if godSet[id] {
			godHits[id] = true
		}
		if routeSet[id] {
			routeHits[id] = true
		}
	}
	sig.godIDs = sortedKeys(godHits)
	sig.routeIDs = sortedKeys(routeHits)
	sig.touchesGod = len(sig.godIDs) > 0
	sig.touchesRoute = len(sig.routeIDs) > 0
	return sig, true
}

func queryStringSet(ctx context.Context, db *sql.DB, query string) map[string]bool {
	out := map[string]bool{}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return out
	}
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil && s != "" {
			out[s] = true
		}
	}
	if err := rows.Err(); err != nil {
		return map[string]bool{}
	}
	if err := rows.Close(); err != nil {
		return out
	}
	return out
}

func resolveGraphSeedsAndDirectHits(
	ctx context.Context, db *sql.DB, paths, symbols []string,
) (godHits, routeHits, seeds map[string]bool) {
	godHits = map[string]bool{}
	routeHits = map[string]bool{}
	seeds = map[string]bool{}
	for _, s := range symbols {
		var id string
		if db.QueryRowContext(ctx, `SELECT id FROM nodes WHERE id = ?`, s).Scan(&id) == nil && id != "" {
			seeds[id] = true
		}
	}
	for _, p := range paths {
		collectSingleCol(ctx, db, `SELECT id FROM nodes WHERE path = ? AND godnode = 1 ORDER BY id LIMIT 10`, p, godHits)
		collectSingleCol(ctx, db,
			`SELECT r.handler_id FROM routes r JOIN nodes n ON n.id = r.handler_id WHERE n.path = ?`,
			p, routeHits)
		collectSingleCol(ctx, db, `SELECT id FROM nodes WHERE path = ? ORDER BY id LIMIT 50`, p, seeds)
	}
	return godHits, routeHits, seeds
}

func collectSingleCol(ctx context.Context, db *sql.DB, query, arg string, dst map[string]bool) {
	rows, err := db.QueryContext(ctx, query, arg)
	if err != nil {
		return
	}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil && id != "" {
			dst[id] = true
		}
	}
	if err := rows.Err(); err != nil {
		return
	}
	if err := rows.Close(); err != nil {
		return
	}
}

func bfsReverseEdges(ctx context.Context, db *sql.DB, seeds map[string]bool, maxDepth int) map[string]bool {
	visited := make(map[string]bool, len(seeds))
	frontier := make([]string, 0, len(seeds))
	for id := range seeds {
		visited[id] = true
		frontier = append(frontier, id)
	}
	for depth := 1; depth <= maxDepth && len(frontier) > 0; depth++ {
		var next []string
		for _, batch := range chunkStrings(frontier, 900) {
			ph, args := inPlaceholders(batch)
			rows, err := db.QueryContext(ctx, edgeParentsQuery(ph), args...)
			if err != nil {
				continue
			}
			for rows.Next() {
				var src string
				if rows.Scan(&src) == nil && src != "" && !visited[src] {
					visited[src] = true
					next = append(next, src)
				}
			}
			if err := rows.Err(); err != nil {
				continue
			}
			if err := rows.Close(); err != nil {
				continue
			}
		}
		frontier = next
	}
	return visited
}

func countVisitedCommunities(ctx context.Context, db *sql.DB, visited map[string]bool) int {
	if len(visited) == 0 {
		return 0
	}
	ids := make([]string, 0, len(visited))
	for id := range visited {
		ids = append(ids, id)
	}
	comms := map[int]bool{}
	for _, batch := range chunkStrings(ids, 900) {
		ph, args := inPlaceholders(batch)
		rows, err := db.QueryContext(ctx, communityQuery(ph), args...)
		if err != nil {
			continue
		}
		for rows.Next() {
			var c int
			if rows.Scan(&c) == nil && c != 0 {
				comms[c] = true
			}
		}
		if err := rows.Err(); err != nil {
			continue
		}
		if err := rows.Close(); err != nil {
			continue
		}
	}
	return len(comms)
}

func inPlaceholders(batch []string) (string, []any) {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",")
	args := make([]any, 0, len(batch))
	for _, id := range batch {
		args = append(args, id)
	}
	return ph, args
}

// edgeParentsQuery selects distinct edge sources for a placeholder list.
// The list itself is generated by inPlaceholders; row values stay bound args.
func edgeParentsQuery(ph string) string {
	//nolint:gosec // G202: ph is a generated ?,?-placeholder list, not user text.
	return `SELECT DISTINCT src FROM edges WHERE dst IN (` + ph + `) AND kind IN ('calls','references','member')`
}

// communityQuery selects distinct communities for a placeholder list.
// The list itself is generated by inPlaceholders; row values stay bound args.
func communityQuery(ph string) string {
	//nolint:gosec // G202: ph is a generated ?,?-placeholder list, not user text.
	return `SELECT DISTINCT COALESCE(community, 0) FROM nodes WHERE id IN (` + ph + `)`
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func chunkStrings(in []string, n int) [][]string {
	if len(in) == 0 {
		return nil
	}
	var out [][]string
	for len(in) > n {
		out = append(out, in[:n])
		in = in[n:]
	}
	return append(out, in)
}
