package t3engine

import "encoding/json"

// ProjectShell mirrors orchestrationProject.ts OrchestrationProjectShell.
type ProjectShell struct {
	ID                    string          `json:"id"`
	Title                 string          `json:"title"`
	HasCustomTitle        bool            `json:"hasCustomTitle,omitempty"`
	WorkspaceRoot         string          `json:"workspaceRoot"`
	RepositoryIdentity    json.RawMessage `json:"repositoryIdentity,omitempty"`
	DefaultModelSelection *ModelSelection `json:"defaultModelSelection,omitempty"`
	DefaultThreadEnvMode  string          `json:"defaultThreadEnvMode,omitempty"`
	AutoPull              *bool           `json:"autoPull,omitempty"`
	FaviconPath           *string         `json:"faviconPath,omitempty"`
	ProjectIcon           json.RawMessage `json:"projectIcon,omitempty"`
	Scripts               json.RawMessage `json:"scripts,omitempty"`
	TrackedFolders        json.RawMessage `json:"trackedFolders,omitempty"`
	PinnedAt              string          `json:"pinnedAt,omitempty"`
	ArchivedAt            string          `json:"archivedAt,omitempty"`
	CreatedAt             string          `json:"createdAt,omitempty"`
	UpdatedAt             string          `json:"updatedAt,omitempty"`
}

