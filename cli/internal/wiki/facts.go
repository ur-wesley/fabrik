package wiki

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"gopkg.in/yaml.v3"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

const maxModulePages = 14

// RepoFacts aggregates code graph data, manifests, capabilities, and workspace files.
type RepoFacts struct {
	RepoRoot     string
	RepoName     string
	RepoSummary  string
	Graph        graph.WikiGraphData
	Languages    []LangStat
	TopDirs      []DirStat
	KeyFiles     []string
	Capabilities []Capability
	Subsystems   []Subsystem
	Modules      []ModuleSummary
	GodNodes     []graph.Node
	SymbolByID   map[string]graph.Node
	CommByID     map[int]graph.WikiCommunityRow

	// outline is DefaultOutline, planned once by outlineSpecs and shared by build and render workers.
	// Facts must not change after the outline is first planned.
	outlineOnce  sync.Once
	outline      []PageSpec
	outlinePlans atomic.Int32
}

// filterNonProductGraph drops files, symbols, edges, routes and processes under non-product folders from a graph
// snapshot, so every wiki fact describes product code. The graph database itself is not changed.
func filterNonProductGraph(g *graph.WikiGraphData) {
	dropped := map[string]bool{}
	files := make([]graph.WikiFileRow, 0, len(g.Files))
	for _, f := range g.Files {
		if !isNonProductPath(normalizeRepoPath(f.Path)) {
			files = append(files, f)
		}
	}
	g.Files = files

	symbols := make([]graph.Node, 0, len(g.Symbols))
	for _, s := range g.Symbols {
		if isNonProductPath(normalizeRepoPath(s.Path)) {
			dropped[s.ID] = true
			continue
		}
		symbols = append(symbols, s)
	}
	g.Symbols = symbols
	gone := func(id string) bool { return dropped[id] || isNonProductPath(normalizeRepoPath(id)) }

	edges := make([]graph.Edge, 0, len(g.Edges))
	for _, e := range g.Edges {
		if !gone(e.Src) && !gone(e.Dst) {
			edges = append(edges, e)
		}
	}
	g.Edges = edges

	routes := make([]graph.RouteRow, 0, len(g.Routes))
	for _, r := range g.Routes {
		if !gone(r.Handler) {
			routes = append(routes, r)
		}
	}
	g.Routes = routes

	processes := make([]graph.WikiProcessRow, 0, len(g.Processes))
	for _, p := range g.Processes {
		if gone(p.Entry) {
			continue
		}
		steps := make([]string, 0, len(p.Steps))
		for _, s := range p.Steps {
			if !gone(s) {
				steps = append(steps, s)
			}
		}
		p.Steps = steps
		processes = append(processes, p)
	}
	g.Processes = processes
}

// LangStat summarizes file count per language.
type LangStat struct {
	Lang  string `json:"lang"`
	Files int    `json:"files"`
}

// DirStat summarizes file count per top-level directory.
type DirStat struct {
	Dir   string `json:"dir"`
	Files int    `json:"files"`
}

// ModuleSummary groups a Louvain community's files, symbols, and slug.
type ModuleSummary struct {
	Community graph.WikiCommunityRow
	Slug      string
	Title     string
	Dir       string
	Files     []string
	Symbols   []graph.Node
}

// GatherFacts builds/opens graph.db if needed and extracts structured repo facts.
func GatherFacts(ctx context.Context, repoRoot string) (*RepoFacts, []string, error) {
	var warnings []string
	var gdata graph.WikiGraphData

	db, err := graph.Open(ctx, repoRoot)
	if err != nil {
		if _, ok := graph.ParseUnsupportedSchema(err); ok {
			if _, berr := graph.FreshBuild(ctx, repoRoot); berr != nil {
				warnings = append(warnings, "graph fresh build skipped: "+berr.Error())
			} else {
				db, err = graph.Open(ctx, repoRoot)
			}
		} else {
			warnings = append(warnings, "graph open skipped: "+err.Error())
		}
	}
	if db != nil {
		defer db.Close()
		st, serr := db.Status(ctx)
		if serr == nil && (!st.Indexed || st.Stale) {
			if _, berr := db.Build(ctx); berr != nil {
				warnings = append(warnings, "graph build warning: "+berr.Error())
			}
		}
		gdata, err = db.WikiSnapshot(ctx)
		if err != nil {
			warnings = append(warnings, "graph snapshot warning: "+err.Error())
		}
	}

	filterNonProductGraph(&gdata)
	facts := &RepoFacts{
		RepoRoot:   repoRoot,
		RepoName:   filepath.Base(repoRoot),
		Graph:      gdata,
		SymbolByID: make(map[string]graph.Node, len(gdata.Symbols)),
		CommByID:   make(map[int]graph.WikiCommunityRow, len(gdata.Communities)),
	}
	for _, s := range gdata.Symbols {
		facts.SymbolByID[s.ID] = s
		if s.Godnode == 1 {
			facts.GodNodes = append(facts.GodNodes, s)
		}
	}
	for _, c := range gdata.Communities {
		facts.CommByID[c.ID] = c
	}

	facts.RepoSummary = readRepoSummary(repoRoot)
	facts.Languages, facts.TopDirs = summarizeFiles(gdata.Files)
	facts.KeyFiles = discoverKeyFiles(repoRoot)
	facts.Subsystems = DiscoverSubsystems(gdata, repoRoot)
	facts.Modules = buildModuleSummaries(gdata)
	facts.Capabilities = discoverCapabilities(repoRoot, gdata, facts.SymbolByID)
	return facts, warnings, nil
}

