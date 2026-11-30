package wiki

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// DefaultOutline plans the deterministic wiki-style hierarchy from RepoFacts:
// index -> getting-started -> architecture -> one section per top-level dir (each followed by its
// subsystem pages) -> development. Slugs are at most three segments; subsystem pages nest under their section.
func DefaultOutline(f *RepoFacts) []PageSpec {
	ranked, fileScore := rankRepoFiles(f)
	taskFiles := opsFileList(f)
	groups := sectionGroups(f.Subsystems)
	slugs := subsystemPageSlugs(f.Subsystems)

	var specs []PageSpec
	add := func(sp PageSpec) {
		sp.Order = len(specs)
		specs = append(specs, sp)
	}

	add(PageSpec{
		Slug:        "index",
		Title:       "Overview",
		Kind:        "index",
		RelPath:     "index.md",
		Summary:     f.RepoSummary,
		SourceFiles: appendUnique(appendUnique(nil, f.KeyFiles...), capFiles(ranked, 10)...),
	})
	add(PageSpec{
		Slug:        "getting-started",
		Title:       "Getting Started",
		Kind:        "getting-started",
		RelPath:     "getting-started.md",
		Summary:     fmt.Sprintf("%d runnable tasks, flows, and developer recipes", len(f.Capabilities)),
		SourceFiles: taskFiles,
	})
	add(PageSpec{
		Slug:    "architecture",
		Title:   "Architecture",
		Kind:    "architecture",
		RelPath: "architecture.md",
		Summary: fmt.Sprintf("%d subsystems in %d sections, %d symbols, %d edges",
			len(f.Subsystems), len(groups), len(f.Graph.Symbols), len(f.Graph.Edges)),
		SourceFiles: capFiles(ranked, 25),
	})
	subsystemSpec := func(s Subsystem, top, slug, parent string) PageSpec {
		return PageSpec{
			Slug:        slug,
			ParentSlug:  parent,
			Title:       subsystemPageTitle(s, top),
			Dir:         s.Dir,
			Kind:        "subsystem",
			RelPath:     slug + ".md",
			Summary:     subsystemSummary(s),
			SourceFiles: capFiles(s.Files, 40),
		}
	}
	for _, g := range groups {
		if len(g.Subs) == 1 && g.Subs[0].Dir == g.Top {
			// A section whose only subsystem is its own folder (for example `pkg/auth`) is that one page.
			add(subsystemSpec(g.Subs[0], g.Top, g.Slug, ""))
			continue
		}
		add(PageSpec{
			Slug:        g.Slug,
			Title:       g.Title,
			Kind:        "section",
			RelPath:     g.Slug + ".md",
			Dir:         g.Top,
			Summary:     fmt.Sprintf("%d subsystems, %d files", len(g.Subs), g.Files),
			SourceFiles: sectionFiles(g, fileScore, 25),
		})
		for _, e := range sectionEntries(g) {
			if e.Category != nil {
				c := e.Category
				files := 0
				for _, s := range c.Subs {
					files += len(s.Files)
				}
				add(PageSpec{
					Slug:        c.Slug,
					ParentSlug:  g.Slug,
					Title:       c.Title,
					Kind:        "section",
					RelPath:     c.Slug + ".md",
					Dir:         g.Top,
					Summary:     fmt.Sprintf("%d subsystems, %d files", len(c.Subs), files),
					SourceFiles: sectionFiles(sectionGroup{Top: g.Top, Subs: c.Subs}, fileScore, 25),
				})
				for _, s := range c.Subs {
					add(subsystemSpec(s, g.Top, slugs[s.Dir], c.Slug))
				}
				continue
			}
			// A section's own folder is its page, and a container folder is folded into its section.
			if isFoldedSubsystem(e.Sub, g.Top) {
				continue
			}
			add(subsystemSpec(e.Sub, g.Top, slugs[e.Sub.Dir], g.Slug))
		}
	}
	add(PageSpec{
		Slug:        "development",
		Title:       "Development",
		Kind:        "development",
		RelPath:     "development.md",
		Summary:     "Build, test, lint, and workflow commands",
		SourceFiles: taskFiles,
	})
	dedupeOutlineTitles(specs, nil)
	return specs
}

