import type {
  TerminalCursorStyle,
  TerminalDockLayout,
  TerminalDockPlacement,
  TerminalPrefs,
  TerminalSessionInfo,
  TerminalShellProfile,
  TerminalSplitDirection,
  TerminalTab,
} from '../../types/terminal';

export type TerminalOutputListener = (data: string, seq: number) => void;

export interface CreateTerminalTabOptions {
  readonly shellId?: string;
  readonly title?: string;
  readonly command?: string;
  readonly workingDir?: string;
  readonly cols?: number;
  readonly rows?: number;
}

export interface TerminalStore {
  readonly dock: () => TerminalDockLayout;
  readonly prefs: () => TerminalPrefs;
  readonly shells: () => readonly TerminalShellProfile[];
  readonly effectiveDefaultShell: () => TerminalShellProfile | null;
  readonly tabsForRepo: (repoPath: string | null | undefined) => readonly TerminalTab[];
  readonly activeTabForRepo: (repoPath: string | null | undefined) => TerminalTab | null;
  readonly sessionById: (sessionId: string) => TerminalSessionInfo | null;
  readonly runningTasksForRepo: (
    repoPath: string | null | undefined,
  ) => readonly TerminalSessionInfo[];
  readonly runningCountForRepo: (repoPath: string | null | undefined) => number;
  readonly totalRunningTasks: () => number;
  readonly isTabRunningTask: (tab: TerminalTab) => boolean;
  readonly activeTabCommand: (tab: TerminalTab) => string;
  readonly tabTaskStartedAt: (tab: TerminalTab) => string;
  readonly tabHasExitedError: (tab: TerminalTab) => boolean;
  readonly focusSignal: () => number;
  readonly ensureInitialized: () => Promise<void>;
  readonly wakeTabIfDormant: (repoPath: string, tabId: string) => Promise<void>;
  readonly toggleDock: (repoPath?: string | null) => Promise<void>;
  readonly openDock: (repoPath?: string | null) => Promise<void>;
  readonly closeDock: () => void;
  readonly toggleMaximize: () => void;
  readonly setDockHeight: (heightPx: number) => void;
  readonly setPlacement: (placement: TerminalDockPlacement) => void;
  readonly ensureRepoTab: (repoPath?: string | null) => Promise<void>;
  /** Adds a tab for each running session of the repo that no tab shows yet (other GUIs' sessions). */
  readonly adoptRepoSessions: (repoPath: string) => Promise<void>;
  readonly createTab: (
    repoPath: string,
    opts?: CreateTerminalTabOptions,
  ) => Promise<TerminalTab | null>;
  readonly splitTab: (
    repoPath: string,
    tabId: string,
    direction: TerminalSplitDirection,
    targetSessionId?: string,
  ) => Promise<TerminalSessionInfo | null>;
  readonly resizeSplit: (repoPath: string, tabId: string, splitId: string, ratio: number) => void;
  readonly toggleSplitDirection: (repoPath: string, tabId: string) => void;
  readonly closePane: (repoPath: string, tabId: string, sessionId: string) => Promise<void>;
  /** Closing an adopted tab detaches; killSessions closes its sessions too ("Close session"). */
  readonly closeTab: (
    repoPath: string,
    tabId: string,
    opts?: { readonly killSessions?: boolean },
  ) => Promise<void>;
  readonly closeRepoSessions: (repoPath: string) => Promise<void>;
  readonly selectTab: (repoPath: string, tabId: string) => void;
  readonly selectTabBySession: (repoPath: string, sessionId: string) => boolean;
  readonly stepTab: (repoPath: string, delta: 1 | -1) => void;
  readonly selectTabSlot: (repoPath: string, slot: number) => void;
  readonly reopenTab: (repoPath: string) => Promise<TerminalTab | null>;
  readonly focusPane: (repoPath: string, tabId: string, sessionId: string) => void;
  readonly focusAdjacentPane: (repoPath: string, tabId: string, delta: 1 | -1) => void;
  readonly renameTab: (repoPath: string, tabId: string, title: string) => void;
  readonly restartSession: (repoPath: string, tabId: string, oldSessionId: string) => Promise<void>;
  readonly sendSignal: (sessionId: string, signal: 'INT' | 'KILL') => Promise<void>;
  readonly zoomFont: (delta: number) => void;
  readonly resetFont: () => void;
  readonly setCursorStyle: (style: TerminalCursorStyle) => void;
  readonly toggleCursorBlink: () => void;
  readonly toggleCopyOnSelect: () => void;
  readonly setDefaultShellId: (shellId: string) => void;
  readonly subscribeOutput: (sessionId: string, listener: TerminalOutputListener) => () => void;
  readonly requestFocus: () => void;
}
