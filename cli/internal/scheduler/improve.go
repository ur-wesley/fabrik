package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func normalizeImproveKey(category, filePath, title string) string {
	return strings.ToLower(strings.TrimSpace(category)) +
		"|" + strings.ToLower(filepath.ToSlash(strings.TrimSpace(filePath))) +
		"|" + strings.ToLower(strings.TrimSpace(title))
}

// UpsertImproveFindings deduplicates findings against existing board items.
// Dismissed and imported items are preserved; open items update in place when
// line range, snippet, or rationale changed; net-new items are inserted and returned.
func UpsertImproveFindings(ctx context.Context, boardID, repoPath string,
	findings []ImproveFinding) ([]canvasstore.ImproveItem, error) {
	boardID = strings.TrimSpace(boardID)
	if err := requireNonEmpty("board id", boardID); err != nil {
		return nil, err
	}
	if _, err := canvasstore.GetBoard(ctx, boardID); err != nil {
		return nil, err
	}
	existing, err := canvasstore.ListImproveItems(ctx, boardID)
	if err != nil {
		return nil, err
	}
	byKey := make(map[string]canvasstore.ImproveItem, len(existing))
	for _, it := range existing {
		key := normalizeImproveKey(it.Category, it.FilePath, it.Title)
		if _, dup := byKey[key]; !dup {
			byKey[key] = it
		}
	}

	repoPath = strings.TrimSpace(repoPath)
	seen := make(map[string]bool, len(findings))
	created := []canvasstore.ImproveItem{}

	for _, f := range findings {
		title := strings.TrimSpace(f.Title)
		if title == "" {
			continue
		}
		cat := strings.TrimSpace(f.Category)
		if cat == "" {
			cat = canvasstore.ImproveCategoryTechDebt
		}
		file := filepath.ToSlash(strings.TrimSpace(f.File))
		lineStart := max(0, f.LineStart)
		lineEnd := max(lineStart, f.LineEnd)
		key := normalizeImproveKey(cat, file, title)
		if seen[key] {
			continue
		}
		seen[key] = true

		if cur, exists := byKey[key]; exists {
			if cur.Status != canvasstore.ImproveStatusOpen {
				continue
			}
			if cur.LineStart != lineStart || cur.LineEnd != lineEnd ||
				cur.CodeSnippet != f.Snippet || cur.Rationale != f.Rationale {
				if _, uerr := canvasstore.UpdateImproveItem(ctx, cur.ID, canvasstore.ImproveItemInput{
					RepoPath:      nonEmptyOr(cur.RepoPath, repoPath),
					Category:      cur.Category,
					Title:         cur.Title,
					Rationale:     f.Rationale,
					FilePath:      file,
					LineStart:     lineStart,
					LineEnd:       lineEnd,
					CodeSnippet:   f.Snippet,
					Status:        cur.Status,
					RootThoughtID: derefStr(cur.RootThoughtID),
					IssueID:       derefStr(cur.IssueID),
				}); uerr != nil {
					return nil, uerr
				}
			}
			continue
		}

		it, err := canvasstore.CreateImproveItem(ctx, boardID, canvasstore.ImproveItemInput{
			RepoPath:    repoPath,
			Category:    cat,
			Title:       title,
			Rationale:   f.Rationale,
			FilePath:    file,
			LineStart:   lineStart,
			LineEnd:     lineEnd,
			CodeSnippet: f.Snippet,
			Status:      canvasstore.ImproveStatusOpen,
		})
		if err != nil {
			return nil, err
		}
		byKey[key] = it
		created = append(created, it)
	}
	return created, nil
}

