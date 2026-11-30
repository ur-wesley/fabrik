package wiki

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

func subsystemIDs(subs []Subsystem) []string {
	ids := make([]string, 0, len(subs))
	for _, s := range subs {
		ids = append(ids, s.ID)
	}
	return ids
}

func findSubsystem(t *testing.T, subs []Subsystem, id string) Subsystem {
	t.Helper()
	for _, s := range subs {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("no subsystem %q in %v", id, subsystemIDs(subs))
	return Subsystem{}
}

func TestDiscoverSubsystemsGroupsByPackageAndFeature(t *testing.T) {
	g := graph.WikiGraphData{Files: []graph.WikiFileRow{
		{Path: "cli/internal/wiki/a.go", Lang: "go"},
		{Path: "cli/internal/wiki/b.go", Lang: "go"},
		{Path: "cli/internal/wiki/c.go", Lang: "go"},
		{Path: "gui/frontend/src/features/overview/x.tsx", Lang: "tsx"},
		{Path: "gui/frontend/src/features/overview/y.tsx", Lang: "tsx"},
		{Path: "gui/frontend/src/features/overview/z.tsx", Lang: "tsx"},
		{Path: "gui/frontend/src/features/overview/x.test.tsx", Lang: "tsx"},
	}}

	subs := DiscoverSubsystems(g, "")
	assert.ElementsMatch(t, []string{"cli/internal/wiki", "gui/frontend/src/features/overview"}, subsystemIDs(subs))

	feature := findSubsystem(t, subs, "gui/frontend/src/features/overview")
	assert.Len(t, feature.Files, 3)
	assert.NotContains(t, feature.Files, "gui/frontend/src/features/overview/x.test.tsx")
	assert.Equal(t, "Overview", feature.Title)
	assert.Equal(t, "Wiki", findSubsystem(t, subs, "cli/internal/wiki").Title)
}

func TestDiscoverSubsystemsMergesTinyDirs(t *testing.T) {
	g := graph.WikiGraphData{Files: []graph.WikiFileRow{
		{Path: "svc/api/a.go", Lang: "go"},
		{Path: "svc/api/b.go", Lang: "go"},
		{Path: "svc/api/c.go", Lang: "go"},
		{Path: "svc/tiny/x.go", Lang: "go"},
	}}

	subs := DiscoverSubsystems(g, "")
	ids := subsystemIDs(subs)
	assert.Contains(t, ids, "svc/api")
	assert.NotContains(t, ids, "svc/tiny", "a one-file dir must merge into its parent")
	var owner string
	for _, s := range subs {
		for _, f := range s.Files {
			if f == "svc/tiny/x.go" {
				owner = s.ID
			}
		}
	}
	assert.NotEmpty(t, owner, "merged file must still be indexed")
	assert.NotEqual(t, "svc/tiny", owner, "merged file must move to the parent group")
}

func TestDiscoverSubsystemsKeySymbolsAreExportedByPagerank(t *testing.T) {
	g := graph.WikiGraphData{
		Files: []graph.WikiFileRow{
			{Path: "pkg/lib/a.go", Lang: "go"},
			{Path: "pkg/lib/b.go", Lang: "go"},
			{Path: "pkg/lib/c.go", Lang: "go"},
		},
		Symbols: []graph.Node{
			{ID: "s1", Kind: "function", Name: "Public", Path: "pkg/lib/a.go", Line: 3, Pagerank: 0.5, Lang: "go"},
			{ID: "s2", Kind: "function", Name: "private", Path: "pkg/lib/a.go", Line: 9, Pagerank: 0.9, Lang: "go"},
			{ID: "s3", Kind: "function", Name: "Other", Path: "pkg/lib/b.go", Line: 4, Pagerank: 0.7, Lang: "go"},
		},
	}

	subs := DiscoverSubsystems(g, "")
	require.Len(t, subs, 1)
	var names []string
	for _, s := range subs[0].KeySymbols {
		names = append(names, s.Name)
	}
	assert.Equal(t, []string{"Other", "Public"}, names)
	assert.Equal(t, "pkg/lib/b.go", subs[0].KeySymbols[0].Path)
}

func TestDiscoverSubsystemsDependsOnFromEdges(t *testing.T) {
	g := graph.WikiGraphData{
		Files: []graph.WikiFileRow{
			{Path: "a/x/p.go", Lang: "go"}, {Path: "a/x/q.go", Lang: "go"}, {Path: "a/x/r.go", Lang: "go"},
			{Path: "b/y/p.go", Lang: "go"}, {Path: "b/y/q.go", Lang: "go"}, {Path: "b/y/r.go", Lang: "go"},
		},
		Symbols: []graph.Node{
			{ID: "s1", Kind: "function", Name: "A", Path: "a/x/p.go", Lang: "go"},
			{ID: "s2", Kind: "function", Name: "B", Path: "b/y/p.go", Lang: "go"},
		},
		Edges: []graph.Edge{
			{Src: "s1", Dst: "s2", Kind: "calls", Weight: 2},
			{Src: "s2", Dst: "s1", Kind: "calls"},
		},
	}

	subs := DiscoverSubsystems(g, "")
	ax := findSubsystem(t, subs, "a/x")
	by := findSubsystem(t, subs, "b/y")
	assert.Equal(t, []string{"b/y"}, ax.DependsOn)
	assert.Equal(t, []string{"a/x"}, by.DependsOn)
	assert.Equal(t, []string{"b/y"}, ax.UsedBy)
	assert.Equal(t, []string{"a/x"}, by.UsedBy)
}

func TestDefaultOutlineIsHierarchical(t *testing.T) {
	g := graph.WikiGraphData{Files: []graph.WikiFileRow{
		{Path: "cli/internal/wiki/a.go", Lang: "go"},
		{Path: "cli/internal/wiki/b.go", Lang: "go"},
		{Path: "cli/internal/wiki/c.go", Lang: "go"},
		{Path: "cli/cmd/fabrik/x.go", Lang: "go"},
		{Path: "cli/cmd/fabrik/y.go", Lang: "go"},
		{Path: "cli/cmd/fabrik/z.go", Lang: "go"},
		{Path: "gui/frontend/src/features/overview/x.tsx", Lang: "tsx"},
		{Path: "gui/frontend/src/features/overview/y.tsx", Lang: "tsx"},
		{Path: "gui/frontend/src/features/overview/z.tsx", Lang: "tsx"},
	}}
	facts := &RepoFacts{RepoName: "demo", RepoSummary: "Demo", Graph: g, Subsystems: DiscoverSubsystems(g, "")}

	specs := DefaultOutline(facts)
	require.NotEmpty(t, specs)
	assert.Equal(t, "index", specs[0].Slug)
	assert.Equal(t, "index.md", specs[0].RelPath)
	assert.Equal(t, "Overview", specs[0].Title)

	bySlug := map[string]PageSpec{}
	for _, sp := range specs {
		bySlug[sp.Slug] = sp
		assert.LessOrEqual(t, strings.Count(sp.Slug, "/")+1, 3, "slug %q has too many segments", sp.Slug)
		assert.Equal(t, sp.Slug+".md", sp.RelPath)
	}

	assert.Equal(t, "section", bySlug["cli"].Kind)
	assert.Equal(t, "section", bySlug["gui"].Kind)
	sub, ok := bySlug["cli/internal-wiki"]
	require.True(t, ok, "missing cli/internal-wiki subsystem page")
	assert.Equal(t, "subsystem", sub.Kind)
	assert.Equal(t, "cli", sub.ParentSlug)
	assert.Equal(t, "subsystem", bySlug["gui/frontend-src-features-overview"].Kind)
	assert.Equal(t, "gui", bySlug["gui/frontend-src-features-overview"].ParentSlug)

	var subsystemPages int
	for _, sp := range specs {
		if sp.Kind != "subsystem" {
			continue
		}
		subsystemPages++
		top := strings.SplitN(sp.Slug, "/", 2)[0]
		assert.Equal(t, top, sp.ParentSlug, "subsystem %q must nest under its section", sp.Slug)
		assert.Equal(t, "section", bySlug[top].Kind)
	}
	assert.Equal(t, 3, subsystemPages)

	assert.Equal(t, "development", specs[len(specs)-1].Slug)
	for i, sp := range specs {
		assert.Equal(t, i, sp.Order, "order must equal position")
	}
}

func TestBuildPrunesObsoletePagesFromV1(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	outDir := ResolveOutDir(repo, "")

	require.NoError(t, os.MkdirAll(filepath.Join(outDir, "modules"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "modules", "old.md"), []byte("# old\n"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(outDir, "site"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "site", "custom.md"), []byte("keep me"), 0o644))
	v1 := `{"schema_version":1,"repo_name":"demo","pages":[{"slug":"modules/old","title":"Old",` +
		`"kind":"module","path":"modules/old.md","summary":"","order":10,"tokens_est":1}],"capabilities":[]}`
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "manifest.json"), []byte(v1), 0o644))

	// A v1 manifest must still load.
	_, err := LoadManifest(outDir)
	require.NoError(t, err)

	_, err = Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "deterministic"}, nil)
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(outDir, "modules", "old.md"))
	assert.True(t, os.IsNotExist(err), "obsolete v1 module page must be pruned")
	_, err = os.Stat(filepath.Join(outDir, "modules"))
	assert.True(t, os.IsNotExist(err), "empty directories left by pruning must be removed")

	raw, err := os.ReadFile(filepath.Join(outDir, "site", "custom.md"))
	require.NoError(t, err)
	assert.Equal(t, "keep me", string(raw), "site/ must not be pruned, even for *.md files")

	manRaw, err := os.ReadFile(filepath.Join(outDir, "manifest.json"))
	require.NoError(t, err)
	var m Manifest
	require.NoError(t, json.Unmarshal(manRaw, &m))
	assert.Equal(t, 2, m.SchemaVersion)
}

