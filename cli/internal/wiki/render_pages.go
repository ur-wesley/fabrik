package wiki

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

// Limits for the deterministic (no-AI) page bodies.
const (
	quickIndexReadmeParas       = 2
	quickGettingStartedCommands = 10
	quickArchMaxNodes           = 12
	quickArchMaxCoreSymbols     = 15
	quickArchMaxProcesses       = 15
	quickArchMaxRoutes          = 25
	quickNeighborMaxNodes       = 8
	quickStatsMaxTopDirs        = 12
	quickStartLanguages         = 5
)

// quickCommandHints marks capability names most useful to a newcomer. Read-only after init.
//
//nolint:gochecknoglobals // read-only hint table, intentionally package-level.
var quickCommandHints = []string{"build", "dev", "run", "start", "install"}

// toolchainFiles maps a manifest or task-runner file to the tool it implies. Read-only after init.
//
//nolint:gochecknoglobals // read-only manifest table, intentionally package-level.
var toolchainFiles = []struct{ file, tool string }{
	{"go.mod", "Go"},
	{"Cargo.toml", "Rust (Cargo)"},
	{"pyproject.toml", "Python"},
	{"package.json", "Node.js (npm/bun)"},
	{"pubspec.yaml", "Dart / Flutter"},
	{"Package.swift", "Swift (SwiftPM)"},
	{"mix.exs", "Elixir (Mix)"},
	{"build.zig", "Zig"},
	{"composer.json", "PHP (Composer)"},
	{"Gemfile", "Ruby (Bundler)"},
	{"pom.xml", "Java (Maven)"},
	{"build.gradle.kts", "Kotlin (Gradle)"},
	{"build.gradle", "Java (Gradle)"},
	{"CMakeLists.txt", "C/C++ (CMake)"},
	{"deno.json", "Deno"},
	{"mise.toml", "mise"},
	{"Makefile", "make"},
	{"Taskfile.yml", "Task"},
	{"Taskfile.yaml", "Task"},
	{"justfile", "just"},
}

// renderIndexBody is the overview: README prose, a map of the wiki, then repository statistics last.
func renderIndexBody(facts *RepoFacts, spec PageSpec, prov Provenance) string {
	var b strings.Builder
	b.WriteString("# " + facts.RepoName + "\n\n")
	intro := readmeParagraphs(facts.RepoRoot, quickIndexReadmeParas)
	if len(intro) == 0 && facts.RepoSummary != "" {
		intro = []string{facts.RepoSummary}
	}
	for _, p := range intro {
		b.WriteString(p + "\n\n")
	}

	b.WriteString("## What's in this wiki\n\n")
	fmt.Fprintf(&b, "- [Getting Started](%s) — what the project is, its toolchain, and the commands to run it\n",
		RelLink(spec.RelPath, "getting-started.md"))
	fmt.Fprintf(&b, "- [Architecture](%s) - how the subsystems depend on each other, "+
		"plus entry points and routes\n",
		RelLink(spec.RelPath, "architecture.md"))
	for _, g := range sectionGroups(facts.Subsystems) {
		fmt.Fprintf(&b, "- [%s](%s) — %d subsystems, %d files\n",
			escapeCell(g.Title), RelLink(spec.RelPath, g.Slug+".md"), len(g.Subs), g.Files)
	}
	fmt.Fprintf(&b, "- [Development](%s) — tasks, flows, tests, lint, and configuration files\n\n",
		RelLink(spec.RelPath, "development.md"))

	b.WriteString(renderRepoStats(facts, prov))
	return b.String()
}

