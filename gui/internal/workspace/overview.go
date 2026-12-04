package workspace

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/ur-wesley/fabrik/cli/langcatalog"
	"github.com/ur-wesley/fabrik/gui/internal/proc"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
	"gopkg.in/yaml.v3"
)

const (
	overviewWalkMaxFiles = 50000
	overviewGitTimeout   = 3 * time.Second
	overviewMaxTopDirs   = 10
	overviewMaxRecents   = 10
)

//nolint:gochecknoglobals // process-wide scan tables; immutable after init, safe for concurrent reads.
var overviewIgnoredDirs = map[string]bool{
	".git":          true,
	"node_modules":  true,
	".fabrik":       true,
	".dolt":         true,
	".task":         true,
	"dist":          true,
	"build":         true,
	"vendor":        true,
	"target":        true,
	".next":         true,
	".nuxt":         true,
	".svelte-kit":   true,
	".turbo":        true,
	".cache":        true,
	".parcel-cache": true,
	"__pycache__":   true,
	".pytest_cache": true,
	".mypy_cache":   true,
	".ruff_cache":   true,
	".venv":         true,
	"venv":          true,
	"coverage":      true,
	"bin":           true,
	"obj":           true,
	".dart_tool":    true,
	".fvm":          true,
	".gradle":       true,
	".zig-cache":    true,
	"zig-out":       true,
	"zig-cache":     true,
	"_build":        true,
	".idea":         true,
}

//nolint:gochecknoglobals // process-wide scan tables; immutable after init, safe for concurrent reads.
var overviewKeyFileSet = map[string]bool{
	"readme.md":          true,
	"agents.md":          true,
	"claude.md":          true,
	"design.md":          true,
	"playbook.md":        true,
	"package.json":       true,
	"go.mod":             true,
	"cargo.toml":         true,
	"pyproject.toml":     true,
	"taskfile.yml":       true,
	"taskfile.yaml":      true,
	"makefile":           true,
	"justfile":           true,
	"mise.toml":          true,
	".mise.toml":         true,
	"pom.xml":            true,
	"build.gradle":       true,
	"build.gradle.kts":   true,
	"dockerfile":         true,
	"docker-compose.yml": true,
	"tsconfig.json":      true,
	"wails.json":         true,
	"lefthook.yml":       true,
	"pubspec.yaml":       true,
	"mix.exs":            true,
	"build.zig":          true,
	"build.zig.zon":      true,
	"composer.json":      true,
	"gemfile":            true,
	"package.swift":      true,
	"cmakelists.txt":     true,
	"meson.build":        true,
	"build.sbt":          true,
	"project.clj":        true,
	"deps.edn":           true,
	"flake.nix":          true,
	"deno.json":          true,
	"deno.jsonc":         true,
	"gleam.toml":         true,
	"elm.json":           true,
}

// ProjectOverview gathers comprehensive project telemetry for the project landing page.
func (s *Service) ProjectOverview(repo string) (_ *ProjectOverview, retErr error) {
	clean := repopath.CleanAbs(repo)
	if clean == "" {
		return emptyOverview(""), nil
	}

	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		return emptyOverview(clean), nil
	}

	key := repopath.NormalizeKey(clean)
	s.overviewMu.Lock()
	if s.overviewFlights == nil {
		s.overviewFlights = make(map[string]*overviewFlight)
	}
	if flight, ok := s.overviewFlights[key]; ok {
		s.overviewMu.Unlock()
		<-flight.done
		if flight.err != nil {
			return nil, flight.err
		}
		clone := *flight.res
		return &clone, nil
	}
	flight := &overviewFlight{done: make(chan struct{})}
	s.overviewFlights[key] = flight
	s.overviewMu.Unlock()

	out := emptyOverview(clean)
	defer func() {
		flight.res = out
		flight.err = retErr
		s.overviewMu.Lock()
		delete(s.overviewFlights, key)
		s.overviewMu.Unlock()
		close(flight.done)
	}()

	out.Exists = true
	out.IsFabrik = repopath.IsFabrikRepo(clean)
	out.IsGit = repopath.IsGitRepo(clean)
	out.HasIssuesDB = fileExists(filepath.Join(clean, ".fabrik", "issues.db"))
	out.HasGraphDB = fileExists(filepath.Join(clean, ".fabrik", "graph.db"))

	s.collectOverviewScans(clean, out)

	out.GeneratedAt = time.Now().UTC().Format(time.RFC3339)
	clone := *out
	return &clone, nil
}

