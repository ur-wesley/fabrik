import type {
  TerminalCreateRequest,
  TerminalSessionInfo,
  TerminalShellProfile,
} from '../../bindings/github.com/ur-wesley/fabrik/gui/models';

export type { TerminalCreateRequest, TerminalSessionInfo, TerminalShellProfile };

export const TERMINAL_EVENT_OUTPUT = 'terminal-output' as const;
export const TERMINAL_EVENT_STATE = 'terminal-state' as const;

export interface TerminalOutputEvent {
  readonly session_id: string;
  readonly repo_path: string;
  readonly data: string;
  readonly seq: number;
}

export interface TerminalStateEvent {
  readonly session: TerminalSessionInfo;
}

export type TerminalSplitDirection = 'horizontal' | 'vertical';

export const MAX_TERMINAL_PANES = 4;

export interface TerminalSplitLeafNode {
  readonly kind: 'leaf';
  readonly sessionId: string;
}

export interface TerminalSplitBranchNode {
  readonly kind: 'split';
  readonly id: string;
  readonly direction: TerminalSplitDirection;
  readonly ratio: number;
  readonly first: TerminalSplitNode;
  readonly second: TerminalSplitNode;
}

export type TerminalSplitNode = TerminalSplitLeafNode | TerminalSplitBranchNode;

export interface TerminalTab {
  readonly id: string;
  readonly repoPath: string;
  readonly title: string;
  readonly customTitle: boolean;
  readonly shellId?: string;
  readonly panes: readonly string[];
  readonly splitDirection: TerminalSplitDirection;
  readonly focusedSessionId: string;
  readonly unread: boolean;
  /** Nested split tree for pane geometry. Flat `panes` stays as the authoritative session list. */
  readonly layout?: TerminalSplitNode;
  /** True when the tab shows a session another GUI created on the same engine. Closing it detaches. */
  readonly adopted?: boolean;
}

export type TerminalCursorStyle = 'block' | 'underline' | 'bar';

export interface TerminalPrefs {
  readonly fontSize: number;
  readonly cursorStyle: TerminalCursorStyle;
  readonly cursorBlink: boolean;
  readonly copyOnSelect: boolean;
  readonly scrollback: number;
  readonly defaultShellId: string;
}

export type TerminalDockPlacement = 'bottom' | 'right' | 'chat';

export interface TerminalDockLayout {
  readonly open: boolean;
  readonly maximized: boolean;
  readonly heightPx: number;
  readonly placement?: TerminalDockPlacement;
}