func TestDefaultOutlineHasNoRootSubsystemPage(t *testing.T) {
	g := graph.WikiGraphData{Files: []graph.WikiFileRow{
		{Path: "README.md", Lang: "markdown"},
		{Path: "go.mod", Lang: "go"},
		{Path: "main.go", Lang: "go"},
		{Path: "cli/internal/wiki/a.go", Lang: "go"},
		{Path: "cli/internal/wiki/b.go", Lang: "go"},
		{Path: "cli/internal/wiki/c.go", Lang: "go"},
	}}
	facts := &RepoFacts{RepoName: "demo", Graph: g, Subsystems: DiscoverSubsystems(g, "")}
	assert.Contains(t, subsystemIDs(facts.Subsystems), ".", "fixture must produce a root subsystem")

	for _, sp := range DefaultOutline(facts) {
		assert.NotEqual(t, ".", sp.Dir, "page %q must not be the root subsystem", sp.Slug)
		assert.NotEqual(t, "root", sp.Slug, "no root page slug")
	}
}

func TestDefaultOutlineTitlesAreNeverFolderNamesAndUnique(t *testing.T) {
	g := graph.WikiGraphData{Files: []graph.WikiFileRow{
		{Path: "README.md", Lang: "markdown"},
		{Path: "cli/internal/wiki/a.go", Lang: "go"},
		{Path: "cli/internal/wiki/b.go", Lang: "go"},
		{Path: "cli/internal/wiki/c.go", Lang: "go"},
		{Path: "cli/internal/types/t.go", Lang: "go"},
		{Path: "cli/internal/types/u.go", Lang: "go"},
		{Path: "cli/internal/types/v.go", Lang: "go"},
		{Path: "gui/frontend/src/lib/api/x.ts", Lang: "ts"},
		{Path: "gui/frontend/src/lib/api/y.ts", Lang: "ts"},
		{Path: "gui/frontend/src/lib/api/z.ts", Lang: "ts"},
		{Path: "gui/frontend/src/stores/x.ts", Lang: "ts"},
		{Path: "gui/frontend/src/stores/y.ts", Lang: "ts"},
		{Path: "gui/frontend/src/stores/z.ts", Lang: "ts"},
		{Path: "gui/frontend/src/features/overview/x.tsx", Lang: "tsx"},
		{Path: "gui/frontend/src/features/overview/y.tsx", Lang: "tsx"},
		{Path: "gui/frontend/src/features/overview/z.tsx", Lang: "tsx"},
	}}
	facts := &RepoFacts{RepoName: "demo", RepoSummary: "Demo", Graph: g, Subsystems: DiscoverSubsystems(g, "")}

	specs := DefaultOutline(facts)
	require.NotEmpty(t, specs)
	assert.Equal(t, "index", specs[0].Slug)
	assert.Equal(t, "Overview", specs[0].Title)

	seen := map[string]bool{}
	byslug := map[string]PageSpec{}
	for _, sp := range specs {
		key := strings.ToLower(sp.Title)
		assert.False(t, seen[key], "title %q repeated", sp.Title)
		seen[key] = true
		byslug[sp.Slug] = sp
		for _, bad := range []string{
			"internal", "lib", "types", "stores", "src", "pkg", "utils", "components", "common", "shared",
		} {
			assert.NotEqual(t, bad, key, "page %q is titled by a folder name", sp.Slug)
		}
	}

	assert.Equal(t, "Wiki", byslug["cli/internal-wiki"].Title)
	assert.Equal(t, "cli", byslug["cli/internal-wiki"].ParentSlug)
	assert.Equal(t, "API", byslug["gui/frontend-src-lib-api"].Title)
	assert.Equal(t, "Stores (GUI)", byslug["gui/frontend-src-stores"].Title,
		"a generic folder name is qualified with its section")
	assert.Equal(t, "Overview (GUI)", byslug["gui/frontend-src-features-overview"].Title,
		"a subsystem may not reuse the index title")
	_, hasTypes := byslug["cli/internal-types"]
	assert.False(t, hasTypes, "a container folder gets no page of its own")
}

