package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// Thought kinds. Canvas NEVER owns open|active|done — those belong to issues.
const (
	ThoughtKindIdea      = "idea"
	ThoughtKindDecision  = "decision"
	ThoughtKindFeature   = "feature"
	ThoughtKindTodoDraft = "todo-draft"

	// Loop Factory CardTypes (docs/CANVAS.md §4): exploration, execution
	// and production cards on top of the base four. Still canvas-local:
	// open|active|done stay rejected (issues own them).
	ThoughtKindRoot       = "root"
	ThoughtKindThread     = "thread"
	ThoughtKindDiscuss    = "discuss"
	ThoughtKindTask       = "task"
	ThoughtKindBuild      = "build"
	ThoughtKindSpec       = "spec"
	ThoughtKindVerify     = "verify"
	ThoughtKindContext    = "context"
	ThoughtKindConstraint = "constraint"
	ThoughtKindNote       = "note"
)

// Branch statuses.
const (
	BranchStatusDraft     = "draft"
	BranchStatusCandidate = "candidate"
	BranchStatusPromoted  = "promoted"
	BranchStatusArchived  = "archived"
)

// Edge kinds. "blocks" is LOCAL-ONLY: never mirrored to issue_deps until promote.
const (
	EdgeKindLeadsTo    = "leads_to"
	EdgeKindBranchOf   = "branch_of"
	EdgeKindImplements = "implements"
	EdgeKindRelates    = "relates"
	EdgeKindBlocks     = "blocks"
	// Loop Factory edges: rollup carries a Discuss outcome back into its
	// parent thread/spec; context anchors a context card to a thread/build.
	EdgeKindRollup  = "rollup"
	EdgeKindContext = "context"
)

// ACP providers.
const (
	ACPProviderOpenCode    = "opencode"
	ACPProviderCursor      = "cursor"
	ACPProviderAntigravity = "antigravity"
	ACPProviderClaude      = "claude"
	ACPProviderACP         = "acp"
)

// Default primary chat agent and directory access modes.
const (
	DefaultCanvasAgent = "general"

	CanvasAgentGeneral   = "general"
	CanvasAgentCanvas    = "canvas"
	CanvasAgentDiscuss   = "discuss"
	CanvasAgentArchitect = "architect"
	CanvasAgentDispatch  = "dispatch"
	CanvasAgentBuild     = "build"

	AccessModeFull     = "full"
	AccessModeAuto     = "auto"
	AccessModeAsk      = "ask"
	AccessModeReadOnly = "read-only"
)

// Board is a canvas board inside a project.
type Board struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Title     string `json:"title"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Branch is a solution branch on a board.
type Branch struct {
	ID              string  `json:"id"`
	BoardID         string  `json:"board_id"`
	ParentBranchID  *string `json:"parent_branch_id,omitempty"`
	Name            string  `json:"name"`
	Status          string  `json:"status"`
	CommitRationale string  `json:"commit_rationale"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

// Thought is a single canvas node. Layout lives in a separate table so moves
// never rewrite thought content.
type Thought struct {
	ID           string  `json:"id"`
	BoardID      string  `json:"board_id"`
	BranchID     *string `json:"branch_id,omitempty"`
	Kind         string  `json:"kind"`
	Title        string  `json:"title"`
	Body         string  `json:"body"`
	IssueID      *string `json:"issue_id,omitempty"`
	IssueRepo    *string `json:"issue_repo,omitempty"`
	FileRefsJSON string  `json:"file_refs_json"`
	MetaJSON     string  `json:"meta_json"`
	ArchivedAt   string  `json:"archived_at,omitempty"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

// Position is a thought's viewport coordinate (canvas_layout row).
type Position struct {
	ThoughtID string  `json:"thought_id"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
}

// Edge links two thoughts on the same board.
type Edge struct {
	ID         string  `json:"id"`
	BoardID    string  `json:"board_id"`
	FromID     string  `json:"from_id"`
	ToID       string  `json:"to_id"`
	Kind       string  `json:"kind"`
	CreatedAt  string  `json:"created_at"`
	Confidence float64 `json:"confidence"`
	AutoLinked bool    `json:"auto_linked"`
}

// DecisionRecord is the Working Backwards / trade-off record for a decision thought.
type DecisionRecord struct {
	SelectedBranchID     *string `json:"selected_branch_id,omitempty"`
	DecidedAt            *string `json:"decided_at,omitempty"`
	ThoughtID            string  `json:"thought_id"`
	Reversibility        string  `json:"reversibility"`
	WorkingBackwardsJSON string  `json:"working_backwards_json"`
	CriteriaJSON         string  `json:"criteria_json"`
	OptionsJSON          string  `json:"options_json"`
	DisagreeAndCommit    string  `json:"disagree_and_commit"`
	DecidedBy            string  `json:"decided_by"`
	InfoConfidence       int     `json:"info_confidence"`
}

