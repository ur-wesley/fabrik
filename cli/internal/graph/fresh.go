package graph

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/ur-wesley/fabrik/cli/internal/listen"
)

// BuildOptions tunes a Build run (spec section 5: worker pool + jobs
// override). Jobs <= 0 means auto (NumCPU clamped to [4,8]).
type BuildOptions struct {
	Jobs int
}

// fullRebuildRatio caps the reverse-import closure: when more than 30%
// of on-disk files land in the dirty closure, Build falls back to a full
// rebuild and reports Full=true (spec section 5).
const fullRebuildRatio = 0.30

// resolveJobs normalizes a --jobs override: 0 = auto (NumCPU clamped to
// [4,8] to bound tree-sitter memory), explicit values clamped to [1,256].
func resolveJobs(jobs int) int {
	if jobs <= 0 {
		n := runtime.NumCPU()
		if n < 4 {
			return 4
		}
		if n > 8 {
			return 8
		}
		return n
	}
	if jobs < 1 {
		return 1
	}
	if jobs > 256 {
		return 256
	}
	return jobs
}

// Build runs an incremental build with default options (spec section 5).
func (d *DB) Build(ctx context.Context) (BuildResult, error) {
	return d.BuildWithOptions(ctx, BuildOptions{})
}

// BuildWithOptions runs an incremental build with worker-pool tuning.
func (d *DB) BuildWithOptions(ctx context.Context, opts BuildOptions) (BuildResult, error) {
	jobs := resolveJobs(opts.Jobs)
	res := BuildResult{Files: 0, Langs: map[string]*LangStats{}, Warns: []string{}, Jobs: jobs}
	files, err := walkSourceFiles(d.Repo)
	if err != nil {
		return BuildResult{}, fmt.Errorf("fabrik: graph: %w", err)
	}
	sort.Strings(files)
	res.Files = len(files)

	existing, err := d.loadFileRows(ctx)
	if err != nil {
		return BuildResult{}, err
	}

	onDisk, dirty, maybeHash := classifyBuildFiles(d.Repo, files, existing, &res)
	hashes, extraDirty, err := d.resolveMaybeHashedFiles(ctx, maybeHash, existing, jobs, &res)
	if err != nil {
		return BuildResult{}, err
	}
	dirty = append(dirty, extraDirty...)
	sort.Strings(dirty)

	removed := listRemovedFiles(existing, onDisk)

	// No-op: nothing changed and nothing removed.
	if len(dirty) == 0 && len(removed) == 0 {
		return d.finishBuild(ctx, res)
	}

	closure, err := d.dependentsClosure(ctx, dirty)
	if err != nil {
		return BuildResult{}, err
	}
	if len(files) > 0 && float64(len(closure))/float64(len(files)) > fullRebuildRatio {
		res.Full = true
		return d.buildFullAtomic(ctx, files, jobs, res)
	}
	// Incremental/removed-only path: now safe to delete removed rows from the
	// live store, then recompute the closure against the post-purge graph.
	if len(removed) > 0 {
		if _, purgeErr := d.purgeRemovedFiles(ctx, existing, onDisk); purgeErr != nil {
			return BuildResult{}, purgeErr
		}
		closure, err = d.dependentsClosure(ctx, dirty)
		if err != nil {
			return BuildResult{}, err
		}
	}
	return d.buildIncremental(ctx, files, closure, dirty, hashes, jobs, res)
}

func classifyBuildFiles(
	repo string, files []string, existing map[string]fileState, res *BuildResult,
) (onDisk map[string]bool, dirty, maybeHash []string) {
	onDisk = map[string]bool{}
	for _, rel := range files {
		onDisk[rel] = true
		st, err := os.Stat(filepath.Join(repo, rel))
		if err != nil {
			res.Skipped++
			continue
		}
		prev, ok := existing[rel]
		if !ok {
			dirty = append(dirty, rel)
			continue
		}
		if prev.mtime == st.ModTime().UTC().Unix() && prev.size == st.Size() {
			continue
		}
		if st.Size() != prev.size || st.Size() > maxFileSize {
			dirty = append(dirty, rel)
			continue
		}
		maybeHash = append(maybeHash, rel)
	}
	return onDisk, dirty, maybeHash
}