func TestSubsystemPageH1UsesDedupedOutlineTitle(t *testing.T) {
	facts := &RepoFacts{RepoName: "demo", Subsystems: []Subsystem{
		{Dir: "gui/frontend/src/stores", Title: "Stores", Files: []string{"gui/frontend/src/stores/a.ts"}},
	}}
	var spec PageSpec
	for _, sp := range DefaultOutline(facts) {
		if sp.Dir == "gui/frontend/src/stores" {
			spec = sp
		}
	}
	require.Equal(t, "Stores (GUI)", spec.Title)
	body := RenderDeterministicPage(facts, spec, Provenance{})
	assert.True(t, strings.HasPrefix(body, "# Stores (GUI)\n"),
		"page H1 must match the outline title, got %q", body[:min(len(body), 40)])
}

func TestSectionPageListsFoldedSubsystemSymbolsWithoutDanglingLinks(t *testing.T) {
	var many []SymbolRef
	for i := 0; i < 16; i++ {
		many = append(many, SymbolRef{Name: fmt.Sprintf("S%d", i), Path: "cli/internal/types/t.go", Line: i + 1})
	}
	facts := &RepoFacts{RepoName: "demo", Subsystems: []Subsystem{
		{Dir: "cli/internal/wiki", Title: "Wiki", Score: 2, Files: []string{"cli/internal/wiki/a.go"},
			KeySymbols: []SymbolRef{{Name: "Build", Path: "cli/internal/wiki/build.go", Line: 12}}},
		{Dir: "cli/internal/types", Title: "Types", Score: 1, Files: []string{"cli/internal/types/t.go"}, KeySymbols: many},
	}}
	var section PageSpec
	for _, sp := range DefaultOutline(facts) {
		if sp.Kind == "section" && sp.Slug == "cli" {
			section = sp
		}
	}
	require.Equal(t, "cli", section.Slug)
	body := RenderDeterministicPage(facts, section, Provenance{})

	assert.Contains(t, body, "[cli/internal/types/t.go:1](cli/internal/types/t.go#L1)")
	assert.Contains(t, body, "`S14`")
	assert.NotContains(t, body, "`S15`", "folded symbols are capped at 15")
	assert.NotContains(t, body, "internal-types", "a folded subsystem has no page to link to")
	assert.NotContains(t, body, "](cli/internal-types", "no link to a folded subsystem")
}