// rankRepoFiles returns every indexed, non-generated file ordered by summed symbol pagerank (then path),
// plus the per-file score.
func rankRepoFiles(f *RepoFacts) ([]string, map[string]float64) {
	score := map[string]float64{}
	seen := map[string]bool{}
	var files []string
	for _, row := range f.Graph.Files {
		p := normalizeRepoPath(row.Path)
		if p == "" || seen[p] || IsGeneratedPath(p) {
			continue
		}
		seen[p] = true
		files = append(files, p)
	}
	for _, s := range f.Graph.Symbols {
		if p := normalizeRepoPath(s.Path); seen[p] {
			score[p] += s.Pagerank
		}
	}
	sort.SliceStable(files, func(i, j int) bool {
		if score[files[i]] != score[files[j]] {
			return score[files[i]] > score[files[j]]
		}
		return files[i] < files[j]
	})
	return files, score
}

// opsFileList is the key manifests plus the source files behind task and flow capabilities.
func opsFileList(f *RepoFacts) []string {
	out := appendUnique(nil, f.KeyFiles...)
	for _, c := range f.Capabilities {
		if c.Category == "task" || c.Category == "flow" {
			out = appendUnique(out, strings.Split(c.SourceRef, ":")[0])
		}
	}
	return out
}

// sectionFiles returns up to max files from a section's subsystems, highest pagerank first.
func sectionFiles(g sectionGroup, fileScore map[string]float64, max int) []string {
	var all []string
	for _, s := range g.Subs {
		all = appendUnique(all, s.Files...)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if fileScore[all[i]] != fileScore[all[j]] {
			return fileScore[all[i]] > fileScore[all[j]]
		}
		return all[i] < all[j]
	})
	return capFiles(all, max)
}

// subsystemPageSlugs assigns each subsystem dir its page slug, unique across the outline and
// distinct from the fixed and section slugs. Render and planning share this mapping.
func subsystemPageSlugs(subs []Subsystem) map[string]string {
	groups := sectionGroups(subs)
	taken := map[string]bool{"index": true, "getting-started": true, "architecture": true, "development": true}
	for _, g := range groups {
		taken[g.Slug] = true
		for _, c := range planCategories(g) {
			taken[c.Slug] = true
		}
	}
	out := map[string]string{}
	for _, g := range groups {
		if len(g.Subs) == 1 && g.Subs[0].Dir == g.Top {
			// A lone self-named section is itself the subsystem page.
			out[g.Subs[0].Dir] = g.Slug
			continue
		}
		cats := planCategories(g)
		for _, s := range g.Subs {
			if isFoldedSubsystem(s, g.Top) {
				// Folded subsystems have no page, so they get no slug and nothing links to them.
				continue
			}
			base := subsystemSlug(g.Top, s.Dir)
			if c, ok := cats[s.Dir]; ok {
				_, rest := roleSplit(s.Dir, g.Top)
				base = c.Slug + "/" + slugify(rest)
			}
			slug := base
			for n := 2; taken[slug]; n++ {
				slug = fmt.Sprintf("%s-%d", base, n)
			}
			taken[slug] = true
			out[s.Dir] = slug
		}
	}
	return out
}

// outlineSpecs is DefaultOutline planned once per facts and shared by the build and its render workers. It is safe
// for concurrent use and returns a copy, so no caller can change the shared plan.
func (f *RepoFacts) outlineSpecs() []PageSpec {
	f.outlineOnce.Do(func() {
		f.outline = DefaultOutline(f)
		f.outlinePlans.Add(1)
	})
	return append([]PageSpec(nil), f.outline...)
}

// outlineBySlug indexes the deterministic outline by slug, so a link label can use the title of the page it targets.
func outlineBySlug(facts *RepoFacts) map[string]PageSpec {
	out := map[string]PageSpec{}
	for _, sp := range facts.outlineSpecs() {
		out[sp.Slug] = sp
	}
	return out
}

// outlineTitlesByDir maps each subsystem dir to the title of its outline page, so labels match the page headings.
// A folded subsystem has no page, so it keeps its raw title.
func outlineTitlesByDir(facts *RepoFacts) map[string]string {
	out := subsystemTitles(facts.Subsystems)
	bySlug := outlineBySlug(facts)
	for dir, slug := range subsystemPageSlugs(facts.Subsystems) {
		if sp, ok := bySlug[slug]; ok {
			out[dir] = sp.Title
		}
	}
	return out
}