// renderRepoStats is the final section of the overview; it carries all counts and provenance.
func renderRepoStats(facts *RepoFacts, prov Provenance) string {
	var b strings.Builder
	b.WriteString("## Repository statistics\n\n")
	fmt.Fprintf(&b, "Indexed `%d` files, `%d` symbols, `%d` communities, and `%d` processes.\n\n",
		len(facts.Graph.Files), len(facts.Graph.Symbols), len(facts.Modules), len(facts.Graph.Processes))

	if len(facts.Languages) > 0 {
		b.WriteString("**Languages**\n\n| Language | Files |\n|---|---:|\n")
		for _, l := range facts.Languages {
			fmt.Fprintf(&b, "| `%s` | %d |\n", escapeCell(l.Lang), l.Files)
		}
		b.WriteString("\n")
	}
	if len(facts.TopDirs) > 0 {
		b.WriteString("**Top-level directories**\n\n| Directory | Files |\n|---|---:|\n")
		for i, d := range facts.TopDirs {
			if i >= quickStatsMaxTopDirs {
				break
			}
			fmt.Fprintf(&b, "| `%s/` | %d |\n", escapeCell(d.Dir), d.Files)
		}
		b.WriteString("\n")
	}

	b.WriteString("**Snapshot**\n\n| Field | Value |\n|---|---|\n")
	fmt.Fprintf(&b, "| Project version | `%s` |\n", escapeCell(prov.Version))
	if prov.GitBranch != "" || prov.GitShortCommit != "" {
		state := "clean"
		if prov.GitDirty {
			state = "dirty"
		}
		fmt.Fprintf(&b, "| Git state | `%s@%s` (%s) |\n",
			escapeCell(prov.GitBranch), escapeCell(prov.GitShortCommit), state)
	}
	fmt.Fprintf(&b, "| Generated at | `%s` |\n", escapeCell(prov.GeneratedAt))
	return b.String()
}

// renderGettingStartedBody says what the project is, what it needs, and the commands to run it.
func renderGettingStartedBody(facts *RepoFacts, spec PageSpec) string {
	var b strings.Builder
	b.WriteString("# " + spec.Title + "\n\n")
	if facts.RepoSummary != "" {
		b.WriteString(facts.RepoSummary + "\n\n")
	}

	b.WriteString("## Prerequisites & Toolchain\n\n")
	if langs := topLanguages(facts.Languages, quickStartLanguages); len(langs) > 0 {
		b.WriteString("- **Languages:** " + strings.Join(langs, ", ") + "\n")
	}
	if tools := detectToolchain(facts); len(tools) > 0 {
		b.WriteString("- **Toolchain:** " + strings.Join(tools, ", ") + "\n")
	}
	b.WriteString("\n")

	b.WriteString("## Common Commands\n\n")
	cmds := quickStartCommands(facts.Capabilities)
	if len(cmds) == 0 {
		b.WriteString("No build or run tasks were detected. See [Development](" +
			RelLink(spec.RelPath, "development.md") + ").\n\n")
		return b.String()
	}
	for i, c := range cmds {
		fmt.Fprintf(&b, "%d. **%s** — `%s`\n", i+1, c.Name, c.How)
	}
	b.WriteString("\nFor the full task table, test and lint commands, and configuration files, see [Development](" +
		RelLink(spec.RelPath, "development.md") + ").\n")
	return b.String()
}

func topLanguages(langs []LangStat, max int) []string {
	var out []string
	for i, l := range langs {
		if i >= max {
			break
		}
		noun := "files"
		if l.Files == 1 {
			noun = "file"
		}
		out = append(out, fmt.Sprintf("`%s` (%d %s)", escapeCell(l.Lang), l.Files, noun))
	}
	return out
}

// detectToolchain names the toolchains implied by manifest or task-runner files found anywhere in the
// repository (key files and every indexed path, matched by basename), in toolchainFiles order.
func detectToolchain(facts *RepoFacts) []string {
	have := map[string]bool{}
	for _, kf := range facts.KeyFiles {
		have[path.Base(normalizeRepoPath(kf))] = true
	}
	for _, f := range facts.Graph.Files {
		p := normalizeRepoPath(f.Path)
		if p == "" || IsGeneratedPath(p) {
			continue
		}
		have[path.Base(p)] = true
	}
	var out []string
	seen := map[string]bool{}
	for _, tf := range toolchainFiles {
		if have[tf.file] && !seen[tf.tool] {
			seen[tf.tool] = true
			out = append(out, tf.tool)
		}
	}
	return out
}

// hasHintWord reports whether one of the name's words (split on non-alphanumerics) is a command hint.
// Whole words only, so "run" does not match "rerun" or "runner".
func hasHintWord(name string) bool {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, w := range words {
		for _, h := range quickCommandHints {
			if w == h {
				return true
			}
		}
	}
	return false
}