func TestDefaultOutlineNeverMakesContainerFolderSection(t *testing.T) {
	facts := &RepoFacts{RepoName: "demo", Subsystems: []Subsystem{
		{Dir: "src", Title: "Src", Score: 1, Files: []string{"src/a.go"}},
		{Dir: "internal/types", Title: "Types", Score: 1, Files: []string{"internal/types/t.go"}},
		{Dir: "cli/internal/wiki", Title: "Wiki", Score: 1, Files: []string{"cli/internal/wiki/a.go"}},
	}}
	for _, sp := range DefaultOutline(facts) {
		if sp.Kind != "section" {
			continue
		}
		assert.NotContains(t, []string{"src", "internal", "types", "lib", "pkg"}, strings.ToLower(sp.Title),
			"section %q is a container folder", sp.Slug)
		assert.NotContains(t, sp.Slug, "internal-types")
	}
	var slugs []string
	for _, sp := range DefaultOutline(facts) {
		slugs = append(slugs, sp.Slug)
	}
	assert.NotContains(t, slugs, "src")
	assert.Contains(t, slugs, "cli")
}

// outlineFixture is a repo whose subsystems include a container folder that is folded, a lone self-named
// section, and neighbour links that point at the folded folder.
func outlineFixture() *RepoFacts {
	return &RepoFacts{RepoName: "demo", RepoSummary: "Demo", Subsystems: []Subsystem{
		{Dir: "cli/internal/wiki", Title: "Wiki", Score: 2, Files: []string{"cli/internal/wiki/a.go"},
			DependsOn: []string{"cli/internal/types"}},
		{Dir: "cli/internal/types", Title: "Types", Score: 1, Files: []string{"cli/internal/types/t.go"},
			UsedBy:     []string{"cli/internal/wiki"},
			KeySymbols: []SymbolRef{{Name: "Session", Path: "cli/internal/types/t.go", Line: 7}}},
		{Dir: "gui/frontend/src/stores", Title: "Stores", Score: 1, Files: []string{"gui/frontend/src/stores/a.ts"},
			DependsOn: []string{"cli/internal/wiki", "cli/internal/types"}},
		{Dir: "pkg/auth", Title: "Auth", Score: 1, Files: []string{"pkg/auth/s.go"}},
	}}
}

