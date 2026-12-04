package workspace

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

const taskScanMaxDepth = 2

//nolint:gochecknoglobals // process-wide ranking tables; immutable after init, safe for concurrent reads.
var runnerPriority = map[string]int{
	"mise":    0,
	"just":    1,
	"task":    2,
	"make":    3,
	"bun":     4,
	"pnpm":    5,
	"yarn":    6,
	"npm":     7,
	"deno":    8,
	"go":      9,
	"cargo":   10,
	"python":  11,
	"dotnet":  12,
	"maven":   13,
	"gradle":  14,
	"flutter": 15,
	"dart":    16,
}

//nolint:gochecknoglobals // process-wide ranking tables; immutable after init, safe for concurrent reads.
var categoryPriority = map[string]int{
	"dev":   0,
	"test":  1,
	"lint":  2,
	"build": 3,
	"other": 4,
}

type taskDir struct {
	abs string
	rel string
}

type taskCollector struct {
	root      string
	seen      map[string]bool
	binAvail  map[string]bool
	tasks     []RepoTaskItem
	hasRootSL bool
}

func newTaskCollector(root string) *taskCollector {
	return &taskCollector{
		root:     root,
		seen:     make(map[string]bool),
		binAvail: make(map[string]bool),
		tasks:    []RepoTaskItem{},
	}
}

func (c *taskCollector) isBinAvailable(bin string) bool {
	if bin == "" {
		return false
	}
	if ok, cached := c.binAvail[bin]; cached {
		return ok
	}
	_, err := exec.LookPath(bin)
	ok := err == nil
	c.binAvail[bin] = ok
	return ok
}

func (c *taskCollector) add(item RepoTaskItem, wrapperAbs string) {
	item.Name = strings.TrimSpace(item.Name)
	item.Command = strings.TrimSpace(item.Command)
	if item.Name == "" || item.Command == "" {
		return
	}
	wdKey := item.WorkingDir
	if wdKey == "" {
		wdKey = "."
	}
	item.ID = item.Runner + ":" + wdKey + ":" + item.Name
	if c.seen[item.ID] {
		return
	}
	c.seen[item.ID] = true

	if item.Category == "" {
		item.Category = classifyTaskCategory(item.Name, item.RawCommand+" "+item.Command)
	}
	item.RawCommand = previewCommand(item.RawCommand)
	item.Description = strings.TrimSpace(item.Description)

	if wrapperAbs != "" && fileExists(wrapperAbs) {
		item.RunnerAvailable = true
	} else {
		item.RunnerAvailable = c.isBinAvailable(item.RunnerBin)
	}
	c.tasks = append(c.tasks, item)
}

// DiscoverRepoTasks statically inspects repo for runnable tasks across task runners and language toolchains.
func (s *Service) DiscoverRepoTasks(repo string) (*RepoTaskDiscovery, error) {
	return DiscoverRepoTasks(repo)
}

// DiscoverRepoTasks statically inspects repo for runnable tasks across task runners
// (mise, just, task, make) and ecosystems (JS/TS, Go, Rust, Python, C#/.NET, Java).
func DiscoverRepoTasks(repo string) (*RepoTaskDiscovery, error) {
	clean := repopath.CleanAbs(repo)
	out := &RepoTaskDiscovery{
		RepoPath:    clean,
		Tasks:       []RepoTaskItem{},
		Runners:     []string{},
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if clean == "" {
		return out, nil
	}
	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		if err != nil {
			return nil, err
		}
		return out, nil
	}

	dirs := collectTaskScanDirs(clean, taskScanMaxDepth)
	c := newTaskCollector(clean)

	// Detect solution files at root first so multi-project .NET repos avoid redundant build/test rows.
	c.hasRootSL = hasDotnetSolution(clean)

	for _, d := range dirs {
		parseMiseTasks(c, d)
		parseJustTasks(c, d)
		parseTaskfileTasks(c, d)
		parseMakefileTasks(c, d)
		parsePackageJSONTasks(c, d)
		parseDenoTasks(c, d)
		parseGoTasks(c, d)
		parseCargoTasks(c, d)
		parseDartTasks(c, d)
		parsePythonTasks(c, d)
		parseDotnetTasks(c, d)
		parseMavenTasks(c, d)
		parseGradleTasks(c, d)
	}

	sortRepoTasks(c.tasks)
	out.Tasks = c.tasks
	out.Runners = collectUniqueRunners(c.tasks)
	return out, nil
}

