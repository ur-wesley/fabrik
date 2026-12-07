package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

type (
	WikiBuildOpts          = wiki.BuildOpts
	WikiBuildResult        = wiki.BuildResult
	WikiBuildProgressEvent = wiki.BuildProgressEvent
	WikiStatusResult       = wiki.StatusResult
	WikiManifest           = wiki.Manifest
	WikiPageContent        = wiki.PageContent
	WikiSearchResult       = wiki.SearchResult
	WikiAskResult          = wiki.AskResult
)

//nolint:gochecknoglobals // build progress state is intentionally process-wide and mutex-guarded.
var (
	wikiProgressMu      sync.RWMutex
	wikiProgressEmitter func(event string, data any)
	activeWikiBuildsMu  sync.Mutex
	activeWikiBuilds    = map[string]context.CancelFunc{}
)

// SetWikiProgressEmitter wires Wails event emission for live wiki build progress.
func SetWikiProgressEmitter(emit func(event string, data any)) {
	wikiProgressMu.Lock()
	wikiProgressEmitter = emit
	wikiProgressMu.Unlock()
}

func emitWikiProgress(ev WikiBuildProgressEvent) {
	recordWikiProgress(ev)
	wikiProgressMu.RLock()
	fn := wikiProgressEmitter
	wikiProgressMu.RUnlock()
	if fn != nil {
		fn("wiki-build-progress", ev)
	}
}

type acpWikiSynthesizer struct {
	provider string
	model    string
}

func newACPWikiSynthesizer(ctx context.Context, provider, model string) *acpWikiSynthesizer {
	p, m := resolveQueueProviderAndModel(ctx, provider, model)
	return &acpWikiSynthesizer{provider: p, model: m}
}

func (s *acpWikiSynthesizer) Name() string {
	if s.model != "" {
		return "acp:" + s.provider + "/" + s.model
	}
	return "acp:" + s.provider
}

func (s *acpWikiSynthesizer) Available(ctx context.Context) bool {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return true
	}
	if err := ensureProviderEnabled(ctx, s.provider); err != nil {
		return false
	}
	for _, disc := range DiscoverACPContext(ctx) {
		if disc.Provider == s.provider {
			return disc.Installed && disc.Enabled
		}
	}
	return false
}

func (s *acpWikiSynthesizer) PlanOutline(ctx context.Context, req wiki.OutlinePlanRequest) (*wiki.OutlinePlan, error) {
	prompt := buildWikiOutlinePrompt(req)
	raw, err := s.runReadOnlyPrompt(ctx, req.RepoPath, prompt, req.OnActivity)
	if err != nil {
		return nil, err
	}
	return parseWikiOutlineJSON(raw)
}

func (s *acpWikiSynthesizer) SynthesizePage(ctx context.Context, req wiki.PageSynthesisRequest) (string, error) {
	prompt := buildWikiSynthesisPrompt(req)
	if strings.TrimSpace(req.CurrentBody) != "" {
		prompt = buildWikiEditPrompt(req)
	}
	return s.runReadOnlyPrompt(ctx, req.RepoPath, prompt, req.OnActivity)
}

func (s *acpWikiSynthesizer) AnswerQuestion(ctx context.Context, req wiki.AskRequest) (string, error) {
	prompt := buildWikiAskPrompt(req)
	return s.runReadOnlyPrompt(ctx, req.RepoPath, prompt, nil)
}

func (s *acpWikiSynthesizer) runReadOnlyPrompt(
	ctx context.Context,
	repoPath, prompt string,
	onActivity func(string),
) (string, error) {
	boardID := "wiki"
	if base := strings.TrimSpace(filepath.Base(repoPath)); base != "" && base != "." &&
		base != string(filepath.Separator) {
		boardID = "wiki:" + base
	}
	return runReadOnlyACPPrompt(ctx, s.provider, s.model, boardID, "wiki-writer", repoPath, prompt, onActivity)
}

