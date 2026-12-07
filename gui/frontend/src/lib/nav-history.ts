import type { SectionId } from '../features/settings/settings-ui';
import type { CanvasDeepLink } from '../types/canvas';
import { emptyCanvasLink } from '../types/canvas';
import type { OverviewSubroute, Screen } from '../types/workspace';

export interface NavEntityTarget {
  readonly issueId: string | null;
  readonly observationId: string | null;
  readonly thoughtId: string | null;
  readonly branchId: string | null;
  readonly sessionId: string | null;
  readonly jobId: string | null;
  readonly outcomeId: string | null;
  readonly symbolId: string | null;
}

export function emptyNavTarget(): NavEntityTarget {
  return {
    issueId: null,
    observationId: null,
    thoughtId: null,
    branchId: null,
    sessionId: null,
    jobId: null,
    outcomeId: null,
    symbolId: null,
  };
}

export interface NavSnapshot {
  readonly repo: string | null;
  readonly screen: Screen;
  readonly overviewSubroute?: OverviewSubroute;
  readonly settingsSection?: SectionId;
  readonly canvas: CanvasDeepLink;
  readonly target: NavEntityTarget;
  readonly label: string;
}

export interface NavHistoryState {
  readonly entries: readonly NavSnapshot[];
  readonly index: number;
}

const MAX_ENTRIES = 50;

const SCREEN_LABELS: Record<Screen, string> = {
  overview: 'Overview',
  graph: 'Canvas',
  flows: 'Flows',
  chats: 'Chats',
  tasks: 'Tasks',
  team: 'Team',
  tracker: 'Tracker',
  next: 'Next',
  improve: 'Improve',
  memory: 'Memory',
  lookup: 'Lookup',
  settings: 'Settings',
};

const SETTINGS_SECTION_LABELS: Record<SectionId, string> = {
  workspace: 'Workspace',
  project: 'Project',
  environments: 'Environments',
  'this-machine': 'This machine',
  cli: 'CLI & MCP',
  provider: 'Providers',
  usage: 'Usage',
  orchestration: 'Build & Agents',
  decision: 'Decision Models',
  notifications: 'Sounds & Alerts',
  shortcuts: 'Shortcuts',
  about: 'About',
};

function repoShortName(repo: string | null | undefined): string {
  if (repo === null || repo === undefined || repo === '') {
    return '';
  }
  const parts = repo.split(/[/\\]/u).filter(Boolean);
  return parts.at(-1) ?? repo;
}

export function formatNavLabel(
  screen: Screen,
  opts?: {
    readonly overviewSubroute?: OverviewSubroute;
    readonly settingsSection?: SectionId;
    readonly canvas?: CanvasDeepLink;
    readonly repo?: string | null;
    readonly includeRepo?: boolean;
  },
): string {
  let base = SCREEN_LABELS[screen];
  if (screen === 'overview' && opts?.overviewSubroute === 'wiki') {
    base = 'Overview · Wiki';
  } else if (screen === 'overview' && opts?.overviewSubroute === 'git') {
    base = 'Overview · Git';
  } else if (screen === 'settings' && opts?.settingsSection !== undefined) {
    base = `Settings · ${SETTINGS_SECTION_LABELS[opts.settingsSection]}`;
  } else if (screen === 'graph' && opts?.canvas !== undefined) {
    if (opts.canvas.sub === 'gantt') {
      base = 'Canvas · Timeline';
    } else if (opts.canvas.sub === 'chat') {
      base = 'Canvas · Chat';
    } else if (opts.canvas.sub === 'projects') {
      base = 'Canvas · Projects';
    }
  }
  if (opts?.includeRepo === true) {
    const name = repoShortName(opts.repo);
    if (name !== '') {
      return `${base} · ${name}`;
    }
  }
  return base;
}

function snapshotsEqual(a: NavSnapshot, b: NavSnapshot): boolean {
  const aOverview = a.screen === 'overview' ? (a.overviewSubroute ?? 'code') : undefined;
  const bOverview = b.screen === 'overview' ? (b.overviewSubroute ?? 'code') : undefined;
  const aSection = a.screen === 'settings' ? (a.settingsSection ?? 'workspace') : undefined;
  const bSection = b.screen === 'settings' ? (b.settingsSection ?? 'workspace') : undefined;
  return (
    a.repo === b.repo &&
    a.screen === b.screen &&
    aOverview === bOverview &&
    aSection === bSection &&
    a.label === b.label &&
    JSON.stringify(a.canvas) === JSON.stringify(b.canvas) &&
    JSON.stringify(a.target) === JSON.stringify(b.target)
  );
}

export function pushNavSnapshot(prev: NavHistoryState, entry: NavSnapshot): NavHistoryState {
  const current = prev.entries[prev.index];
  if (current !== undefined && snapshotsEqual(current, entry)) {
    return prev;
  }
  const truncated = prev.entries.slice(0, prev.index + 1);
  const nextEntries = [...truncated, entry];
  const bounded =
    nextEntries.length > MAX_ENTRIES
      ? nextEntries.slice(nextEntries.length - MAX_ENTRIES)
      : nextEntries;
  return { entries: bounded, index: bounded.length - 1 };
}

export function replaceTopNavSnapshot(prev: NavHistoryState, entry: NavSnapshot): NavHistoryState {
  if (prev.entries.length === 0 || prev.index < 0) {
    return pushNavSnapshot(prev, entry);
  }
  const previousEntry = prev.index > 0 ? prev.entries[prev.index - 1] : undefined;
  if (previousEntry !== undefined && snapshotsEqual(previousEntry, entry)) {
    return { entries: prev.entries.slice(0, prev.index), index: prev.index - 1 };
  }
  const nextEntries = [...prev.entries.slice(0, prev.index), entry];
  return { entries: nextEntries, index: prev.index };
}

export function navBack(state: NavHistoryState): NavHistoryState | null {
  if (state.index <= 0) {
    return null;
  }
  return { entries: state.entries, index: state.index - 1 };
}

export function navForward(state: NavHistoryState): NavHistoryState | null {
  if (state.index >= state.entries.length - 1) {
    return null;
  }
  return { entries: state.entries, index: state.index + 1 };
}

export function canNavBack(state: NavHistoryState): boolean {
  return state.index > 0;
}

export function canNavForward(state: NavHistoryState): boolean {
  return state.index < state.entries.length - 1;
}

export function currentNavSnapshot(state: NavHistoryState): NavSnapshot | null {
  return state.entries[state.index] ?? null;
}

export function backNavSnapshot(state: NavHistoryState): NavSnapshot | null {
  return state.index > 0 ? (state.entries[state.index - 1] ?? null) : null;
}

export function forwardNavSnapshot(state: NavHistoryState): NavSnapshot | null {
  return state.index < state.entries.length - 1 ? (state.entries[state.index + 1] ?? null) : null;
}

export function initialNavHistory(
  repo: string | null,
  screen: Screen,
  opts?: {
    readonly overviewSubroute?: OverviewSubroute;
    readonly settingsSection?: SectionId;
    readonly label?: string;
  },
): NavHistoryState {
  const snap: NavSnapshot = {
    repo,
    screen,
    ...(opts?.overviewSubroute !== undefined ? { overviewSubroute: opts.overviewSubroute } : {}),
    ...(opts?.settingsSection !== undefined ? { settingsSection: opts.settingsSection } : {}),
    canvas: emptyCanvasLink(),
    target: emptyNavTarget(),
    label: opts?.label ?? screen,
  };
  return { entries: [snap], index: 0 };
}