func readRepoSummary(repoRoot string) string {
	paras := readmeParagraphs(repoRoot, 1)
	if len(paras) == 0 {
		return "Codebase documentation generated automatically by Fabrik Wiki."
	}
	runes := []rune(paras[0])
	if len(runes) > 280 {
		return string(runes[:277]) + "..."
	}
	return paras[0]
}

// readmeParagraphs returns up to max prose paragraphs of the first README in repoRoot that has any.
// Headings, badges, HTML, and fenced code are skipped; blank lines separate paragraphs.
func readmeParagraphs(repoRoot string, max int) []string {
	if repoRoot == "" || max <= 0 {
		return nil
	}
	for _, name := range []string{"README.md", "readme.md", "README.MD"} {
		raw, err := os.ReadFile(filepath.Join(repoRoot, name))
		if err != nil {
			continue
		}
		var out, para []string
		flush := func() {
			if len(para) > 0 {
				out = append(out, strings.Join(para, " "))
				para = nil
			}
		}
		inCode := false
		for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			t := strings.TrimSpace(line)
			if strings.HasPrefix(t, "```") {
				inCode = !inCode
				flush()
				continue
			}
			if inCode {
				continue
			}
			if t == "" {
				flush()
				if len(out) >= max {
					break
				}
				continue
			}
			if strings.HasPrefix(t, "#") || strings.HasPrefix(t, "![") || strings.HasPrefix(t, "[![") || strings.HasPrefix(t, "<") {
				flush()
				continue
			}
			para = append(para, strings.TrimSpace(strings.TrimPrefix(t, ">")))
		}
		flush()
		if len(out) > 0 {
			if len(out) > max {
				out = out[:max]
			}
			return out
		}
	}
	return nil
}

func summarizeFiles(files []graph.WikiFileRow) ([]LangStat, []DirStat) {
	langCounts := map[string]int{}
	dirCounts := map[string]int{}
	for _, f := range files {
		lang := f.Lang
		if lang == "" {
			lang = "other"
		}
		langCounts[lang]++
		slash := filepath.ToSlash(f.Path)
		top := "(root)"
		if idx := strings.Index(slash, "/"); idx > 0 {
			top = slash[:idx]
		}
		dirCounts[top]++
	}
	var langs []LangStat
	for k, v := range langCounts {
		langs = append(langs, LangStat{Lang: k, Files: v})
	}
	sort.Slice(langs, func(i, j int) bool {
		if langs[i].Files != langs[j].Files {
			return langs[i].Files > langs[j].Files
		}
		return langs[i].Lang < langs[j].Lang
	})
	var dirs []DirStat
	for k, v := range dirCounts {
		dirs = append(dirs, DirStat{Dir: k, Files: v})
	}
	sort.Slice(dirs, func(i, j int) bool {
		if dirs[i].Files != dirs[j].Files {
			return dirs[i].Files > dirs[j].Files
		}
		return dirs[i].Dir < dirs[j].Dir
	})
	return langs, dirs
}

func discoverKeyFiles(repoRoot string) []string {
	candidates := []string{
		"README.md", "AGENTS.md", "CLAUDE.md", "DESIGN.md", "PLAYBOOK.md",
		"package.json", "go.mod", "Cargo.toml", "pyproject.toml", "mise.toml",
		"Makefile", "Taskfile.yml", "Taskfile.yaml", "justfile",
		".fabrik/config.yaml",
	}
	var out []string
	for _, c := range candidates {
		if fi, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(c))); err == nil && !fi.IsDir() {
			out = append(out, c)
		}
	}
	return out
}

