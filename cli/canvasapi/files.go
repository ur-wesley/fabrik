package canvasapi

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// ProjectFile represents one project-scope file available for @mentioning in Canvas Chat.
type ProjectFile struct {
	Path string `json:"path"`
	Dir  string `json:"dir"`
	Name string `json:"name"`
}

const (
	defaultProjectFileLimit = 40
	maxProjectFileLimit     = 100
	maxWalkedProjectFiles   = 12000
)

//nolint:gochecknoglobals // ignore-lists are intentionally package-level and read-only.
var ignoredProjectDirs = map[string]bool{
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

//nolint:gochecknoglobals // ignore-lists are intentionally package-level and read-only.
var ignoredProjectExts = map[string]bool{
	".exe":    true,
	".dll":    true,
	".so":     true,
	".dylib":  true,
	".a":      true,
	".o":      true,
	".db":     true,
	".db-shm": true,
	".db-wal": true,
	".sqlite": true,
	".zip":    true,
	".tar":    true,
	".gz":     true,
	".woff":   true,
	".woff2":  true,
	".ttf":    true,
	".eot":    true,
	".mp3":    true,
	".mp4":    true,
	".mov":    true,
	".wasm":   true,
}

func resolveProjectRepoPath(boardID, repoPath string) string {
	rp := strings.TrimSpace(repoPath)
	if rp != "" {
		return rp
	}
	bid := strings.TrimSpace(boardID)
	if bid == "" {
		return ""
	}
	ctx := background()
	board, err := canvasstore.GetBoard(ctx, bid)
	if err != nil {
		return ""
	}
	proj, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil || proj.RepoPath == nil {
		return ""
	}
	return strings.TrimSpace(*proj.RepoPath)
}

// scoredFile pairs a project file with its match score.
type scoredFile struct {
	file  ProjectFile
	score int
}

// sortScoredFiles orders matches by score, then path length, then path.
func sortScoredFiles(matches []scoredFile) {
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if len(matches[i].file.Path) != len(matches[j].file.Path) {
			return len(matches[i].file.Path) < len(matches[j].file.Path)
		}
		return matches[i].file.Path < matches[j].file.Path
	})
}

func scoreProjectFile(relLower, nameLower, q string) int {
	if q == "" {
		depth := strings.Count(relLower, "/")
		return 500 - depth*25 - minInt(len(relLower), 100)
	}
	if nameLower == q || relLower == q {
		return 1000 - minInt(len(relLower), 100)
	}
	if strings.HasPrefix(nameLower, q) {
		return 850 - minInt(len(nameLower), 80)
	}
	if strings.HasPrefix(relLower, q) {
		return 750 - minInt(len(relLower), 100)
	}
	if strings.Contains(nameLower, q) {
		return 650 - minInt(len(nameLower), 80)
	}
	if strings.Contains(relLower, q) {
		return 500 - minInt(len(relLower), 100)
	}
	if isSubsequenceMatch(relLower, q) {
		return 250 - minInt(len(relLower), 100)
	}
	return 0
}

func isSubsequenceMatch(haystack, needle string) bool {
	if needle == "" {
		return true
	}
	ni := 0
	nr := []rune(needle)
	for _, r := range haystack {
		if r == nr[ni] {
			ni++
			if ni == len(nr) {
				return true
			}
		}
	}
	return false
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ListProjectFiles returns project-relative files from the linked repository
// matching query (fuzzy/substring), ordered by relevance. Virtual projects or
// missing directories return an empty slice with nil error.
func ListProjectFiles(boardID, repoPath, query string, limit int) ([]ProjectFile, error) {
	if limit <= 0 {
		limit = defaultProjectFileLimit
	}
	if limit > maxProjectFileLimit {
		limit = maxProjectFileLimit
	}
	root := resolveProjectRepoPath(boardID, repoPath)
	if root == "" {
		return []ProjectFile{}, nil
	}
	info, err := os.Stat(root)
	//nolint:nilerr // missing or unreadable directories yield empty results by contract.
	if err != nil || !info.IsDir() {
		return []ProjectFile{}, nil
	}

	q := strings.ToLower(strings.TrimSpace(query))
	q = strings.TrimPrefix(q, "@")
	q = strings.ReplaceAll(q, "\\", "/")
	q = strings.TrimPrefix(q, "./")

	var matches []scoredFile
	walked := 0

	werr := filepath.WalkDir(root, func(fullPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			//nolint:nilerr // unreadable entries are skipped so one bad path cannot abort listing.
			return nil
		}
		if fullPath == root {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if ignoredProjectDirs[strings.ToLower(name)] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ignoredProjectExts[ext] {
			return nil
		}
		walked++
		if walked > maxWalkedProjectFiles {
			return fs.SkipAll
		}
		relOS, err := filepath.Rel(root, fullPath)
		if err != nil {
			//nolint:nilerr // unresolvable paths are skipped so one bad entry cannot abort listing.
			return nil
		}
		rel := filepath.ToSlash(relOS)
		if strings.HasPrefix(rel, "../") || rel == "." {
			return nil
		}
		relLower := strings.ToLower(rel)
		nameLower := strings.ToLower(name)
		score := scoreProjectFile(relLower, nameLower, q)
		if score <= 0 && q != "" {
			return nil
		}
		dir := path.Dir(rel)
		if dir == "." {
			dir = ""
		}
		matches = append(matches, scoredFile{
			file: ProjectFile{
				Path: rel,
				Dir:  dir,
				Name: name,
			},
			score: score,
		})
		return nil
	})
	if werr != nil {
		return []ProjectFile{}, werr
	}

	sortScoredFiles(matches)

	if len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]ProjectFile, len(matches))
	for i, m := range matches {
		out[i] = m.file
	}
	return out, nil
}
