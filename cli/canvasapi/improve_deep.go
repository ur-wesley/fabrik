package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

const (
	deepScanTimeout      = 90 * time.Second
	deepScanMaxDiffBytes = 16 * 1024
	deepScanMaxFindings  = 8
	deepScanMaxFileBytes = 512 * 1024
)

type deepImproveCandidate struct {
	Category  string `json:"category"`
	Title     string `json:"title"`
	Rationale string `json:"rationale"`
	FilePath  string `json:"file_path"`
	LineStart int    `json:"line_start"`
	LineEnd   int    `json:"line_end"`
}

// SchedulerDeepScanImprove runs a read-only ACP analysis over recent git changes,
// Code Graph hubs, and existing items, then upserts net-new suggestions.
func SchedulerDeepScanImprove(boardID, repoPath, provider, model string) ([]canvasstore.ImproveItem, error) {
	return SchedulerDeepScanImproveCtx(background(), boardID, repoPath, provider, model)
}

// SchedulerDeepScanImproveCtx runs the read-only ACP deep improve scan bound to ctx.
func SchedulerDeepScanImproveCtx(
	ctx context.Context,
	boardID, repoPath, provider, model string,
) ([]canvasstore.ImproveItem, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, errors.New("fabrik: board id is required")
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return nil, err
	}
	repoPath = strings.TrimSpace(repoPath)
	if repoPath == "" {
		if proj, pErr := canvasstore.GetProject(ctx, board.ProjectID); pErr == nil && proj.RepoPath != nil {
			repoPath = strings.TrimSpace(*proj.RepoPath)
		}
	}
	if repoPath == "" {
		return nil, errors.New("fabrik: repository path is required for AI deep scan")
	}
	if fi, sErr := os.Stat(repoPath); sErr != nil || !fi.IsDir() {
		return nil, fmt.Errorf("fabrik: repository directory not found: %s", repoPath)
	}

	existing, err := canvasstore.ListImproveItems(ctx, boardID)
	if err != nil {
		return nil, err
	}
	prompt := buildDeepScanPrompt(ctx, repoPath, existing)
	p, m := resolveQueueProviderAndModel(ctx, provider, model)

	scanCtx, cancel := context.WithTimeout(ctx, deepScanTimeout)
	defer cancel()

	raw, err := runReadOnlyACPPrompt(scanCtx, p, m, boardID, canvasstore.CanvasAgentDiscuss, repoPath, prompt, nil)
	if err != nil {
		return nil, err
	}
	candidates, err := parseDeepImproveFindings(raw)
	if err != nil {
		return nil, err
	}
	findings := hydrateDeepImproveFindings(repoPath, candidates)
	return scheduler.UpsertImproveFindings(ctx, boardID, repoPath, findings)
}

func buildDeepScanPrompt(ctx context.Context, repoPath string, existing []canvasstore.ImproveItem) string {
	var b strings.Builder
	b.WriteString("Perform a read-only engineering review of this repository and propose up to 8 high-value," +
		" concrete improvements.\n\n")
	b.WriteString("Rules:\n")
	b.WriteString("- Only report real, actionable issues in: tests, security, tech-debt, performance.\n")
	b.WriteString("- Do NOT repeat any existing suggestion listed below.\n")
	b.WriteString("- Reference exact relative file_path and 1-based line_start / line_end when applicable.\n")
	b.WriteString("- Reply ONLY with a JSON array of objects (no prose, no markdown fences if avoidable):\n")
	b.WriteString(`  [{"category":"tests|security|tech-debt|performance",` +
		`"title":"Short imperative title",` +
		`"rationale":"Why it matters and how to fix",` +
		`"file_path":"relative/path.go","line_start":10,"line_end":20}]` + "\n")

	runner := iexec.OSRunner{}
	if branch, err := runner.RunIn(ctx, repoPath, "git", "rev-parse", "--abbrev-ref", "HEAD"); err == nil &&
		strings.TrimSpace(branch) != "" {
		b.WriteString("\nBranch: " + strings.TrimSpace(branch) + "\n")
	}
	if stat, err := runner.RunIn(ctx, repoPath, "git", "diff", "--stat", "HEAD"); err == nil &&
		strings.TrimSpace(stat) != "" {
		b.WriteString("\nGit diff --stat:\n" + strings.TrimSpace(stat) + "\n")
	}
	if commits, err := runner.RunIn(ctx, repoPath, "git", "log", "-n", "8", "--oneline"); err == nil &&
		strings.TrimSpace(commits) != "" {
		b.WriteString("\nRecent commits:\n" + strings.TrimSpace(commits) + "\n")
	}
	if diff := strings.TrimSpace(captureRepoDiff(ctx, repoPath)); diff != "" {
		if len(diff) > deepScanMaxDiffBytes {
			diff = diff[:deepScanMaxDiffBytes] + "\n... [diff truncated]"
		}
		b.WriteString("\nWorking tree diff:\n" + diff + "\n")
	}
	if graphSummary := summarizeGraphGods(ctx, repoPath); graphSummary != "" {
		b.WriteString("\nCode Graph structural hubs:\n" + graphSummary + "\n")
	}
	if len(existing) > 0 {
		b.WriteString("\nExisting suggestions (do not duplicate):\n")
		limit := min(len(existing), 30)
		for _, it := range existing[:limit] {
			fmt.Fprintf(&b, "- [%s] %s (%s)\n", it.Category, it.Title, it.FilePath)
		}
	}
	return b.String()
}

