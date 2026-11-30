package wiki

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

// statusCacheTTL bounds how long a full CheckStatus result (including git state) is reused.
const statusCacheTTL = 5 * time.Second

type fileStamp struct {
	path   string
	mtime  int64
	size   int64
	exists bool
}

func stampFile(path string) fileStamp {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{path: path}
	}
	return fileStamp{path: path, mtime: fi.ModTime().UnixNano(), size: fi.Size(), exists: true}
}

type manifestCacheEntry struct {
	manifest Manifest
	stamp    fileStamp
}

type statusCacheEntry struct {
	at       time.Time
	sources  []fileStamp
	manifest fileStamp
	res      StatusResult
}

type hashCacheEntry struct {
	sha   string
	mtime int64
	size  int64
}

var (
	//nolint:gochecknoglobals // process-wide wiki manifest cache, guarded by wikiCacheMu.
	wikiCacheMu sync.Mutex
	//nolint:gochecknoglobals // process-wide wiki manifest cache, guarded by wikiCacheMu.
	manifestCache = map[string]manifestCacheEntry{}
	//nolint:gochecknoglobals // process-wide wiki status cache, guarded by wikiCacheMu.
	statusCache = map[string]statusCacheEntry{}
	//nolint:gochecknoglobals // process-wide file hash cache, guarded by wikiCacheMu.
	hashCache = map[string]hashCacheEntry{}
	//nolint:gochecknoglobals // process-wide file hash cache bound, guarded by wikiCacheMu.
	hashCacheLimit = 50000
)

// invalidateWikiCaches drops cached manifests and status results. File hashes stay cached
// because they are validated against mtime and size on every use.
func invalidateWikiCaches() {
	wikiCacheMu.Lock()
	defer wikiCacheMu.Unlock()
	manifestCache = map[string]manifestCacheEntry{}
	statusCache = map[string]statusCacheEntry{}
}

// loadManifestCached returns the manifest for outDir, re-parsing only when the file's
// mtime or size changed. The returned Pages slice is a private copy.
func loadManifestCached(outDir string) (Manifest, error) {
	path := filepath.Join(outDir, "manifest.json")
	stamp := stampFile(path)
	if !stamp.exists {
		return Manifest{}, &os.PathError{Op: "open", Path: path, Err: os.ErrNotExist}
	}
	wikiCacheMu.Lock()
	ent, ok := manifestCache[path]
	wikiCacheMu.Unlock()
	if ok && ent.stamp == stamp {
		return cloneManifest(ent.manifest), nil
	}
	raw, err := os.ReadFile(path) //nolint:gosec // G304: path is outDir + fixed manifest.json.
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, err
	}
	wikiCacheMu.Lock()
	manifestCache[path] = manifestCacheEntry{stamp: stamp, manifest: m}
	wikiCacheMu.Unlock()
	return cloneManifest(m), nil
}

func cloneManifest(m Manifest) Manifest {
	m.Pages = append([]PageRecord(nil), m.Pages...)
	return m
}

func cloneStatus(s StatusResult) StatusResult {
	s.Pages = append([]PageRecord(nil), s.Pages...)
	s.StaleFiles = append([]string(nil), s.StaleFiles...)
	return s
}

// hashFileCached is HashFile, but re-hashes only when mtime or size changed.
func hashFileCached(repoRoot, relPath string) string {
	abs := filepath.Join(repoRoot, filepath.FromSlash(relPath))
	fi, err := os.Stat(abs)
	if err != nil || fi.IsDir() {
		return ""
	}
	mt, sz := fi.ModTime().UnixNano(), fi.Size()
	wikiCacheMu.Lock()
	ent, ok := hashCache[abs]
	wikiCacheMu.Unlock()
	if ok && ent.mtime == mt && ent.size == sz {
		return ent.sha
	}
	sha := HashFile(repoRoot, relPath)
	if sha == "" {
		return ""
	}
	wikiCacheMu.Lock()
	if len(hashCache) >= hashCacheLimit {
		hashCache = map[string]hashCacheEntry{}
	}
	hashCache[abs] = hashCacheEntry{mtime: mt, size: sz, sha: sha}
	wikiCacheMu.Unlock()
	return sha
}

func statusCacheKey(root, outDir string) string { return root + "\x00" + outDir }

