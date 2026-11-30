import { z } from 'zod';
import { STORAGE_TERMINAL_DOCK_KEY, STORAGE_TERMINAL_PREFS_KEY } from '../core/constants';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';
import {
  clampTerminalFontSize,
  DEFAULT_TERMINAL_FONT_SIZE,
} from '../features/terminal/ghostty-loader';
import type {
  TerminalCursorStyle,
  TerminalDockLayout,
  TerminalPrefs,
  TerminalSessionInfo,
  TerminalTab,
} from '../types/terminal';

export const DEFAULT_DOCK_HEIGHT = 320;
export const MIN_DOCK_HEIGHT = 160;
export const MAX_DOCK_HEIGHT = 680;
export const DEFAULT_SCROLLBACK = 10000;

export function maxDockHeightPx(): number {
  if (typeof window === 'undefined' || !Number.isFinite(window.innerHeight)) {
    return MAX_DOCK_HEIGHT;
  }
  return Math.max(480, Math.floor(window.innerHeight * 0.85));
}

export function normalizeTerminalRepoKey(repoPath: string | null | undefined): string {
  const raw = (repoPath ?? '').trim();
  if (raw === '') {
    return '';
  }
  const stripped = raw.replace(/[/\\]+$/u, '');
  const base = stripped === '' ? raw : stripped;
  // Normalize Windows drive letter casing (C:\foo and c:\foo refer to the same repo).
  if (/^[A-Za-z]:/u.test(base)) {
    return `${base.slice(0, 1).toLowerCase()}${base.slice(1).replace(/\//gu, '\\')}`;
  }
  return base;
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

const TERMINAL_DOCK_CONFIG: PersistenceConfig<'ready', TerminalDockLayout> = {
  storageKey: STORAGE_TERMINAL_DOCK_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: TerminalDockSchema,
};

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

const TERMINAL_PREFS_CONFIG: PersistenceConfig<'ready', TerminalPrefs> = {
  storageKey: STORAGE_TERMINAL_PREFS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: TerminalPrefsSchema,
};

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
    config: TERMINAL_DOCK_CONFIG,
    fallback: defaultTerminalDockLayout,
    parseLegacy: (rawJson) => {
      const parsed = LegacyTerminalDockSchema.safeParse(rawJson);
      return parsed.success ? normalizeTerminalDockLayout(parsed.data) : null;
    },
  });
  return normalizeTerminalDockLayout(loaded);
}

export function saveTerminalDockLayout(layout: TerminalDockLayout): void {
  saveZodPersisted(TERMINAL_DOCK_CONFIG, normalizeTerminalDockLayout(layout));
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
      ? Math.min(50000, Math.max(1000, Math.round(raw.scrollback)))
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
    config: TERMINAL_PREFS_CONFIG,
    fallback: defaultTerminalPrefs,
    parseLegacy: (rawJson) => {
      const parsed = LegacyTerminalPrefsSchema.safeParse(rawJson);
      return parsed.success ? normalizeTerminalPrefs(parsed.data) : null;
    },
  });
  return normalizeTerminalPrefs(loaded);
}

export function saveTerminalPrefs(prefs: TerminalPrefs): void {
  saveZodPersisted(TERMINAL_PREFS_CONFIG, normalizeTerminalPrefs(prefs));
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
