/**
 * Persisted state + context-specific screen policy + live job context bridge
 * for the Right Workbench Sidebar (Diff, Terminal, Files, Checks).
 */

import { createRoot, createSignal } from 'solid-js';
import { z } from 'zod';
import { STORAGE_WORKBENCH_PREFS_KEY } from '../core/constants';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';
import { isScreen, type Screen } from '../types/workspace';

export type WorkbenchTab = 'diff' | 'terminal' | 'files' | 'checks';

export const WORKBENCH_MIN_WIDTH = 280;
export const WORKBENCH_MAX_WIDTH = 860;
export const WORKBENCH_DEFAULT_WIDTH = 440;

export interface WorkbenchScreenState {
  readonly open: boolean;
  readonly railVisible: boolean;
  readonly activeTab: WorkbenchTab;
}

export interface WorkbenchScreenPolicy {
  readonly enabled: boolean;
  readonly defaultOpen: boolean;
  readonly defaultRailVisible: boolean;
  readonly defaultTab: WorkbenchTab;
  readonly allowedTabs: readonly WorkbenchTab[];
}

const DISABLED_POLICY: WorkbenchScreenPolicy = {
  enabled: false,
  defaultOpen: false,
  defaultRailVisible: false,
  defaultTab: 'diff',
  allowedTabs: [],
};

const WORKBENCH_SCREEN_POLICIES: Partial<Readonly<Record<Screen, WorkbenchScreenPolicy>>> = {
  tracker: {
    enabled: true,
    defaultOpen: true,
    defaultRailVisible: true,
    defaultTab: 'diff',
    allowedTabs: ['diff', 'terminal', 'files', 'checks'],
  },
  improve: {
    enabled: true,
    defaultOpen: false,
    defaultRailVisible: false,
    defaultTab: 'files',
    allowedTabs: ['files', 'diff', 'checks', 'terminal'],
  },
};

export function getWorkbenchScreenPolicy(screen: Screen): WorkbenchScreenPolicy {
  return WORKBENCH_SCREEN_POLICIES[screen] ?? DISABLED_POLICY;
}

export interface WorkbenchPrefs {
  readonly open: boolean;
  readonly railVisible: boolean;
  readonly activeTab: WorkbenchTab;
  readonly widthPx: number;
  readonly byScreen: Partial<Readonly<Record<Screen, WorkbenchScreenState>>>;
}

export interface LiveJobDiffContext {
  readonly repoPath: string;
  readonly jobId: string | null;
  readonly jobTitle: string;
  readonly jobStatus: string;
  readonly jobDiff: string;
}

const EMPTY_JOB_CONTEXT: LiveJobDiffContext = {
  repoPath: '',
  jobId: null,
  jobTitle: '',
  jobStatus: '',
  jobDiff: '',
};

export function clampWorkbenchWidth(widthPx: number): number {
  if (!Number.isFinite(widthPx)) {
    return WORKBENCH_DEFAULT_WIDTH;
  }
  return Math.min(WORKBENCH_MAX_WIDTH, Math.max(WORKBENCH_MIN_WIDTH, Math.round(widthPx)));
}

function normalizeTab(raw: unknown, fallback: WorkbenchTab = 'diff'): WorkbenchTab {
  if (raw === 'diff' || raw === 'terminal' || raw === 'files' || raw === 'checks') {
    return raw;
  }
  return fallback;
}

function normalizeScreenTab(screen: Screen, raw: unknown): WorkbenchTab {
  const policy = getWorkbenchScreenPolicy(screen);
  const candidate = normalizeTab(raw, policy.defaultTab);
  if (policy.allowedTabs.includes(candidate)) {
    return candidate;
  }
  return policy.defaultTab;
}

function defaultStateForScreen(screen: Screen): WorkbenchScreenState {
  const policy = getWorkbenchScreenPolicy(screen);
  return {
    open: policy.defaultOpen,
    railVisible: policy.defaultRailVisible,
    activeTab: policy.defaultTab,
  };
}

export function resolveScreenWorkbenchState(
  prefs: WorkbenchPrefs,
  screen: Screen,
): WorkbenchScreenState {
  const policy = getWorkbenchScreenPolicy(screen);
  if (!policy.enabled) {
    return { open: false, railVisible: false, activeTab: policy.defaultTab };
  }
  const saved = prefs.byScreen[screen];
  if (saved === undefined) {
    return defaultStateForScreen(screen);
  }
  return {
    open: saved.open,
    railVisible: saved.railVisible,
    activeTab: normalizeScreenTab(screen, saved.activeTab),
  };
}

