package export

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// RepoImportResult counts one hash-gated repo import.
type RepoImportResult struct {
	Imported            []string `json:"imported"`
	Skipped             []string `json:"skipped,omitempty"`
	Issues              int      `json:"issues"`
	IssuesPresent       int      `json:"issues_present"`
	Observations        int      `json:"observations"`
	ObservationsPresent int      `json:"observations_present"`
	Canvas              int      `json:"canvas"`
	Workflows           int      `json:"workflows"`
	NoOp                bool     `json:"no_op"`
}

// RepoExportResult counts one enabled-store export.
type RepoExportResult struct {
	Wrote        []string `json:"wrote"`
	Issues       int      `json:"issues"`
	Observations int      `json:"observations"`
	Canvas       int      `json:"canvas"`
	Workflows    int      `json:"workflows"`
}

// ImportRepoIfChanged imports only the .fabrik/export snapshots whose SHA-256
// differs from the hash recorded in the owning SQLite store. It is a no-op
// when [sync].auto_import is false or the repo has no .fabrik directory.
//
// Before hashing or opening any SQLite store it compares an os.Stat
// fingerprint (mtime + size) of config.toml and every exported snapshot with the
// one recorded by the last successful import. An unchanged fingerprint answers
// from memory, which keeps the MCP read hot path free of hashing and DB opens.
func ImportRepoIfChanged(ctx context.Context, repoRoot string) (RepoImportResult, error) {
	root, err := normalizeRepoRoot(repoRoot)
	if err != nil {
		return RepoImportResult{}, err
	}
	fp, fpOK := repoFingerprintFor(root)
	if fpOK {
		if skipped, hit := cachedStatSkip(root, fp); hit {
			return RepoImportResult{NoOp: true, Skipped: skipped}, nil
		}
	}
	cfg, err := store.LoadProjectConfig(root)
	if err != nil {
		return RepoImportResult{}, err
	}
	if !cfg.Sync.AutoImport {
		return RepoImportResult{NoOp: true, Skipped: []string{"auto_import disabled"}}, nil
	}
	res, ierr := importRepo(ctx, root, root, cfg, false)
	if ierr != nil {
		// Never stamp a failed import: the next call must retry it.
		return res, ierr
	}
	if fpOK {
		storeStatFingerprint(root, fp, statSkipReasons(root, fp, cfg))
	}
	return res, nil
}

// ImportRepoFrom force-imports .fabrik/export snapshots from srcDir into the
// stores owned by repoRoot. Used by `fabrik sync import --from <dir>` and by
// orphan-branch sync worktrees.
func ImportRepoFrom(ctx context.Context, srcDir, repoRoot string) (RepoImportResult, error) {
	src, err := normalizeRepoRoot(srcDir)
	if err != nil {
		return RepoImportResult{}, err
	}
	root, err := normalizeRepoRoot(repoRoot)
	if err != nil {
		return RepoImportResult{}, err
	}
	cfg, err := store.LoadProjectConfig(root)
	if err != nil {
		return RepoImportResult{}, err
	}
	return importRepo(ctx, src, root, cfg, true)
}

func importRepo(
	ctx context.Context, srcRoot, configRoot string, cfg store.ProjectConfig, force bool,
) (RepoImportResult, error) {
	res := RepoImportResult{}
	key := repoStorageKey(configRoot)

	if cfg.Sync.Issues {
		if err := importRepoIssues(ctx, srcRoot, configRoot, key, force, &res); err != nil {
			return res, err
		}
	} else {
		res.Skipped = append(res.Skipped, "issues disabled")
	}

	if cfg.Sync.Memory {
		if err := importRepoMemory(ctx, srcRoot, configRoot, key, force, &res); err != nil {
			return res, err
		}
	} else {
		res.Skipped = append(res.Skipped, "memory disabled")
	}

	if cfg.Sync.Canvas {
		if err := importRepoCanvas(ctx, srcRoot, configRoot, key, force, &res); err != nil {
			return res, err
		}
	} else {
		res.Skipped = append(res.Skipped, "canvas disabled")
	}

	if err := importRepoFlows(ctx, srcRoot, configRoot, key, force, &res); err != nil {
		return res, err
	}

	res.NoOp = len(res.Imported) == 0
	return res, nil
}

