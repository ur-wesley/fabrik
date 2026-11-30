import { createRoot, createSignal } from 'solid-js';
import { z } from 'zod';
import { STORAGE_PATH_DISPLAY_PREFS_KEY } from '../core/constants';
import { onExternalSettingsReload } from '../core/gui-persistence';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';
import { formatDisplayPath, type PathDisplayStyle } from '../lib/repo';

export interface PathDisplayPrefs {
  readonly style: PathDisplayStyle;
}

const STYLE_LABELS: Record<PathDisplayStyle, string> = {
  unix: 'Unix slashes (C:/path/to/repo)',
  native: 'Native OS slashes',
};

const PathDisplayPrefsSchema = z.object({
  style: z.enum(['unix', 'native']),
});

const LegacyPathDisplayPrefsSchema = z.object({
  style: z.unknown().optional(),
});

const PATH_DISPLAY_PREFS_CONFIG: PersistenceConfig<'ready', PathDisplayPrefs> = {
  storageKey: STORAGE_PATH_DISPLAY_PREFS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: PathDisplayPrefsSchema,
};

export function defaultPathDisplayPrefs(): PathDisplayPrefs {
  return { style: 'unix' };
}

function normalizeStyle(raw: unknown): PathDisplayStyle {
  if (typeof raw !== 'string') {
    return 'unix';
  }
  const parsed = PathDisplayPrefsSchema.shape.style.safeParse(raw.trim().toLowerCase());
  return parsed.success ? parsed.data : 'unix';
}

export function normalizePathDisplayPrefs(raw: unknown): PathDisplayPrefs {
  const parsed = LegacyPathDisplayPrefsSchema.safeParse(raw);
  if (!parsed.success) {
    return defaultPathDisplayPrefs();
  }
  return {
    style: normalizeStyle(parsed.data.style),
  };
}

export function pathDisplayStyleLabel(style: PathDisplayStyle): string {
  return STYLE_LABELS[style] ?? STYLE_LABELS.unix;
}

export interface PathDisplayPrefsStore {
  readonly prefs: () => PathDisplayPrefs;
  readonly setStyle: (style: PathDisplayStyle) => void;
  readonly formatPath: (raw: string) => string;
}

function loadInitialPathDisplayPrefs(): PathDisplayPrefs {
  return loadZodPersistedOrLegacy({
    config: PATH_DISPLAY_PREFS_CONFIG,
    fallback: defaultPathDisplayPrefs,
    parseLegacy: (rawJson) => {
      const parsed = LegacyPathDisplayPrefsSchema.safeParse(rawJson);
      return parsed.success ? normalizePathDisplayPrefs(parsed.data) : null;
    },
  });
}

export function usePathDisplayPrefs(): PathDisplayPrefsStore {
  const [prefs, setPrefs] = createSignal<PathDisplayPrefs>(loadInitialPathDisplayPrefs());
  onExternalSettingsReload(() => {
    setPrefs(loadInitialPathDisplayPrefs());
  });
  const persist = (next: PathDisplayPrefs): void => {
    setPrefs(next);
    saveZodPersisted(PATH_DISPLAY_PREFS_CONFIG, next);
  };
  return {
    prefs,
    setStyle: (style) => {
      persist({ ...prefs(), style });
    },
    formatPath: (raw) => formatDisplayPath(raw, prefs().style),
  };
}

let cachedStore: PathDisplayPrefsStore | null = null;

export function getPathDisplayPrefsStore(): PathDisplayPrefsStore {
  if (cachedStore === null) {
    cachedStore = createRoot(() => usePathDisplayPrefs());
  }
  return cachedStore;
}

export function formatCurrentDisplayPath(raw: string): string {
  return formatDisplayPath(raw, getPathDisplayPrefsStore().prefs().style);
}