const WorkbenchScreenStateSchema = z.object({
  open: z.boolean(),
  railVisible: z.boolean(),
  activeTab: z.enum(['diff', 'terminal', 'files', 'checks']),
});

const WorkbenchPrefsSchema = z.object({
  open: z.boolean(),
  railVisible: z.boolean(),
  activeTab: z.enum(['diff', 'terminal', 'files', 'checks']),
  widthPx: z.number().finite(),
  byScreen: z.record(z.string(), WorkbenchScreenStateSchema),
});

const LegacyWorkbenchPrefsSchema = z.object({
  open: z.unknown().optional(),
  railVisible: z.unknown().optional(),
  activeTab: z.unknown().optional(),
  widthPx: z.unknown().optional(),
  byScreen: z.record(z.string(), z.unknown()).optional(),
});

const WORKBENCH_PREFS_CONFIG: PersistenceConfig<'ready', WorkbenchPrefs> = {
  storageKey: STORAGE_WORKBENCH_PREFS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: WorkbenchPrefsSchema,
};

function defaultWorkbenchPrefs(): WorkbenchPrefs {
  return {
    open: true,
    railVisible: true,
    activeTab: 'diff',
    widthPx: WORKBENCH_DEFAULT_WIDTH,
    byScreen: {},
  };
}

function normalizeWorkbenchPrefs(raw: {
  readonly open?: unknown;
  readonly railVisible?: unknown;
  readonly activeTab?: unknown;
  readonly widthPx?: unknown;
  readonly byScreen?: Readonly<Record<string, unknown>>;
}): WorkbenchPrefs {
  const rawByScreen = raw.byScreen ?? {};
  const byScreen: Partial<Record<Screen, WorkbenchScreenState>> = {};
  for (const key of Object.keys(WORKBENCH_SCREEN_POLICIES)) {
    if (!isScreen(key)) {
      continue;
    }
    const entry = rawByScreen[key];
    if (entry !== undefined && entry !== null && typeof entry === 'object') {
      const rec = entry as {
        readonly open?: unknown;
        readonly railVisible?: unknown;
        readonly activeTab?: unknown;
      };
      const def = defaultStateForScreen(key);
      byScreen[key] = {
        open: typeof rec.open === 'boolean' ? rec.open : def.open,
        railVisible: typeof rec.railVisible === 'boolean' ? rec.railVisible : def.railVisible,
        activeTab: normalizeScreenTab(key, rec.activeTab),
      };
    }
  }
  return {
    open: typeof raw.open === 'boolean' ? raw.open : true,
    railVisible: typeof raw.railVisible === 'boolean' ? raw.railVisible : true,
    activeTab: normalizeTab(raw.activeTab, 'diff'),
    widthPx: clampWorkbenchWidth(
      typeof raw.widthPx === 'number' ? raw.widthPx : WORKBENCH_DEFAULT_WIDTH,
    ),
    byScreen,
  };
}

export function loadWorkbenchPrefs(): WorkbenchPrefs {
  const loaded = loadZodPersistedOrLegacy({
    config: WORKBENCH_PREFS_CONFIG,
    fallback: defaultWorkbenchPrefs,
    parseLegacy: (rawJson) => {
      const parsed = LegacyWorkbenchPrefsSchema.safeParse(rawJson);
      return parsed.success ? normalizeWorkbenchPrefs(parsed.data) : null;
    },
  });
  return normalizeWorkbenchPrefs(loaded);
}

export function saveWorkbenchPrefs(prefs: WorkbenchPrefs): void {
  saveZodPersisted(WORKBENCH_PREFS_CONFIG, normalizeWorkbenchPrefs(prefs));
}

export interface WorkbenchStore {
  readonly prefs: () => WorkbenchPrefs;
  readonly prefsForScreen: (screen: Screen) => WorkbenchScreenState;
  readonly liveJob: () => LiveJobDiffContext;
  readonly changedFileCount: () => number;
  readonly toggleOpen: () => void;
  readonly minimize: () => void;
  readonly hideRail: () => void;
  readonly showRail: () => void;
  readonly openTab: (tab: WorkbenchTab) => void;
  readonly setActiveTab: (tab: WorkbenchTab) => void;
  readonly toggleForScreen: (screen: Screen) => void;
  readonly minimizeForScreen: (screen: Screen) => void;
  readonly hideRailForScreen: (screen: Screen) => void;
  readonly openTabForScreen: (screen: Screen, tab: WorkbenchTab) => void;
  readonly setActiveTabForScreen: (screen: Screen, tab: WorkbenchTab) => void;
  readonly setWidthPx: (widthPx: number) => void;
  readonly resetWidth: () => void;
  readonly setLiveJobContext: (ctx: LiveJobDiffContext | null) => void;
  readonly setChangedFileCount: (count: number) => void;
}