func importRepoIssues(
	ctx context.Context, srcRoot, configRoot, key string, force bool, res *RepoImportResult,
) error {
	path := filepath.Join(srcRoot, ".fabrik", "export", "issues.jsonl")
	sum, ok, err := hashFileIfPresent(path)
	if err != nil {
		return err
	}
	if !ok {
		res.Skipped = append(res.Skipped, "issues:missing")
		return nil
	}
	st, err := issuestore.Open(ctx, configRoot)
	if err != nil {
		return err
	}
	defer closeQuiet(st)
	sourceKey := issuesSourceKey(key)
	if !force {
		have, herr := st.GetSyncHash(ctx, sourceKey)
		if herr != nil {
			return herr
		}
		if have == sum {
			res.Skipped = append(res.Skipped, "issues:unchanged")
			return nil
		}
	}
	imported, err := st.ImportFile(ctx, path)
	if err != nil {
		return err
	}
	if err := st.SetSyncHash(ctx, sourceKey, sum); err != nil {
		return err
	}
	res.Issues += imported.Issues
	res.IssuesPresent += imported.IssuesPresent
	res.Imported = append(res.Imported, "issues")
	return nil
}

func importRepoMemory(
	ctx context.Context, srcRoot, configRoot, key string, force bool, res *RepoImportResult,
) error {
	path := filepath.Join(srcRoot, ".fabrik", "export", "observations.jsonl")
	sum, ok, err := hashFileIfPresent(path)
	if err != nil {
		return err
	}
	if !ok {
		res.Skipped = append(res.Skipped, "memory:missing")
		return nil
	}
	sourceKey := "repo:" + key + ":memory"
	if !force {
		have, herr := memory.GetSyncHash(ctx, sourceKey)
		if herr != nil {
			return herr
		}
		if have == sum {
			res.Skipped = append(res.Skipped, "memory:unchanged")
			return nil
		}
	}
	imported, err := memory.ImportObservationsFile(ctx, path, configRoot)
	if err != nil {
		return err
	}
	if err := memory.SetSyncHash(ctx, sourceKey, sum); err != nil {
		return err
	}
	res.Observations += imported.Observations
	res.ObservationsPresent += imported.ObservationsPresent
	res.Imported = append(res.Imported, "memory")
	return nil
}

func importRepoCanvas(
	ctx context.Context, srcRoot, configRoot, key string, force bool, res *RepoImportResult,
) error {
	path := filepath.Join(srcRoot, ".fabrik", "export", "canvas.jsonl")
	sum, ok, err := hashFileIfPresent(path)
	if err != nil {
		return err
	}
	if !ok {
		res.Skipped = append(res.Skipped, "canvas:missing")
		return nil
	}
	sourceKey := "repo:" + key + ":canvas"
	if !force {
		have, herr := canvasstore.GetCanvasSyncHash(ctx, sourceKey)
		if herr != nil {
			return herr
		}
		if have == sum {
			res.Skipped = append(res.Skipped, "canvas:unchanged")
			return nil
		}
	}
	applied, err := canvasstore.ImportRepoCanvas(ctx, path, configRoot)
	if err != nil {
		return err
	}
	if err := canvasstore.SetCanvasSyncHash(ctx, sourceKey, sum); err != nil {
		return err
	}
	res.Canvas += applied
	res.Imported = append(res.Imported, "canvas")
	return nil
}

func importRepoFlows(
	ctx context.Context, srcRoot, configRoot, key string, force bool, res *RepoImportResult,
) error {
	dir := store.RepoFlowsDir(srcRoot)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			res.Skipped = append(res.Skipped, "flows:missing")
			return nil
		}
		return err
	}
	sum, err := hashFlowDir(dir)
	if err != nil {
		return err
	}
	sourceKey := "repo:" + key + ":flows"
	if !force {
		have, herr := canvasstore.GetCanvasSyncHash(ctx, sourceKey)
		if herr != nil {
			return herr
		}
		if have == sum {
			res.Skipped = append(res.Skipped, "flows:unchanged")
			return nil
		}
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if _, serr := canvasstore.SyncWorkflowFromYAML(
			ctx, path, "", canvasstore.WorkflowScopeRepo, configRoot,
		); serr != nil {
			return serr
		}
		count++
	}
	if err := canvasstore.SetCanvasSyncHash(ctx, sourceKey, sum); err != nil {
		return err
	}
	res.Workflows += count
	if count > 0 {
		res.Imported = append(res.Imported, "flows")
	}
	return nil
}

// ExportRepoEnabled writes every store enabled by .fabrik/config.toml. It
// never touches quick-reach.db.
func ExportRepoEnabled(ctx context.Context, repoRoot string) (RepoExportResult, error) {
	return ExportRepoEnabledTo(ctx, repoRoot, repoRoot)
}

