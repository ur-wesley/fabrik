package wiki

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

// buildRun carries the mutable state of one Build invocation across its phases.
type buildRun struct {
	start        time.Time
	ctx          context.Context
	runner       exec.Runner
	synth        Synthesizer
	prevErr      error
	pageContents map[string]string
	missing      map[string]bool
	facts        *RepoFacts
	generator    string
	mode         string
	siteDirOut   string
	outDir       string
	root         string
	prov         Provenance
	cfg          Config
	warnings     []string
	specs        []PageSpec
	outcomes     []pageOutcome
	pages        []PageRecord
	prevManifest Manifest
	manifest     Manifest
	opts         BuildOpts
	kept         int
	written      int
	skipped      int
	failed       int
	updated      int
	reanchored   int
	indexed      int
	progressMu   sync.Mutex
	canReuse     bool
	wantRootLLMs bool
	useAI        bool
	prevUsable   bool
	wantSite     bool
	reuseOutline bool
}

// Build generates or incrementally updates the repository wiki, llms.txt, manifest.json,
// fuzzy FTS index (wiki.db), and optional GitBook-style static site bundle.
func Build(ctx context.Context, runner exec.Runner, opts BuildOpts, synth Synthesizer) (BuildResult, error) {
	r := &buildRun{ctx: ctx, runner: runner, opts: opts, synth: synth, start: time.Now()}
	// Build rewrites manifest and pages; never serve a pre-build status or manifest afterwards.
	defer invalidateWikiCaches()
	if err := r.resolve(ctx); err != nil {
		return BuildResult{}, err
	}
	if err := r.gatherFacts(); err != nil {
		return BuildResult{}, err
	}
	r.planSpecs()
	if err := r.runPages(); err != nil {
		return BuildResult{}, err
	}
	if err := r.collectOutcomes(); err != nil {
		return BuildResult{}, err
	}
	if err := r.writeArtifacts(); err != nil {
		return BuildResult{}, err
	}
	r.finalizeDerived()
	return r.result(), nil
}

// resolve validates options and resolves paths, mode, and the AI generator.
func (r *buildRun) resolve(ctx context.Context) error {
	root, err := ResolveRepo(r.opts.RepoPath) //nolint:contextcheck
	if err != nil {
		return err
	}
	r.root = root
	cfg := LoadConfig(root)
	r.cfg = cfg
	r.outDir = ResolveOutDir(root, r.opts.OutDir)
	mode := strings.ToLower(strings.TrimSpace(r.opts.Mode))
	if mode == "" {
		mode = cfg.Mode
	}
	if mode != "auto" && mode != "deterministic" && mode != "ai" {
		return fmt.Errorf("fabrik wiki: invalid mode %q (want auto|deterministic|ai)", mode)
	}
	r.mode = mode
	r.wantSite = r.opts.Site
	if !r.opts.SiteSet && cfg.Site != nil {
		r.wantSite = *cfg.Site
	}
	r.wantRootLLMs = r.opts.RootLLMsTxt || cfg.RootLLMsTxt
	r.useAI = false
	r.generator = "deterministic"
	switch mode {
	case "ai":
		if r.synth == nil || !r.synth.Available(ctx) {
			return fmt.Errorf("fabrik wiki: AI mode requested but no ACP provider is configured/available")
		}
		r.useAI = true
		r.generator = r.synth.Name()
	case "auto":
		if r.synth != nil && r.synth.Available(ctx) {
			r.useAI = true
			r.generator = r.synth.Name()
		}
	}
	r.prov = CollectProvenance(ctx, r.runner, root, r.generator)
	return nil
}

// emitEvent delivers one progress event, serializing concurrent page workers
// so listeners never see interleaved calls.
func (r *buildRun) emitEvent(ev BuildProgressEvent) {
	if r.opts.Progress == nil {
		return
	}
	ev.RunID = r.opts.RunID
	ev.Mode = "deterministic"
	if r.useAI {
		ev.Mode = "ai"
	}
	ev.RepoPath = r.root
	ev.Provider = r.opts.Provider
	ev.Model = r.opts.Model
	ev.ElapsedMs = time.Since(r.start).Milliseconds()
	r.progressMu.Lock()
	defer r.progressMu.Unlock()
	r.opts.Progress(ev)
}

