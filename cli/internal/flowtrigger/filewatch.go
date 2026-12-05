package flowtrigger

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// FileWatchSpec configures a debounced file watcher for one armed workflow trigger node.
type FileWatchSpec struct {
	WorkflowID   string
	WorkflowSlug string
	NodeID       string
	RepoPath     string
	Paths        []string
	Ignore       []string
	Events       []string
	DebounceMs   int
}

// FileWatchBatch reports coalesced file changes for a FileWatchSpec.
type FileWatchBatch struct {
	Event string
	Files []string
	Spec  FileWatchSpec
}

func defaultIgnoredWatchDirs() map[string]bool {
	return map[string]bool{
		".git":         true,
		"node_modules": true,
		"dist":         true,
		"build":        true,
		".fabrik":      true,
		".next":        true,
		".nuxt":        true,
		".svelte-kit":  true,
		"target":       true,
		"vendor":       true,
		".venv":        true,
		"venv":         true,
		"__pycache__":  true,
		".cache":       true,
		".turbo":       true,
		"out":          true,
		"bin":          true,
		"obj":          true,
		"coverage":     true,
		".gradle":      true,
		".worktrees":   true,
	}
}

type fileStatSnapshot struct {
	modUnixNano int64
	size        int64
}

// Watcher polls watched repo trees every 1s using stdlib WalkDir and coalesces matching events.
type Watcher struct {
	onBatch   func(FileWatchBatch)
	snapshots map[string]map[string]fileStatSnapshot // repoPath -> relSlashPath -> stat
	pending   map[string]*pendingWatchBatch          // specKey -> pending batch
	cancel    context.CancelFunc
	specs     []FileWatchSpec
	mu        sync.Mutex
}

type pendingWatchBatch struct {
	files map[string]bool
	timer *time.Timer
	event string
	spec  FileWatchSpec
}

func NewWatcher(onBatch func(FileWatchBatch)) *Watcher {
	return &Watcher{
		onBatch:   onBatch,
		snapshots: map[string]map[string]fileStatSnapshot{},
		pending:   map[string]*pendingWatchBatch{},
	}
}

// Configure replaces the active watch specs and begins polling when len(specs) > 0.
func (w *Watcher) Configure(ctx context.Context, specs []FileWatchSpec) {
	w.Stop()
	if len(specs) == 0 {
		return
	}
	repos := map[string]bool{}
	for _, sp := range specs {
		if strings.TrimSpace(sp.RepoPath) != "" {
			repos[filepath.Clean(sp.RepoPath)] = true
		}
	}
	snaps := make(map[string]map[string]fileStatSnapshot, len(repos))
	for repo := range repos {
		snaps[repo] = scanRepoSnapshot(repo)
	}

	w.mu.Lock()
	w.specs = append([]FileWatchSpec(nil), specs...)
	w.snapshots = snaps
	runCtx, cancel := context.WithCancel(ctx)
	w.cancel = cancel
	w.mu.Unlock()

	go w.loop(runCtx)
}

func (w *Watcher) Stop() {
	w.mu.Lock()
	if w.cancel != nil {
		w.cancel()
		w.cancel = nil
	}
	for k, p := range w.pending {
		if p.timer != nil {
			p.timer.Stop()
		}
		delete(w.pending, k)
	}
	w.specs = nil
	w.mu.Unlock()
}

func (w *Watcher) loop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.PollOnce()
		}
	}
}

// PollOnce scans configured repos once and schedules debounced batches for any detected changes.
func (w *Watcher) PollOnce() {
	w.mu.Lock()
	specs := append([]FileWatchSpec(nil), w.specs...)
	prevSnaps := w.snapshots
	w.mu.Unlock()

	if len(specs) == 0 {
		return
	}
	repos := map[string]bool{}
	for _, sp := range specs {
		if sp.RepoPath != "" {
			repos[filepath.Clean(sp.RepoPath)] = true
		}
	}
	changesByRepo := map[string][]fileChange{}
	nextSnaps := map[string]map[string]fileStatSnapshot{}
	for repo := range repos {
		cur := scanRepoSnapshot(repo)
		nextSnaps[repo] = cur
		prev := prevSnaps[repo]
		if prev == nil {
			continue
		}
		changesByRepo[repo] = diffSnapshots(prev, cur)
	}

	w.mu.Lock()
	w.snapshots = nextSnaps
	for _, sp := range specs {
		changes := changesByRepo[filepath.Clean(sp.RepoPath)]
		for _, ch := range changes {
			if watchMatches(sp, ch.path, ch.event) {
				w.queueChangeLocked(sp, ch)
			}
		}
	}
	w.mu.Unlock()
}

