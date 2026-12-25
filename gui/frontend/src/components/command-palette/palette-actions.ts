import type { HotkeyActionId } from '../../lib/hotkey-format';
import { isChatAvailable } from '../../lib/embed';
import { resolveQuickReachIcon } from '../../lib/launcher';
import { setThemePref, type ThemePref } from '../../lib/theme';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import type { WorkbenchTab } from '../../stores/workbench-prefs';
import type { CanvasChatAgentId, ThinkingLevel } from '../../types/canvas';
import type { QuickReachItem, QuickReachStack } from '../../types/quick-reach';
import type { OverviewSubroute, Screen } from '../../types/workspace';
import type {
  CommandPaletteBoard,
  CommandPaletteBranch,
  CommandPaletteModel,
  PaletteSubPage,
} from './palette-types';
import { appendAppearanceActions } from './palette-appearance-actions';
import { appendWorkspaceActions } from './palette-workspace-actions';

export interface ActionEntry {
  readonly id: string;
  readonly label: string;
  readonly keywords: readonly string[];
  readonly icon: string;
  readonly shortcut?: string;
  readonly group: 'context' | 'action';
  readonly run: () => void;
}

export interface BuildPaletteActionsInput {
  readonly activeScreen?: Screen;
  readonly models?: readonly CommandPaletteModel[];
  readonly branches?: readonly CommandPaletteBranch[];
  readonly boards?: readonly CommandPaletteBoard[];
  readonly queuePaused?: boolean;
  readonly soundsEnabled?: boolean;
  readonly rightWorkbenchTabs?: readonly WorkbenchTab[];
  readonly onNewChatThread?: () => void;
  readonly onNewHomeChat?: () => void;
  readonly onToggleChatThreads?: () => void;
  readonly onToggleChatContext?: () => void;
  readonly onSelectModel?: (modelId: string) => void;
  readonly onSelectAgent?: (agent: CanvasChatAgentId) => void;
  readonly onSelectThinking?: (thinking: ThinkingLevel) => void;
  readonly onSelectBranch?: (branchId: string) => void;
  readonly onSelectBoard?: (boardId: string) => void;
  readonly onOpenBoardChat?: () => void;
  readonly onNewCanvasNode?: (kind: 'root' | 'idea' | 'feature' | 'constraint') => void;
  readonly onFitCanvasView?: () => void;
  readonly onToggleCanvasMinimap?: () => void;
  readonly onToggleQueue?: () => void;
  readonly onToggleSounds?: () => void;
  readonly onToggleNotifications?: () => void;
  readonly onMarkAllNotificationsRead?: () => void;
  readonly onReviewDiff?: () => void;
  readonly onToggleTerminal?: () => void;
  readonly onNewTerminalTab?: () => void;
  readonly onSplitTerminal?: () => void;
  readonly onSplitTerminalDown?: () => void;
  readonly onCloseTerminalPane?: () => void;
  readonly onMaximizeTerminal?: () => void;
  readonly onToggleRightSidebar?: () => void;
  readonly onOpenRightTab?: (tab: WorkbenchTab) => void;
  readonly onRevealRepoInExplorer?: () => void;
  readonly onOpenRepoInEditor?: () => void;
  readonly onOpenOverviewSubroute?: (subroute: OverviewSubroute) => void;
  readonly onOpenProjectPicker?: () => void;
  readonly onNewProject?: () => void;
  readonly onMoveChatToProject?: () => void;
  readonly onOpenAbout?: () => void;
  readonly onCheckUpdates?: () => void;
  readonly onReload?: () => void;
  readonly onCreateIssue?: () => void;
  readonly onOpenTeam?: () => void;
  readonly quickReachItems?: readonly QuickReachItem[];
  readonly quickReachStacks?: readonly QuickReachStack[];
  readonly onFocusQuickReach?: () => void;
  readonly onLaunchQuickReachItem?: (item: QuickReachItem) => void;
  readonly onLaunchQuickReachStack?: (stack: QuickReachStack) => void;
  readonly openSubPage: (sub: PaletteSubPage) => void;
  readonly commitPick: (recentKey: string) => void;
}

const THEME_ACTIONS: readonly {
  readonly pref: ThemePref;
  readonly label: string;
  readonly icon: string;
}[] = [
  { pref: 'system', label: 'System', icon: 'i-mdi-monitor' },
  { pref: 'light', label: 'Light', icon: 'i-mdi-white-balance-sunny' },
  { pref: 'dark', label: 'Dark', icon: 'i-mdi-weather-night' },
];

function hotkeyKbd(id: HotkeyActionId): string | undefined {
  const formatted = useHotkeyPrefs().format(id, { emptyAsBlank: true });
  return formatted !== '' ? formatted : undefined;
}

