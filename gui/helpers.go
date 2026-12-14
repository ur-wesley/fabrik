package main

import (
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/quickreach"
	"github.com/ur-wesley/fabrik/gui/internal/clicheck"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
	"github.com/ur-wesley/fabrik/gui/internal/codegraph"
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/ur-wesley/fabrik/gui/internal/gitdiff"
	"github.com/ur-wesley/fabrik/gui/internal/issues"
	"github.com/ur-wesley/fabrik/gui/internal/launcher"
	"github.com/ur-wesley/fabrik/gui/internal/memory"
	"github.com/ur-wesley/fabrik/gui/internal/providerauth"
	"github.com/ur-wesley/fabrik/gui/internal/terminal"
	"github.com/ur-wesley/fabrik/gui/internal/workspace"
)

// Event name constants shared across backend emitters and tests.
const (
	CanvasEventChatPatch            = "canvas-chat-patch"
	CanvasEventChatDone             = "canvas-chat-done"
	CanvasEventChatError            = "canvas-chat-error"
	CanvasEventChatBoardChanged     = "canvas-board-changed"
	CanvasEventChatArtifactsChanged = "canvas-chat-artifacts-changed"
	CanvasEventChatSessionCreated   = "canvas-chat-session-created"
	CanvasEventChatHistoryChanged   = "canvas-chat-history-changed"
	CanvasEventChatQueue            = "canvas-chat-queue"
	CanvasEventDropUpdated          = "canvas-drop-updated"
	CanvasEventQueueUpdated         = "canvas-queue-updated"
	CanvasEventQueueStream          = "canvas-queue-stream"
	// Wave 4 control-plane events mirror cli/canvasapi so Wails emitters and
	// the remote scoper share one name source.
	CanvasEventBoardChanged          = canvasapi.CanvasEventBoardChanged
	CanvasEventChatContinuation      = canvasapi.CanvasEventChatContinuation
	CanvasEventChatPromptForwarded   = canvasapi.CanvasEventChatPromptForwarded
	CanvasEventChatSessionMoved      = canvasapi.CanvasEventChatSessionMoved
	CanvasEventChatCompacted         = canvasapi.CanvasEventChatCompacted
	CanvasEventDelegateUpdated       = canvasapi.CanvasEventDelegateUpdated
	CanvasEventWorkspaceProjectAdded = canvasapi.CanvasEventWorkspaceProjectAdded
	CanvasEventImproveUpdated        = "canvas-improve-updated"
	CanvasEventOutcomeReady          = "canvas-outcome-ready"
	CanvasEventWorkflowUpdated       = "canvas-workflow-updated"
	CanvasEventWorkflowStep          = "canvas-workflow-step-stream"
	CanvasEventWorkflowSandbox       = "canvas-workflow-sandbox-exec"
	CanvasEventFlowNotify            = "flow-notify"
	WikiEventBuildProgress           = "wiki-build-progress"
	HomeEventChanged                 = "home-changed"
	EventNameNotificationClicked     = desktop.EventNotificationClicked
	EventNameWindowFocusChanged      = "desktop:window-focus-changed"
	TerminalEventOutput              = terminal.EventOutput
	TerminalEventState               = terminal.EventState
)

