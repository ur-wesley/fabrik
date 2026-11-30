package repopath

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const fileIndexTTL = 30 * time.Second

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

type indexEntry struct {
	at    time.Time
	paths []string
}

// FileIndex caches repository relative file paths for fast basename/suffix resolution.
type FileIndex struct {
	entries map[string]indexEntry
	ttl     time.Duration
	mu      sync.Mutex
}

//nolint:gochecknoglobals // process-wide shared file index; internally synchronized with a mutex and TTL.
var defaultIndex = NewFileIndex(fileIndexTTL)

// NewFileIndex constructs a FileIndex with the given cache TTL.
func NewFileIndex(ttl time.Duration) *FileIndex {
	return &FileIndex{
		entries: make(map[string]indexEntry),
		ttl:     ttl,
	}
}

// Files returns the cached or freshly walked relative slash-separated file paths under absRepo.
func (idx *FileIndex) Files(absRepo string) ([]string, error) {
	absRepo, err := filepath.Abs(absRepo)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	idx.mu.Lock()
	if hit, ok := idx.entries[absRepo]; ok && now.Sub(hit.at) <= idx.ttl {
		paths := hit.paths
		idx.mu.Unlock()
		return paths, nil
	}
	idx.mu.Unlock()

	paths, err := walkRepoFiles(absRepo)
	if err != nil {
		return nil, err
	}
	idx.mu.Lock()
	idx.entries[absRepo] = indexEntry{at: now, paths: paths}
	idx.mu.Unlock()
	return paths, nil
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
	qLower := strings.ToLower(query)
	paths, err := idx.Files(absRepo)
	if err != nil {
		return "", false
	}
	var matches []string
	for _, p := range paths {
		pLower := strings.ToLower(p)
		if pLower == qLower {
			matches = append(matches, p)
			continue
		}
		if strings.HasSuffix(pLower, "/"+qLower) {
			matches = append(matches, p)
			continue
		}
		if !strings.Contains(query, "/") && strings.ToLower(filepath.Base(p)) == qLower {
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
		return nil
	})
	return paths, err
}