// collectOverviewScans fills out with tree, metadata, readme, git, sibling,
// and task data gathered in parallel.
func (s *Service) collectOverviewScans(clean string, out *ProjectOverview) {
	var (
		readmePath    string
		readmeTitle   string
		readmeExcerpt string
		gitInfo       ProjectGitInfo
		siblings      []SiblingProjectEntry
		taskDiscovery *RepoTaskDiscovery
	)

	var wg sync.WaitGroup
	wg.Add(6)
	go func() {
		defer wg.Done()
		scanProjectTree(clean, out, s.scanCache)
	}()
	go func() {
		defer wg.Done()
		scanFabrikMetadata(clean, out)
	}()
	go func() {
		defer wg.Done()
		readmePath, readmeTitle, readmeExcerpt = readReadmeSummary(clean)
	}()
	go func() {
		defer wg.Done()
		gitInfo = collectProjectGitInfo(clean, out.IsGit)
	}()
	go func() {
		defer wg.Done()
		siblings = collectSiblingProjects(clean)
	}()
	go func() {
		defer wg.Done()
		discovery, discoveryErr := DiscoverRepoTasks(clean)
		if discoveryErr != nil {
			discovery = nil
		}
		taskDiscovery = discovery
	}()
	wg.Wait()

	out.ReadmePath = readmePath
	out.ReadmeTitle = readmeTitle
	out.ReadmeExcerpt = readmeExcerpt
	out.Git = gitInfo
	out.SiblingRepos = siblings
	out.SiblingProjectCount = len(siblings)
	if taskDiscovery != nil && taskDiscovery.Tasks != nil {
		out.Tasks = taskDiscovery.Tasks
	}
}