func TestRenderedLinksResolveToOutlinePages(t *testing.T) {
	linkPattern := regexp.MustCompile(`\]\(([^)\s]+\.md)\)`)
	for _, facts := range []*RepoFacts{outlineFixture(), threeLevelFixture()} {
		specs := DefaultOutline(facts)
		pages := map[string]bool{}
		for _, sp := range specs {
			pages[sp.RelPath] = true
		}
		for _, sp := range specs {
			body := RenderDeterministicPage(facts, sp, Provenance{})
			for _, m := range linkPattern.FindAllStringSubmatch(body, -1) {
				target := path.Clean(path.Join(path.Dir(sp.RelPath), m[1]))
				assert.True(t, pages[target], "page %q links to %q, which is not an outline page", sp.RelPath, m[1])
			}
			assert.NotContains(t, body, "internal-types", "page %q names a folded subsystem's slug", sp.RelPath)
		}
	}
}

func TestSubsystemMermaidLabelUsesOutlineTitle(t *testing.T) {
	facts := outlineFixture()
	var spec PageSpec
	for _, sp := range DefaultOutline(facts) {
		if sp.Dir == "gui/frontend/src/stores" {
			spec = sp
		}
	}
	require.Equal(t, "Stores (GUI)", spec.Title)
	body := RenderDeterministicPage(facts, spec, Provenance{})
	require.Contains(t, body, "```mermaid")
	assert.Contains(t, body, `c["Stores (GUI)"]`)
}

// threeLevelFixture is a repo whose gui section has more than eight subsystems, so its members are grouped
// into category pages (gui/features, gui/components). It also carries non-product folders that must not
// become subsystems.
func threeLevelFixture() *RepoFacts {
	var rows []graph.WikiFileRow
	add := func(dir, lang string, names ...string) {
		for _, n := range names {
			rows = append(rows, graph.WikiFileRow{Path: dir + "/" + n, Lang: lang})
		}
	}
	for _, f := range []string{"a", "b", "c", "d", "e"} {
		add("gui/frontend/src/features/"+f, "tsx", "x.tsx", "y.tsx", "z.tsx")
	}
	for _, c := range []string{"x", "y"} {
		add("gui/frontend/src/components/"+c, "tsx", "p.tsx", "q.tsx", "r.tsx")
	}
	add("gui/frontend/src/stores", "ts", "p.ts", "q.ts", "r.ts")
	add("gui/frontend/src/lib/api", "ts", "p.ts", "q.ts", "r.ts")
	add("gui/frontend/src/features/testdata/sample", "tsx", "p.tsx", "q.tsx", "r.tsx")
	add("gui/frontend/testdata/fixture", "ts", "p.ts", "q.ts", "r.ts")
	add("cli/internal/wiki", "go", "a.go", "b.go", "c.go")
	g := graph.WikiGraphData{Files: rows}
	return &RepoFacts{RepoName: "demo", RepoSummary: "Demo", Graph: g, Subsystems: DiscoverSubsystems(g, "")}
}

func TestDefaultOutlineGroupsLargeSectionsIntoCategories(t *testing.T) {
	facts := threeLevelFixture()
	specs := DefaultOutline(facts)
	bySlug := map[string]PageSpec{}
	for _, sp := range specs {
		bySlug[sp.Slug] = sp
		assert.NotContains(t, sp.Slug, "testdata", "no testdata page")
		assert.NotContains(t, sp.Dir, "testdata", "no testdata subsystem")
		assert.LessOrEqual(t, strings.Count(sp.Slug, "/")+1, 3, "slug %q has too many segments", sp.Slug)
	}

	features, ok := bySlug["gui/features"]
	require.True(t, ok, "missing gui/features category")
	assert.Equal(t, "section", features.Kind)
	assert.Equal(t, "Features", features.Title)
	assert.Equal(t, "gui", features.ParentSlug)

	child, ok := bySlug["gui/features/a"]
	require.True(t, ok, "missing gui/features/a subsystem")
	assert.Equal(t, "subsystem", child.Kind)
	assert.Equal(t, "gui/features", child.ParentSlug)
	assert.Equal(t, "gui/frontend/src/features/a", child.Dir)

	components, ok := bySlug["gui/components"]
	require.True(t, ok, "missing gui/components category")
	assert.Equal(t, "UI Components", components.Title)
	assert.Equal(t, "gui/components", bySlug["gui/components/x"].ParentSlug)

	// A category with one member is not created: that member hangs directly under the section.
	assert.Equal(t, "gui", bySlug["gui/frontend-src-lib-api"].ParentSlug)
	_, hasLibCategory := bySlug["gui/libraries"]
	assert.False(t, hasLibCategory, "a single-member category must not exist")
}

