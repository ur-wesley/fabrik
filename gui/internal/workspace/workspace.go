package workspace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

const fileScanCacheMaxEntries = 50000

type fileScanEntry struct {
	headerLang      string
	locLang         string
	size            int64
	modUnixNano     int64
	lines           int
	code            int
	comments        int
	blanks          int
	headerChecked   bool
	generatedHeader bool
	locChecked      bool
	locOK           bool
}

type fileScanCache struct {
	entries map[string]fileScanEntry
	mu      sync.RWMutex
}

func newFileScanCache() *fileScanCache {
	return &fileScanCache{
		entries: make(map[string]fileScanEntry, 1024),
	}
}

func (c *fileScanCache) get(fullPath string, size, modUnixNano int64) (fileScanEntry, bool) {
	if c == nil {
		return fileScanEntry{}, false
	}
	c.mu.RLock()
	entry, ok := c.entries[fullPath]
	c.mu.RUnlock()
	if !ok || entry.size != size || entry.modUnixNano != modUnixNano {
		return fileScanEntry{}, false
	}
	return entry, true
}

func (c *fileScanCache) putBatch(updates map[string]fileScanEntry) {
	if c == nil || len(updates) == 0 {
		return
	}
	c.mu.Lock()
	if len(c.entries)+len(updates) > fileScanCacheMaxEntries {
		c.entries = make(map[string]fileScanEntry, len(updates)+256)
	}
	for k, v := range updates {
		c.entries[k] = v
	}
	c.mu.Unlock()
}

type overviewFlight struct {
	done chan struct{}
	res  *ProjectOverview
	err  error
}

// Service handles workspace discovery, initialization, and repository health checks.
type Service struct {
	runner          *clirunner.Runner
	scanCache       *fileScanCache
	overviewFlights map[string]*overviewFlight
	recentRepos     []RecentRepo
	overviewMu      sync.Mutex
}

// NewService constructs a workspace Service seeded with the current working directory.
func NewService(runner *clirunner.Runner) *Service {
	wd, wdErr := os.Getwd()
	if wdErr != nil {
		wd = ""
	}
	cleanWD := repopath.CleanAbs(wd)
	if cleanWD == "" {
		cleanWD = wd
	}
	return &Service{
		runner: runner,
		recentRepos: []RecentRepo{
			{Path: cleanWD, Name: filepath.Base(cleanWD), Parent: filepath.Dir(cleanWD)},
		},
		scanCache:       newFileScanCache(),
		overviewFlights: make(map[string]*overviewFlight),
	}
}

// RecentRepos returns persisted recent repositories from canvas.db when present,
// falling back to the initial working directory on a fresh workspace. When the
// fallback directory is a plain container folder (neither a git nor a Fabrik
// repo), its project subdirectories are listed instead of the bare folder.
func (s *Service) RecentRepos() []RecentRepo {
	if raw, ok, err := canvasapi.GetGUIState("fabrik.workspace.v1"); err == nil && ok && strings.TrimSpace(raw) != "" {
		if out := recentReposFromGUIState(raw); len(out) > 0 {
			return out
		}
	}
	return s.fallbackRecentRepos()
}

// nonProjectDirs are common build/cache folder names that are never offered as
// project candidates when expanding a bare container folder.
var nonProjectDirs = map[string]bool{
	"node_modules": true,
	"dist":         true,
	"build":        true,
	"target":       true,
	"vendor":       true,
	"__pycache__":  true,
	"tmp":          true,
}

// fallbackRecentRepos returns the service's seed recent repos. If the seed is a
// single plain directory (not a git or Fabrik repo), its immediate non-hidden
// child folders are scanned: project children (with .git or .fabrik) win; when
// there are none, plain child folders (minus build/cache noise) are returned;
// the bare directory is returned only when nothing qualifies.
func (s *Service) fallbackRecentRepos() []RecentRepo {
	if len(s.recentRepos) != 1 {
		out := make([]RecentRepo, len(s.recentRepos))
		copy(out, s.recentRepos)
		return out
	}
	base := s.recentRepos[0]
	if repopath.IsGitRepo(base.Path) || repopath.IsFabrikRepo(base.Path) {
		return []RecentRepo{base}
	}
	entries, err := os.ReadDir(base.Path)
	if err != nil {
		return []RecentRepo{base}
	}
	var projectChildren, plainChildren []RecentRepo
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := repopath.CleanAbs(filepath.Join(base.Path, name))
		if !isDirFollowingSymlink(full, e) {
			continue
		}
		child := RecentRepo{Path: full, Name: name, Parent: base.Path}
		if repopath.IsGitRepo(full) || repopath.IsFabrikRepo(full) {
			projectChildren = append(projectChildren, child)
			continue
		}
		if nonProjectDirs[strings.ToLower(name)] {
			continue
		}
		plainChildren = append(plainChildren, child)
	}
	out := projectChildren
	if len(out) == 0 {
		out = plainChildren
	}
	if len(out) == 0 {
		return []RecentRepo{base}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

// isDirFollowingSymlink reports whether e under full is a directory, following symlinks.
func isDirFollowingSymlink(full string, e os.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	if e.Type()&os.ModeSymlink == 0 {
		return false
	}
	fi, err := os.Stat(full)
	return err == nil && fi.IsDir()
}

// recentReposFromGUIState parses persisted GUI workspace state: the selected tab, open tabs and
// recents, deduped by normalized path so open GUI tabs and projects beyond the recents cap survive.
func recentReposFromGUIState(raw string) []RecentRepo {
	var env struct {
		Recents     []string `json:"recents"`
		OpenTabs    []string `json:"openTabs"`
		SelectedTab string   `json:"selectedTab"`
		Context     struct {
			Recents     []string `json:"recents"`
			OpenTabs    []string `json:"openTabs"`
			SelectedTab string   `json:"selectedTab"`
		} `json:"context"`
	}
	if json.Unmarshal([]byte(raw), &env) != nil {
		return nil
	}
	openTabs := env.Context.OpenTabs
	if len(openTabs) == 0 {
		openTabs = env.OpenTabs
	}
	selected := strings.TrimSpace(env.Context.SelectedTab)
	if selected == "" {
		selected = strings.TrimSpace(env.SelectedTab)
	}
	recents := env.Context.Recents
	if len(recents) == 0 {
		recents = env.Recents
	}
	paths := make([]string, 0, len(openTabs)+len(recents)+1)
	if selected != "" {
		paths = append(paths, selected)
	}
	paths = append(paths, openTabs...)
	paths = append(paths, recents...)

	seen := make(map[string]bool, len(paths))
	var out []RecentRepo
	for _, p := range paths {
		clean := repopath.CleanAbs(p)
		if clean == "" {
			continue
		}
		key := repopath.NormalizeKey(clean)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, RecentRepo{
			Path:   clean,
			Name:   filepath.Base(clean),
			Parent: filepath.Dir(clean),
		})
	}
	return out
}

