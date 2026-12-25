/**
 * Single-source storage keys + Loop Factory defaults.
 *
 * All persistence goes through `src/core/storage.ts` -> `src/core/gui-persistence.ts`
 * (backed by AppData/io.w4y.fabrik/settings.toml and canvas.db gui_state).
 */

import type { Screen } from '../types/workspace';

export const STORAGE_WORKSPACE_KEY = 'fabrik.workspace.v1' as const;

export const STORAGE_ACTIVE_SCREEN_KEY = 'fabrik.screen.v1' as const;

export const STORAGE_DROP_OPEN_KEY = 'fabrik.drop.open.v1' as const;

export const STORAGE_SPLIT_WIDTHS_KEY = 'fabrik.split.widths.v1' as const;

export const STORAGE_VIEW_FILTERS_KEY = 'fabrik.viewfilters.v1' as const;

export const STORAGE_BOARD_VIEW_MODE_KEY = 'fabrik.board.viewMode.v1' as const;

export const STORAGE_CANVAS_RAIL_WIDTH_KEY = 'canvas-rail-width' as const;

export const STORAGE_ACP_CANCELLED_KEY = 'canvas_acp_cancelled_ids' as const;

export const STORAGE_CANVAS_MODEL_PREFIX = 'fabrik.canvas.model' as const;

export const STORAGE_MODEL_FAVORITES_KEY = 'fabrik.canvas.modelFavorites.v1' as const;

export const STORAGE_MODEL_RECENTS_KEY = 'fabrik.canvas.modelRecents.v1' as const;

export const STORAGE_MODEL_THINKING_MAP_KEY = 'fabrik.canvas.modelThinkingMap.v1' as const;

export const STORAGE_GRAPH_PREFS_KEY = 'fabrik.graph.prefs.v1' as const;

export const STORAGE_GRAPH_COLLAPSED_KEY = 'fabrik.canvas.collapsed.v1' as const;

export const STORAGE_GRAPH_CHAT_TABS_KEY = 'fabrik.graph.chatTabs.v1' as const;

export const STORAGE_CHAT_SIDEBARS_KEY = 'fabrik.chat.sidebars.v1' as const;

export const STORAGE_CHAT_CONTEXT_TAB_KEY = 'fabrik.chat.contextTab.v1' as const;

export const CHAT_SIDEBARS_NARROW_QUERY = '(max-width: 1024px)' as const;

export const STORAGE_NOTIFICATION_PREFS_KEY = 'fabrik.notifications.v1' as const;

export const STORAGE_WORKFLOW_PREFS_KEY = 'fabrik.workflowPrefs' as const;

export const STORAGE_EDITOR_PREFS_KEY = 'fabrik.editor.v1' as const;

export const STORAGE_PATH_DISPLAY_PREFS_KEY = 'fabrik.pathDisplay.v1' as const;

export const STORAGE_COMPOSER_PREFS_KEY = 'fabrik.composer.v1' as const;

export const STORAGE_BUILD_QUEUE_PREFS_KEY = 'fabrik.buildQueue.model.v1' as const;

export const STORAGE_BUILD_ORCHESTRATION_PREFS_KEY = 'fabrik.buildQueue.orchestration.v1' as const;

export const STORAGE_DIFF_PREFS_KEY = 'fabrik.diff.prefs.v1' as const;

export const STORAGE_TERMINAL_PREFS_KEY = 'fabrik.terminal.prefs.v1' as const;

export const STORAGE_TERMINAL_DOCK_KEY = 'fabrik.terminal.dock.v1' as const;

export const STORAGE_TERMINAL_TABS_KEY = 'fabrik.terminal.tabs.v1' as const;

export const STORAGE_OVERVIEW_SUBROUTE_KEY = 'fabrik.overview.subroute.v1' as const;

export const STORAGE_SETTINGS_SECTION_KEY = 'fabrik.settings.section.v1' as const;

export const STORAGE_GIT_AUTO_COMMIT_KEY = 'fabrik.git.autoCommitMessage' as const;

export const STORAGE_APPLIED_PATCHES_PREFIX = 'fabrik.chat.appliedPatches.' as const;