func sourceStamps(root, outDir string, pages []PageRecord) []fileStamp {
	var out []fileStamp
	for i := range pages {
		p := &pages[i]
		out = append(out, stampFile(filepath.Join(outDir, filepath.FromSlash(p.Path))))
		for rel := range p.SourceHashes {
			if IsGeneratedPath(rel) {
				continue
			}
			out = append(out, stampFile(filepath.Join(root, filepath.FromSlash(rel))))
		}
	}
	return out
}

func stampsUnchanged(old []fileStamp) bool {
	for _, s := range old {
		if stampFile(s.path) != s {
			return false
		}
	}
	return true
}

// cachedStatusPeek returns the last computed status for (root, outDir) if its manifest is
// still the one on disk, regardless of age. It never runs git or hashes files.
func cachedStatusPeek(root, outDir string) (StatusResult, bool) {
	stamp := stampFile(filepath.Join(outDir, "manifest.json"))
	wikiCacheMu.Lock()
	ent, ok := statusCache[statusCacheKey(root, outDir)]
	wikiCacheMu.Unlock()
	if !ok || ent.manifest != stamp {
		return StatusResult{}, false
	}
	return cloneStatus(ent.res), true
}

// CheckStatus evaluates live staleness of an existing wiki against current workspace files and git state.
// Results are cached for a few seconds (keyed by repo, output dir and manifest mtime); a cached
// result is dropped early when any page or source file changes on disk.
func CheckStatus(ctx context.Context, runner exec.Runner, repoPath, outOverride string) (StatusResult, error) {
	root, err := ResolveRepo(repoPath) //nolint:contextcheck
	if err != nil {
		return StatusResult{}, err
	}
	outDir := ResolveOutDir(root, outOverride)
	key := statusCacheKey(root, outDir)
	mstamp := stampFile(filepath.Join(outDir, "manifest.json"))

	wikiCacheMu.Lock()
	ent, ok := statusCache[key]
	wikiCacheMu.Unlock()
	if ok && ent.manifest == mstamp && time.Since(ent.at) < statusCacheTTL && stampsUnchanged(ent.sources) {
		return cloneStatus(ent.res), nil
	}

	res, pages, err := computeStatus(ctx, runner, root, outDir)
	if err != nil {
		return res, err
	}
	wikiCacheMu.Lock()
	statusCache[key] = statusCacheEntry{
		manifest: mstamp,
		at:       time.Now(),
		sources:  sourceStamps(root, outDir, pages),
		res:      cloneStatus(res),
	}
	wikiCacheMu.Unlock()
	return res, nil
}

func computeStatus(ctx context.Context, runner exec.Runner, root, outDir string) (StatusResult, []PageRecord, error) {
	siteDir := filepath.Join(outDir, "site")
	_, siteErr := os.Stat(filepath.Join(siteDir, "index.html"))

	res := StatusResult{
		OutDir:     outDir,
		SiteExists: siteErr == nil,
		SiteDir:    siteDir,
		CurrentGit: CollectProvenance(ctx, runner, root, ""),
	}

	m, err := loadManifestCached(outDir)
	if err != nil {
		if os.IsNotExist(err) {
			res.Exists = false
			res.Stale = true
			return res, nil, nil
		}
		return res, nil, err
	}
	res.Exists = true
	res.Generated = m.Provenance
	res.PagesTotal = len(m.Pages)
	res.Capabilities = len(m.Capabilities)

	staleFileSet := map[string]bool{}
	for i := range m.Pages {
		p := &m.Pages[i]
		reasons := pageStaleReasons(root, outDir, p)
		if len(reasons) > 0 {
			p.Stale = true
			p.StaleReasons = reasons
			res.Stale = true
			res.StalePages++
			for _, f := range reasons {
				staleFileSet[f] = true
			}
		}
	}
	if res.CurrentGit.GitCommit != "" && m.Provenance.GitCommit != "" &&
		res.CurrentGit.GitCommit != m.Provenance.GitCommit {
		res.Stale = true
	}
	if res.CurrentGit.GitDirty && !m.Provenance.GitDirty {
		res.Stale = true
	}
	for f := range staleFileSet {
		res.StaleFiles = append(res.StaleFiles, f)
	}
	sort.Strings(res.StaleFiles)
	res.Pages = m.Pages
	return res, m.Pages, nil
}
