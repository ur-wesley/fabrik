import type { WorkbenchTab } from '../../stores/workbench-prefs';
import type { CanvasChatAgentId, ThinkingLevel } from '../../types/canvas';
import type { TerminalShellProfile } from '../../types/terminal';
import type { OverviewSubroute, Screen } from '../../types/workspace';

export type PaletteMode =
  | 'all'
  | 'actions'
  | 'projects'
  | 'threads'
  | 'issues'
  | 'files'
  | 'memory';

export type PaletteSubPage = 'root' | 'models' | 'agents' | 'thinking' | 'branches' | 'boards';

export interface CommandPaletteNode {
  readonly id: string;
  readonly title: string;
  readonly kind: string;
}

export interface CommandPaletteIssue {
  readonly id: string;
  readonly title: string;
  readonly status: string;
}

export interface CommandPaletteThread {
  readonly id: string;
  readonly boardId: string;
  readonly title: string;
  readonly provider: string;
  readonly model: string;
  readonly agent?: string;
  readonly thoughtTitle?: string;
  readonly lastMessageAt?: string;
  readonly working?: boolean;
}

export interface CommandPaletteProject {
  readonly path: string;
  readonly name: string;
  readonly parent: string;
  /** True when the project is already open as a workspace tab. */
  readonly open: boolean;
}

export interface CommandPaletteModel {
  readonly id: string;
  readonly label: string;
}

export interface CommandPaletteBranch {
  readonly id: string;
  readonly name: string;
  readonly status: string;
}

export interface CommandPaletteBoard {
  readonly id: string;
  readonly title: string;
}

export interface ParsedPaletteInput {
  readonly mode: PaletteMode;
  readonly search: string;
  readonly captureBody: string | null;
}

export function quickCaptureBody(query: string): string | null {
  const trimmed = query.trim();
  for (const prefix of ['> drop:', '>drop:']) {
    if (trimmed.toLowerCase().startsWith(prefix)) {
      const body = trimmed.slice(prefix.length).trim();
      return body === '' ? null : body;
    }
  }
  return null;
}

