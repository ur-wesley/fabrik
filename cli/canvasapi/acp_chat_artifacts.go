// Chat artifact capture: classification, path resolution, and durable upsert
// of files a chat turn produced (plans, specs, walkthroughs, docs, media,
// data). Source-code edits stay in Diff/TurnChangesCard and are never
// promoted to artifacts.
package canvasapi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/checkpoint"
)

// ChatArtifact is one file a chat turn produced, upserted per
// (session_id, path). Identical JSON shape to the store struct so Wails
// bindings stay stable.
type ChatArtifact = canvasstore.ChatArtifact

//nolint:gochecknoglobals // read-only classifier tables shared by every turn.
var (
	planDirRe       = regexp.MustCompile(`(^|/)plans?/.*\.md$`)
	planNameRe      = regexp.MustCompile(`.*(plan|spec|rfc|adr)[^/]*\.md$`)
	walkthroughRe   = regexp.MustCompile(`.*walkthrough[^/]*\.md$`)
	docDirRe        = regexp.MustCompile(`(^|/)docs?/.*\.md$`)
	reportNameRe    = regexp.MustCompile(`.*(report|audit|review)[^/]*\.md$`)
	artifactDataDir = map[string]bool{
		"artifact": true, "artifacts": true,
		"report": true, "reports": true,
		"output": true, "outputs": true,
		"scratch": true,
		"export":  true, "exports": true,
	}
	artifactConfigBase = map[string]bool{
		"package.json": true, "package-lock.json": true,
		"jsconfig.json": true,
		"go.mod":        true, "go.sum": true,
		"cargo.toml": true, "cargo.lock": true,
		"pyproject.toml": true, "setup.cfg": true,
		"gemfile": true, "gemfile.lock": true,
		"composer.json": true, "composer.lock": true,
		"pom.xml": true, "build.gradle": true, "build.gradle.kts": true,
	}
)

// ClassifyArtifactPath returns the artifact kind for rawPath (plan,
// walkthrough, doc, media, data, file) or "" when the path is not an
// artifact. Source files (.go, .ts, .tsx, .js, .css, .rs, ...) return ""
// unless meta marks the write user-facing, keeping routine edits in Diff.
func ClassifyArtifactPath(rawPath string, meta *canvasacp.ArtifactEvent) string {
	norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(rawPath), "\\", "/"))
	if norm == "" {
		return ""
	}
	base, ext := artifactBaseExt(norm)
	isMD := ext == ".md" || ext == ".mdx"

	// Plan first: explicit plan/spec locations and names, plus any write the
	// provider flagged for feedback (Antigravity RequestFeedback).
	if isMD {
		if kind := classifyPlanMarkdown(norm, base); kind != "" {
			return kind
		}
	}
	if meta != nil && meta.RequestFeedback {
		return "plan"
	}

	// Walkthrough: explicit walkthrough names, or a user-facing summary doc.
	if isMD {
		if kind := classifyWalkthroughMarkdown(base, meta); kind != "" {
			return kind
		}
	}

	// Media by extension, independent of markdown rules.
	if kind := classifyMediaExt(ext); kind != "" {
		return kind
	}

	// Data only for explicit exports (never stray config files): inside an
	// artifact/report/output/scratch/export directory, or user-facing.
	if kind, matched := classifyDataExt(norm, base, ext, meta); matched {
		return kind
	}

	// Doc: known doc locations and names, or any markdown the provider
	// marked user-facing.
	if isMD {
		if kind := classifyDocMarkdown(norm, base, meta); kind != "" {
			return kind
		}
	}

	// Anything else is a routine source/config file unless the provider
	// marked it user-facing, in which case it surfaces as a generic file.
	if meta != nil && meta.UserFacing {
		if isArtifactConfigBase(base) {
			return ""
		}
		return "file"
	}
	return ""
}

// artifactBaseExt returns the lowercased basename and extension of a
// normalised (forward-slash) artifact path.
func artifactBaseExt(norm string) (base, ext string) {
	base = norm
	if i := strings.LastIndex(norm, "/"); i >= 0 {
		base = norm[i+1:]
	}
	if i := strings.LastIndex(base, "."); i >= 0 {
		ext = base[i:]
	}
	return base, ext
}