func (d *DB) resolveMaybeHashedFiles(
	ctx context.Context, maybeHash []string, existing map[string]fileState, jobs int, res *BuildResult,
) (hashes map[string]string, dirty []string, err error) {
	hashes = map[string]string{}
	if len(maybeHash) == 0 {
		return hashes, nil, nil
	}
	hashes = hashFiles(d.Repo, maybeHash, jobs)
	for _, rel := range maybeHash {
		h, ok := hashes[rel]
		if !ok {
			res.Skipped++
			continue
		}
		if h != existing[rel].hash {
			dirty = append(dirty, rel)
			continue
		}
		st, serr := os.Stat(filepath.Join(d.Repo, rel))
		if serr != nil {
			res.Skipped++
			continue
		}
		mtime, size := st.ModTime().UTC().Unix(), st.Size()
		if err := d.upsertFileRow(ctx, fileRowInput{
			rel: rel, lang: langForPath(rel), mtime: mtime, size: size, hash: h, pkg: existing[rel].pkg,
		}); err != nil {
			return nil, nil, err
		}
		existing[rel] = fileState{mtime: mtime, size: size, hash: h, pkg: existing[rel].pkg}
	}
	return hashes, dirty, nil
}

func listRemovedFiles(existing map[string]fileState, onDisk map[string]bool) []string {
	var removed []string
	for path := range existing {
		if !onDisk[path] {
			removed = append(removed, path)
		}
	}
	sort.Strings(removed)
	return removed
}

func (d *DB) purgeRemovedFiles(
	ctx context.Context, existing map[string]fileState, onDisk map[string]bool,
) ([]string, error) {
	removed := listRemovedFiles(existing, onDisk)
	for _, rel := range removed {
		if err := d.deleteFile(ctx, rel); err != nil {
			return nil, err
		}
	}
	return removed, nil
}

// buildFull re-parses and re-persists every file (fresh/empty/capped path).
func (d *DB) buildFull(
	ctx context.Context, files []string, existing map[string]fileState, jobs int, res BuildResult,
) (BuildResult, error) {
	extracts, hashes, skipped, warns := parseFilesConcurrent(ctx, d.Repo, files, jobs)
	res.Skipped += skipped
	impMap, tw := initImportMapWithWarn(d.Repo, files, extracts)
	if tw != "" {
		warns = append(warns, tw)
	}
	sort.Strings(warns)
	res.Warns = append(res.Warns, warns...)

	// Full rebuild: truncate the per-file tables once, then persist every
	// parsed file in chunked transactions. Per-file purge plus per-file
	// commit was the dominant cost on the 72k-node path.
	if err := d.resetGraphTables(ctx); err != nil {
		return BuildResult{}, err
	}
	if err := d.runBuildHook("after-reset"); err != nil {
		return BuildResult{}, err
	}
	onDisk := map[string]bool{}
	plans := make([]filePersistPlan, 0, len(files))
	for _, rel := range files {
		if err := ctx.Err(); err != nil {
			return BuildResult{}, err
		}
		onDisk[rel] = true
		lang := langForPath(rel)
		stat := ensureLangStat(res.Langs, lang)
		stat.Files++
		hash, ok := hashes[rel]
		if !ok {
			res.Skipped++
			continue
		}
		fe := extracts[rel]
		collectWarn(&res.Warns, fe.Warn)
		mtime, size := statFileTimes(d.Repo, rel)
		plans = append(plans, filePersistPlan{
			rel: rel, lang: lang, hash: hash, pkg: fe.Package, mtime: mtime, size: size, fe: fe,
		})
		res.Parsed++
	}
	if err := d.persistFilePlans(ctx, plans, impMap, false); err != nil {
		return BuildResult{}, err
	}
	if err := d.runBuildHook("after-persist"); err != nil {
		return BuildResult{}, err
	}
	if _, err := d.purgeRemovedFiles(ctx, existing, onDisk); err != nil {
		return BuildResult{}, err
	}

	idx := buildPersistIndex(extracts)
	return d.persistGraphPassAndFinish(ctx, files, extracts, idx, impMap, nil, res, nil)
}

// buildIncremental re-parses only the closure, persists dirty files, and
// re-resolves the closure against the global DB-backed resolve index.
func (d *DB) buildIncremental(
	ctx context.Context, _, closure, dirty []string, _ map[string]string, jobs int, res BuildResult,
) (BuildResult, error) {
	extracts, hashes, skipped, warns := parseFilesConcurrent(ctx, d.Repo, closure, jobs)
	res.Skipped += skipped
	impMap, reExports, tw, err := d.loadImportMap(ctx)
	if err != nil {
		return BuildResult{}, err
	}
	if tw != "" {
		warns = append(warns, tw)
	}
	sort.Strings(warns)
	res.Warns = append(res.Warns, warns...)
	pendingRows, err := d.persistDirtyFiles(ctx, dirty, hashes, extracts, impMap, reExports, &res)
	if err != nil {
		return BuildResult{}, err
	}
	if err := d.runBuildHook("after-dirty-persist"); err != nil {
		return BuildResult{}, err
	}

	base := d.loadBaseExtracts(ctx, closure, extracts)
	idx := buildPersistIndex(base)
	resolved := make([]string, 0, len(closure))
	for _, rel := range closure {
		if _, ok := extracts[rel]; ok {
			resolved = append(resolved, rel)
		}
		ensureLangStat(res.Langs, langForPath(rel)).Files++
	}
	scope := d.scopeIDs(ctx, resolved)
	return d.persistGraphPassAndFinish(ctx, resolved, extracts, idx, impMap, scope, res, pendingRows)
}