function appendChatActions(out: ActionEntry[], input: BuildPaletteActionsInput): void {
  const screen = input.activeScreen;
  const chatOrGraph = screen === 'chats' || screen === 'graph';
  if (input.onNewChatThread !== undefined) {
    out.push({
      id: 'chat-new-thread',
      label: 'Chat: New Thread',
      keywords: ['chat', 'new', 'thread', 'session', 'conversation'],
      icon: 'i-mdi-message-plus-outline',
      group: screen === 'chats' ? 'context' : 'action',
      run: () => {
        input.onNewChatThread?.();
        input.commitPick('action:chat-new-thread');
      },
    });
  }
  if (input.onNewHomeChat !== undefined) {
    out.push({
      id: 'new-home-chat',
      label: 'New Home chat',
      keywords: ['home', 'chat', 'new', 'general', 'assistant', 'scratch'],
      icon: 'i-mdi-home-outline',
      shortcut: hotkeyKbd('workspace.openHome'),
      group: 'action',
      run: () => {
        input.onNewHomeChat?.();
        input.commitPick('action:new-home-chat');
      },
    });
  }
  if (input.onToggleChatThreads !== undefined && screen === 'chats') {
    out.push({
      id: 'chat-toggle-threads',
      label: 'Chat: Toggle Thread List',
      keywords: ['chat', 'threads', 'sidebar', 'panel', 'list', 'sessions'],
      icon: 'i-mdi-dock-left',
      shortcut: hotkeyKbd('workspace.toggleChatThreads'),
      group: 'context',
      run: () => {
        input.onToggleChatThreads?.();
        input.commitPick('action:chat-toggle-threads');
      },
    });
  }
  if (input.onToggleChatContext !== undefined && screen === 'chats') {
    out.push({
      id: 'chat-toggle-context',
      label: 'Chat: Toggle Context Sidebar',
      keywords: ['chat', 'context', 'sidebar', 'panel', 'files', 'scope'],
      icon: 'i-mdi-dock-right',
      shortcut: hotkeyKbd('workspace.toggleChatContext'),
      group: 'context',
      run: () => {
        input.onToggleChatContext?.();
        input.commitPick('action:chat-toggle-context');
      },
    });
  }
  if (input.onMoveChatToProject !== undefined) {
    out.push({
      id: 'chat-move-to-project',
      label: 'Chat: Move to Project…',
      keywords: ['chat', 'thread', 'move', 'project', 'folder', 'workspace'],
      icon: 'i-mdi-folder-move-outline',
      group: chatOrGraph ? 'context' : 'action',
      run: () => {
        input.onMoveChatToProject?.();
        input.commitPick('action:chat-move-to-project');
      },
    });
  }
  if ((input.models ?? []).length > 0 && input.onSelectModel !== undefined) {
    out.push({
      id: 'chat-switch-model',
      label: 'Chat: Switch Model…',
      keywords: ['model', 'llm', 'claude', 'gpt', 'gemini', 'cursor', 'opencode', 'antigravity'],
      icon: 'i-mdi-creation-outline',
      group: chatOrGraph ? 'context' : 'action',
      run: () => input.openSubPage('models'),
    });
  }
  if (input.onSelectAgent !== undefined) {
    out.push({
      id: 'chat-switch-agent',
      label: 'Chat: Switch Primary Agent…',
      keywords: ['agent', 'canvas', 'discuss', 'architect', 'dispatch'],
      icon: 'i-mdi-robot-outline',
      group: chatOrGraph ? 'context' : 'action',
      run: () => input.openSubPage('agents'),
    });
  }
  if (input.onSelectThinking !== undefined) {
    out.push({
      id: 'chat-switch-thinking',
      label: 'Chat: Switch Thinking Level…',
      keywords: ['thinking', 'reasoning', 'effort', 'high', 'max'],
      icon: 'i-mdi-head-cog-outline',
      group: chatOrGraph ? 'context' : 'action',
      run: () => input.openSubPage('thinking'),
    });
  }
}