// emit delivers a stage event for the current run.
func (r *buildRun) emit(stage string, total, done int, slug, title, activity string, err error) {
	ev := BuildProgressEvent{
		Stage:          stage,
		TotalPages:     total,
		CompletedPages: done,
		CurrentSlug:    slug,
		CurrentTitle:   title,
		Activity:       activity,
	}
	if err != nil {
		ev.Error = err.Error()
	}
	r.emitEvent(ev)
}

// gatherFacts indexes the code graph and extracts repository facts.
func (r *buildRun) gatherFacts() error {
	r.emit("graph", 0, 0, "", "", "Indexing code graph & extracting repository facts...", nil)
	facts, warnings, err := GatherFacts(r.ctx, r.root)
	if err != nil {
		r.emit("error", 0, 0, "", "", "", err)
		return err
	}
	r.facts = facts
	r.warnings = warnings
	return nil
}

// planSpecs determines the page outline: the previous manifest when reusable,
// otherwise AI planning with a structural fallback.
func (r *buildRun) planSpecs() {
	r.specs = r.facts.outlineSpecs()
	prevManifest, prevErr := LoadManifest(r.outDir)
	r.prevManifest, r.prevErr = prevManifest, prevErr
	// Only a current-schema manifest may feed the outline and the cache: older page records can carry stale
	// layouts or fallback bodies stamped with the AI generator, so a schema change forces a full regeneration.
	r.prevUsable = prevErr == nil && prevManifest.SchemaVersion == ManifestSchemaVersion
	r.missing = map[string]bool{}
	r.canReuse = r.prevUsable && !r.opts.Fresh && manifestHasAIPages(prevManifest)
	switch {
	case r.canReuse && r.opts.Replan && !r.useAI:
		r.warnings = append(r.warnings, "replan needs AI; kept the existing outline")
		r.reuseOutline = r.applyReuse()
	case r.canReuse && !r.opts.Replan:
		r.reuseOutline = r.applyReuse()
	}
	if r.useAI && !r.reuseOutline {
		r.planWithAI()
	}
}

// applyReuse rebuilds the outline from the previous manifest (plus an extension for uncovered code in AI
// builds). It reports false when the previous manifest yields no pages.
func (r *buildRun) applyReuse() bool {
	reused, missing := OutlineFromManifest(r.prevManifest, func(rel string) bool {
		info, serr := os.Stat(filepath.Join(r.root, filepath.FromSlash(rel)))
		return serr == nil && info.Mode().IsRegular()
	})
	if len(reused) == 0 {
		return false
	}
	r.specs = reused
	for _, slug := range missing {
		r.missing[slug] = true
	}
	if r.useAI {
		r.emit("planning", 0, 0, "", "", "Reusing the existing outline", nil)
		if strings.TrimSpace(r.prevManifest.RepoSummary) != "" {
			r.facts.RepoSummary = r.prevManifest.RepoSummary
		}
		if unc := UncoveredSubsystems(r.facts, r.specs, 3); len(unc) > 0 {
			var warn string
			r.specs, warn = planOutlineExtension(r.ctx, r.synth, r.facts, r.prov, r.root, r.specs, unc, func(act string) {
				r.emit("planning", 0, 0, "", "", act, nil)
			})
			if warn != "" {
				r.warnings = append(r.warnings, warn)
			}
		}
	}
	return true
}

