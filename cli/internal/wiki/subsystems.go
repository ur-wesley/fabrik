package wiki

import (
	"path"
	"sort"
	"strings"
	"unicode"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

const (
	subsystemMinFiles   = 3
	subsystemMaxCount   = 40
	subsystemKeySymbols = 12
	subsystemDepthOther = 3
)

// SymbolRef is a compact reference to a notable symbol inside a subsystem.
type SymbolRef struct {
	Name      string
	Kind      string
	Path      string
	Signature string
	Doc       string
	Line      int
	EndLine   int
}

// Subsystem is a code-level unit (a Go package dir or a TS feature folder) that wiki pages are planned around.
type Subsystem struct {
	ID         string
	Dir        string
	Title      string
	Lang       string
	Files      []string    // repo-relative, forward slashes, generated and test files excluded
	KeySymbols []SymbolRef // top exported symbols by pagerank
	DocComment string
	DependsOn  []string // subsystem IDs this one calls into, heaviest first
	UsedBy     []string // subsystem IDs that call into this one, heaviest first
	Score      float64  // sum of symbol pagerank + 0.1*len(Files)
}

// DiscoverSubsystems groups repository files into code subsystems: Go package dirs, TS/JS feature
// folders, and parent dirs for other languages. Groups with fewer than three files (test files
// included) merge into their parent dir. The top subsystemMaxCount by Score are returned.
func DiscoverSubsystems(g graph.WikiGraphData, repoRoot string) []Subsystem {
	symByID := graphSymbolIndex(g.Symbols)
	groups, fileDir, testFile := groupSubsystemFiles(g.Files)
	symsByDir := groupSubsystemSymbols(g.Symbols, fileDir, testFile)
	subs := buildSubsystemList(groups, symsByDir, testFile, repoRoot)

	sort.SliceStable(subs, func(i, j int) bool {
		if subs[i].Score != subs[j].Score {
			return subs[i].Score > subs[j].Score
		}
		return subs[i].ID < subs[j].ID
	})
	if len(subs) > subsystemMaxCount {
		subs = subs[:subsystemMaxCount]
	}

	attachSubsystemEdges(&subs, g, symByID, subsystemGroupOf(fileDir, testFile))
	return subs
}

// graphSymbolIndex indexes graph nodes by ID.
func graphSymbolIndex(symbols []graph.Node) map[string]graph.Node {
	symByID := make(map[string]graph.Node, len(symbols))
	for _, s := range symbols {
		symByID[s.ID] = s
	}
	return symByID
}

// groupSubsystemFiles groups every indexed, non-generated file (tests included
// so they count toward the merge threshold) and merges small groups upward.
// It returns the groups plus the per-file dir and test membership.
func groupSubsystemFiles(files []graph.WikiFileRow) (map[string][]string, map[string]string, map[string]bool) {
	fileDir := map[string]string{}
	testFile := map[string]bool{}
	groups := map[string][]string{}
	for _, f := range files {
		p := normalizeRepoPath(f.Path)
		if p == "" || IsGeneratedPath(p) || isNonProductPath(p) {
			continue
		}
		if _, dup := fileDir[p]; dup {
			continue
		}
		fileDir[p] = groupDirFor(p)
		testFile[p] = isTestPath(p)
		groups[fileDir[p]] = append(groups[fileDir[p]], p)
	}
	mergeSmallGroups(groups)
	for d, paths := range groups {
		for _, p := range paths {
			fileDir[p] = d
		}
	}
	return groups, fileDir, testFile
}

// subsystemGroupOf returns the group lookup for a normalized, non-test path.
func subsystemGroupOf(fileDir map[string]string, testFile map[string]bool) func(string) string {
	return func(p string) string {
		p = normalizeRepoPath(p)
		if p == "" || testFile[p] {
			return ""
		}
		return fileDir[p]
	}
}

// groupSubsystemSymbols buckets non-test-file symbols by their group dir.
func groupSubsystemSymbols(
	symbols []graph.Node, fileDir map[string]string, testFile map[string]bool,
) map[string][]graph.Node {
	groupOf := subsystemGroupOf(fileDir, testFile)
	symsByDir := map[string][]graph.Node{}
	for _, s := range symbols {
		if d := groupOf(s.Path); d != "" {
			symsByDir[d] = append(symsByDir[d], s)
		}
	}
	return symsByDir
}

// buildSubsystemList assembles one Subsystem per group that keeps non-test files.
func buildSubsystemList(
	groups map[string][]string, symsByDir map[string][]graph.Node, testFile map[string]bool, repoRoot string,
) []Subsystem {
	var subs []Subsystem
	for _, d := range sortedGroupDirs(groups) {
		files, langs := subsystemGroupFiles(groups[d], testFile)
		if len(files) == 0 {
			continue
		}
		sub := Subsystem{
			ID:    d,
			Dir:   d,
			Title: subsystemTitleOf(d),
			Lang:  dominantKey(langs),
			Files: files,
		}
		if d == "." {
			sub.Title = "Root"
		}
		syms := symsByDir[d]
		var score float64
		for _, s := range syms {
			score += s.Pagerank
		}
		sub.Score = score + 0.1*float64(len(files))
		sub.KeySymbols = keySymbolRefs(syms)
		if repoRoot != "" {
			sub.DocComment = subsystemDocComment(repoRoot, d)
		}
		subs = append(subs, sub)
	}
	return subs
}

// subsystemGroupFiles splits a group's paths into sorted non-test files and their language counts.
func subsystemGroupFiles(paths []string, testFile map[string]bool) ([]string, map[string]int) {
	var files []string
	langs := map[string]int{}
	for _, p := range paths {
		if testFile[p] {
			continue
		}
		files = append(files, p)
		langs[langOf(p)]++
	}
	sort.Strings(files)
	return files, langs
}

// attachSubsystemEdges aggregates symbol edges into DependsOn/UsedBy lists between kept subsystems.
func attachSubsystemEdges(
	subs *[]Subsystem, g graph.WikiGraphData, symByID map[string]graph.Node, groupOf func(string) string,
) {
	kept := make(map[string]int, len(*subs))
	for i, s := range *subs {
		kept[s.ID] = i
	}
	deps := map[string]map[string]float64{}
	used := map[string]map[string]float64{}
	for _, e := range g.Edges {
		sn, ok1 := symByID[e.Src]
		dn, ok2 := symByID[e.Dst]
		if !ok1 || !ok2 {
			continue
		}
		sd, dd := groupOf(sn.Path), groupOf(dn.Path)
		if _, ok := kept[sd]; !ok || sd == "" {
			continue
		}
		if _, ok := kept[dd]; !ok || dd == "" || sd == dd {
			continue
		}
		w := e.Weight
		if w <= 0 {
			w = 1
		}
		if deps[sd] == nil {
			deps[sd] = map[string]float64{}
		}
		if used[dd] == nil {
			used[dd] = map[string]float64{}
		}
		deps[sd][dd] += w
		used[dd][sd] += w
	}
	for i := range *subs {
		s := &(*subs)[i]
		s.DependsOn = rankedKeys(deps[s.ID])
		s.UsedBy = rankedKeys(used[s.ID])
	}
}

// groupDirFor applies the grouping rules to one normalized repo-relative path.
func groupDirFor(p string) string {
	parts := strings.Split(p, "/")
	switch {
	case strings.HasSuffix(p, ".go"):
		return parentOf(parts)
	case isTSLikePath(p):
		for i := 0; i+2 < len(parts); i++ {
			if parts[i] != "src" {
				continue
			}
			switch parts[i+1] {
			case "features", "components", "lib":
				if i+3 < len(parts) {
					return strings.Join(parts[:i+3], "/")
				}
				return parentOf(parts)
			default:
				return strings.Join(parts[:i+2], "/")
			}
		}
		return parentOf(parts)
	default:
		dirParts := parts[:len(parts)-1]
		if len(dirParts) > subsystemDepthOther {
			dirParts = dirParts[:subsystemDepthOther]
		}
		if len(dirParts) == 0 {
			return "."
		}
		return strings.Join(dirParts, "/")
	}
}

func parentOf(parts []string) string {
	if len(parts) <= 1 {
		return "."
	}
	return strings.Join(parts[:len(parts)-1], "/")
}

// mergeSmallGroups folds every group below subsystemMinFiles into its parent dir, repeating until
// stable so a chain of tiny dirs collapses upward.
func mergeSmallGroups(groups map[string][]string) {
	for changed := true; changed; {
		changed = false
		for _, d := range sortedGroupDirs(groups) {
			if d == "." || len(groups[d]) >= subsystemMinFiles {
				continue
			}
			parent := path.Dir(d)
			groups[parent] = append(groups[parent], groups[d]...)
			delete(groups, d)
			changed = true
		}
	}
}

// sortedGroupDirs returns group dirs deepest first, then by name.
func sortedGroupDirs(groups map[string][]string) []string {
	dirs := make([]string, 0, len(groups))
	for d := range groups {
		dirs = append(dirs, d)
	}
	sort.Slice(dirs, func(i, j int) bool {
		di, dj := strings.Count(dirs[i], "/"), strings.Count(dirs[j], "/")
		if di != dj {
			return di > dj
		}
		return dirs[i] < dirs[j]
	})
	return dirs
}

// keySymbolRefs keeps exported symbols and returns the top subsystemKeySymbols by pagerank.
// Go exports are names starting uppercase; TS/JS accept uppercase names or function/class/interface/type kinds.
func keySymbolRefs(syms []graph.Node) []SymbolRef {
	var exported []graph.Node
	for _, s := range syms {
		if s.Name == "" || s.Kind == "file" || s.Kind == "import" {
			continue
		}
		if isExportedSymbol(s) {
			exported = append(exported, s)
		}
	}
	sort.SliceStable(exported, func(i, j int) bool {
		if exported[i].Pagerank != exported[j].Pagerank {
			return exported[i].Pagerank > exported[j].Pagerank
		}
		if exported[i].Path != exported[j].Path {
			return exported[i].Path < exported[j].Path
		}
		return exported[i].Line < exported[j].Line
	})
	if len(exported) > subsystemKeySymbols {
		exported = exported[:subsystemKeySymbols]
	}
	out := make([]SymbolRef, 0, len(exported))
	for _, s := range exported {
		out = append(out, SymbolRef{
			Name:      s.Name,
			Kind:      s.Kind,
			Path:      normalizeRepoPath(s.Path),
			Signature: s.Signature,
			Doc:       s.Doc,
			Line:      s.Line,
			EndLine:   s.Endline,
		})
	}
	return out
}

func isExportedSymbol(s graph.Node) bool {
	if startsUpper(s.Name) {
		return true
	}
	if langOf(s.Path) == "go" {
		return false
	}
	switch s.Kind {
	case "function", "class", "interface", "type":
		return true
	}
	return false
}

func startsUpper(name string) bool {
	for _, r := range name {
		return unicode.IsUpper(r)
	}
	return false
}

// rankedKeys returns map keys sorted by weight desc, then key asc.
func rankedKeys(m map[string]float64) []string {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	return keys
}