function appendCanvasActions(out: ActionEntry[], input: BuildPaletteActionsInput): void {
  const screen = input.activeScreen;
  const graphGroup = screen === 'graph' ? 'context' : 'action';
  if (input.onOpenBoardChat !== undefined && isChatAvailable()) {
    out.push({
      id: 'canvas-board-chat',
      label: 'Canvas: Open Board Chat',
      keywords: ['canvas', 'chat', 'board', 'sidepanel'],
      icon: 'i-mdi-forum-outline',
      group: graphGroup,
      run: () => {
        input.onOpenBoardChat?.();
        input.commitPick('action:canvas-board-chat');
      },
    });
  }
  if ((input.branches ?? []).length > 0 && input.onSelectBranch !== undefined) {
    out.push({
      id: 'canvas-switch-branch',
      label: 'Canvas: Switch Branch…',
      keywords: ['canvas', 'branch', 'switch'],
      icon: 'i-mdi-source-branch',
      group: graphGroup,
      run: () => input.openSubPage('branches'),
    });
  }
  if ((input.boards ?? []).length > 1 && input.onSelectBoard !== undefined) {
    out.push({
      id: 'canvas-switch-board',
      label: 'Canvas: Switch Board…',
      keywords: ['canvas', 'board', 'switch'],
      icon: 'i-mdi-view-dashboard-outline',
      group: graphGroup,
      run: () => input.openSubPage('boards'),
    });
  }
  if (input.onNewCanvasNode !== undefined) {
    out.push({
      id: 'canvas-new-root',
      label: 'Canvas: New Root Node',
      keywords: ['canvas', 'new', 'root', 'node'],
      icon: 'i-mdi-plus-circle-outline',
      shortcut: hotkeyKbd('workspace.newRoot'),
      group: graphGroup,
      run: () => {
        input.onNewCanvasNode?.('root');
        input.commitPick('action:canvas-new-root');
      },
    });
    if (screen === 'graph') {
      out.push({
        id: 'canvas-new-constraint',
        label: 'Canvas: New Constraint Node',
        keywords: ['canvas', 'constraint', 'guardrail', 'node'],
        icon: 'i-mdi-shield-lock-outline',
        group: 'context',
        run: () => {
          input.onNewCanvasNode?.('constraint');
          input.commitPick('action:canvas-new-constraint');
        },
      });
    }
  }
  if (input.onFitCanvasView !== undefined && screen === 'graph') {
    out.push({
      id: 'canvas-fit-view',
      label: 'Canvas: Fit Graph to View',
      keywords: ['canvas', 'fit', 'zoom', 'center'],
      icon: 'i-mdi-fit-to-screen-outline',
      group: 'context',
      run: () => {
        input.onFitCanvasView?.();
        input.commitPick('action:canvas-fit-view');
      },
    });
  }
  if (input.onToggleCanvasMinimap !== undefined && screen === 'graph') {
    out.push({
      id: 'canvas-toggle-minimap',
      label: 'Canvas: Toggle Minimap',
      keywords: ['canvas', 'minimap', 'map'],
      icon: 'i-mdi-map-outline',
      group: 'context',
      run: () => {
        input.onToggleCanvasMinimap?.();
        input.commitPick('action:canvas-toggle-minimap');
      },
    });
  }
}

function appendIssueTeamActions(out: ActionEntry[], input: BuildPaletteActionsInput): void {
  if (input.onCreateIssue !== undefined) {
    out.push({
      id: 'issue-create-new',
      label: 'Issue: Create New',
      keywords: ['issue', 'create', 'new', 'ticket', 'task', 'bug', 'feature'],
      icon: 'i-mdi-plus-circle-outline',
      group: 'action',
      run: () => {
        input.onCreateIssue?.();
        input.commitPick('action:issue-create-new');
      },
    });
  }
  if (input.onOpenTeam !== undefined) {
    out.push({
      id: 'team-open',
      label: 'Team: Agents & Squads',
      keywords: ['team', 'agents', 'squads', 'skills', 'teammates', 'quick actions'],
      icon: 'i-mdi-account-group-outline',
      group: 'action',
      run: () => {
        input.onOpenTeam?.();
        input.commitPick('action:team-open');
      },
    });
  }
}

