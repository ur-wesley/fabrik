import { createRoot, createSignal } from 'solid-js';
import { z } from 'zod';
import { STORAGE_DIFF_PREFS_KEY } from '../core/constants';
import { onExternalSettingsReload } from '../core/gui-persistence';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';

export type DiffLayoutMode = 'unified' | 'split';
export type DiffLineGranularity = 'word-alt' | 'word' | 'char' | 'none';
export type DiffScope = 'job' | 'working' | 'staged' | 'branch';

export interface DiffPrefs {
  readonly mode: DiffLayoutMode;
  readonly wrap: boolean;
  readonly ignoreWhitespace: boolean;
  readonly lineDiffType: DiffLineGranularity;
  readonly showFileTree: boolean;
}

export const DEFAULT_DIFF_PREFS: DiffPrefs = {
  mode: 'unified',
  wrap: false,
  ignoreWhitespace: false,
  lineDiffType: 'word-alt',
  showFileTree: true,
};

const DiffPrefsSchema = z.object({
  mode: z.enum(['unified', 'split']),
  wrap: z.boolean(),
  ignoreWhitespace: z.boolean(),
  lineDiffType: z.enum(['word-alt', 'word', 'char', 'none']),
  showFileTree: z.boolean(),
});

const LegacyDiffPrefsSchema = z.object({
  mode: z.unknown().optional(),
  wrap: z.unknown().optional(),
  ignoreWhitespace: z.unknown().optional(),
  lineDiffType: z.unknown().optional(),
  showFileTree: z.unknown().optional(),
});

const DIFF_PREFS_CONFIG: PersistenceConfig<'ready', DiffPrefs> = {
  storageKey: STORAGE_DIFF_PREFS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: DiffPrefsSchema,
};

function normalizePrefs(
  raw:
    | {
        readonly mode?: unknown;
        readonly wrap?: unknown;
        readonly ignoreWhitespace?: unknown;
        readonly lineDiffType?: unknown;
        readonly showFileTree?: unknown;
      }
    | null
    | undefined,
): DiffPrefs {
  const mode: DiffLayoutMode = raw?.mode === 'split' ? 'split' : 'unified';
  const wrap = typeof raw?.wrap === 'boolean' ? raw.wrap : DEFAULT_DIFF_PREFS.wrap;
  const ignoreWhitespace =
    typeof raw?.ignoreWhitespace === 'boolean'
      ? raw.ignoreWhitespace
      : DEFAULT_DIFF_PREFS.ignoreWhitespace;
  const lineDiffType: DiffLineGranularity =
    raw?.lineDiffType === 'word' ||
    raw?.lineDiffType === 'char' ||
    raw?.lineDiffType === 'none' ||
    raw?.lineDiffType === 'word-alt'
      ? raw.lineDiffType
      : DEFAULT_DIFF_PREFS.lineDiffType;
  const showFileTree =
    typeof raw?.showFileTree === 'boolean' ? raw.showFileTree : DEFAULT_DIFF_PREFS.showFileTree;
  return { mode, wrap, ignoreWhitespace, lineDiffType, showFileTree };
}

export function loadDiffPrefs(): DiffPrefs {
  return loadZodPersistedOrLegacy({
    config: DIFF_PREFS_CONFIG,
    fallback: () => DEFAULT_DIFF_PREFS,
    parseLegacy: (rawJson) => {
      const parsed = LegacyDiffPrefsSchema.safeParse(rawJson);
      if (!parsed.success) {
        return null;
      }
      return normalizePrefs(parsed.data);
    },
  });
}

export interface DiffPrefsStore {
  readonly prefs: () => DiffPrefs;
  readonly update: (patch: Partial<DiffPrefs>) => void;
}

let singleton: DiffPrefsStore | null = null;

export function getDiffPrefsStore(): DiffPrefsStore {
  if (singleton !== null) {
    return singleton;
  }
  singleton = createRoot(() => {
    const [prefs, setPrefs] = createSignal<DiffPrefs>(loadDiffPrefs());
    onExternalSettingsReload(() => {
      setPrefs(loadDiffPrefs());
    });
    const update = (patch: Partial<DiffPrefs>): void => {
      const next = normalizePrefs({ ...prefs(), ...patch });
      setPrefs(next);
      saveZodPersisted(DIFF_PREFS_CONFIG, next);
    };
    return { prefs, update };
  });
  return singleton;
}