// ExportRepoEnabledTo writes enabled snapshots into dstRoot instead of the
// active repo tree. Orphan sync-branch pushes use this to keep the user's
// working tree and feature branch untouched.
func ExportRepoEnabledTo(ctx context.Context, repoRoot, dstRoot string) (RepoExportResult, error) {
	root, err := normalizeRepoRoot(repoRoot)
	if err != nil {
		return RepoExportResult{}, err
	}
	dst, err := normalizeRepoRoot(dstRoot)
	if err != nil {
		return RepoExportResult{}, err
	}
	cfg, err := store.LoadProjectConfig(root)
	if err != nil {
		return RepoExportResult{}, err
	}
	res := RepoExportResult{}
	if cfg.Sync.Issues {
		st, oerr := issuestore.Open(ctx, root)
		if oerr != nil {
			return res, oerr
		}
		n, eerr := exportIssuesTo(ctx, st, root, dst)
		closeQuiet(st)
		if eerr != nil {
			return res, eerr
		}
		res.Issues = n
		res.Wrote = append(res.Wrote, filepath.Join(".fabrik", "export", "issues.jsonl"))
	}
	if cfg.Sync.Memory {
		n, eerr := ObservationsForRepoTo(ctx, root,
			filepath.Join(dst, ".fabrik", "export", "observations.jsonl"))
		if eerr != nil {
			return res, eerr
		}
		res.Observations = n.Count
		res.Wrote = append(res.Wrote, filepath.Join(".fabrik", "export", "observations.jsonl"))
	}
	if cfg.Sync.Canvas {
		n, eerr := canvasstore.ExportRepoCanvasTo(ctx, root,
			filepath.Join(dst, ".fabrik", "export", "canvas.jsonl"))
		if eerr != nil {
			return res, eerr
		}
		res.Canvas = n
		res.Wrote = append(res.Wrote, filepath.Join(".fabrik", "export", "canvas.jsonl"))
	}
	if entries, derr := os.ReadDir(store.RepoFlowsDir(root)); derr == nil {
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".yaml") {
				res.Workflows++
			}
		}
	}
	return res, nil
}

// --- debounced repo auto-export -------------------------------------------

type pendingRepoPublish struct {
	repo   string
	memory bool
	canvas bool
	timer  *time.Timer
	gen    uint64
}

//nolint:gochecknoglobals // debounce state shared across saves by design.
var (
	repoPublishMu      sync.Mutex
	repoPublishRunMu   sync.Mutex
	repoPublishPending = map[string]*pendingRepoPublish{}
)

// PublishMemoryAfterSave debounces a repo observations export after a memory
// mutation. It is gated by [sync].auto_export and [sync].memory.
func PublishMemoryAfterSave(repoRoot string) error {
	return scheduleRepoPublish(repoRoot, true, false)
}

// PublishCanvasAfterSave debounces a repo canvas export after a canvas
// mutation. It is gated by [sync].auto_export and [sync].canvas.
func PublishCanvasAfterSave(repoRoot string) error {
	return scheduleRepoPublish(repoRoot, false, true)
}

func scheduleRepoPublish(repoRoot string, wantMemory, wantCanvas bool) error {
	root, err := normalizeRepoRoot(repoRoot)
	if err != nil || root == "" {
		return err
	}
	cfg, cerr := store.LoadProjectConfig(root)
	if cerr != nil {
		return cerr
	}
	if !cfg.Sync.AutoExport {
		return nil
	}
	wantMemory = wantMemory && cfg.Sync.Memory
	wantCanvas = wantCanvas && cfg.Sync.Canvas
	if !wantMemory && !wantCanvas {
		return nil
	}

	repoPublishMu.Lock()
	defer repoPublishMu.Unlock()
	pending := repoPublishPending[root]
	if pending == nil {
		pending = &pendingRepoPublish{repo: root}
		repoPublishPending[root] = pending
	}
	pending.memory = pending.memory || wantMemory
	pending.canvas = pending.canvas || wantCanvas
	pending.gen++
	gen := pending.gen
	if pending.timer != nil {
		pending.timer.Stop()
	}
	pending.timer = time.AfterFunc(exportDebounce, func() {
		runRepoPublish(root, pending, gen)
	})
	return nil
}