func emptyOverview(clean string) *ProjectOverview {
	name := filepath.Base(clean)
	parent := filepath.Dir(clean)
	if clean == "" || parent == clean {
		parent = ""
	}
	return &ProjectOverview{
		RepoPath:     clean,
		Name:         name,
		Parent:       parent,
		Languages:    []ProjectLanguageStat{},
		AllLanguages: []ProjectLanguageStat{},
		LocLanguages: []ProjectLocStat{},
		TopDirs:      []ProjectDirStat{},
		RecentFiles:  []ProjectFileItem{},
		Specs:        []ProjectArtifactItem{},
		Docs:         []ProjectArtifactItem{},
		Flows:        []ProjectArtifactItem{},
		KeyFiles:     []ProjectArtifactItem{},
		Tasks:        []RepoTaskItem{},
		Config:       ProjectConfigSummary{Apps: []string{}},
		Git:          ProjectGitInfo{RecentCommits: []ProjectCommitInfo{}},
		SiblingRepos: []SiblingProjectEntry{},
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
	}
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

func languageForFile(name string) string {
	lower := strings.ToLower(name)
	switch lower {
	case "dockerfile", "containerfile":
		return "Docker"
	case "makefile", "gnumakefile":
		return "Make"
	}
	if lang := langcatalog.ResolveLanguageName(name, ""); lang != "" {
		return lang
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext != "" {
		return strings.ToUpper(strings.TrimPrefix(ext, "."))
	}
	return "Other"
}

type recentFileCandidate struct {
	item    ProjectFileItem
	modUnix int64
}

type walkFileItem struct {
	modTime         time.Time
	locLang         string
	name            string
	dir             string
	fullPath        string
	rel             string
	headerLang      string
	pre             linguistPreclass
	classified      linguistClassification
	size            int64
	blanks          int
	comments        int
	modUnixNano     int64
	code            int
	lines           int
	generatedHeader bool
	locOK           bool
	headerChecked   bool
	tokeiIgnored    bool
	locChecked      bool
	needHeaderRead  bool
	wantTokeiRead   bool
	tokeiAttempted  bool
}

func inspectHeaderMeta(pre linguistPreclass, header []byte) (generatedHeader bool, headerLang string) {
	if isGeneratedContentHeader(header) {
		return true, ""
	}
	return false, langcatalog.ResolveLanguageName(pre.name, string(header))
}

func classifyFromHeaderMeta(pre linguistPreclass, generatedHeader bool, headerLang string) linguistClassification {
	if pre.excludedByPath || (pre.needHeader && generatedHeader) {
		return linguistClassification{ExcludedAsBuildOrVendor: true}
	}
	langName := resolveHeaderLangName(pre, headerLang)

	if langName == "" {
		return linguistClassification{
			Language:       languageForFile(pre.name),
			EligibleForAll: pre.ext != "",
		}
	}

	spec, _ := lookupLanguageSpec(langName)
	eligibleCode := !pre.documentation && (spec.Category == catProgramming || spec.Category == catMarkup)
	if pre.hasDetectableOver {
		eligibleCode = pre.detectableOverride
	}

	return linguistClassification{
		Language:        spec.Name,
		EligibleForCode: eligibleCode,
		EligibleForAll:  true,
	}
}

// resolveHeaderLangName picks the language name for classified content.
func resolveHeaderLangName(pre linguistPreclass, headerLang string) string {
	if pre.langOverride != "" {
		return pre.langOverride
	}
	if headerLang != "" {
		return headerLang
	}
	return langcatalog.ResolveLanguageName(pre.name, "")
}

func processScanJob(item *walkFileItem) {
	if item.wantTokeiRead {
		processTokeiScanJob(item)
		return
	}
	if item.needHeaderRead {
		header := peekFileHeader(item.fullPath)
		item.generatedHeader, item.headerLang = inspectHeaderMeta(item.pre, header)
		item.headerChecked = true
		item.classified = classifyFromHeaderMeta(item.pre, item.generatedHeader, item.headerLang)
	}
}

// processTokeiScanJob reads the file for header inspection and LOC counting.
func processTokeiScanJob(item *walkFileItem) {
	item.tokeiAttempted = true
	data, err := os.ReadFile(item.fullPath) //nolint:gosec // walk-discovered repo path
	if err != nil {
		return
	}
	if item.needHeaderRead {
		header := data
		if len(header) > linguistHeaderPeekBytes {
			header = header[:linguistHeaderPeekBytes]
		}
		item.generatedHeader, item.headerLang = inspectHeaderMeta(item.pre, header)
		item.headerChecked = true
		item.classified = classifyFromHeaderMeta(item.pre, item.generatedHeader, item.headerLang)
	}
	if item.classified.EligibleForAll && !item.classified.ExcludedAsBuildOrVendor {
		lines, code, cmts, blanks, ok := countTokeiBytes(data, item.classified.Language)
		item.locChecked = true
		item.locOK = ok
		item.locLang = item.classified.Language
		item.lines = lines
		item.code = code
		item.comments = cmts
		item.blanks = blanks
	}
}

func scanProjectTree(root string, out *ProjectOverview, cache *fileScanCache) {
	sc := newTreeScan(out, root)
	sc.collectWalkItems(root)
	pendingIdxs := sc.planScanJobs(cache)
	runPendingScanJobs(sc.items, pendingIdxs)
	sc.aggregateResults(cache)

	out.Languages, out.LanguageTotalBytes = buildLinguistStats(sc.codeFiles, sc.codeBytes)
	out.AllLanguages, _ = buildLinguistStats(sc.allFiles, sc.allBytes)
	out.LocLanguages, out.LocTotal = buildTokeiStats(sc.locAcc)
	out.TopDirs = buildTopDirStats(sc.topDirs)
	out.RecentFiles = buildRecentFiles(sc.recents)
	sort.Slice(out.KeyFiles, func(i, j int) bool {
		return strings.ToLower(out.KeyFiles[i].Name) < strings.ToLower(out.KeyFiles[j].Name)
	})
}

// treeScan holds the aggregation state for one scanProjectTree pass.
type treeScan struct {
	out             *ProjectOverview
	codeFiles       map[string]int
	codeBytes       map[string]int64
	allFiles        map[string]int
	allBytes        map[string]int64
	locAcc          map[string]*ProjectLocStat
	topDirs         map[string]*ProjectDirStat
	attrRules       []gitAttrRule
	tokeiIgnores    []string
	recents         []recentFileCandidate
	items           []walkFileItem
	locScannedFiles int
	locScannedBytes int64
}

// newTreeScan initializes empty aggregation state for out.
func newTreeScan(out *ProjectOverview, root string) *treeScan {
	return &treeScan{
		out:          out,
		attrRules:    loadGitAttributes(root),
		tokeiIgnores: loadTokeiIgnore(root),
		codeFiles:    map[string]int{},
		codeBytes:    map[string]int64{},
		allFiles:     map[string]int{},
		allBytes:     map[string]int64{},
		locAcc:       map[string]*ProjectLocStat{},
		topDirs:      map[string]*ProjectDirStat{},
		recents:      make([]recentFileCandidate, 0, 64),
		items:        make([]walkFileItem, 0, 256),
	}
}

// planScanJobs classifies scanned files, reuses cache entries, and returns
// the indexes still needing header/LOC reads.
func (sc *treeScan) planScanJobs(cache *fileScanCache) []int {
	pendingIdxs := make([]int, 0, len(sc.items))
	plannedLocFiles := 0
	var plannedLocBytes int64

	for i := range sc.items {
		it := &sc.items[i]
		if it.pre.excludedByPath {
			it.classified = linguistClassification{ExcludedAsBuildOrVendor: true}
			continue
		}

		cached, hasCached := cache.get(it.fullPath, it.size, it.modUnixNano)
		if !it.pre.needHeader {
			it.classified = finalizeFileLinguist(it.pre, nil)
		} else if hasCached && cached.headerChecked {
			it.headerChecked = true
			it.generatedHeader = cached.generatedHeader
			it.headerLang = cached.headerLang
			it.classified = classifyFromHeaderMeta(it.pre, cached.generatedHeader, cached.headerLang)
		} else {
			it.needHeaderRead = true
		}

		canPlanTokei := !it.tokeiIgnored && it.size > 0 && it.size <= tokeiMaxFileBytes &&
			plannedLocFiles < tokeiMaxFiles+512 && plannedLocBytes < tokeiMaxTotalBytes+(4<<20)

		if it.needHeaderRead {
			if canPlanTokei {
				it.wantTokeiRead = true
				plannedLocFiles++
				plannedLocBytes += it.size
			}
			pendingIdxs = append(pendingIdxs, i)
			continue
		}

		planItemLoc(it, hasCached, cached, canPlanTokei, &plannedLocFiles, &plannedLocBytes, &pendingIdxs, i)
	}

	return pendingIdxs
}

// planItemLoc reuses cached LOC data or schedules a tokei read for one eligible file.
func planItemLoc(
	it *walkFileItem,
	hasCached bool,
	cached fileScanEntry,
	canPlanTokei bool,
	plannedLocFiles *int,
	plannedLocBytes *int64,
	pendingIdxs *[]int,
	i int,
) {
	if !it.classified.EligibleForAll || it.classified.ExcludedAsBuildOrVendor || it.tokeiIgnored {
		return
	}
	if hasCached && cached.locChecked && cached.locLang == it.classified.Language {
		it.locChecked = true
		it.locOK = cached.locOK
		it.locLang = cached.locLang
		it.lines = cached.lines
		it.code = cached.code
		it.comments = cached.comments
		it.blanks = cached.blanks
		return
	}
	if canPlanTokei {
		it.wantTokeiRead = true
		*plannedLocFiles++
		*plannedLocBytes += it.size
		*pendingIdxs = append(*pendingIdxs, i)
	}
}

// runPendingScanJobs processes header/LOC reads inline or across a worker pool.
func runPendingScanJobs(items []walkFileItem, pendingIdxs []int) {
	if len(pendingIdxs) <= 8 {
		for _, idx := range pendingIdxs {
			processScanJob(&items[idx])
		}
	} else {
		workers := runtime.NumCPU()
		if workers > 8 {
			workers = 8
		}
		if workers < 2 {
			workers = 2
		}
		if workers > len(pendingIdxs) {
			workers = len(pendingIdxs)
		}
		jobCh := make(chan int, len(pendingIdxs))
		for _, idx := range pendingIdxs {
			jobCh <- idx
		}
		close(jobCh)

		var wg sync.WaitGroup
		wg.Add(workers)
		for w := 0; w < workers; w++ {
			go func() {
				defer wg.Done()
				for idx := range jobCh {
					processScanJob(&items[idx])
				}
			}()
		}
		wg.Wait()
	}
}

// aggregateResults folds scanned items into language/LOC/dir/file stats and caches scan entries.
func (sc *treeScan) aggregateResults(cache *fileScanCache) {
	cacheUpdates := make(map[string]fileScanEntry, len(sc.items))
	for i := range sc.items {
		it := &sc.items[i]
		classified := it.classified
		if classified.EligibleForCode {
			sc.codeFiles[classified.Language]++
			sc.codeBytes[classified.Language] += it.size
		}
		sc.accumulateAll(it, classified)

		if entry, ok := cacheEntryForItem(it); ok {
			cacheUpdates[it.fullPath] = entry
		}

		lang := classified.Language
		if lang == "" {
			lang = languageForFile(it.name)
		}
		sc.recordFilePlacement(it, lang)
	}
	cache.putBatch(cacheUpdates)
}

// accumulateAll folds one item into the all-languages stats and LOC tracking.
func (sc *treeScan) accumulateAll(it *walkFileItem, classified linguistClassification) {
	if !classified.EligibleForAll || classified.ExcludedAsBuildOrVendor {
		return
	}
	sc.allFiles[classified.Language]++
	sc.allBytes[classified.Language] += it.size
	sc.accumulateLoc(it, classified)
}

// accumulateLoc counts LOC for one eligible file unless over budget.
func (sc *treeScan) accumulateLoc(it *walkFileItem, classified linguistClassification) {
	if it.tokeiIgnored {
		return
	}
	if sc.locScannedFiles >= tokeiMaxFiles || sc.locScannedBytes+it.size > tokeiMaxTotalBytes {
		sc.out.LocTruncated = true
		return
	}
	lines, code, cmts, blanks, ok := it.lines, it.code, it.comments, it.blanks, it.locOK
	if !it.locChecked && !it.tokeiAttempted {
		lines, code, cmts, blanks, ok = countTokeiFile(it.fullPath, classified.Language, it.size)
		if it.size > 0 && it.size <= tokeiMaxFileBytes {
			it.locChecked = true
			it.locOK = ok
			it.locLang = classified.Language
			it.lines, it.code, it.comments, it.blanks = lines, code, cmts, blanks
		}
	}
	if !ok {
		return
	}
	sc.locScannedFiles++
	sc.locScannedBytes += it.size
	entry := sc.locAcc[classified.Language]
	if entry == nil {
		entry = &ProjectLocStat{
			Language: classified.Language,
			Color:    colorForLanguage(classified.Language),
		}
		sc.locAcc[classified.Language] = entry
	}
	entry.Files++
	entry.Lines += lines
	entry.Code += code
	entry.Comments += cmts
	entry.Blanks += blanks
}

// cacheEntryForItem builds the cache entry for a scanned item when worth storing.
func cacheEntryForItem(it *walkFileItem) (fileScanEntry, bool) {
	if !it.needHeaderRead && !it.locChecked {
		return fileScanEntry{}, false
	}
	if !it.headerChecked && !it.locChecked {
		return fileScanEntry{}, false
	}
	return fileScanEntry{
		size:            it.size,
		modUnixNano:     it.modUnixNano,
		headerChecked:   it.headerChecked,
		generatedHeader: it.generatedHeader,
		headerLang:      it.headerLang,
		locChecked:      it.locChecked,
		locOK:           it.locOK,
		locLang:         it.locLang,
		lines:           it.lines,
		code:            it.code,
		comments:        it.comments,
		blanks:          it.blanks,
	}, true
}

// recordFilePlacement files one item into key files, top dirs, and recents.
func (sc *treeScan) recordFilePlacement(it *walkFileItem, lang string) {
	if it.dir == "" {
		if overviewKeyFileSet[strings.ToLower(it.name)] {
			sc.out.KeyFiles = append(sc.out.KeyFiles, ProjectArtifactItem{
				Name:       it.name,
				Path:       it.rel,
				Kind:       "manifest",
				SizeBytes:  it.size,
				ModifiedAt: it.modTime.UTC().Format(time.RFC3339),
			})
		}
	} else {
		top := strings.SplitN(it.rel, "/", 2)[0]
		stat := sc.topDirs[top]
		if stat == nil {
			stat = &ProjectDirStat{Name: top, Path: top}
			sc.topDirs[top] = stat
		}
		stat.Files++
		stat.Bytes += it.size
	}

	sc.recents = append(sc.recents, recentFileCandidate{
		modUnix: it.modUnixNano,
		item: ProjectFileItem{
			Path:       it.rel,
			Name:       it.name,
			Dir:        it.dir,
			SizeBytes:  it.size,
			ModifiedAt: it.modTime.UTC().Format(time.RFC3339),
			Language:   lang,
		},
	})
}

// collectWalkItems walks root and records one walkFileItem per regular file.
func (sc *treeScan) collectWalkItems(root string) {
	//nolint:errcheck // best-effort: unreadable paths are skipped in the callback; nothing to report.
	_ = filepath.WalkDir(root, func(fullPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // skip unreadable paths, continue walk
		}
		if fullPath == root {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if overviewIgnoredDirs[strings.ToLower(name)] {
				return filepath.SkipDir
			}
			sc.out.DirCount++
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if sc.out.FileCount >= overviewWalkMaxFiles {
			sc.out.WalkTruncated = true
			return fs.SkipAll
		}

		info, err := d.Info()
		if err != nil {
			return nil //nolint:nilerr // skip entries with unreadable metadata, continue walk
		}
		size := info.Size()
		modTime := info.ModTime()
		sc.out.FileCount++
		sc.out.TotalBytes += size

		relOS, err := filepath.Rel(root, fullPath)
		if err != nil {
			return nil //nolint:nilerr // skip paths that escape root, continue walk
		}
		rel := filepath.ToSlash(relOS)
		dir := path.Dir(rel)
		if dir == "." {
			dir = ""
		}
		pre := preclassifyFileLinguist(rel, name, sc.attrRules)
		tokeiIgnored := pre.excludedByPath || matchesTokeiIgnore(sc.tokeiIgnores, rel)

		sc.items = append(sc.items, walkFileItem{
			fullPath:     fullPath,
			rel:          rel,
			name:         name,
			dir:          dir,
			size:         size,
			modTime:      modTime,
			modUnixNano:  modTime.UnixNano(),
			pre:          pre,
			tokeiIgnored: tokeiIgnored,
		})
		return nil
	})
}

func buildTopDirStats(topDirs map[string]*ProjectDirStat) []ProjectDirStat {
	if len(topDirs) == 0 {
		return []ProjectDirStat{}
	}
	out := make([]ProjectDirStat, 0, len(topDirs))
	for _, entry := range topDirs {
		out = append(out, *entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Files != out[j].Files {
			return out[i].Files > out[j].Files
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > overviewMaxTopDirs {
		out = out[:overviewMaxTopDirs]
	}
	return out
}

func buildRecentFiles(candidates []recentFileCandidate) []ProjectFileItem {
	if len(candidates) == 0 {
		return []ProjectFileItem{}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].modUnix != candidates[j].modUnix {
			return candidates[i].modUnix > candidates[j].modUnix
		}
		return candidates[i].item.Path < candidates[j].item.Path
	})
	limit := overviewMaxRecents
	if len(candidates) < limit {
		limit = len(candidates)
	}
	out := make([]ProjectFileItem, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, candidates[i].item)
	}
	return out
}

type rawFabrikProject struct {
	Agent     string   `yaml:"agent" toml:"agent"`
	Apps      []string `yaml:"apps" toml:"apps"`
	Skills    []string `yaml:"skills" toml:"skills"`
	Subagents []string `yaml:"subagents" toml:"subagents"`
}

type rawFabrikConfig struct {
	Project rawFabrikProject `yaml:"project" toml:"project"`

	// Pre-TOML flat layout, still accepted from config.yaml.
	Agent     string   `yaml:"agent" toml:"agent"`
	Apps      []string `yaml:"apps" toml:"apps"`
	Skills    []string `yaml:"skills" toml:"skills"`
	Subagents []string `yaml:"subagents" toml:"subagents"`
}

// loadFabrikConfigSummary reads .fabrik/config.toml with a .fabrik/config.yaml
// fallback. YAML is decoded first so TOML values win field by field.
func loadFabrikConfigSummary(root string) ProjectConfigSummary {
	var raw rawFabrikConfig
	loaded := false
	if data, err := os.ReadFile(filepath.Join(root, ".fabrik", "config.yaml")); err == nil { //nolint:gosec // repo config path
		if yaml.Unmarshal(data, &raw) == nil {
			loaded = true
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, ".fabrik", "config.toml")); err == nil { //nolint:gosec // repo config path
		if toml.Unmarshal(data, &raw) == nil {
			loaded = true
		}
	}
	if !loaded {
		return ProjectConfigSummary{Apps: []string{}}
	}

	agent := strings.TrimSpace(raw.Project.Agent)
	if agent == "" {
		agent = strings.TrimSpace(raw.Agent)
	}
	apps := raw.Project.Apps
	if apps == nil {
		apps = raw.Apps
	}
	if apps == nil {
		apps = []string{}
	}
	skills := raw.Project.Skills
	if skills == nil {
		skills = raw.Skills
	}
	subagents := raw.Project.Subagents
	if subagents == nil {
		subagents = raw.Subagents
	}
	return ProjectConfigSummary{
		Agent:         agent,
		Apps:          apps,
		SkillsCount:   len(skills),
		SubagentCount: len(subagents),
	}
}

func scanFabrikMetadata(root string, out *ProjectOverview) {
	out.Specs = collectArtifactsInDir(root, filepath.Join(".fabrik", "specs"), "spec", ".md")
	out.SpecCount = len(out.Specs)

	docs := collectArtifactsInDir(root, "docs", "doc", ".md")
	fabrikDocs := collectArtifactsInDir(root, filepath.Join(".fabrik", "docs"), "doc", ".md")
	out.Docs = append(docs, fabrikDocs...)
	sortArtifactsByModDesc(out.Docs)
	out.DocCount = len(out.Docs)

	flowsYAML := collectArtifactsInDir(root, filepath.Join(".fabrik", "flows"), "flow", ".yaml")
	flowsYML := collectArtifactsInDir(root, filepath.Join(".fabrik", "flows"), "flow", ".yml")
	out.Flows = append(flowsYAML, flowsYML...)
	sortArtifactsByModDesc(out.Flows)
	out.FlowCount = len(out.Flows)

	out.Config = loadFabrikConfigSummary(root)
}

func collectArtifactsInDir(root, relDir, kind, extFilter string) []ProjectArtifactItem {
	absDir := filepath.Join(root, relDir)
	entries, err := os.ReadDir(absDir)
	if err != nil {
		return []ProjectArtifactItem{}
	}
	items := make([]ProjectArtifactItem, 0, len(entries))
	slashDir := filepath.ToSlash(relDir)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if extFilter != "" && strings.ToLower(filepath.Ext(name)) != extFilter {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		items = append(items, ProjectArtifactItem{
			Name:       name,
			Path:       slashDir + "/" + name,
			Kind:       kind,
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	sortArtifactsByModDesc(items)
	return items
}

func sortArtifactsByModDesc(items []ProjectArtifactItem) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].ModifiedAt != items[j].ModifiedAt {
			return items[i].ModifiedAt > items[j].ModifiedAt
		}
		return items[i].Path < items[j].Path
	})
}

func readReadmeSummary(root string) (string, string, string) {
	for _, candidate := range []string{"README.md", "readme.md", "README.MD"} {
		p := filepath.Join(root, candidate)
		f, err := os.Open(p) //nolint:gosec // fixed README names under root
		if err != nil {
			continue
		}
		data, rerr := io.ReadAll(io.LimitReader(f, 4096))
		_ = f.Close()
		if rerr != nil {
			continue
		}
		title, excerpt := parseReadmeExcerpt(string(data))
		return candidate, title, excerpt
	}
	return "", "", ""
}

func parseReadmeExcerpt(raw string) (string, string) {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	title := ""
	var para []string
	inCode := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		if trimmed == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			if title == "" {
				title = strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			}
			continue
		}
		if strings.HasPrefix(trimmed, "![") || strings.HasPrefix(trimmed, "[![") || strings.HasPrefix(trimmed, "<") {
			continue
		}
		cleaned := strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))
		if cleaned != "" {
			para = append(para, cleaned)
		}
		if len(strings.Join(para, " ")) >= 260 {
			break
		}
	}
	excerpt := strings.Join(para, " ")
	if len(excerpt) > 280 {
		excerpt = truncateMarkdownSafe(excerpt, 280)
	}
	return title, excerpt
}