// runReadOnlyACPPrompt runs one headless, read-only prompt on an ACP provider
// and returns the collected assistant text.
func runReadOnlyACPPrompt(
	ctx context.Context,
	provider, model, boardID, agent, repoPath, prompt string,
	onActivity func(string),
) (string, error) {
	prov, err := providerFor(ctx, provider, model)
	if err != nil {
		return "", err
	}
	handle, err := prov.StartSession(ctx, boardID, model, nil)
	if err != nil {
		return "", err
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort cleanup: release provider session map entry when wiki prompt ends
		prov.Cancel(handle)
	}()
	handle.RepoPath = repoPath
	handle.Agent = agent
	handle.AccessMode = canvasstore.AccessModeReadOnly
	ch, err := prov.Send(ctx, handle, prompt)
	if err != nil {
		return "", err
	}
	//nolint:errcheck // optional interface: nil interactive simply skips headless control replies.
	interactive, _ := prov.(canvasacp.InteractiveProvider)
	collector := newWikiStreamCollector(repoPath, onActivity)
	var streamErr error
	for ev := range ch {
		if ctx.Err() != nil {
			break
		}
		if handled, qerr := handleHeadlessQueueControlEvent(ctx, interactive, handle, ev, canvasstore.QueueJob{}); handled {
			if qerr != nil && streamErr == nil {
				streamErr = qerr
			}
			continue
		}
		collector.add(ev)
		switch ev.Kind {
		case canvasacp.EventKindError:
			if streamErr == nil {
				detail := strings.TrimSpace(ev.Detail)
				if detail == "" {
					detail = strings.TrimSpace(ev.Title)
				}
				if detail != "" {
					streamErr = fmt.Errorf("%s", detail)
				}
			}
		}
	}
	if streamErr != nil {
		return "", streamErr
	}
	return collector.text(), nil
}

// wikiStreamActivityMaxRunes bounds one forwarded tool line in the build panel.
const wikiStreamActivityMaxRunes = 80

// wikiStreamCollector folds one provider event stream into the final reply text
// and a short, human-readable activity feed. Reasoning deltas are dropped on
// purpose: they are noise for the build panel.
//
// Providers such as opencode emit one text segment per assistant turn, with tool
// calls in between. The turns are joined by a blank line so the page's `# Title`
// starts a line instead of being glued onto the previous turn's last sentence.
type wikiStreamCollector struct {
	onActivity   func(string)
	repoPath     string
	lastActivity string
	textBuf      strings.Builder
	breakPending bool
}

func newWikiStreamCollector(repoPath string, onActivity func(string)) *wikiStreamCollector {
	return &wikiStreamCollector{repoPath: repoPath, onActivity: onActivity}
}

func (c *wikiStreamCollector) add(ev canvasacp.PatchEvent) {
	if ev.Kind != canvasacp.EventKindText && ev.Kind != canvasacp.EventKindThinking {
		c.breakPending = true
	}
	switch ev.Kind {
	case canvasacp.EventKindText:
		// Providers put assistant text in Reply; Detail is only a legacy fallback.
		chunk := ev.Reply
		if chunk == "" {
			chunk = ev.Detail
		}
		if chunk == "" {
			return
		}
		if c.breakPending {
			c.separateTurn()
			c.breakPending = false
		}
		c.textBuf.WriteString(chunk)
	case canvasacp.EventKindToolStart:
		c.forward(wikiToolActivityLine(c.repoPath, ev))
	case canvasacp.EventKindActivity:
		// Only cancellation notices surface here; generic usage and "Step finished" lines are noise.
		if isWikiCancellationNotice(ev) {
			c.forward(strings.TrimSpace(ev.Title))
		}
	}
}

// separateTurn starts a new paragraph unless the text is empty or already ends in a blank line.
func (c *wikiStreamCollector) separateTurn() {
	cur := c.textBuf.String()
	switch {
	case cur == "", strings.HasSuffix(cur, "\n\n"):
	case strings.HasSuffix(cur, "\n"):
		c.textBuf.WriteString("\n")
	default:
		c.textBuf.WriteString("\n\n")
	}
}

func isWikiCancellationNotice(ev canvasacp.PatchEvent) bool {
	return strings.EqualFold(strings.TrimSpace(ev.Status), "cancelled") ||
		strings.EqualFold(strings.TrimSpace(ev.Title), "cancelled")
}

func (c *wikiStreamCollector) text() string {
	return strings.TrimSpace(c.textBuf.String())
}

func (c *wikiStreamCollector) forward(line string) {
	if c.onActivity == nil || line == "" || line == c.lastActivity {
		return
	}
	c.lastActivity = line
	c.onActivity(line)
}

//nolint:gochecknoglobals // tool key tables are intentionally package-level and read-only.
var (
	wikiToolPathKeys   = []string{"path", "filePath", "file_path", "filepath", "file", "target"}
	wikiToolSearchKeys = []string{"pattern", "query", "regex", "search"}
	wikiToolOtherKeys  = []string{"command", "cmd", "url", "description", "name", "symbol", "slug", "prompt"}
	wikiReadTools      = map[string]bool{
		"read": true, "view": true, "cat": true, "open": true, "readfile": true, "read_file": true,
	}
	wikiSearchTools = map[string]bool{
		"grep": true, "search": true, "glob": true, "find": true, "rg": true, "codesearch": true,
	}
)

