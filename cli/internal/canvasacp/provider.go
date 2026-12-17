package canvasacp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Provider identifies an ACP backend (opencode|cursor|antigravity|claude|acp);
// FakeProvider reports ProviderOpenCode so it can stand in for
// offline unit/parity tests.
type Provider string

const (
	ProviderOpenCode    Provider = "opencode"
	ProviderCursor      Provider = "cursor"
	ProviderAntigravity Provider = "antigravity"
	ProviderClaude      Provider = "claude"
	ProviderACP         Provider = "acp"
)

// NormalizeProvider lowercases/trims s; opencode|cursor|antigravity|claude|acp are valid.
func NormalizeProvider(s string) (Provider, error) {
	p := Provider(strings.ToLower(strings.TrimSpace(s)))
	switch p {
	case ProviderOpenCode, ProviderCursor, ProviderAntigravity, ProviderClaude, ProviderACP:
		return p, nil
	default:
		return "", fmt.Errorf("fabrik: invalid ACP provider %q (want opencode|cursor|antigravity|claude|acp)", s)
	}
}

// SupportsAutoAccess reports whether the provider has a native classifier-based
// auto-approval mode that AccessMode "auto" maps to.
func SupportsAutoAccess(p Provider) bool {
	switch p {
	case ProviderClaude, ProviderCursor, ProviderAntigravity, ProviderACP:
		return true
	case ProviderOpenCode:
		return false
	default:
		return false
	}
}

// ModelInfo describes one model offered by a provider. Label is the
// human-readable name shown in the model picker.
type ModelInfo struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	ReasoningMode string `json:"reasoning_mode,omitempty"`
	// ReasoningMode: "effort" (levels via ReasoningLevels), "variant" (level
	// baked into the ID; siblings share Family), "none", or "" (unknown).
	Family          string   `json:"family,omitempty"`
	FamilyLabel     string   `json:"family_label,omitempty"`
	Reasoning       string   `json:"reasoning,omitempty"`
	ReasoningLevels []string `json:"reasoning_levels,omitempty"`
	ContextWindow   int      `json:"context_window,omitempty"`
	MaxOutput       int      `json:"max_output,omitempty"`
}