export function buildPaletteActions(input: BuildPaletteActionsInput): readonly ActionEntry[] {
  const out: ActionEntry[] = [];
  if (isChatAvailable()) {
    appendChatActions(out, input);
  }
  appendCanvasActions(out, input);
  appendIssueTeamActions(out, input);

  out.push({
    id: 'queue-toggle',
    label: input.queuePaused === true ? 'Resume Build queue' : 'Pause Build queue',
    keywords: ['queue', 'build', 'pause', 'resume'],
    icon: input.queuePaused === true ? 'i-mdi-play' : 'i-mdi-pause',
    group: input.activeScreen === 'chats' ? 'context' : 'action',
    run: () => {
      input.onToggleQueue?.();
      input.commitPick('action:queue-toggle');
    },
  });
  if (input.onToggleSounds !== undefined) {
    out.push({
      id: 'sounds-toggle',
      label: input.soundsEnabled === false ? 'Unmute calm sounds' : 'Mute calm sounds',
      keywords: ['sound', 'mute', 'unmute', 'notification', 'alert', 'calm'],
      icon: input.soundsEnabled === false ? 'i-mdi-volume-high' : 'i-mdi-volume-off',
      group: 'action',
      run: () => {
        input.onToggleSounds?.();
        input.commitPick('action:sounds-toggle');
      },
    });
  }
  if (input.onToggleNotifications !== undefined) {
    out.push({
      id: 'notifications-toggle',
      label: 'Open Notification Center',
      keywords: ['notification', 'inbox', 'unread', 'bell', 'done', 'alerts'],
      icon: 'i-mdi-bell-outline',
      group: 'action',
      run: () => {
        input.onToggleNotifications?.();
        input.commitPick('action:notifications-toggle');
      },
    });
  }
  if (input.onMarkAllNotificationsRead !== undefined) {
    out.push({
      id: 'notifications-mark-all-read',
      label: 'Mark all notifications read',
      keywords: ['notification', 'read', 'clear', 'unread', 'bell'],
      icon: 'i-mdi-bell-check-outline',
      group: 'action',
      run: () => {
        input.onMarkAllNotificationsRead?.();
        input.commitPick('action:notifications-mark-all-read');
      },
    });
  }
  for (const theme of THEME_ACTIONS) {
    out.push({
      id: `theme-${theme.pref}`,
      label: `Theme: ${theme.label}`,
      keywords: ['theme', 'appearance', 'color', 'colour', 'dark', 'light', 'system', theme.pref],
      icon: theme.icon,
      group: 'action',
      run: () => {
        setThemePref(theme.pref);
        input.commitPick(`action:theme-${theme.pref}`);
      },
    });
  }
  appendAppearanceActions(out, input);
  if (import.meta.env.DEV) {
    // Dev-only: the gallery route exists only in dev builds (see router.tsx).
    out.push({
      id: 'open-ui-gallery',
      label: 'Open UI gallery',
      keywords: ['gallery', 'ui', 'components', 'primitives', 'dev', 'storybook'],
      icon: 'i-mdi-palette-swatch-outline',
      group: 'action',
      run: () => {
        window.location.hash = '/gallery';
        input.commitPick('action:open-ui-gallery');
      },
    });
  }
  appendWorkspaceActions(out, input);
  if (input.onFocusQuickReach !== undefined) {
    out.push({
      id: 'focus-quick-reach',
      label: 'Quick Reach: Focus Panel',
      keywords: ['quick', 'reach', 'launcher', 'sidebar', 'shortcuts', 'stacks'],
      icon: 'i-mdi-lightning-bolt-outline',
      shortcut: hotkeyKbd('workspace.quickReach'),
      group: 'action',
      run: () => {
        input.onFocusQuickReach?.();
        input.commitPick('action:focus-quick-reach');
      },
    });
  }
  for (const item of input.quickReachItems ?? []) {
    out.push({
      id: `quick-reach-item-${item.id}`,
      label: `Quick Reach: ${item.label}`,
      keywords: ['quick', 'reach', item.kind, item.target, item.label],
      icon: resolveQuickReachIcon({ kind: item.kind, target: item.target, customIcon: item.icon }),
      group: 'action',
      run: () => {
        input.onLaunchQuickReachItem?.(item);
        input.commitPick(`action:qr-item:${item.id}`);
      },
    });
  }
  for (const stack of input.quickReachStacks ?? []) {
    out.push({
      id: `quick-reach-stack-${stack.id}`,
      label: `Start Stack: ${stack.name}`,
      keywords: ['stack', 'workspace', 'launcher', 'quick', 'reach', stack.name],
      icon: stack.icon || 'i-mdi-layers-outline',
      group: 'action',
      run: () => {
        input.onLaunchQuickReachStack?.(stack);
        input.commitPick(`action:qr-stack:${stack.id}`);
      },
    });
  }
  if (input.onOpenAbout !== undefined) {
    out.push({
      id: 'open-about',
      label: 'About Fabrik (Version & Usages)',
      keywords: [
        'about',
        'version',
        'credits',
        'licenses',
        'acknowledgments',
        'caveman',
        'trim2',
        'open source',
      ],
      icon: 'i-mdi-information-outline',
      group: 'action',
      run: () => {
        input.onOpenAbout?.();
        input.commitPick('action:open-about');
      },
    });
  }
  if (input.onReload !== undefined) {
    out.push({
      id: 'reload-app',
      label: 'Reload App',
      keywords: ['reload', 'refresh', 'restart'],
      icon: 'i-mdi-refresh',
      shortcut: 'Mod+R',
      group: 'action',
      run: () => {
        input.onReload?.();
        input.commitPick('action:reload-app');
      },
    });
  }
  return out;
}
