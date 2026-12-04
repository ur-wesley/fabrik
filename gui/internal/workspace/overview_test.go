package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

func mustWriteFile(t *testing.T, p, content string) {
	t.Helper()
	mustMkdir(t, filepath.Dir(p))
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProjectOverviewMetadata(t *testing.T) {
	ov := overviewAlphaFixture(t)

	if !ov.Exists {
		t.Fatal("expected Exists=true")
	}
	if !ov.IsFabrik || !ov.HasIssuesDB || !ov.HasGraphDB {
		t.Fatalf("expected fabrik metadata true, got %+v", ov)
	}
	if ov.FileCount != 6 {
		t.Fatalf("expected 6 non-ignored files, got %d", ov.FileCount)
	}
	if ov.SpecCount != 1 || ov.FlowCount != 1 || ov.DocCount != 1 {
		t.Fatalf("unexpected artifact counts: specs=%d flows=%d docs=%d", ov.SpecCount, ov.FlowCount, ov.DocCount)
	}
	if ov.ReadmePath != "README.md" || ov.ReadmeTitle != "Alpha Project" ||
		ov.ReadmeExcerpt != "Fast agentic workflow engine." {
		t.Fatalf("unexpected readme summary: path=%q title=%q excerpt=%q", ov.ReadmePath, ov.ReadmeTitle, ov.ReadmeExcerpt)
	}
}

func TestProjectOverviewExcerpt(t *testing.T) {
	longMd := "**Alpha** uses `go test` across packages and [architecture notes](docs/ARCHITECTURE.md)" +
		" with extra descriptive details that keep going well past the limit " +
		strings.Repeat("word ", 40) + "[unclosed link target](https://example.com/very/long/path)"
	_, truncated := parseReadmeExcerpt("# Alpha\n\n" + longMd)
	if !strings.HasPrefix(truncated, "**Alpha** uses `go test`") || !strings.HasSuffix(truncated, "...") {
		t.Fatalf("expected markdown preserved in excerpt, got %q", truncated)
	}
	if strings.Contains(truncated, "[unclosed link") {
		t.Fatalf("expected safe truncation before unclosed markdown link, got %q", truncated)
	}
}

func TestProjectOverviewConfig(t *testing.T) {
	ov := overviewAlphaFixture(t)

	if ov.Config.Agent != "pi" || len(ov.Config.Apps) != 2 || ov.Config.SkillsCount != 1 || ov.Config.SubagentCount != 2 {
		t.Fatalf("unexpected config summary: %+v", ov.Config)
	}
}

func TestProjectOverviewConfigTOMLOverridesYAML(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "gamma")
	mustWriteFile(t, filepath.Join(repo, "README.md"), "# Gamma\n")
	mustWriteFile(t, filepath.Join(repo, ".fabrik", "config.yaml"),
		"agent: pi\nskills:\n  - tdd\nsubagents:\n  - builder\n")
	mustWriteFile(t, filepath.Join(repo, ".fabrik", "config.toml"),
		"[project]\nagent = \"opencode\"\napps = [\"cursor\", \"opencode\"]\n")

	svc := NewService(clirunner.New())
	ov, err := svc.ProjectOverview(repo)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Config.Agent != "opencode" {
		t.Fatalf("expected TOML agent to win, got %+v", ov.Config)
	}
	if len(ov.Config.Apps) != 2 || ov.Config.Apps[0] != "cursor" {
		t.Fatalf("expected TOML apps, got %+v", ov.Config.Apps)
	}
	if ov.Config.SkillsCount != 1 || ov.Config.SubagentCount != 1 {
		t.Fatalf("expected YAML fallback counts, got %+v", ov.Config)
	}
}

func TestProjectOverviewSiblings(t *testing.T) {
	ov := overviewAlphaFixture(t)

	if ov.SiblingProjectCount != 2 {
		t.Fatalf("expected 2 sibling/fabrik repos (alpha + beta), got %d: %+v", ov.SiblingProjectCount, ov.SiblingRepos)
	}
}

