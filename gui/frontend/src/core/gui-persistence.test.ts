import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import {
  createDefaultUserSettings,
  guiStateApi,
  type GuiBootstrapPayload,
} from '../lib/api/gui-state';
import {
  STORAGE_ACTIVE_SCREEN_KEY,
  STORAGE_APPEARANCE_PREFS_KEY,
  STORAGE_EDITOR_PREFS_KEY,
  STORAGE_THEME_PREF_KEY,
  STORAGE_WORKSPACE_KEY,
} from './constants';
import {
  applyEntryToSettings,
  populateCacheFromSettings,
  resetSettingKeyToDefault,
} from './gui-persistence-mapping';
import {
  flushGuiPersistence,
  hydrateGuiPersistence,
  isGuiPersistenceHydrated,
  resetGuiPersistenceForTest,
} from './gui-persistence';
import { readString, writeString } from './storage';

function ok<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

describe('gui-persistence (settings.toml + SQLite gui_state, zero runtime localStorage)', () => {
  beforeEach(() => {
    resetGuiPersistenceForTest();
    window.localStorage.clear();
  });

  afterEach(() => {
    resetGuiPersistenceForTest();
    window.localStorage.clear();
  });

  it('migrates legacy localStorage keys once, clears them, and routes writes to settings vs gui_state', async () => {
    window.localStorage.setItem(STORAGE_THEME_PREF_KEY, 'dark');
    window.localStorage.setItem(STORAGE_ACTIVE_SCREEN_KEY, 'tasks');

    const savedSettingsCalls: unknown[] = [];
    const setStateCalls: Record<string, string>[] = [];

    const defSettings = createDefaultUserSettings();
    const bootSpy = spyOn(guiStateApi, 'guiBootstrap').mockImplementation(() =>
      ok<GuiBootstrapPayload>({
        settings: defSettings,
        settings_path: 'C:\\Users\\test\\AppData\\Roaming\\io.w4y.fabrik\\settings.toml',
        data_dir: 'C:\\Users\\test\\AppData\\Roaming\\io.w4y.fabrik',
        state_entries: {},
        initialized: false,
      }),
    );
    const importSpy = spyOn(guiStateApi, 'guiImportLegacy').mockImplementation((payload) => {
      const merged = payload.settings ?? defSettings;
      const cleanEntries: Record<string, string> = {};
      for (const [k, v] of Object.entries(payload.state_entries ?? {})) {
        if (typeof v === 'string') {
          cleanEntries[k] = v;
        }
      }
      return ok<GuiBootstrapPayload>({
        settings: merged,
        settings_path: 'C:\\Users\\test\\AppData\\Roaming\\io.w4y.fabrik\\settings.toml',
        data_dir: 'C:\\Users\\test\\AppData\\Roaming\\io.w4y.fabrik',
        state_entries: cleanEntries,
        initialized: true,
      });
    });
    const saveSettingsSpy = spyOn(guiStateApi, 'guiSaveSettings').mockImplementation((next) => {
      savedSettingsCalls.push(next);
      return ok(next);
    });
    const setStateSpy = spyOn(guiStateApi, 'guiSetStateEntries').mockImplementation((entries) => {
      setStateCalls.push({ ...entries });
      return ok(undefined);
    });

    try {
      await hydrateGuiPersistence();
      expect(isGuiPersistenceHydrated()).toBe(true);
      expect(importSpy).toHaveBeenCalledTimes(1);
      expect(window.localStorage.getItem(STORAGE_THEME_PREF_KEY)).toBeNull();
      expect(window.localStorage.getItem(STORAGE_ACTIVE_SCREEN_KEY)).toBeNull();
      expect(readString(STORAGE_THEME_PREF_KEY)).toBe('dark');
      expect(readString(STORAGE_ACTIVE_SCREEN_KEY)).toBe('tasks');

      writeString(
        STORAGE_EDITOR_PREFS_KEY,
        JSON.stringify({
          version: 1,
          status: 'ready',
          context: { preset: 'vscode', customCommand: '' },
          savedAt: 1,
        }),
      );
      writeString(
        STORAGE_WORKSPACE_KEY,
        JSON.stringify({
          version: 1,
          status: 'ready',
          context: {
            recents: ['C:\\repo\\a'],
            openTabs: ['C:\\repo\\a'],
            selectedTab: 'C:\\repo\\a',
            collapsedLanes: [],
            memFilterProject: true,
          },
          savedAt: 1,
        }),
      );

      await flushGuiPersistence();
      expect(savedSettingsCalls.length).toBe(1);
      expect(setStateCalls.length).toBe(1);
      expect(setStateCalls[0]?.[STORAGE_WORKSPACE_KEY]).toContain('C:\\\\repo\\\\a');
      expect(window.localStorage.length).toBe(0);
    } finally {
      bootSpy.mockRestore();
      importSpy.mockRestore();
      saveSettingsSpy.mockRestore();
      setStateSpy.mockRestore();
    }
  });

  it('round-trips appearance prefs into UserSettings.appearance without clobbering theme', () => {
    const base = createDefaultUserSettings();
    base.appearance.theme = 'dark';

    const cache = new Map<string, string>();
    populateCacheFromSettings(cache, base);
    const raw = cache.get(STORAGE_APPEARANCE_PREFS_KEY);
    expect(raw).toBeDefined();
    const envelope = JSON.parse(raw ?? '{}') as {
      version: number;
      context: { accent: string; ditherStrength: number };
    };
    expect(envelope.version).toBe(1);
    expect(envelope.context.accent).toBe('cobalt');
    expect(envelope.context.ditherStrength).toBe(0.35);

    const entered = applyEntryToSettings(
      base,
      STORAGE_APPEARANCE_PREFS_KEY,
      JSON.stringify({
        version: 1,
        status: 'ready',
        context: {
          accent: 'emerald',
          dither: 'bayer',
          ditherStrength: 0.5,
          reduceTransparency: true,
          reduceMotion: 'reduce',
          ligatures: false,
          density: 'compact',
        },
        savedAt: 1,
      }),
    );
    expect(entered.appearance).toEqual({
      theme: 'dark',
      accent: 'emerald',
      dither: 'bayer',
      dither_strength: 0.5,
      reduce_transparency: true,
      reduce_motion: 'reduce',
      ligatures: false,
      density: 'compact',
    });

    const resetTheme = resetSettingKeyToDefault(entered, STORAGE_THEME_PREF_KEY);
    expect(resetTheme.appearance.theme).toBe('system');
    expect(resetTheme.appearance.accent).toBe('emerald');
    expect(resetTheme.appearance.dither).toBe('bayer');
    expect(resetTheme.appearance.density).toBe('compact');

    const resetAppearance = resetSettingKeyToDefault(entered, STORAGE_APPEARANCE_PREFS_KEY);
    expect(resetAppearance.appearance.theme).toBe('dark');
    expect(resetAppearance.appearance.accent).toBe('cobalt');
    expect(resetAppearance.appearance.dither).toBe('off');
    expect(resetAppearance.appearance.dither_strength).toBe(0.35);
    expect(resetAppearance.appearance.reduce_transparency).toBe(false);
    expect(resetAppearance.appearance.reduce_motion).toBe('system');
    expect(resetAppearance.appearance.ligatures).toBe(true);
    expect(resetAppearance.appearance.density).toBe('default');
  });
});
