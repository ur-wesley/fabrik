package workspace

// RecentRepo represents a discovered or visited repository.
type RecentRepo struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Parent string `json:"parent"`
}

// DirectoryEntry represents a filesystem directory suggestion for project autocomplete.
type DirectoryEntry struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Parent   string `json:"parent"`
	IsFabrik bool   `json:"is_fabrik"`
	IsGit    bool   `json:"is_git"`
}

// DirectorySuggestions holds normalized path metadata and matching subdirectories.
type DirectorySuggestions struct {
	ExactEntry      *DirectoryEntry  `json:"exact_entry,omitempty"`
	NormalizedInput string           `json:"normalized_input"`
	BaseDir         string           `json:"base_dir"`
	Entries         []DirectoryEntry `json:"entries"`
	ExactExists     bool             `json:"exact_exists"`
}

// QuickPlace is one shortcut destination in the directory browser sidebar.
type QuickPlace struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Path  string `json:"path"`
	Icon  string `json:"icon"`
}

// DirectoryBrowseResult is one directory listing plus the navigation metadata around it.
type DirectoryBrowseResult struct {
	CurrentDir  string           `json:"current_dir"`
	ParentDir   string           `json:"parent_dir"`
	HomeDir     string           `json:"home_dir"`
	QuickPlaces []QuickPlace     `json:"quick_places"`
	Entries     []DirectoryEntry `json:"entries"`
	IsFabrik    bool             `json:"is_fabrik"`
	IsGit       bool             `json:"is_git"`
}

// OpenCodeProject is a project OpenCode knows about, discovered from its database or storage.
type OpenCodeProject struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Parent    string `json:"parent"`
	VCS       string `json:"vcs,omitempty"`
	UpdatedAt int64  `json:"updated_at"`
	IsFabrik  bool   `json:"is_fabrik"`
	IsGit     bool   `json:"is_git"`
}

// LiveStatus reports backend liveness for the footer status line.
type LiveStatus struct {
	LastOk    string `json:"last_ok"`
	Error     string `json:"error,omitempty"`
	Repo      string `json:"repo"`
	WatchFile string `json:"watch_file,omitempty"`
	Live      bool   `json:"live"`
}

// ProjectLanguageStat summarizes file count, byte share, and Linguist color for one language.
type ProjectLanguageStat struct {
	Language string  `json:"language"`
	Color    string  `json:"color"`
	Files    int     `json:"files"`
	Bytes    int64   `json:"bytes"`
	Percent  float64 `json:"percent"`
}

// ProjectLocStat captures Tokei-style line metrics for a single language.
type ProjectLocStat struct {
	Language string  `json:"language"`
	Color    string  `json:"color"`
	Files    int     `json:"files"`
	Lines    int     `json:"lines"`
	Code     int     `json:"code"`
	Comments int     `json:"comments"`
	Blanks   int     `json:"blanks"`
	Percent  float64 `json:"percent"`
}

// ProjectLocSummary captures repository-wide Tokei totals across all counted languages.
type ProjectLocSummary struct {
	Files    int `json:"files"`
	Lines    int `json:"lines"`
	Code     int `json:"code"`
	Comments int `json:"comments"`
	Blanks   int `json:"blanks"`
}

// ProjectDirStat summarizes a top-level directory inside the project.
type ProjectDirStat struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

// ProjectFileItem represents a notable or recently modified file in the project.
type ProjectFileItem struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	Dir        string `json:"dir"`
	ModifiedAt string `json:"modified_at"`
	Language   string `json:"language"`
	SizeBytes  int64  `json:"size_bytes"`
}

// ProjectArtifactItem represents a Fabrik spec, doc, flow, or manifest file.
type ProjectArtifactItem struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	ModifiedAt string `json:"modified_at"`
	SizeBytes  int64  `json:"size_bytes"`
}

// ProjectCommitInfo summarizes one recent git commit.
type ProjectCommitInfo struct {
	SHA          string `json:"sha"`
	Subject      string `json:"subject"`
	Author       string `json:"author"`
	RelativeTime string `json:"relative_time"`
	CommittedAt  string `json:"committed_at"`
}

// ProjectGitInfo captures git branch, working tree dirtiness, remote, and recent commits.
type ProjectGitInfo struct {
	Branch         string              `json:"branch"`
	HeadSHA        string              `json:"head_sha"`
	HeadSubject    string              `json:"head_subject"`
	HeadAuthor     string              `json:"head_author"`
	HeadAt         string              `json:"head_at"`
	RemoteURL      string              `json:"remote_url"`
	RecentCommits  []ProjectCommitInfo `json:"recent_commits"`
	DirtyFiles     int                 `json:"dirty_files"`
	UntrackedFiles int                 `json:"untracked_files"`
	IsGit          bool                `json:"is_git"`
}