func TestDefaultOutlineCategoryAndSectionBodiesLinkChildren(t *testing.T) {
	facts := threeLevelFixture()
	bySlug := map[string]PageSpec{}
	for _, sp := range DefaultOutline(facts) {
		bySlug[sp.Slug] = sp
	}

	top := RenderDeterministicPage(facts, bySlug["gui"], Provenance{})
	assert.Contains(t, top, "](gui/features.md)", "the section page lists its category")

	category := RenderDeterministicPage(facts, bySlug["gui/features"], Provenance{})
	assert.Contains(t, category, "](features/a.md)", "the category page lists its children")
	assert.NotContains(t, category, "testdata")

	child := RenderDeterministicPage(facts, bySlug["gui/features/a"], Provenance{})
	assert.Contains(t, child, "[Features](../features.md)", "a categorised subsystem is part of its category")
}

func TestDefaultOutlineSlugsRespectThreeSegmentCapForDeepSections(t *testing.T) {
	facts := &RepoFacts{RepoName: "demo", Subsystems: []Subsystem{
		{Dir: "internal/types/x/y", Title: "Y", Score: 2, Files: []string{"internal/types/x/y/a.go"}},
		{Dir: "internal/types/x/z", Title: "Z", Score: 1, Files: []string{"internal/types/x/z/a.go"}},
	}}
	specs := DefaultOutline(facts)
	require.NotEmpty(t, specs)
	for _, sp := range specs {
		assert.LessOrEqual(t, strings.Count(sp.Slug, "/")+1, 3, "slug %q exceeds three segments", sp.Slug)
	}
}

func TestDiscoverSubsystemsSkipsNonProductDirs(t *testing.T) {
	var rows []graph.WikiFileRow
	for _, d := range []string{
		"testdata", "fixtures", "__fixtures__", "examples", "example", "vendor",
		"node_modules", "bindings", "generated", "mocks", "__mocks__", "e2e",
	} {
		for _, f := range []string{"a.go", "b.go", "c.go"} {
			rows = append(rows, graph.WikiFileRow{Path: "cli/internal/graph/" + d + "/" + f, Lang: "go"})
			rows = append(rows, graph.WikiFileRow{Path: "gui/frontend/src/features/" + d + "/" + f, Lang: "ts"})
		}
	}
	rows = append(rows, graph.WikiFileRow{Path: "cli/internal/wiki/a.go", Lang: "go"},
		graph.WikiFileRow{Path: "cli/internal/wiki/b.go", Lang: "go"},
		graph.WikiFileRow{Path: "cli/internal/wiki/c.go", Lang: "go"})

	subs := DiscoverSubsystems(graph.WikiGraphData{Files: rows}, "")
	assert.Equal(t, []string{"cli/internal/wiki"}, subsystemIDs(subs))
	for _, s := range subs {
		for _, f := range s.Files {
			assert.NotContains(t, f, "testdata")
		}
	}
}

func TestHumanizeTitleSplitsGluedSuffixes(t *testing.T) {
	assert.Equal(t, "Issue Store", humanizeTitle("issuestore"))
	assert.Equal(t, "Restore", humanizeTitle("restore"), "a prefix under three letters is not split")
	assert.Equal(t, "Canvas API", humanizeTitle("canvasapi"), "the acronym map still wins")
	assert.Equal(t, "Wiki", humanizeTitle("wiki"))
}

func TestSectionTitlesForWellKnownTopDirs(t *testing.T) {
	assert.Equal(t, "Desktop App (GUI)", sectionTitleOf("gui"))
	assert.Equal(t, "CLI & Core", sectionTitleOf("cli"))
	assert.Equal(t, "Web App", sectionTitleOf("web"))
	assert.Equal(t, "Server", sectionTitleOf("server"))
	assert.Equal(t, "Documentation", sectionTitleOf("docs"))
	assert.Equal(t, "Tools", sectionTitleOf("tools"), "other top dirs are humanized")
}

func TestDiscoverSubsystemsTitlesCmdEntryPoints(t *testing.T) {
	g := graph.WikiGraphData{Files: []graph.WikiFileRow{
		{Path: "cli/cmd/fabrik/a.go", Lang: "go"},
		{Path: "cli/cmd/fabrik/b.go", Lang: "go"},
		{Path: "cli/cmd/fabrik/c.go", Lang: "go"},
	}}
	subs := DiscoverSubsystems(g, "")
	require.Len(t, subs, 1)
	assert.Equal(t, "Fabrik CLI Entry", subs[0].Title)
}