func buildModuleSummaries(g graph.WikiGraphData) []ModuleSummary {
	symsByComm := map[int][]graph.Node{}
	filesByComm := map[int]map[string]bool{}
	for _, s := range g.Symbols {
		if s.Community <= 0 {
			continue
		}
		symsByComm[s.Community] = append(symsByComm[s.Community], s)
		if filesByComm[s.Community] == nil {
			filesByComm[s.Community] = map[string]bool{}
		}
		if s.Path != "" {
			norm := strings.ReplaceAll(filepath.ToSlash(strings.TrimSpace(s.Path)), "\\", "/")
			if norm != "" && !IsGeneratedPath(norm) {
				filesByComm[s.Community][norm] = true
			}
		}
	}

	usedSlugs := map[string]int{}
	var out []ModuleSummary
	for _, c := range g.Communities {
		syms := symsByComm[c.ID]
		if len(syms) == 0 {
			continue
		}
		title := strings.ReplaceAll(strings.TrimSpace(c.Label), "\\", "/")
		if title == "" {
			title = fmt.Sprintf("Community %d", c.ID)
		}
		baseSlug := slugify(title)
		if baseSlug == "" {
			baseSlug = fmt.Sprintf("module-%d", c.ID)
		}
		usedSlugs[baseSlug]++
		slug := baseSlug
		if usedSlugs[baseSlug] > 1 {
			slug = fmt.Sprintf("%s-%d", baseSlug, c.ID)
		}
		var files []string
		for f := range filesByComm[c.ID] {
			files = append(files, f)
		}
		sort.Strings(files)
		out = append(out, ModuleSummary{
			Community: c,
			Slug:      slug,
			Title:     title,
			Dir:       dominantModuleDir(files),
			Files:     files,
			Symbols:   syms,
		})
		if len(out) >= maxModulePages {
			break
		}
	}
	return out
}

func dominantModuleDir(files []string) string {
	counts := map[string]int{}
	for _, f := range files {
		idx := strings.LastIndex(f, "/")
		if idx <= 0 {
			continue
		}
		counts[f[:idx]]++
	}
	best := ""
	bestN := 0
	for d, n := range counts {
		if n > bestN || (n == bestN && d < best) {
			best = d
			bestN = n
		}
	}
	return best
}

var nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = nonSlugRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func discoverCapabilities(repoRoot string, g graph.WikiGraphData, symByID map[string]graph.Node) []Capability {
	var caps []Capability

	// 1. package.json scripts
	for _, pkgRel := range []string{"package.json", "gui/frontend/package.json"} {
		if raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(pkgRel))); err == nil {
			var pkg struct {
				Scripts map[string]string `json:"scripts"`
			}
			if json.Unmarshal(raw, &pkg) == nil {
				var names []string
				for k := range pkg.Scripts {
					names = append(names, k)
				}
				sort.Strings(names)
				prefix := ""
				if strings.Contains(pkgRel, "/") {
					prefix = "cd " + filepath.ToSlash(filepath.Dir(pkgRel)) + " && "
				}
				for _, k := range names {
					caps = append(caps, Capability{
						Name:        "Script: " + k,
						Category:    "task",
						Description: pkg.Scripts[k],
						How:         prefix + "bun run " + k + " (or npm run " + k + ")",
						SourceRef:   pkgRel,
					})
				}
			}
		}
	}

	// 2. Go modules / cmd entrypoints
	for _, goModRel := range []string{"go.mod", "cli/go.mod", "gui/go.mod"} {
		if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(goModRel))); err == nil {
			dir := filepath.ToSlash(filepath.Dir(goModRel))
			cd := ""
			if dir != "." {
				cd = "cd " + dir + " && "
			}
			caps = append(caps, Capability{
				Name:        "Go test & vet (" + dir + ")",
				Category:    "task",
				Description: "Run Go unit tests and static analysis",
				How:         cd + "go test ./... && go vet ./...",
				SourceRef:   goModRel,
			})
		}
	}

	// 3. Makefile targets
	if mkRaw, err := os.ReadFile(filepath.Join(repoRoot, "Makefile")); err == nil {
		sc := bufio.NewScanner(strings.NewReader(string(mkRaw)))
		lineNo := 0
		for sc.Scan() {
			lineNo++
			line := sc.Text()
			if strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ".") {
				continue
			}
			if idx := strings.Index(line, ":"); idx > 0 && !strings.Contains(line[:idx], "=") && !strings.Contains(line[:idx], " ") {
				target := strings.TrimSpace(line[:idx])
				if target != "" {
					caps = append(caps, Capability{
						Name:        "Make: " + target,
						Category:    "task",
						Description: "Makefile target",
						How:         "make " + target,
						SourceRef:   fmt.Sprintf("Makefile:%d", lineNo),
					})
				}
			}
		}
	}

	// 4. mise.toml tasks
	if miseRaw, err := os.ReadFile(filepath.Join(repoRoot, "mise.toml")); err == nil {
		var taskSection string
		sc := bufio.NewScanner(strings.NewReader(string(miseRaw)))
		lineNo := 0
		for sc.Scan() {
			lineNo++
			t := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(t, "[tasks.") && strings.HasSuffix(t, "]") {
				taskSection = strings.TrimSuffix(strings.TrimPrefix(t, "[tasks."), "]")
				caps = append(caps, Capability{
					Name:        "Mise task: " + taskSection,
					Category:    "task",
					Description: "mise.toml task",
					How:         "mise run " + taskSection,
					SourceRef:   fmt.Sprintf("mise.toml:%d", lineNo),
				})
			}
		}
		_ = taskSection
	}

	// 5. Fabrik flows (.fabrik/flows/*.yaml)
	if entries, err := os.ReadDir(filepath.Join(repoRoot, ".fabrik", "flows")); err == nil {
		for _, e := range entries {
			if e.IsDir() || (!strings.HasSuffix(e.Name(), ".yaml") && !strings.HasSuffix(e.Name(), ".yml")) {
				continue
			}
			rel := ".fabrik/flows/" + e.Name()
			if raw, rerr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel))); rerr == nil {
				var wf struct {
					Slug        string `yaml:"slug"`
					Title       string `yaml:"title"`
					Description string `yaml:"description"`
				}
				if yaml.Unmarshal(raw, &wf) == nil && wf.Slug != "" {
					caps = append(caps, Capability{
						Name:        "Flow: " + wf.Title,
						Category:    "flow",
						Description: wf.Description,
						How:         "fabrik flow run " + wf.Slug,
						SourceRef:   rel,
					})
				}
			}
		}
	}

	// 6. Routes from code graph
	for _, r := range g.Routes {
		method := r.Method
		if method == "" {
			method = "ANY"
		}
		srcRef := ""
		if n, ok := symByID[r.Handler]; ok && n.Path != "" {
			srcRef = fmt.Sprintf("%s:%d", filepath.ToSlash(n.Path), n.Line)
		}
		caps = append(caps, Capability{
			Name:        fmt.Sprintf("Route: %s %s", method, r.Pattern),
			Category:    "route",
			Description: fmt.Sprintf("Handled by %s (%s)", r.Handler, r.Framework),
			How:         fmt.Sprintf("%s %s -> %s", method, r.Pattern, r.Handler),
			SourceRef:   srcRef,
		})
	}

	// 7. Top CLI/Entry Processes from code graph
	limit := len(g.Processes)
	if limit > 15 {
		limit = 15
	}
	for _, p := range g.Processes[:limit] {
		srcRef := ""
		if n, ok := symByID[p.Entry]; ok && n.Path != "" {
			srcRef = fmt.Sprintf("%s:%d", filepath.ToSlash(n.Path), n.Line)
		}
		caps = append(caps, Capability{
			Name:        fmt.Sprintf("Entry Flow: %s", p.Label),
			Category:    "entry",
			Description: fmt.Sprintf("%s entry flow (%d steps)", p.Kind, len(p.Steps)),
			How:         fmt.Sprintf("Starts at %s", p.Entry),
			SourceRef:   srcRef,
		})
	}

	return caps
}

const (
	maxArchDiagramNodes     = 12
	maxArchDiagramEdges     = 16
	maxArchDiagramEdgeLabel = 8
	maxMermaidLabelRunes    = 32
)