// planWithAI plans the outline with the synthesizer, repairing the answer and
// falling back to the previous outline or the structural layout on failure.
func (r *buildRun) planWithAI() {
	r.emit("planning", 0, 0, "", "", "Planning the wiki outline...", nil)
	planned, perr := planOutlineWithRepair(r.ctx, r.synth, OutlinePlanRequest{
		RepoPath:   r.root,
		RepoName:   r.facts.RepoName,
		Facts:      r.facts,
		Provenance: r.prov,
		OnActivity: func(act string) {
			r.emit("planning", 0, 0, "", "", act, nil)
		},
	}, knownOutlineFiles(r.facts))
	switch {
	case perr != nil && r.canReuse && r.applyReuse():
		// A failed replan must never swap AI pages for the structural layout.
		r.warnings = append(r.warnings, "replan failed, kept the existing outline: "+perr.Error())
	case perr != nil:
		r.warnings = append(r.warnings, "outline planning fallback to structural layout: "+perr.Error())
	default:
		r.specs = planned.specs
		if n := len(planned.issues); n > 0 {
			shown := planned.issues
			if len(shown) > 3 {
				shown = shown[:3]
			}
			r.warnings = append(r.warnings, fmt.Sprintf("outline: repaired %d issue(s): %s", n, strings.Join(shown, "; ")))
		}
		if strings.TrimSpace(planned.repoSummary) != "" {
			r.facts.RepoSummary = strings.TrimSpace(planned.repoSummary)
		}
	}
}

// runPages emits the outline event and renders every page concurrently.
func (r *buildRun) runPages() error {
	outlinePages := make([]ProgressPage, 0, len(r.specs))
	for _, sp := range r.specs {
		outlinePages = append(outlinePages, ProgressPage{Slug: sp.Slug, Title: sp.Title, ParentSlug: sp.ParentSlug})
	}
	r.emitEvent(BuildProgressEvent{
		Stage:      "outline",
		TotalPages: len(r.specs),
		Activity:   fmt.Sprintf("Planned %d pages", len(r.specs)),
		Pages:      outlinePages,
	})

	prevBySlug := map[string]PageRecord{}
	if r.prevUsable && !r.opts.Fresh {
		for _, p := range r.prevManifest.Pages {
			prevBySlug[p.Slug] = p
		}
	}

	if err := os.MkdirAll(r.outDir, fileutil.DirPerm); err != nil {
		r.emit("error", len(r.specs), 0, "", "", "", err)
		return err
	}

	concurrency := r.opts.Concurrency
	if concurrency <= 0 {
		concurrency = 3
	}

	r.outcomes = make([]pageOutcome, len(r.specs))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var completed atomic.Int64
	pb := &pageBuilder{
		ctx: r.ctx, runner: r.runner, root: r.root, outDir: r.outDir, opts: r.opts,
		facts: r.facts, prov: r.prov, synth: r.synth, useAI: r.useAI, generator: r.generator,
		specs: r.specs, prevBySlug: prevBySlug, prevGen: r.prevManifest.Provenance.Generator,
		missing: r.missing, completed: &completed,
		emitEvent: r.emitEvent, emit: r.emit,
	}

	for i, spec := range r.specs {
		wg.Add(1)
		go func(idx int, sp PageSpec) {
			defer wg.Done()
			if r.ctx.Err() != nil {
				return
			}
			sem <- struct{}{}
			defer func() { <-sem }()
			if r.ctx.Err() != nil {
				return
			}
			if out, ok := pb.processPage(sp); ok {
				r.outcomes[idx] = out
			}
		}(i, spec)
	}
	wg.Wait()
	if r.ctx.Err() != nil {
		stage := "cancelled"
		if r.ctx.Err() != context.Canceled {
			stage = "error"
		}
		r.emit(stage, len(r.specs), int(completed.Load()), "", "", "", r.ctx.Err())
		return r.ctx.Err()
	}
	return nil
}

// collectOutcomes writes rendered pages to disk and partitions per-page counts.
func (r *buildRun) collectOutcomes() error {
	var pages []PageRecord
	pageContents := make(map[string]string, len(r.specs))
	for _, out := range r.outcomes {
		if out.warn != "" {
			r.warnings = append(r.warnings, out.warn)
		}
		if out.written {
			absPath := filepath.Join(r.outDir, filepath.FromSlash(out.record.Path))
			if err := writeAtomic(absPath, []byte(out.content)); err != nil {
				return err
			}
		}
		switch out.status {
		case "cached":
			r.skipped++
		case "updated":
			r.updated++
		case "reanchored":
			r.reanchored++
		case "kept":
			r.kept++
		case "failed":
			r.failed++
		default:
			r.written++
		}
		pages = append(pages, out.record)
		pageContents[out.record.Slug] = out.content
	}
	r.pages = pages
	r.pageContents = pageContents
	return nil
}