func TestProjectOverviewLanguages(t *testing.T) {
	ov := overviewAlphaFixture(t)

	if len(ov.Languages) == 0 || ov.Languages[0].Language != "Go" || ov.Languages[0].Files != 2 {
		t.Fatalf("expected Go as top language with 2 files, got %+v", ov.Languages)
	}
	if len(ov.TopDirs) == 0 {
		t.Fatal("expected non-empty TopDirs")
	}
	if len(ov.RecentFiles) == 0 {
		t.Fatal("expected non-empty RecentFiles")
	}
}

func TestProjectOverviewTasks(t *testing.T) {
	ov := overviewAlphaFixture(t)

	if _, ok := findTask(ov.Tasks, "go", "go test"); !ok {
		t.Fatalf("expected go test task on ProjectOverview, got %+v", ov.Tasks)
	}
}

// overviewAlphaFixture builds the alpha/beta sibling fixture and returns its overview.
func overviewAlphaFixture(t *testing.T) *ProjectOverview {
	t.Helper()
	parent := t.TempDir()
	repo := filepath.Join(parent, "alpha")
	sibling := filepath.Join(parent, "beta")

	mustWriteFile(t, filepath.Join(repo, "README.md"), "# Alpha Project\n\nFast agentic workflow engine.\n")
	mustWriteFile(t, filepath.Join(repo, "go.mod"), "module example.com/alpha\n")
	mustWriteFile(t, filepath.Join(repo, "cmd", "main.go"), "package main\nfunc main() {}\n")
	mustWriteFile(t, filepath.Join(repo, "cmd", "helper.go"), "package main\nfunc helper() {}\n")
	mustWriteFile(t, filepath.Join(repo, "ui", "app.tsx"), "export function App() { return null }\n")
	mustWriteFile(t, filepath.Join(repo, "node_modules", "ignored.js"), "ignored\n")
	mustWriteFile(t, filepath.Join(repo, ".fabrik", "issues.db"), "sqlite")
	mustWriteFile(t, filepath.Join(repo, ".fabrik", "graph.db"), "sqlite")
	mustWriteFile(t, filepath.Join(repo, ".fabrik", "config.yaml"),
		"agent: pi\napps:\n  - cursor\n  - opencode\nskills:\n  - tdd\nsubagents:\n  - builder\n  - tester\n")
	mustWriteFile(t, filepath.Join(repo, ".fabrik", "specs", "landing.md"), "# Landing\n")
	mustWriteFile(t, filepath.Join(repo, ".fabrik", "flows", "ci.yaml"), "name: ci\n")
	mustWriteFile(t, filepath.Join(repo, "docs", "ARCHITECTURE.md"), "# Arch\n")

	mustMkdir(t, filepath.Join(sibling, ".fabrik"))
	mustMkdir(t, filepath.Join(parent, "plain-dir"))

	svc := NewService(clirunner.New())
	ov, err := svc.ProjectOverview(repo)
	if err != nil {
		t.Fatal(err)
	}
	return ov
}

func TestProjectOverviewHandlesMissingRepo(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	svc := NewService(clirunner.New())
	ov, err := svc.ProjectOverview(missing)
	if err != nil {
		t.Fatal(err)
	}
	if ov.Exists {
		t.Fatalf("expected Exists=false for %q", missing)
	}
	if ov.RepoPath != repopath.CleanAbs(missing) {
		t.Fatalf("expected cleaned path %q, got %q", repopath.CleanAbs(missing), ov.RepoPath)
	}
}

func TestListRepoDirSortsDirsFirstAndBlocksTraversal(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, ".git"))
	mustMkdir(t, filepath.Join(root, "cmd"))
	mustMkdir(t, filepath.Join(root, "docs"))
	mustWriteFile(t, filepath.Join(root, "README.md"), "# Hi\n")
	mustWriteFile(t, filepath.Join(root, "cmd", "main.go"), "package main\n")

	svc := NewService(clirunner.New())

	listing, err := svc.ListRepoDir(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if listing.RelDir != "" {
		t.Fatalf("expected empty RelDir, got %q", listing.RelDir)
	}
	if len(listing.Entries) != 3 {
		t.Fatalf("expected 3 visible entries, got %d: %+v", len(listing.Entries), listing.Entries)
	}
	if !listing.Entries[0].IsDir || listing.Entries[0].Name != "cmd" {
		t.Fatalf("expected cmd dir first, got %+v", listing.Entries[0])
	}
	if !listing.Entries[1].IsDir || listing.Entries[1].Name != "docs" {
		t.Fatalf("expected docs dir second, got %+v", listing.Entries[1])
	}
	if listing.Entries[2].IsDir || listing.Entries[2].Name != "README.md" {
		t.Fatalf("expected README.md file third, got %+v", listing.Entries[2])
	}

	sub, err := svc.ListRepoDir(root, "cmd")
	if err != nil {
		t.Fatal(err)
	}
	if sub.RelDir != "cmd" || len(sub.Entries) != 1 || sub.Entries[0].Path != "cmd/main.go" {
		t.Fatalf("unexpected subdir listing: %+v", sub)
	}

	if _, err := svc.ListRepoDir(root, "../outside"); err == nil {
		t.Fatal("expected traversal error for ../outside")
	}
}

