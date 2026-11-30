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
	GitDirty       bool   `json:"git_dirty" yaml:"git_dirty"`
	GitDescribe    string `json:"git_describe,omitempty" yaml:"git_describe,omitempty"`
	GitRemote      string `json:"git_remote,omitempty" yaml:"git_remote,omitempty"`
	FabrikVersion  string `json:"fabrik_version" yaml:"fabrik_version"`
	Generator      string `json:"generator" yaml:"generator"`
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
	Level  int    `json:"level"`
	Title  string `json:"title"`
	Anchor string `json:"anchor"`
}

// PageRecord describes one generated page in manifest.json.
type PageRecord struct {
	Slug         string            `json:"slug"`
	ParentSlug   string            `json:"parent_slug,omitempty"`
	Title        string            `json:"title"`
	Dir          string            `json:"dir,omitempty"`
	Kind         string            `json:"kind"` // index|getting-started|architecture|section|subsystem|development|topic
	Path         string            `json:"path"` // relative to wiki dir, e.g. index.md or cli/internal-wiki.md
	Summary      string            `json:"summary"`
	Order        int               `json:"order"`
	Generator    string            `json:"generator,omitempty"`
	Communities  []int             `json:"communities,omitempty"`
	Processes    []string          `json:"processes,omitempty"`
	SourceFiles  []string          `json:"source_files,omitempty"`
	SourceHashes map[string]string `json:"source_hashes,omitempty"`
	// BodyHash is the sha256 of the page file as last written by a build; a different on-disk hash means a hand edit.
	BodyHash string `json:"body_hash,omitempty"`
	// Edited is set once a hand edit is detected and stays set (across re-anchors and AI edits) until a fresh build.
	Edited         bool          `json:"edited,omitempty"`
	FocusQuestions []string      `json:"focus_questions,omitempty"`
	Headings       []HeadingLink `json:"headings,omitempty"`
	TokensEst      int           `json:"tokens_est"`
	Stale          bool          `json:"stale,omitempty"`
	StaleReasons   []string      `json:"stale_reasons,omitempty"`
}

// Manifest is the machine-readable wiki catalog stored at <wiki_dir>/manifest.json.
type Manifest struct {
	SchemaVersion int          `json:"schema_version"`
	RepoName      string       `json:"repo_name"`
	RepoSummary   string       `json:"repo_summary"`
	Provenance    Provenance   `json:"provenance"`
	Pages         []PageRecord `json:"pages"`
	Capabilities  []Capability `json:"capabilities"`
	SiteDir       string       `json:"site_dir,omitempty"`
}

// Config mirrors the `wiki:` block in .fabrik/config.yaml.
type Config struct {
	Dir         string `yaml:"dir" json:"dir"`
	Mode        string `yaml:"mode" json:"mode"`
	Site        *bool  `yaml:"site,omitempty" json:"site,omitempty"`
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
	RunID           string         `json:"run_id"`
	RepoPath        string         `json:"repo_path"`
	Stage           string         `json:"stage"` // graph|planning|outline|writing|indexing|site|done|error|cancelled
	Provider        string         `json:"provider,omitempty"`
	Model           string         `json:"model,omitempty"`
	TotalPages      int            `json:"total_pages"`
	CompletedPages  int            `json:"completed_pages"`
	CurrentSlug     string         `json:"current_slug,omitempty"`
	CurrentTitle    string         `json:"current_title,omitempty"`
	Activity        string         `json:"activity,omitempty"`
	ElapsedMs       int64          `json:"elapsed_ms"`
	Error           string         `json:"error,omitempty"`
	Pages           []ProgressPage `json:"pages,omitempty"`            // only on stage "outline"
	PageStatus      string         `json:"page_status,omitempty"`      // queued|writing|done|cached|updated|reanchored|kept|failed (with CurrentSlug)
	Warning         string         `json:"warning,omitempty"`          // non-fatal per-page or build warning
	PagesWritten    int            `json:"pages_written,omitempty"`    // on "done"
	PagesCached     int            `json:"pages_cached,omitempty"`     // on "done"
	PagesFailed     int            `json:"pages_failed,omitempty"`     // on "done"
	PagesUpdated    int            `json:"pages_updated,omitempty"`    // on "done": AI edits applied
	PagesReanchored int            `json:"pages_reanchored,omitempty"` // on "done": citations shifted without AI
	PagesKept       int            `json:"pages_kept,omitempty"`       // on "done": update failed, previous page kept
}

// BuildOpts configures `Build`.
type BuildOpts struct {
	RunID       string                   `json:"run_id,omitempty"`
	RepoPath    string                   `json:"repo_path"`
	OutDir      string                   `json:"out_dir,omitempty"`
	Mode        string                   `json:"mode,omitempty"` // auto|deterministic|ai
	Fresh       bool                     `json:"fresh,omitempty"`
	Replan      bool                     `json:"replan,omitempty"` // plan a new outline, then update pages
	Site        bool                     `json:"site,omitempty"`
	SiteSet     bool                     `json:"-"`
	RootLLMsTxt bool                     `json:"root_llms_txt,omitempty"`
	Provider    string                   `json:"provider,omitempty"`
	Model       string                   `json:"model,omitempty"`
	Concurrency int                      `json:"concurrency,omitempty"`
	Progress    func(BuildProgressEvent) `json:"-"`
}

