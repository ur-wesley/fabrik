import { z } from 'zod';
import {
  STORAGE_TERMINAL_DOCK_KEY,
  STORAGE_TERMINAL_PREFS_KEY,
  STORAGE_TERMINAL_TABS_KEY,
} from '../core/constants';
import { scopedStorageKey } from '../context/workspace-persistence';
import { repoPathKey } from '../lib/repo';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';
import { clampTerminalFontSize, DEFAULT_TERMINAL_FONT_SIZE } from '../lib/terminal-theme';
import {
  collectLeafSessionIds,
  findParentSplitDirection,
  normalizeTerminalLayout,
  resolveTerminalLayout,
} from '../lib/terminal-split-tree';
import type {
  TerminalCursorStyle,
  TerminalDockLayout,
  TerminalPrefs,
  TerminalSessionInfo,
  TerminalSplitNode,
  TerminalTab,
} from '../types/terminal';

export const DEFAULT_DOCK_HEIGHT = 320;
export const MIN_DOCK_HEIGHT = 160;
export const MAX_DOCK_HEIGHT = 680;
export const DEFAULT_SCROLLBACK = 5000;
export const MAX_SCROLLBACK = 15000;

export function maxDockHeightPx(): number {
  if (typeof window === 'undefined' || !Number.isFinite(window.innerHeight)) {
    return MAX_DOCK_HEIGHT;
  }
  return Math.max(480, Math.floor(window.innerHeight * 0.85));
}

export function normalizeTerminalRepoKey(repoPath: string | null | undefined): string {
  return repoPathKey(repoPath ?? '');
}

export function clampDockHeight(heightPx: number): number {
  if (!Number.isFinite(heightPx)) {
    return DEFAULT_DOCK_HEIGHT;
  }
  return Math.min(maxDockHeightPx(), Math.max(MIN_DOCK_HEIGHT, Math.round(heightPx)));
}

function normalizeCursorStyle(raw: unknown): TerminalCursorStyle {
  if (raw === 'block' || raw === 'underline' || raw === 'bar') {
    return raw;
  }
  return 'bar';
}

const TerminalDockSchema = z.object({
  open: z.boolean(),
  maximized: z.boolean(),
  heightPx: z.number().finite(),
  placement: z.enum(['bottom', 'right']),
});

const LegacyTerminalDockSchema = z.object({
  open: z.unknown().optional(),
  maximized: z.unknown().optional(),
  heightPx: z.unknown().optional(),
  placement: z.unknown().optional(),
});

// The dock and prefs keys are per environment: a remote never inherits this machine's dock layout
// or its shell preference. This machine keeps the original key, so nothing migrates.
function terminalDockConfig(): PersistenceConfig<'ready', TerminalDockLayout> {
  return {
    storageKey: scopedStorageKey(STORAGE_TERMINAL_DOCK_KEY),
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: TerminalDockSchema,
  };
}

const TerminalPrefsSchema = z.object({
  fontSize: z.number().finite(),
  cursorStyle: z.enum(['block', 'underline', 'bar']),
  cursorBlink: z.boolean(),
  copyOnSelect: z.boolean(),
  scrollback: z.number().finite(),
  defaultShellId: z.string(),
});

const LegacyTerminalPrefsSchema = z.object({
  fontSize: z.unknown().optional(),
  cursorStyle: z.unknown().optional(),
  cursorBlink: z.unknown().optional(),
  copyOnSelect: z.unknown().optional(),
  scrollback: z.unknown().optional(),
  defaultShellId: z.unknown().optional(),
});

function terminalPrefsConfig(): PersistenceConfig<'ready', TerminalPrefs> {
  return {
    storageKey: scopedStorageKey(STORAGE_TERMINAL_PREFS_KEY),
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: TerminalPrefsSchema,
  };
}

function defaultTerminalDockLayout(): TerminalDockLayout {
  return {
    open: false,
    maximized: false,
    heightPx: DEFAULT_DOCK_HEIGHT,
    placement: 'bottom',
  };
}

function normalizeTerminalDockLayout(raw: {
  readonly open?: unknown;
  readonly maximized?: unknown;
  readonly heightPx?: unknown;
  readonly placement?: unknown;
}): TerminalDockLayout {
  return {
    open: raw.open === true,
    maximized: raw.maximized === true,
    heightPx: clampDockHeight(
      typeof raw.heightPx === 'number' ? raw.heightPx : DEFAULT_DOCK_HEIGHT,
    ),
    placement: raw.placement === 'right' ? 'right' : 'bottom',
  };
}

export function loadTerminalDockLayout(): TerminalDockLayout {
  const loaded = loadZodPersistedOrLegacy({
    config: terminalDockConfig(),
    fallback: defaultTerminalDockLayout,
    parseLegacy: (rawJson) => {
      const parsed = LegacyTerminalDockSchema.safeParse(rawJson);
      return parsed.success ? normalizeTerminalDockLayout(parsed.data) : null;
    },
  });
  return normalizeTerminalDockLayout(loaded);
}