// writeArtifacts prunes dropped pages and writes the manifest, llms.txt, and
// llms-full.txt. Snapshots stay untouched until the manifest is on disk.
func (r *buildRun) writeArtifacts() error {
	// Prune only pages the previous manifest wrote that the new outline dropped (e.g. v1 modules/*.md).
	var prevPages []PageRecord
	if r.prevErr == nil {
		prevPages = r.prevManifest.Pages
	}
	pruneObsoletePages(r.outDir, prevPages, r.pages)

	manifest := Manifest{
		SchemaVersion: ManifestSchemaVersion,
		RepoName:      r.facts.RepoName,
		RepoSummary:   r.facts.RepoSummary,
		Provenance:    r.prov,
		Pages:         r.pages,
		Capabilities:  r.facts.Capabilities,
	}
	if r.wantSite {
		manifest.SiteDir = "site"
	}

	llmsTxt := RenderLLMsTxt(r.facts, r.pages, r.prov)
	if err := writeAtomic(filepath.Join(r.outDir, "llms.txt"), []byte(llmsTxt)); err != nil {
		return err
	}
	if r.wantRootLLMs {
		if err := writeAtomic(filepath.Join(r.root, "llms.txt"), []byte(llmsTxt)); err != nil {
			return err
		}
	}
	llmsFull := RenderLLMsFullTxt(r.facts, r.pageContents, r.pages, r.prov)
	if err := writeAtomic(filepath.Join(r.outDir, "llms-full.txt"), []byte(llmsFull)); err != nil {
		return err
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(r.outDir, "manifest.json"), append(manifestBytes, '\n')); err != nil {
		return err
	}
	r.manifest = manifest
	return nil
}

// finalizeDerived saves source snapshots, rebuilds the search index, and
// exports the static site. Everything here only produces warnings.
func (r *buildRun) finalizeDerived() {
	// Snapshots come only after the manifest is on disk, so a cancelled or failed build leaves the previous
	// manifest and the snapshots it references untouched.
	keepBlobs := map[string]bool{}
	for _, p := range r.pages {
		if serr := SaveSnapshots(r.outDir, r.root, p.SourceHashes); serr != nil {
			r.warnings = append(r.warnings, "source snapshot warning: "+serr.Error())
		}
		for _, h := range p.SourceHashes {
			keepBlobs[h] = true
		}
	}
	if _, gerr := GCSnapshots(r.outDir, keepBlobs); gerr != nil {
		r.warnings = append(r.warnings, "source snapshot cleanup warning: "+gerr.Error())
	}

	r.emit("indexing", len(r.pages), len(r.pages), "", "", "Indexing fuzzy FTS5 & trigram search...", nil)
	indexedChunks, err := IndexWiki(r.ctx, r.outDir, r.pages, r.pageContents, r.facts.Capabilities)
	if err != nil {
		r.warnings = append(r.warnings, "search index warning: "+err.Error())
	}
	r.indexed = indexedChunks

	if r.wantSite {
		r.emit("site", len(r.pages), len(r.pages), "", "", "Exporting GitBook static site...", nil)
		siteDir := filepath.Join(r.outDir, "site")
		if serr := ExportSite(r.ctx, r.manifest, r.pageContents, siteDir); serr != nil {
			r.warnings = append(r.warnings, "site export warning: "+serr.Error())
		} else {
			r.siteDirOut = siteDir
		}
	}
}