// wikiToolActivityLine renders a tool start for the build panel: `Reading <repo-relative path>`,
// `Searching "<pattern>"`, or `<Tool> <argument>`. JSON tool input is parsed for its path,
// pattern or command and the repo root is stripped from paths. A tool without detail renders
// as an empty string (dropped) rather than a bare label.
func wikiToolActivityLine(repoPath string, ev canvasacp.PatchEvent) string {
	label := strings.TrimSpace(ev.Title)
	if label == "" {
		label = strings.TrimSpace(ev.Tool)
	}
	detail := strings.TrimSpace(ev.Detail)
	if label == "" || detail == "" {
		return ""
	}
	key := strings.ToLower(label)
	var in map[string]any
	if strings.HasPrefix(detail, "{") && json.Unmarshal([]byte(detail), &in) == nil {
		switch {
		case wikiReadTools[key]:
			if p := wikiToolString(in, wikiToolPathKeys); p != "" {
				return "Reading " + wikiClipActivity(wikiRelPath(repoPath, p))
			}
		case wikiSearchTools[key]:
			if q := wikiToolString(in, wikiToolSearchKeys); q != "" {
				return "Searching " + strconv.Quote(wikiClipActivity(q))
			}
			if p := wikiToolString(in, wikiToolPathKeys); p != "" {
				return "Searching " + wikiClipActivity(wikiRelPath(repoPath, p))
			}
		}
		for _, keys := range [][]string{wikiToolPathKeys, wikiToolSearchKeys, wikiToolOtherKeys} {
			if v := wikiToolString(in, keys); v != "" {
				return wikiToolTitle(label) + " " + wikiClipActivity(wikiRelPath(repoPath, firstLine(v)))
			}
		}
	}
	arg := wikiClipActivity(wikiRelPath(repoPath, firstLine(detail)))
	if wikiReadTools[key] {
		return "Reading " + arg
	}
	return wikiToolTitle(label) + " " + arg
}