// LatestVisibleMessage is OrchestrationV2LatestVisibleMessageSummary.
type LatestVisibleMessage struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	Text      string `json:"text"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// PendingRuntimeRequestSummary is OrchestrationV2PendingRuntimeRequestSummary.
type PendingRuntimeRequestSummary struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	CreatedAt string `json:"createdAt,omitempty"`
	Blocking  *bool  `json:"blocking,omitempty"`
	UserOnly  *bool  `json:"userOnly,omitempty"`
}

// ThreadShell mirrors orchestrationV2.ts OrchestrationV2ThreadShell (the
// fields Fabrik projects into canvas sessions plus common metadata).
type ThreadShell struct {
	ID                     string                        `json:"id"`
	ProjectID              string                        `json:"projectId"`
	Title                  string                        `json:"title"`
	ProviderInstanceID     string                        `json:"providerInstanceId"`
	ModelSelection         ModelSelection                `json:"modelSelection"`
	RuntimeMode            string                        `json:"runtimeMode"`
	InteractionMode        string                        `json:"interactionMode"`
	Branch                 string                        `json:"branch,omitempty"`
	WorktreePath           string                        `json:"worktreePath,omitempty"`
	LinkedPullRequest      json.RawMessage               `json:"linkedPullRequest,omitempty"`
	PullRequests           json.RawMessage               `json:"pullRequests,omitempty"`
	BranchPullRequest      json.RawMessage               `json:"branchPullRequest,omitempty"`
	Issues                 json.RawMessage               `json:"issues,omitempty"`
	Lineage                json.RawMessage               `json:"lineage,omitempty"`
	ForkedFrom             json.RawMessage               `json:"forkedFrom,omitempty"`
	ActiveProviderThreadID string                        `json:"activeProviderThreadId,omitempty"`
	HistoryOrigin          string                        `json:"historyOrigin,omitempty"`
	DelegatedFrom          json.RawMessage               `json:"delegatedFrom,omitempty"`
	LatestRunID            string                        `json:"latestRunId,omitempty"`
	LatestRunRequestedAt   string                        `json:"latestRunRequestedAt,omitempty"`
	LatestRunStartedAt     string                        `json:"latestRunStartedAt,omitempty"`
	LatestRunCompletedAt   string                        `json:"latestRunCompletedAt,omitempty"`
	ActiveRunID            string                        `json:"activeRunId,omitempty"`
	Status                 string                        `json:"status,omitempty"`
	LastError              string                        `json:"lastError,omitempty"`
	LastErrorClass         string                        `json:"lastErrorClass,omitempty"`
	LastErrorCode          string                        `json:"lastErrorCode,omitempty"`
	PendingRuntimeRequest  *PendingRuntimeRequestSummary `json:"pendingRuntimeRequest,omitempty"`
	LatestVisibleMessage   *LatestVisibleMessage         `json:"latestVisibleMessage,omitempty"`
	LatestUserMessageAt    string                        `json:"latestUserMessageAt,omitempty"`
	HasActionablePlan      bool                          `json:"hasActionableProposedPlan,omitempty"`
	RunningSubagentCount   int                           `json:"runningSubagentCount,omitempty"`
	ItemCount              int                           `json:"itemCount,omitempty"`
	VisibleItemCount       int                           `json:"visibleItemCount,omitempty"`
	CreatedAt              string                        `json:"createdAt,omitempty"`
	UpdatedAt              string                        `json:"updatedAt,omitempty"`
	ArchivedAt             string                        `json:"archivedAt,omitempty"`
	SettledAt              string                        `json:"settledAt,omitempty"`
	SettledOverride        string                        `json:"settledOverride,omitempty"`
	UnsettledAt            string                        `json:"unsettledAt,omitempty"`
	PinnedAt               string                        `json:"pinnedAt,omitempty"`
	Tags                   json.RawMessage               `json:"tags,omitempty"`
	Group                  json.RawMessage               `json:"group,omitempty"`
	ToolOverrides          json.RawMessage               `json:"toolOverrides,omitempty"`
	DeletedAt              string                        `json:"deletedAt,omitempty"`
}

// ThreadShellPatch mirrors OrchestrationV2ThreadShellPatch.
type ThreadShellPatch struct {
	Title              *string         `json:"title,omitempty"`
	ProviderInstanceID *string         `json:"providerInstanceId,omitempty"`
	ModelSelection     *ModelSelection `json:"modelSelection,omitempty"`
	RuntimeMode        *string         `json:"runtimeMode,omitempty"`
	InteractionMode    *string         `json:"interactionMode,omitempty"`
	Branch             *string         `json:"branch,omitempty"`
	WorktreePath       *string         `json:"worktreePath,omitempty"`
	ProjectID          *string         `json:"projectId,omitempty"`
	ArchivedAt         *string         `json:"archivedAt,omitempty"`
	DeletedAt          *string         `json:"deletedAt,omitempty"`
	Status             *string         `json:"status,omitempty"`
}

// ShellSnapshot mirrors OrchestrationV2ShellSnapshot (thread shell snapshot
// plus projects).
type ShellSnapshot struct {
	SchemaVersion     int             `json:"schemaVersion"`
	SnapshotSequence  int             `json:"snapshotSequence"`
	Threads           []ThreadShell   `json:"threads"`
	ArchivedThreads   []ThreadShell   `json:"archivedThreads"`
	Projects          []ProjectShell  `json:"projects"`
	OlderSettled      json.RawMessage `json:"olderSettled,omitempty"`
	ProjectIdentities string          `json:"projectIdentities,omitempty"`
	CompactShell      bool            `json:"compactShell,omitempty"`
	IDTable           bool            `json:"idTable,omitempty"`
}

// ShellStreamItem mirrors OrchestrationV2ShellStreamItem (union by kind).
type ShellStreamItem struct {
	Kind                            string            `json:"kind"`
	ThroughSequence                 int               `json:"throughSequence,omitempty"`
	Sequence                        int               `json:"sequence,omitempty"`
	Snapshot                        *ShellSnapshot    `json:"snapshot,omitempty"`
	Project                         *ProjectShell     `json:"project,omitempty"`
	ProjectID                       string            `json:"projectId,omitempty"`
	Location                        string            `json:"location,omitempty"`
	Thread                          *ThreadShell      `json:"thread,omitempty"`
	ThreadID                        string            `json:"threadId,omitempty"`
	Patch                           *ThreadShellPatch `json:"patch,omitempty"`
	ResolvedRepositoryIdentityRoots []string          `json:"resolvedRepositoryIdentityRoots,omitempty"`
	CompactShell                    bool              `json:"compactShell,omitempty"`
	IDTable                         bool              `json:"idTable,omitempty"`
}

// RuntimeRequest mirrors OrchestrationV2RuntimeRequest.
type RuntimeRequest struct {
	ID                 string                            `json:"id"`
	NodeID             string                            `json:"nodeId,omitempty"`
	ProviderTurnID     string                            `json:"providerTurnId,omitempty"`
	NativeRequestRef   json.RawMessage                   `json:"nativeRequestRef,omitempty"`
	Kind               string                            `json:"kind"`
	Status             string                            `json:"status"`
	ResponseCapability *RuntimeRequestResponseCapability `json:"responseCapability,omitempty"`
	CreatedAt          string                            `json:"createdAt,omitempty"`
	ResolvedAt         string                            `json:"resolvedAt,omitempty"`
	Decision           string                            `json:"decision,omitempty"`
	Feedback           string                            `json:"feedback,omitempty"`
	Answers            json.RawMessage                   `json:"answers,omitempty"`
}

// RuntimeRequestResponseCapability is the responseCapability union on a
// RuntimeRequest (live | message | not_resumable).
type RuntimeRequestResponseCapability struct {
	Type              string `json:"type"`
	ProviderSessionID string `json:"providerSessionId,omitempty"`
	SupportsFeedback  *bool  `json:"supportsFeedback,omitempty"`
	Reason            string `json:"reason,omitempty"`
}

// PlanStep mirrors OrchestrationV2PlanStep.
type PlanStep struct {
	ID               string `json:"id"`
	Text             string `json:"text"`
	Status           string `json:"status"`
	DurationAnchorAt string `json:"durationAnchorAt,omitempty"`
	DurationMS       int    `json:"durationMs,omitempty"`
}

// UserInputOption mirrors one option of OrchestrationV2UserInputQuestion.
type UserInputOption struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Value       string `json:"value,omitempty"`
	Preview     string `json:"preview,omitempty"`
}

// UserInputQuestion mirrors OrchestrationV2UserInputQuestion.
type UserInputQuestion struct {
	ID                string            `json:"id"`
	Header            string            `json:"header"`
	Question          string            `json:"question"`
	Options           []UserInputOption `json:"options"`
	MultiSelect       *bool             `json:"multiSelect,omitempty"`
	MinSelections     *int              `json:"minSelections,omitempty"`
	AllowCustomAnswer *bool             `json:"allowCustomAnswer,omitempty"`
	InitialAnswer     string            `json:"initialAnswer,omitempty"`
	Required          *bool             `json:"required,omitempty"`
}

// ApprovalOption mirrors ProviderApprovalOption.
type ApprovalOption struct {
	Decision string `json:"decision"`
	Label    string `json:"label"`
	Warning  string `json:"warning,omitempty"`
	Scope    string `json:"scope,omitempty"`
}

// FileChangeDetail mirrors OrchestrationV2FileChangeDetail.
type FileChangeDetail struct {
	Operation string `json:"operation"`
	Path      string `json:"path"`
	OldPath   string `json:"oldPath,omitempty"`
	FileType  string `json:"fileType,omitempty"`
	MimeType  string `json:"mimeType,omitempty"`
}

// CheckpointFileSummary mirrors OrchestrationV2CheckpointFileSummary.
type CheckpointFileSummary struct {
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
}

// CheckpointFileTotals mirrors OrchestrationV2CheckpointFileTotals.
type CheckpointFileTotals struct {
	Count     int `json:"count"`
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
}

// ProviderFailure mirrors OrchestrationV2ProviderFailure.
type ProviderFailure struct {
	Class           string `json:"class"`
	Message         string `json:"message"`
	Code            string `json:"code,omitempty"`
	Retryable       *bool  `json:"retryable,omitempty"`
	ResetAt         string `json:"resetAt,omitempty"`
	VerificationURL string `json:"verificationUrl,omitempty"`
}

// ProviderRetry mirrors OrchestrationV2ProviderRetry.
type ProviderRetry struct {
	Attempt      int  `json:"attempt,omitempty"`
	MaxAttempts  *int `json:"maxAttempts,omitempty"`
	RetryDelayMS *int `json:"retryDelayMs,omitempty"`
}

// ProjectionTurnItem is a flattened view of the OrchestrationV2TurnItem
// union. Every tag matches a field of the union; union-only keys that collide
// across variants (input/output/results) are kept as raw JSON.
type ProjectionTurnItem struct {
	// Common base fields (OrchestrationV2TurnItemBaseFields + timestamps).
	ID                   string          `json:"id"`
	ThreadID             string          `json:"threadId,omitempty"`
	RunID                string          `json:"runId,omitempty"`
	NodeID               string          `json:"nodeId,omitempty"`
	ProviderThreadID     string          `json:"providerThreadId,omitempty"`
	ProviderTurnID       string          `json:"providerTurnId,omitempty"`
	NativeItemRef        json.RawMessage `json:"nativeItemRef,omitempty"`
	ParentItemID         string          `json:"parentItemId,omitempty"`
	Ordinal              int             `json:"ordinal,omitempty"`
	Status               string          `json:"status,omitempty"`
	Title                string          `json:"title,omitempty"`
	Type                 string          `json:"type"`
	StartedAt            string          `json:"startedAt,omitempty"`
	CompletedAt          string          `json:"completedAt,omitempty"`
	UpdatedAt            string          `json:"updatedAt,omitempty"`
	DeferredWork         json.RawMessage `json:"deferredWork,omitempty"`
	ToolNonExecutionKind string          `json:"toolNonExecutionKind,omitempty"`
	ToolSurface          string          `json:"toolSurface,omitempty"`
	ToolIcon             string          `json:"toolIcon,omitempty"`
	ToolSource           string          `json:"toolSource,omitempty"`

	// user_message / assistant_message.
	MessageID   string          `json:"messageId,omitempty"`
	Text        string          `json:"text,omitempty"`
	Streaming   *bool           `json:"streaming,omitempty"`
	Phase       string          `json:"phase,omitempty"`
	Delivery    string          `json:"delivery,omitempty"`
	Attachments json.RawMessage `json:"attachments,omitempty"`
	Context     json.RawMessage `json:"context,omitempty"`

	// proposed_plan / todo_list.
	PlanID      string     `json:"planId,omitempty"`
	Markdown    string     `json:"markdown,omitempty"`
	Steps       []PlanStep `json:"steps,omitempty"`
	Explanation string     `json:"explanation,omitempty"`

	// user_input_request / approval_request.
	RequestID          string              `json:"requestId,omitempty"`
	RequestKind        string              `json:"requestKind,omitempty"`
	Prompt             string              `json:"prompt,omitempty"`
	Reason             string              `json:"reason,omitempty"`
	FullAccessOverride string              `json:"fullAccessOverride,omitempty"`
	AppName            string              `json:"appName,omitempty"`
	PushHooks          json.RawMessage     `json:"pushHooks,omitempty"`
	Options            []ApprovalOption    `json:"options,omitempty"`
	Questions          []UserInputQuestion `json:"questions,omitempty"`
	QuestionAnswer     json.RawMessage     `json:"questionAnswer,omitempty"`
	ResponseMode       string              `json:"responseMode,omitempty"`

	// file_change.
	FileName  string             `json:"fileName,omitempty"`
	Additions *int               `json:"additions,omitempty"`
	Deletions *int               `json:"deletions,omitempty"`
	DiffStr   string             `json:"diffStr,omitempty"`
	OldStr    string             `json:"oldStr,omitempty"`
	NewStr    string             `json:"newStr,omitempty"`
	Operation string             `json:"operation,omitempty"`
	Changes   []FileChangeDetail `json:"changes,omitempty"`

	// command_execution / dynamic_tool (raw because both use "input"/"output").
	Input                  json.RawMessage `json:"input,omitempty"`
	Description            string          `json:"description,omitempty"`
	Output                 json.RawMessage `json:"output,omitempty"`
	OutputOmitted          bool            `json:"outputOmitted,omitempty"`
	OutputIndicatesFailure bool            `json:"outputIndicatesFailure,omitempty"`
	ExitCode               *int            `json:"exitCode,omitempty"`
	Monitor                bool            `json:"monitor,omitempty"`
	CompletionWake         string          `json:"completionWake,omitempty"`
	ToolName               string          `json:"toolName,omitempty"`
	ViewedImagePath        string          `json:"viewedImagePath,omitempty"`

	// file_search / web_search (raw "results" because both variants use it).
	Pattern  string          `json:"pattern,omitempty"`
	Patterns []string        `json:"patterns,omitempty"`
	Results  json.RawMessage `json:"results,omitempty"`

	// checkpoint.
	CheckpointID string                  `json:"checkpointId,omitempty"`
	ScopeID      string                  `json:"scopeId,omitempty"`
	Files        []CheckpointFileSummary `json:"files,omitempty"`
	FilesTotal   *CheckpointFileTotals   `json:"filesTotal,omitempty"`
	FilesOmitted json.RawMessage         `json:"filesOmitted,omitempty"`

	// run_interrupt_request / run_interrupt_result / system_notice.
	Message        string          `json:"message,omitempty"`
	UnresponsiveAt string          `json:"unresponsiveAt,omitempty"`
	Level          string          `json:"level,omitempty"`
	MCPSignIn      json.RawMessage `json:"mcpSignIn,omitempty"`

	// error.
	Failure *ProviderFailure `json:"failure,omitempty"`
	Retry   *ProviderRetry   `json:"retry,omitempty"`

	// compaction / notification / handoff.
	Driver           string `json:"driver,omitempty"`
	Summary          string `json:"summary,omitempty"`
	Detail           string `json:"detail,omitempty"`
	BeforeTokenCount int    `json:"beforeTokenCount,omitempty"`
	AfterTokenCount  int    `json:"afterTokenCount,omitempty"`
	Strategy         string `json:"strategy,omitempty"`

	// fork / thread_created / subagent.
	Source                   json.RawMessage `json:"source,omitempty"`
	TargetThreadID           string          `json:"targetThreadId,omitempty"`
	TargetRunID              string          `json:"targetRunId,omitempty"`
	TargetProviderInstanceID string          `json:"targetProviderInstanceId,omitempty"`
	TargetModel              string          `json:"targetModel,omitempty"`
	SubagentID               string          `json:"subagentId,omitempty"`
	Origin                   string          `json:"origin,omitempty"`
	ProviderInstanceID       string          `json:"providerInstanceId,omitempty"`
	ChildThreadID            string          `json:"childThreadId,omitempty"`
	RemoteChild              json.RawMessage `json:"remoteChild,omitempty"`
	Progress                 string          `json:"progress,omitempty"`
	Result                   string          `json:"result,omitempty"`

	// handoff.
	ContextHandoffID        string           `json:"contextHandoffId,omitempty"`
	FromProviderThreadIDs   []string         `json:"fromProviderThreadIds,omitempty"`
	ToProviderThreadID      string           `json:"toProviderThreadId,omitempty"`
	FromProviderInstanceIDs []string         `json:"fromProviderInstanceIds,omitempty"`
	ToProviderInstanceID    string           `json:"toProviderInstanceId,omitempty"`
	FromModelSelections     []ModelSelection `json:"fromModelSelections,omitempty"`
	ToModel                 string           `json:"toModel,omitempty"`
}

// ProjectedTurnItem mirrors OrchestrationV2ProjectedTurnItem.
type ProjectedTurnItem struct {
	Position       int                `json:"position"`
	Visibility     string             `json:"visibility,omitempty"`
	SourceThreadID string             `json:"sourceThreadId,omitempty"`
	SourceItemID   string             `json:"sourceItemId,omitempty"`
	Item           ProjectionTurnItem `json:"item"`
}

// ConversationMessage mirrors the subset of OrchestrationV2ConversationMessage
// needed for projection history fallback.
type ConversationMessage struct {
	ID        string `json:"id"`
	ThreadID  string `json:"threadId,omitempty"`
	Role      string `json:"role"`
	Text      string `json:"text"`
	Streaming bool   `json:"streaming,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// ProjectionRun mirrors the subset of OrchestrationV2Run Fabrik consumes.
