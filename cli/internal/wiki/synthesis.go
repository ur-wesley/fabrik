package wiki

import (
	"path"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

// maxPageSymbols caps the key symbols handed to the page writer per page.
const maxPageSymbols = 40

// RelLink returns the forward-slash relative link from one wiki page to another.
// Both arguments are wiki-relative paths such as "index.md" or "cli/wiki.md".
func RelLink(fromRelPath, toRelPath string) string {
	var fromDir []string
	if d := path.Dir(filepathSlash(fromRelPath)); d != "." {
		fromDir = strings.Split(d, "/")
	}
	to := strings.Split(filepathSlash(toRelPath), "/")
	common := 0
	for common < len(fromDir) && common < len(to)-1 && fromDir[common] == to[common] {
		common++
	}
	parts := make([]string, 0, len(fromDir)-common+len(to)-common)
	for i := common; i < len(fromDir); i++ {
		parts = append(parts, "..")
	}
	parts = append(parts, to[common:]...)
	return strings.Join(parts, "/")
}

func filepathSlash(p string) string {
	return strings.ReplaceAll(p, "\\", "/")
}

// pageSymbols returns the graph symbols defined in files: exported first, then by pagerank
// (desc), capped at maxPageSymbols.
func pageSymbols(facts *RepoFacts, files []string) []SymbolRef {
	if facts == nil || len(files) == 0 {
		return nil
	}
	want := make(map[string]bool, len(files))
	for _, f := range files {
		want[filepathSlash(f)] = true
	}
	var nodes []graph.Node
	for _, s := range facts.Graph.Symbols {
		if want[s.Path] {
			nodes = append(nodes, s)
		}
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		ea, eb := isExportedSymbol(a), isExportedSymbol(b)
		if ea != eb {
			return ea
		}
		if a.Pagerank != b.Pagerank {
			return a.Pagerank > b.Pagerank
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	if len(nodes) > maxPageSymbols {
		nodes = nodes[:maxPageSymbols]
	}
	out := make([]SymbolRef, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, SymbolRef{
			Name: n.Name, Kind: n.Kind, Path: n.Path, Signature: n.Signature,
			Doc: n.Doc, Line: n.Line, EndLine: n.Endline,
		})
	}
	return out
}