// truncateMarkdownSafe shortens excerpt to at most limit bytes on a word boundary
// without slicing through a UTF-8 rune or leaving an unclosed inline markdown link.
func truncateMarkdownSafe(excerpt string, limit int) string {
	cut := len(excerpt)
	if len(excerpt) > limit {
		byteCount := 0
		for _, r := range excerpt {
			rw := len(string(r))
			if byteCount+rw > limit-3 {
				cut = byteCount
				break
			}
			byteCount += rw
		}
	}
	prefix := excerpt[:cut]
	if openIdx := strings.LastIndex(prefix, "["); openIdx >= 0 {
		closeIdx := strings.LastIndex(prefix, ")")
		if closeIdx < openIdx {
			prefix = strings.TrimSpace(prefix[:openIdx])
		}
	}
	if sp := strings.LastIndexAny(prefix, " \t"); sp > len(prefix)/2 {
		prefix = strings.TrimSpace(prefix[:sp])
	}
	return strings.TrimSpace(prefix) + "..."
}

func runOverviewGit(ctx context.Context, repo string, args ...string) (string, bool) {
	cctx, cancel := context.WithTimeout(ctx, overviewGitTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", args...) //nolint:gosec // fixed git binary and subcommands
	proc.HideWindow(cmd)
	cmd.Dir = repo
	cmd.Env = repopath.GitEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", false
	}
	return strings.TrimSpace(stdout.String()), true
}

