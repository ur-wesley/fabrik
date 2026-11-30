package canvaslink

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/canvasdecide"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
)

var (
	bodyPathRE = regexp.MustCompile(`(?i)(?:^|[\s` + "`" +
		`"'(\[])([\w./\\_-]+\.(?:go|ts|tsx|js|jsx|py|rs|sql|md|yaml|yml|json))`)
	bodySymRE = regexp.MustCompile(`(?:^|[\s` + "`" +
		`"'(\[])((?:sym|file):[^\s` + "`" + `"'(\],:;]+)`)
)

type graphRead struct {
	db *sql.DB
}

func openGraphRead(ctx context.Context, repo string) (*graphRead, bool) {
	if repo == "" {
		return nil, false
	}
	dbPath := filepath.Join(repo, ".fabrik", "graph.db")
	if _, err := os.Stat(dbPath); err != nil {
		return nil, false
	}
	db, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		return nil, false
	}
	if err := db.PingContext(ctx); err != nil {
		closeQuiet(db)
		return nil, false
	}
	var n int
	row := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'nodes'`)
	if err := row.Scan(&n); err != nil || n == 0 {
		closeQuiet(db)
		return nil, false
	}
	return &graphRead{db: db}, true
}

func (g *graphRead) Close() {
	if g != nil && g.db != nil {
		closeQuiet(g.db)
	}
}

func cleanseThoughtRefs(
	ctx context.Context,
	th canvasstore.Thought,
	env autolinkEnv,
) (thoughtProfile, int, bool, error) {
	paths, symbols := canvasdecide.ParseFileRefs(th.FileRefsJSON)
	paths = dedup(normPaths(append(paths, parseBodyPaths(th.Body)...)))
	symbols = dedup(append(symbols, parseBodySymbols(th.Body)...))

	var validPaths, codePaths, validSyms []string
	stripped := 0
	prof := thoughtProfile{thought: th, nodes: map[string]bool{}}

	for _, p := range paths {
		ok, nodeIDs := validatePath(ctx, env.gx, env.graphOK, env.virtual, env.repo, p)
		if !ok {
			stripped++
			continue
		}
		validPaths = append(validPaths, p)
		if isDocPath(p) {
			continue
		}
		codePaths = append(codePaths, p)
		for id := range nodeIDs {
			prof.nodes[id] = true
		}
		if env.gx != nil && env.graphOK && env.gx.nodeExists(ctx, "file:"+p) {
			prof.nodes["file:"+p] = true
		}
	}
	for _, s := range symbols {
		ok, id := validateSymbol(ctx, env.gx, env.graphOK, env.virtual, s)
		if !ok {
			stripped++
			continue
		}
		validSyms = append(validSyms, s)
		if id != "" {
			prof.nodes[id] = true
		}
	}
	prof.paths = codePaths

	newJSON, err := marshalRefs(validPaths, validSyms)
	if err != nil {
		return prof, stripped, false, err
	}
	changed := strings.TrimSpace(newJSON) != strings.TrimSpace(th.FileRefsJSON)
	if changed && !env.dryRun {
		_, err := canvasstore.UpdateThought(ctx, th.ID, canvasstore.ThoughtInput{
			BranchID: branchStr(th.BranchID), Kind: th.Kind, Title: th.Title,
			Body: th.Body, FileRefsJSON: newJSON, MetaJSON: th.MetaJSON,
		})
		if err != nil {
			return prof, stripped, false, err
		}
		prof.thought.FileRefsJSON = newJSON
	}
	return prof, stripped, changed, nil
}

func validatePath(ctx context.Context, gx *graphRead, graphOK, virtual bool, repo, p string) (bool, map[string]bool) {
	p = normSlash(p)
	if p == "" {
		return false, nil
	}
	if virtual || !graphOK {
		return virtualPathOK(p), nil
	}
	nodes := map[string]bool{}
	if gx.pathKnown(ctx, p) {
		for _, id := range gx.nodesOnPath(ctx, p) {
			nodes[id] = true
		}
		return true, nodes
	}
	if repo != "" {
		abs := filepath.Join(repo, filepath.FromSlash(p))
		if st, err := os.Stat(abs); err == nil && !st.IsDir() {
			return true, nodes
		}
	}
	return false, nil
}

func validateSymbol(ctx context.Context, gx *graphRead, graphOK, virtual bool, s string) (bool, string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return false, ""
	}
	if virtual || !graphOK {
		if strings.HasPrefix(s, "sym:") || strings.HasPrefix(s, "file:") {
			return true, s
		}
		return false, ""
	}
	if gx.nodeExists(ctx, s) {
		return true, s
	}
	return false, ""
}

func (g *graphRead) pathKnown(ctx context.Context, p string) bool {
	var n int
	if err := g.db.QueryRowContext(ctx, `SELECT 1 FROM files WHERE path = ? LIMIT 1`, p).Scan(&n); err == nil {
		return true
	}
	return g.db.QueryRowContext(ctx, `SELECT 1 FROM nodes WHERE path = ? LIMIT 1`, p).Scan(&n) == nil
}

func (g *graphRead) nodeExists(ctx context.Context, id string) bool {
	var found string
	return g.db.QueryRowContext(ctx, `SELECT id FROM nodes WHERE id = ?`, id).Scan(&found) == nil
}

func (g *graphRead) nodesOnPath(ctx context.Context, p string) []string {
	rows, err := g.db.QueryContext(ctx, `SELECT id FROM nodes WHERE path = ? AND kind != 'file' ORDER BY id LIMIT 50`, p)
	if err != nil {
		return nil
	}
	defer closeQuiet(rows)
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil && id != "" {
			out = append(out, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil
	}
	return out
}

func virtualPathOK(p string) bool {
	p = normSlash(p)
	if len(p) < 3 || strings.Contains(p, " ") {
		return false
	}
	if strings.Contains(p, "/") || strings.Contains(p, ".") {
		for _, r := range p {
			if r > unicode.MaxASCII {
				return false
			}
		}
		return true
	}
	return false
}

func parseBodyPaths(body string) []string {
	var out []string
	for _, m := range bodyPathRE.FindAllStringSubmatch(body, -1) {
		if len(m) > 1 {
			out = append(out, m[1])
		}
	}
	return out
}

func parseBodySymbols(body string) []string {
	var out []string
	for _, m := range bodySymRE.FindAllStringSubmatch(body, -1) {
		if len(m) > 1 {
			out = append(out, strings.TrimSpace(m[1]))
		}
	}
	return out
}

func marshalRefs(paths, symbols []string) (string, error) {
	all := dedup(append(append([]string{}, paths...), symbols...))
	sort.Strings(all)
	if len(all) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(all)
	if err != nil {
		return "[]", err
	}
	return string(b), nil
}

func isDocPath(p string) bool {
	lower := strings.ToLower(normSlash(p))
	return strings.HasSuffix(lower, ".md") ||
		strings.HasSuffix(lower, ".mdx") ||
		strings.HasSuffix(lower, ".txt") ||
		strings.HasSuffix(lower, ".rst")
}

func branchStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func normPaths(in []string) []string {
	out := make([]string, 0, len(in))
	for _, p := range in {
		if p = normSlash(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return dedup(out)
}

func normSlash(p string) string {
	return strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "./")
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