func TestProjectOverviewLinguistPrimary(t *testing.T) {
	ov := linguistWeightingFixture(t)

	if len(ov.Languages) == 0 {
		t.Fatal("expected Linguist languages")
	}
	if ov.Languages[0].Language != "Go" || ov.Languages[0].Color != "#00ADD8" {
		t.Fatalf("expected Go (#00ADD8) first by byte share, got %+v", ov.Languages[0])
	}

	langMap := map[string]ProjectLanguageStat{}
	for _, l := range ov.Languages {
		langMap[l.Language] = l
	}
	if ts, ok := langMap["TypeScript"]; !ok || ts.Files != 2 {
		t.Fatalf("expected .ts and .tsx merged into TypeScript with 2 files, got %+v", ov.Languages)
	}
	if _, ok := langMap["Markdown"]; ok {
		t.Fatalf("expected Markdown excluded from Linguist code Languages, got %+v", ov.Languages)
	}
	if _, ok := langMap["HTML"]; ok {
		t.Fatalf("expected docs/guide.html excluded from Linguist Languages, got %+v", ov.Languages)
	}
	if _, ok := langMap["Python"]; !ok {
		t.Fatalf("expected shebang script detected as Python, got %+v", ov.Languages)
	}
	if _, ok := langMap["C++"]; !ok {
		t.Fatalf("expected C++ header heuristic detected as C++, got %+v", ov.Languages)
	}
	if _, ok := langMap["Ruby"]; !ok {
		t.Fatalf("expected .gitattributes linguist-language=Ruby detected, got %+v", ov.Languages)
	}
	if langMap["Go"].Files != 1 {
		t.Fatalf("expected gen.go and ignored/dump.go excluded so Go has 1 file, got %d", langMap["Go"].Files)
	}
}

func TestProjectOverviewLinguistAll(t *testing.T) {
	ov := linguistWeightingFixture(t)

	allMap := map[string]ProjectLanguageStat{}
	for _, l := range ov.AllLanguages {
		allMap[l.Language] = l
	}
	if _, ok := allMap["Markdown"]; !ok {
		t.Fatalf("expected Markdown present in AllLanguages, got %+v", ov.AllLanguages)
	}
}

// linguistWeightingFixture builds a repo exercising byte weighting and exclusions.
func linguistWeightingFixture(t *testing.T) *ProjectOverview {
	t.Helper()
	root := t.TempDir()

	// Large Go file should outweigh two tiny TypeScript/TSX files (byte weighting, not file count).
	largeGo := "package main\n" + string(make([]byte, 800))
	for i := 13; i < len(largeGo); i++ {
		// Replace NUL bytes with spaces so header sniff doesn't mark it binary.
		largeGo = largeGo[:i] + " " + largeGo[i+1:]
	}
	mustWriteFile(t, filepath.Join(root, "main.go"), largeGo)
	mustWriteFile(t, filepath.Join(root, "a.ts"), "export const a = 1;\n")
	mustWriteFile(t, filepath.Join(root, "b.tsx"), "export const B = () => null;\n")

	// Non-programming / generated / doc files excluded from primary Languages.
	mustWriteFile(t, filepath.Join(root, "README.md"), "# Huge readme\n"+string(make([]byte, 2000)))
	mustWriteFile(t, filepath.Join(root, "go.sum"), "example.com/mod v1.0.0 h1:abc\n")
	mustWriteFile(t, filepath.Join(root, "bundle.min.js"), "console.log(1)\n")
	mustWriteFile(t, filepath.Join(root, "gen.go"), "// Code generated by tool. DO NOT EDIT.\npackage main\n")
	mustWriteFile(t, filepath.Join(root, "docs", "guide.html"), "<html><body>docs</body></html>\n")

	// Extensionless shebang script and .h C++ header heuristic.
	mustWriteFile(t, filepath.Join(root, "scripts", "run"), "#!/usr/bin/env python3\nprint('hi')\n")
	mustWriteFile(t, filepath.Join(root, "include", "vec.h"),
		"#pragma once\nnamespace app { template<typename T> class Vec {}; }\n")

	// .gitattributes overrides: exclude custom folder and force *.custom as Ruby.
	mustWriteFile(t, filepath.Join(root, ".gitattributes"),
		"ignored/** linguist-generated=true\n*.custom linguist-language=Ruby\n")
	mustWriteFile(t, filepath.Join(root, "ignored", "dump.go"), "package ignored\nfunc x() {}\n")
	mustWriteFile(t, filepath.Join(root, "Rake.custom"), "puts 'ruby'\n")

	svc := NewService(clirunner.New())
	ov, err := svc.ProjectOverview(root)
	if err != nil {
		t.Fatal(err)
	}
	return ov
}