func sanitizeRemoteURL(raw string) string {
	return repopath.SanitizeRemoteURL(raw)
}

func collectProjectGitInfo(repo string, isGit bool) ProjectGitInfo {
	out := ProjectGitInfo{
		IsGit:         isGit,
		RecentCommits: []ProjectCommitInfo{},
	}
	if !isGit {
		return out
	}
	ctx := context.Background()
	var (
		branch    string
		branchOK  bool
		remote    string
		remoteOK  bool
		statusOut string
		statusOK  bool
		logOut    string
		logOK     bool
	)

	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		branch, branchOK = runOverviewGit(ctx, repo, "rev-parse", "--abbrev-ref", "HEAD")
	}()
	go func() {
		defer wg.Done()
		remote, remoteOK = runOverviewGit(ctx, repo, "remote", "get-url", "origin")
	}()
	go func() {
		defer wg.Done()
		statusOut, statusOK = runOverviewGit(ctx, repo, "--no-optional-locks", "status", "--porcelain")
	}()
	go func() {
		defer wg.Done()
		logOut, logOK = runOverviewGit(ctx, repo, "log", "-n", "6", "--format=%h%x1f%s%x1f%an%x1f%cr%x1f%cI")
	}()
	wg.Wait()

	if branchOK {
		out.Branch = branch
	}
	if remoteOK {
		out.RemoteURL = sanitizeRemoteURL(remote)
	}
	if statusOK && statusOut != "" {
		for _, line := range strings.Split(statusOut, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			out.DirtyFiles++
			if strings.HasPrefix(line, "??") {
				out.UntrackedFiles++
			}
		}
	}
	if logOK && logOut != "" {
		for _, line := range strings.Split(logOut, "\n") {
			parts := strings.Split(line, "\x1f")
			if len(parts) < 5 {
				continue
			}
			commit := ProjectCommitInfo{
				SHA:          parts[0],
				Subject:      parts[1],
				Author:       parts[2],
				RelativeTime: parts[3],
				CommittedAt:  parts[4],
			}
			out.RecentCommits = append(out.RecentCommits, commit)
		}
		if len(out.RecentCommits) > 0 {
			out.HeadSHA = out.RecentCommits[0].SHA
			out.HeadSubject = out.RecentCommits[0].Subject
			out.HeadAuthor = out.RecentCommits[0].Author
			out.HeadAt = out.RecentCommits[0].RelativeTime
		}
	}
	if out.HeadSHA == "" {
		if sha, ok := runOverviewGit(ctx, repo, "rev-parse", "--short", "HEAD"); ok {
			out.HeadSHA = sha
		}
	}
	return out
}