// RuntimeMCPServer describes an MCP server passed into an isolated ACP runtime.
type RuntimeMCPServer struct {
	Env       map[string]string `json:"env,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Name      string            `json:"name"`
	Transport string            `json:"transport"`
	URL       string            `json:"url,omitempty"`
	Command   []string          `json:"command,omitempty"`
	Enabled   bool              `json:"enabled"`
}

// Reasoning modes carried by ModelInfo.ReasoningMode.
const (
	ReasoningModeEffort  = "effort"
	ReasoningModeVariant = "variant"
	ReasoningModeNone    = "none"
)

// SessionHandle identifies one live agent session on a board.
// Scope carries the file/thought refs the agent may touch.
type SessionHandle struct {
	SubagentModels    map[string]string `json:"subagent_models,omitempty"`
	SkillBodies       map[string]string `json:"-"`
	MCPOverrides      map[string]bool   `json:"mcp_overrides,omitempty"`
	ID                string            `json:"id"`
	Provider          Provider          `json:"provider"`
	ParentProvider    string            `json:"parent_provider,omitempty"`
	ParentAgent       string            `json:"parent_agent,omitempty"`
	BoardID           string            `json:"board_id"`
	Model             string            `json:"model"`
	ScopeContext      string            `json:"scope_context,omitempty"`
	RepoPath          string            `json:"repo_path,omitempty"`
	ProviderSessionID string            `json:"provider_session_id,omitempty"`
	ThinkingLevel     string            `json:"thinking_level,omitempty"`
	Agent             string            `json:"agent,omitempty"`
	AccessMode        string            `json:"access_mode,omitempty"`
	// TurnPolicy is the host's decision for this single turn (TurnPolicyRead,
	// TurnPolicyTools, TurnPolicyAgent or "" for a regular turn). The host
	// resolves it from the current user message and sets it on every Send; it is
	// never persisted (json:"-") and never inherited by a later turn.
	TurnPolicy       string             `json:"-"`
	HostToken        string             `json:"host_token,omitempty"`
	HostSessionID    string             `json:"host_session_id,omitempty"`
	HostTurnID       string             `json:"host_turn_id,omitempty"`
	HostBoardID      string             `json:"host_board_id,omitempty"`
	FastModel        string             `json:"fast_model,omitempty"`
	Scope            []string           `json:"scope,omitempty"`
	AllowedSubagents []string           `json:"allowed_subagents,omitempty"`
	EnabledSkills    []string           `json:"enabled_skills,omitempty"`
	DisabledSkills   []string           `json:"disabled_skills,omitempty"`
	MCPServers       []RuntimeMCPServer `json:"-"`
	MaxRetries       int                `json:"max_retries,omitempty"`
	SubagentDepth    int                `json:"subagent_depth,omitempty"`
	// NativeSubagentsBlocked disables the provider's native subagent tools
	// for this session (Claude --disallowedTools, OpenCode task deny): every
	// delegation must go through Fabrik MCP subagent_run, which routes to the
	// cross-provider pool. hydrateHandle sets it when the effective subagent
	// pool is non-empty and the built-in Fabrik MCP stays enabled.
	NativeSubagentsBlocked bool `json:"native_subagents_blocked,omitempty"`
	Headless               bool `json:"headless,omitempty"`
	HasAllowedSubagents    bool `json:"-"`
	HasSubagentModels      bool `json:"-"`
	HasFastModel           bool `json:"-"`
}

// PatchOp is a canvas patch operation emitted by an ACP agent.
type PatchOp string

const (
	PatchOpCreate  PatchOp = "create"
	PatchOpSplit   PatchOp = "split"
	PatchOpMerge   PatchOp = "merge"
	PatchOpMove    PatchOp = "move"
	PatchOpLink    PatchOp = "link"
	PatchOpUpdate  PatchOp = "update"
	PatchOpDelete  PatchOp = "delete"
	PatchOpBranch  PatchOp = "branch"
	PatchOpCluster PatchOp = "cluster"
	PatchOpSort    PatchOp = "sort"
)

//nolint:gochecknoglobals // allow-list table is intentionally package-level and read-only.
var patchOpList = "create|split|merge|move|link|update|delete|branch|cluster|sort"

// Valid reports whether op is a known patch op.
func (op PatchOp) Valid() bool {
	switch op {
	case PatchOpCreate, PatchOpSplit, PatchOpMerge, PatchOpMove, PatchOpLink,
		PatchOpUpdate, PatchOpDelete, PatchOpBranch, PatchOpCluster, PatchOpSort:
		return true
	default:
		return false
	}
}

// Patch event kinds for live agent activity streaming (Kind field).
const (
	EventKindText             = "text"
	EventKindThinking         = "thinking"
	EventKindToolStart        = "tool_start"
	EventKindToolEnd          = "tool_end"
	EventKindActivity         = "activity"
	EventKindConfirm          = "confirm"
	EventKindQuestion         = "question"
	EventKindPermission       = "permission"
	EventKindBoardDirty       = "board_dirty"
	EventKindPatch            = "patch"
	EventKindSuggestedActions = "suggested_actions"
	EventKindError            = "error"
	EventKindTodos            = "todos"
	EventKindFocus            = "focus"
	EventKindCompaction       = "compaction"
	// EventKindHTMLRender reports one inline page a turn published with the
	// chat_render_html tool. It is built from stored renders, never from tool
	// output, so every provider reports renders the same way.
	EventKindHTMLRender = "html_render"
	// EventKindSession marks the start of a provider session (Title + ProviderSessionID, Status "info").
	// It is emitted live but never persisted to the activity feed.
	EventKindSession = "session"
)

// Canonical event statuses. These are the only values a consumer should need to
// interpret; the wire values emitted today are mapped onto them by NormalizeStatus.
const (
	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
	StatusInfo      = "info"
)

// NormalizeStatus maps a legacy or provider-specific status string emitted on a
// PatchEvent of the given kind onto the canonical status set. Unknown values
// fall back to StatusInfo. Error events are always StatusFailed. Empty status is
// derived from the kind: tool_start is running, tool_end is completed.
//
// Legacy mapping (wire value -> canonical):
//
//	start, running, in_progress, progress -> running
//	finish, done, completed, compacted    -> completed
//	error, failed                         -> failed
//	cancelled, canceled                   -> cancelled
//	pending                               -> pending
//	updated, info                         -> info
func NormalizeStatus(kind, status string) string {
	if kind == EventKindError {
		return StatusFailed
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "":
		switch kind {
		case EventKindToolStart:
			return StatusRunning
		case EventKindToolEnd:
			return StatusCompleted
		}
		return StatusInfo
	case "start", "running", "in_progress", "progress":
		return StatusRunning
	case "finish", "done", "completed", "compacted":
		return StatusCompleted
	case "error", "failed", "failure":
		return StatusFailed
	case "cancelled", "canceled":
		return StatusCancelled
	case "pending":
		return StatusPending
	default: // "updated", "info", and anything unrecognized
		return StatusInfo
	}
}

//nolint:gochecknoglobals // allow-list table is intentionally package-level and read-only.
var patchEventKinds = EventKindText + "|" + EventKindThinking + "|" + EventKindToolStart + "|" +
	EventKindToolEnd + "|" + EventKindActivity + "|" + EventKindConfirm + "|" +
	EventKindQuestion + "|" + EventKindPermission + "|" +
	EventKindBoardDirty + "|" + EventKindPatch + "|" + EventKindSuggestedActions + "|" + EventKindError + "|" +
	EventKindTodos + "|" + EventKindFocus + "|" + EventKindCompaction + "|" + EventKindHTMLRender + "|" +
	EventKindSession

// QuestionOption is one selectable choice in a QuestionField.
type QuestionOption struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// QuestionWhen conditionally shows a QuestionField based on another field's answer.
type QuestionWhen struct {
	Value any    `json:"value"`
	Key   string `json:"key"`
	Op    string `json:"op"`
}

// QuestionField describes one input field in an interactive agent question form.
type QuestionField struct {
	Default     any              `json:"default,omitempty"`
	Key         string           `json:"key"`
	Title       string           `json:"title,omitempty"`
	Description string           `json:"description,omitempty"`
	Type        string           `json:"type"`
	Placeholder string           `json:"placeholder,omitempty"`
	Options     []QuestionOption `json:"options,omitempty"`
	When        []QuestionWhen   `json:"when,omitempty"`
	Required    bool             `json:"required,omitempty"`
	Hidden      bool             `json:"hidden,omitempty"`
	Custom      bool             `json:"custom,omitempty"`
}

// QuestionRequest describes an interactive form/question posed by an agent.
type QuestionRequest struct {
	ID        string          `json:"id"`
	SessionID string          `json:"session_id,omitempty"`
	Title     string          `json:"title"`
	Fields    []QuestionField `json:"fields"`
}

// PermissionRequest describes an interactive permission prompt posed by an agent.
type PermissionRequest struct {
	Edit      *ToolEditEvent `json:"edit,omitempty"`
	ID        string         `json:"id"`
	SessionID string         `json:"session_id,omitempty"`
	Action    string         `json:"action"`
	Command   string         `json:"command,omitempty"`
	Resources []string       `json:"resources,omitempty"`
	Message   string         `json:"message,omitempty"`
	Save      []string       `json:"save,omitempty"`
}

// SuggestedAction describes one clickable follow-up action emitted by an agent.
type SuggestedAction struct {
	ID     string `json:"id,omitempty"`
	Label  string `json:"label"`
	Prompt string `json:"prompt"`
	Kind   string `json:"kind,omitempty"`
	Action string `json:"action,omitempty"`
	Target string `json:"target,omitempty"`
}

// PatchEvent is one streamed step of an agent reply: activity metadata (Kind)
// and/or a canvas patch (Op + Payload) plus an optional conversational Reply.
// Reply-only events use Op == "" with a nil/empty Payload; patch events
// MUST use a valid patch op with valid JSON payload (or Kind "patch" with op).
type PatchEvent struct {
	Question             *QuestionRequest   `json:"question,omitempty"`
	Permission           *PermissionRequest `json:"permission,omitempty"`
	Artifact             *ArtifactEvent     `json:"artifact,omitempty"`
	Edit                 *ToolEditEvent     `json:"edit,omitempty"`
	Exec                 *ToolExecEvent     `json:"exec,omitempty"`
	HTMLRender           *HTMLRenderRef     `json:"html_render,omitempty"`
	Kind                 string             `json:"kind,omitempty"`
	TaskID               string             `json:"task_id,omitempty"`
	Agent                string             `json:"agent,omitempty"`
	Tool                 string             `json:"tool,omitempty"`
	ToolKind             string             `json:"tool_kind,omitempty"`
	ParentTaskID         string             `json:"parent_task_id,omitempty"`
	Title                string             `json:"title,omitempty"`
	Status               string             `json:"status,omitempty"`
	Detail               string             `json:"detail,omitempty"`
	ProviderSessionID    string             `json:"provider_session_id,omitempty"`
	Reply                string             `json:"reply,omitempty"`
	Op                   PatchOp            `json:"op,omitempty"`
	SuggestedActions     []SuggestedAction  `json:"suggested_actions,omitempty"`
	Locations            []ToolLocation     `json:"locations,omitempty"`
	Todos                []TodoItem         `json:"todos,omitempty"`
	Payload              json.RawMessage    `json:"payload,omitempty"`
	TokensIn             int                `json:"tokens_in,omitempty"`
	TokensOut            int                `json:"tokens_out,omitempty"`
	ContextTokens        int                `json:"context_tokens,omitempty"`
	ReasoningTokens      int                `json:"reasoning_tokens,omitempty"`
	CacheReadTokens      int                `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens     int                `json:"cache_write_tokens,omitempty"`
	PromptCacheTTLMS     int                `json:"prompt_cache_ttl_ms,omitempty"`
	PromptCacheExpiresAt string             `json:"prompt_cache_expires_at,omitempty"`
	AutoCompactThreshold int                `json:"auto_compact_threshold,omitempty"`
	PreCompactTokens     int                `json:"pre_compact_tokens,omitempty"`
	PostCompactTokens    int                `json:"post_compact_tokens,omitempty"`
	CostUSD              float64            `json:"cost_usd,omitempty"`
	DurationMS           int                `json:"duration_ms,omitempty"`
	Confirm              bool               `json:"confirm,omitempty"`
	BoardDirty           bool               `json:"board_dirty,omitempty"`
	// TS is the event time in unix milliseconds. Stamped by the chat drain loop when zero.
	TS int64 `json:"ts,omitempty"`
}