// ACPSession is an agent chat session scoped to a board.
type ACPSession struct {
	ThinkingLevel        string  `json:"thinking_level,omitempty"`
	Title                string  `json:"title,omitempty"`
	Provider             string  `json:"provider"`
	Model                string  `json:"model"`
	ScopeJSON            string  `json:"scope_json"`
	ProviderSessionID    string  `json:"provider_session_id"`
	BoardID              string  `json:"board_id"`
	AccessMode           string  `json:"access_mode,omitempty"`
	ToolsConfigJSON      string  `json:"tools_config_json"`
	ArchivedAt           string  `json:"archived_at,omitempty"`
	Agent                string  `json:"agent,omitempty"`
	ThreadKind           string  `json:"thread_kind,omitempty"`
	ParentSessionID      string  `json:"parent_session_id,omitempty"`
	BuildStatus          string  `json:"build_status,omitempty"`
	LastMessageAt        string  `json:"last_message_at"`
	CreatedAt            string  `json:"created_at"`
	LastTurnAt           string  `json:"last_turn_at,omitempty"`
	WorktreePath         string  `json:"worktree_path,omitempty"`
	WorktreeBranch       string  `json:"worktree_branch,omitempty"`
	BaseBranch           string  `json:"base_branch,omitempty"`
	ID                   string  `json:"id"`
	CacheReadTokens      int     `json:"cache_read_tokens"`
	CostUSD              float64 `json:"cost_usd"`
	LastContextTokens    int     `json:"last_context_tokens"`
	LastInputTokens      int     `json:"last_input_tokens"`
	LastOutputTokens     int     `json:"last_output_tokens"`
	LastReasoningTokens  int     `json:"last_reasoning_tokens"`
	LastCacheReadTokens  int     `json:"last_cache_read_tokens"`
	LastCacheWriteTokens int     `json:"last_cache_write_tokens"`
	CacheWriteTokens     int     `json:"cache_write_tokens"`
	ReasoningTokens      int     `json:"reasoning_tokens"`
	TokensOut            int     `json:"tokens_out"`
	TokensIn             int     `json:"tokens_in"`
	MessageCount         int     `json:"message_count"`
	AutoContinueCount    int     `json:"auto_continue_count"`
	PromptCacheExpiresAt string  `json:"prompt_cache_expires_at,omitempty"`
	LastCompactedAt      string  `json:"last_compacted_at,omitempty"`
	PromptCacheTTLMS     int     `json:"prompt_cache_ttl_ms,omitempty"`
	AutoCompactThreshold int     `json:"auto_compact_threshold,omitempty"`
	QueuePaused          bool    `json:"queue_paused"`
	ReplayPending        bool    `json:"replay_pending"`
	AutoContinue         bool    `json:"auto_continue"`
	CompactionDismissed  bool    `json:"compaction_dismissed,omitempty"`
}

// ChatMessage is one message inside an ACP session.
type ChatMessage struct {
	ID              string  `json:"id"`
	SessionID       string  `json:"session_id"`
	Role            string  `json:"role"`
	Body            string  `json:"body"`
	PatchJSON       *string `json:"patch_json,omitempty"`
	ActivityJSON    *string `json:"activity_json,omitempty"`
	AttachmentsJSON *string `json:"attachments_json,omitempty"`
	CreatedAt       string  `json:"created_at"`
}

// NormalizeThoughtKind lowercases/trims kind, defaults empty to idea, and
// REJECTS open|active|done (those belong to issues, never to thoughts).
func NormalizeThoughtKind(kind string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == "" {
		return ThoughtKindIdea, nil
	}
	switch k {
	case ThoughtKindIdea, ThoughtKindDecision, ThoughtKindFeature, ThoughtKindTodoDraft,
		ThoughtKindRoot, ThoughtKindThread, ThoughtKindDiscuss, ThoughtKindTask,
		ThoughtKindBuild, ThoughtKindSpec, ThoughtKindVerify, ThoughtKindContext,
		ThoughtKindConstraint, ThoughtKindNote:
		return k, nil
	case "open", "active", "done":
		return "", fmt.Errorf(
			"fabrik: thought kind %q is rejected (open|active|done belong to issues, "+
				"use idea|decision|feature|todo-draft|root|thread|discuss|task|build|spec|verify|context|constraint|note)",
			k,
		)
	default:
		return "", fmt.Errorf(
			"fabrik: invalid thought kind %q (want idea|decision|feature|todo-draft|"+
				"root|thread|discuss|task|build|spec|verify|context|constraint|note)",
			k,
		)
	}
}

// NormalizeBranchStatus lowercases/trims status, defaulting empty to draft.
func NormalizeBranchStatus(status string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(status))
	if s == "" {
		return BranchStatusDraft, nil
	}
	switch s {
	case BranchStatusDraft, BranchStatusCandidate, BranchStatusPromoted, BranchStatusArchived:
		return s, nil
	default:
		return "", fmt.Errorf("fabrik: invalid branch status %q (want draft|candidate|promoted|archived)", s)
	}
}