// result assembles the build outcome and emits the final progress event.
func (r *buildRun) result() BuildResult {
	modeUsed := "deterministic"
	if r.useAI {
		modeUsed = "ai"
	}
	// Per-page counts partition the pages: written OK + cached + failed == total.
	r.emitEvent(BuildProgressEvent{
		Stage:           "done",
		TotalPages:      len(r.pages),
		CompletedPages:  len(r.pages),
		Activity:        "Wiki ready",
		PagesWritten:    r.written,
		PagesCached:     r.skipped,
		PagesFailed:     r.failed,
		PagesUpdated:    r.updated,
		PagesReanchored: r.reanchored,
		PagesKept:       r.kept,
	})
	return BuildResult{
		OutDir:          r.outDir,
		SiteDir:         r.siteDirOut,
		ModeUsed:        modeUsed,
		Generator:       r.generator,
		PagesTotal:      len(r.pages),
		PagesWritten:    r.written,
		PagesSkipped:    r.skipped,
		PagesFailed:     r.failed,
		PagesUpdated:    r.updated,
		PagesReanchored: r.reanchored,
		PagesKept:       r.kept,
		Capabilities:    len(r.facts.Capabilities),
		IndexedChunks:   r.indexed,
		Provenance:      r.prov,
		Warnings:        r.warnings,
		ElapsedMs:       time.Since(r.start).Milliseconds(),
	}
}

func ensureValidMermaidFences(md string) string {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	fenceOpen := false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") {
			fenceOpen = !fenceOpen
		}
	}
	if fenceOpen {
		return strings.TrimRight(md, "\n") + "\n```\n"
	}
	return md
}

// ReadPage reads one wiki page (or `llms` / `llms-full`) and attaches staleness status. Staleness comes from
// the last status check and may lag edits until the next CheckStatus or `wiki status`.
func ReadPage(ctx context.Context, runner exec.Runner, repoPath, outOverride, slug string) (PageContent, error) {
	root, err := ResolveRepo(repoPath) //nolint:contextcheck
	if err != nil {
		return PageContent{}, err
	}
	outDir := ResolveOutDir(root, outOverride)
	clean := strings.TrimSuffix(strings.TrimSpace(slug), ".md")
	if clean == "" {
		clean = "index"
	}
	if clean == "llms" || clean == "llms.txt" {
		//nolint:gosec // G304: outDir is the resolved wiki output dir; filename is fixed.
		raw, rerr := os.ReadFile(filepath.Join(outDir, "llms.txt"))
		if rerr != nil {
			return PageContent{}, rerr
		}
		st, _ := cachedStatusPeek(root, outDir)
		return PageContent{
			Slug:       "llms",
			Title:      "llms.txt",
			Kind:       "machine",
			Path:       "llms.txt",
			Markdown:   string(raw),
			Body:       string(raw),
			Stale:      st.Stale,
			Provenance: st.Generated,
		}, nil
	}
	if clean == "llms-full" || clean == "llms-full.txt" {
		//nolint:gosec // G304: outDir is the resolved wiki output dir; filename is fixed.
		raw, rerr := os.ReadFile(filepath.Join(outDir, "llms-full.txt"))
		if rerr != nil {
			return PageContent{}, rerr
		}
		st, _ := cachedStatusPeek(root, outDir)
		return PageContent{
			Slug:       "llms-full",
			Title:      "llms-full.txt",
			Kind:       "machine",
			Path:       "llms-full.txt",
			Markdown:   string(raw),
			Body:       string(raw),
			Stale:      st.Stale,
			Provenance: st.Generated,
		}, nil
	}

	// No git, no hashing: the manifest comes from an mtime-keyed cache, and staleness is
	// whatever the last CheckStatus computed (false when none is cached).
	m, err := loadManifestCached(outDir)
	if err != nil {
		if os.IsNotExist(err) {
			return PageContent{}, fmt.Errorf("wiki not built yet in %s (run: fabrik wiki build)", outDir)
		}
		return PageContent{}, err
	}
	st, _ := cachedStatusPeek(root, outDir)
	cached := map[string]PageRecord{}
	for _, sp := range st.Pages {
		cached[sp.Slug] = sp
	}
	for _, p := range m.Pages {
		if p.Slug == clean || strings.TrimSuffix(p.Path, ".md") == clean {
			relPath, ok := safeRelPagePath(p.Path)
			if !ok {
				return PageContent{}, fmt.Errorf("fabrik wiki: unsafe page path %q in manifest", p.Path)
			}
			//nolint:gosec // G304: outDir is the resolved wiki output dir; relPath passed safeRelPagePath.
			raw, err := os.ReadFile(filepath.Join(outDir, relPath))
			if err != nil {
				return PageContent{}, err
			}
			md := string(raw)
			cur := cached[p.Slug]
			return PageContent{
				Slug:         p.Slug,
				Title:        p.Title,
				Kind:         p.Kind,
				Path:         p.Path,
				Markdown:     md,
				Body:         StripFrontmatterAndBanner(md),
				Headings:     p.Headings,
				Stale:        cur.Stale,
				StaleReasons: cur.StaleReasons,
				SourceFiles:  p.SourceFiles,
				Provenance:   m.Provenance,
			}, nil
		}
	}
	return PageContent{}, fmt.Errorf("wiki page %q not found", slug)
}

