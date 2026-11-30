package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

type improveFinding struct {
	category  string
	title     string
	rationale string
	file      string
	line      int
	snippet   string
}

// ScanImproveItems walks repoPath (Go files, git diff aware) and creates
// canvas_improve_items in tests|security|tech-debt|performance.
func ScanImproveItems(ctx context.Context, boardID, repoPath string) ([]canvasstore.ImproveItem, error) {
	boardID = strings.TrimSpace(boardID)
	if err := requireNonEmpty("board id", boardID); err != nil {
		return nil, err
	}
	if _, err := canvasstore.GetBoard(ctx, boardID); err != nil {
		return nil, err
	}
	repoPath = strings.TrimSpace(repoPath)
	findings := collectRepoImproveFindings(repoPath)

	var created []canvasstore.ImproveItem
	for _, f := range findings {
		it, err := canvasstore.CreateImproveItem(ctx, boardID, canvasstore.ImproveItemInput{
			RepoPath: repoPath, Category: f.category, Title: f.title, Rationale: f.rationale,
			FilePath: f.file, LineStart: f.line, LineEnd: f.line, CodeSnippet: f.snippet,
			Status: canvasstore.ImproveStatusOpen,
		})
		if err != nil {
			return nil, err
		}
		created = append(created, it)
		if len(created) >= 10 {
			break
		}
	}
	if created == nil {
		created = []canvasstore.ImproveItem{}
	}
	return created, nil
}

func collectRepoImproveFindings(repoPath string) []improveFinding {
	var findings []improveFinding
	seen := map[string]bool{}
	add := func(category, title, rationale, file string, line int, snippet string) {
		key := category + "|" + title + "|" + file
		if seen[key] {
			return
		}
		seen[key] = true
		findings = append(findings, improveFinding{category, title, rationale, file, line, snippet})
	}

	diffSet := map[string]bool{}
	for _, f := range gitDiffFiles(repoPath) {
		diffSet[f] = true
	}
	if repoPath != "" {
		if fi, err := os.Stat(repoPath); err == nil && fi.IsDir() {
			for _, rel := range walkRecentGoFiles(repoPath, diffSet) {
				scanGoFileForImprovements(repoPath, rel, add)
				if len(findings) >= 10 {
					break
				}
			}
		}
	}
	if len(findings) == 0 {
		label := repoPath
		if label == "" {
			label = "repo"
		}
		add(canvasstore.ImproveCategoryTechDebt, "Review tech-debt in "+filepath.Base(label), "deterministic fallback: no heuristics matched", "", 0, "")
		add(canvasstore.ImproveCategoryTests, "Add coverage for recent changes", "deterministic fallback: ensure tests exist", "", 0, "")
	}
	return findings
}

func walkRecentGoFiles(repoPath string, diffSet map[string]bool) []string {
	var goFiles []string
	_ = filepath.Walk(repoPath, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			switch filepath.Base(p) {
			case ".git", "node_modules", "vendor", "dist", ".fabrik":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || len(goFiles) >= 60 {
			return nil
		}
		rel, _ := filepath.Rel(repoPath, p)
		goFiles = append(goFiles, rel)
		return nil
	})
	sort.Strings(goFiles)
	sort.SliceStable(goFiles, func(i, j int) bool {
		return diffSet[goFiles[i]] && !diffSet[goFiles[j]]
	})
	return goFiles
}

func scanGoFileForImprovements(repoPath, rel string, add func(cat, title, rationale, file string, line int, snippet string)) {
	abs := filepath.Join(repoPath, rel)
	raw, err := os.ReadFile(abs)
	if err != nil || len(raw) > 1<<20 {
		return
	}
	text := string(raw)
	lower := strings.ToLower(text)
	lines := strings.Count(text, "\n") + 1

	if _, err := os.Stat(strings.TrimSuffix(abs, ".go") + "_test.go"); err != nil {
		add(canvasstore.ImproveCategoryTests, "Add tests for "+rel, "no _test.go counterpart found", rel, 1, firstLine(text, 160))
	}
	if strings.Contains(text, "TODO") || strings.Contains(text, "FIXME") || strings.Contains(text, "XXX") || strings.Contains(text, "HACK") {
		add(canvasstore.ImproveCategoryTechDebt, "Resolve TODO in "+rel, "marker comment indicates deferred work", rel, markerLine(text), firstLine(markerSnippet(text), 160))
	}
	if strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "api_key") || strings.Contains(lower, "apikey") || strings.Contains(lower, "insecure") || strings.Contains(text, "os.Exec") {
		add(canvasstore.ImproveCategorySecurity, "Review secret handling in "+rel, "hardcoded credential or exec pattern", rel, 1, "")
	}
	if strings.Contains(text, "time.Sleep") || lines > 400 || strings.Contains(lower, "perf") {
		add(canvasstore.ImproveCategoryPerformance, "Profile hot path in "+rel, "sleep/long file suggests perf review", rel, 1, "")
	}
}