func TestNeighbourLinksUseOutlineTitles(t *testing.T) {
	facts := &RepoFacts{RepoName: "demo", Subsystems: []Subsystem{
		{Dir: "cli/internal/wiki", Title: "Wiki", Score: 2, Files: []string{"cli/internal/wiki/a.go"},
			DependsOn: []string{"gui/frontend/src/stores"}},
		{Dir: "gui/frontend/src/stores", Title: "Stores", Score: 1, Files: []string{"gui/frontend/src/stores/a.ts"},
			UsedBy: []string{"cli/internal/wiki"}},
	}}
	var wiki PageSpec
	for _, sp := range DefaultOutline(facts) {
		if sp.Dir == "cli/internal/wiki" {
			wiki = sp
		}
	}
	require.NotEmpty(t, wiki.Slug)
	body := RenderDeterministicPage(facts, wiki, Provenance{})
	assert.Contains(t, body, "**Depends on:** [Stores (GUI)](", "neighbour labels use outline titles")
	assert.NotContains(t, body, "[Stores](")
}

func TestLoneSectionPageHasNoSelfPartOfLink(t *testing.T) {
	facts := &RepoFacts{RepoName: "demo", Subsystems: []Subsystem{
		{Dir: "pkg/auth", Title: "Auth", Score: 1, Files: []string{"pkg/auth/s.go"}},
	}}
	var spec PageSpec
	for _, sp := range DefaultOutline(facts) {
		if sp.Dir == "pkg/auth" {
			spec = sp
		}
	}
	require.NotEmpty(t, spec.Slug)
	body := RenderDeterministicPage(facts, spec, Provenance{})
	assert.NotContains(t, body, "("+spec.RelPath+")", "a page must not link to itself")
	assert.NotContains(t, body, "[Auth]("+path.Base(spec.RelPath)+")")
}

func TestSiteRelRootDepthFollowsSlugSegments(t *testing.T) {
	assert.Equal(t, "", siteRelRoot("index"))
	assert.Equal(t, "../", siteRelRoot("cli/internal-wiki"))
	assert.Equal(t, "../../", siteRelRoot("gui/features/graph"), "a three-segment page sits two folders deep")
}

func TestHumanizeTitleSuffixRuleNeedsFourLetterPrefix(t *testing.T) {
	assert.Equal(t, "Issue Store", humanizeTitle("issuestore"))
	assert.Equal(t, "Data Store", humanizeTitle("datastore"))
	assert.Equal(t, "Keystore", humanizeTitle("keystore"), "a three-letter prefix is not split")
	assert.Equal(t, "Preserver", humanizeTitle("preserver"), "an exception word is never split")
	assert.Equal(t, "Restore", humanizeTitle("restore"))
	assert.Equal(t, "Monster", humanizeTitle("monster"))
	assert.Equal(t, "Ingest", humanizeTitle("ingest"))
}

func TestBuildAndDistFoldersAreOutputOnlyAtOutputPositions(t *testing.T) {
	for _, p := range []string{"build/out.js", "dist/app.js", "gui/dist/app.js", "gui/frontend/dist/app.js"} {
		assert.True(t, isBuildOutputPath(p), "%s is an output folder", p)
		assert.True(t, IsGeneratedPath(p), "%s is generated", p)
		assert.True(t, isNonProductPath(p), "%s is non-product", p)
	}
	// build is output only at the repo root; a build folder under a top-level dir is source.
	for _, p := range []string{
		"cli/build/x.go", "scripts/build/x.go", "gui/frontend/build/app.js", "cli/internal/build/x.go",
		"cli/cmd/dist/main.go", "gui/frontend/src/features/build/x.ts",
	} {
		assert.False(t, isBuildOutputPath(p), "%s is product code", p)
		assert.False(t, IsGeneratedPath(p), "%s is not generated", p)
		assert.False(t, isNonProductPath(p), "%s is product code", p)
	}

	subs := DiscoverSubsystems(graph.WikiGraphData{Files: []graph.WikiFileRow{
		{Path: "cli/internal/build/a.go", Lang: "go"},
		{Path: "cli/internal/build/b.go", Lang: "go"},
		{Path: "cli/internal/build/c.go", Lang: "go"},
	}}, "")
	assert.Equal(t, []string{"cli/internal/build"}, subsystemIDs(subs), "a deeper build package is a subsystem")
}