func TestProjectOverviewTokeiGoCounts(t *testing.T) {
	goStat := tokeiLocFixture(t)["Go"]

	if goStat.Files != 1 || goStat.Lines != 8 || goStat.Code != 4 || goStat.Comments != 3 || goStat.Blanks != 1 {
		t.Fatalf("unexpected Go LOC stat: %+v", goStat)
	}
}

func TestProjectOverviewTokeiRustCounts(t *testing.T) {
	rsStat := tokeiLocFixture(t)["Rust"]

	if rsStat.Files != 1 || rsStat.Lines != 5 || rsStat.Code != 2 || rsStat.Comments != 3 || rsStat.Blanks != 0 {
		t.Fatalf("unexpected Rust LOC stat: %+v", rsStat)
	}
}

func TestProjectOverviewTokeiPythonCounts(t *testing.T) {
	pyStat := tokeiLocFixture(t)["Python"]

	if pyStat.Files != 1 || pyStat.Lines != 4 || pyStat.Code != 2 || pyStat.Comments != 1 || pyStat.Blanks != 1 {
		t.Fatalf("unexpected Python LOC stat: %+v", pyStat)
	}
}

func TestProjectOverviewTokeiTotals(t *testing.T) {
	ov, byLang := tokeiLocOverview(t)

	for _, s := range byLang {
		if s.Lines != s.Code+s.Comments+s.Blanks {
			t.Fatalf("line invariant broken for %s: %+v", s.Language, s)
		}
	}
	if ov.LocTotal.Files != 3 || ov.LocTotal.Lines != 17 || ov.LocTotal.Code != 8 ||
		ov.LocTotal.Comments != 7 || ov.LocTotal.Blanks != 2 {
		t.Fatalf("unexpected LocTotal: %+v", ov.LocTotal)
	}
	if ov.LocTotal.Lines != ov.LocTotal.Code+ov.LocTotal.Comments+ov.LocTotal.Blanks {
		t.Fatalf("LocTotal invariant broken: %+v", ov.LocTotal)
	}
}

// tokeiLocFixture builds the multi-language LOC fixture.
func tokeiLocFixture(t *testing.T) map[string]ProjectLocStat {
	t.Helper()
	_, byLang := tokeiLocOverview(t)
	return byLang
}

