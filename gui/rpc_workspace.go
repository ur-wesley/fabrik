package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/appupdate"
	"github.com/ur-wesley/fabrik/gui/internal/clicheck"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
	"github.com/ur-wesley/fabrik/gui/internal/workspace"
)

// WorkspaceService exposes repo discovery, init, directory selection, CLI diagnostics, and status over Wails RPC.
type WorkspaceService struct {
	svc         *workspace.Service
	runner      *clirunner.Runner
	pickDir     func(initialDir string) (string, error)
	pickCLIFile func(initialDir string) (string, error)
	appVersion  string
}

func (s *WorkspaceService) GetAppVersion() string {
	if s.appVersion != "" {
		return s.appVersion
	}
	return GetAppVersion()
}

func (s *WorkspaceService) CheckCLI() CLIStatus {
	return clicheck.Check(context.Background(), s.GetAppVersion())
}

func (s *WorkspaceService) InstallOrUpdateCLI() (CLIStatus, error) {
	return clicheck.InstallOrUpdate(context.Background(), s.runner, s.GetAppVersion())
}

// updateManagedCLI pins the GUI-managed CLI to exactly version, verified by the
// manifest's CLI sha256. It is used by the app updater, not exposed over RPC. A CLI
// that is not GUI-managed is reported as Managed=false and left untouched.
func (s *WorkspaceService) updateManagedCLI(ctx context.Context, version, expectedSHA256 string) (appupdate.CLIUpdate, error) {
	path, managed := clicheck.ManagedCLI()
	res := appupdate.CLIUpdate{Managed: managed, Path: path}
	if !managed {
		return res, nil
	}
	if expectedSHA256 == "" {
		return res, errors.New("update manifest has no CLI checksum for this platform")
	}
	_, err := clicheck.InstallOrUpdateExact(ctx, s.runner, version, expectedSHA256)
	return res, err
}

func (s *WorkspaceService) SelectCLIBinary() (CLIStatus, error) {
	if s.pickCLIFile == nil {
		return s.CheckCLI(), nil
	}
	initialDir := ""
	if managed, err := clirunner.ManagedBinPath(); err == nil {
		initialDir = filepath.Dir(managed)
	}
	selected, err := s.pickCLIFile(workspace.ResolveInitialDialogDir(initialDir))
	if err != nil || selected == "" {
		return s.CheckCLI(), err
	}
	return clicheck.SetCustomPath(s.runner, selected, s.GetAppVersion())
}

func (s *WorkspaceService) ClearCustomCLIPath() (CLIStatus, error) {
	return clicheck.ClearCustomPath(s.runner, s.GetAppVersion())
}

// CheckRTK probes the resolved rtk binary and returns status + configured toggles.
func (s *WorkspaceService) CheckRTK() RTKStatus {
	return canvasapi.CheckRTK()
}

// InstallOrUpdateRTK downloads and SHA-256-verifies rtk into ~/.fabrik/bin.
func (s *WorkspaceService) InstallOrUpdateRTK() (RTKStatus, error) {
	return canvasapi.InstallOrUpdateRTK()
}

// GetRTKGain returns `rtk gain --format json` token savings (global, or scoped to repoPath).
func (s *WorkspaceService) GetRTKGain(repoPath string) RTKGainSummary {
	return canvasapi.GetRTKGain(repoPath)
}

func (s *WorkspaceService) GetRecentRepos() []RecentRepo {
	return s.svc.RecentRepos()
}

func (s *WorkspaceService) DiscoverRepos(root string) ([]RecentRepo, error) {
	return s.svc.DiscoverRepos(root)
}

func (s *WorkspaceService) SuggestDirectories(input, fallbackRoot string, limit int) (DirectorySuggestions, error) {
	return s.svc.SuggestDirectories(input, fallbackRoot, limit)
}

// BrowseDirectories lists a folder's immediate subdirectories with quick places for the project picker.
func (s *WorkspaceService) BrowseDirectories(dir string, showHidden bool) (DirectoryBrowseResult, error) {
	return s.svc.BrowseDirectories(dir, showHidden)
}