func TestNonProductPathsStayOutOfEveryPage(t *testing.T) {
	g := graph.WikiGraphData{
		Files: []graph.WikiFileRow{
			{Path: "cli/internal/graph/x.go", Lang: "go"},
			{Path: "cli/internal/graph/y.go", Lang: "go"},
			{Path: "cli/internal/graph/z.go", Lang: "go"},
			{Path: "cli/internal/graph/testdata/polyglot/store.py", Lang: "py"},
		},
		Symbols: []graph.Node{
			{ID: "prod", Kind: "function", Name: "Prod", Path: "cli/internal/graph/x.go", Line: 3, Lang: "go", Pagerank: 0.5},
			{ID: "fix", Kind: "function", Name: "FixtureOnlyStore", Path: "cli/internal/graph/testdata/polyglot/store.py",
				Line: 9, Lang: "py", Pagerank: 0.9},
		},
		Edges:  []graph.Edge{{Src: "prod", Dst: "fix", Kind: "calls"}},
		Routes: []graph.RouteRow{{Method: "GET", Pattern: "/fixture", Handler: "fix", Framework: "test"}},
		Processes: []graph.WikiProcessRow{{ID: "p1", Kind: "cli", Entry: "fix", Label: "fixture flow",
			Steps: []string{"fix", "prod"}}},
	}
	filterNonProductGraph(&g)
	symByID := map[string]graph.Node{}
	for _, s := range g.Symbols {
		symByID[s.ID] = s
	}
	root := t.TempDir()
	facts := &RepoFacts{RepoRoot: root, RepoName: "demo", Graph: g, SymbolByID: symByID,
		Subsystems:   DiscoverSubsystems(g, ""),
		Capabilities: discoverCapabilities(root, g, symByID)}

	for _, sp := range DefaultOutline(facts) {
		for _, f := range sp.SourceFiles {
			assert.NotContains(t, f, "testdata", "page %q lists a non-product source file", sp.Slug)
		}
		body := RenderDeterministicPage(facts, sp, Provenance{})
		assert.NotContains(t, body, "testdata", "page %q names a non-product path", sp.Slug)
		assert.NotContains(t, body, "FixtureOnlyStore", "page %q shows a non-product symbol", sp.Slug)
		assert.NotContains(t, body, "/fixture", "page %q shows a non-product route", sp.Slug)
	}
	for _, c := range facts.Capabilities {
		assert.NotContains(t, c.SourceRef, "testdata", "capability %q points at non-product code", c.Name)
	}
}

func TestBuildKeepsNonProductFoldersOutOfWikiOutput(t *testing.T) {
	repo := setupTestRepo(t)
	fixtureDir := filepath.Join(repo, "cli", "internal", "graph", "testdata", "polyglot")
	require.NoError(t, os.MkdirAll(fixtureDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(fixtureDir, "store.go"),
		[]byte("package polyglot\n\n// FixtureOnlyStore is sample code.\n"+
			"func FixtureOnlyStore() string { return \"fixture\" }\n"),
		0o644))

	outDir := t.TempDir()
	_, err := Build(context.Background(), nil,
		BuildOpts{RepoPath: repo, OutDir: outDir, Mode: "deterministic", Fresh: true}, nil)
	require.NoError(t, err)

	checked := 0
	require.NoError(t, filepath.WalkDir(outDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		switch filepath.Ext(p) {
		case ".md", ".txt", ".json":
		default:
			return nil
		}
		raw, rerr := os.ReadFile(p)
		require.NoError(t, rerr)
		checked++
		assert.NotContains(t, string(raw), "testdata", "%s names a non-product folder", p)
		assert.NotContains(t, string(raw), "FixtureOnlyStore", "%s shows a non-product symbol", p)
		return nil
	}))
	assert.Greater(t, checked, 0, "the build must write text output to check")
}

func TestCategoryRowShowsRealCommonDir(t *testing.T) {
	facts := threeLevelFixture()
	var top PageSpec
	for _, sp := range DefaultOutline(facts) {
		if sp.Slug == "gui" {
			top = sp
		}
	}
	body := RenderDeterministicPage(facts, top, Provenance{})
	assert.Contains(t, body, "| [Features](gui/features.md) | `gui/frontend/src/features` | 5 subsystems |")
	assert.NotContains(t, body, "`gui/features/`")
}

func TestRenderingBuildsTheOutlineOncePerFacts(t *testing.T) {
	facts := threeLevelFixture()
	specs := facts.outlineSpecs()
	var wg sync.WaitGroup
	for _, sp := range specs {
		wg.Add(1)
		go func(sp PageSpec) {
			defer wg.Done()
			RenderDeterministicPage(facts, sp, Provenance{})
		}(sp)
	}
	wg.Wait()
	assert.Equal(t, int32(1), facts.outlinePlans.Load(), "concurrent renders must share one outline plan")
}