func collectSiblingProjects(abs string) []SiblingProjectEntry {
	parent := filepath.Dir(abs)
	if parent == "" || parent == abs {
		return []SiblingProjectEntry{}
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		return []SiblingProjectEntry{}
	}
	var out []SiblingProjectEntry
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		p := repopath.CleanAbs(filepath.Join(parent, entry.Name()))
		isFabrik := repopath.IsFabrikRepo(p)
		isGit := repopath.IsGitRepo(p)
		if !isFabrik && !isGit {
			continue
		}
		out = append(out, SiblingProjectEntry{
			Path:     p,
			Name:     entry.Name(),
			Parent:   parent,
			IsFabrik: isFabrik,
			IsGit:    isGit,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsFabrik != out[j].IsFabrik {
			return out[i].IsFabrik
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

const maxRepoDirListingEntries = 500

// ListRepoDir lists immediate subdirectories and files at relDir inside repo,
// sorting directories first and blocking path traversal outside the repository root.
func (s *Service) ListRepoDir(repo, relDir string) (*RepoDirListing, error) {
	clean := repopath.CleanAbs(repo)
	if clean == "" {
		return &RepoDirListing{RepoPath: "", RelDir: "", Entries: []RepoDirEntry{}}, nil
	}
	absRepo, err := filepath.Abs(clean)
	if err != nil {
		return nil, err
	}

	normRel := strings.TrimSpace(strings.ReplaceAll(relDir, "\\", "/"))
	normRel = strings.Trim(normRel, "/")
	if normRel == "." {
		normRel = ""
	}

	targetDir := absRepo
	if normRel != "" {
		if filepath.IsAbs(filepath.FromSlash(normRel)) {
			return nil, os.ErrInvalid
		}
		targetDir = filepath.Join(absRepo, filepath.FromSlash(normRel))
	}
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return nil, err
	}
	relCheck, err := filepath.Rel(absRepo, absTarget)
	if err != nil {
		return nil, err
	}
	if relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return nil, os.ErrPermission
	}
	if symErr := repopath.VerifyContainedSymlinks(absRepo, absTarget); symErr != nil {
		return nil, os.ErrPermission
	}
	cleanRel := ""
	if relCheck != "." {
		cleanRel = filepath.ToSlash(relCheck)
	}

	dirEntries, err := os.ReadDir(absTarget)
	if err != nil {
		return nil, err
	}

	entries := make([]RepoDirEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		if entry, ok := repoDirEntry(absRepo, absTarget, cleanRel, de); ok {
			entries = append(entries, entry)
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		li, lj := strings.ToLower(entries[i].Name), strings.ToLower(entries[j].Name)
		if li != lj {
			return li < lj
		}
		return entries[i].Name < entries[j].Name
	})

	if len(entries) > maxRepoDirListingEntries {
		entries = entries[:maxRepoDirListingEntries]
	}

	return &RepoDirListing{
		RepoPath: clean,
		RelDir:   cleanRel,
		Entries:  entries,
	}, nil
}

// repoDirEntry builds one RepoDirListing entry; ok=false skips VCS metadata dirs and escaping symlinks.
func repoDirEntry(absRepo, absTarget, cleanRel string, de os.DirEntry) (RepoDirEntry, bool) {
	name := de.Name()
	lower := strings.ToLower(name)
	if lower == ".git" || lower == ".dolt" {
		return RepoDirEntry{}, false
	}
	if de.Type()&os.ModeSymlink != 0 {
		if err := repopath.VerifyContainedSymlinks(absRepo, filepath.Join(absTarget, name)); err != nil {
			return RepoDirEntry{}, false
		}
	}
	isDir := dirEntryIsDir(absTarget, de)
	var size int64
	var modAt string
	if info, ierr := de.Info(); ierr == nil {
		if !isDir {
			size = info.Size()
		}
		modAt = info.ModTime().UTC().Format(time.RFC3339)
	}
	entryPath := name
	if cleanRel != "" {
		entryPath = cleanRel + "/" + name
	}
	lang := ""
	if !isDir {
		lang = languageForFile(name)
	}
	return RepoDirEntry{
		Name:       name,
		Path:       entryPath,
		IsDir:      isDir,
		SizeBytes:  size,
		ModifiedAt: modAt,
		Language:   lang,
	}, true
}