// ArchitectureMermaid generates a compact, readable cross-community dependency flowchart.
func (f *RepoFacts) ArchitectureMermaid() string {
	if len(f.Modules) == 0 {
		return "flowchart TB\n  repo[\"" + mermaidLabel(f.RepoName) + "\"]"
	}
	commToIdx := map[int]int{}
	for idx, m := range f.Modules {
		commToIdx[m.Community.ID] = idx
	}

	type edgePair struct{ a, b int }
	weights := map[edgePair]int{}
	degree := map[int]int{}
	for _, e := range f.Graph.Edges {
		src, ok1 := f.SymbolByID[e.Src]
		dst, ok2 := f.SymbolByID[e.Dst]
		if !ok1 || !ok2 || src.Community == 0 || dst.Community == 0 || src.Community == dst.Community {
			continue
		}
		if _, ok := commToIdx[src.Community]; !ok {
			continue
		}
		if _, ok := commToIdx[dst.Community]; !ok {
			continue
		}
		weights[edgePair{src.Community, dst.Community}]++
		degree[src.Community]++
		degree[dst.Community]++
	}

	ranked := append([]ModuleSummary(nil), f.Modules...)
	sort.SliceStable(ranked, func(i, j int) bool {
		si := degree[ranked[i].Community.ID]*3 + len(ranked[i].Symbols)
		sj := degree[ranked[j].Community.ID]*3 + len(ranked[j].Symbols)
		if si != sj {
			return si > sj
		}
		return ranked[i].Slug < ranked[j].Slug
	})

	visible := ranked
	var otherCount, otherSymbols int
	if len(ranked) > maxArchDiagramNodes {
		visible = ranked[:maxArchDiagramNodes]
		for _, m := range ranked[maxArchDiagramNodes:] {
			otherCount++
			otherSymbols += len(m.Symbols)
		}
	}

	visibleIDs := map[int]bool{}
	var b strings.Builder
	b.WriteString("flowchart TB\n")
	for _, m := range visible {
		visibleIDs[m.Community.ID] = true
		label := mermaidLabel(m.Title)
		b.WriteString(fmt.Sprintf("  c%d[\"%s<br/>%d symbols\"]\n", m.Community.ID, label, len(m.Symbols)))
	}
	if otherCount > 0 {
		b.WriteString(fmt.Sprintf("  c_other[\"other (%d modules)<br/>%d symbols\"]\n", otherCount, otherSymbols))
	}

	type weightedEdge struct {
		a, b string
		w    int
	}
	collapsed := map[struct{ a, b string }]int{}
	for p, w := range weights {
		srcID := fmt.Sprintf("c%d", p.a)
		dstID := fmt.Sprintf("c%d", p.b)
		if !visibleIDs[p.a] {
			srcID = "c_other"
		}
		if !visibleIDs[p.b] {
			dstID = "c_other"
		}
		if srcID == dstID {
			continue
		}
		collapsed[struct{ a, b string }{srcID, dstID}] += w
	}

	var list []weightedEdge
	for pair, w := range collapsed {
		list = append(list, weightedEdge{a: pair.a, b: pair.b, w: w})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].w != list[j].w {
			return list[i].w > list[j].w
		}
		if list[i].a != list[j].a {
			return list[i].a < list[j].a
		}
		return list[i].b < list[j].b
	})
	if len(list) > maxArchDiagramEdges {
		list = list[:maxArchDiagramEdges]
	}
	for i, we := range list {
		if i < maxArchDiagramEdgeLabel {
			b.WriteString(fmt.Sprintf("  %s -->|%d| %s\n", we.a, we.w, we.b))
		} else {
			b.WriteString(fmt.Sprintf("  %s --> %s\n", we.a, we.b))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// ProcessMermaid renders a deterministic flowchart for one execution process.
func (f *RepoFacts) ProcessMermaid(p graph.WikiProcessRow) string {
	steps := p.Steps
	if len(steps) > 10 {
		steps = steps[:10]
	}
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	for i, sid := range steps {
		label := sid
		if n, ok := f.SymbolByID[sid]; ok {
			label = n.Name
		}
		b.WriteString(fmt.Sprintf("  s%d[\"%s\"]\n", i, mermaidLabel(label)))
		if i > 0 {
			b.WriteString(fmt.Sprintf("  s%d --> s%d\n", i-1, i))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func mermaidLabel(s string) string {
	s = strings.ReplaceAll(s, `"`, "'")
	s = strings.ReplaceAll(s, `\`, "/")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", "")
	runes := []rune(s)
	if len(runes) > maxMermaidLabelRunes {
		return string(runes[:maxMermaidLabelRunes-3]) + "..."
	}
	return s
}
