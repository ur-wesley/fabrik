package wiki

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

func normalizeRepoPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	p = strings.TrimPrefix(p, "./")
	return p
}

func isTSLikePath(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts":
		return true
	}
	return false
}

func isTestPath(p string) bool {
	lower := strings.ToLower(p)
	for _, suf := range []string{
		"_test.go", ".test.ts", ".test.tsx", ".test.js", ".test.jsx",
		".spec.ts", ".spec.tsx", ".spec.js", ".spec.jsx",
	} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	return false
}

// langOf returns a coarse language key used for subsystem Lang and export rules.
func langOf(p string) string {
	ext := strings.ToLower(path.Ext(p))
	switch {
	case ext == ".go":
		return "go"
	case strings.HasPrefix(ext, ".ts") || strings.HasPrefix(ext, ".mts") || strings.HasPrefix(ext, ".cts"):
		return "ts"
	case isTSLikePath(p):
		return "js"
	case ext == "":
		return "other"
	default:
		return strings.TrimPrefix(ext, ".")
	}
}

// dominantKey returns the key with the highest count (ties: lexicographically first).
func dominantKey(counts map[string]int) string {
	best, bestN := "", 0
	for k, n := range counts {
		if n > bestN || (n == bestN && k < best) {
			best, bestN = k, n
		}
	}
	return best
}

// titleAcronyms maps lowercase path words to their display form. Read-only after init.
//
//nolint:gochecknoglobals // read-only display table, intentionally package-level.
var titleAcronyms = map[string]string{
	"canvasapi":   "Canvas API",
	"canvasacp":   "Canvas ACP",
	"canvasstore": "Canvas Store",
	"mcpserver":   "MCP Server",
	"api":         "API",
	"cli":         "CLI",
	"gui":         "GUI",
	"ui":          "UI",
	"mcp":         "MCP",
	"acp":         "ACP",
	"db":          "DB",
	"sql":         "SQL",
	"http":        "HTTP",
	"json":        "JSON",
	"llm":         "LLM",
	"ai":          "AI",
	"url":         "URL",
	"io":          "IO",
	"id":          "ID",
}

// gluedSuffixes are words that often end a compound folder name (`issuestore`).
// A glued word is split only when the part before the suffix has at least four
// letters, so `keystore` and `restore` stay one word. Read-only after init.
//
//nolint:gochecknoglobals // read-only suffix table, intentionally package-level.
var gluedSuffixes = []string{"manager", "service", "engine", "server", "client", "stream", "store", "acp", "api"}

const minGluedPrefixLen = 4

// gluedExceptions are whole words that end in a suffix but are not compounds
// (`preserver`, `observer`). Read-only after init.
//
//nolint:gochecknoglobals // read-only exception table, intentionally package-level.
var gluedExceptions = map[string]bool{"preserver": true, "observer": true, "reserver": true, "restore": true}

// humanizeTitle turns a path segment into a display title: `canvasapi` -> `Canvas API`, `issue-store` -> `Issue Store`,
// `issuestore` -> `Issue Store`.
func humanizeTitle(seg string) string {
	if seg == "." || seg == "" {
		return "Root"
	}
	if t, ok := titleAcronyms[strings.ToLower(seg)]; ok {
		return t
	}
	words := strings.FieldsFunc(seg, func(r rune) bool { return r == '-' || r == '_' || r == '.' || r == ' ' })
	var out []string
	for _, w := range words {
		if head, tail, ok := splitGluedSuffix(w); ok {
			out = append(out, humanizeWord(head), humanizeWord(tail))
			continue
		}
		out = append(out, humanizeWord(w))
	}
	return strings.Join(out, " ")
}

