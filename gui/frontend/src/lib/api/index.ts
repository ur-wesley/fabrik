import { canvasBoardApi } from './canvas-board';
import { canvasChatApi } from './canvas-chat';
import { canvasThinkDecideApi } from './canvas-think-decide';
import { graphApi } from './graph';
import { guiStateApi } from './gui-state';
import { homeApi } from './home';
import { issuesMemoryApi } from './issues-memory';
import {
  notificationsApi,
  type DesktopNotificationPayload,
  type DesktopOSNotificationStatus,
} from './notifications';
import { projectConfigApi, syncApi } from './project-sync';
import { quickReachApi } from './quick-reach';
import { schedulerApi, type SubtreeBuildInput, type SubtreeBuildResult } from './scheduler';
import { terminalFlowsApi } from './terminal-flows';
import { workspaceApi } from './workspace';

export {
  WAILS_RUNTIME_CONFIG_READY_EVENT,
  callBackend,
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
export type { ListMemoryOptions, SearchMemoryOptions } from './issues-memory';
export type { StartChatWithOptionsInput } from './canvas-chat';
export type { SchedulerRollupInput } from './scheduler';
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
  ...graphApi,
  ...canvasBoardApi,
  ...canvasThinkDecideApi,
  ...canvasChatApi,
  ...schedulerApi,
  ...terminalFlowsApi,
  ...quickReachApi,
  ...homeApi,
  ...notificationsApi,
  ...guiStateApi,
  ...projectConfigApi,
  ...syncApi,
};
