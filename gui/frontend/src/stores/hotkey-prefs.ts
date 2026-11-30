import { createRoot, createSignal } from 'solid-js';
import { z } from 'zod';
import { STORAGE_HOTKEY_PREFS_KEY } from '../core/constants';
import { onExternalSettingsReload } from '../core/gui-persistence';
import { removeKey } from '../core/storage';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';
import {
  BUILTIN_HOTKEYS,
  DEFAULT_HOTKEYS,
  HOTKEY_DEFINITIONS,
  HOTKEY_DEFINITION_MAP,
  formatHotkeyLabel,
  hotkeysOverlap,
  isHotkeyActionId,
  normalizeHotkey,
  scopesOverlap,
  type BuiltinHotkeyEntry,
  type HotkeyActionId,
  type HotkeyDefinition,
} from '../lib/hotkey-format';

export interface HotkeyPrefs {
  readonly overrides: Readonly<Partial<Record<HotkeyActionId, string>>>;
}

const HotkeyPrefsSchema = z.object({
  overrides: z.record(z.string(), z.string()),
});

const LegacyHotkeyPrefsSchema = z.object({
  overrides: z.record(z.string(), z.unknown()).optional(),
});

const HOTKEY_PREFS_CONFIG: PersistenceConfig<'ready', HotkeyPrefs> = {
  storageKey: STORAGE_HOTKEY_PREFS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: HotkeyPrefsSchema,
};

export function defaultHotkeyPrefs(): HotkeyPrefs {
  return { overrides: {} };
}

export function normalizeHotkeyPrefs(raw: unknown): HotkeyPrefs {
  const parsed = LegacyHotkeyPrefsSchema.safeParse(raw);
  if (!parsed.success || parsed.data.overrides === undefined) {
    return defaultHotkeyPrefs();
  }
  const clean: Partial<Record<HotkeyActionId, string>> = {};
  for (const [id, value] of Object.entries(parsed.data.overrides)) {
    if (!isHotkeyActionId(id) || typeof value !== 'string') {
      continue;
    }
    const normalized = normalizeHotkey(value);
    if (normalized === null) {
      continue;
    }
    if (normalized === DEFAULT_HOTKEYS[id]) {
      continue;
    }
    clean[id] = normalized;
  }
  return { overrides: clean };
}

export function loadHotkeyPrefs(): HotkeyPrefs {
  const loaded = loadZodPersistedOrLegacy({
    config: HOTKEY_PREFS_CONFIG,
    fallback: defaultHotkeyPrefs,
    parseLegacy: (rawJson) => {
      const parsed = LegacyHotkeyPrefsSchema.safeParse(rawJson);
      return parsed.success ? normalizeHotkeyPrefs(parsed.data) : null;
    },
  });
  return normalizeHotkeyPrefs(loaded);
}

export function saveHotkeyPrefs(prefs: HotkeyPrefs): void {
  saveZodPersisted(HOTKEY_PREFS_CONFIG, normalizeHotkeyPrefs(prefs));
}

export type HotkeyOverlap =
  | { readonly kind: 'action'; readonly action: HotkeyDefinition }
  | { readonly kind: 'builtin'; readonly builtin: BuiltinHotkeyEntry };

export interface SetHotkeyBindingResult {
  readonly ok: boolean;
  readonly normalized?: string;
  readonly error?: string;
  readonly conflicts: readonly HotkeyDefinition[];
  readonly overlaps: readonly HotkeyOverlap[];
}

export interface HotkeyPrefsStore {
  readonly prefs: () => HotkeyPrefs;
  readonly bindingFor: (id: HotkeyActionId) => string;
  readonly format: (
    id: HotkeyActionId,
    opts?: { readonly compact?: boolean; readonly emptyAsBlank?: boolean },
  ) => string;
  readonly isCustomized: (id: HotkeyActionId) => boolean;
  readonly customizedCount: () => number;
  readonly findConflicts: (
    binding: string,
    excludeId?: HotkeyActionId,
  ) => readonly HotkeyDefinition[];
  readonly findOverlaps: (binding: string, excludeId?: HotkeyActionId) => readonly HotkeyOverlap[];
  readonly overlapCount: () => number;
  readonly setBinding: (id: HotkeyActionId, binding: string) => SetHotkeyBindingResult;
  readonly unbind: (id: HotkeyActionId) => void;
  readonly resetAction: (id: HotkeyActionId) => void;
  readonly resetAll: () => void;
}

function resolveBinding(prefs: HotkeyPrefs, id: HotkeyActionId): string {
  const override = prefs.overrides[id];
  return override !== undefined ? override : DEFAULT_HOTKEYS[id];
}