// quickStartCommands picks the task and CLI capabilities a newcomer runs first, preferring build/run names.
func quickStartCommands(caps []Capability) []Capability {
	var preferred, rest []Capability
	for _, c := range caps {
		if c.Category != "task" && c.Category != "cli" {
			continue
		}
		if hasHintWord(c.Name) {
			preferred = append(preferred, c)
		} else {
			rest = append(rest, c)
		}
	}
	out := append(preferred, rest...)
	if len(out) > quickGettingStartedCommands {
		out = out[:quickGettingStartedCommands]
	}
	return out
}

// renderDevelopmentBody is the full reference: test/lint/format commands, config files, every capability table.
func renderDevelopmentBody(facts *RepoFacts, spec PageSpec) string {
	var b strings.Builder
	b.WriteString("# " + spec.Title + "\n\n")

	b.WriteString("## Test, Lint & Format\n\n")
	var checks []Capability
	for _, c := range facts.Capabilities {
		text := strings.ToLower(c.Name + " " + c.How)
		for _, kw := range []string{"test", "lint", "format", "fmt", "vet", "typecheck"} {
			if strings.Contains(text, kw) {
				checks = append(checks, c)
				break
			}
		}
	}
	if len(checks) == 0 {
		b.WriteString("No test, lint, or format commands were detected.\n\n")
	} else {
		b.WriteString("| Action | How | Source |\n|---|---|---|\n")
		for _, c := range checks {
			fmt.Fprintf(&b, "| %s | `%s` | %s |\n", escapeCell(c.Name), escapeCell(c.How), sourceRefCell(c))
		}
		b.WriteString("\n")
	}

	b.WriteString("## Configuration Files\n\n")
	if len(facts.KeyFiles) == 0 {
		b.WriteString("No configuration or manifest files were detected.\n\n")
	} else {
		for _, kf := range facts.KeyFiles {
			fmt.Fprintf(&b, "- `%s`\n", escapeCell(kf))
		}
		b.WriteString("\n")
	}

	b.WriteString(renderCapabilityTables(facts))
	return b.String()
}