type ProjectionRun struct {
	ID                 string         `json:"id"`
	ThreadID           string         `json:"threadId,omitempty"`
	Ordinal            int            `json:"ordinal,omitempty"`
	ProviderInstanceID string         `json:"providerInstanceId,omitempty"`
	ModelSelection     ModelSelection `json:"modelSelection"`
	ProviderThreadID   string         `json:"providerThreadId,omitempty"`
	UserMessageID      string         `json:"userMessageId,omitempty"`
	Status             string         `json:"status,omitempty"`
	RequestedAt        string         `json:"requestedAt,omitempty"`
	StartedAt          string         `json:"startedAt,omitempty"`
	CompletedAt        string         `json:"completedAt,omitempty"`
	CheckpointID       string         `json:"checkpointId,omitempty"`
	ContextHandoffID   string         `json:"contextHandoffId,omitempty"`
}

// ThreadProjection mirrors OrchestrationV2ThreadProjection (the fields Fabrik
// maps from).
type ThreadProjection struct {
	Thread           ThreadShell           `json:"thread"`
	Runs             []ProjectionRun       `json:"runs,omitempty"`
	RuntimeRequests  []RuntimeRequest      `json:"runtimeRequests,omitempty"`
	Messages         []ConversationMessage `json:"messages,omitempty"`
	TurnItems        []ProjectionTurnItem  `json:"turnItems,omitempty"`
	VisibleTurnItems []ProjectedTurnItem   `json:"visibleTurnItems,omitempty"`
	UpdatedAt        string                `json:"updatedAt,omitempty"`
}