// BuildResult summarizes a completed wiki build.
type BuildResult struct {
	OutDir          string     `json:"out_dir"`
	SiteDir         string     `json:"site_dir,omitempty"`
	ModeUsed        string     `json:"mode_used"`
	Generator       string     `json:"generator"`
	PagesTotal      int        `json:"pages_total"`
	PagesWritten    int        `json:"pages_written"`
	PagesSkipped    int        `json:"pages_skipped"`
	PagesFailed     int        `json:"pages_failed"`
	PagesUpdated    int        `json:"pages_updated"`
	PagesReanchored int        `json:"pages_reanchored"`
	PagesKept       int        `json:"pages_kept"`
	Capabilities    int        `json:"capabilities"`
	IndexedChunks   int        `json:"indexed_chunks"`
	Provenance      Provenance `json:"provenance"`
	Warnings        []string   `json:"warnings,omitempty"`
	ElapsedMs       int64      `json:"elapsed_ms"`
}

// StatusResult reports live freshness of an existing wiki against current git/workspace files.
type StatusResult struct {
	Exists       bool         `json:"exists"`
	OutDir       string       `json:"out_dir"`
	SiteExists   bool         `json:"site_exists"`
	SiteDir      string       `json:"site_dir,omitempty"`
	Stale        bool         `json:"stale"`
	StalePages   int          `json:"stale_pages"`
	StaleFiles   []string     `json:"stale_files,omitempty"`
	PagesTotal   int          `json:"pages_total"`
	Capabilities int          `json:"capabilities"`
	CurrentGit   Provenance   `json:"current_git"`
	Generated    Provenance   `json:"generated"`
	Pages        []PageRecord `json:"pages,omitempty"`
}

// PageContent is returned by ReadPage for CLI/MCP/GUI consumption.
type PageContent struct {
	Slug         string        `json:"slug"`
	Title        string        `json:"title"`
	Kind         string        `json:"kind"`
	Path         string        `json:"path"`
	Markdown     string        `json:"markdown"`
	Body         string        `json:"body"`
	Headings     []HeadingLink `json:"headings,omitempty"`
	Stale        bool          `json:"stale"`
	StaleReasons []string      `json:"stale_reasons,omitempty"`
	SourceFiles  []string      `json:"source_files,omitempty"`
	Provenance   Provenance    `json:"provenance"`
}

// SearchHit represents one ranked fuzzy/FTS match across wiki sections.
type SearchHit struct {
	Slug      string  `json:"slug"`
	Title     string  `json:"title"`
	Heading   string  `json:"heading"`
	Anchor    string  `json:"anchor"`
	Kind      string  `json:"kind"`
	Snippet   string  `json:"snippet"`
	Score     float64 `json:"score"`
	Fuzzy     bool    `json:"fuzzy"`
	MatchKind string  `json:"match_kind"` // exact|fts|fuzzy
}

// SearchResult wraps search hits and provenance.
type SearchResult struct {
	Query      string      `json:"query"`
	Hits       []SearchHit `json:"hits"`
	Total      int         `json:"total"`
	Stale      bool        `json:"stale"`
	Provenance Provenance  `json:"provenance"`
}

// AskResult holds a wiki Q&A response with citations.
type AskResult struct {
	Question   string      `json:"question"`
	Answer     string      `json:"answer"`
	Citations  []SearchHit `json:"citations"`
	ModeUsed   string      `json:"mode_used"`
	Provenance Provenance  `json:"provenance"`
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
	RepoPath   string
	RepoName   string
	Page       PageSpec
	Outline    []PageSpec  // all final page specs, used for parent/sibling/child links
	Symbols    []SymbolRef // key symbols defined in Page.SourceFiles
	Facts      *RepoFacts
	Provenance Provenance
	OnActivity func(string)
	// RetryFeedback is set on a retry: why the previous answer was rejected.
	RetryFeedback string
	// CurrentBody switches synthesis to edit mode: update this page from Changes instead of writing it anew.
	CurrentBody string
	Changes     []FileChange
}

// AskRequest supplies question, retrieved wiki excerpts, and graph_smart context.
type AskRequest struct {
	RepoPath   string
	RepoName   string
	Question   string
	Hits       []SearchHit
	Excerpts   []string
	GraphSmart *graph.SmartResult
	Provenance Provenance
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
	Slug           string
	ParentSlug     string
	Title          string
	Dir            string
	Kind           string
	RelPath        string
	Order          int
	Summary        string
	Communities    []int
	Processes      []string
	SourceFiles    []string
	FocusQuestions []string
	CommunityID    int
	HasCommID      bool
}