func gitDiffFiles(repo string) []string {
	repo = strings.TrimSpace(repo)
	if repo == "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(repo, ".git")); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "diff", "--name-only")
	iexec.HideWindow(cmd)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var files []string
	for _, line := range strings.Split(string(out), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			files = append(files, trimmed)
		}
	}
	return files
}

func markerLine(text string) int {
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "TODO") || strings.Contains(line, "FIXME") || strings.Contains(line, "XXX") || strings.Contains(line, "HACK") {
			return i + 1
		}
	}
	return 1
}

func markerSnippet(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "TODO") || strings.Contains(line, "FIXME") || strings.Contains(line, "XXX") || strings.Contains(line, "HACK") {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

// ImportImproveAsRoot materializes one improve item as a root thought (+ optional issue).
func ImportImproveAsRoot(ctx context.Context, boardID, improveID string, createIssue bool, repoPath string) (canvasstore.Thought, error) {
	boardID = strings.TrimSpace(boardID)
	improveID = strings.TrimSpace(improveID)
	if err := requireNonEmpty("board id", boardID); err != nil {
		return canvasstore.Thought{}, err
	}
	if err := requireNonEmpty("improve id", improveID); err != nil {
		return canvasstore.Thought{}, err
	}
	it, err := canvasstore.GetImproveItem(ctx, improveID)
	if err != nil {
		return canvasstore.Thought{}, err
	}
	if it.BoardID != boardID {
		return canvasstore.Thought{}, fmt.Errorf("fabrik: improve item belongs to another board")
	}
	body := strings.TrimSpace(it.Rationale)
	if it.FilePath != "" {
		body = strings.TrimSpace(body + "\n\nFile: " + it.FilePath)
	}
	if strings.TrimSpace(it.CodeSnippet) != "" {
		body = strings.TrimSpace(body + "\n\n```\n" + it.CodeSnippet + "\n```")
	}
	refs := "[]"
	if fp := strings.TrimSpace(it.FilePath); fp != "" {
		if encoded, mErr := json.Marshal([]string{filepath.ToSlash(fp)}); mErr == nil {
			refs = string(encoded)
		}
	}
	th, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindRoot, Title: it.Title, Body: body, FileRefsJSON: refs,
	})
	if err != nil {
		return canvasstore.Thought{}, err
	}
	_, _ = canvasstore.PlaceThought(ctx, boardID, th.ID, canvasstore.PlacementHint{})
	issueID := ""
	if createIssue {
		repoPath = strings.TrimSpace(repoPath)
		if repoPath == "" {
			repoPath = strings.TrimSpace(it.RepoPath)
		}
		if repoPath == "" {
			return canvasstore.Thought{}, fmt.Errorf("fabrik: repo path is required to create an issue")
		}
		st, err := issuestore.Open(ctx, repoPath)
		if err != nil {
			return canvasstore.Thought{}, err
		}
		created, err := st.Create(ctx, issuestore.CreateInput{Title: it.Title, Body: body, Kind: "task"})
		st.Close()
		if err != nil {
			return canvasstore.Thought{}, err
		}
		issueID = created.ID
		if _, err := canvasstore.LinkThoughtIssue(ctx, th.ID, issueID, repoPath); err != nil {
			return canvasstore.Thought{}, err
		}
		if th, err = canvasstore.GetThought(ctx, th.ID); err != nil {
			return canvasstore.Thought{}, err
		}
	}
	if _, err := canvasstore.UpdateImproveItem(ctx, it.ID, canvasstore.ImproveItemInput{
		RepoPath: it.RepoPath, Category: it.Category, Title: it.Title, Rationale: it.Rationale,
		FilePath: it.FilePath, LineStart: it.LineStart, LineEnd: it.LineEnd, CodeSnippet: it.CodeSnippet,
		Status: canvasstore.ImproveStatusImported, RootThoughtID: th.ID, IssueID: issueID,
	}); err != nil {
		return canvasstore.Thought{}, err
	}
	return th, nil
}