func runRepoPublish(root string, expected *pendingRepoPublish, expectedGen uint64) {
	repoPublishRunMu.Lock()
	defer repoPublishRunMu.Unlock()
	repoPublishMu.Lock()
	p := repoPublishPending[root]
	if p != expected || p.gen != expectedGen {
		repoPublishMu.Unlock()
		return
	}
	delete(repoPublishPending, root)
	repoPublishMu.Unlock()
	if p == nil || p.repo == "" {
		return
	}
	cfg, err := store.LoadProjectConfig(p.repo)
	if err != nil || !cfg.Sync.AutoExport {
		return
	}
	bg := context.Background()
	if p.memory && cfg.Sync.Memory {
		if _, eerr := ObservationsForRepo(bg, p.repo); eerr != nil {
			log.Printf("export: background memory export: %v", eerr)
		}
	}
	if p.canvas && cfg.Sync.Canvas {
		if _, eerr := canvasstore.ExportRepoCanvas(bg, p.repo); eerr != nil {
			log.Printf("export: background canvas export: %v", eerr)
		}
	}
}

// CancelRepoPendingForTest stops queued repo auto-exports and waits for an
// in-flight callback so test temp dirs can be removed safely.
func CancelRepoPendingForTest() {
	repoPublishMu.Lock()
	for _, p := range repoPublishPending {
		if p.timer != nil {
			p.timer.Stop()
		}
	}
	repoPublishPending = map[string]*pendingRepoPublish{}
	repoPublishMu.Unlock()
	repoPublishRunMu.Lock()
	repoPublishRunMu.Unlock() //nolint:staticcheck // barrier: wait for in-flight timer callback to exit
}

// --- stat-gated import fast path -------------------------------------------

// repoFileStamp is the cheap identity of one imported file: size plus mtime.
// size is -1 when the file is absent, so creating or deleting it changes the
// fingerprint and forces the hash path. Filesystems with coarse mtime
// granularity rely on the size half of the stamp; `fabrik sync import` remains
// the explicit forced path.
type repoFileStamp struct {
	mtime int64
	size  int64
}

// repoFingerprint maps absolute paths to their stat stamp.
type repoFingerprint map[string]repoFileStamp

// statSkipRecord remembers the fingerprint and the skip reasons of the last
// successful import, so an unchanged repo answers without re-reading config.
type statSkipRecord struct {
	fp      repoFingerprint
	skipped []string
}

const (
	// importStatCacheMaxRepos bounds the process-wide cache; MCP hosts talk to a
	// handful of repos, so a reset is enough when it overflows.
	importStatCacheMaxRepos = 256
	absentFileSize          = -1
)

var (
	//nolint:gochecknoglobals // process-wide stat cache, guarded by importStatMu.
	importStatMu sync.Mutex
	//nolint:gochecknoglobals // guarded by importStatMu.
	importStatByRepo = map[string]statSkipRecord{}
	//nolint:gochecknoglobals // counts warm stat-cache hits; read by tests/benchmarks.
	importStatHits atomic.Int64
)

// ResetImportStatCacheForTest clears the stat cache and its hit counter.
func ResetImportStatCacheForTest() {
	importStatMu.Lock()
	importStatByRepo = map[string]statSkipRecord{}
	importStatMu.Unlock()
	importStatHits.Store(0)
}

// ImportStatCacheHits returns how many ImportRepoIfChanged calls answered from
// the stat fingerprint without hashing files or opening a store.
func ImportStatCacheHits() int64 {
	return importStatHits.Load()
}

// repoFingerprintFor stats every file the repo import can consume. It reports
// false (bypass the cache) when a stat fails for anything but a missing file.
func repoFingerprintFor(root string) (repoFingerprint, bool) {
	tracked := []string{
		store.ProjectConfigTOMLPath(root),
		store.ProjectConfigYAMLPath(root),
		filepath.Join(root, ".fabrik", "export", "issues.jsonl"),
		filepath.Join(root, ".fabrik", "export", "observations.jsonl"),
		filepath.Join(root, ".fabrik", "export", "canvas.jsonl"),
	}
	fp := make(repoFingerprint, len(tracked)+4)
	for _, path := range tracked {
		stamp, ok := statFingerprint(path)
		if !ok {
			return nil, false
		}
		fp[path] = stamp
	}
	flowsDir := store.RepoFlowsDir(root)
	entries, err := os.ReadDir(flowsDir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, false
		}
		fp[flowsDir] = repoFileStamp{size: absentFileSize}
		return fp, true
	}
	fp[flowsDir] = repoFileStamp{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		path := filepath.Join(flowsDir, entry.Name())
		stamp, ok := statFingerprint(path)
		if !ok {
			return nil, false
		}
		fp[path] = stamp
	}
	return fp, true
}