func (d *DB) persistDirtyFiles(
	ctx context.Context, dirty []string, hashes map[string]string, extracts map[string]fileExtract,
	impMap importMap, reExports []reExportBind, res *BuildResult,
) ([]fileRowInput, error) {
	plans := make([]filePersistPlan, 0, len(dirty))
	var noHash []fileRowInput
	for _, rel := range dirty {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		lang := langForPath(rel)
		hash, ok := hashes[rel]
		if !ok {
			st, serr := os.Stat(filepath.Join(d.Repo, rel))
			if serr != nil {
				res.Skipped++
				continue
			}
			noHash = append(noHash, fileRowInput{
				rel: rel, lang: lang, mtime: st.ModTime().UTC().Unix(), size: st.Size(), dirty: 1,
			})
			res.Skipped++
			continue
		}
		fe, ok := extracts[rel]
		if !ok {
			res.Skipped++
			continue
		}
		collectWarn(&res.Warns, fe.Warn)
		mtime, size := statFileTimes(d.Repo, rel)
		plans = append(plans, filePersistPlan{
			rel: rel, lang: lang, hash: hash, pkg: fe.Package, mtime: mtime, size: size, fe: fe,
		})
		res.Parsed++
		// Patch the in-memory map before the batched write so every dirty
		// file resolves against the post-build import graph.
		patchImportMap(impMap, rel, fe, reExports)
	}
	for _, in := range noHash {
		if err := d.upsertFileRow(ctx, in); err != nil {
			return nil, err
		}
	}
	// Do not stamp files rows clean yet: if a later graph pass fails, the old
	// rows must still report these files stale so the next Build retries.
	if err := d.persistFilePlansMode(ctx, plans, impMap, true, false); err != nil {
		return nil, err
	}
	pending := make([]fileRowInput, 0, len(plans))
	for _, p := range plans {
		pending = append(pending, fileRowInput{
			rel: p.rel, lang: p.lang, hash: p.hash, pkg: p.pkg, mtime: p.mtime, size: p.size, dirty: p.dirty,
		})
	}
	return pending, nil
}

// statFileTimes returns the file's store mtime (unix seconds) and size,
// zeroes when it vanished between parse and persist.
func statFileTimes(repo, rel string) (mtime, size int64) {
	st, err := os.Stat(filepath.Join(repo, rel))
	if err != nil || st == nil {
		return 0, 0
	}
	return st.ModTime().UTC().Unix(), st.Size()
}

func (d *DB) persistGraphPassAndFinish(
	ctx context.Context, files []string, extracts map[string]fileExtract,
	idx *resolveIndex, impMap importMap, scope map[string]bool, res BuildResult,
	finalFileRows []fileRowInput,
) (BuildResult, error) {
	unresolved, ambiguous, err := d.persistCalls(ctx, files, extracts, idx, impMap, res.Langs, scope)
	if err != nil {
		return BuildResult{}, err
	}
	res.UnresolvedCalls = unresolved
	res.AmbiguousEdges = ambiguous
	if err := d.persistStruct(ctx, extracts, idx, res.Langs, scope); err != nil {
		return BuildResult{}, err
	}
	if err := d.persistRoutes(ctx, extracts, scope); err != nil {
		return BuildResult{}, err
	}
	if err := d.rebuildIndex(ctx); err != nil {
		return BuildResult{}, err
	}
	if err := d.upsertFileRows(ctx, finalFileRows); err != nil {
		return BuildResult{}, err
	}
	return d.finishBuild(ctx, res)
}

func (d *DB) finishBuild(ctx context.Context, res BuildResult) (BuildResult, error) {
	if err := d.buildCounts(ctx, &res); err != nil {
		return BuildResult{}, err
	}
	if err := d.stampLastBuild(ctx); err != nil {
		return BuildResult{}, err
	}
	//nolint:contextcheck // SignalGraph has no ctx API.
	listen.SignalGraph(d.Repo)
	return res, nil
}

func ensureLangStat(langs map[string]*LangStats, lang string) *LangStats {
	if stat := langs[lang]; stat != nil {
		return stat
	}
	stat := &LangStats{}
	langs[lang] = stat
	return stat
}

// buildCounts fills nodes/edges totals from the store.
func (d *DB) buildCounts(ctx context.Context, res *BuildResult) error {
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes`).Scan(&res.Nodes); err != nil {
		return err
	}
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM edges`).Scan(&res.Edges); err != nil {
		return err
	}
	if len(res.Warns) > 50 {
		res.Warns = res.Warns[:50]
	}
	return nil
}