// humanizeWord titles one word: an acronym from the map, otherwise its first letter upper-cased.
func humanizeWord(w string) string {
	if t, ok := titleAcronyms[strings.ToLower(w)]; ok {
		return t
	}
	r := []rune(w)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// splitGluedSuffix splits a lowercase letters-only word such as `issuestore` into `issue` and `store`.
func splitGluedSuffix(w string) (string, string, bool) {
	lower := strings.ToLower(w)
	for _, r := range lower {
		if r < 'a' || r > 'z' {
			return "", "", false
		}
	}
	if _, ok := titleAcronyms[lower]; ok || gluedExceptions[lower] {
		return "", "", false
	}
	for _, suf := range gluedSuffixes {
		if strings.HasSuffix(lower, suf) && len(lower)-len(suf) >= minGluedPrefixLen {
			return lower[:len(lower)-len(suf)], suf, true
		}
	}
	return "", "", false
}

// sectionGroup is one top-level directory and the subsystems inside it, heaviest first.
type sectionGroup struct {
	Top   string
	Slug  string
	Title string
	Subs  []Subsystem
	Score float64
	Files int
}

// sectionGroups buckets subsystems by top-level dir; groups and members are ordered by Score desc.
func sectionGroups(subs []Subsystem) []sectionGroup {
	byTop := map[string]*sectionGroup{}
	var order []string
	for _, s := range subs {
		if isRootSubsystem(s.Dir) {
			continue
		}
		top := sectionKeyOf(s.Dir)
		if top == "." {
			continue
		}
		g, ok := byTop[top]
		if !ok {
			g = &sectionGroup{Top: top, Slug: sectionSlug(top), Title: sectionTitleOf(top)}
			byTop[top] = g
			order = append(order, top)
		}
		g.Subs = append(g.Subs, s)
		g.Score += s.Score
		g.Files += len(s.Files)
	}
	out := make([]sectionGroup, 0, len(order))
	for _, top := range order {
		g := byTop[top]
		sort.SliceStable(g.Subs, func(i, j int) bool { return g.Subs[i].Score > g.Subs[j].Score })
		out = append(out, *g)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Top < out[j].Top
	})
	return out
}

// isRootSubsystem reports whether dir is the repository root. Root files belong to the overview and
// getting-started pages, so the root gets no subsystem, section, or dependency page.
func isRootSubsystem(dir string) bool {
	return dir == "" || dir == "."
}

// reservedPageSlugs are fixed outline slugs that section slugs must not shadow. Read-only after init.
//
//nolint:gochecknoglobals // read-only slug table, intentionally package-level.
var reservedPageSlugs = map[string]bool{
	"index": true, "getting-started": true, "architecture": true, "development": true,
}

// sectionSlug is at most two segments, so a subsystem slug under it stays within the three-segment cap.
// Segments past the first are folded into the second with '-'.
func sectionSlug(top string) string {
	var segs []string
	for _, part := range strings.Split(top, "/") {
		if s := slugify(part); s != "" {
			segs = append(segs, s)
		}
	}
	if len(segs) > 2 {
		segs = []string{segs[0], strings.Join(segs[1:], "-")}
	}
	s := strings.Join(segs, "/")
	if s == "" {
		return "root"
	}
	if reservedPageSlugs[s] {
		return "section-" + s
	}
	return s
}

// subsystemSlug is `<section>/<subsystem-dir-relative-to-section>` with '/' folded into '-'.
func subsystemSlug(top, dir string) string {
	rel := dir
	if top != "." {
		rel = strings.TrimPrefix(dir, top)
		rel = strings.TrimPrefix(rel, "/")
	} else if rel == "." {
		rel = ""
	}
	sub := slugify(rel)
	if sub == "" {
		sub = "root"
	}
	return sectionSlug(top) + "/" + sub
}

// subsystemDocComment returns the Go package doc for dir, or the first README paragraph in it.
func subsystemDocComment(repoRoot, dir string) string {
	abs := filepath.Join(repoRoot, filepath.FromSlash(dir))
	if doc := goPackageDoc(abs); doc != "" {
		return doc
	}
	//nolint:gosec // G304: fixed README.md joined to the subsystem dir.
	raw, err := os.ReadFile(filepath.Join(abs, "README.md"))
	if err != nil {
		return ""
	}
	return readmeParagraph(string(raw))
}

// subsystemSummary is the one-line page summary: the doc comment, or a file/symbol count.
func subsystemSummary(s Subsystem) string {
	if s.DocComment != "" {
		return s.DocComment
	}
	return fmt.Sprintf("%d files, %d key symbols", len(s.Files), len(s.KeySymbols))
}

// containerSegments are folder names that only group code. They never become
// a page title or a page of their own. Read-only after init.
//
//nolint:gochecknoglobals // read-only segment table, intentionally package-level.
var containerSegments = map[string]bool{
	"internal": true, "lib": true, "src": true, "pkg": true, "types": true, "utils": true,
	"components": true, "common": true, "shared": true, "app": true,
}

// genericSegments are folder names too bare to title a page alone; such a page is qualified with its section,
// as in "Stores (GUI)". Read-only after init.
//
//nolint:gochecknoglobals // read-only segment table, intentionally package-level.
var genericSegments = map[string]bool{"stores": true, "hooks": true, "helpers": true, "models": true, "config": true}