// statFingerprint returns the size+mtime stamp of path. A missing file is a
// valid, cacheable stamp; every other stat error bypasses the cache.
func statFingerprint(path string) (repoFileStamp, bool) {
	info, err := os.Stat(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return repoFileStamp{size: absentFileSize}, true
		}
		return repoFileStamp{}, false
	}
	return repoFileStamp{size: info.Size(), mtime: info.ModTime().UnixNano()}, true
}

func fingerprintsEqual(a, b repoFingerprint) bool {
	if len(a) != len(b) {
		return false
	}
	for path, stamp := range a {
		if b[path] != stamp {
			return false
		}
	}
	return true
}

// cachedStatSkip reports whether fp matches the last successful import and
// returns the skip reasons that import produced.
func cachedStatSkip(root string, fp repoFingerprint) ([]string, bool) {
	importStatMu.Lock()
	record, ok := importStatByRepo[root]
	importStatMu.Unlock()
	if !ok || !fingerprintsEqual(record.fp, fp) {
		return nil, false
	}
	importStatHits.Add(1)
	return append([]string(nil), record.skipped...), true
}

func storeStatFingerprint(root string, fp repoFingerprint, skipped []string) {
	importStatMu.Lock()
	defer importStatMu.Unlock()
	if len(importStatByRepo) >= importStatCacheMaxRepos {
		importStatByRepo = map[string]statSkipRecord{}
	}
	importStatByRepo[root] = statSkipRecord{fp: fp, skipped: append([]string(nil), skipped...)}
}

// statSkipReasons mirrors importRepo's skip reporting for an unchanged repo, so
// the warm path stays observably identical to the hash path.
func statSkipReasons(root string, fp repoFingerprint, cfg store.ProjectConfig) []string {
	var skipped []string
	issuesPath := filepath.Join(root, ".fabrik", "export", "issues.jsonl")
	memoryPath := filepath.Join(root, ".fabrik", "export", "observations.jsonl")
	canvasPath := filepath.Join(root, ".fabrik", "export", "canvas.jsonl")
	snapshotReasons := []struct {
		enabled bool
		path    string
		label   string
	}{
		{cfg.Sync.Issues, issuesPath, "issues"},
		{cfg.Sync.Memory, memoryPath, "memory"},
		{cfg.Sync.Canvas, canvasPath, "canvas"},
	}
	for _, snapshot := range snapshotReasons {
		switch stamp := fp[snapshot.path]; {
		case !snapshot.enabled:
			skipped = append(skipped, snapshot.label+" disabled")
		case stamp.size == absentFileSize:
			skipped = append(skipped, snapshot.label+":missing")
		default:
			skipped = append(skipped, snapshot.label+":unchanged")
		}
	}
	if stamp, ok := fp[store.RepoFlowsDir(root)]; !ok || stamp.size == absentFileSize {
		skipped = append(skipped, "flows:missing")
	} else {
		skipped = append(skipped, "flows:unchanged")
	}
	return skipped
}

// --- helpers ---------------------------------------------------------------

func normalizeRepoRoot(repoRoot string) (string, error) {
	root := strings.TrimSpace(repoRoot)
	if root == "" {
		return "", os.ErrInvalid
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func repoStorageKey(repoRoot string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(repoRoot)))
	return hex.EncodeToString(sum[:])[:16]
}

// issuesSourceKey names the issues snapshot of one repo in the store's sync state.
func issuesSourceKey(storageKey string) string {
	return "repo:" + storageKey + ":issues"
}

// exportIssuesTo writes the repo's own snapshot, or a copy when dst is another tree.
func exportIssuesTo(ctx context.Context, st *issuestore.Store, root, dst string) (int, error) {
	if dst == root {
		return Issues(ctx, st)
	}
	return IssuesTo(ctx, st, filepath.Join(dst, ".fabrik", "export", "issues.jsonl"))
}

func hashFileIfPresent(path string) (string, bool, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}
	defer closeQuiet(f)
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", false, err
	}
	return hex.EncodeToString(h.Sum(nil)), true, nil
}

func hashFlowDir(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".yaml") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		sum, ok, herr := hashFileIfPresent(filepath.Join(dir, name))
		if herr != nil {
			return "", herr
		}
		if !ok {
			continue
		}
		if _, werr := io.WriteString(h, name+"\x00"+sum+"\x00"); werr != nil {
			return "", werr
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