// Type aliases keep generated gui/models.ts stable for frontend imports.
type (
	ServiceError          = clirunner.ServiceError
	CLIStatus             = clicheck.CLIStatus
	RecentRepo            = workspace.RecentRepo
	DirectoryEntry        = workspace.DirectoryEntry
	DirectorySuggestions  = workspace.DirectorySuggestions
	QuickPlace            = workspace.QuickPlace
	DirectoryBrowseResult = workspace.DirectoryBrowseResult
	OpenCodeProject       = workspace.OpenCodeProject
	LiveStatus            = workspace.LiveStatus
	ProjectLanguageStat   = workspace.ProjectLanguageStat
	ProjectDirStat        = workspace.ProjectDirStat
	ProjectFileItem       = workspace.ProjectFileItem
	ProjectArtifactItem   = workspace.ProjectArtifactItem
	ProjectCommitInfo     = workspace.ProjectCommitInfo
	ProjectGitInfo        = workspace.ProjectGitInfo
	ProjectConfigSummary  = workspace.ProjectConfigSummary
	SiblingProjectEntry   = workspace.SiblingProjectEntry
	ProjectOverview       = workspace.ProjectOverview
	RepoTaskItem          = workspace.RepoTaskItem
	RepoTaskDiscovery     = workspace.RepoTaskDiscovery
	RepoDirEntry          = workspace.RepoDirEntry
	RepoDirListing        = workspace.RepoDirListing
	Issue                 = issues.Issue
	DepNode               = issues.DepNode
	Comment               = issues.Comment
	IssueDetail           = issues.IssueDetail
	Observation           = memory.Observation
	MemSession            = memory.MemSession
	MemContextStats       = memory.MemContextStats
	MemKindCount          = memory.MemKindCount
	MemListPage           = memory.MemListPage
	MemContext            = memory.MemContext
	MemTimeline           = memory.MemTimeline
	MemStats              = memory.MemStats
	MemCheck              = memory.MemCheck
	MemDiagnostics        = memory.MemDiagnostics
	CompactNode           = codegraph.CompactNode
	EdgeTuple             = codegraph.EdgeTuple
	TrimBudget            = codegraph.TrimBudget
	GraphFullNode         = codegraph.GraphFullNode
	SmartProcess          = codegraph.SmartProcess
	SmartCommunity        = codegraph.SmartCommunity
	SmartNode             = codegraph.SmartNode
	SmartGroup            = codegraph.SmartGroup
	SmartExtra            = codegraph.SmartExtra
	SmartResult           = codegraph.SmartResult
	C360Community         = codegraph.C360Community
	C360Process           = codegraph.C360Process
	C360Route             = codegraph.C360Route
	C360Extra             = codegraph.C360Extra
	C360Result            = codegraph.C360Result
	ImpactNode            = codegraph.ImpactNode
	ImpactDepth           = codegraph.ImpactDepth
	ImpactExtra           = codegraph.ImpactExtra
	ImpactResult          = codegraph.ImpactResult
	TraceHop              = codegraph.TraceHop
	TraceStep             = codegraph.TraceStep
	TraceNearest          = codegraph.TraceNearest
	TraceExtra            = codegraph.TraceExtra
	TraceResult           = codegraph.TraceResult
	DetectProcess         = codegraph.DetectProcess
	DetectCommunity       = codegraph.DetectCommunity
	DetectExtra           = codegraph.DetectExtra
	DetectChangesResult   = codegraph.DetectChangesResult
	RenameOccurrence      = codegraph.RenameOccurrence
	RenameExtra           = codegraph.RenameExtra
	RenameResult          = codegraph.RenameResult
	RouteRow              = codegraph.RouteRow
	RouteExtra            = codegraph.RouteExtra
	RouteMapResult        = codegraph.RouteMapResult
	CypherExtra           = codegraph.CypherExtra
	CypherResult          = codegraph.CypherResult
	GodEntry              = codegraph.GodEntry
	GodsExtra             = codegraph.GodsExtra
	GodsResult            = codegraph.GodsResult
	SnapshotNode          = codegraph.SnapshotNode
	SnapshotEdge          = codegraph.SnapshotEdge
	SnapshotCommunity     = codegraph.SnapshotCommunity
	SnapshotProcess       = codegraph.SnapshotProcess
	SnapshotStats         = codegraph.SnapshotStats
	SnapshotResult        = codegraph.SnapshotResult
	GraphStatus           = codegraph.GraphStatus
	LangStats             = codegraph.LangStats
	BuildResult           = codegraph.BuildResult
	RepairResult          = codegraph.RepairResult
	BuildCheckResult      = codegraph.BuildCheckResult

	GitDiffFileStat         = gitdiff.FileStat
	GitDiffSnapshot         = gitdiff.Snapshot
	GitFilePair             = gitdiff.FilePair
	ProviderAuthSessionInfo = providerauth.SessionInfo
	TerminalShellProfile    = terminal.ShellProfile
	TerminalCreateRequest   = terminal.CreateRequest
	TerminalSessionInfo     = terminal.SessionInfo
	TerminalBufferSnapshot  = terminal.BufferSnapshot
	TerminalOutputEvent     = terminal.OutputEvent
	TerminalStateEvent      = terminal.StateEvent
	EditorInfo              = desktop.EditorInfo
	FilePreview             = desktop.FilePreview
	RepoFileContent         = desktop.RepoFileContent
	RepoBinaryContent       = desktop.RepoBinaryContent

	CanvasProject                  = canvasapi.Project
	CanvasBoard                    = canvasapi.Board
	CanvasBranch                   = canvasapi.Branch
	CanvasThought                  = canvasapi.Thought
	CanvasThoughtInput             = canvasapi.ThoughtInput
	CanvasPosition                 = canvasapi.Position
	CanvasEdge                     = canvasapi.Edge
	CanvasDecision                 = canvasapi.DecisionRecord
	CanvasDecisionInput            = canvasapi.DecisionInput
	CanvasACPSession               = canvasapi.ACPSession
	CanvasChatArtifact             = canvasapi.ChatArtifact
	CanvasChatHTMLRender           = canvasapi.ChatHTMLRender
	CanvasChatQueueItem            = canvasapi.ChatQueueItem
	CanvasChatMessage              = canvasapi.ChatMessage
	CanvasModel                    = canvasapi.ModelInfo
	CanvasPatchEvent               = canvasapi.PatchEvent
	CanvasACPDiscovery             = canvasapi.ACPDiscovery
	CanvasChatSend                 = canvasapi.ChatSendOut
	CanvasPromoteSpec              = canvasapi.PromoteSpec
	CanvasPromoteResult            = canvasapi.PromoteResult
	CanvasMaterializeResult        = canvasapi.MaterializeResult
	CanvasThinkSplitOut            = canvasapi.ThinkSplitOut
	CanvasThinkSplitPart           = canvasapi.ThinkSplitPart
	CanvasThinkClusterOut          = canvasapi.ThinkClusterOut
	CanvasThinkClusterGroup        = canvasapi.ThinkClusterGroup
	CanvasDecideClassifyOut        = canvasapi.DecideClassifyOut
	CanvasDecideCommitOut          = canvasapi.DecideCommitOut
	CanvasConfigPublic             = canvasapi.CanvasConfigPublic
	CanvasSaveConfigRequest        = canvasapi.SaveCanvasConfigRequest
	CanvasCompressionStatus        = canvasapi.CompressionStatus
	RTKStatus                      = canvasapi.RTKStatus
	RTKGainSummary                 = canvasapi.RTKGainSummary
	CanvasDecisionModelTest        = canvasapi.DecisionModelTestResult
	CanvasDecideScoreSuggest       = canvasapi.DecideScoreSuggestions
	CanvasDecideClassification     = canvasapi.DecideClassification
	CanvasHandoffCompileOut        = canvasapi.HandoffCompileOut
	CanvasHandoffExecuteResult     = canvasapi.HandoffExecuteResult
	CanvasHandoffSyncStatus        = canvasapi.HandoffSyncStatus
	CanvasArchiveThoughtInput      = canvasapi.ArchiveThoughtInput
	CanvasArchiveThoughtResult     = canvasapi.ArchiveThoughtResult
	CanvasModelUsageStat           = canvasapi.ModelUsageStat
	CanvasProviderUsage            = canvasapi.ProviderUsage
	CanvasProviderUsageReport      = canvasapi.ProviderUsageReport
	CanvasProviderVersion          = canvasapi.ProviderVersionInfo
	CanvasProviderActionResult     = canvasapi.ProviderActionResult
	CanvasProviderAuthStatus       = canvasapi.ProviderAuthStatus
	CanvasProviderAuthActionResult = canvasapi.ProviderAuthActionResult
	CanvasAutoLinkResult           = canvasapi.AutoLinkResult
	CanvasProjectFile              = canvasapi.ProjectFile
	CanvasDropItem                 = canvasapi.DropItem
	CanvasDropItemInput            = canvasapi.DropItemInput
	CanvasOutcome                  = canvasapi.Outcome
	CanvasOutcomeInput             = canvasapi.OutcomeInput
	CanvasQueueJob                 = canvasapi.QueueJob
	CanvasQueueJobInput            = canvasapi.QueueJobInput
	// Wave 4 chat control-plane shapes mirror cli/canvasapi so remote access
	// and Wails TS bindings stay crisp.
	CanvasDelegatedTask           = canvasapi.DelegatedTask
	CanvasForwardedPrompt         = canvasapi.ForwardedPrompt
	CanvasThreadWorktreeInfo      = canvasapi.ThreadWorktreeInfo
	CanvasThreadWorktreeStatus    = canvasapi.ThreadWorktreeStatus
	CanvasShipCapabilities        = canvasapi.ShipCapabilities
	CanvasShipCommitResult        = canvasapi.ShipCommitResult
	CanvasShipPushResult          = canvasapi.ShipPushResult
	CanvasShipPRResult            = canvasapi.ShipPRResult
	CanvasShipMergeResult         = canvasapi.ShipMergeResult
	CanvasStartDelegatedTaskInput = canvasapi.StartDelegatedTaskInput
	CanvasQueueUpdate             = canvasapi.QueueJobUpdate
	CanvasImproveItem             = canvasapi.ImproveItem
	CanvasImproveInput            = canvasapi.ImproveItemInput
	CanvasTriageSuggestion        = canvasapi.SchedulerTriageSuggestion
	CanvasSchedulerEvent          = canvasapi.SchedulerQueueEvent
	CanvasQueueJobPreview         = canvasapi.QueueJobPreview
	CanvasBoardQueueState         = canvasapi.BoardQueueState
	CanvasFeatureRootOption       = canvasapi.FeatureRootOption
	CanvasFeatureGanttNode        = canvasapi.FeatureGanttNode
	CanvasFeatureGanttBar         = canvasapi.FeatureGanttBar
	CanvasFeatureGanttMile        = canvasapi.FeatureGanttMilestone
	CanvasFeatureGanttDep         = canvasapi.FeatureGanttDep
	CanvasFeatureGanttRun         = canvasapi.FeatureGanttRunSummary
	CanvasFeatureGanttSnap        = canvasapi.FeatureGanttSnapshot
	CreateWorkspaceProjectResult  = canvasapi.CreateWorkspaceProjectResult
	MoveChatSessionResult         = canvasapi.MoveChatSessionResult

	QuickReachGroup           = quickreach.Group
	QuickReachItem            = quickreach.Item
	QuickReachStack           = quickreach.Stack
	QuickReachStackAction     = quickreach.StackAction
	QuickReachVariable        = quickreach.Variable
	QuickReachTool            = quickreach.Tool
	QuickReachRun             = quickreach.RunRecord
	QuickReachLog             = quickreach.LogRecord
	QuickReachPrefs           = quickreach.Prefs
	QuickReachReorderItemMove = quickreach.ReorderItemMove

	LauncherProbeResult    = launcher.ProbeResult
	LauncherDiscoverReq    = launcher.DiscoverRequest
	LauncherDiscoverResult = launcher.DiscoverResult
	LauncherLaunchResult   = launcher.LaunchResult
	LauncherRunningProcess = launcher.RunningProcess
	LauncherLogEvent       = launcher.LogEvent
	LauncherActionState    = launcher.ActionStateEvent
)