// ProjectConfigSummary carries parsed metadata from .fabrik/config.toml
// (with .fabrik/config.yaml fallback).
type ProjectConfigSummary struct {
	Agent         string   `json:"agent"`
	Apps          []string `json:"apps"`
	SkillsCount   int      `json:"skills_count"`
	SubagentCount int      `json:"subagent_count"`
}

// SiblingProjectEntry represents a discovered sibling project in the parent folder.
type SiblingProjectEntry struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Parent   string `json:"parent"`
	IsFabrik bool   `json:"is_fabrik"`
	IsGit    bool   `json:"is_git"`
}

// RepoTaskItem describes one auto-discovered runnable command or script in a repository.
type RepoTaskItem struct {
	RawCommand      string   `json:"raw_command"`
	Name            string   `json:"name"`
	Runner          string   `json:"runner"`
	RunnerBin       string   `json:"runner_bin"`
	Command         string   `json:"command"`
	ID              string   `json:"id"`
	Description     string   `json:"description"`
	SourceFile      string   `json:"source_file"`
	WorkingDir      string   `json:"working_dir"`
	Category        string   `json:"category"`
	Alias           string   `json:"alias,omitempty"`
	Depends         []string `json:"depends,omitempty"`
	RunnerAvailable bool     `json:"runner_available"`
}

// RepoTaskDiscovery holds all auto-discovered tasks for a repository.
type RepoTaskDiscovery struct {
	RepoPath    string         `json:"repo_path"`
	GeneratedAt string         `json:"generated_at"`
	Tasks       []RepoTaskItem `json:"tasks"`
	Runners     []string       `json:"runners"`
}

// ProjectOverview aggregates filesystem, git, Fabrik artifact, and workspace counts for a project landing page.
type ProjectOverview struct {
	ReadmePath          string                `json:"readme_path"`
	Name                string                `json:"name"`
	Parent              string                `json:"parent"`
	GeneratedAt         string                `json:"generated_at"`
	RepoPath            string                `json:"repo_path"`
	ReadmeExcerpt       string                `json:"readme_excerpt"`
	ReadmeTitle         string                `json:"readme_title"`
	TopDirs             []ProjectDirStat      `json:"top_dirs"`
	Docs                []ProjectArtifactItem `json:"docs"`
	Tasks               []RepoTaskItem        `json:"tasks"`
	SiblingRepos        []SiblingProjectEntry `json:"sibling_repos"`
	KeyFiles            []ProjectArtifactItem `json:"key_files"`
	Languages           []ProjectLanguageStat `json:"languages"`
	AllLanguages        []ProjectLanguageStat `json:"all_languages"`
	Flows               []ProjectArtifactItem `json:"flows"`
	LocLanguages        []ProjectLocStat      `json:"loc_languages"`
	Specs               []ProjectArtifactItem `json:"specs"`
	RecentFiles         []ProjectFileItem     `json:"recent_files"`
	Config              ProjectConfigSummary  `json:"config"`
	Git                 ProjectGitInfo        `json:"git"`
	LocTotal            ProjectLocSummary     `json:"loc_total"`
	SiblingProjectCount int                   `json:"sibling_project_count"`
	FlowCount           int                   `json:"flow_count"`
	CanvasBoardCount    int                   `json:"canvas_board_count"`
	SpecCount           int                   `json:"spec_count"`
	LanguageTotalBytes  int64                 `json:"language_total_bytes"`
	DocCount            int                   `json:"doc_count"`
	CanvasProjectCount  int                   `json:"canvas_project_count"`
	FileCount           int                   `json:"file_count"`
	TotalBytes          int64                 `json:"total_bytes"`
	DirCount            int                   `json:"dir_count"`
	WalkTruncated       bool                  `json:"walk_truncated"`
	IsFabrik            bool                  `json:"is_fabrik"`
	HasIssuesDB         bool                  `json:"has_issues_db"`
	HasGraphDB          bool                  `json:"has_graph_db"`
	IsGit               bool                  `json:"is_git"`
	LocTruncated        bool                  `json:"loc_truncated"`
	Exists              bool                  `json:"exists"`
}

// RepoDirEntry represents one immediate child file or folder in a repository directory.
type RepoDirEntry struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	ModifiedAt string `json:"modified_at"`
	Language   string `json:"language"`
	SizeBytes  int64  `json:"size_bytes"`
	IsDir      bool   `json:"is_dir"`
}

// RepoDirListing holds immediate directory contents for the GitHub-style file browser.
type RepoDirListing struct {
	RepoPath string         `json:"repo_path"`
	RelDir   string         `json:"rel_dir"`
	Entries  []RepoDirEntry `json:"entries"`
}
