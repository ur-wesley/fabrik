package canvasacp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Provider identifies an ACP backend (opencode|cursor|antigravity|claude);
// FakeProvider reports ProviderOpenCode so it can stand in for
// offline unit/parity tests.
type Provider string

const (
	ProviderOpenCode    Provider = "opencode"
	ProviderCursor      Provider = "cursor"
	ProviderAntigravity Provider = "antigravity"
	ProviderClaude      Provider = "claude"
)

// NormalizeProvider lowercases/trims s; opencode|cursor|antigravity|claude are valid.
func NormalizeProvider(s string) (Provider, error) {
	p := Provider(strings.ToLower(strings.TrimSpace(s)))
	switch p {
	case ProviderOpenCode, ProviderCursor, ProviderAntigravity, ProviderClaude:
		return p, nil
	default:
		return "", fmt.Errorf("fabrik: invalid ACP provider %q (want opencode|cursor|antigravity|claude)", s)
	}
}

// SupportsAutoAccess reports whether the provider has a native classifier-based
// auto-approval mode that AccessMode "auto" maps to.
func SupportsAutoAccess(p Provider) bool {
	switch p {
	case ProviderClaude, ProviderCursor, ProviderAntigravity:
		return true
	default:
		return false
	}
}

// ModelInfo describes one model offered by a provider. Label is the
// human-readable name shown in the model picker.
type ModelInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// ReasoningMode: "effort" (levels via a separate effort setting, see ReasoningLevels),
	// "variant" (level baked into the ID; siblings share Family), "none", or "" (unknown).
	ReasoningMode   string   `json:"reasoning_mode,omitempty"`
	ReasoningLevels []string `json:"reasoning_levels,omitempty"` // effort mode, ascending
	Family          string   `json:"family,omitempty"`           // variant mode: ID with the level token removed
	FamilyLabel     string   `json:"family_label,omitempty"`     // variant mode: Label with the level words removed
	Reasoning       string   `json:"reasoning,omitempty"`        // variant mode: this ID's level; "default" when unsuffixed but has suffixed siblings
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
	ID                string   `json:"id"`
	Provider          Provider `json:"provider"`
	BoardID           string   `json:"board_id"`
	Model             string   `json:"model"`
	Scope             []string `json:"scope,omitempty"`
	ScopeContext      string   `json:"scope_context,omitempty"`
	RepoPath          string   `json:"repo_path,omitempty"`
	ProviderSessionID string   `json:"provider_session_id,omitempty"`
	ThinkingLevel       string   `json:"thinking_level,omitempty"`
	Agent               string   `json:"agent,omitempty"`
	AccessMode          string   `json:"access_mode,omitempty"`
	AllowedSubagents    []string          `json:"allowed_subagents,omitempty"`
	HasAllowedSubagents bool              `json:"-"`
	FastModel           string            `json:"fast_model,omitempty"`
	SubagentModels      map[string]string `json:"subagent_models,omitempty"`
	MaxRetries          int               `json:"max_retries,omitempty"`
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
	EventKindText       = "text"
	EventKindThinking   = "thinking"
	EventKindToolStart  = "tool_start"
	EventKindToolEnd    = "tool_end"
	EventKindActivity   = "activity"
	EventKindConfirm    = "confirm"
	EventKindQuestion   = "question"
	EventKindPermission = "permission"
	EventKindBoardDirty       = "board_dirty"
	EventKindPatch            = "patch"
	EventKindSuggestedActions = "suggested_actions"
	EventKindError            = "error"
)

var patchEventKinds = EventKindText + "|" + EventKindThinking + "|" + EventKindToolStart + "|" +
	EventKindToolEnd + "|" + EventKindActivity + "|" + EventKindConfirm + "|" +
	EventKindQuestion + "|" + EventKindPermission + "|" +
	EventKindBoardDirty + "|" + EventKindPatch + "|" + EventKindSuggestedActions + "|" + EventKindError

// QuestionOption is one selectable choice in a QuestionField.
type QuestionOption struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// QuestionWhen conditionally shows a QuestionField based on another field's answer.
type QuestionWhen struct {
	Key   string `json:"key"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}

// QuestionField describes one input field in an interactive agent question form.
type QuestionField struct {
	Key         string           `json:"key"`
	Title       string           `json:"title,omitempty"`
	Description string           `json:"description,omitempty"`
	Type        string           `json:"type"`
	Required    bool             `json:"required,omitempty"`
	Hidden      bool             `json:"hidden,omitempty"`
	Placeholder string           `json:"placeholder,omitempty"`
	Default     any              `json:"default,omitempty"`
	Custom      bool             `json:"custom,omitempty"`
	Options     []QuestionOption `json:"options,omitempty"`
	When        []QuestionWhen   `json:"when,omitempty"`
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
	ID        string   `json:"id"`
	SessionID string   `json:"session_id,omitempty"`
	Action    string   `json:"action"`
	Resources []string `json:"resources,omitempty"`
	Message   string   `json:"message,omitempty"`
	Save      []string `json:"save,omitempty"`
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
	Kind              string             `json:"kind,omitempty"`
	TaskID            string             `json:"task_id,omitempty"`
	Agent             string             `json:"agent,omitempty"`
	Tool              string             `json:"tool,omitempty"`
	Title             string             `json:"title,omitempty"`
	Status            string             `json:"status,omitempty"`
	Detail            string             `json:"detail,omitempty"`
	TokensIn          int                `json:"tokens_in,omitempty"`
	TokensOut         int                `json:"tokens_out,omitempty"`
	Confirm           bool               `json:"confirm,omitempty"`
	Question          *QuestionRequest   `json:"question,omitempty"`
	Permission        *PermissionRequest `json:"permission,omitempty"`
	SuggestedActions  []SuggestedAction  `json:"suggested_actions,omitempty"`
	ProviderSessionID string             `json:"provider_session_id,omitempty"`
	BoardDirty        bool               `json:"board_dirty,omitempty"`
	Op                PatchOp            `json:"op,omitempty"`
	Payload           json.RawMessage    `json:"payload,omitempty"`
	Reply             string             `json:"reply,omitempty"`
}

func validActivityKind(kind string) bool {
	switch kind {
	case EventKindText, EventKindThinking, EventKindToolStart, EventKindToolEnd,
		EventKindActivity, EventKindConfirm, EventKindQuestion, EventKindPermission,
		EventKindBoardDirty, EventKindPatch, EventKindSuggestedActions, EventKindError:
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
	if kind != "" {
		if !validActivityKind(kind) {
			return fmt.Errorf("fabrik: invalid patch event kind %q (want %s)", kind, patchEventKinds)
		}
		if kind != EventKindPatch {
			if e.Op != "" {
				return fmt.Errorf("fabrik: activity kind %q must not carry op", kind)
			}
			if len(e.Payload) != 0 {
				return fmt.Errorf("fabrik: activity kind %q must not carry payload", kind)
			}
			return nil
		}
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
