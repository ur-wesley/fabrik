import { canvasBoardApi } from './canvas-board';
import { canvasChatApi } from './canvas-chat';
import { canvasChatControlPlaneApi } from './canvas-chat-control-plane';
import { canvasThinkDecideApi } from './canvas-think-decide';
import { graphApi } from './graph';
import { guiStateApi } from './gui-state';
import { homeApi } from './home';
import { ideasApi } from './ideas';
import { issuesMemoryApi } from './issues-memory';
import { issuePhase3Api, quickActionsApi } from './issue-phase3-api';
import { phase4Api } from './phase4-api';
import {
  notificationsApi,
  type DesktopNotificationPayload,
  type DesktopOSNotificationStatus,
} from './notifications';
import { projectConfigApi, syncApi } from './project-sync';
import { quickReachApi } from './quick-reach';
import { schedulerApi, type SubtreeBuildInput, type SubtreeBuildResult } from './scheduler';
import { teamApi } from './team-api';
import { terminalFlowsApi } from './terminal-flows';
import { workspaceApi } from './workspace';

export {
  WAILS_RUNTIME_CONFIG_READY_EVENT,
  callBackend,
  hasNativeWindow,
  isMockData,
  isWailsRuntime,
  onMockChange,
  onWailsRuntimeReady,
} from './runtime';

export type {
  DesktopNotificationPayload,
  DesktopOSNotificationStatus,
  SubtreeBuildInput,
  SubtreeBuildResult,
};
export type { GraphBudgetOptions } from './graph';
export type {
  AssigneeSelection,
  Comment,
  DeliveryMode,
  DeliveryOption,
  IssueTriggerPreview,
  QuickAction,
  QuickActionForm,
  QuickActionInput,
  RunContextReceipt,
  RunTotals,
  TriggerPreviewTarget,
} from './issue-phase3-api';
export {
  deliveryOptionsForTarget,
  EMPTY_ASSIGNEE,
  extractMentionTargets,
  formatRunTokens,
  formatSpend,
  isActiveRunStatus,
  ISSUE_COMMENT_ADDED_EVENT,
  ISSUE_UPDATED_EVENT,
  mentionMarkdown,
  parseDeliveryMode,
  QUEUE_UPDATED_EVENT,
  summarizeRuns,
} from './issue-phase3-api';
export type { ListMemoryOptions, SearchMemoryOptions } from './issues-memory';
export type { StartChatWithOptionsInput } from './canvas-chat';
export type { SchedulerRollupInput } from './scheduler';
export type {
  AgentWorkload,
  TeamAgent,
  TeamAgentInput,
  TeamSkill,
  TeamSkillBinding,
  TeamSkillFile,
  TeamSkillInput,
  TeamSquad,
  TeamSquadActivity,
  TeamSquadBriefPreview,
  TeamSquadInput,
  TeamSquadMember,
} from './team-api';
export type {
  ColumnHandoffRule,
  FailureClass,
  HandoffHandlerType,
  IssueWakeup,
  IssueWakeupRun,
  NextAlert,
  SnoozePreset,
  UsageAndErrorAnalytics,
  UsageAttribution,
  WakeupCreateInput,
  WakeupKind,
  WakeupRunGroup,
} from './phase4-api';
export {
  collapseSilentCheckins,
  FAILURE_CLASSES,
  failureClassVariant,
  getHandoffForStatus,
  HANDLER_TYPES,
  handoffLabel,
  isWakeupActive,
  isWakeupEnded,
  normalizeAttribution,
  parseWakeupConfig,
  buildWakeupConfig,
  removeHandoffRule,
  SNOOZE_PRESETS,
  snoozeUntilForPreset,
  upsertHandoffRule,
  WAKEUP_EVENT_FIRED,
  WAKEUP_KINDS,
  wakeupTargetLabel,
} from './phase4-api';
export type {
  GlobalSyncResult,
  GlobalSyncStatusView,
  ProjectConfig,
  RepoExportResult,
  RepoImportResult,
  RepoSyncResult,
  RepoSyncStatus,
} from './project-sync';
export type {
  CanvasNotification,
  CanvasNotificationInput,
  CanvasNotificationScope,
} from './notifications';
export {
  GUI_EVENT_SETTINGS_CHANGED,
  createDefaultUserSettings,
  type GuiBootstrapPayload,
  type LegacyImportPayload,
  type UserSettings,
} from './gui-state';

export const api = {
  ...workspaceApi,
  ...issuesMemoryApi,
  ...issuePhase3Api,
  ...quickActionsApi,
  ...graphApi,
  ...canvasBoardApi,
  ...canvasThinkDecideApi,
  ...canvasChatApi,
  ...canvasChatControlPlaneApi,
  ...schedulerApi,
  ...terminalFlowsApi,
  ...quickReachApi,
  ...ideasApi,
  ...homeApi,
  ...notificationsApi,
  ...guiStateApi,
  ...projectConfigApi,
  ...syncApi,
  ...teamApi,
  ...phase4Api,
};