// renderCapabilityTables lists every capability grouped by category.
func renderCapabilityTables(facts *RepoFacts) string {
	var b strings.Builder
	grouped := map[string][]Capability{}
	for _, c := range facts.Capabilities {
		grouped[c.Category] = append(grouped[c.Category], c)
	}
	for _, cat := range []string{"task", "flow", "route", "entry", "cli", "mcp"} {
		items := grouped[cat]
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "## Capabilities: `%s`\n\n", cat)
		b.WriteString("| Action | How | Details | Source |\n|---|---|---|---|\n")
		for _, item := range items {
			fmt.Fprintf(&b, "| %s | `%s` | %s | %s |\n",
				escapeCell(item.Name), escapeCell(item.How), escapeCell(item.Description), sourceRefCell(item))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func sourceRefCell(c Capability) string {
	if c.SourceRef == "" {
		return "-"
	}
	return "`" + escapeCell(c.SourceRef) + "`"
}

// renderArchitectureBody shows the subsystem dependency map, the subsystem index, and entry points and routes.
func renderArchitectureBody(facts *RepoFacts, spec PageSpec) string {
	var b strings.Builder
	slugs := subsystemPageSlugs(facts.Subsystems)
	titles := outlineTitlesByDir(facts)
	b.WriteString("# Architecture\n\n")
	b.WriteString("The repository is organised into subsystems, listed below. " +
		"An arrow points from a subsystem to the subsystems it calls into.\n\n")

	b.WriteString("## Dependency Map\n\n```mermaid\n" + subsystemDependencyMermaid(facts.Subsystems) + "\n```\n\n")

	b.WriteString("## Subsystems\n\n")
	b.WriteString("| Subsystem | Location | Summary |\n|---|---|---|\n")
	for _, g := range sectionGroups(facts.Subsystems) {
		for _, s := range g.Subs {
			// A folded subsystem has no page: its row is plain text.
			name := escapeCell(titles[s.Dir])
			if slug, ok := slugs[s.Dir]; ok {
				name = fmt.Sprintf("[%s](%s)", name, RelLink(spec.RelPath, slug+".md"))
			}
			fmt.Fprintf(&b, "| %s | `%s` | %s |\n",
				name, escapeCell(s.Dir), escapeCell(firstSentence(subsystemSummary(s))))
		}
	}
	b.WriteString("\n")

	if core := coreSymbols(facts.GodNodes, quickArchMaxCoreSymbols); len(core) > 0 {
		b.WriteString("## Core Symbols\n\nHigh-centrality symbols that much of the code depends on.\n\n")
		b.WriteString("| Symbol | Kind | Location |\n|---|---|---|\n")
		for _, g := range core {
			fmt.Fprintf(&b, "| `%s` | `%s` | %s |\n",
				escapeCell(g.Name), escapeCell(g.Kind), codeLink(g.Path, g.Line))
		}
		b.WriteString("\n")
	}

	if len(facts.Graph.Processes) == 0 && len(facts.Graph.Routes) == 0 {
		return b.String()
	}
	b.WriteString("## Entry Points & Routes\n\n")
	if len(facts.Graph.Processes) > 0 {
		b.WriteString("### Entry processes\n\n| Entry point | Location |\n|---|---|\n")
		for i, p := range facts.Graph.Processes {
			if i >= quickArchMaxProcesses {
				break
			}
			name, loc := p.Label, "-"
			if n, ok := facts.SymbolByID[p.Entry]; ok {
				name = n.Name
				loc = codeLink(n.Path, n.Line)
			}
			fmt.Fprintf(&b, "| %s | %s |\n", escapeCell(name), loc)
		}
		b.WriteString("\n")
	}
	if len(facts.Graph.Routes) > 0 {
		b.WriteString("### Routes\n\n| Route | Handler |\n|---|---|\n")
		for i, r := range facts.Graph.Routes {
			if i >= quickArchMaxRoutes {
				break
			}
			handler := "`" + escapeCell(r.Handler) + "`"
			if n, ok := facts.SymbolByID[r.Handler]; ok {
				handler = codeLink(n.Path, n.Line)
			}
			fmt.Fprintf(&b, "| `%s %s` | %s |\n", escapeCell(r.Method), escapeCell(r.Pattern), handler)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// coreSymbols returns up to max god nodes ordered by pagerank, then path and line, for a stable table.
func coreSymbols(nodes []graph.Node, max int) []graph.Node {
	sorted := append([]graph.Node(nil), nodes...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Pagerank != b.Pagerank {
			return a.Pagerank > b.Pagerank
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	if len(sorted) > max {
		sorted = sorted[:max]
	}
	return sorted
}

// subsystemDependencyMermaid draws the first subsystems (by score) and their DependsOn edges.
func subsystemDependencyMermaid(subs []Subsystem) string {
	var shown []Subsystem
	for _, s := range subs {
		if isRootSubsystem(s.Dir) {
			continue
		}
		if len(shown) >= quickArchMaxNodes {
			break
		}
		shown = append(shown, s)
	}
	if len(shown) == 0 {
		return "flowchart LR\n  none[\"No subsystems detected\"]"
	}
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	ids := map[string]string{}
	for i, s := range shown {
		id := fmt.Sprintf("s%d", i)
		ids[s.Dir] = id
		fmt.Fprintf(&b, "  %s[\"%s\"]\n", id, mermaidLabel(s.Title))
	}
	for _, s := range shown {
		for _, d := range s.DependsOn {
			if to, ok := ids[d]; ok {
				fmt.Fprintf(&b, "  %s --> %s\n", ids[s.Dir], to)
			}
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// renderSectionBody describes one top-level directory and tables its subsystem pages.
func renderSectionBody(facts *RepoFacts, spec PageSpec) string {
	var b strings.Builder
	b.WriteString("# " + spec.Title + "\n\n")
	var group *sectionGroup
	for _, g := range sectionGroups(facts.Subsystems) {
		if g.Top == spec.Dir {
			gg := g
			group = &gg
			break
		}
	}
	if group == nil {
		b.WriteString(spec.Summary + "\n")
		return b.String()
	}
	slugs := subsystemPageSlugs(facts.Subsystems)
	titles := outlineTitlesByDir(facts)
	fmt.Fprintf(&b, "The `%s/` directory is grouped into the subsystems below. "+
		"Each subsystem page lists its key components and dependencies.\n\n", escapeCell(group.Top))
	b.WriteString("| Subsystem | Location | Summary |\n|---|---|---|\n")
	row := func(s Subsystem) {
		fmt.Fprintf(&b, "| [%s](%s) | `%s` | %s |\n", escapeCell(titles[s.Dir]),
			RelLink(spec.RelPath, slugs[s.Dir]+".md"), escapeCell(s.Dir), escapeCell(firstSentence(subsystemSummary(s))))
	}
	// Folded subsystems have no page, so they are not linked; their key symbols are listed below instead.
	var folded []SymbolRef
	for _, e := range sectionEntries(*group) {
		if spec.ParentSlug != "" {
			// A category page lists only its own members.
			if e.Category != nil && e.Category.Slug == spec.Slug {
				for _, s := range e.Category.Subs {
					row(s)
				}
			}
			continue
		}
		switch {
		case e.Category != nil:
			dirs := make([]string, 0, len(e.Category.Subs))
			for _, m := range e.Category.Subs {
				dirs = append(dirs, m.Dir)
			}
			fmt.Fprintf(&b, "| [%s](%s) | `%s` | %d subsystems |\n",
				escapeCell(e.Category.Title), RelLink(spec.RelPath, e.Category.Slug+".md"),
				escapeCell(commonDirOf(dirs)), len(e.Category.Subs))
		case isFoldedSubsystem(e.Sub, group.Top):
			folded = append(folded, e.Sub.KeySymbols...)
		default:
			row(e.Sub)
		}
	}
	b.WriteString("\n")
	if len(folded) > 0 {
		const maxFoldedSymbols = 15
		if len(folded) > maxFoldedSymbols {
			folded = folded[:maxFoldedSymbols]
		}
		b.WriteString("## Key components\n\n")
		b.WriteString("| Component | Location | Responsibility |\n|---|---|---|\n")
		for _, s := range folded {
			fmt.Fprintf(&b, "| `%s` | %s | %s |\n",
				escapeCell(s.Name), codeLink(s.Path, s.Line), symbolResponsibility(s))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// renderSubsystemBody is one code unit: intro, key components, neighbours, and a small dependency map.
func renderSubsystemBody(facts *RepoFacts, spec PageSpec) string {
	var sub *Subsystem
	for i := range facts.Subsystems {
		if facts.Subsystems[i].Dir == spec.Dir {
			sub = &facts.Subsystems[i]
			break
		}
	}
	if sub == nil {
		return "# " + spec.Title + "\n\n" + spec.Summary + "\n"
	}
	slugs := subsystemPageSlugs(facts.Subsystems)
	titles := outlineTitlesByDir(facts)

	var b strings.Builder
	b.WriteString("# " + spec.Title + "\n\n")
	if sub.DocComment != "" {
		b.WriteString(sub.DocComment + "\n\n")
	}
	parentSlug, parentTitle := subsystemParent(facts, sub.Dir)
	meta := fmt.Sprintf("directory `%s` · %d files · `%s`", escapeCell(sub.Dir), len(sub.Files), escapeCell(sub.Lang))
	// A lone section's subsystem is the section page itself, so it has no parent link to point at.
	if parentSlug != spec.Slug {
		meta = fmt.Sprintf("Part of [%s](%s) · ", escapeCell(parentTitle), RelLink(spec.RelPath, parentSlug+".md")) + meta
	}
	b.WriteString(meta + "\n\n")

	b.WriteString("## Key components\n\n")
	if len(sub.KeySymbols) == 0 {
		b.WriteString("No exported symbols were detected.\n\n")
	} else {
		b.WriteString("| Component | Location | Responsibility |\n|---|---|---|\n")
		for _, s := range sub.KeySymbols {
			fmt.Fprintf(&b, "| `%s` | %s | %s |\n",
				escapeCell(s.Name), codeLink(s.Path, s.Line), symbolResponsibility(s))
		}
		b.WriteString("\n")
	}

	b.WriteString("## Depends on & Used by\n\n")
	b.WriteString("- **Depends on:** " + neighborLinks(sub.DependsOn, spec.RelPath, titles, slugs) + "\n")
	b.WriteString("- **Used by:** " + neighborLinks(sub.UsedBy, spec.RelPath, titles, slugs) + "\n\n")

	if mermaid := subsystemNeighborhoodMermaid(*sub, spec.Title, titles); mermaid != "" {
		b.WriteString("## Dependency map\n\n```mermaid\n" + mermaid + "\n```\n")
	}
	return b.String()
}

// subsystemParent is the page a subsystem is part of, as its slug and outline title: its category when it has
// one, else its section.
func subsystemParent(facts *RepoFacts, dir string) (string, string) {
	top := sectionKeyOf(dir)
	slug, title := sectionSlug(top), sectionTitleOf(top)
	for _, g := range sectionGroups(facts.Subsystems) {
		if g.Top != top {
			continue
		}
		if c, ok := planCategories(g)[dir]; ok {
			slug, title = c.Slug, c.Title
		}
		break
	}
	if sp, ok := outlineBySlug(facts)[slug]; ok {
		title = sp.Title
	}
	return slug, title
}

// symbolResponsibility is the first sentence of the symbol's doc, else its signature.
func symbolResponsibility(s SymbolRef) string {
	if s.Doc != "" {
		return escapeCell(firstSentence(s.Doc))
	}
	if s.Signature != "" {
		return "`" + escapeCell(s.Signature) + "`"
	}
	return "-"
}

// neighborLinks lists neighbouring subsystems: linked when they have a page, plain text when they are folded,
// and skipped when they are the root subsystem.
func neighborLinks(dirs []string, from string, titles map[string]string, slugs map[string]string) string {
	var parts []string
	for _, d := range dirs {
		title, known := titles[d]
		if !known {
			continue
		}
		slug, ok := slugs[d]
		if !ok {
			parts = append(parts, escapeCell(title))
			continue
		}
		parts = append(parts, fmt.Sprintf("[%s](%s)", escapeCell(title), RelLink(from, slug+".md")))
	}
	if len(parts) == 0 {
		return "nothing else in this repository"
	}
	return strings.Join(parts, ", ")
}

// subsystemNeighborhoodMermaid draws the subsystem and up to quickNeighborMaxNodes-1 neighbours.
func subsystemNeighborhoodMermaid(sub Subsystem, title string, titles map[string]string) string {
	var nodes, edges strings.Builder
	ids := map[string]string{sub.Dir: "c"}
	fmt.Fprintf(&nodes, "  c[\"%s\"]\n", mermaidLabel(title))
	node := func(dir string) (string, bool) {
		if id, ok := ids[dir]; ok {
			return id, true
		}
		title, ok := titles[dir]
		if !ok || len(ids) >= quickNeighborMaxNodes {
			return "", false
		}
		id := fmt.Sprintf("n%d", len(ids))
		ids[dir] = id
		fmt.Fprintf(&nodes, "  %s[\"%s\"]\n", id, mermaidLabel(title))
		return id, true
	}
	for _, d := range sub.DependsOn {
		if id, ok := node(d); ok {
			fmt.Fprintf(&edges, "  c --> %s\n", id)
		}
	}
	for _, u := range sub.UsedBy {
		if id, ok := node(u); ok {
			fmt.Fprintf(&edges, "  %s --> c\n", id)
		}
	}
	if len(ids) == 1 {
		return ""
	}
	return strings.TrimRight("flowchart LR\n"+nodes.String()+edges.String(), "\n")
}

// subsystemTitles maps each page-bearing subsystem dir to its title.
func subsystemTitles(subs []Subsystem) map[string]string {
	out := map[string]string{}
	for _, s := range subs {
		if !isRootSubsystem(s.Dir) {
			out[s.Dir] = s.Title
		}
	}
	return out
}

// codeLink is a repo-relative `path:line` link that anchors to the line.
func codeLink(file string, line int) string {
	p := normalizeRepoPath(file)
	target := strings.NewReplacer(" ", "%20", ")", "%29").Replace(p)
	return fmt.Sprintf("[%s:%d](%s#L%d)", escapeCell(p), line, target, line)
}

// firstSentence returns the leading sentence of s, collapsing whitespace.
func firstSentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	for i := 0; i+1 < len(s); i++ {
		if (s[i] == '.' || s[i] == '!' || s[i] == '?') && s[i+1] == ' ' {
			return s[:i+1]
		}
	}
	return s
}