func isContainerSegment(seg string) bool {
	return containerSegments[strings.ToLower(seg)]
}

// sectionKeyOf returns the section directory for dir: its first segment that is not a container folder, so
// `cli/internal/wiki` belongs to `cli` and `internal/wiki` to `internal/wiki`.
func sectionKeyOf(dir string) string {
	if dir == "" || dir == "." {
		return "."
	}
	parts := strings.Split(dir, "/")
	for i, p := range parts {
		if !isContainerSegment(p) {
			return strings.Join(parts[:i+1], "/")
		}
	}
	// Every segment is a container (a root `src/`, or `internal/types`): it has no section of its own.
	return "."
}

// isFoldedSubsystem reports whether a subsystem gets no page of its own: its folder is the section's folder,
// or its name is a container folder. Its key symbols are listed on the section page instead.
func isFoldedSubsystem(s Subsystem, top string) bool {
	return s.Dir == top || isContainerSegment(path.Base(s.Dir))
}

// wellKnownSectionTitles names the sections of common top-level folders.
// Other sections are humanized. Read-only after init.
//
//nolint:gochecknoglobals // read-only title table, intentionally package-level.
var wellKnownSectionTitles = map[string]string{
	"gui": "Desktop App (GUI)", "cli": "CLI & Core", "web": "Web App", "server": "Server", "docs": "Documentation",
}

// sectionTitleOf is the display title of a section key: a well-known name, else its last segment, humanized.
func sectionTitleOf(key string) string {
	if t, ok := wellKnownSectionTitles[key]; ok {
		return t
	}
	return humanizeTitle(path.Base(key))
}

// subsystemTitleOf is the title of a subsystem dir. A `cmd/<name>` folder is an entry point: "Fabrik CLI Entry".
func subsystemTitleOf(dir string) string {
	if path.Base(path.Dir(dir)) == "cmd" {
		return humanizeTitle(path.Base(dir)) + " CLI Entry"
	}
	return humanizeTitle(path.Base(dir))
}

// subsystemPageTitle titles a subsystem page after its folder. A generic folder name is qualified with the
// short name of its section (top), so no page is titled by a bare folder name.
func subsystemPageTitle(s Subsystem, top string) string {
	title := s.Title
	if base := path.Base(s.Dir); genericSegments[strings.ToLower(base)] {
		title += " (" + humanizeTitle(path.Base(top)) + ")"
	}
	return title
}

// nonProductDirs are folders whose files are fixtures, vendored code or generated output, not product code.
// They count at any depth. build and dist are judged by position instead (see isBuildOutputPath). Read-only after init.
//
//nolint:gochecknoglobals // read-only directory table, intentionally package-level.
var nonProductDirs = map[string]bool{
	"testdata": true, "fixtures": true, "__fixtures__": true, "examples": true, "example": true,
	"vendor": true, "node_modules": true, "bindings": true,
	"generated": true, "mocks": true, "__mocks__": true, "e2e": true,
}

// outputAppRoots are app folders whose build or dist child is output, as in `gui/frontend/dist`. Read-only after init.
//
//nolint:gochecknoglobals // read-only directory table, intentionally package-level.
var outputAppRoots = map[string]bool{"frontend": true, "web": true, "client": true, "app": true, "ui": true}

// isBuildOutputPath reports whether a path sits under an output folder. `build` is output only at the repo root
// (`build/out.js`), since a build folder under a top-level dir (`scripts/build/x.go`) is source. `dist` is output
// at the repo root, directly under a top-level dir (`gui/dist`), or directly under an app root (`gui/frontend/dist`).
func isBuildOutputPath(p string) bool {
	dirs := strings.Split(strings.ToLower(strings.TrimSuffix(p, "/")), "/")
	dirs = dirs[:len(dirs)-1]
	for i, seg := range dirs {
		switch seg {
		case "build":
			if i == 0 {
				return true
			}
		case "dist":
			if i <= 1 || (i == 2 && outputAppRoots[dirs[1]]) {
				return true
			}
		}
	}
	return false
}

// isNonProductPath reports whether a file sits under a non-product folder. The wiki documents product code only,
// so such files are kept out of subsystems, ranked files, routes, processes and capabilities.
func isNonProductPath(p string) bool {
	parts := strings.Split(strings.ToLower(p), "/")
	for _, seg := range parts[:len(parts)-1] {
		if nonProductDirs[seg] {
			return true
		}
	}
	return isBuildOutputPath(p)
}