// ScanImproveItems walks repoPath (polyglot files, git-diff prioritized, Code Graph hubs)
// and upserts deduplicated canvas_improve_items in tests|security|tech-debt|performance.
func ScanImproveItems(ctx context.Context, boardID, repoPath string) ([]canvasstore.ImproveItem, error) {
	boardID = strings.TrimSpace(boardID)
	if err := requireNonEmpty("board id", boardID); err != nil {
		return nil, err
	}
	if _, err := canvasstore.GetBoard(ctx, boardID); err != nil {
		return nil, err
	}
	repoPath = strings.TrimSpace(repoPath)

	var findings []ImproveFinding
	if !isExistingDir(repoPath) {
		label := repoPath
		if label == "" {
			label = "repo"
		}
		findings = []ImproveFinding{
			{
				Category:  canvasstore.ImproveCategoryTechDebt,
				Title:     "Review tech-debt in " + filepath.Base(label),
				Rationale: "deterministic fallback: no repository directory configured",
			},
			{
				Category:  canvasstore.ImproveCategoryTests,
				Title:     "Add coverage for recent changes",
				Rationale: "deterministic fallback: ensure tests exist",
			},
		}
	} else {
		findings = collectRepoImproveFindings(ctx, repoPath)
	}
	return UpsertImproveFindings(ctx, boardID, repoPath, findings)
}

func isExistingDir(repoPath string) bool {
	if repoPath == "" {
		return false
	}
	fi, err := os.Stat(repoPath)
	return err == nil && fi.IsDir()
}

func nonEmptyOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// ImportImproveAsRoot materializes one improve item as a root thought (+ optional issue).
// Calling it on an already-imported item is idempotent: it returns the existing root thought
// and only creates/links a Fabrik issue if createIssue is true and none is linked yet.
func ImportImproveAsRoot(ctx context.Context, boardID, improveID string,
	createIssue bool, repoPath string) (canvasstore.Thought, error) {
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

	body := buildImproveThoughtBody(it)

	thought, done, rerr := reuseImportedThought(ctx, it, body, repoPath, createIssue)
	if done || rerr != nil {
		return thought, rerr
	}

	refs := "[]"
	if fp := strings.TrimSpace(it.FilePath); fp != "" {
		normalized := strings.ReplaceAll(filepath.ToSlash(fp), "\\", "/")
		if encoded, mErr := json.Marshal([]string{normalized}); mErr == nil {
			refs = string(encoded)
		}
	}
	th, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindRoot, Title: it.Title, Body: body, FileRefsJSON: refs,
	})
	if err != nil {
		return canvasstore.Thought{}, err
	}
	if _, perr := canvasstore.PlaceThought(ctx, boardID, th.ID, canvasstore.PlacementHint{}); perr != nil {
		return canvasstore.Thought{}, perr
	}

	issueID := ""
	if createIssue {
		issueID, err = attachImproveIssue(ctx, it, th.ID, body, repoPath)
		if err != nil {
			return canvasstore.Thought{}, err
		}
		if th, err = canvasstore.GetThought(ctx, th.ID); err != nil {
			return canvasstore.Thought{}, err
		}
	}
	if _, uerr := canvasstore.UpdateImproveItem(ctx, it.ID, canvasstore.ImproveItemInput{
		RepoPath: it.RepoPath, Category: it.Category, Title: it.Title, Rationale: it.Rationale,
		FilePath: it.FilePath, LineStart: it.LineStart, LineEnd: it.LineEnd, CodeSnippet: it.CodeSnippet,
		Status: canvasstore.ImproveStatusImported, RootThoughtID: th.ID, IssueID: issueID,
	}); uerr != nil {
		return canvasstore.Thought{}, uerr
	}
	return th, nil
}