// ThreadStreamItem mirrors OrchestrationV2ThreadStreamItem (union by kind).
type ThreadStreamItem struct {
	Kind                      string            `json:"kind"`
	SnapshotSequence          int               `json:"snapshotSequence,omitempty"`
	Projection                *ThreadProjection `json:"projection,omitempty"`
	HistoryCursor             *string           `json:"historyCursor,omitempty"`
	HasMoreHistory            *bool             `json:"hasMoreHistory,omitempty"`
	LatestLocalTurnOrdinal    *int              `json:"latestLocalTurnOrdinal,omitempty"`
	HistoryGapCursor          string            `json:"historyGapCursor,omitempty"`
	TurnItemsOmitLocalVisible bool              `json:"turnItemsOmitLocalVisible,omitempty"`
	SnapshotHash              string            `json:"snapshotHash,omitempty"`
	IDTable                   bool              `json:"idTable,omitempty"`
	Sequence                  int               `json:"sequence,omitempty"`
	Event                     json.RawMessage   `json:"event,omitempty"`
	Target                    string            `json:"target,omitempty"`
	ID                        string            `json:"id,omitempty"`
	MirrorItemID              string            `json:"mirrorItemId,omitempty"`
	Offset                    int               `json:"offset,omitempty"`
	Chunk                     string            `json:"chunk,omitempty"`
	OccurredAt                string            `json:"occurredAt,omitempty"`
	UpdatedAt                 string            `json:"updatedAt,omitempty"`
	MirrorUpdatedAt           string            `json:"mirrorUpdatedAt,omitempty"`
	Done                      *bool             `json:"done,omitempty"`
}