// appendUnique appends normalized, non-empty, non-generated, not-yet-listed paths.
func appendUnique(list []string, items ...string) []string {
	for _, it := range items {
		p := normalizeRepoPath(it)
		if p == "" || IsGeneratedPath(p) {
			continue
		}
		dup := false
		for _, have := range list {
			if have == p {
				dup = true
				break
			}
		}
		if !dup {
			list = append(list, p)
		}
	}
	return list
}

func capFiles(in []string, max int) []string {
	if len(in) <= max {
		return append([]string(nil), in...)
	}
	return append([]string(nil), in[:max]...)
}

// RenderDeterministicPage produces the Tier-1 Markdown body (without frontmatter/banner).
func RenderDeterministicPage(facts *RepoFacts, spec PageSpec, prov Provenance) string {
	switch spec.Kind {
	case "index":
		return renderIndexBody(facts, spec, prov)
	case "getting-started":
		return renderGettingStartedBody(facts, spec)
	case "development":
		return renderDevelopmentBody(facts, spec)
	case "architecture":
		return renderArchitectureBody(facts, spec)
	case "section":
		return renderSectionBody(facts, spec)
	case "subsystem":
		return renderSubsystemBody(facts, spec)
	default:
		return "# " + spec.Title + "\n\n" + spec.Summary + "\n"
	}
}

func escapeCell(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.ReplaceAll(s, "|", "\\|")
}

// StampProvenance attaches authoritative YAML frontmatter and provenance banner to a page body.
func StampProvenance(body string, spec PageSpec, prov Provenance, wikiRelPrefix string) (string, error) {
	cleanBody := StripFrontmatterAndBanner(body)
	fm := struct {
		Slug          string   `yaml:"slug"`
		Title         string   `yaml:"title"`
		Kind          string   `yaml:"kind"`
		GeneratedAt   string   `yaml:"generated_at"`
		Version       string   `yaml:"version"`
		GitBranch     string   `yaml:"git_branch,omitempty"`
		GitCommit     string   `yaml:"git_commit,omitempty"`
		FabrikVersion string   `yaml:"fabrik_version"`
		Generator     string   `yaml:"generator"`
		SourceFiles   []string `yaml:"source_files,omitempty"`
		WikiSchema    int      `yaml:"wiki_schema"`
		GitDirty      bool     `yaml:"git_dirty"`
	}{
		WikiSchema:    ManifestSchemaVersion,
		Slug:          spec.Slug,
		Title:         spec.Title,
		Kind:          spec.Kind,
		GeneratedAt:   prov.GeneratedAt,
		Version:       prov.Version,
		GitBranch:     prov.GitBranch,
		GitCommit:     prov.GitCommit,
		GitDirty:      prov.GitDirty,
		FabrikVersion: prov.FabrikVersion,
		Generator:     prov.Generator,
		SourceFiles:   spec.SourceFiles,
	}
	fmBytes, err := yaml.Marshal(fm)
	if err != nil {
		return "", fmt.Errorf("fabrik wiki: provenance frontmatter: %w", err)
	}

	gitBadge := "no-git"
	if prov.GitShortCommit != "" {
		state := "clean"
		if prov.GitDirty {
			state = "dirty"
		}
		branch := prov.GitBranch
		if branch == "" {
			branch = "HEAD"
		}
		gitBadge = fmt.Sprintf("%s@%s (%s)", branch, prov.GitShortCommit, state)
	}
	llmsLink := wikiRelPrefix + "llms.txt"
	banner := fmt.Sprintf(
		"> **Fabrik Wiki** · Version `%s` · Git `%s` · Generated `%s` · Generator `%s` · [llms.txt](%s)\n\n",
		prov.Version, gitBadge, prov.GeneratedAt, prov.Generator, llmsLink)

	return "---\n" + string(fmBytes) + "---\n\n" + banner + strings.TrimLeft(cleanBody, "\n") + "\n", nil
}