// reuseImportedThought returns the existing root thought for an already-imported
// improve item, optionally attaching an issue. done is false when the item is
// not imported yet (or its thought is gone), in which case the caller imports fresh.
func reuseImportedThought(ctx context.Context, it canvasstore.ImproveItem, body, repoPath string,
	createIssue bool) (canvasstore.Thought, bool, error) {
	if it.Status != canvasstore.ImproveStatusImported || it.RootThoughtID == nil ||
		strings.TrimSpace(*it.RootThoughtID) == "" {
		return canvasstore.Thought{}, false, nil
	}
	existingThought, err := canvasstore.GetThought(ctx, *it.RootThoughtID)
	if err != nil {
		// Missing thought falls through to a fresh import below.
		return canvasstore.Thought{}, false, nil //nolint:nilerr // intentional fallthrough, not an error return.
	}
	if !createIssue || (it.IssueID != nil && strings.TrimSpace(*it.IssueID) != "") {
		return existingThought, true, nil
	}
	issueID, err := attachImproveIssue(ctx, it, existingThought.ID, body, repoPath)
	if err != nil {
		return canvasstore.Thought{}, true, err
	}
	_, uerr := canvasstore.UpdateImproveItem(ctx, it.ID, canvasstore.ImproveItemInput{
		RepoPath: it.RepoPath, Category: it.Category, Title: it.Title, Rationale: it.Rationale,
		FilePath: it.FilePath, LineStart: it.LineStart, LineEnd: it.LineEnd, CodeSnippet: it.CodeSnippet,
		Status: canvasstore.ImproveStatusImported, RootThoughtID: existingThought.ID, IssueID: issueID,
	})
	if uerr != nil {
		return canvasstore.Thought{}, true, uerr
	}
	thought, err := canvasstore.GetThought(ctx, existingThought.ID)
	return thought, true, err
}

func attachImproveIssue(ctx context.Context, it canvasstore.ImproveItem,
	thoughtID, body, repoPath string) (string, error) {
	effectiveRepo := strings.TrimSpace(repoPath)
	if effectiveRepo == "" {
		effectiveRepo = strings.TrimSpace(it.RepoPath)
	}
	if effectiveRepo == "" {
		return "", fmt.Errorf("fabrik: repo path is required to create an issue")
	}
	st, err := issuestore.Open(ctx, effectiveRepo)
	if err != nil {
		return "", err
	}
	kind, prio := improveIssueDefaults(it.Category)
	created, cerr := st.Create(ctx, issuestore.CreateInput{
		Title:    it.Title,
		Body:     body,
		Kind:     kind,
		Priority: &prio,
	})
	closeQuiet(st)
	if cerr != nil {
		return "", cerr
	}
	if _, err := canvasstore.LinkThoughtIssue(ctx, thoughtID, created.ID, effectiveRepo); err != nil {
		return "", err
	}
	return created.ID, nil
}

func improveIssueDefaults(category string) (string, int) {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case canvasstore.ImproveCategorySecurity:
		return "bug", 1
	case canvasstore.ImproveCategoryPerformance, canvasstore.ImproveCategoryTests:
		return "task", 2
	default:
		return "chore", 3
	}
}

func buildImproveThoughtBody(it canvasstore.ImproveItem) string {
	var parts []string
	if cat := strings.TrimSpace(it.Category); cat != "" {
		parts = append(parts, "Category: "+cat)
	}
	if rat := strings.TrimSpace(it.Rationale); rat != "" {
		parts = append(parts, rat)
	}
	if loc := formatImproveLocation(it); loc != "" {
		parts = append(parts, "File: "+loc)
	}
	if snip := strings.TrimSpace(it.CodeSnippet); snip != "" {
		lang := fenceLangForPath(it.FilePath)
		parts = append(parts, "```"+lang+"\n"+snip+"\n```")
	}
	return strings.Join(parts, "\n\n")
}

func formatImproveLocation(it canvasstore.ImproveItem) string {
	fp := filepath.ToSlash(strings.TrimSpace(it.FilePath))
	if fp == "" {
		return ""
	}
	if it.LineStart > 0 && it.LineEnd > it.LineStart {
		return fmt.Sprintf("%s:%d-%d", fp, it.LineStart, it.LineEnd)
	}
	if it.LineStart > 0 {
		return fmt.Sprintf("%s:%d", fp, it.LineStart)
	}
	return fp
}

func fenceLangForPath(p string) string {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(p))) {
	case ".go":
		return "go"
	case ".ts":
		return "ts"
	case ".tsx":
		return "tsx"
	case ".js", ".jsx":
		return "js"
	case ".py":
		return "py"
	case ".rs":
		return "rs"
	default:
		return ""
	}
}