// tokeiLocOverview builds the fixture and returns the overview with per-language stats.
func tokeiLocOverview(t *testing.T) (*ProjectOverview, map[string]ProjectLocStat) {
	t.Helper()
	tmp := t.TempDir()
	// Go: 1 package line (code), 1 blank, 1 single-line comment, 2 block comment lines,
	// 1 mixed code+comment (code), 1 string with comment syntax (code), 1 closing brace (code).
	mustWriteFile(t, filepath.Join(tmp, "main.go"), strings.Join([]string{
		"package main",
		"",
		"// pure comment",
		"/* block line 1",
		"   block line 2 */",
		`var url = "https://example.com /* not comment */" // trailing`,
		"func main() {}",
		"}",
	}, "\n")+"\n")
	// Rust with nested block comments and lifetime 'a: 2 code, 3 comments, 0 blanks, 5 lines.
	mustWriteFile(t, filepath.Join(tmp, "lib.rs"), strings.Join([]string{
		"/* outer /* nested */ still comment",
		"   end outer */",
		"// line comment",
		"pub fn get<'a>(s: &'a str) -> &'a str { s }",
		"pub fn two() -> i32 { 2 }",
	}, "\n"))
	// Python: 1 hash comment, 1 blank, 2 code lines (4 lines)
	mustWriteFile(t, filepath.Join(tmp, "tool.py"), "# script\n\nx = 1\nprint(x)\n")
	// Ignored by .tokeignore
	mustWriteFile(t, filepath.Join(tmp, ".tokeignore"), "ignored_loc/**\n")
	mustWriteFile(t, filepath.Join(tmp, "ignored_loc", "skip.go"), "package skip\nfunc Skip() {}\n")
	// Binary skipped safely
	mustWriteFile(t, filepath.Join(tmp, "blob.go"), "package x\x00binarydata\n")

	svc := NewService(clirunner.New())
	ov, err := svc.ProjectOverview(tmp)
	if err != nil {
		t.Fatalf("ProjectOverview returned error: %v", err)
	}
	if len(ov.LocLanguages) == 0 {
		t.Fatal("expected non-empty LocLanguages")
	}

	byLang := map[string]ProjectLocStat{}
	for _, s := range ov.LocLanguages {
		byLang[s.Language] = s
	}
	return ov, byLang
}

func TestProjectOverviewScanCacheHitsAndInvalidatesOnChange(t *testing.T) {
	root := t.TempDir()
	mainPath := filepath.Join(root, "main.go")
	mustWriteFile(t, mainPath, "package main\nfunc main() {}\n")
	mustWriteFile(t, filepath.Join(root, "README.md"), "# Cached Repo\n\nOverview test.\n")

	svc := NewService(clirunner.New())

	first, err := svc.ProjectOverview(root)
	if err != nil {
		t.Fatal(err)
	}
	if first.LocTotal.Code != 4 || first.FileCount != 2 {
		t.Fatalf("unexpected initial overview: files=%d loc=%+v", first.FileCount, first.LocTotal)
	}

	// Second call with unchanged file stats should hit the scan cache and return identical totals.
	second, err := svc.ProjectOverview(root)
	if err != nil {
		t.Fatal(err)
	}
	if second.LocTotal != first.LocTotal || second.FileCount != first.FileCount {
		t.Fatalf("expected cached overview parity, got %+v vs %+v", second.LocTotal, first.LocTotal)
	}

	// Modify file content/size (and bump mtime) so cache entry invalidates.
	updated := "package main\nfunc main() {}\nfunc extra() {}\n"
	mustWriteFile(t, mainPath, updated)
	future := time.Now().Add(2 * time.Second)
	if chtimesErr := os.Chtimes(mainPath, future, future); chtimesErr != nil {
		t.Fatal(chtimesErr)
	}

	third, err := svc.ProjectOverview(root)
	if err != nil {
		t.Fatal(err)
	}
	if third.LocTotal.Code != 5 {
		t.Fatalf("expected updated LOC code=5 after file edit, got %+v", third.LocTotal)
	}
}

func TestProjectOverviewConcurrentCallsDeduplicateSafely(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "main.go"), "package main\nfunc main() {}\n")
	mustWriteFile(t, filepath.Join(root, "app.ts"), "export const x = 1;\n")
	mustWriteFile(t, filepath.Join(root, "README.md"), "# Concurrent\n\nBody.\n")

	svc := NewService(clirunner.New())
	const callers = 6
	results := make([]*ProjectOverview, callers)
	errs := make([]error, callers)

	var wg sync.WaitGroup
	wg.Add(callers)
	for i := 0; i < callers; i++ {
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = svc.ProjectOverview(root)
		}(i)
	}
	wg.Wait()

	for i := 0; i < callers; i++ {
		if errs[i] != nil {
			t.Fatalf("caller %d failed: %v", i, errs[i])
		}
		if results[i] == nil || !results[i].Exists || results[i].FileCount != 3 {
			t.Fatalf("caller %d got unexpected overview: %+v", i, results[i])
		}
	}
}