export function parsePaletteInput(
  raw: string,
  explicitMode: PaletteMode = 'all',
): ParsedPaletteInput {
  const capture = quickCaptureBody(raw);
  if (capture !== null) {
    return { mode: 'actions', search: capture, captureBody: capture };
  }
  const trimmed = raw.trimStart();
  if (explicitMode !== 'all') {
    const stripped = trimmed.replace(/^[>~@#/?]\s*/u, '');
    return { mode: explicitMode, search: stripped.trim(), captureBody: null };
  }
  if (trimmed.startsWith('>')) {
    return { mode: 'actions', search: trimmed.slice(1).trim(), captureBody: null };
  }
  if (trimmed.startsWith('~')) {
    return { mode: 'projects', search: trimmed.slice(1).trim(), captureBody: null };
  }
  if (trimmed.startsWith('@')) {
    return { mode: 'threads', search: trimmed.slice(1).trim(), captureBody: null };
  }
  if (trimmed.startsWith('#')) {
    return { mode: 'issues', search: trimmed.slice(1).trim(), captureBody: null };
  }
  if (trimmed.startsWith('/')) {
    return { mode: 'files', search: trimmed.slice(1).trim(), captureBody: null };
  }
  if (trimmed.startsWith('?')) {
    return { mode: 'memory', search: trimmed.slice(1).trim(), captureBody: null };
  }
  return { mode: 'all', search: raw.trim(), captureBody: null };
}

export interface PaletteModeChip {
  readonly id: PaletteMode;
  readonly prefix: string;
  readonly label: string;
}

export const PALETTE_MODE_CHIPS: readonly PaletteModeChip[] = [
  { id: 'all', prefix: '', label: 'All' },
  { id: 'actions', prefix: '>', label: 'Actions' },
  { id: 'projects', prefix: '~', label: 'Projects' },
  { id: 'threads', prefix: '@', label: 'Chats' },
  { id: 'issues', prefix: '#', label: 'Issues' },
  { id: 'files', prefix: '/', label: 'Files' },
  { id: 'memory', prefix: '?', label: 'Memory' },
] as const;

export const PALETTE_AGENT_IDS: readonly CanvasChatAgentId[] = [
  'general',
  'canvas',
  'discuss',
  'architect',
  'dispatch',
  'build',
];

export const PALETTE_THINKING_LEVELS: readonly ThinkingLevel[] = [
  'auto',
  'off',
  'minimal',
  'low',
  'medium',
  'high',
  'xhigh',
  'max',
];

export interface CommandPaletteProps {
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly activeScreen?: Screen;
  readonly boardId?: string | null;
  readonly repoPath?: string | null;
  readonly projects?: readonly CommandPaletteProject[];
  readonly nodes?: readonly CommandPaletteNode[];
  readonly issues?: readonly CommandPaletteIssue[];
  readonly threads?: readonly CommandPaletteThread[];
  readonly models?: readonly CommandPaletteModel[];
  readonly activeModel?: string;
  readonly activeAgent?: CanvasChatAgentId;
  readonly activeThinking?: ThinkingLevel;
  readonly branches?: readonly CommandPaletteBranch[];
  readonly activeBranchId?: string | null;
  readonly boards?: readonly CommandPaletteBoard[];
  readonly activeBoardId?: string | null;
  readonly providers?: readonly string[];
  readonly activeProvider?: string;
  readonly queuePaused?: boolean;
  readonly soundsEnabled?: boolean;
  readonly class?: string;
  readonly onSelectNode?: (id: string) => void;
  readonly onSelectIssue?: (id: string) => void;
  readonly onSelectThread?: (boardId: string, sessionId: string) => void;
  readonly onSelectProject?: (path: string) => void;
  readonly onOpenProjectPicker?: () => void;
  readonly onNewProject?: () => void;
  readonly onMoveChatToProject?: () => void;
  readonly onSelectFile?: (filePath: string) => void;
  readonly onRevealFileInExplorer?: (filePath: string) => void;
  readonly onOpenFileInEditor?: (filePath: string) => void;
  readonly onSelectMemory?: (obsId: string) => void;
  readonly onQuickCapture?: (body: string) => void;
  readonly onNavigate?: (screen: Screen) => void;
  readonly onOpenOverviewSubroute?: (subroute: OverviewSubroute) => void;
  readonly onSpinDiscuss?: (query: string) => void;
  readonly onToggleQueue?: () => void;
  readonly onToggleSounds?: () => void;
  readonly onToggleNotifications?: () => void;
  readonly onMarkAllNotificationsRead?: () => void;
  readonly onSwitchProvider?: (provider: string) => void;
  readonly onSelectModel?: (modelId: string) => void;
  readonly onSelectAgent?: (agent: CanvasChatAgentId) => void;
  readonly onSelectThinking?: (thinking: ThinkingLevel) => void;
  readonly onSelectBranch?: (branchId: string) => void;
  readonly onSelectBoard?: (boardId: string) => void;
  readonly onNewChatThread?: () => void;
  readonly onNewHomeChat?: () => void;
  readonly onToggleChatThreads?: () => void;
  readonly onToggleChatContext?: () => void;
  readonly onNewCanvasNode?: (kind: 'root' | 'idea' | 'feature' | 'constraint') => void;
  readonly onOpenBoardChat?: () => void;
  readonly onFitCanvasView?: () => void;
  readonly onToggleCanvasMinimap?: () => void;
  readonly onReviewDiff?: () => void;
  readonly onToggleTerminal?: () => void;
  readonly onNewTerminalTab?: () => void;
  readonly onSplitTerminal?: () => void;
  readonly onSplitTerminalDown?: () => void;
  readonly onCloseTerminalPane?: () => void;
  readonly onMaximizeTerminal?: () => void;
  readonly onToggleRightSidebar?: () => void;
  readonly onOpenRightTab?: (tab: WorkbenchTab) => void;
  readonly rightWorkbenchTabs?: readonly WorkbenchTab[];
  readonly shells?: readonly TerminalShellProfile[];
  readonly onOpenShell?: (shell: TerminalShellProfile) => void;
  readonly onOpenAbout?: () => void;
  readonly onCheckUpdates?: () => void;
  readonly onReload?: () => void;
  readonly onCreateIssue?: () => void;
  readonly onOpenTeam?: () => void;
}