// QuickReachBootstrap combines SQLite state with currently running launcher PIDs.
type QuickReachBootstrap struct {
	Groups    []QuickReachGroup        `json:"groups"`
	Items     []QuickReachItem         `json:"items"`
	Stacks    []QuickReachStack        `json:"stacks"`
	Actions   []QuickReachStackAction  `json:"actions"`
	Variables []QuickReachVariable     `json:"variables"`
	Tools     []QuickReachTool         `json:"tools"`
	Runs      []QuickReachRun          `json:"runs"`
	Running   []LauncherRunningProcess `json:"running"`
	Prefs     QuickReachPrefs          `json:"prefs"`
}

// QuickReachLaunchItemInput configures launching or opening a Quick Reach shortcut.
type QuickReachLaunchItemInput struct {
	ItemID         string `json:"item_id"`
	ActionOverride string `json:"action_override"`
	RepoPath       string `json:"repo_path"`
	EditorPreset   string `json:"editor_preset"`
	CustomEditor   string `json:"custom_editor"`
}

// QuickReachCopyToDirInput configures copying one or more paths into a Quick Reach directory shortcut.
type QuickReachCopyToDirInput struct {
	ItemID   string   `json:"item_id"`
	RepoPath string   `json:"repo_path"`
	Conflict string   `json:"conflict"`
	Sources  []string `json:"sources"`
}

func nonNilSlice[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}

func derefResult[T any](val T, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	return &val, nil
}

func sliceResult[T any](val []T, err error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	return nonNilSlice(val), nil
}