func classifyPlanMarkdown(norm, base string) string {
	if strings.Contains(norm, ".fabrik/specs/") ||
		planDirRe.MatchString(norm) ||
		planNameRe.MatchString(base) ||
		strings.Contains(norm, "/.claude/plans/") ||
		strings.Contains(norm, "/.cursor/plans/") {
		return "plan"
	}
	return ""
}

func classifyWalkthroughMarkdown(base string, meta *canvasacp.ArtifactEvent) string {
	if walkthroughRe.MatchString(base) {
		return "walkthrough"
	}
	if meta != nil && meta.UserFacing && strings.Contains(base, "summary") {
		return "walkthrough"
	}
	return ""
}

func classifyMediaExt(ext string) string {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".pdf":
		return "media"
	}
	return ""
}

// classifyDataExt reports the data kind for a data extension, and whether the
// extension was a data extension at all (matched). A matched extension with no
// promotion returns ("", true) so callers do not fall through to the doc rules.
func classifyDataExt(norm, base, ext string, meta *canvasacp.ArtifactEvent) (kind string, matched bool) {
	switch ext {
	case ".csv", ".tsv", ".json", ".jsonl":
	default:
		return "", false
	}
	if isArtifactConfigBase(base) {
		return "", true
	}
	if meta != nil && meta.UserFacing {
		return "data", true
	}
	segs := strings.Split(norm, "/")
	for _, seg := range segs[:len(segs)-1] {
		if artifactDataDir[seg] {
			return "data", true
		}
	}
	return "", true
}

func classifyDocMarkdown(norm, base string, meta *canvasacp.ArtifactEvent) string {
	if strings.Contains(norm, ".fabrik/docs/") ||
		strings.Contains(norm, ".fabrik/wiki/") ||
		docDirRe.MatchString(norm) ||
		isArtifactDocBase(base) ||
		reportNameRe.MatchString(base) {
		return "doc"
	}
	if meta != nil && meta.UserFacing {
		return "doc"
	}
	return ""
}

// isArtifactConfigBase reports well-known project config basenames that must
// never be promoted to artifacts, even from data directories.
func isArtifactConfigBase(base string) bool {
	if artifactConfigBase[base] {
		return true
	}
	if strings.HasPrefix(base, "tsconfig.") && strings.HasSuffix(base, ".json") {
		return true
	}
	if strings.HasSuffix(base, ".lock") || strings.HasSuffix(base, ".lockb") {
		return true
	}
	return false
}

// isArtifactDocBase reports well-known doc basenames (README, DESIGN, ...).
func isArtifactDocBase(base string) bool {
	switch base {
	case "readme.md", "design.md", "changelog.md", "changes.md",
		"prd.md", "idea.md", "stack.md", "brand.md":
		return true
	default:
		return false
	}
}

// artifactLocation is the resolved storage location of an artifact path.
type artifactLocation struct {
	storePath string
	absPath   string
	scope     string
}

// resolveArtifactLocation resolves rawPath against repoPath: relative paths
// resolve under repoPath, a leading ~ expands to the home dir, and paths
// whose canonical location sits inside repoPath store repo-relative with
// scope "repo". Everything else stores the canonical absolute path with
// scope "external". Symlinks resolve safely: a missing file falls back to
// the cleaned absolute path.
func resolveArtifactLocation(rawPath, repoPath string) artifactLocation {
	raw := expandArtifactHome(rawPath)
	canonical := canonicalArtifactPath(absArtifactPath(raw, repoPath))
	if loc, ok := locateRepoArtifact(canonical, repoPath); ok {
		return loc
	}
	return artifactLocation{
		storePath: filepath.ToSlash(canonical),
		absPath:   canonical,
		scope:     "external",
	}
}

// absArtifactPath turns an artifact path into an absolute path, resolving
// relative paths against repoPath (or the working directory when empty).
func absArtifactPath(raw, repoPath string) string {
	if filepath.IsAbs(raw) {
		return cleanAbsPath(raw)
	}
	return filepath.Join(nonEmptyRepoPath(repoPath), raw)
}