export function saveTerminalDockLayout(layout: TerminalDockLayout): void {
  saveZodPersisted(terminalDockConfig(), normalizeTerminalDockLayout(layout));
}

function defaultTerminalPrefs(): TerminalPrefs {
  return {
    fontSize: DEFAULT_TERMINAL_FONT_SIZE,
    cursorStyle: 'bar',
    cursorBlink: true,
    copyOnSelect: false,
    scrollback: DEFAULT_SCROLLBACK,
    defaultShellId: '',
  };
}

function normalizeTerminalPrefs(raw: {
  readonly fontSize?: unknown;
  readonly cursorStyle?: unknown;
  readonly cursorBlink?: unknown;
  readonly copyOnSelect?: unknown;
  readonly scrollback?: unknown;
  readonly defaultShellId?: unknown;
}): TerminalPrefs {
  const scrollback =
    typeof raw.scrollback === 'number' && Number.isFinite(raw.scrollback)
      ? Math.min(MAX_SCROLLBACK, Math.max(1000, Math.round(raw.scrollback)))
      : DEFAULT_SCROLLBACK;
  return {
    fontSize: clampTerminalFontSize(
      typeof raw.fontSize === 'number' ? raw.fontSize : DEFAULT_TERMINAL_FONT_SIZE,
    ),
    cursorStyle: normalizeCursorStyle(raw.cursorStyle),
    cursorBlink: typeof raw.cursorBlink === 'boolean' ? raw.cursorBlink : true,
    copyOnSelect: raw.copyOnSelect === true,
    scrollback,
    defaultShellId: typeof raw.defaultShellId === 'string' ? raw.defaultShellId : '',
  };
}

export function loadTerminalPrefs(): TerminalPrefs {
  const loaded = loadZodPersistedOrLegacy({
    config: terminalPrefsConfig(),
    fallback: defaultTerminalPrefs,
    parseLegacy: (rawJson) => {
      const parsed = LegacyTerminalPrefsSchema.safeParse(rawJson);
      return parsed.success ? normalizeTerminalPrefs(parsed.data) : null;
    },
  });
  return normalizeTerminalPrefs(loaded);
}

export function saveTerminalPrefs(prefs: TerminalPrefs): void {
  saveZodPersisted(terminalPrefsConfig(), normalizeTerminalPrefs(prefs));
}

export interface PersistedTerminalTab {
  readonly id: string;
  readonly repoPath: string;
  readonly title: string;
  readonly customTitle: boolean;
  readonly shellId: string;
  readonly panes: readonly string[];
  readonly splitDirection: 'horizontal' | 'vertical';
  readonly focusedSessionId: string;
  readonly layout?: TerminalSplitNode;
  readonly adopted?: boolean;
}

/** Sessions this GUI created (owned) and sessions the user detached from (dismissed). */
export interface TerminalSessionMarks {
  readonly owned: readonly string[];
  readonly dismissed: readonly string[];
}

export interface PersistedTerminalTabsState {
  readonly tabsByRepo: Readonly<Record<string, readonly PersistedTerminalTab[]>>;
  readonly activeTabIdByRepo: Readonly<Record<string, string>>;
  readonly sessionMarks: TerminalSessionMarks;
}

export const TerminalSplitNodeSchema: z.ZodType<TerminalSplitNode> = z.lazy(() =>
  z.discriminatedUnion('kind', [
    z.object({
      kind: z.literal('leaf'),
      sessionId: z.string().min(1),
    }),
    z.object({
      kind: z.literal('split'),
      id: z.string().min(1),
      direction: z.enum(['horizontal', 'vertical']),
      ratio: z.number().finite(),
      first: TerminalSplitNodeSchema,
      second: TerminalSplitNodeSchema,
    }),
  ]),
);

const PersistedTerminalTabSchema = z.object({
  id: z.string().min(1),
  repoPath: z.string(),
  title: z.string(),
  customTitle: z.boolean(),
  shellId: z.string().default(''),
  panes: z.array(z.string().min(1)).min(1),
  splitDirection: z.enum(['horizontal', 'vertical']),
  focusedSessionId: z.string(),
  layout: TerminalSplitNodeSchema.optional(),
  adopted: z.boolean().optional(),
});

const PersistedTerminalTabsStateSchema = z.object({
  tabsByRepo: z.record(z.string(), z.array(PersistedTerminalTabSchema)),
  activeTabIdByRepo: z.record(z.string(), z.string()),
  sessionMarks: z
    .object({
      owned: z.array(z.string()).default([]),
      dismissed: z.array(z.string()).default([]),
    })
    .default({ owned: [], dismissed: [] }),
});

// The tabs key is per environment: a remote's terminal tabs never mix with this machine's.
function terminalTabsConfig(): PersistenceConfig<'ready', PersistedTerminalTabsState> {
  return {
    storageKey: scopedStorageKey(STORAGE_TERMINAL_TABS_KEY),
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: PersistedTerminalTabsStateSchema,
  };
}