// commonDirOf is the deepest directory that contains every dir in dirs. It is "." when they share none.
func commonDirOf(dirs []string) string {
	if len(dirs) == 0 {
		return "."
	}
	common := strings.Split(dirs[0], "/")
	for _, d := range dirs[1:] {
		segs := strings.Split(d, "/")
		n := 0
		for n < len(common) && n < len(segs) && common[n] == segs[n] {
			n++
		}
		common = common[:n]
	}
	if len(common) == 0 {
		return "."
	}
	return strings.Join(common, "/")
}

// subsystemCategoryThreshold is the section size above which its subsystems are grouped into category pages.
const subsystemCategoryThreshold = 8

// roleCategoryTitles titles the category page for a role folder.
// Other role folders are humanized. Read-only after init.
//
//nolint:gochecknoglobals // read-only title table, intentionally package-level.
var roleCategoryTitles = map[string]string{
	"features": "Features", "components": "UI Components", "stores": "State Management",
	"lib": "Libraries", "libs": "Libraries", "internal": "Services", "pkg": "Services",
	"cmd": "Commands", "api": "API Layer",
}

// roleWrapperSegments wrap a role folder without naming one, as `frontend`
// and `src` do in `gui/frontend/src/features`. Read-only after init.
//
//nolint:gochecknoglobals // read-only segment table, intentionally package-level.
var roleWrapperSegments = map[string]bool{"frontend": true, "src": true, "app": true}

// categoryGroup is one category page of a large section: the subsystems that share a role folder.
type categoryGroup struct {
	Role  string
	Slug  string
	Title string
	Subs  []Subsystem
}

// roleSplit returns the role folder of dir below its section top and the path that follows it. The leaf folder
// is never a role, so `gui/frontend/src/stores` has none, while `gui/frontend/src/features/graph` has role `features`.
func roleSplit(dir, top string) (string, string) {
	if top == "." || !strings.HasPrefix(dir, top+"/") {
		return "", ""
	}
	segs := strings.Split(strings.TrimPrefix(dir, top+"/"), "/")
	for i := 0; i < len(segs)-1; i++ {
		seg := strings.ToLower(segs[i])
		if roleWrapperSegments[seg] {
			continue
		}
		return seg, strings.Join(segs[i+1:], "/")
	}
	return "", ""
}

// planCategories groups the page-bearing subsystems of a large section by role folder. A section that is not
// large, or whose slug already has two segments, gets no categories (its child slugs would exceed three
// segments). A role with a single member is not a category: that member hangs directly under the section.
// The result maps a subsystem dir to its category.
func planCategories(g sectionGroup) map[string]*categoryGroup {
	out := map[string]*categoryGroup{}
	if len(g.Subs) <= subsystemCategoryThreshold || g.Top == "." || strings.Contains(sectionSlug(g.Top), "/") {
		return out
	}
	byRole := map[string][]Subsystem{}
	var order []string
	for _, s := range g.Subs {
		if isFoldedSubsystem(s, g.Top) {
			continue
		}
		role, rest := roleSplit(s.Dir, g.Top)
		if role == "" || slugify(rest) == "" {
			continue
		}
		if _, seen := byRole[role]; !seen {
			order = append(order, role)
		}
		byRole[role] = append(byRole[role], s)
	}
	for _, role := range order {
		members := byRole[role]
		if len(members) < 2 {
			continue
		}
		title, ok := roleCategoryTitles[role]
		if !ok {
			title = humanizeTitle(role)
		}
		c := &categoryGroup{Role: role, Slug: sectionSlug(g.Top) + "/" + slugify(role), Title: title, Subs: members}
		for _, s := range members {
			out[s.Dir] = c
		}
	}
	return out
}

// sectionEntry is one child of a section page: a category, or a subsystem that hangs directly under the section.
type sectionEntry struct {
	Category *categoryGroup
	Sub      Subsystem
}

// sectionEntries lists a section's children in score order; a category appears once, at its first member.
func sectionEntries(g sectionGroup) []sectionEntry {
	cats := planCategories(g)
	seen := map[*categoryGroup]bool{}
	var out []sectionEntry
	for _, s := range g.Subs {
		c, ok := cats[s.Dir]
		if !ok {
			out = append(out, sectionEntry{Sub: s})
			continue
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, sectionEntry{Category: c})
		}
	}
	return out
}