function createWorkbenchStoreInner(): WorkbenchStore {
  const [prefs, setPrefs] = createSignal<WorkbenchPrefs>(loadWorkbenchPrefs());
  const [liveJob, setLiveJob] = createSignal<LiveJobDiffContext>(EMPTY_JOB_CONTEXT);
  const [changedFileCount, setChangedFileCount] = createSignal(0);

  const commit = (updater: (prev: WorkbenchPrefs) => WorkbenchPrefs): void => {
    setPrefs((prev) => {
      const next = updater(prev);
      saveWorkbenchPrefs(next);
      return next;
    });
  };

  const commitScreen = (
    screen: Screen,
    updater: (prev: WorkbenchScreenState, policy: WorkbenchScreenPolicy) => WorkbenchScreenState,
  ): void => {
    const policy = getWorkbenchScreenPolicy(screen);
    if (!policy.enabled) {
      return;
    }
    commit((prev) => {
      const current = resolveScreenWorkbenchState(prev, screen);
      const nextState = updater(current, policy);
      return {
        ...prev,
        byScreen: {
          ...prev.byScreen,
          [screen]: {
            ...nextState,
            activeTab: normalizeScreenTab(screen, nextState.activeTab),
          },
        },
      };
    });
  };

  return {
    prefs,
    prefsForScreen: (screen: Screen) => resolveScreenWorkbenchState(prefs(), screen),
    liveJob,
    changedFileCount,
    toggleOpen: () => {
      commit((prev) => {
        if (prev.open) {
          return { ...prev, open: false, railVisible: true };
        }
        return { ...prev, open: true, railVisible: true };
      });
    },
    minimize: () => {
      commit((prev) => ({ ...prev, open: false, railVisible: true }));
    },
    hideRail: () => {
      commit((prev) => ({ ...prev, open: false, railVisible: false }));
    },
    showRail: () => {
      commit((prev) => ({ ...prev, railVisible: true }));
    },
    openTab: (tab: WorkbenchTab) => {
      commit((prev) => ({ ...prev, open: true, railVisible: true, activeTab: tab }));
    },
    setActiveTab: (tab: WorkbenchTab) => {
      commit((prev) => ({ ...prev, activeTab: tab }));
    },
    toggleForScreen: (screen: Screen) => {
      commitScreen(screen, (cur) =>
        cur.open
          ? { ...cur, open: false, railVisible: true }
          : { ...cur, open: true, railVisible: true },
      );
    },
    minimizeForScreen: (screen: Screen) => {
      commitScreen(screen, (cur) => ({ ...cur, open: false, railVisible: true }));
    },
    hideRailForScreen: (screen: Screen) => {
      commitScreen(screen, (cur) => ({ ...cur, open: false, railVisible: false }));
    },
    openTabForScreen: (screen: Screen, tab: WorkbenchTab) => {
      commitScreen(screen, (_cur, policy) => ({
        open: true,
        railVisible: true,
        activeTab: policy.allowedTabs.includes(tab) ? tab : policy.defaultTab,
      }));
    },
    setActiveTabForScreen: (screen: Screen, tab: WorkbenchTab) => {
      commitScreen(screen, (cur, policy) => ({
        ...cur,
        activeTab: policy.allowedTabs.includes(tab) ? tab : policy.defaultTab,
      }));
    },
    setWidthPx: (widthPx: number) => {
      commit((prev) => ({ ...prev, widthPx: clampWorkbenchWidth(widthPx) }));
    },
    resetWidth: () => {
      commit((prev) => ({ ...prev, widthPx: WORKBENCH_DEFAULT_WIDTH }));
    },
    setLiveJobContext: (ctx: LiveJobDiffContext | null) => {
      setLiveJob(ctx ?? EMPTY_JOB_CONTEXT);
    },
    setChangedFileCount: (count: number) => {
      setChangedFileCount(Math.max(0, Math.round(count)));
    },
  };
}

let sharedWorkbenchStore: WorkbenchStore | null = null;

export function useWorkbenchStore(): WorkbenchStore {
  if (sharedWorkbenchStore === null) {
    sharedWorkbenchStore = createRoot(() => createWorkbenchStoreInner());
  }
  return sharedWorkbenchStore;
}