// DiscoverOpenCodeProjects lists the projects OpenCode knows about on this machine.
func (s *WorkspaceService) DiscoverOpenCodeProjects() ([]OpenCodeProject, error) {
	return s.svc.DiscoverOpenCodeProjects()
}

// CloneRepo clones url into parentDir/name and returns the absolute path of the new clone.
func (s *WorkspaceService) CloneRepo(ctx context.Context, url, parentDir, name string) (string, error) {
	cloneTestHook()
	return workspace.CloneRepo(ctx, url, parentDir, name)
}

// DefaultProjectsDir returns the default parent folder for a new project.
func (s *WorkspaceService) DefaultProjectsDir() string {
	return canvasapi.DefaultProjectsDir(context.Background())
}

// CreateProject creates a new local project folder and registers its canvas project/board.
// Remote callers use ServerInfoService.CreateProject, which confines parentDir to the shared roots.
func (s *WorkspaceService) CreateProject(
	ctx context.Context, name, parentDir, title string, gitInit, fabrikInit bool,
) (CreateWorkspaceProjectResult, error) {
	switchFalse := false
	return canvasapi.CreateWorkspaceProject(ctx, canvasapi.CreateWorkspaceProjectInput{
		Name:       name,
		ParentDir:  parentDir,
		Title:      title,
		GitInit:    &gitInit,
		FabrikInit: &fabrikInit,
		SwitchTo:   &switchFalse,
	})
}

func (s *WorkspaceService) SelectDirectory(initialDir string) (string, error) {
	if s.pickDir == nil {
		return "", nil
	}
	return s.pickDir(workspace.ResolveInitialDialogDir(initialDir))
}

func (s *WorkspaceService) NormalizeRepoPath(path string) string {
	return repopath.CleanAbs(path)
}

func (s *WorkspaceService) IsFabrikRepo(path string) bool {
	return s.svc.IsFabrikRepo(path)
}

func (s *WorkspaceService) IsGitRepo(path string) bool {
	return s.svc.IsGitRepo(path)
}

func (s *WorkspaceService) InitProject(repo string, apps []string) (string, error) {
	return s.svc.InitProject(repo, apps)
}

func (s *WorkspaceService) LiveStatus(repo string) LiveStatus {
	return s.svc.LiveStatus(repo)
}

// ProjectOverview gathers file inventory, git snapshot, Fabrik artifacts, and workspace project counts.
func (s *WorkspaceService) ProjectOverview(repo string) (*ProjectOverview, error) {
	var (
		ov                 *ProjectOverview
		err                error
		canvasProjectCount int
		canvasBoardCount   int
		hasCanvasCounts    bool
	)

	targetKey := repopath.NormalizeKey(repopath.CleanAbs(repo))
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		ov, err = s.svc.ProjectOverview(repo)
	}()
	go func() {
		defer wg.Done()
		projects, perr := canvasapi.ListProjects()
		if perr != nil {
			return
		}
		hasCanvasCounts = true
		canvasProjectCount = len(projects)
		if targetKey == "" {
			return
		}
		for _, proj := range projects {
			if proj.RepoPath != nil && repopath.NormalizeKey(*proj.RepoPath) == targetKey {
				if boards, berr := canvasapi.ListBoards(proj.ID); berr == nil {
					canvasBoardCount = len(boards)
				}
				break
			}
		}
	}()
	wg.Wait()

	if err != nil {
		return nil, err
	}
	if hasCanvasCounts {
		ov.CanvasProjectCount = canvasProjectCount
		ov.CanvasBoardCount = canvasBoardCount
	}
	return ov, nil
}

// ListRepoDir lists immediate subdirectories and files at relDir inside repo.
func (s *WorkspaceService) ListRepoDir(repo, relDir string) (*RepoDirListing, error) {
	return s.svc.ListRepoDir(repo, relDir)
}

// DiscoverRepoTasks discovers runnable tasks across mise, just, task, make, JS/TS, Go, Rust, Python, C#, and Java.
func (s *WorkspaceService) DiscoverRepoTasks(repo string) (*RepoTaskDiscovery, error) {
	return s.svc.DiscoverRepoTasks(repo)
}

