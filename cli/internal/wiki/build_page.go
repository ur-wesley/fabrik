package wiki

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

// pageOutcome is what one page worker produced. Nothing is written to disk until every worker finished.
type pageOutcome struct {
	content string
	status  string
	warn    string
	record  PageRecord
	written bool
	failed  bool
}

// pageBuilder holds the read-only inputs shared by the per-page workers.
type pageBuilder struct {
	ctx        context.Context
	runner     exec.Runner
	synth      Synthesizer
	completed  *atomic.Int64
	missing    map[string]bool
	emit       func(stage string, total, done int, slug, title, activity string, err error)
	emitEvent  func(BuildProgressEvent)
	facts      *RepoFacts
	prevBySlug map[string]PageRecord
	outDir     string
	prevGen    string
	generator  string
	root       string
	prov       Provenance
	specs      []PageSpec
	opts       BuildOpts
	useAI      bool
}

func isAIGenerator(g string) bool {
	g = strings.TrimSpace(g)
	return g != "" && g != "deterministic"
}

func manifestHasAIPages(m Manifest) bool {
	for _, p := range m.Pages {
		g := p.Generator
		if g == "" {
			g = m.Provenance.Generator
		}
		if isAIGenerator(g) {
			return true
		}
	}
	return false
}

func pageName(sp PageSpec) string {
	if strings.TrimSpace(sp.Title) != "" {
		return sp.Title
	}
	return sp.Slug
}

func (b *pageBuilder) finish(sp PageSpec, out pageOutcome, activity string) pageOutcome {
	done := int(b.completed.Add(1))
	ev := BuildProgressEvent{
		Stage: "writing", TotalPages: len(b.specs), CompletedPages: done,
		CurrentSlug: sp.Slug, CurrentTitle: sp.Title, Activity: activity, PageStatus: out.status,
	}
	if out.status == "failed" || out.status == "kept" {
		ev.Warning = out.warn
	}
	b.emitEvent(ev)
	return out
}