// ArtifactEvent describes a file artifact created or updated by a tool call.
// It is attached to completed tool events so the GUI can surface plans,
// specs, walkthroughs, docs, media, and data files without re-parsing
// provider-specific tool inputs.
type ArtifactEvent struct {
	Path            string `json:"path"`
	Kind            string `json:"kind,omitempty"`
	Title           string `json:"title,omitempty"`
	Summary         string `json:"summary,omitempty"`
	Operation       string `json:"operation,omitempty"` // "create" | "update"
	UserFacing      bool   `json:"user_facing,omitempty"`
	RequestFeedback bool   `json:"request_feedback,omitempty"`
}

// ACP tool kind constants for PatchEvent.ToolKind.
const (
	ToolKindRead    = "read"
	ToolKindEdit    = "edit"
	ToolKindDelete  = "delete"
	ToolKindMove    = "move"
	ToolKindSearch  = "search"
	ToolKindExecute = "execute"
	ToolKindFetch   = "fetch"
	ToolKindThink   = "think"
	ToolKindOther   = "other"
)

// ToolLocation describes a file/line range touched or read by a tool call.
type ToolLocation struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
}

// ToolEditEvent carries a structured file edit (unified diff + old/new text).
type ToolEditEvent struct {
	Path      string `json:"path"`
	Operation string `json:"operation"`
	Diff      string `json:"diff,omitempty"`
	OldText   string `json:"old_text,omitempty"`
	NewText   string `json:"new_text,omitempty"`
	Adds      int    `json:"adds,omitempty"`
	Dels      int    `json:"dels,omitempty"`
	StartLine int    `json:"start_line,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

// ToolExecEvent carries a structured command execution.
type ToolExecEvent struct {
	ExitCode   *int   `json:"exit_code,omitempty"`
	Command    string `json:"command,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
	Output     string `json:"output,omitempty"`
	DurationMS int    `json:"duration_ms,omitempty"`
	Running    bool   `json:"running,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
}

// HTMLRenderRef names one stored inline page a turn published with
// chat_render_html. It carries metadata only: the GUI reads the page body by id,
// scoped to its session.
type HTMLRenderRef struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Height int    `json:"height"`
}

// TodoItem is one normalized todo entry. Status is one of
// "pending" | "in_progress" | "completed".
type TodoItem struct {
	ID         string `json:"id,omitempty"`
	Content    string `json:"content,omitempty"`
	ActiveForm string `json:"active_form,omitempty"`
	Status     string `json:"status,omitempty"`
	Priority   string `json:"priority,omitempty"`
	Cancelled  bool   `json:"cancelled,omitempty"`
}

func validActivityKind(kind string) bool {
	switch kind {
	case EventKindText, EventKindThinking, EventKindToolStart, EventKindToolEnd,
		EventKindActivity, EventKindConfirm, EventKindQuestion, EventKindPermission,
		EventKindBoardDirty, EventKindPatch, EventKindSuggestedActions, EventKindError,
		EventKindTodos, EventKindFocus, EventKindCompaction, EventKindHTMLRender, EventKindSession:
		return true
	default:
		return false
	}
}

// Validate checks the event shape: patch events need a valid op and valid
// JSON payload; reply-only events need a non-empty Reply; kind-only activity
// events validate without op.
func (e PatchEvent) Validate() error {
	kind := strings.TrimSpace(e.Kind)
	if kind != "" && kind != EventKindPatch {
		return validateActivityEvent(e, kind)
	}
	if e.Op == "" {
		if strings.TrimSpace(e.Reply) == "" {
			return fmt.Errorf("fabrik: patch event needs an op, a reply, or an activity kind")
		}
		if len(e.Payload) != 0 {
			return fmt.Errorf("fabrik: reply-only event must not carry a payload")
		}
		return nil
	}
	if !e.Op.Valid() {
		return fmt.Errorf("fabrik: invalid patch op %q (want %s)", string(e.Op), patchOpList)
	}
	if len(e.Payload) == 0 {
		return fmt.Errorf("fabrik: patch op %q needs a JSON payload", string(e.Op))
	}
	if !json.Valid(e.Payload) {
		return fmt.Errorf("fabrik: invalid JSON payload for patch op %q", string(e.Op))
	}
	return nil
}

// validateActivityEvent checks kind-only activity events: the kind must be
// known and the event must not carry an op or payload.
func validateActivityEvent(e PatchEvent, kind string) error {
	if !validActivityKind(kind) {
		return fmt.Errorf("fabrik: invalid patch event kind %q (want %s)", kind, patchEventKinds)
	}
	if e.Op != "" {
		return fmt.Errorf("fabrik: activity kind %q must not carry op", kind)
	}
	if len(e.Payload) != 0 {
		return fmt.Errorf("fabrik: activity kind %q must not carry payload", kind)
	}
	return nil
}

// ACPProvider is the agent backend behind canvas chat. Implementations
// must be offline-safe for tests (see FakeProvider): no network I/O
// unless the concrete adapter explicitly documents it.
type ACPProvider interface {
	Name() Provider
	ListModels(ctx context.Context) ([]ModelInfo, error)
	StartSession(ctx context.Context, boardID, model string, scope []string) (SessionHandle, error)
	Send(ctx context.Context, handle SessionHandle, userMsg string) (<-chan PatchEvent, error)
	Cancel(handle SessionHandle) error
}

// InteractiveProvider is an optional extension of ACPProvider for backends
// that support mid-turn interactive questions and permission prompts.
type InteractiveProvider interface {
	ReplyQuestion(ctx context.Context, handle SessionHandle, formID string, answer map[string]any) error
	RejectQuestion(ctx context.Context, handle SessionHandle, formID string) error
	ReplyPermission(ctx context.Context, handle SessionHandle, requestID, decision, message string) error
}

// InterruptibleProvider is an optional extension of ACPProvider for backends
// that can abort the current in-flight turn without permanently cancelling the session.
type InterruptibleProvider interface {
	Interrupt(handle SessionHandle) error
}

// CompactProvider is an optional extension of ACPProvider for backends that
// can compact their native context window on demand (e.g. opencode
// summarize). Compact must be safe to call between turns.
type CompactProvider interface {
	Compact(ctx context.Context, handle SessionHandle) error
}

// CompactWithInstructionsProvider is an optional extension of CompactProvider
// for backends that accept free-form instructions for the compaction pass.
type CompactWithInstructionsProvider interface {
	CompactWithInstructions(ctx context.Context, handle SessionHandle, instructions string) error
}

// PreparedCompaction describes a compaction prepared ahead of time on a fork
// of the native provider thread, ready to be applied between turns.
type PreparedCompaction struct {
	NativeThreadID       string `json:"native_thread_id"`
	SourceNativeThreadID string `json:"source_native_thread_id"`
	CutPoint             string `json:"cut_point"`
	TokensAtCut          int    `json:"tokens_at_cut,omitempty"`
	AfterTokenCount      int    `json:"after_token_count,omitempty"`
}

// PreparedCompactionProvider is an optional extension of ACPProvider for
// backends that can compact a forked copy of the native thread ahead of time so
// applying the prepared compaction between turns is fast and lossless.
type PreparedCompactionProvider interface {
	PrepareCompaction(ctx context.Context, handle SessionHandle) (*PreparedCompaction, error)
	ApplyPreparedCompaction(ctx context.Context, handle SessionHandle, prepared PreparedCompaction) (string, error)
	DiscardPreparedCompaction(ctx context.Context, handle SessionHandle, prepared PreparedCompaction) error
	CompactionThreshold(handle SessionHandle) int
}

// TurnToucher is an optional extension of ACPProvider for backends that bound
// a turn by an idle window (see withIdleTimeout): TouchTurn resets the active
// turn's idle timer for h, so child subagent progress keeps a quiet parent
// turn alive. It is a no-op when h has no active turn.
type TurnToucher interface {
	TouchTurn(h SessionHandle)
}

// compactSlashCommand sends a provider-native slash compaction command (/compact
// or /compress) on a resumed session and drains the resulting stream.
func compactSlashCommand(
	ctx context.Context,
	handle SessionHandle,
	psid, command, instructions, label string,
	send func(context.Context, SessionHandle, string) (<-chan PatchEvent, error),
) error {
	if psid == "" {
		return fmt.Errorf("fabrik: session %q has no provider session to compact", handle.ID)
	}
	prompt := command
	if instr := strings.TrimSpace(instructions); instr != "" {
		prompt = command + " " + instr
	}
	h := handle
	h.ProviderSessionID = psid
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch, err := send(cctx, h, prompt)
	if err != nil {
		return err
	}
	for ev := range ch {
		if ev.Kind == EventKindError {
			detail := strings.TrimSpace(ev.Detail)
			if detail == "" {
				detail = label + " compact failed"
			}
			cancel()
			for range ch {
			}
			return fmt.Errorf("fabrik: %s compact: %s", label, detail)
		}
		if err := ctx.Err(); err != nil {
			cancel()
			for range ch {
			}
			return err
		}
	}
	return nil
}
