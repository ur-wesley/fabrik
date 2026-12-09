package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

const (
	defaultSuggestLimit = 25
	maxSuggestLimit     = 100
	browseMaxEntries    = 500
)

type scoredDir struct {
	entry os.DirEntry
	name  string
	score int
}

func stripOuterQuotes(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 2 {
		first, last := trimmed[0], trimmed[len(trimmed)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			return strings.TrimSpace(trimmed[1 : len(trimmed)-1])
		}
	}
	return trimmed
}

func isASCIIAlphaByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isPathLikeInput(stripped string) bool {
	if stripped == "" {
		return false
	}
	if strings.HasPrefix(stripped, "~") || strings.HasPrefix(stripped, "/") ||
		strings.HasPrefix(stripped, "\\") || strings.HasPrefix(stripped, ".") {
		return true
	}
	if strings.ContainsAny(stripped, "/\\") {
		return true
	}
	return runtime.GOOS == "windows" && len(stripped) >= 2 && isASCIIAlphaByte(stripped[0]) && stripped[1] == ':'
}

func isDirPath(p string) bool {
	if p == "" {
		return false
	}
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func dirEntryIsDir(baseDir string, e os.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	if e.Type()&os.ModeSymlink != 0 {
		return isDirPath(filepath.Join(baseDir, e.Name()))
	}
	return false
}

func makeDirEntry(cleanPath string, probeRepos bool) DirectoryEntry {
	name := filepath.Base(cleanPath)
	parent := filepath.Dir(cleanPath)
	if parent == cleanPath {
		name = cleanPath
		parent = ""
	}
	entry := DirectoryEntry{
		Path:   cleanPath,
		Name:   name,
		Parent: parent,
	}
	if probeRepos {
		entry.IsFabrik = repopath.IsFabrikRepo(cleanPath)
		entry.IsGit = repopath.IsGitRepo(cleanPath)
	}
	return entry
}

func matchDirScore(prefixLower, nameLower string) int {
	if prefixLower == "" {
		return 1
	}
	if nameLower == prefixLower {
		return 4
	}
	if strings.HasPrefix(nameLower, prefixLower) {
		return 3
	}
	if strings.Contains(nameLower, prefixLower) {
		return 2
	}
	pi := 0
	for i := 0; i < len(nameLower) && pi < len(prefixLower); i++ {
		if nameLower[i] == prefixLower[pi] {
			pi++
		}
	}
	if pi == len(prefixLower) {
		return 1
	}
	return 0
}

func resolveSuggestQuery(input, fallbackRoot string) (baseDir, prefix, exactPath, normalizedInput string) {
	stripped := stripOuterQuotes(input)
	if stripped == "" {
		return "", "", "", ""
	}
	if !isPathLikeInput(stripped) {
		return suggestSearchRoot(fallbackRoot, stripped)
	}

	if stripped == "~" || stripped == "~/" || stripped == "~\\" {
		home := repopath.CleanAbs("~")
		return home, "", home, home
	}

	hasTrailingSep := strings.HasSuffix(stripped, "/") || strings.HasSuffix(stripped, "\\")
	if runtime.GOOS == "windows" && len(stripped) == 2 && isASCIIAlphaByte(stripped[0]) && stripped[1] == ':' {
		hasTrailingSep = true
	}

	cleanTarget := repopath.CleanAbs(stripped)
	if cleanTarget == "" {
		return "", "", "", ""
	}
	if filepath.Dir(cleanTarget) == cleanTarget || stripped == "." || stripped == ".." {
		return cleanTarget, "", cleanTarget, cleanTarget
	}
	if hasTrailingSep {
		return cleanTarget, "", cleanTarget, cleanTarget
	}
	return filepath.Dir(cleanTarget), filepath.Base(cleanTarget), cleanTarget, cleanTarget
}

// suggestSearchRoot resolves the search root for non-path queries.
func suggestSearchRoot(fallbackRoot, stripped string) (baseDir, prefix, exactPath, normalizedInput string) {
	searchDir := ""
	if cleanFallback := repopath.CleanAbs(fallbackRoot); cleanFallback != "" {
		if isDirPath(cleanFallback) {
			searchDir = filepath.Dir(cleanFallback)
		}
	}
	if searchDir == "" {
		if home, err := os.UserHomeDir(); err == nil && isDirPath(home) {
			searchDir = home
		}
	}
	return searchDir, stripped, "", stripped
}

// SuggestDirectories returns normalized path info and matching subdirectories for autocomplete.
func (s *Service) SuggestDirectories(input, fallbackRoot string, limit int) (DirectorySuggestions, error) {
	if limit <= 0 {
		limit = defaultSuggestLimit
	} else if limit > maxSuggestLimit {
		limit = maxSuggestLimit
	}

	baseDir, prefix, exactPath, normalizedInput := resolveSuggestQuery(input, fallbackRoot)
	out := DirectorySuggestions{
		NormalizedInput: normalizedInput,
		BaseDir:         baseDir,
		Entries:         []DirectoryEntry{},
	}

	if exactPath != "" && isDirPath(exactPath) {
		entry := makeDirEntry(exactPath, true)
		out.ExactExists = true
		out.ExactEntry = &entry
	}
	if baseDir == "" {
		return out, nil
	}

	dirEntries, err := os.ReadDir(baseDir)
	if err != nil {
		return out, err
	}

	prefixLower := strings.ToLower(prefix)
	showHidden := strings.HasPrefix(prefix, ".")
	candidates := make([]scoredDir, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		if name == "" || (!showHidden && strings.HasPrefix(name, ".")) {
			continue
		}
		if !dirEntryIsDir(baseDir, de) {
			continue
		}
		score := matchDirScore(prefixLower, strings.ToLower(name))
		if score == 0 {
			continue
		}
		candidates = append(candidates, scoredDir{entry: de, name: name, score: score})
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		li, lj := strings.ToLower(candidates[i].name), strings.ToLower(candidates[j].name)
		if li != lj {
			return li < lj
		}
		return candidates[i].name < candidates[j].name
	})

	probeCap := limit * 3
	if probeCap < 60 {
		probeCap = 60
	}
	if len(candidates) > probeCap {
		candidates = candidates[:probeCap]
	}

	out.Entries = make([]DirectoryEntry, 0, len(candidates))
	scoredByPath := make(map[string]int, len(candidates))
	for _, c := range candidates {
		fullPath := repopath.CleanAbs(filepath.Join(baseDir, c.name))
		scoredByPath[fullPath] = c.score
		out.Entries = append(out.Entries, makeDirEntry(fullPath, true))
	}

	sort.Slice(out.Entries, func(i, j int) bool {
		si, sj := scoredByPath[out.Entries[i].Path], scoredByPath[out.Entries[j].Path]
		if si != sj {
			return si > sj
		}
		if out.Entries[i].IsFabrik != out.Entries[j].IsFabrik {
			return out.Entries[i].IsFabrik
		}
		if out.Entries[i].IsGit != out.Entries[j].IsGit {
			return out.Entries[i].IsGit
		}
		li, lj := strings.ToLower(out.Entries[i].Name), strings.ToLower(out.Entries[j].Name)
		if li != lj {
			return li < lj
		}
		return out.Entries[i].Name < out.Entries[j].Name
	})

	if len(out.Entries) > limit {
		out.Entries = out.Entries[:limit]
	}
	return out, nil
}