// pageChanges diffs every source file whose hash differs from the previous build against its snapshot.
// snapMissing is true when a needed snapshot is absent or could not be diffed.
func (b *pageBuilder) pageChanges(prev PageRecord, hashes map[string]string) (changes []FileChange, snapMissing bool) {
	seen := map[string]bool{}
	var paths []string
	for p := range prev.SourceHashes {
		seen[p] = true
		paths = append(paths, p)
	}
	for p := range hashes {
		if !seen[p] {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	runner := b.runner
	if runner == nil {
		runner = exec.OSRunner{}
	}
	for _, p := range paths {
		old, cur := prev.SourceHashes[p], hashes[p]
		if old == cur {
			continue
		}
		newAbs := ""
		if cur != "" {
			newAbs = filepath.Join(b.root, filepath.FromSlash(p))
		}
		if old == "" {
			ch, err := DiffFile(b.ctx, runner, "", newAbs, p)
			if err != nil {
				ch = FileChange{Path: p}
				snapMissing = true
			}
			ch.Added = true
			changes = append(changes, ch)
			continue
		}
		blob, ok := SnapshotPath(b.outDir, old)
		if !ok {
			snapMissing = true
			changes = append(changes, FileChange{Path: p, Deleted: cur == ""})
			continue
		}
		ch, err := DiffFile(b.ctx, runner, blob, newAbs, p)
		if err != nil {
			snapMissing = true
			changes = append(changes, FileChange{Path: p, Deleted: cur == ""})
			continue
		}
		changes = append(changes, ch)
	}
	return changes, snapMissing
}

// usableHunks reports whether every change carries hunks that can drive deterministic re-anchoring.
func usableHunks(changes []FileChange) bool {
	for _, c := range changes {
		if c.Added || c.Deleted || c.Substantial || c.Binary || len(c.Hunks) == 0 {
			return false
		}
	}
	return true
}

func hunksByPath(changes []FileChange) map[string][]Hunk {
	m := make(map[string][]Hunk, len(changes))
	for _, c := range changes {
		m[c.Path] = c.Hunks
	}
	return m
}

func (b *pageBuilder) record(sp PageSpec, hashes map[string]string, generator, finalMD string) PageRecord {
	return PageRecord{
		Slug:           sp.Slug,
		ParentSlug:     sp.ParentSlug,
		Title:          sp.Title,
		Dir:            sp.Dir,
		Kind:           sp.Kind,
		Path:           sp.RelPath,
		Summary:        sp.Summary,
		Order:          sp.Order,
		Generator:      generator,
		Communities:    sp.Communities,
		Processes:      sp.Processes,
		SourceFiles:    sp.SourceFiles,
		SourceHashes:   hashes,
		BodyHash:       BodyHash(finalMD),
		FocusQuestions: sp.FocusQuestions,
		Headings:       ExtractHeadings(StripFrontmatterAndBanner(finalMD)),
		TokensEst:      estimateTokens(finalMD),
	}
}

func (b *pageBuilder) synthRequest(sp PageSpec) PageSynthesisRequest {
	return PageSynthesisRequest{
		RepoPath:   b.root,
		RepoName:   b.facts.RepoName,
		Page:       sp,
		Outline:    b.specs,
		Symbols:    pageSymbols(b.facts, sp.SourceFiles),
		Facts:      b.facts,
		Provenance: b.prov,
		OnActivity: func(act string) {
			b.emit("writing", len(b.specs), int(b.completed.Load()), sp.Slug, sp.Title, act, nil)
		},
	}
}

// processPage decides how one page is refreshed (reuse, re-anchor, edit or write) and produces its outcome.
// ok is false when the build was cancelled before the page finished.
func (b *pageBuilder) processPage(sp PageSpec) (pageOutcome, bool) {
	hashes := HashFiles(b.root, sp.SourceFiles)
	relPrefix := strings.Repeat("../", strings.Count(sp.RelPath, "/"))
	absPagePath := filepath.Join(b.outDir, filepath.FromSlash(sp.RelPath))

	prev, hasRec := b.prevBySlug[sp.Slug]
	raw, hasBody := "", false
	if hasRec && prev.Path == sp.RelPath {
		//nolint:gosec // G304: absPagePath is outDir + a validated manifest page path.
		if data, err := os.ReadFile(absPagePath); err == nil && strings.TrimSpace(string(data)) != "" {
			raw, hasBody = string(data), true
		}
	}

	if hasBody {
		out, ok, done := b.updateExistingPage(sp, prev, raw, hashes, relPrefix)
		if done {
			return out, ok
		}
	}
	return b.write(sp, hashes, relPrefix)
}

// updateExistingPage refreshes a page that already has a body. done is false
// only when the build was cancelled; when done is true, out and ok carry the
// page outcome. A page that needs TierWrite (or a failed re-anchor) reports
// done false so the caller falls through to a full write.
func (b *pageBuilder) updateExistingPage(
	sp PageSpec, prev PageRecord, raw string, hashes map[string]string, relPrefix string,
) (out pageOutcome, ok, done bool) {
	if b.missing[sp.Slug] {
		rec := prev
		rec.ParentSlug, rec.Order = sp.ParentSlug, sp.Order
		rec.Stale, rec.StaleReasons = true, []string{"source files missing"}
		return b.finish(sp, pageOutcome{record: rec, content: raw, status: "cached"}, "Unchanged"), true, true
	}
	prevGen := prev.Generator
	if prevGen == "" {
		prevGen = b.prevGen
	}
	handEdited := prev.Edited || (prev.BodyHash != "" && BodyHash(raw) != prev.BodyHash)
	prev.Edited = handEdited
	prevIsAI := isAIGenerator(prevGen)
	if !b.useAI && handEdited {
		prevIsAI = true // never replace a hand-edited page with a deterministic body
	}
	changes, snapMissing := b.pageChanges(prev, hashes)
	if b.ctx.Err() != nil {
		return pageOutcome{}, false, true
	}
	if !b.useAI && !prevIsAI {
		if len(changes) == 0 {
			return b.reuse(sp, prev, raw), true, true
		}
		out, ok := b.write(sp, hashes, relPrefix)
		return out, ok, true
	}
	return b.updateAIPage(sp, prev, raw, prevGen, handEdited, prevIsAI, snapMissing, changes, hashes, relPrefix)
}

// updateAIPage applies the AI build's tier limits to a page with a previous
// body: reuse or clean re-anchor when possible, edit when AI is available,
// otherwise leave the page for the next AI build. It reports done false when
// the page needs a full rewrite via write.
func (b *pageBuilder) updateAIPage(
	sp PageSpec, prev PageRecord, raw, prevGen string, handEdited, prevIsAI, snapMissing bool,
	changes []FileChange, hashes map[string]string, relPrefix string,
) (pageOutcome, bool, bool) {
	body := StripFrontmatterAndBanner(raw)
	// A deterministic build applies the AI build's tier limits: it may only do what an AI build would do
	// without AI (reuse or a clean re-anchor). Anything bigger waits for the next AI build, untouched.
	tier := ClassifyPageUpdate(PageUpdateInput{
		Fresh: b.opts.Fresh, AIBuild: true, PrevIsAI: prevIsAI, HasPrevBody: true,
		HandEdited: handEdited, SnapshotsMissing: snapMissing, Changes: changes, PrevBody: body,
	})
	switch tier {
	case TierReuse:
		return b.reuse(sp, prev, raw), true, true
	case TierReanchor:
		if out, ok := b.reanchor(sp, prev, prevGen, body, hashes, changes, relPrefix); ok {
			return out, true, true
		}
	case TierEdit, TierWrite:
		// Handled below: a deterministic build marks the page stale for the
		// next AI build, an AI build edits (TierEdit) or rewrites (TierWrite) it.
	}
	if !b.useAI {
		return b.needsAIUpdate(sp, prev, raw), true, true
	}
	if tier == TierReanchor || tier == TierEdit {
		out, ok := b.edit(sp, prev, raw, prevGen, body, hashes, changes, relPrefix)
		return out, ok, true
	}
	return pageOutcome{}, false, false
}

// needsAIUpdate leaves an AI or hand-edited page exactly as it is (file, hashes, body hash) and marks it
// stale, so the next AI build sees the same changes and updates it.
func (b *pageBuilder) needsAIUpdate(sp PageSpec, prev PageRecord, raw string) pageOutcome {
	rec := prev
	rec.ParentSlug, rec.Order = sp.ParentSlug, sp.Order
	rec.Stale, rec.StaleReasons = true, []string{"needs AI update"}
	return b.finish(sp, pageOutcome{record: rec, content: raw, status: "kept"}, "Kept previous version")
}

func (b *pageBuilder) reuse(sp PageSpec, prev PageRecord, raw string) pageOutcome {
	prev.Stale, prev.StaleReasons = false, nil
	prev.ParentSlug, prev.Order = sp.ParentSlug, sp.Order
	return b.finish(sp, pageOutcome{record: prev, content: raw, status: "cached"}, "Unchanged")
}

// reanchor shifts citations deterministically. ok is false when the shift cannot be done safely.
func (b *pageBuilder) reanchor(
	sp PageSpec, prev PageRecord, prevGen, body string, hashes map[string]string, changes []FileChange, relPrefix string,
) (pageOutcome, bool) {
	if !usableHunks(changes) {
		return pageOutcome{}, false
	}
	cited := CitedRanges(body)
	for _, c := range changes {
		if hunksOverlapCited(c.Hunks, cited[c.Path]) {
			return pageOutcome{}, false
		}
	}
	newBody, _, unresolved := ReanchorCitations(body, hunksByPath(changes))
	if unresolved > 0 {
		return pageOutcome{}, false
	}
	finalMD, err := StampProvenance(newBody, sp, b.prov, relPrefix)
	if err != nil {
		return pageOutcome{}, false
	}
	rec := b.record(sp, hashes, prevGen, finalMD)
	rec.Edited = prev.Edited
	if !b.useAI {
		rec.Stale, rec.StaleReasons = true, []string{"sources changed; AI page only re-anchored"}
	}
	return b.finish(sp, pageOutcome{record: rec, content: finalMD, written: true, status: "reanchored"},
		"Re-anchored citations"), true
}

func (b *pageBuilder) edit(
	sp PageSpec, prev PageRecord, raw, prevGen, body string, hashes map[string]string,
	changes []FileChange, relPrefix string,
) (pageOutcome, bool) {
	b.emitEvent(BuildProgressEvent{Stage: "writing", TotalPages: len(b.specs), CompletedPages: int(b.completed.Load()),
		CurrentSlug: sp.Slug, CurrentTitle: sp.Title, Activity: "Updating " + sp.Title + "…", PageStatus: "writing"})
	req := b.synthRequest(sp)
	req.CurrentBody = body
	req.Changes = changes
	edited, reason := editGatedPage(b.ctx, b.synth, req, b.root, func(feedback string) {
		b.emit("writing", len(b.specs), int(b.completed.Load()), sp.Slug, sp.Title, "Retrying "+sp.Title+": "+feedback, nil)
	})
	if b.ctx.Err() != nil {
		return pageOutcome{}, false
	}
	if reason == "" {
		stamped, serr := StampProvenance(ensureValidMermaidFences(edited), sp, b.prov, relPrefix)
		if serr != nil {
			return pageOutcome{}, false
		}
		finalMD := stamped
		rec := b.record(sp, hashes, b.generator, finalMD)
		rec.Edited = prev.Edited
		return b.finish(sp, pageOutcome{record: rec, content: finalMD, written: true, status: "updated"}, "Updated"), true
	}
	// Leave the page file, its hashes and its body hash exactly as they were: the next build sees the same
	// changes and retries the edit.
	rec := prev
	rec.ParentSlug, rec.Order = sp.ParentSlug, sp.Order
	rec.Stale, rec.StaleReasons = true, []string{"update failed: " + reason}
	warn := fmt.Sprintf("%s: update failed, kept previous version (%s)", pageName(sp), reason)
	return b.finish(sp, pageOutcome{record: rec, content: raw, status: "kept", warn: warn}, "Kept previous version"), true
}

// write is the full-synthesis path: new pages, pages without a previous AI body, and fresh builds.
func (b *pageBuilder) write(sp PageSpec, hashes map[string]string, relPrefix string) (pageOutcome, bool) {
	b.emitEvent(BuildProgressEvent{Stage: "writing", TotalPages: len(b.specs), CompletedPages: int(b.completed.Load()),
		CurrentSlug: sp.Slug, CurrentTitle: sp.Title, Activity: "Writing " + sp.Title + "...", PageStatus: "writing"})
	body := RenderDeterministicPage(b.facts, sp, b.prov)
	var warn string
	failed := false
	if b.useAI {
		aiBody, reason := synthesizeGatedPage(b.ctx, b.synth, b.synthRequest(sp), b.root, func(feedback string) {
			b.emit("writing", len(b.specs), int(b.completed.Load()), sp.Slug, sp.Title, "Retrying "+sp.Title+": "+feedback, nil)
		})
		if reason != "" {
			failed = true
			warn = fmt.Sprintf("%s: written without AI (%s)", pageName(sp), reason)
		} else {
			body = ensureValidMermaidFences(aiBody)
		}
	}
	// A failed AI page keeps the deterministic body, so it must not carry the AI generator stamp:
	// otherwise the incremental cache would treat it as a valid AI page on the next build.
	recGenerator := b.generator
	if failed {
		recGenerator = "deterministic"
	}
	finalMD, err := StampProvenance(body, sp, b.prov, relPrefix)
	if err != nil {
		failed = true
		warn = fmt.Sprintf("%s: provenance stamp failed (%s)", pageName(sp), err)
		finalMD = body
	}
	rec := b.record(sp, hashes, recGenerator, finalMD)
	out := pageOutcome{record: rec, content: finalMD, written: true, failed: failed, warn: warn, status: "done"}
	activity := "Finished " + sp.Title
	if failed {
		out.status = "failed"
		activity = "AI synthesis failed; kept deterministic " + sp.Title
	}
	return b.finish(sp, out, activity), true
}

// planOutlineExtension asks the synthesizer for NEW pages covering uncovered subsystems and merges them
// into specs. Any failure only produces a warning.
func planOutlineExtension(
	ctx context.Context, synth Synthesizer, facts *RepoFacts, prov Provenance, root string,
	specs []PageSpec, uncovered []Subsystem, onActivity func(string),
) (out []PageSpec, warning string) {
	out = specs
	defer func() {
		if r := recover(); r != nil {
			out, warning = specs, fmt.Sprintf("outline extension skipped: %v", r)
		}
	}()
	plan, err := synth.PlanOutline(ctx, OutlinePlanRequest{
		RepoPath: root, RepoName: facts.RepoName, Facts: facts, Provenance: prov,
		OnActivity: onActivity, Existing: specs, Uncovered: uncovered,
	})
	if err != nil {
		return specs, "outline extension skipped: " + err.Error()
	}
	if plan == nil {
		return specs, "outline extension skipped: empty plan"
	}
	added, _ := ValidateOutline(plan, knownOutlineFiles(facts))
	existing := make(map[string]bool, len(specs))
	for _, s := range specs {
		existing[s.Slug] = true
	}
	rawParent := make(map[string]string, len(plan.Pages))
	for _, p := range plan.Pages {
		rawParent[sanitizePlannedSlug(p.Slug)] = sanitizePlannedSlug(p.ParentSlug)
	}
	for i := range added {
		// ValidateOutline flattens parents it does not know; an existing page is a valid parent here.
		if pp := rawParent[added[i].Slug]; pp != "" && existing[pp] {
			added[i].ParentSlug = pp
		}
	}
	return MergeExtension(specs, added), ""
}