function findConflictsInPrefs(
  prefs: HotkeyPrefs,
  binding: string,
  excludeId?: HotkeyActionId,
): readonly HotkeyDefinition[] {
  const normalized = normalizeHotkey(binding);
  if (normalized === null || normalized === '') {
    return [];
  }
  const targetScope = excludeId !== undefined ? HOTKEY_DEFINITION_MAP[excludeId].scope : 'global';
  const out: HotkeyDefinition[] = [];
  for (const def of HOTKEY_DEFINITIONS) {
    if (def.id === excludeId) {
      continue;
    }
    if (!scopesOverlap(targetScope, def.scope)) {
      continue;
    }
    if (hotkeysOverlap(resolveBinding(prefs, def.id), normalized)) {
      out.push(def);
    }
  }
  return out;
}

function findOverlapsInPrefs(
  prefs: HotkeyPrefs,
  binding: string,
  excludeId?: HotkeyActionId,
): readonly HotkeyOverlap[] {
  const normalized = normalizeHotkey(binding);
  if (normalized === null || normalized === '') {
    return [];
  }
  const out: HotkeyOverlap[] = findConflictsInPrefs(prefs, normalized, excludeId).map((action) => ({
    kind: 'action' as const,
    action,
  }));
  const seenBuiltins = new Set<string>();
  for (const builtin of BUILTIN_HOTKEYS) {
    if (seenBuiltins.has(builtin.label)) {
      continue;
    }
    if (hotkeysOverlap(builtin.binding, normalized)) {
      seenBuiltins.add(builtin.label);
      out.push({ kind: 'builtin', builtin });
    }
  }
  return out;
}

function createHotkeyPrefsStoreInner(): {
  readonly store: HotkeyPrefsStore;
  readonly resetForTest: () => void;
} {
  const [prefs, setPrefs] = createSignal<HotkeyPrefs>(loadHotkeyPrefs());
  onExternalSettingsReload(() => {
    setPrefs(loadHotkeyPrefs());
  });

  const commit = (updater: (prev: HotkeyPrefs) => HotkeyPrefs): void => {
    setPrefs((prev) => {
      const next = normalizeHotkeyPrefs(updater(prev));
      saveHotkeyPrefs(next);
      return next;
    });
  };

  const store: HotkeyPrefsStore = {
    prefs,
    bindingFor: (id) => resolveBinding(prefs(), id),
    format: (id, opts) => formatHotkeyLabel(resolveBinding(prefs(), id), opts),
    isCustomized: (id) => Object.prototype.hasOwnProperty.call(prefs().overrides, id),
    customizedCount: () => Object.keys(prefs().overrides).length,
    findConflicts: (binding, excludeId) => findConflictsInPrefs(prefs(), binding, excludeId),
    findOverlaps: (binding, excludeId) => findOverlapsInPrefs(prefs(), binding, excludeId),
    overlapCount: () => {
      const current = prefs();
      let count = 0;
      for (const def of HOTKEY_DEFINITIONS) {
        const binding = resolveBinding(current, def.id);
        if (binding !== '' && findOverlapsInPrefs(current, binding, def.id).length > 0) {
          count += 1;
        }
      }
      return count;
    },
    setBinding: (id, binding) => {
      const normalized = normalizeHotkey(binding);
      if (normalized === null) {
        return { ok: false, error: 'Invalid shortcut binding.', conflicts: [], overlaps: [] };
      }
      const conflicts = findConflictsInPrefs(prefs(), normalized, id);
      const overlaps = findOverlapsInPrefs(prefs(), normalized, id);
      commit((prev) => {
        const nextOverrides: Partial<Record<HotkeyActionId, string>> = { ...prev.overrides };
        if (normalized === DEFAULT_HOTKEYS[id]) {
          delete nextOverrides[id];
        } else {
          nextOverrides[id] = normalized;
        }
        return { overrides: nextOverrides };
      });
      return { ok: true, normalized, conflicts, overlaps };
    },
    unbind: (id) => {
      commit((prev) => ({
        overrides: { ...prev.overrides, [id]: '' },
      }));
    },
    resetAction: (id) => {
      commit((prev) => {
        const nextOverrides: Partial<Record<HotkeyActionId, string>> = { ...prev.overrides };
        delete nextOverrides[id];
        return { overrides: nextOverrides };
      });
    },
    resetAll: () => {
      const empty = defaultHotkeyPrefs();
      saveHotkeyPrefs(empty);
      setPrefs(empty);
    },
  };

  const resetForTest = (): void => {
    removeKey(STORAGE_HOTKEY_PREFS_KEY);
    setPrefs(defaultHotkeyPrefs());
  };

  return { store, resetForTest };
}

let cachedBundle: {
  readonly store: HotkeyPrefsStore;
  readonly resetForTest: () => void;
} | null = null;

function ensureBundle() {
  if (cachedBundle === null) {
    cachedBundle = createRoot(() => createHotkeyPrefsStoreInner());
  }
  return cachedBundle;
}

export function useHotkeyPrefs(): HotkeyPrefsStore {
  return ensureBundle().store;
}

export function getHotkeyPrefsStore(): HotkeyPrefsStore {
  return ensureBundle().store;
}

export function resetHotkeyPrefsStoreForTest(): void {
  removeKey(STORAGE_HOTKEY_PREFS_KEY);
  if (cachedBundle !== null) {
    cachedBundle.resetForTest();
  }
}
