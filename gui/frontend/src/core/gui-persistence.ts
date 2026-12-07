import { Events } from '@wailsio/runtime';
// Imported from the gui-state module directly: the `../lib/api` barrel drags in the mocks and
// `@tanstack/solid-query` module graph before first render.
import {
  createDefaultUserSettings,
  GUI_EVENT_SETTINGS_CHANGED,
  guiStateApi,
  type UserSettings,
} from '../lib/api/gui-state';
import {
  applyEntryToSettings,
  parseUserSettingsPayload,
  populateCacheFromSettings,
  resetSettingKeyToDefault,
  SETTINGS_KEYS,
} from './gui-persistence-mapping';

const LEGACY_EXACT_KEYS: ReadonlySet<string> = new Set([
  'canvas-rail-width',
  'canvas_acp_cancelled_ids',
  'improve-split',
  'tracker-split-2col',
  'tracker-queue-vertical',
  'diff-tree-split',
  'workbench-files-split',
]);

const LEGACY_PREFIXES: readonly string[] = ['fabrik.', 'fabrik:', 'terminal-split-'];

function isLegacyLocalStorageKey(key: string): boolean {
  if (LEGACY_EXACT_KEYS.has(key)) {
    return true;
  }
  return LEGACY_PREFIXES.some((prefix) => key.startsWith(prefix));
}

const cache = new Map<string, string>();
let hydrated = false;
let currentSettings: UserSettings = createDefaultUserSettings();
let settingsPath = '';
let dataDir = '';
let settingsDirty = false;
const pendingUpserts = new Map<string, string>();
const pendingDeletes = new Set<string>();
let flushTimer: ReturnType<typeof setTimeout> | undefined;
let unloadBound = false;
let eventsBound = false;
const externalListeners = new Set<() => void>();

function collectLegacyLocalStorage(): {
  readonly keysToClear: string[];
  readonly settings: UserSettings | null;
  readonly stateEntries: Record<string, string>;
} {
  if (typeof window === 'undefined' || typeof window.localStorage === 'undefined') {
    return { keysToClear: [], settings: null, stateEntries: {} };
  }
  try {
    const keysToClear: string[] = [];
    const stateEntries: Record<string, string> = {};
    let importedSettings = structuredClone(currentSettings);
    let hasSettings = false;
    for (let i = 0; i < window.localStorage.length; i += 1) {
      const k = window.localStorage.key(i);
      if (k === null || !isLegacyLocalStorageKey(k)) {
        continue;
      }
      const val = window.localStorage.getItem(k);
      if (val === null) {
        continue;
      }
      keysToClear.push(k);
      if (SETTINGS_KEYS.has(k)) {
        importedSettings = applyEntryToSettings(importedSettings, k, val);
        hasSettings = true;
      } else {
        stateEntries[k] = val;
      }
    }
    return {
      keysToClear,
      settings: hasSettings ? importedSettings : null,
      stateEntries,
    };
  } catch {
    return { keysToClear: [], settings: null, stateEntries: {} };
  }
}

function clearLegacyKeys(keys: readonly string[]): void {
  if (typeof window === 'undefined' || typeof window.localStorage === 'undefined') {
    return;
  }
  for (const k of keys) {
    try {
      window.localStorage.removeItem(k);
    } catch {
      // Ignore storage access errors during cleanup.
    }
  }
}

export async function flushGuiPersistence(): Promise<void> {
  if (flushTimer !== undefined) {
    clearTimeout(flushTimer);
    flushTimer = undefined;
  }
  if (!hydrated) {
    return;
  }
  const tasks: Promise<unknown>[] = [];
  if (settingsDirty) {
    settingsDirty = false;
    const snapshot = structuredClone(currentSettings);
    tasks.push(
      (async () => {
        await guiStateApi.guiSaveSettings(snapshot);
      })(),
    );
  }
  if (pendingUpserts.size > 0) {
    const entries = Object.fromEntries(pendingUpserts.entries());
    pendingUpserts.clear();
    tasks.push(
      (async () => {
        await guiStateApi.guiSetStateEntries(entries);
      })(),
    );
  }
  if (pendingDeletes.size > 0) {
    const keys = [...pendingDeletes];
    pendingDeletes.clear();
    tasks.push(
      (async () => {
        await guiStateApi.guiDeleteStateKeys(keys);
      })(),
    );
  }
  await Promise.all(tasks);
}