function defaultTerminalTabsState(): PersistedTerminalTabsState {
  return { tabsByRepo: {}, activeTabIdByRepo: {}, sessionMarks: { owned: [], dismissed: [] } };
}

export function loadTerminalTabsState(): PersistedTerminalTabsState {
  const loaded = loadZodPersistedOrLegacy<PersistedTerminalTabsState>({
    config: terminalTabsConfig(),
    fallback: defaultTerminalTabsState,
    parseLegacy: () => null,
  });
  const cleanByRepo: Record<string, readonly PersistedTerminalTab[]> = {};
  for (const [rawKey, tabs] of Object.entries(loaded.tabsByRepo)) {
    const key = normalizeTerminalRepoKey(rawKey);
    if (key === '' || tabs.length === 0) {
      continue;
    }
    const normalizedTabs = tabs.map((tab) => {
      const layout = normalizeTerminalLayout(tab.layout, tab.panes, tab.splitDirection);
      const panes = collectLeafSessionIds(layout);
      const focusedSessionId = panes.includes(tab.focusedSessionId)
        ? tab.focusedSessionId
        : (panes[0] ?? '');
      return {
        ...tab,
        repoPath: key,
        layout,
        panes,
        focusedSessionId,
        splitDirection: findParentSplitDirection(layout, focusedSessionId, tab.splitDirection),
      };
    });
    const existing = cleanByRepo[key];
    if (existing === undefined) {
      cleanByRepo[key] = normalizedTabs;
    } else {
      const seenIds = new Set(existing.map((t) => t.id));
      cleanByRepo[key] = [...existing, ...normalizedTabs.filter((t) => !seenIds.has(t.id))];
    }
  }
  const cleanActive: Record<string, string> = {};
  for (const [rawKey, activeId] of Object.entries(loaded.activeTabIdByRepo)) {
    const key = normalizeTerminalRepoKey(rawKey);
    const list = cleanByRepo[key];
    if (key === '' || list === undefined) {
      continue;
    }
    if (list.some((t) => t.id === activeId)) {
      cleanActive[key] = activeId;
    }
  }
  return {
    tabsByRepo: cleanByRepo,
    activeTabIdByRepo: cleanActive,
    sessionMarks: {
      owned: [...new Set(loaded.sessionMarks.owned)],
      dismissed: [...new Set(loaded.sessionMarks.dismissed)],
    },
  };
}

export function saveTerminalTabsState(
  tabsByRepo: Readonly<Record<string, readonly TerminalTab[]>>,
  activeTabIdByRepo: Readonly<Record<string, string>>,
  sessionMarks: TerminalSessionMarks = { owned: [], dismissed: [] },
): void {
  const cleanByRepo: Record<string, readonly PersistedTerminalTab[]> = {};
  for (const [rawKey, tabs] of Object.entries(tabsByRepo)) {
    const key = normalizeTerminalRepoKey(rawKey);
    if (key === '' || tabs.length === 0) {
      continue;
    }
    cleanByRepo[key] = tabs
      .filter((t) => t.panes.length > 0)
      .map((t) => ({
        id: t.id,
        repoPath: key,
        title: t.title,
        customTitle: t.customTitle,
        shellId: t.shellId ?? '',
        panes: [...t.panes],
        splitDirection: t.splitDirection,
        focusedSessionId: t.focusedSessionId,
        layout: resolveTerminalLayout(t),
        adopted: t.adopted === true,
      }));
  }
  const cleanActive: Record<string, string> = {};
  for (const [rawKey, activeId] of Object.entries(activeTabIdByRepo)) {
    const key = normalizeTerminalRepoKey(rawKey);
    if (key !== '' && activeId !== '' && cleanByRepo[key]?.some((t) => t.id === activeId)) {
      cleanActive[key] = activeId;
    }
  }
  saveZodPersisted(terminalTabsConfig(), {
    tabsByRepo: cleanByRepo,
    activeTabIdByRepo: cleanActive,
    sessionMarks,
  });
}

export function resolveTabAutoTitle(tab: TerminalTab, session: TerminalSessionInfo): string | null {
  if (!tab.panes.includes(session.id) || tab.customTitle) {
    return null;
  }
  const activeCmd = session.active_command ?? '';
  if (activeCmd !== '') {
    return activeCmd;
  }
  if (session.title !== '') {
    return session.title;
  }
  return tab.title;
}

export function formatTaskElapsed(startedAt: string, nowMs: number): string {
  if (startedAt === '') {
    return '';
  }
  const startMs = Date.parse(startedAt);
  if (!Number.isFinite(startMs)) {
    return '';
  }
  const secs = Math.max(0, Math.floor((nowMs - startMs) / 1000));
  if (secs < 60) {
    return `${secs}s`;
  }
  const mins = Math.floor(secs / 60);
  const rem = secs % 60;
  return `${mins}m ${String(rem).padStart(2, '0')}s`;
}