type fileChange struct {
	path  string
	event string
}

func (w *Watcher) queueChangeLocked(sp FileWatchSpec, ch fileChange) {
	key := sp.WorkflowID + ":" + sp.NodeID
	p, exists := w.pending[key]
	if !exists {
		p = &pendingWatchBatch{
			spec:  sp,
			event: ch.event,
			files: map[string]bool{},
		}
		w.pending[key] = p
	}
	p.files[ch.path] = true
	if p.timer != nil {
		p.timer.Stop()
	}
	debounce := time.Duration(sp.DebounceMs) * time.Millisecond
	if debounce <= 0 {
		debounce = 1500 * time.Millisecond
	}
	p.timer = time.AfterFunc(debounce, func() {
		w.flushBatch(key)
	})
}

func (w *Watcher) flushBatch(key string) {
	w.mu.Lock()
	p, ok := w.pending[key]
	if !ok {
		w.mu.Unlock()
		return
	}
	delete(w.pending, key)
	files := make([]string, 0, len(p.files))
	for f := range p.files {
		files = append(files, f)
	}
	sort.Strings(files)
	batch := FileWatchBatch{
		Spec:  p.spec,
		Event: p.event,
		Files: files,
	}
	cb := w.onBatch
	w.mu.Unlock()
	if cb != nil && len(batch.Files) > 0 {
		cb(batch)
	}
}

func watchMatches(sp FileWatchSpec, relPath, event string) bool {
	if len(sp.Events) > 0 {
		allowed := false
		for _, ev := range sp.Events {
			if strings.EqualFold(strings.TrimSpace(ev), event) {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}
	if len(sp.Ignore) > 0 && MatchAnyGlob(sp.Ignore, relPath) {
		return false
	}
	if len(sp.Paths) > 0 && !MatchAnyGlob(sp.Paths, relPath) {
		return false
	}
	return true
}

func scanRepoSnapshot(repo string) map[string]fileStatSnapshot {
	out := map[string]fileStatSnapshot{}
	info, err := os.Stat(repo)
	if err != nil || !info.IsDir() {
		return out
	}
	ignored := defaultIgnoredWatchDirs()
	// #nosec G122 -- WalkDir reads file metadata inside validated repo root while skipping default ignored dirs.
	//nolint:errcheck // best-effort scan: walk errors are skipped per entry.
	_ = filepath.WalkDir(repo, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // best-effort scan: skip unreadable entries.
		}
		name := d.Name()
		if d.IsDir() {
			if path != repo && ignored[name] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(repo, path)
		if rerr != nil {
			return nil //nolint:nilerr // skip unresolvable paths.
		}
		fi, ferr := d.Info()
		if ferr != nil {
			return nil //nolint:nilerr // skip unreadable stat.
		}
		out[filepath.ToSlash(rel)] = fileStatSnapshot{
			modUnixNano: fi.ModTime().UnixNano(),
			size:        fi.Size(),
		}
		return nil
	})
	return out
}

func diffSnapshots(prev, cur map[string]fileStatSnapshot) []fileChange {
	var changes []fileChange
	for path, curStat := range cur {
		prevStat, ok := prev[path]
		if !ok {
			changes = append(changes, fileChange{path: path, event: "create"})
			continue
		}
		if curStat.modUnixNano != prevStat.modUnixNano || curStat.size != prevStat.size {
			changes = append(changes, fileChange{path: path, event: "write"})
		}
	}
	for path := range prev {
		if _, ok := cur[path]; !ok {
			changes = append(changes, fileChange{path: path, event: "remove"})
		}
	}
	return changes
}