// ListManifest returns manifest.json with staleness flags from the cached status (if any); it never execs.
func ListManifest(ctx context.Context, runner exec.Runner, repoPath, outOverride string) (Manifest, error) {
	root, err := ResolveRepo(repoPath) //nolint:contextcheck
	if err != nil {
		return Manifest{}, err
	}
	outDir := ResolveOutDir(root, outOverride)
	m, err := loadManifestCached(outDir)
	if err != nil {
		return Manifest{}, err
	}
	// Never run git or hash files here: use the last computed status when one exists, else Stale=false.
	// The GUI fetches wikiStatus in the background.
	if st, ok := cachedStatusPeek(root, outDir); ok && st.Exists {
		m.Pages = st.Pages
	}
	return m, nil
}

// pruneObsoletePages deletes pages that prevPages (the previous manifest) listed and that pages no
// longer contains. Files it did not write are never touched: unlisted paths, paths outside outDir
// (absolute or containing ".."), and anything under site/ are skipped. Directories that held a pruned
// file are removed when they end up empty; outDir itself is always kept.
func pruneObsoletePages(outDir string, prevPages, pages []PageRecord) {
	keep := map[string]bool{}
	for _, p := range pages {
		if rel, ok := safeRelPagePath(p.Path); ok {
			keep[rel] = true
		}
	}
	siteRel := "site"
	var pruned []string
	seen := map[string]bool{}
	for _, p := range prevPages {
		rel, ok := safeRelPagePath(p.Path)
		if !ok || keep[rel] || seen[rel] {
			continue
		}
		seen[rel] = true
		if rel == siteRel || strings.HasPrefix(rel, siteRel+string(filepath.Separator)) {
			continue
		}
		abs := filepath.Join(outDir, rel)
		if err := os.Remove(abs); err == nil {
			pruned = append(pruned, abs)
		}
	}
	// Remove each ancestor directory of a pruned file, deepest first, only when it is empty now.
	var dirs []string
	dirSeen := map[string]bool{}
	for _, f := range pruned {
		for d := filepath.Dir(f); d != outDir && len(d) > len(outDir) && !dirSeen[d]; d = filepath.Dir(d) {
			dirSeen[d] = true
			dirs = append(dirs, d)
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, d := range dirs {
		removeQuiet(d) // fails harmlessly when the directory still has content
	}
}

// safeRelPagePath returns the cleaned relative form of a manifest page path, or false when the path
// is empty, absolute, or escapes its root through "..".
func safeRelPagePath(p string) (string, bool) {
	if strings.TrimSpace(p) == "" {
		return "", false
	}
	native := filepath.FromSlash(p)
	if filepath.IsAbs(native) || filepath.VolumeName(native) != "" ||
		strings.HasPrefix(native, string(filepath.Separator)) {
		return "", false
	}
	clean := filepath.Clean(native)
	if clean == "." {
		return "", false
	}
	for _, seg := range strings.Split(clean, string(filepath.Separator)) {
		if seg == ".." {
			return "", false
		}
	}
	return clean, true
}

func writeAtomic(dst string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(dst), fileutil.DirPerm); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	//nolint:gosec // G703: dst is always an in-package wiki output path, never user input.
	if err := os.WriteFile(tmp, data, fileutil.ConfigPerm); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		removeQuiet(tmp)
		//nolint:gosec // G703: dst is always an in-package wiki output path, never user input.
		return os.WriteFile(dst, data, fileutil.ConfigPerm)
	}
	return nil
}

func estimateTokens(s string) int {
	n := len(s) / 4
	if n < 1 && len(s) > 0 {
		return 1
	}
	return n
}