func collectTaskScanDirs(root string, maxDepth int) []taskDir {
	dirs := []taskDir{{abs: root, rel: ""}}
	//nolint:errcheck // best-effort: unreadable entries are skipped in the callback; nothing to report.
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil //nolint:nilerr // skip unreadable or non-dir entries, continue walk
		}
		if p == root {
			return nil
		}
		name := d.Name()
		lower := strings.ToLower(name)
		if strings.HasPrefix(name, ".") || overviewIgnoredDirs[lower] {
			return filepath.SkipDir
		}
		relOS, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return filepath.SkipDir
		}
		rel := filepath.ToSlash(relOS)
		depth := strings.Count(rel, "/") + 1
		if depth > maxDepth {
			return filepath.SkipDir
		}
		dirs = append(dirs, taskDir{abs: p, rel: rel})
		return nil
	})
	return dirs
}

func classifyTaskCategory(name, cmd string) string {
	lowerName := strings.ToLower(name)
	lowerCmd := strings.ToLower(cmd)
	combined := lowerName + " " + lowerCmd

	for _, kw := range []string{"test", "spec", "e2e", "pytest", "verify"} {
		if strings.Contains(lowerName, kw) || containsToken(lowerCmd, kw) {
			return "test"
		}
	}
	for _, kw := range []string{"lint", "vet", "check", "fmt", "format", "guard", "clippy", "ruff", "typecheck"} {
		if strings.Contains(lowerName, kw) || containsToken(lowerCmd, kw) {
			return "lint"
		}
	}
	devKeywords := []string{
		"dev", "serve", "watch", "start", "bootrun", "spring-boot:run",
		"quarkus:dev", "quarkusdev", "exec:java",
	}
	for _, kw := range devKeywords {
		if strings.Contains(lowerName, kw) || strings.Contains(lowerCmd, kw) {
			return "dev"
		}
	}
	if lowerName == "run" || strings.HasPrefix(lowerName, "go run") ||
		strings.HasPrefix(lowerName, "cargo run") || strings.HasPrefix(lowerName, "dotnet run") {
		return "dev"
	}
	for _, kw := range []string{"build", "package", "compile", "bundle", "assemble", "restore"} {
		if strings.Contains(lowerName, kw) || containsToken(combined, kw) {
			return "build"
		}
	}
	return "other"
}

func containsToken(haystack, token string) bool {
	if haystack == "" || token == "" {
		return false
	}
	for _, field := range strings.FieldsFunc(haystack, func(r rune) bool {
		return r == ' ' || r == '\t' || r == ':' || r == '/' || r == '-' || r == '_' || r == '&' || r == ';'
	}) {
		if field == token {
			return true
		}
	}
	return false
}

func sortRepoTasks(tasks []RepoTaskItem) {
	sort.Slice(tasks, func(i, j int) bool {
		a, b := tasks[i], tasks[j]
		ra, rb := runnerRank(a.Runner), runnerRank(b.Runner)
		if ra != rb {
			return ra < rb
		}
		aRoot, bRoot := a.WorkingDir == "", b.WorkingDir == ""
		if aRoot != bRoot {
			return aRoot
		}
		if a.WorkingDir != b.WorkingDir {
			return a.WorkingDir < b.WorkingDir
		}
		ca, cb := categoryPriority[a.Category], categoryPriority[b.Category]
		if ca != cb {
			return ca < cb
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
}

func runnerRank(runner string) int {
	if r, ok := runnerPriority[runner]; ok {
		return r
	}
	return 99
}

func collectUniqueRunners(tasks []RepoTaskItem) []string {
	seen := make(map[string]bool)
	var out []string
	for _, t := range tasks {
		if t.Runner != "" && !seen[t.Runner] {
			seen[t.Runner] = true
			out = append(out, t.Runner)
		}
	}
	return out
}

func firstExistingFile(dir string, names ...string) (string, string, bool) {
	for _, name := range names {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if fileExists(p) {
			return p, name, true
		}
	}
	return "", "", false
}

func joinRelPath(relDir, file string) string {
	cleanFile := strings.TrimPrefix(filepath.ToSlash(file), "/")
	if relDir == "" {
		return cleanFile
	}
	return relDir + "/" + cleanFile
}

func previewCommand(raw string) string {
	fields := strings.Fields(strings.TrimSpace(raw))
	joined := strings.Join(fields, " ")
	if len(joined) > 160 {
		return joined[:157] + "..."
	}
	return joined
}