// DiscoverRepos scans the siblings of root for Fabrik repos.
// The root itself is listed first when it is a Fabrik repo.
func (s *Service) DiscoverRepos(root string) ([]RecentRepo, error) {
	abs := repopath.CleanAbs(root)
	if abs == "" {
		cwd, cwdErr := os.Getwd()
		if cwdErr != nil {
			cwd = ""
		}
		abs = repopath.CleanAbs(cwd)
	}
	parent := filepath.Dir(abs)
	entries, err := os.ReadDir(parent)
	if err != nil {
		return nil, clirunner.NewError("discover", "readdir", []string{parent}, err.Error())
	}

	var siblings []RecentRepo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := repopath.CleanAbs(filepath.Join(parent, e.Name()))
		if repopath.NormalizeKey(p) == repopath.NormalizeKey(abs) {
			continue
		}
		if repopath.IsFabrikRepo(p) {
			siblings = append(siblings, RecentRepo{Path: p, Name: e.Name(), Parent: parent})
		}
	}
	sort.Slice(siblings, func(i, j int) bool {
		return siblings[i].Name < siblings[j].Name
	})

	out := make([]RecentRepo, 0, len(siblings)+1)
	if repopath.IsFabrikRepo(abs) {
		out = append(out, RecentRepo{Path: abs, Name: filepath.Base(abs), Parent: parent})
	}
	out = append(out, siblings...)
	return out, nil
}

// IsFabrikRepo reports whether path holds a Fabrik issue store.
func (s *Service) IsFabrikRepo(path string) bool {
	return repopath.IsFabrikRepo(repopath.CleanAbs(path))
}

// IsGitRepo reports whether path is inside a git checkout.
func (s *Service) IsGitRepo(path string) bool {
	return repopath.IsGitRepo(repopath.CleanAbs(path))
}

// InitProject runs `fabrik init` for a fresh repo directory.
func (s *Service) InitProject(repo string, apps []string) (string, error) {
	cleanRepo := repopath.CleanAbs(repo)
	if cleanRepo == "" {
		return "", s.runner.ValidationError("", "init", []string{"init"}, "repository path is empty")
	}
	info, err := os.Stat(cleanRepo)
	if err != nil || !info.IsDir() {
		return "", s.runner.ValidationError(
			cleanRepo, "init", []string{"init", cleanRepo},
			fmt.Sprintf("repository directory does not exist: %s", cleanRepo),
		)
	}

	args := []string{"init", "--yes", "--skip-checks", "--json"}
	cleanApps := make([]string, 0, len(apps))
	for _, app := range apps {
		if trimmed := strings.TrimSpace(app); trimmed != "" {
			cleanApps = append(cleanApps, trimmed)
		}
	}
	if len(cleanApps) > 0 {
		args = append(args, "--apps", strings.Join(cleanApps, ","))
	}
	args = append(args, cleanRepo)

	out, err := s.runner.Run(cleanRepo, args...)
	if err != nil {
		return "", err
	}
	normalized, normErr := normalizeInitOutput(out)
	if normErr != nil {
		return "", clirunner.NewError("init", s.runner.ResolveBin(cleanRepo), args, normErr.Error())
	}
	return normalized, nil
}

func normalizeInitOutput(raw []byte) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "{}", nil
	}
	if json.Valid(trimmed) {
		return string(trimmed), nil
	}
	// Backwards-compatible fallback for older CLI binaries that emit advisory lines before JSON.
	lines := bytes.Split(trimmed, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		line := bytes.TrimSpace(lines[i])
		if len(line) > 0 && line[0] == '{' && json.Valid(line) {
			return string(line), nil
		}
	}
	return "", fmt.Errorf("unexpected init output: %s", string(trimmed))
}

// LiveStatus reports backend liveness for the footer status line.
func (s *Service) LiveStatus(repo string) LiveStatus {
	cleanRepo := repopath.CleanAbs(repo)
	st := LiveStatus{Repo: cleanRepo}
	dbPath := filepath.Join(cleanRepo, ".fabrik", "issues.db")
	fi, err := os.Stat(dbPath)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	best := fi.ModTime()
	if wf, lerr := canvasapi.ListenJSONPath(); lerr == nil && wf != "" {
		st.WatchFile = wf
		if wfi, werr := os.Stat(wf); werr == nil {
			st.Live = true
			if wfi.ModTime().After(best) {
				best = wfi.ModTime()
			}
		}
	}
	st.LastOk = best.UTC().Format(time.RFC3339)
	return st
}