// wikiToolString returns the first non-empty string value among keys.
func wikiToolString(in map[string]any, keys []string) string {
	for _, k := range keys {
		if v, ok := in[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// wikiToolTitle upper-cases the first letter of a tool label.
func wikiToolTitle(label string) string {
	r := []rune(label)
	if len(r) == 0 {
		return label
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func wikiClipActivity(s string) string {
	if runes := []rune(s); len(runes) > wikiStreamActivityMaxRunes {
		return string(runes[:wikiStreamActivityMaxRunes])
	}
	return s
}

// wikiRelPath strips the repo root from an absolute path (either slash style, any drive-letter case) and
// returns it with forward slashes. Other values come back unchanged apart from slash style.
func wikiRelPath(repoPath, p string) string {
	slashed := strings.ReplaceAll(p, `\`, "/")
	root := strings.TrimRight(strings.ReplaceAll(repoPath, `\`, "/"), "/")
	if root != "" && len(slashed) > len(root) &&
		strings.EqualFold(slashed[:len(root)], root) && slashed[len(root)] == '/' {
		return slashed[len(root)+1:]
	}
	if strings.ContainsAny(p, `\`) {
		return slashed
	}
	return p
}

// subsystemDigest is the digest form of one repo subsystem for outline prompts.
type subsystemDigest struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Doc        string   `json:"doc,omitempty"`
	Files      []string `json:"files"`
	TopSymbols []string `json:"top_symbols,omitempty"`
	DependsOn  []string `json:"depends_on,omitempty"`
	FileCount  int      `json:"file_count"`
}

// capabilityDigest is the digest form of one repo capability for outline prompts.
type capabilityDigest struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
}

// outlineDigests builds subsystem and capability digests for outline prompts.
func outlineDigests(facts *wiki.RepoFacts) ([]subsystemDigest, []capabilityDigest) {
	subs := make([]subsystemDigest, 0, len(facts.Subsystems))
	for _, s := range facts.Subsystems {
		d := subsystemDigest{
			ID:        s.ID,
			Title:     s.Title,
			FileCount: len(s.Files),
			Files:     firstStrings(s.Files, 8),
			Doc:       firstLine(s.DocComment),
			DependsOn: s.DependsOn,
		}
		for i, sym := range s.KeySymbols {
			if i >= 6 {
				break
			}
			d.TopSymbols = append(d.TopSymbols, sym.Name)
		}
		subs = append(subs, d)
	}
	caps := make([]capabilityDigest, 0, len(facts.Capabilities))
	for i, c := range facts.Capabilities {
		if i >= 20 {
			break
		}
		caps = append(caps, capabilityDigest{Name: c.Name, Category: c.Category, Description: c.Description})
	}
	return subs, caps
}

func buildWikiOutlinePrompt(req wiki.OutlinePlanRequest) string {
	if len(req.Uncovered) > 0 {
		return buildWikiOutlineExtendPrompt(req)
	}
	facts := req.Facts
	if facts == nil {
		facts = &wiki.RepoFacts{}
	}

	subs, caps := outlineDigests(facts)
	digest := map[string]any{
		"repo_name":      req.RepoName,
		"readme_excerpt": wikiReadmeExcerpt(req.RepoPath, facts.RepoSummary),
		"key_files":      facts.KeyFiles,
		"capabilities":   caps,
		"subsystems":     subs,
	}
	digestJSON, merr := json.MarshalIndent(digest, "", "  ")
	if merr != nil {
		digestJSON = []byte("{}")
	}

	var b strings.Builder
	b.WriteString("You are planning a code wiki for `" + req.RepoName + "`: " +
		"a numbered tree of topics, each with child pages. " +
		"Organize by what the system does (features, subsystems, data flow), not by folder statistics.\n")
	if req.RepairHint != "" {
		b.WriteString("Your previous answer was rejected: " + req.RepairHint + ". Return corrected JSON.\n")
	}
	b.WriteString("Inspect key files if needed, then return ONLY valid JSON matching this schema. " +
		"The first page must be slug `index`. " +
		"`kind` is one of index|getting-started|architecture|section|subsystem|development|topic.\n")
	b.WriteString("```json\n{\n")
	b.WriteString("  \"repo_summary\": \"1-2 sentence accurate summary\",\n")
	b.WriteString("  \"pages\": [\n")
	b.WriteString("    {\"slug\": \"index\", \"parent_slug\": \"\", \"title\": \"Overview\", \"kind\": \"index\", " +
		"\"summary\": \"...\", \"source_files\": [\"README.md\"], " +
		"\"focus_questions\": [\"What does the system do?\"]},\n")
	b.WriteString("    {\"slug\": \"canvas-boards\", \"parent_slug\": \"\", \"title\": \"Canvas Boards\", " +
		"\"kind\": \"section\", \"summary\": \"...\", \"source_files\": [\"cli/canvasapi/wiki.go\"], " +
		"\"focus_questions\": [\"How do canvas boards store and patch state?\"]},\n")
	b.WriteString("    {\"slug\": \"canvas-boards/patch-protocol\", \"parent_slug\": \"canvas-boards\", " +
		"\"title\": \"Patch Protocol\", \"kind\": \"subsystem\", \"summary\": \"...\", " +
		"\"source_files\": [\"cli/internal/canvasacp/patch.go\"], " +
		"\"focus_questions\": [\"How are patches applied?\"]}\n")
	b.WriteString("  ]\n}\n```\n")
	b.WriteString("Rules:\n")
	b.WriteString("1. Produce 15–40 pages in total: 6–10 top-level topics, each with 2–6 child pages. " +
		"Order: Overview → Architecture → the major systems in order of importance → Development last.\n")
	b.WriteString("2. Topics are cross-cutting systems and features, which may span folders " +
		"(for example, a frontend store plus the backend API for the same feature). Do not mirror the directory tree.\n")
	b.WriteString("3. Titles are 1–5 words, specific, and unique across the whole wiki. " +
		"Name capabilities, concepts and flows (\"Patch Protocol\", \"Workflow Scheduling\"). " +
		"Never use a bare folder name as a title (Lib, Types, Internal, Stores), and never make pages for " +
		"container folders (internal, lib, src, pkg, types, utils, components, common, shared).\n")
	b.WriteString("4. Every page lists 3–15 real `source_files` from the digest; never invent paths. " +
		"Other real files (README.md, config files, docs) are fine once you have verified they exist.\n")
	b.WriteString("5. `summary` = one sentence on what the reader learns.\n")
	b.WriteString("6. Mix system pages with user-facing topic pages. " +
		"Include user-facing topic pages that name what a user does, such as \"Using the Thinking Canvas\", " +
		"\"Generating a Wiki\" or \"Configuring Providers\", next to the system pages " +
		"(Architecture, Store Landscape, Patch Protocol). Topic pages keep concept titles and each one covers " +
		"a feature end to end: the commands, screens and settings a user meets, then the code behind them.\n")
	b.WriteString("7. Output JSON only.\n\n")
	b.WriteString("## Repository Facts (digest)\n```json\n" + string(digestJSON) + "\n```\n")
	return b.String()
}

// wikiReadmeExcerpt returns up to 1500 characters of the README, or the fallback summary when none exists.
func wikiReadmeExcerpt(repoPath, fallback string) string {
	text := fallback
	for _, name := range []string{"README.md", "readme.md", "README.MD"} {
		//nolint:gosec // G304: fixed filenames joined to the linked repo root.
		if raw, err := os.ReadFile(filepath.Join(repoPath, name)); err == nil {
			text = string(raw)
			break
		}
	}
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > 1500 {
		runes = runes[:1500]
	}
	return string(runes)
}

func firstStrings(in []string, n int) []string {
	if len(in) > n {
		return in[:n]
	}
	return in
}

// firstLine returns the first non-empty line of a doc comment.
func firstLine(doc string) string {
	for _, line := range strings.Split(doc, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return ""
}

func parseWikiOutlineJSON(raw string) (*wiki.OutlinePlan, error) {
	clean := strings.TrimSpace(raw)
	if start := strings.Index(clean, "{"); start >= 0 {
		if end := strings.LastIndex(clean, "}"); end > start {
			clean = clean[start : end+1]
		}
	}
	var plan wiki.OutlinePlan
	if err := json.Unmarshal([]byte(clean), &plan); err != nil {
		return nil, fmt.Errorf("%w: %w", wiki.ErrOutlineParse, err)
	}
	return &plan, nil
}

// maxPromptSourceFiles and maxPromptSiblings bound the page writer prompt size.
const (
	maxPromptSourceFiles = 25
	maxPromptSiblings    = 12
)

// wikiStyleContract is the readability contract shared by the page and edit prompts. The readability gate in
// internal/wiki enforces the numeric limits.
const wikiStyleContract = "   - Use plain words and short sentences: at most 35 words per sentence, 22 on average.\n" +
	"   - One idea per paragraph, at most 3-4 sentences and 90 words.\n" +
	"   - Open each `##` section with one plain sentence saying what it covers.\n" +
	"   - Put any 3+ commands, options, files, routes or controls in a bullet list or a table," +
	" never in inline prose (the closing `Sources:` line is exempt).\n" +
	"   - Use code identifiers in backticks only where they help the reader.\n" +
	"   - Avoid em dashes (the checker allows at most 3 per page)." +
	" No filler, no marketing words (seamless, robust, leverage, comprehensive, powerful, crucial)," +
	" no restating the heading.\n" +
	"   - Prefer \"you\" for user-facing steps.\n" +
	"   - Use Mermaid only when it clarifies a flow.\n"

func buildWikiSynthesisPrompt(req wiki.PageSynthesisRequest) string {
	page := req.Page
	var b strings.Builder
	b.WriteString("Write one page of a code wiki for `" + req.RepoName + "`. " +
		"Readers are engineers and users new to the codebase. Make the page detailed and descriptive: " +
		"explain what the feature does for the user first, then how the code makes that happen.\n\n")

	writeSynthesisPageContext(&b, req, page)
	writeSynthesisReading(&b, req, page)
	writeSynthesisContract(&b, page, req.RetryFeedback)
	return b.String()
}

// writeSynthesisPageContext renders the page-context section (title, family, questions).
func writeSynthesisPageContext(b *strings.Builder, req wiki.PageSynthesisRequest, page wiki.PageSpec) {
	b.WriteString("## Page context\n\n")
	b.WriteString("- Title: " + page.Title + "\n")
	b.WriteString("- Output file: `" + page.RelPath + "` (kind `" + page.Kind + "`)\n")
	if page.Summary != "" {
		b.WriteString("- Goal: " + page.Summary + "\n")
	}
	if parent := findWikiSpec(req.Outline, page.ParentSlug); parent != nil {
		b.WriteString("- Parent: [" + parent.Title + "](" + wiki.RelLink(page.RelPath, parent.RelPath) + ")\n")
	}
	var siblings, children []wiki.PageSpec
	for _, sp := range req.Outline {
		if sp.Slug != page.Slug && sp.ParentSlug == page.ParentSlug {
			siblings = append(siblings, sp)
		}
		if sp.Slug != page.Slug && sp.ParentSlug == page.Slug {
			children = append(children, sp)
		}
	}
	if len(siblings) > 0 {
		b.WriteString("- Sibling pages:\n")
		for i, sp := range siblings {
			if i == maxPromptSiblings {
				break
			}
			b.WriteString("  - [" + sp.Title + "](" + wiki.RelLink(page.RelPath, sp.RelPath) + ")\n")
		}
	}
	if len(children) > 0 {
		b.WriteString("- Child pages:\n")
		for _, sp := range children {
			b.WriteString("  - [" + sp.Title + "](" + wiki.RelLink(page.RelPath, sp.RelPath) + ")\n")
		}
	}
	if len(page.FocusQuestions) > 0 {
		b.WriteString("- Key questions this page must answer:\n")
		for _, q := range page.FocusQuestions {
			b.WriteString("  - " + q + "\n")
		}
	}
}

// writeSynthesisReading renders the required-reading section (source files, symbols).
func writeSynthesisReading(b *strings.Builder, req wiki.PageSynthesisRequest, page wiki.PageSpec) {
	b.WriteString("\n## Required reading\n\n")
	b.WriteString("Read every file below with your file tools before writing. Do not write from memory.\n\n")
	if len(page.SourceFiles) > 0 {
		b.WriteString("Source files:\n")
		for i, sf := range page.SourceFiles {
			if i == maxPromptSourceFiles {
				b.WriteString("- (" + strconv.Itoa(len(page.SourceFiles)-maxPromptSourceFiles) + " more files omitted)\n")
				break
			}
			if n, ok := countWikiFileLines(req.RepoPath, sf); ok {
				b.WriteString("- `" + sf + "` (" + strconv.Itoa(n) + " lines)\n")
			} else {
				b.WriteString("- `" + sf + "`\n")
			}
		}
	}
	if len(req.Symbols) > 0 {
		b.WriteString("\nKey symbols (`path:start-end`):\n")
		for _, s := range req.Symbols {
			loc := fmt.Sprintf("%s:%d", s.Path, s.Line)
			if s.EndLine > s.Line {
				loc = fmt.Sprintf("%s:%d-%d", s.Path, s.Line, s.EndLine)
			}
			line := "- `" + s.Name + "` (" + s.Kind + ") at `" + loc + "`"
			if s.Signature != "" {
				line += ": `" + s.Signature + "`"
			}
			b.WriteString(line + "\n")
		}
	}
}

// writeSynthesisContract renders the format-contract section.
func writeSynthesisContract(b *strings.Builder, page wiki.PageSpec, retryFeedback string) {
	b.WriteString("\n## Format contract\n\n")
	b.WriteString("Follow this structure exactly:\n\n")
	b.WriteString("1. Start with `# " + page.Title + "`, then a **purpose & scope** paragraph of 2–4 sentences " +
		"that says what this page covers and cross-links related pages " +
		"in the form \"For X, see [Y](link)\", using the relative links above.\n")
	b.WriteString("2. `## Overview`: what the feature does for the user and where they meet it. " +
		"Lead with user-facing behaviour. Name the real CLI commands with example invocations, " +
		"the GUI screens and controls, the MCP tools and the config keys involved. " +
		"Name only commands, screens, tools and keys you verified in the code you read; never invent them.\n")
	b.WriteString("3. `## How it works`: the architecture and the code behind the behaviour. " +
		"Include at least one `mermaid` diagram whose nodes are real identifiers (types, functions, files) " +
		"from the code, then explain the lifecycle and data flow in prose: " +
		"what calls what, data shapes, design decisions.\n")
	b.WriteString("4. Further `##` sections for sub-features, configuration and edge cases. " +
		"Use tables where they help (options, commands, states, " +
		"components: `Component | Location | Responsibility`).\n")
	b.WriteString("5. End EVERY `##` section with a `Sources:` line such as " +
		"`Sources: [path:L12-L48](path#L12-L48), [other/file.go:L3-L9](other/file.go#L3-L9)`, " +
		"using repo-relative paths and line ranges that exist. " +
		"Cite at least 3 distinct, valid locations across the page.\n")
	b.WriteString("6. Length: 700–1,800 words of substance. " +
		"Prefer concrete names, values and examples over file inventories or generic filler.\n")
	b.WriteString("7. Style contract (the page is rejected or retried when it breaks this):\n")
	b.WriteString(wikiStyleContract)
	b.WriteString("8. No YAML frontmatter, no provenance banner, " +
		"no \"Relevant source files\" list (the reader renders that itself).\n")
	b.WriteString("9. Output ONLY the Markdown page, beginning with the `# " + page.Title + "` line. " +
		"No preamble about reading files, no sign-off lines such as \"Done:\" or \"Next:\", " +
		"no closing offers, and no brand or product names other than this repository's own.\n")

	if retryFeedback != "" {
		b.WriteString("\nYour previous attempt was rejected: " + retryFeedback + ". Fix that.\n")
	}
}

func findWikiSpec(specs []wiki.PageSpec, slug string) *wiki.PageSpec {
	if slug == "" {
		return nil
	}
	for i := range specs {
		if specs[i].Slug == slug {
			return &specs[i]
		}
	}
	return nil
}

// countWikiFileLines returns the line count of a repo-relative file, or false when it cannot be read.
func countWikiFileLines(repoPath, rel string) (int, bool) {
	//nolint:gosec // G304: rel comes from our own wiki manifest, joined to the linked repo root.
	data, err := os.ReadFile(filepath.Join(repoPath, filepath.FromSlash(rel)))
	if err != nil {
		return 0, false
	}
	n := strings.Count(string(data), "\n")
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n, true
}

func buildWikiAskPrompt(req wiki.AskRequest) string {
	var b strings.Builder
	b.WriteString("Answer the user's question about `" + req.RepoName + "` using ONLY the grounded wiki excerpts " +
		"and code graph context below (plus `graph_smart` / file reads if needed).\n")
	b.WriteString("Cite exact wiki pages (`slug#anchor`) and source files (`path:line`). " +
		"Explain *what can be done and how* clearly. " +
		"Answer directly, with no preamble and no \"Done:\" / \"Next:\" footer.\n\n")
	b.WriteString("Question: " + req.Question + "\n\n")
	if len(req.Excerpts) > 0 {
		b.WriteString("## Relevant Wiki Excerpts\n\n")
		for _, ex := range req.Excerpts {
			b.WriteString(ex + "\n\n")
		}
	}
	if req.GraphSmart != nil && len(req.GraphSmart.Nodes) > 0 {
		raw, rerr := json.Marshal(req.GraphSmart.Nodes)
		if rerr != nil {
			raw = []byte("[]")
		}
		b.WriteString("## Code Graph Nodes\n```json\n" + string(raw) + "\n```\n")
	}
	return b.String()
}

// WikiStatus checks freshness of a repo's wiki.
func WikiStatus(repoPath, outDir string) (WikiStatusResult, error) {
	return wiki.CheckStatus(background(), exec.OSRunner{}, repoPath, outDir)
}

// WikiList returns the repo wiki manifest with live staleness flags.
func WikiList(repoPath, outDir string) (WikiManifest, error) {
	return wiki.ListManifest(background(), exec.OSRunner{}, repoPath, outDir)
}

// WikiRead reads one wiki page (or `llms` / `llms-full`).
func WikiRead(repoPath, outDir, slug string) (WikiPageContent, error) {
	return wiki.ReadPage(background(), exec.OSRunner{}, repoPath, outDir, slug)
}

// WikiSearch runs fuzzy FTS5 + 3-gram search across the repo wiki.
func WikiSearch(repoPath, outDir, query string, limit int) (WikiSearchResult, error) {
	return wiki.Search(background(), repoPath, outDir, query, limit)
}

// WikiBuild builds or incrementally refreshes the repo wiki using deterministic or ACP AI synthesis. Every build is
// a run: it gets a run id, is listed in the run registry while it works, and emits `wiki-build-progress` events
// under that id, so other windows see it. The synchronous result is still returned.
func WikiBuild(ctx context.Context, opts WikiBuildOpts) (WikiBuildResult, error) {
	if opts.RunID == "" {
		opts.RunID = newWikiRunID()
	}
	// A quick build is cancellable by its run id, like an async one: WikiCancelBuild finds this cancel func.
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	activeWikiBuildsMu.Lock()
	activeWikiBuilds[opts.RunID] = cancelRun
	activeWikiBuildsMu.Unlock()
	defer func() {
		activeWikiBuildsMu.Lock()
		delete(activeWikiBuilds, opts.RunID)
		activeWikiBuildsMu.Unlock()
	}()
	synth := newACPWikiSynthesizer(runCtx, opts.Provider, opts.Model)
	opts.Provider = synth.provider
	opts.Model = synth.model
	emit := opts.Progress
	if emit == nil {
		emit = emitWikiProgress
	}
	var terminal atomic.Bool
	opts.Progress = func(ev WikiBuildProgressEvent) {
		switch ev.Stage {
		case "done", "error", "cancelled":
			terminal.Store(true)
		}
		emit(ev)
	}
	repo := opts.RepoPath
	if root, err := resolveWikiRepoCtx(runCtx, opts.RepoPath); err == nil {
		repo = root
	}
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = "auto"
	}
	registerWikiRun(WikiBuildSnapshot{
		RepoPath:  repo,
		RunID:     opts.RunID,
		Mode:      mode,
		Provider:  synth.provider,
		Model:     synth.model,
		Stage:     "graph",
		StartedAt: time.Now(),
	})
	defer forgetWikiRun(opts.RunID)
	opts.Progress(WikiBuildProgressEvent{
		RunID:    opts.RunID,
		RepoPath: repo,
		Stage:    "graph",
		Mode:     mode,
		Provider: synth.provider,
		Model:    synth.model,
		Activity: "Starting wiki build…",
	})
	res, err := wiki.Build(runCtx, exec.OSRunner{}, opts, synth)
	if err != nil && !terminal.Load() {
		// The builder reports its own failures; this covers a failure before its first event.
		ev := WikiBuildProgressEvent{
			RunID:    opts.RunID,
			RepoPath: repo,
			Stage:    "error",
			Mode:     mode,
			Provider: synth.provider,
			Model:    synth.model,
			Error:    err.Error(),
		}
		if errors.Is(err, context.Canceled) {
			ev.Stage = "cancelled"
			ev.Error = ""
		}
		opts.Progress(ev)
	}
	return res, err
}

// resolveWikiRepoCtx locates the repository root for a wiki build, bounding the
// git lookups with ctx. It mirrors wiki.ResolveRepo but takes a context.
func resolveWikiRepoCtx(ctx context.Context, repoPath string) (string, error) {
	start := strings.TrimSpace(repoPath)
	if start == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		start = cwd
	}
	if root, ok := store.RepoRootContext(ctx, start); ok {
		return root, nil
	}
	return filepath.Abs(start)
}

// WikiStartBuild validates options and launches an async wiki build emitting `wiki-build-progress` events.
func WikiStartBuild(opts WikiBuildOpts) (string, error) {
	root, err := wiki.ResolveRepo(opts.RepoPath)
	if err != nil {
		return "", err
	}
	opts.RepoPath = root
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = "ai"
	}
	opts.Mode = mode
	if !opts.SiteSet {
		opts.Site = true
		opts.SiteSet = true
	}

	synth := newACPWikiSynthesizer(background(), opts.Provider, opts.Model)
	opts.Provider = synth.provider
	opts.Model = synth.model
	if mode == "ai" && !synth.Available(background()) {
		return "", fmt.Errorf(
			"provider %q is not installed or enabled (configure it in Settings -> Providers)",
			synth.provider,
		)
	}

	runID := fmt.Sprintf("wiki-%d", time.Now().UnixNano())
	opts.RunID = runID
	opts.Progress = emitWikiProgress

	runCtx, cancel := context.WithCancel(context.Background())
	activeWikiBuildsMu.Lock()
	activeWikiBuilds[runID] = cancel
	activeWikiBuildsMu.Unlock()
	registerWikiRun(WikiBuildSnapshot{
		RepoPath:  root,
		RunID:     runID,
		Mode:      mode,
		Provider:  opts.Provider,
		Model:     opts.Model,
		Stage:     "graph",
		StartedAt: time.Now(),
	})

	go func() {
		defer func() {
			cancel()
			activeWikiBuildsMu.Lock()
			delete(activeWikiBuilds, runID)
			activeWikiBuildsMu.Unlock()
			forgetWikiRun(runID)
		}()
		_, berr := wiki.Build(runCtx, exec.OSRunner{}, opts, synth)
		if berr != nil && !errors.Is(berr, context.Canceled) {
			emitWikiProgress(WikiBuildProgressEvent{
				RunID:    runID,
				RepoPath: root,
				Stage:    "error",
				Provider: opts.Provider,
				Model:    opts.Model,
				Error:    berr.Error(),
			})
		}
	}()

	return runID, nil
}

// WikiCancelBuild cancels an in-flight async wiki build.
func WikiCancelBuild(runID string) error {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return errors.New("fabrik: wiki run_id required")
	}
	activeWikiBuildsMu.Lock()
	cancel, ok := activeWikiBuilds[runID]
	activeWikiBuildsMu.Unlock()
	if ok && cancel != nil {
		cancel()
	}
	return nil
}

// WikiAsk answers a question grounded in the wiki + code graph.
func WikiAsk(ctx context.Context, repoPath, outDir, question, provider, model string) (WikiAskResult, error) {
	synth := newACPWikiSynthesizer(ctx, provider, model)
	return wiki.Ask(ctx, exec.OSRunner{}, repoPath, outDir, question, synth)
}

// WikiExportSite exports the standalone GitBook-style static site bundle.
func WikiExportSite(repoPath, outDir, siteDir string) (string, error) {
	return wikiExportSiteCtx(background(), repoPath, outDir, siteDir)
}

// wikiExportSiteCtx exports the static site bound to ctx.
func wikiExportSiteCtx(ctx context.Context, repoPath, outDir, siteDir string) (string, error) {
	return wiki.ExportSiteFromRepo(ctx, exec.OSRunner{}, repoPath, outDir, siteDir)
}

// WikiServeSite serves the GitBook-style wiki over HTTP until ctx is cancelled.
func WikiServeSite(ctx context.Context, repoPath, outDir, addr, provider, model string, onListen func(string)) error {
	synth := newACPWikiSynthesizer(ctx, provider, model)
	return wiki.ServeSite(ctx, wiki.ServeOpts{
		RepoPath: repoPath,
		OutDir:   outDir,
		Addr:     addr,
		Synth:    synth,
		Runner:   exec.OSRunner{},
	}, onListen)
}