func summarizeGraphGods(ctx context.Context, repoPath string) string {
	if _, err := os.Stat(filepath.Join(repoPath, ".fabrik", "graph.db")); err != nil {
		return ""
	}
	db, err := graph.Open(ctx, repoPath)
	if err != nil {
		return ""
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort: summary already computed; nothing to do on close failure.
		db.Close()
	}()
	res, err := db.Gods(ctx, 8, graph.ReadOpts{})
	if err != nil || len(res.Extra.Gods) == 0 {
		return ""
	}
	byID := make(map[string]graph.CompactNode, len(res.Nodes))
	for _, n := range res.Nodes {
		byID[n.ID] = n
	}
	var b strings.Builder
	for _, g := range res.Extra.Gods {
		node := byID[g.ID]
		fmt.Fprintf(&b, "- %s (%s:%d) in=%d out=%d pr=%.3f (%s)\n", g.ID, node.Path, node.Line, g.In, g.Out, g.PR, g.Reason)
	}
	return strings.TrimSpace(b.String())
}

func parseDeepImproveFindings(raw string) ([]deepImproveCandidate, error) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	if cleaned == "" {
		return nil, errors.New("fabrik: AI deep scan returned an empty response")
	}
	if start := strings.IndexByte(cleaned, '['); start >= 0 {
		if end := strings.LastIndexByte(cleaned, ']'); end > start {
			cleaned = cleaned[start : end+1]
		}
	}
	var parsed []deepImproveCandidate
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return nil, fmt.Errorf("fabrik: invalid AI deep scan JSON output: %w", err)
	}
	var out []deepImproveCandidate
	for _, c := range parsed {
		title := strings.TrimSpace(c.Title)
		if title == "" {
			continue
		}
		cat, err := canvasstore.NormalizeImproveCategory(c.Category)
		if err != nil {
			continue
		}
		c.Category = cat
		c.Title = title
		c.Rationale = strings.TrimSpace(c.Rationale)
		c.FilePath = strings.TrimSpace(c.FilePath)
		out = append(out, c)
		if len(out) >= deepScanMaxFindings {
			break
		}
	}
	return out, nil
}

func hydrateDeepImproveFindings(repoPath string, candidates []deepImproveCandidate) []scheduler.ImproveFinding {
	findings := make([]scheduler.ImproveFinding, 0, len(candidates))
	for _, c := range candidates {
		rel := ""
		lineStart := max(0, c.LineStart)
		lineEnd := max(lineStart, c.LineEnd)
		snippet := ""
		if c.FilePath != "" {
			safeRel, ok := resolveRepoRelativeFile(repoPath, c.FilePath)
			if !ok {
				// Reject path traversal / out-of-repo file references.
				continue
			}
			rel = safeRel
			lineStart, lineEnd, snippet = readSnippetForRange(repoPath, rel, lineStart, lineEnd)
		}
		findings = append(findings, scheduler.ImproveFinding{
			Category:  c.Category,
			Title:     c.Title,
			Rationale: c.Rationale,
			File:      rel,
			LineStart: lineStart,
			LineEnd:   lineEnd,
			Snippet:   snippet,
			Score:     18,
		})
	}
	return findings
}

func resolveRepoRelativeFile(repoPath, rawPath string) (string, bool) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(rawPath, "\\", "/"))
	if cleaned == "" {
		return "", false
	}
	if filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, "/") {
		return "", false
	}
	repoAbs, err := filepath.Abs(repoPath)
	if err != nil {
		return "", false
	}
	targetAbs, err := filepath.Abs(filepath.Join(repoAbs, filepath.FromSlash(cleaned)))
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(repoAbs, targetAbs)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func readSnippetForRange(repoPath, rel string, lineStart, lineEnd int) (int, int, string) {
	abs := filepath.Join(repoPath, filepath.FromSlash(rel))
	//nolint:gosec // G304: rel comes from our own repo scan, joined to the linked repo root.
	raw, err := os.ReadFile(abs)
	if err != nil || len(raw) > deepScanMaxFileBytes {
		return lineStart, lineEnd, ""
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	if lineStart <= 0 {
		lineStart = 1
	}
	if lineEnd > lineStart {
		return scheduler.ExtractCodeRange(lines, lineStart, lineEnd)
	}
	return scheduler.ExtractCodeSnippet(lines, lineStart, 2)
}