func cleanAbsPath(raw string) string {
	a, err := filepath.Abs(raw)
	if err != nil {
		return filepath.Clean(raw)
	}
	return a
}

func nonEmptyRepoPath(repoPath string) string {
	repo := strings.TrimSpace(repoPath)
	if repo != "" {
		return repo
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return cwd
}

// expandArtifactHome replaces a leading ~ with the user's home directory.
func expandArtifactHome(rawPath string) string {
	raw := strings.TrimSpace(rawPath)
	if !strings.HasPrefix(raw, "~") || (len(raw) > 1 && raw[1] != '/' && raw[1] != '\\') {
		return raw
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, raw[1:])
	}
	return raw
}

// canonicalArtifactPath resolves symlinks where possible, walking up parent
// directories until the deepest existing ancestor resolves cleanly via
// filepath.EvalSymlinks, then re-joining the tail path components. This keeps
// not-yet-existing nested files (e.g. <repo>/.fabrik/specs/demo.md) on the
// same canonical prefix as locateRepoArtifact's resolved repo root.
func canonicalArtifactPath(abs string) string {
	abs = filepath.Clean(abs)
	if resolved, err := filepath.EvalSymlinks(abs); err == nil && strings.TrimSpace(resolved) != "" {
		return filepath.Clean(resolved)
	}
	cur := abs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		if resolved, err := filepath.EvalSymlinks(parent); err == nil && strings.TrimSpace(resolved) != "" {
			out := filepath.Clean(resolved)
			for _, part := range tail {
				out = filepath.Join(out, part)
			}
			return out
		}
		cur = parent
	}
}

// locateRepoArtifact returns the repo-relative location of canonical when it
// sits inside repoPath, with scope "repo".
func locateRepoArtifact(canonical, repoPath string) (artifactLocation, bool) {
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return artifactLocation{}, false
	}
	repoAbs, aerr := filepath.Abs(repo)
	if aerr != nil {
		return artifactLocation{}, false
	}
	repoAbs = filepath.Clean(repoAbs)
	repoCanon := repoAbs
	if resolved, err := filepath.EvalSymlinks(repoAbs); err == nil && strings.TrimSpace(resolved) != "" {
		repoCanon = filepath.Clean(resolved)
	}
	if canonical != repoCanon && !strings.HasPrefix(canonical, repoCanon+string(filepath.Separator)) {
		return artifactLocation{}, false
	}
	rel, rerr := filepath.Rel(repoCanon, canonical)
	if rerr != nil {
		return artifactLocation{}, false
	}
	if rel == "." {
		return artifactLocation{storePath: ".", absPath: canonical, scope: "repo"}, true
	}
	if !strings.HasPrefix(rel, "..") {
		return artifactLocation{storePath: filepath.ToSlash(rel), absPath: canonical, scope: "repo"}, true
	}
	return artifactLocation{}, false
}

// deriveArtifactTitle prefers an explicit event title, then the first
// Markdown "# Heading" of an existing .md/.mdx file (bounded 4 KiB read,
// YAML frontmatter skipped), then a humanized filename.
func deriveArtifactTitle(absPath string, meta *canvasacp.ArtifactEvent) string {
	if meta != nil && strings.TrimSpace(meta.Title) != "" {
		return strings.TrimSpace(meta.Title)
	}
	if title, ok := markdownHeadingTitle(absPath); ok {
		return title
	}
	return humanizeArtifactName(filepath.Base(absPath))
}

// markdownHeadingTitle returns the first markdown heading of absPath when it is
// an existing .md/.mdx file (bounded 4 KiB read, YAML frontmatter skipped).
func markdownHeadingTitle(absPath string) (string, bool) {
	lower := strings.ToLower(absPath)
	if absPath == "" || (!strings.HasSuffix(lower, ".md") && !strings.HasSuffix(lower, ".mdx")) {
		return "", false
	}
	data, err := os.ReadFile(absPath) //nolint:gosec // absPath is the recorded artifact location
	if err != nil || len(data) == 0 {
		return "", false
	}
	capped := data
	if len(capped) > 4096 {
		capped = capped[:4096]
	}
	title := firstMarkdownHeading(capped)
	return title, title != ""
}