// NormalizeEdgeKind lowercases/trims kind, defaulting empty to relates.
func NormalizeEdgeKind(kind string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == "" {
		return EdgeKindRelates, nil
	}
	switch k {
	case EdgeKindLeadsTo, EdgeKindBranchOf, EdgeKindImplements, EdgeKindRelates, EdgeKindBlocks,
		EdgeKindRollup, EdgeKindContext:
		return k, nil
	default:
		return "", fmt.Errorf(
			"fabrik: invalid edge kind %q (want leads_to|branch_of|implements|relates|blocks|rollup|context)",
			k,
		)
	}
}

// NormalizeACPProvider lowercases/trims provider; opencode|cursor|antigravity|claude|acp exist.
func NormalizeACPProvider(provider string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(provider))
	switch p {
	case ACPProviderOpenCode, ACPProviderCursor, ACPProviderAntigravity, ACPProviderClaude, ACPProviderACP:
		return p, nil
	default:
		return "", fmt.Errorf("fabrik: invalid ACP provider %q (want opencode|cursor|antigravity|claude|acp)", provider)
	}
}

// NormalizeCanvasAgent lowercases/trims a primary chat agent name, defaulting
// empty to DefaultCanvasAgent ("general") and mapping legacy CLI agent IDs to
// their dedicated non-code Canvas equivalents. It also accepts registered
// teammate handles: "agent:<slug>" and "squad:<slug>" (slug [a-z0-9-_]).
func NormalizeCanvasAgent(agent string) (string, error) {
	a := strings.ToLower(strings.TrimSpace(agent))
	if a == "" {
		return DefaultCanvasAgent, nil
	}
	if rest, ok := strings.CutPrefix(a, "agent:"); ok {
		slug := strings.TrimSpace(rest)
		if !validHandleSlug(slug) {
			return "", fmt.Errorf("fabrik: invalid canvas agent %q (want agent:<slug>)", agent)
		}
		return "agent:" + slug, nil
	}
	if rest, ok := strings.CutPrefix(a, "squad:"); ok {
		slug := strings.TrimSpace(rest)
		if !validHandleSlug(slug) {
			return "", fmt.Errorf("fabrik: invalid canvas agent %q (want squad:<slug>)", agent)
		}
		return "squad:" + slug, nil
	}
	switch a {
	case CanvasAgentGeneral, "agent":
		return CanvasAgentGeneral, nil
	case CanvasAgentCanvas:
		return CanvasAgentCanvas, nil
	case CanvasAgentDiscuss, "explore", "reviewer", "researcher":
		return CanvasAgentDiscuss, nil
	case CanvasAgentArchitect, "plan":
		return CanvasAgentArchitect, nil
	case CanvasAgentBuild:
		return CanvasAgentBuild, nil
	case CanvasAgentDispatch, "queue":
		return CanvasAgentDispatch, nil
	default:
		return "", fmt.Errorf("fabrik: invalid canvas agent %q (want "+
			"general|canvas|discuss|architect|dispatch|build|agent:<slug>|squad:<slug>)",
			agent)
	}
}

// validHandleSlug reports whether s is a valid agent/squad handle slug.
func validHandleSlug(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

// NormalizeAccessMode canonicalizes a directory access mode.
// Accepts ""/"default" -> "full", "full", "auto" (the provider's classifier-based
// auto-approval; see canvasacp.SupportsAutoAccess), "ask", "read-only"/"readonly".
// Input is trimmed and case-insensitive.
func NormalizeAccessMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case "", "default", AccessModeFull:
		return AccessModeFull, nil
	case AccessModeAuto:
		return AccessModeAuto, nil
	case AccessModeAsk:
		return AccessModeAsk, nil
	case AccessModeReadOnly, "readonly":
		return AccessModeReadOnly, nil
	default:
		return "", fmt.Errorf("fabrik: invalid access mode %q (want full|auto|ask|read-only)", mode)
	}
}

// NormalizeOptionalAccessMode canonicalizes a session access mode override.
// "" means inherit the global default and is preserved as "".
func NormalizeOptionalAccessMode(mode string) (string, error) {
	if strings.TrimSpace(mode) == "" {
		return "", nil
	}
	return NormalizeAccessMode(mode)
}

func normalizeJSONDoc(raw, def string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return def, nil
	}
	if !json.Valid([]byte(s)) {
		return "", fmt.Errorf("fabrik: invalid JSON document")
	}
	return s, nil
}

func nullIfEmpty(s string) sql.NullString {
	if strings.TrimSpace(s) == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func strPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}

func requireID(id, what string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", fmt.Errorf("fabrik: %s id is required", what)
	}
	return id, nil
}

// rowExists reports whether table has a row with the given id.
func rowExists(ctx context.Context, db *sql.DB, table, id string) (bool, error) {
	var n int
	if err := db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM "+table+" WHERE id = ?", id).Scan(&n); err != nil {
		return false, err
	}
	return n == 1, nil
}
