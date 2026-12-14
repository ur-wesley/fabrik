package repopath

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	fileIndexTTL        = 30 * time.Second
	maxIndexedRepoFiles = 50000
	maxCachedRepos      = 16
)

//nolint:gochecknoglobals // process-wide directory table; immutable after init, safe for concurrent reads.
var ignoredDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	".fabrik":      true,
	"dist":         true,
	"build":        true,
	"vendor":       true,
	"target":       true,
	".next":        true,
	".turbo":       true,
	".cache":       true,
	"__pycache__":  true,
	".venv":        true,
	"venv":         true,
	"coverage":     true,
	"bin":          true,
	"obj":          true,
}

// indexEntry is one repo's path table. byLower and byBase are built once per
// directory walk and never mutated, so FindUnique answers exact and basename
// lookups in O(1) instead of scanning (and re-lowercasing) every path per ref.
type indexEntry struct {
	at      time.Time
	paths   []string
	byLower map[string]string   // lowercase slash path -> original rel path
	byBase  map[string][]string // lowercase basename -> original rel paths
}

type indexFlight struct {
	done  chan struct{}
	paths []string
	err   error
}

// FileIndex caches repository relative file paths for fast basename/suffix resolution.
type FileIndex struct {
	entries  map[string]indexEntry
	inflight map[string]*indexFlight
	ttl      time.Duration
	mu       sync.Mutex
}

//nolint:gochecknoglobals // process-wide shared file index; internally synchronized with a mutex and TTL.
var defaultIndex = NewFileIndex(fileIndexTTL)

// NewFileIndex constructs a FileIndex with the given cache TTL.
func NewFileIndex(ttl time.Duration) *FileIndex {
	return &FileIndex{
		entries:  make(map[string]indexEntry),
		inflight: make(map[string]*indexFlight),
		ttl:      ttl,
	}
}

// newIndexEntry builds the lookup maps for one walked directory listing.
func newIndexEntry(at time.Time, paths []string) indexEntry {
	byLower := make(map[string]string, len(paths))
	byBase := make(map[string][]string, len(paths))
	for _, p := range paths {
		lower := strings.ToLower(p)
		byLower[lower] = p
		base := lower
		if slash := strings.LastIndexByte(lower, '/'); slash >= 0 {
			base = lower[slash+1:]
		}
		byBase[base] = append(byBase[base], p)
	}
	return indexEntry{at: at, paths: paths, byLower: byLower, byBase: byBase}
}

func (idx *FileIndex) pruneLocked(now time.Time) {
	for k, entry := range idx.entries {
		if now.Sub(entry.at) > idx.ttl {
			delete(idx.entries, k)
		}
	}
	for len(idx.entries) >= maxCachedRepos {
		var oldestKey string
		var oldestAt time.Time
		for k, entry := range idx.entries {
			if oldestKey == "" || entry.at.Before(oldestAt) {
				oldestKey = k
				oldestAt = entry.at
			}
		}
		if oldestKey == "" {
			break
		}
		delete(idx.entries, oldestKey)
	}
}

// Files returns the cached or freshly walked relative slash-separated file paths under absRepo.
func (idx *FileIndex) Files(absRepo string) ([]string, error) {
	entry, err := idx.lookup(absRepo)
	if err != nil {
		return nil, err
	}
	return entry.paths, nil
}

// lookup returns the cached or freshly built index entry for absRepo.
func (idx *FileIndex) lookup(absRepo string) (indexEntry, error) {
	absRepo, err := filepath.Abs(absRepo)
	if err != nil {
		return indexEntry{}, err
	}
	now := time.Now()
	idx.mu.Lock()
	if hit, ok := idx.entries[absRepo]; ok && now.Sub(hit.at) <= idx.ttl {
		idx.mu.Unlock()
		return hit, nil
	}
	if idx.inflight == nil {
		idx.inflight = make(map[string]*indexFlight)
	}
	if flight, ok := idx.inflight[absRepo]; ok {
		idx.mu.Unlock()
		<-flight.done
		if flight.err != nil {
			return indexEntry{}, flight.err
		}
		idx.mu.Lock()
		entry, cached := idx.entries[absRepo]
		idx.mu.Unlock()
		if cached {
			return entry, nil
		}
		// The entry was pruned between the flight finishing and this read; the
		// walked paths are still valid for this caller.
		return newIndexEntry(time.Now(), flight.paths), nil
	}
	flight := &indexFlight{done: make(chan struct{})}
	idx.inflight[absRepo] = flight
	idx.mu.Unlock()

	paths, err := walkRepoFiles(absRepo)
	finishedAt := time.Now()
	idx.mu.Lock()
	var entry indexEntry
	if err == nil {
		idx.pruneLocked(finishedAt)
		entry = newIndexEntry(finishedAt, paths)
		idx.entries[absRepo] = entry
	}
	delete(idx.inflight, absRepo)
	flight.paths = paths
	flight.err = err
	close(flight.done)
	idx.mu.Unlock()
	return entry, err
}

// FindUnique returns the sole relative path matching query by exact path, suffix, or basename.
func (idx *FileIndex) FindUnique(absRepo, query string) (string, bool) {
	query = strings.TrimSpace(query)
	query = strings.TrimPrefix(query, "@")
	query = strings.TrimPrefix(query, "./")
	query = strings.ReplaceAll(query, "\\", "/")
	if query == "" {
		return "", false
	}
	entry, err := idx.lookup(absRepo)
	if err != nil {
		return "", false
	}
	qLower := strings.ToLower(query)
	exact, hasExact := entry.byLower[qLower]
	slash := strings.LastIndexByte(qLower, '/')
	if slash < 0 {
		// Exact, suffix and basename matches collapse into "every path whose
		// basename equals the query", which byBase holds directly.
		matches := entry.byBase[qLower]
		if len(matches) != 1 {
			return "", false
		}
		return matches[0], true
	}
	// A suffix match must end in "/"+query, so its basename is the query's
	// basename; only those candidates can match.
	candidates := entry.byBase[qLower[slash+1:]]
	suffix := "/" + qLower
	matches := make([]string, 0, len(candidates)+1)
	if hasExact {
		matches = append(matches, exact)
	}
	for _, p := range candidates {
		if strings.HasSuffix(strings.ToLower(p), suffix) {
			matches = append(matches, p)
		}
	}
	if len(matches) != 1 {
		return "", false
	}
	return matches[0], true
}

func walkRepoFiles(root string) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(fullPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // skip unreadable paths, continue walk
		}
		if fullPath == root {
			return nil
		}
		if d.IsDir() {
			if ignoredDirs[strings.ToLower(d.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		relOS, err := filepath.Rel(root, fullPath)
		if err != nil {
			return nil //nolint:nilerr // skip paths that escape root, continue walk
		}
		rel := filepath.ToSlash(relOS)
		if strings.HasPrefix(rel, "../") || rel == "." {
			return nil
		}
		paths = append(paths, rel)
		if len(paths) >= maxIndexedRepoFiles {
			return filepath.SkipAll
		}
		return nil
	})
	return paths, err
}