export const STORAGE_WORKBENCH_PREFS_KEY = 'fabrik.workbench.prefs.v1' as const;

export const STORAGE_PALETTE_RECENTS_KEY = 'fabrik.palette.recents.v1' as const;

export const STORAGE_HOTKEY_PREFS_KEY = 'fabrik.hotkeys.v1' as const;

export const STORAGE_ROUTE_LATTICE_KEY = 'fabrik.route.lattice.v1' as const;

export const STORAGE_ROUTE_LATTICE_PREFS_KEY = 'fabrik.route.lattice.prefs.v1' as const;

export const STORAGE_OVERVIEW_LAYOUT_KEY = 'fabrik.overview.layout.v1' as const;

export const STORAGE_OVERVIEW_OUTLINE_OPEN_KEY = 'fabrik.overview.outline.open.v1' as const;

export const STORAGE_OVERVIEW_OUTLINE_WIDTH_KEY = 'fabrik.overview.outline.width.v1' as const;

export const STORAGE_WIKI_MODEL_PREFS_KEY = 'fabrik.wiki.model.v1' as const;

/** Remembered provider + model for AI commit messages in the git workbench. */
export const STORAGE_GIT_COMMIT_MODEL_PREFS_KEY = 'fabrik.git.commitModel.v1' as const;

export const STORAGE_WIKI_LEFT_SIDEBAR_WIDTH_KEY = 'fabrik.wiki.left-sidebar.width.v1' as const;

export const STORAGE_WIKI_RIGHT_SIDEBAR_WIDTH_KEY = 'fabrik.wiki.right-sidebar.width.v1' as const;

export const STORAGE_THEME_PREF_KEY = 'fabrik.theme.v1' as const;

export const STORAGE_APPEARANCE_PREFS_KEY = 'fabrik.appearance.v1' as const;

export const STORAGE_HOME_DISMISSED_CHANGESETS_KEY = 'fabrik.home.dismissedChangeSets.v1' as const;

/** T3 chat surface preferences (gui_state). */
export const STORAGE_T3_CHAT_MODE_KEY = 'fabrik.t3chat.mode.v1' as const;

export const STORAGE_T3_CHAT_LAST_THREAD_PROJECT_KEY =
  'fabrik.t3chat.lastThreadProject.v1' as const;

export const STORAGE_T3_CHAT_HINT_KEY = 'fabrik.t3chat.hintDismissed.v1' as const;

export const STORAGE_T3_CHAT_LAST_THREAD_KEY = 'fabrik.t3chat.lastThread.v1' as const;

export const STORAGE_T3_CHAT_LAST_PROJECT_KEY = 'fabrik.t3chat.lastProject.v1' as const;

export const STORAGE_T3_CHAT_SIDEBAR_KEY = 'fabrik.t3chat.sidebar.v1' as const;

export const DEFAULT_SCREEN: Screen = 'chats';

export const DEFAULT_DROP_OPEN = false as const;

export const DEFAULT_SPLIT_WIDTHS: Readonly<Record<string, number>> = {
  'graph-inspector': 480,
  'chats-context': 300,
  'drop-drawer': 280,
  'issue-detail': 540,
  'create-issue': 520,
  'memory-editor': 460,
  'file-viewer': 680,
  'diff-review': 720,
  'rollup-preview': 560,
  'new-root': 440,
  'flow-palette': 288,
  'flow-inspector': 380,
} as const;

export const SPLIT_MIN_WIDTH = 200 as const;
export const SPLIT_MAX_WIDTH = 720 as const;
export const SPLIT_WIDE_MAX_WIDTH = 1100 as const;

export function splitPaneKey(paneId: string): string {
  return `${STORAGE_SPLIT_WIDTHS_KEY}.${paneId}`;
}

export function canvasModelKey(boardId: string, provider: string): string {
  return `${STORAGE_CANVAS_MODEL_PREFIX}.${boardId}.${provider}`;
}

export function appliedPatchesKey(sessionId: string): string {
  return `${STORAGE_APPLIED_PATCHES_PREFIX}${sessionId}`;
}