// ResolveInitialDialogDir resolves an existing starting directory for the native folder picker.
func ResolveInitialDialogDir(initialDir string) string {
	clean := repopath.CleanAbs(initialDir)
	if clean != "" {
		if isDirPath(clean) {
			return clean
		}
		parent := filepath.Dir(clean)
		if parent != "" && isDirPath(parent) {
			return parent
		}
	}
	if home, err := os.UserHomeDir(); err == nil && isDirPath(home) {
		return home
	}
	return ""
}

// BrowseDirectories lists the immediate subdirectories of dir together with the navigation
// metadata the project picker needs. An empty dir starts at the parent of the first recent
// repository that still exists, or at the user's home folder when there is none.
func (s *Service) BrowseDirectories(dir string, showHidden bool) (DirectoryBrowseResult, error) {
	out := DirectoryBrowseResult{
		QuickPlaces: []QuickPlace{},
		Entries:     []DirectoryEntry{},
	}
	recents := s.RecentRepos()
	trimmed := strings.TrimSpace(dir)
	current := ""
	if trimmed == "" {
		current = defaultBrowseDir(recents)
	} else {
		current = repopath.CleanAbs(trimmed)
	}
	if current == "" {
		return out, errors.New("browse: no directory to list")
	}
	info, err := os.Stat(current)
	if err != nil {
		return out, fmt.Errorf("browse: %s: %w", current, err)
	}
	if !info.IsDir() {
		return out, fmt.Errorf("browse: not a directory: %s", current)
	}

	homeDir := ""
	if home, homeErr := os.UserHomeDir(); homeErr == nil {
		homeDir = repopath.CleanAbs(home)
	}

	out.CurrentDir = current
	if parent := filepath.Dir(current); parent != current {
		out.ParentDir = parent
	}
	out.HomeDir = homeDir
	out.QuickPlaces = browseQuickPlaces(recents, homeDir)
	out.IsFabrik = repopath.IsFabrikRepo(current)
	out.IsGit = repopath.IsGitRepo(current)

	entries, err := listBrowseDirs(current, showHidden)
	if err != nil {
		return out, err
	}
	out.Entries = entries
	return out, nil
}