// WikiStatus reports freshness, provenance, and summary metrics for a repository's Auto-Wiki.
func (s *WorkspaceService) WikiStatus(repo string) (canvasapi.WikiStatusResult, error) {
	return canvasapi.WikiStatus(repo, "")
}

// WikiList returns the repository's Auto-Wiki manifest with live staleness flags.
func (s *WorkspaceService) WikiList(repo string) (canvasapi.WikiManifest, error) {
	return canvasapi.WikiList(repo, "")
}

// WikiRead reads a single wiki page (or `llms` / `llms-full`) for the repository.
func (s *WorkspaceService) WikiRead(repo, slug string) (canvasapi.WikiPageContent, error) {
	return canvasapi.WikiRead(repo, "", slug)
}

// WikiSearch runs hybrid FTS5 + 3-gram fuzzy search across the repository's wiki.
func (s *WorkspaceService) WikiSearch(repo, query string, limit int) (canvasapi.WikiSearchResult, error) {
	return canvasapi.WikiSearch(repo, "", query, limit)
}

// WikiBuild builds or incrementally refreshes the repository's Auto-Wiki, llms.txt, fuzzy index, and static site.
func (s *WorkspaceService) WikiBuild(
	repo, mode, provider, model string,
	fresh bool,
) (canvasapi.WikiBuildResult, error) {
	cleanMode := strings.TrimSpace(mode)
	if cleanMode == "" {
		cleanMode = "auto"
	}
	return canvasapi.WikiBuild(context.Background(), canvasapi.WikiBuildOpts{
		RepoPath: repo,
		Mode:     cleanMode,
		Provider: strings.TrimSpace(provider),
		Model:    strings.TrimSpace(model),
		Fresh:    fresh,
		Site:     true,
		SiteSet:  true,
	})
}

// WikiStartBuild starts an async Auto-Wiki build streaming `wiki-build-progress` events.
func (s *WorkspaceService) WikiStartBuild(repo, provider, model, mode string, fresh, replan bool) (string, error) {
	cleanMode := strings.TrimSpace(mode)
	if cleanMode == "" {
		cleanMode = "ai"
	}
	return canvasapi.WikiStartBuild(canvasapi.WikiBuildOpts{
		RepoPath: repo,
		Mode:     cleanMode,
		Provider: strings.TrimSpace(provider),
		Model:    strings.TrimSpace(model),
		Fresh:    fresh,
		Replan:   replan,
		Site:     true,
		SiteSet:  true,
	})
}

// WikiCancelBuild cancels an in-flight async Auto-Wiki build.
func (s *WorkspaceService) WikiCancelBuild(runID string) error {
	return canvasapi.WikiCancelBuild(runID)
}

// WikiActiveBuilds lists the async Auto-Wiki builds running in this engine, so a window can catch up mid-run.
func (s *WorkspaceService) WikiActiveBuilds() ([]canvasapi.WikiBuildSnapshot, error) {
	return canvasapi.ActiveWikiBuilds(), nil
}

// WikiAsk answers a natural-language question grounded in the repository's wiki and code graph.
func (s *WorkspaceService) WikiAsk(repo, question string) (canvasapi.WikiAskResult, error) {
	return canvasapi.WikiAsk(context.Background(), repo, "", question, "", "")
}

// WikiExportSite exports the standalone GitBook-style static HTML site and returns its path.
func (s *WorkspaceService) WikiExportSite(repo string) (string, error) {
	return canvasapi.WikiExportSite(repo, "", "")
}

// GetMCPHostStatus returns registration status of `fabrik mcp` across supported IDEs & harnesses.
func (s *WorkspaceService) GetMCPHostStatus(repoPath string) ([]canvasapi.MCPHostRegistration, error) {
	return canvasapi.CanvasGetMCPHostStatus(repoPath)
}

// RegisterFabrikMCP registers `fabrik mcp` in the selected IDE & harness configurations.
func (s *WorkspaceService) RegisterFabrikMCP(selectedApps []string, repoPath string) ([]canvasapi.MCPHostRegistration, error) {
	return canvasapi.CanvasRegisterFabrikMCP(selectedApps, repoPath)
}