function scheduleFlush(): void {
  if (flushTimer !== undefined) {
    return;
  }
  flushTimer = setTimeout(() => {
    flushTimer = undefined;
    void flushGuiPersistence();
  }, 150);
}

function bindLifecycleHooks(): void {
  if (!unloadBound && typeof window !== 'undefined') {
    unloadBound = true;
    const flushSync = (): void => {
      void flushGuiPersistence();
    };
    window.addEventListener('pagehide', flushSync);
    window.addEventListener('beforeunload', flushSync);
  }
  if (!eventsBound) {
    eventsBound = true;
    try {
      Events.On(GUI_EVENT_SETTINGS_CHANGED, (ev) => {
        const payload: unknown = Array.isArray(ev.data) ? ev.data[0] : ev.data;
        const parsed = parseUserSettingsPayload(payload);
        if (parsed === null) {
          return;
        }
        currentSettings = parsed;
        populateCacheFromSettings(cache, currentSettings);
        for (const listener of externalListeners) {
          listener();
        }
      });
    } catch {
      /* vite dev without Wails runtime */
    }
  }
}

/** Hydrates settings.toml + SQLite gui_state before first render. */
export async function hydrateGuiPersistence(): Promise<void> {
  bindLifecycleHooks();
  const res = await guiStateApi.guiBootstrap();
  if (res.isErr()) {
    hydrated = true;
    return;
  }
  let boot = res.value;
  currentSettings = boot.settings;
  settingsPath = boot.settings_path;
  dataDir = boot.data_dir;

  if (!boot.initialized) {
    const legacy = collectLegacyLocalStorage();
    if (legacy.settings !== null || Object.keys(legacy.stateEntries).length > 0) {
      const imp = await guiStateApi.guiImportLegacy({
        settings: legacy.settings ?? undefined,
        state_entries: legacy.stateEntries,
      });
      if (imp.isOk()) {
        boot = imp.value;
        currentSettings = boot.settings;
        settingsPath = boot.settings_path;
        dataDir = boot.data_dir;
        clearLegacyKeys(legacy.keysToClear);
      }
    }
  }

  cache.clear();
  for (const [k, v] of Object.entries(boot.state_entries ?? {})) {
    if (typeof v === 'string') {
      cache.set(k, v);
    }
  }
  populateCacheFromSettings(cache, currentSettings);
  hydrated = true;
}

export function isGuiPersistenceHydrated(): boolean {
  return hydrated;
}

export function readCachedString(key: string): string | null {
  return cache.get(key) ?? null;
}

export function writeCachedString(key: string, value: string): void {
  if (cache.get(key) === value) {
    // Same value already cached: no dirty mark, no pending upsert, no 150ms flush timer.
    return;
  }
  cache.set(key, value);
  if (SETTINGS_KEYS.has(key)) {
    currentSettings = applyEntryToSettings(currentSettings, key, value);
    settingsDirty = true;
  } else {
    pendingDeletes.delete(key);
    pendingUpserts.set(key, value);
  }
  scheduleFlush();
}

export function removeCachedKey(key: string): void {
  cache.delete(key);
  if (SETTINGS_KEYS.has(key)) {
    currentSettings = resetSettingKeyToDefault(currentSettings, key);
    populateCacheFromSettings(cache, currentSettings);
    settingsDirty = true;
  } else {
    pendingUpserts.delete(key);
    pendingDeletes.add(key);
  }
  scheduleFlush();
}

export function onExternalSettingsReload(listener: () => void): () => void {
  externalListeners.add(listener);
  return () => {
    externalListeners.delete(listener);
  };
}

export function getGuiPathsInfo(): { readonly settingsPath: string; readonly dataDir: string } {
  return { settingsPath, dataDir };
}

export function resetGuiPersistenceForTest(): void {
  if (flushTimer !== undefined) {
    clearTimeout(flushTimer);
    flushTimer = undefined;
  }
  cache.clear();
  pendingUpserts.clear();
  pendingDeletes.clear();
  settingsDirty = false;
  hydrated = false;
  currentSettings = createDefaultUserSettings();
  settingsPath = '';
  dataDir = '';
  externalListeners.clear();
}