// ThreadTurnRepositoryDiff mirrors checkpointDiff.ts ThreadTurnRepositoryDiff.
type ThreadTurnRepositoryDiff struct {
	Name           string `json:"name"`
	RepositoryPath string `json:"repositoryPath"`
	RelativePath   string `json:"relativePath"`
	Diff           string `json:"diff"`
}

// TurnDiffResult mirrors OrchestrationGetTurnDiffResult (ThreadTurnDiff).
type TurnDiffResult struct {
	ThreadID      string                     `json:"threadId"`
	FromTurnCount int                        `json:"fromTurnCount"`
	ToTurnCount   int                        `json:"toTurnCount"`
	Diff          string                     `json:"diff"`
	Repositories  []ThreadTurnRepositoryDiff `json:"repositories,omitempty"`
}

// FullThreadDiffResult mirrors OrchestrationGetFullThreadDiffResult (same
// shape as ThreadTurnDiff with fromTurnCount = 0 on the wire).
type FullThreadDiffResult struct {
	ThreadID      string                     `json:"threadId"`
	FromTurnCount int                        `json:"fromTurnCount"`
	ToTurnCount   int                        `json:"toTurnCount"`
	Diff          string                     `json:"diff"`
	Repositories  []ThreadTurnRepositoryDiff `json:"repositories,omitempty"`
}
