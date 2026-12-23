import type { PatchEvent as GeneratedPatchEvent } from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/canvasacp/models';

export type {
  ActiveChatTurn as CanvasActiveChatTurn,
  ChatMCPStatus as CanvasChatMCPStatus,
  ChatSessionToolsState as CanvasChatSessionToolsState,
  ChatSkillStatus as CanvasChatSkillStatus,
  ModelUsageStat as CanvasModelUsageStat,
  PromoteResult as CanvasPromoteResult,
  ProviderUsage as CanvasProviderUsage,
  QuotaProvider as CanvasQuotaProvider,
  QuotaWindow as CanvasQuotaWindow,
  ThinkBranchDiff as CanvasThinkBranchDiff,
  ThinkClusterGroup as CanvasThinkClusterGroup,
  ThinkMergeResult as CanvasThinkMergeResult,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';

export type { ActiveChatSession as CanvasActiveChatSession } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';

/**
 * Chat patch event as streamed by the backend. The generated binding predates the `ts` field
 * (Go `PatchEvent.TS`, unix milliseconds), so it is extended here until bindings are regenerated.
 */
export type CanvasPatchEvent = GeneratedPatchEvent & {
  readonly ts?: number;
};

export type {
  FeatureGanttBar,
  FeatureGanttDep,
  FeatureGanttMilestone,
  FeatureGanttNode,
  FeatureGanttRunSummary,
  FeatureGanttSnapshot,
  FeatureRootOption,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/scheduler/models';

export type {
  CanvasConfigPublic,
  CanvasDecideCommitOut,
  CanvasDecisionModelTest,
  CanvasDecideScoreSuggest as CanvasDecideScoreSuggestions,
  CanvasSaveConfigRequest,
  CanvasACPDiscovery,
  CanvasACPSession,
  CanvasArchiveThoughtInput,
  CanvasArchiveThoughtResult,
  CanvasBoard,
  CanvasBranch,
  CanvasChatArtifact,
  CanvasChatHTMLRender,
  CanvasChatMessage,
  CanvasChatSend,
  CanvasDecision,
  CanvasDecisionInput,
  CanvasEdge,
  CanvasMaterializeResult,
  CanvasModel,
  CanvasPosition,
  CanvasProject,
  CanvasProviderActionResult,
  CanvasProviderAuthActionResult,
  CanvasProviderAuthStatus,
  CanvasProviderUsageReport,
  CanvasProviderVersion,
  CanvasThinkClusterOut,
  CanvasThinkSplitOut,
  CanvasThinkSplitPart,
  CanvasThought,
  DelegateTranscriptResult as CanvasDelegateTranscriptResult,
  ProviderAuthSessionInfo,
  T3EngineStatusInfo,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';

export type {
  AgentMcpServer,
  InstallResult as CanvasT3InstallResult,
  MCPConfigStatus,
  MCPWiringStatus as CanvasT3MCPWiringStatus,
  McpGatewayServer,
  McpStartupFailure,
  T3MCPReport,
  T3ServerSettings,
  T3ServerSettingsPatch,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/t3engine/models';

export type {
  ACPConfig as CanvasACPConfig,
  ACPProviderConfig as CanvasACPProviderConfig,
  QuotaSnapshot as CanvasQuotaSnapshot,
  UsageDailyPoint as CanvasUsageDailyPoint,
  UsageInsights as CanvasUsageInsights,
  UsageModelStat as CanvasUsageModelStat,
  UsageSourceStat as CanvasUsageSourceStat,
  UsageTotals as CanvasUsageTotals,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/canvasstore/models';

export type {
  DelegatedTask as CanvasDelegatedTask,
  ForwardedPrompt as CanvasForwardedPrompt,
  SessionDiffStat as CanvasSessionDiffStat,
  ShipCapabilities as CanvasShipCapabilities,
  ShipCommitResult as CanvasShipCommitResult,
  ShipMergeResult as CanvasShipMergeResult,
  ShipPRResult as CanvasShipPRResult,
  ShipPushResult as CanvasShipPushResult,
  SpawnBuildChatInput as CanvasSpawnBuildChatInput,
  SpawnBuildChatResult as CanvasSpawnBuildChatResult,
  StartDelegatedTaskInput as CanvasStartDelegatedTaskInput,
  ThreadWorktreeInfo as CanvasThreadWorktreeInfo,
  ThreadWorktreeStatus as CanvasThreadWorktreeStatus,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';

export type { ProviderCapabilities as CanvasProviderCapabilities } from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/canvasacp/models';

export type {
  ArtifactEvent as CanvasArtifactEvent,
  HTMLRenderRef as CanvasHTMLRenderRef,
  PermissionRequest as CanvasPermissionRequest,
  QuestionField as CanvasQuestionField,
  QuestionOption as CanvasQuestionOption,
  QuestionRequest as CanvasQuestionRequest,
  QuestionWhen as CanvasQuestionWhen,
  ToolEditEvent as CanvasToolEditEvent,
  ToolExecEvent as CanvasToolExecEvent,
  ToolLocation as CanvasToolLocation,
  TodoItem as CanvasTodoItem,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/canvasacp/models';

export type {
  FieldRecommendation as CanvasFieldRecommendation,
  QuestionRecommendation as CanvasQuestionRecommendation,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/canvasdecide/models';

export { PatchOp as CanvasPatchOp } from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/canvasacp/models';
