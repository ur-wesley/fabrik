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

// Build generates or incrementally updates the repository wiki, llms.txt, manifest.json,
// fuzzy FTS index (wiki.db), and optional GitBook-style static site bundle.
func Build(ctx context.Context, runner exec.Runner, opts BuildOpts, synth Synthesizer) (BuildResult, error) {
	start := time.Now()
	// Build rewrites manifest and pages; never serve a pre-build status or manifest afterwards.
	defer invalidateWikiCaches()
	root, err := ResolveRepo(opts.RepoPath)
	if err != nil {
		return BuildResult{}, err
	}
	cfg := LoadConfig(root)
	outDir := ResolveOutDir(root, opts.OutDir)
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = cfg.Mode
	}
	if mode != "auto" && mode != "deterministic" && mode != "ai" {
		return BuildResult{}, fmt.Errorf("fabrik wiki: invalid mode %q (want auto|deterministic|ai)", mode)
	}
	wantSite := opts.Site
	if !opts.SiteSet && cfg.Site != nil {
		wantSite = *cfg.Site
	}
	wantRootLLMs := opts.RootLLMsTxt || cfg.RootLLMsTxt

	useAI := false
	generator := "deterministic"
	switch mode {
	case "ai":
		if synth == nil || !synth.Available(ctx) {
			return BuildResult{}, fmt.Errorf("fabrik wiki: AI mode requested but no ACP provider is configured/available")
		}
		useAI = true
		generator = synth.Name()
	case "auto":
		if synth != nil && synth.Available(ctx) {
			useAI = true
			generator = synth.Name()
		}
	}

	prov := CollectProvenance(ctx, runner, root, generator)
	// Page workers emit concurrently; serialize callbacks so listeners never see interleaved calls.
	var progressMu sync.Mutex
	emitEvent := func(ev BuildProgressEvent) {
		if opts.Progress == nil {
			return
		}
		ev.RunID = opts.RunID
		ev.RepoPath = root
		ev.Provider = opts.Provider
		ev.Model = opts.Model
		ev.ElapsedMs = time.Since(start).Milliseconds()
		progressMu.Lock()
		defer progressMu.Unlock()
		opts.Progress(ev)
	}
	emit := func(stage string, total, done int, slug, title, activity string, err error) {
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
		emitEvent(ev)
	}

	emit("graph", 0, 0, "", "", "Indexing code graph & extracting repository facts...", nil)
	facts, warnings, err := GatherFacts(ctx, root)
	if err != nil {
		emit("error", 0, 0, "", "", "", err)
		return BuildResult{}, err
	}

	specs := facts.outlineSpecs()
	prevManifest, prevErr := LoadManifest(outDir)
	// Only a current-schema manifest may feed the outline and the cache: older page records can carry stale
	// layouts or fallback bodies stamped with the AI generator, so a schema change forces a full regeneration.
	prevUsable := prevErr == nil && prevManifest.SchemaVersion == ManifestSchemaVersion
	missingSlugs := map[string]bool{}
	canReuse := prevUsable && !opts.Fresh && manifestHasAIPages(prevManifest)
	// applyReuse rebuilds the outline from the previous manifest (plus an extension for uncovered code in AI
	// builds). It reports false when the previous manifest yields no pages.
	applyReuse := func() bool {
		reused, missing := OutlineFromManifest(prevManifest, func(rel string) bool {
			info, serr := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
			return serr == nil && info.Mode().IsRegular()
		})
		if len(reused) == 0 {
			return false
		}
		specs = reused
		for _, slug := range missing {
			missingSlugs[slug] = true
		}
		if useAI {
			emit("planning", 0, 0, "", "", "Reusing the existing outline", nil)
			if strings.TrimSpace(prevManifest.RepoSummary) != "" {
				facts.RepoSummary = prevManifest.RepoSummary
			}
			if unc := UncoveredSubsystems(facts, specs, 3); len(unc) > 0 {
				var warn string
				specs, warn = planOutlineExtension(ctx, synth, facts, prov, root, specs, unc, func(act string) {
					emit("planning", 0, 0, "", "", act, nil)
				})
				if warn != "" {
					warnings = append(warnings, warn)
				}
			}
		}
		return true
	}
	reuseOutline := false
	switch {
	case canReuse && opts.Replan && !useAI:
		warnings = append(warnings, "replan needs AI; kept the existing outline")
		reuseOutline = applyReuse()
	case canReuse && !opts.Replan:
		reuseOutline = applyReuse()
	}
	if useAI && !reuseOutline {
		emit("planning", 0, 0, "", "", "Planning the wiki outline...", nil)
		planned, perr := planOutlineWithRepair(ctx, synth, OutlinePlanRequest{
			RepoPath:   root,
			RepoName:   facts.RepoName,
			Facts:      facts,
			Provenance: prov,
			OnActivity: func(act string) {
				emit("planning", 0, 0, "", "", act, nil)
			},
		}, knownOutlineFiles(facts))
		switch {
		case perr != nil && canReuse && applyReuse():
			// A failed replan must never swap AI pages for the structural layout.
			warnings = append(warnings, "replan failed, kept the existing outline: "+perr.Error())
		case perr != nil:
			warnings = append(warnings, "outline planning fallback to structural layout: "+perr.Error())
		default:
			specs = planned.specs
			if n := len(planned.issues); n > 0 {
				shown := planned.issues
				if len(shown) > 3 {
					shown = shown[:3]
				}
				warnings = append(warnings, fmt.Sprintf("outline: repaired %d issue(s): %s", n, strings.Join(shown, "; ")))
			}
			if strings.TrimSpace(planned.repoSummary) != "" {
				facts.RepoSummary = strings.TrimSpace(planned.repoSummary)
			}
		}
	}

	outlinePages := make([]ProgressPage, 0, len(specs))
	for _, sp := range specs {
		outlinePages = append(outlinePages, ProgressPage{Slug: sp.Slug, Title: sp.Title, ParentSlug: sp.ParentSlug})
	}
	emitEvent(BuildProgressEvent{
		Stage:      "outline",
		TotalPages: len(specs),
		Activity:   fmt.Sprintf("Planned %d pages", len(specs)),
		Pages:      outlinePages,
	})

	prevBySlug := map[string]PageRecord{}
	if prevUsable && !opts.Fresh {
		for _, p := range prevManifest.Pages {
			prevBySlug[p.Slug] = p
		}
	}

	if err := os.MkdirAll(outDir, fileutil.DirPerm); err != nil {
		emit("error", len(specs), 0, "", "", "", err)
		return BuildResult{}, err
	}

	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = 3
	}

	outcomes := make([]pageOutcome, len(specs))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var completed atomic.Int64
	pb := &pageBuilder{
		ctx: ctx, runner: runner, root: root, outDir: outDir, opts: opts, facts: facts, prov: prov,
		synth: synth, useAI: useAI, generator: generator, specs: specs, prevBySlug: prevBySlug,
		prevGen: prevManifest.Provenance.Generator, missing: missingSlugs, completed: &completed,
		emitEvent: emitEvent, emit: emit,
	}

	for i, spec := range specs {
		wg.Add(1)
		go func(idx int, sp PageSpec) {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			sem <- struct{}{}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			if out, ok := pb.processPage(sp); ok {
				outcomes[idx] = out
			}
		}(i, spec)
	}
	wg.Wait()
	if ctx.Err() != nil {
		stage := "cancelled"
		if ctx.Err() != context.Canceled {
			stage = "error"
		}
		emit(stage, len(specs), int(completed.Load()), "", "", "", ctx.Err())
		return BuildResult{}, ctx.Err()
	}

	var pages []PageRecord
	pageContents := make(map[string]string, len(specs))
	var writtenCount, skippedCount, failedCount, updatedCount, reanchoredCount, keptCount int
	for _, out := range outcomes {
		if out.warn != "" {
			warnings = append(warnings, out.warn)
		}
		if out.written {
			absPath := filepath.Join(outDir, filepath.FromSlash(out.record.Path))
			if err := writeAtomic(absPath, []byte(out.content)); err != nil {
				return BuildResult{}, err
			}
		}
		switch out.status {
		case "cached":
			skippedCount++
		case "updated":
			updatedCount++
		case "reanchored":
			reanchoredCount++
		case "kept":
			keptCount++
		case "failed":
			failedCount++
		default:
			writtenCount++
		}
		pages = append(pages, out.record)
		pageContents[out.record.Slug] = out.content
	}

	// Prune only pages the previous manifest wrote that the new outline dropped (e.g. v1 modules/*.md).
	var prevPages []PageRecord
	if prevErr == nil {
		prevPages = prevManifest.Pages
	}
	pruneObsoletePages(outDir, prevPages, pages)

	manifest := Manifest{
		SchemaVersion: ManifestSchemaVersion,
		RepoName:      facts.RepoName,
		RepoSummary:   facts.RepoSummary,
		Provenance:    prov,
		Pages:         pages,
		Capabilities:  facts.Capabilities,
	}
	if wantSite {
		manifest.SiteDir = "site"
	}

	llmsTxt := RenderLLMsTxt(facts, pages, prov)
	if err := writeAtomic(filepath.Join(outDir, "llms.txt"), []byte(llmsTxt)); err != nil {
		return BuildResult{}, err
	}
	if wantRootLLMs {
		if err := writeAtomic(filepath.Join(root, "llms.txt"), []byte(llmsTxt)); err != nil {
			return BuildResult{}, err
		}
	}
	llmsFull := RenderLLMsFullTxt(facts, pageContents, pages, prov)
	if err := writeAtomic(filepath.Join(outDir, "llms-full.txt"), []byte(llmsFull)); err != nil {
		return BuildResult{}, err
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return BuildResult{}, err
	}
	if err := writeAtomic(filepath.Join(outDir, "manifest.json"), append(manifestBytes, '\n')); err != nil {
		return BuildResult{}, err
	}

	// Snapshots come only after the manifest is on disk, so a cancelled or failed build leaves the previous
	// manifest and the snapshots it references untouched.
	keepBlobs := map[string]bool{}
	for _, p := range pages {
		if serr := SaveSnapshots(outDir, root, p.SourceHashes); serr != nil {
			warnings = append(warnings, "source snapshot warning: "+serr.Error())
		}
		for _, h := range p.SourceHashes {
			keepBlobs[h] = true
		}
	}
	if _, gerr := GCSnapshots(outDir, keepBlobs); gerr != nil {
		warnings = append(warnings, "source snapshot cleanup warning: "+gerr.Error())
	}

	emit("indexing", len(pages), len(pages), "", "", "Indexing fuzzy FTS5 & trigram search...", nil)
	indexedChunks, err := IndexWiki(ctx, outDir, pages, pageContents, facts.Capabilities)
	if err != nil {
		warnings = append(warnings, "search index warning: "+err.Error())
	}

	siteDirOut := ""
	if wantSite {
		emit("site", len(pages), len(pages), "", "", "Exporting GitBook static site...", nil)
		siteDir := filepath.Join(outDir, "site")
		if serr := ExportSite(ctx, manifest, pageContents, siteDir); serr != nil {
			warnings = append(warnings, "site export warning: "+serr.Error())
		} else {
			siteDirOut = siteDir
		}
	}

	modeUsed := "deterministic"
	if useAI {
		modeUsed = "ai"
	}
	// Per-page counts partition the pages: written OK + cached + failed == total.
	emitEvent(BuildProgressEvent{
		Stage:           "done",
		TotalPages:      len(pages),
		CompletedPages:  len(pages),
		Activity:        "Wiki ready",
		PagesWritten:    writtenCount,
		PagesCached:     skippedCount,
		PagesFailed:     failedCount,
		PagesUpdated:    updatedCount,
		PagesReanchored: reanchoredCount,
		PagesKept:       keptCount,
	})
	return BuildResult{
		OutDir:          outDir,
		SiteDir:         siteDirOut,
		ModeUsed:        modeUsed,
		Generator:       generator,
		PagesTotal:      len(pages),
		PagesWritten:    writtenCount,
		PagesSkipped:    skippedCount,
		PagesFailed:     failedCount,
		PagesUpdated:    updatedCount,
		PagesReanchored: reanchoredCount,
		PagesKept:       keptCount,
		Capabilities:    len(facts.Capabilities),
		IndexedChunks:   indexedChunks,
		Provenance:      prov,
		Warnings:        warnings,
		ElapsedMs:       time.Since(start).Milliseconds(),
	}, nil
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
	root, err := ResolveRepo(repoPath)
	if err != nil {
		return PageContent{}, err
	}
	outDir := ResolveOutDir(root, outOverride)
	clean := strings.TrimSuffix(strings.TrimSpace(slug), ".md")
	if clean == "" {
		clean = "index"
	}
	if clean == "llms" || clean == "llms.txt" {
		raw, err := os.ReadFile(filepath.Join(outDir, "llms.txt"))
		if err != nil {
			return PageContent{}, err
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
		raw, err := os.ReadFile(filepath.Join(outDir, "llms-full.txt"))
		if err != nil {
			return PageContent{}, err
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
			raw, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(p.Path)))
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
	root, err := ResolveRepo(repoPath)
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
		_ = os.Remove(d) // fails harmlessly when the directory still has content
	}
}

// safeRelPagePath returns the cleaned relative form of a manifest page path, or false when the path
// is empty, absolute, or escapes its root through "..".
func safeRelPagePath(p string) (string, bool) {
	if strings.TrimSpace(p) == "" {
		return "", false
	}
	native := filepath.FromSlash(p)
	if filepath.IsAbs(native) || strings.HasPrefix(native, string(filepath.Separator)) || filepath.VolumeName(native) != "" {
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
	if err := os.WriteFile(tmp, data, fileutil.ConfigPerm); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return os.WriteFile(dst, data, fileutil.ConfigPerm)
	}
	return nil
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func estimateTokens(s string) int {
	n := len(s) / 4
	if n < 1 && len(s) > 0 {
		return 1
	}
	return n
}