// defaultBrowseDir picks the starting folder for an empty browse request: the parent of the first
// recent repository that still exists, else the user's home folder.
func defaultBrowseDir(recents []RecentRepo) string {
	for _, recent := range recents {
		clean := repopath.CleanAbs(recent.Path)
		if !isDirPath(clean) {
			continue
		}
		if parent := filepath.Dir(clean); isDirPath(parent) {
			return parent
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return repopath.CleanAbs(home)
}

// browseQuickPlaces builds the sidebar shortcuts: home, up to three recent parent folders, then the
// folder above home (Users on Windows and macOS, home on Linux). Paths are deduplicated.
func browseQuickPlaces(recents []RecentRepo, homeDir string) []QuickPlace {
	places := make([]QuickPlace, 0, 5)
	seen := make(map[string]bool, 5)
	add := func(place QuickPlace) {
		key := repopath.NormalizeKey(place.Path)
		if place.Path == "" || key == "" || seen[key] {
			return
		}
		seen[key] = true
		places = append(places, place)
	}

	if homeDir != "" && isDirPath(homeDir) {
		add(QuickPlace{ID: "home", Label: "Home", Path: homeDir, Icon: "home"})
	}

	homeParentKey := ""
	if homeDir != "" {
		homeParentKey = repopath.NormalizeKey(filepath.Dir(homeDir))
	}
	recentPlaces := 0
	for _, recent := range recents {
		if recentPlaces >= 3 {
			break
		}
		clean := repopath.CleanAbs(recent.Path)
		if !isDirPath(clean) {
			continue
		}
		parent := filepath.Dir(clean)
		if parent == clean || !isDirPath(parent) {
			continue
		}
		key := repopath.NormalizeKey(parent)
		if key == "" || key == homeParentKey {
			continue
		}
		add(QuickPlace{
			ID:    "place-recent-" + strconv.Itoa(recentPlaces),
			Label: filepath.Base(parent),
			Path:  parent,
			Icon:  "folder",
		})
		recentPlaces++
	}

	if homeDir != "" {
		if parentOfHome := filepath.Dir(homeDir); parentOfHome != homeDir &&
			filepath.Dir(parentOfHome) != parentOfHome && isDirPath(parentOfHome) {
			add(QuickPlace{ID: "users", Label: filepath.Base(parentOfHome), Path: parentOfHome, Icon: "folder"})
		}
	}
	return places
}

// listBrowseDirs returns the immediate subdirectories of dir, capped at browseMaxEntries and sorted
// case-insensitively by name.
func listBrowseDirs(dir string, showHidden bool) ([]DirectoryEntry, error) {
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("browse: read %s: %w", dir, err)
	}
	entries := make([]DirectoryEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		if name == "" || (!showHidden && strings.HasPrefix(name, ".")) {
			continue
		}
		if !dirEntryIsDir(dir, de) {
			continue
		}
		entries = append(entries, makeDirEntry(repopath.CleanAbs(filepath.Join(dir, name)), true))
		if len(entries) >= browseMaxEntries {
			break
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		li, lj := strings.ToLower(entries[i].Name), strings.ToLower(entries[j].Name)
		if li != lj {
			return li < lj
		}
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}