// StripFrontmatterAndBanner removes existing YAML frontmatter and Fabrik Wiki banner from markdown.
func StripFrontmatterAndBanner(md string) string {
	norm := strings.ReplaceAll(md, "\r\n", "\n")
	if strings.HasPrefix(norm, "---\n") {
		if end := strings.Index(norm[4:], "\n---\n"); end >= 0 {
			norm = strings.TrimLeft(norm[4+end+5:], "\n")
		}
	}
	if strings.HasPrefix(norm, "> **Fabrik Wiki**") {
		if nl := strings.Index(norm, "\n"); nl >= 0 {
			norm = strings.TrimLeft(norm[nl+1:], "\n")
		}
	}
	return norm
}

var headingLineRe = regexp.MustCompile(`^(#{1,4})\s+(.+?)\s*$`)
var anchorKeepRe = regexp.MustCompile(`[^a-z0-9\- ]+`)

// ExtractHeadings parses Markdown headings outside fenced code blocks for TOC & search anchors.
func ExtractHeadings(body string) []HeadingLink {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	var out []HeadingLink
	inCode := false
	seen := map[string]int{}
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		m := headingLineRe.FindStringSubmatch(line)
		if len(m) != 3 {
			continue
		}
		title := strings.TrimSpace(strings.TrimRight(m[2], "#"))
		anchor := anchorKeepRe.ReplaceAllString(strings.ToLower(title), "")
		anchor = strings.ReplaceAll(strings.TrimSpace(anchor), " ", "-")
		if anchor == "" {
			anchor = "section"
		}
		seen[anchor]++
		if seen[anchor] > 1 {
			anchor = fmt.Sprintf("%s-%d", anchor, seen[anchor])
		}
		out = append(out, HeadingLink{
			Level:  len(m[1]),
			Title:  title,
			Anchor: anchor,
		})
	}
	return out
}

// RenderLLMsTxt produces a standard llms.txt map for machine/agent consumption.
func RenderLLMsTxt(facts *RepoFacts, pages []PageRecord, prov Provenance) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", facts.RepoName)
	fmt.Fprintf(&b, "> %s\n>\n> Version: `%s` | Git: `%s@%s` | Generated: `%s` | Generator: `%s`\n\n",
		facts.RepoSummary, prov.Version, prov.GitBranch, prov.GitShortCommit, prov.GeneratedAt, prov.Generator)

	b.WriteString("## Wiki Pages\n\n")
	sorted := append([]PageRecord(nil), pages...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Order < sorted[j].Order })
	for _, p := range sorted {
		fmt.Fprintf(&b, "- [%s](%s) (~%d tokens): %s\n", p.Title, p.Path, p.TokensEst, p.Summary)
	}
	b.WriteString("\n")

	if len(facts.Capabilities) > 0 {
		b.WriteString("## Key Capabilities (What Can Be Done & How)\n\n")
		limit := len(facts.Capabilities)
		if limit > 30 {
			limit = 30
		}
		for _, c := range facts.Capabilities[:limit] {
			fmt.Fprintf(&b, "- **%s** (`%s`): `%s`", c.Name, c.Category, c.How)
			if c.SourceRef != "" {
				fmt.Fprintf(&b, " — %s", c.SourceRef)
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("## Machine Artifacts\n\n")
	b.WriteString("- [manifest.json](manifest.json): Full machine-readable catalog, file hashes, " +
		"provenance, and capabilities\n")
	b.WriteString("- [llms-full.txt](llms-full.txt): Single-file concatenated markdown wiki corpus\n")
	return b.String()
}

// RenderLLMsFullTxt concatenates all wiki pages into one LLM-friendly document.
func RenderLLMsFullTxt(
	facts *RepoFacts, pageContents map[string]string, pages []PageRecord, prov Provenance,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s — Full Machine Documentation\n\n", facts.RepoName)
	fmt.Fprintf(&b, "Version: %s | Git: %s@%s | Generated: %s\n\n",
		prov.Version, prov.GitBranch, prov.GitShortCommit, prov.GeneratedAt)
	sorted := append([]PageRecord(nil), pages...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Order < sorted[j].Order })
	for _, p := range sorted {
		b.WriteString("================================================================================\n")
		fmt.Fprintf(&b, "FILE: %s\n", p.Path)
		b.WriteString("================================================================================\n\n")
		b.WriteString(StripFrontmatterAndBanner(pageContents[p.Slug]))
		b.WriteString("\n\n")
	}
	return b.String()
}
