// Package wiki generates, indexes, searches, serves, and queries Fabrik Wiki
// codebase documentation for both humans and machines across any Fabrik repository.
package wiki

import (
	"context"

	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

const (
	// ManifestSchemaVersion versions manifest.json.
	ManifestSchemaVersion = 2
	// DefaultOutDirRel is the default repo-relative wiki output folder.
	DefaultOutDirRel = ".fabrik/wiki"
)

// Provenance records exact generation timestamp, project version, and git metadata.
type Provenance struct {
	GeneratedAt    string `json:"generated_at" yaml:"generated_at"`
	Version        string `json:"version" yaml:"version"`
	GitBranch      string `json:"git_branch,omitempty" yaml:"git_branch,omitempty"`
	GitCommit      string `json:"git_commit,omitempty" yaml:"git_commit,omitempty"`
	GitShortCommit string `json:"git_short_commit,omitempty" yaml:"git_short_commit,omitempty"`
	GitDescribe    string `json:"git_describe,omitempty" yaml:"git_describe,omitempty"`
	GitRemote      string `json:"git_remote,omitempty" yaml:"git_remote,omitempty"`
	FabrikVersion  string `json:"fabrik_version" yaml:"fabrik_version"`
	Generator      string `json:"generator" yaml:"generator"`
	GitDirty       bool   `json:"git_dirty" yaml:"git_dirty"`
}

// Capability describes one actionable thing a user or agent can do in the project and how.
type Capability struct {
	Name        string `json:"name"`
	Category    string `json:"category"` // cli|task|route|flow|mcp|entry
	Description string `json:"description"`
	How         string `json:"how"`
	SourceRef   string `json:"source_ref,omitempty"`
}

// HeadingLink represents a table-of-contents entry for a wiki page.
type HeadingLink struct {
	Title  string `json:"title"`
	Anchor string `json:"anchor"`
	Level  int    `json:"level"`
}

// PageRecord describes one generated page in manifest.json.
type PageRecord struct {
	SourceHashes   map[string]string `json:"source_hashes,omitempty"`
	Slug           string            `json:"slug"`
	ParentSlug     string            `json:"parent_slug,omitempty"`
	Title          string            `json:"title"`
	Dir            string            `json:"dir,omitempty"`
	Kind           string            `json:"kind"`
	Path           string            `json:"path"`
	Summary        string            `json:"summary"`
	BodyHash       string            `json:"body_hash,omitempty"`
	Generator      string            `json:"generator,omitempty"`
	Processes      []string          `json:"processes,omitempty"`
	SourceFiles    []string          `json:"source_files,omitempty"`
	Communities    []int             `json:"communities,omitempty"`
	FocusQuestions []string          `json:"focus_questions,omitempty"`
	Headings       []HeadingLink     `json:"headings,omitempty"`
	StaleReasons   []string          `json:"stale_reasons,omitempty"`
	Order          int               `json:"order"`
	TokensEst      int               `json:"tokens_est"`
	Edited         bool              `json:"edited,omitempty"`
	Stale          bool              `json:"stale,omitempty"`
}

// Manifest is the machine-readable wiki catalog stored at <wiki_dir>/manifest.json.
type Manifest struct {
	Provenance    Provenance   `json:"provenance"`
	RepoName      string       `json:"repo_name"`
	RepoSummary   string       `json:"repo_summary"`
	SiteDir       string       `json:"site_dir,omitempty"`
	Pages         []PageRecord `json:"pages"`
	Capabilities  []Capability `json:"capabilities"`
	SchemaVersion int          `json:"schema_version"`
}

// Config mirrors the `wiki:` block in .fabrik/config.yaml.
type Config struct {
	Site        *bool  `yaml:"site,omitempty" json:"site,omitempty"`
	Dir         string `yaml:"dir" json:"dir"`
	Mode        string `yaml:"mode" json:"mode"`
	RootLLMsTxt bool   `yaml:"root_llms_txt" json:"root_llms_txt"`
}

// ProgressPage is one planned page announced in the "outline" progress stage.
type ProgressPage struct {
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	ParentSlug string `json:"parent_slug,omitempty"`
}

// BuildProgressEvent reports real-time wiki build progress to CLI/GUI listeners.
type BuildProgressEvent struct {
	RepoPath        string         `json:"repo_path"`
	Stage           string         `json:"stage"`
	Mode            string         `json:"mode,omitempty"`
	Provider        string         `json:"provider,omitempty"`
	Model           string         `json:"model,omitempty"`
	Warning         string         `json:"warning,omitempty"`
	PageStatus      string         `json:"page_status,omitempty"`
	CurrentSlug     string         `json:"current_slug,omitempty"`
	CurrentTitle    string         `json:"current_title,omitempty"`
	Activity        string         `json:"activity,omitempty"`
	RunID           string         `json:"run_id"`
	Error           string         `json:"error,omitempty"`
	Pages           []ProgressPage `json:"pages,omitempty"`
	ElapsedMs       int64          `json:"elapsed_ms"`
	CompletedPages  int            `json:"completed_pages"`
	TotalPages      int            `json:"total_pages"`
	PagesWritten    int            `json:"pages_written,omitempty"`
	PagesCached     int            `json:"pages_cached,omitempty"`
	PagesFailed     int            `json:"pages_failed,omitempty"`
	PagesUpdated    int            `json:"pages_updated,omitempty"`
	PagesReanchored int            `json:"pages_reanchored,omitempty"`
	PagesKept       int            `json:"pages_kept,omitempty"`
}

// BuildOpts configures `Build`.
type BuildOpts struct {
	Progress    func(BuildProgressEvent) `json:"-"`
	Provider    string                   `json:"provider,omitempty"`
	OutDir      string                   `json:"out_dir,omitempty"`
	Mode        string                   `json:"mode,omitempty"`
	RunID       string                   `json:"run_id,omitempty"`
	Model       string                   `json:"model,omitempty"`
	RepoPath    string                   `json:"repo_path"`
	Concurrency int                      `json:"concurrency,omitempty"`
	Fresh       bool                     `json:"fresh,omitempty"`
	Replan      bool                     `json:"replan,omitempty"`
	Site        bool                     `json:"site,omitempty"`
	SiteSet     bool                     `json:"-"`
	RootLLMsTxt bool                     `json:"root_llms_txt,omitempty"`
}

// BuildResult summarizes a completed wiki build.
type BuildResult struct {
	Provenance      Provenance `json:"provenance"`
	OutDir          string     `json:"out_dir"`
	SiteDir         string     `json:"site_dir,omitempty"`
	ModeUsed        string     `json:"mode_used"`
	Generator       string     `json:"generator"`
	Warnings        []string   `json:"warnings,omitempty"`
	PagesUpdated    int        `json:"pages_updated"`
	PagesFailed     int        `json:"pages_failed"`
	PagesSkipped    int        `json:"pages_skipped"`
	PagesReanchored int        `json:"pages_reanchored"`
	PagesKept       int        `json:"pages_kept"`
	Capabilities    int        `json:"capabilities"`
	IndexedChunks   int        `json:"indexed_chunks"`
	PagesWritten    int        `json:"pages_written"`
	PagesTotal      int        `json:"pages_total"`
	ElapsedMs       int64      `json:"elapsed_ms"`
}

// StatusResult reports live freshness of an existing wiki against current git/workspace files.
type StatusResult struct {
	CurrentGit   Provenance   `json:"current_git"`
	Generated    Provenance   `json:"generated"`
	OutDir       string       `json:"out_dir"`
	SiteDir      string       `json:"site_dir,omitempty"`
	StaleFiles   []string     `json:"stale_files,omitempty"`
	Pages        []PageRecord `json:"pages,omitempty"`
	StalePages   int          `json:"stale_pages"`
	PagesTotal   int          `json:"pages_total"`
	Capabilities int          `json:"capabilities"`
	Exists       bool         `json:"exists"`
	SiteExists   bool         `json:"site_exists"`
	Stale        bool         `json:"stale"`
}

// PageContent is returned by ReadPage for CLI/MCP/GUI consumption.
type PageContent struct {
	Provenance   Provenance    `json:"provenance"`
	Slug         string        `json:"slug"`
	Title        string        `json:"title"`
	Kind         string        `json:"kind"`
	Path         string        `json:"path"`
	Markdown     string        `json:"markdown"`
	Body         string        `json:"body"`
	Headings     []HeadingLink `json:"headings,omitempty"`
	StaleReasons []string      `json:"stale_reasons,omitempty"`
	SourceFiles  []string      `json:"source_files,omitempty"`
	Stale        bool          `json:"stale"`
}

// SearchHit represents one ranked fuzzy/FTS match across wiki sections.
type SearchHit struct {
	Slug      string  `json:"slug"`
	Title     string  `json:"title"`
	Heading   string  `json:"heading"`
	Anchor    string  `json:"anchor"`
	Kind      string  `json:"kind"`
	Snippet   string  `json:"snippet"`
	MatchKind string  `json:"match_kind"`
	Score     float64 `json:"score"`
	Fuzzy     bool    `json:"fuzzy"`
}

// SearchResult wraps search hits and provenance.
type SearchResult struct {
	Provenance Provenance  `json:"provenance"`
	Query      string      `json:"query"`
	Hits       []SearchHit `json:"hits"`
	Total      int         `json:"total"`
	Stale      bool        `json:"stale"`
}

// AskResult holds a wiki Q&A response with citations.
type AskResult struct {
	Provenance Provenance  `json:"provenance"`
	Question   string      `json:"question"`
	Answer     string      `json:"answer"`
	ModeUsed   string      `json:"mode_used"`
	Citations  []SearchHit `json:"citations"`
}

// PlannedPage describes one AI-planned wiki page (a chapter or subpage).
type PlannedPage struct {
	Slug           string   `json:"slug"`
	ParentSlug     string   `json:"parent_slug,omitempty"`
	Title          string   `json:"title"`
	Kind           string   `json:"kind,omitempty"`
	Summary        string   `json:"summary"`
	SourceFiles    []string `json:"source_files,omitempty"`
	FocusQuestions []string `json:"focus_questions,omitempty"`
}

// OutlinePlan is the hierarchical chapter catalog produced by Pass 1 (AI Topic Planner).
type OutlinePlan struct {
	RepoSummary string        `json:"repo_summary,omitempty"`
	Pages       []PlannedPage `json:"pages"`
}

// OutlinePlanRequest supplies grounded RepoFacts for Pass 1 AI Wiki Outline planning.
type OutlinePlanRequest struct {
	RepoPath   string
	RepoName   string
	Facts      *RepoFacts
	Provenance Provenance
	OnActivity func(string)
	// RepairHint is set on the single retry: the parse error or validation issues of the previous answer.
	RepairHint string
	// Existing and Uncovered switch the planner to extend mode: return only NEW pages for the uncovered
	// subsystems, never changing or repeating an existing slug.
	Existing  []PageSpec
	Uncovered []Subsystem
}

// PageSynthesisRequest supplies the page's place in the outline, its source files and key symbols
// so the AI writer reads code instead of rewriting a structural draft.
type PageSynthesisRequest struct {
	Facts         *RepoFacts
	OnActivity    func(string)
	Provenance    Provenance
	RepoPath      string
	RepoName      string
	RetryFeedback string
	CurrentBody   string
	Outline       []PageSpec
	Symbols       []SymbolRef
	Changes       []FileChange
	Page          PageSpec
}

// AskRequest supplies question, retrieved wiki excerpts, and graph_smart context.
type AskRequest struct {
	GraphSmart *graph.SmartResult
	Provenance Provenance
	RepoPath   string
	RepoName   string
	Question   string
	Hits       []SearchHit
	Excerpts   []string
}

// Synthesizer optionally plans, enriches pages, and answers questions via an ACP provider.
type Synthesizer interface {
	Name() string
	Available(ctx context.Context) bool
	PlanOutline(ctx context.Context, req OutlinePlanRequest) (*OutlinePlan, error)
	SynthesizePage(ctx context.Context, req PageSynthesisRequest) (string, error)
	AnswerQuestion(ctx context.Context, req AskRequest) (string, error)
}

// PageSpec is an internal blueprint for one generated wiki page.
type PageSpec struct {
	Summary        string
	ParentSlug     string
	Title          string
	Dir            string
	Kind           string
	RelPath        string
	Slug           string
	Processes      []string
	Communities    []int
	SourceFiles    []string
	FocusQuestions []string
	Order          int
	CommunityID    int
	HasCommID      bool
}