// firstMarkdownHeading returns the first "# ..." heading text, skipping a
// leading YAML frontmatter block (--- ... ---).
func firstMarkdownHeading(data []byte) string {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		end := -1
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" || strings.TrimSpace(lines[i]) == "..." {
				end = i
				break
			}
		}
		if end >= 0 {
			lines = lines[end+1:]
		} else {
			lines = lines[1:]
		}
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			title := strings.TrimLeft(trimmed, "#")
			title = strings.TrimSpace(title)
			if title != "" {
				return title
			}
		}
	}
	return ""
}

// humanizeArtifactName turns "implementation_plan.md" into
// "Implementation Plan" and "chat-artifacts.md" into "Chat Artifacts".
func humanizeArtifactName(base string) string {
	name := strings.TrimSpace(base)
	if i := strings.LastIndex(name, "."); i > 0 {
		name = name[:i]
	}
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")
	name = strings.ReplaceAll(name, ".", " ")
	words := strings.Fields(name)
	for i, w := range words {
		if w == "" {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	if len(words) == 0 {
		return strings.TrimSpace(base)
	}
	return strings.Join(words, " ")
}

// artifactMimeType infers a viewer mime type from the file extension.
func artifactMimeType(storePath string) string {
	switch strings.ToLower(filepath.Ext(storePath)) {
	case ".md", ".mdx", ".markdown":
		return "text/markdown"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".pdf":
		return "application/pdf"
	case ".json", ".jsonc":
		return "application/json"
	case ".jsonl", ".ndjson":
		return "application/x-ndjson"
	case ".csv":
		return "text/csv"
	case ".tsv":
		return "text/tab-separated-values"
	case ".html", ".htm":
		return "text/html"
	case ".txt":
		return "text/plain"
	default:
		return ""
	}
}

// RecordChatArtifactFromEvent classifies ev, resolves its storage location,
// title and mime type, and upserts it for sessionID. It returns ok=false
// (with no error) when the path is not an artifact. messageID links the row
// to the turn that wrote it: pass the turn's user message id so artifacts
// line up 1:1 with TurnChangesCard.
func RecordChatArtifactFromEvent(
	ctx context.Context,
	sessionID, messageID, repoPath string,
	ev *canvasacp.ArtifactEvent,
) (ChatArtifact, bool, error) {
	if ev == nil || strings.TrimSpace(ev.Path) == "" {
		return ChatArtifact{}, false, nil
	}
	kind := ClassifyArtifactPath(ev.Path, ev)
	if kind == "" {
		return ChatArtifact{}, false, nil
	}
	loc := resolveArtifactLocation(ev.Path, repoPath)
	title := deriveArtifactTitle(loc.absPath, ev)
	summary := strings.TrimSpace(ev.Summary)
	requestFeedback := ev.RequestFeedback
	art, err := canvasstore.UpsertChatArtifact(ctx, canvasstore.UpsertChatArtifactInput{
		SessionID:       strings.TrimSpace(sessionID),
		MessageID:       strings.TrimSpace(messageID),
		Kind:            kind,
		Title:           title,
		Summary:         summary,
		Path:            loc.storePath,
		AbsPath:         loc.absPath,
		Scope:           loc.scope,
		MimeType:        artifactMimeType(loc.storePath),
		RequestFeedback: requestFeedback,
	})
	if err != nil {
		return ChatArtifact{}, false, err
	}
	return art, true, nil
}

// noteTurnArtifact records one streamed artifact event best-effort during a
// turn. messageID is the turn's user message id (known at turn start, matching
// TurnChangesCard), and seen holds store paths already upserted this turn so
// a path revised twice in one turn bumps revision exactly once. A record
// failure never fails the turn.
func noteTurnArtifact(
	ctx context.Context,
	sessionID, messageID, repoPath string,
	seen map[string]struct{},
	ev *canvasacp.ArtifactEvent,
	changed *bool,
) {
	if ev == nil || changed == nil || strings.TrimSpace(ev.Path) == "" {
		return
	}
	if ClassifyArtifactPath(ev.Path, ev) == "" {
		return
	}
	loc := resolveArtifactLocation(ev.Path, repoPath)
	if seen != nil {
		if _, dup := seen[loc.storePath]; dup {
			return
		}
	}
	art, ok, err := RecordChatArtifactFromEvent(context.WithoutCancel(ctx), sessionID, messageID, repoPath, ev)
	if err != nil || !ok {
		return
	}
	if seen != nil {
		seen[art.Path] = struct{}{}
	}
	*changed = true
}

// backfillTurnArtifacts records plan/spec/walkthrough/doc/media files the
// turn changed that never arrived as ev.Artifact (e.g. written via a shell
// script instead of a write tool). It runs after the turn's after snapshot
// exists and is best-effort like the checkpoint itself.
func backfillTurnArtifacts(
	ctx context.Context,
	sessionID, messageID, repoPath string,
	seen map[string]struct{},
	changed *bool,
) {
	if changed == nil {
		return
	}
	baseCtx := context.WithoutCancel(ctx)
	cp, ok, err := canvasstore.GetChatCheckpoint(baseCtx, strings.TrimSpace(sessionID), strings.TrimSpace(messageID))
	if err != nil || !ok {
		return
	}
	beforeSHA := strings.TrimSpace(cp.BeforeSHA)
	afterSHA := strings.TrimSpace(cp.AfterSHA)
	if beforeSHA == "" || afterSHA == "" || beforeSHA == afterSHA {
		return
	}
	repo := strings.TrimSpace(cp.RepoPath)
	if repo == "" {
		repo = strings.TrimSpace(repoPath)
	}
	if repo == "" {
		return
	}
	gctx, cancel := checkpointGitCtx(baseCtx)
	defer cancel()
	files, cerr := checkpoint.Changes(gctx, repo, beforeSHA, afterSHA)
	if cerr != nil || len(files) == 0 {
		return
	}
	resolveRepo := repo
	if root, rerr := checkpoint.Root(gctx, repo); rerr == nil && strings.TrimSpace(root) != "" {
		resolveRepo = strings.TrimSpace(root)
	}
	for _, f := range files {
		raw := strings.TrimSpace(f.Path)
		if raw == "" || strings.EqualFold(strings.TrimSpace(f.Status), "D") {
			continue
		}
		if ClassifyArtifactPath(raw, nil) == "" {
			continue
		}
		loc := resolveArtifactLocation(raw, resolveRepo)
		if seen != nil {
			if _, dup := seen[loc.storePath]; dup {
				continue
			}
		}
		art, ok, rerr := RecordChatArtifactFromEvent(
			context.WithoutCancel(ctx), sessionID, messageID, resolveRepo,
			&canvasacp.ArtifactEvent{Path: raw},
		)
		if rerr != nil || !ok {
			continue
		}
		if seen != nil {
			seen[art.Path] = struct{}{}
		}
		*changed = true
	}
}

// ListChatArtifacts returns a session's artifacts, most recently updated
// first. It never returns nil so bindings always encode a list.
func ListChatArtifacts(sessionID string) ([]ChatArtifact, error) {
	arts, err := canvasstore.ListChatArtifacts(background(), sessionID)
	if err != nil {
		return nil, err
	}
	if arts == nil {
		return []ChatArtifact{}, nil
	}
	return arts, nil
}

// GetChatArtifact returns one artifact strictly scoped to its session.
func GetChatArtifact(sessionID, artifactID string) (ChatArtifact, error) {
	art, ok, err := canvasstore.GetChatArtifact(background(), sessionID, artifactID)
	if err != nil {
		return ChatArtifact{}, err
	}
	if !ok {
		return ChatArtifact{}, fmt.Errorf(
			"fabrik: chat artifact %q not found in session %q",
			strings.TrimSpace(artifactID), strings.TrimSpace(sessionID),
		)
	}
	return art, nil
}
