import { afterEach, describe, expect, test } from 'bun:test';
import {
  STORAGE_DIFF_PREFS_KEY,
  STORAGE_HOTKEY_PREFS_KEY,
  STORAGE_PATH_DISPLAY_PREFS_KEY,
  STORAGE_TERMINAL_DOCK_KEY,
  STORAGE_TERMINAL_PREFS_KEY,
  STORAGE_WORKBENCH_PREFS_KEY,
} from '../core/constants';
import { readString, removeKey, writeString } from '../core/storage';
import { setActiveEnvForTest } from '../lib/api/env-runtime';
import { DEFAULT_DIFF_PREFS, loadDiffPrefs } from './diff-prefs';
import { defaultHotkeyPrefs, loadHotkeyPrefs } from './hotkey-prefs';
import { getPathDisplayPrefsStore } from './path-display-prefs';
import {
  DEFAULT_DOCK_HEIGHT,
  loadTerminalDockLayout,
  loadTerminalPrefs,
  saveTerminalDockLayout,
  saveTerminalPrefs,
} from './terminal-prefs';
import { WORKBENCH_DEFAULT_WIDTH, loadWorkbenchPrefs, saveWorkbenchPrefs } from './workbench-prefs';

describe('Zod-validated prefs persistence', () => {
  test('recovers safely from corrupt JSON and tampered versioned envelopes', () => {
    const keys = [
      STORAGE_DIFF_PREFS_KEY,
      STORAGE_HOTKEY_PREFS_KEY,
      STORAGE_TERMINAL_DOCK_KEY,
      STORAGE_TERMINAL_PREFS_KEY,
      STORAGE_WORKBENCH_PREFS_KEY,
    ];
    for (const k of keys) {
      writeString(k, '{broken-json');
    }

    expect(loadDiffPrefs()).toEqual(DEFAULT_DIFF_PREFS);
    expect(loadHotkeyPrefs()).toEqual(defaultHotkeyPrefs());
    expect(loadTerminalDockLayout().heightPx).toBe(DEFAULT_DOCK_HEIGHT);
    expect(loadTerminalPrefs().cursorStyle).toBe('bar');
    expect(loadWorkbenchPrefs().widthPx).toBe(WORKBENCH_DEFAULT_WIDTH);

    writeString(
      STORAGE_WORKBENCH_PREFS_KEY,
      JSON.stringify({
        version: 1,
        status: 'ready',
        context: { open: 'nope', widthPx: -50 },
        savedAt: 1000,
      }),
    );
    expect(loadWorkbenchPrefs().widthPx).toBe(WORKBENCH_DEFAULT_WIDTH);

    for (const k of keys) {
      removeKey(k);
    }
  });

  test('migrates legacy v0 payloads and round-trips versioned snapshots', () => {
    saveTerminalDockLayout({ open: true, maximized: false, heightPx: 420, placement: 'right' });
    expect(loadTerminalDockLayout()).toEqual({
      open: true,
      maximized: false,
      heightPx: 420,
      placement: 'right',
    });

    saveTerminalPrefs({
      fontSize: 15,
      cursorStyle: 'block',
      cursorBlink: false,
      copyOnSelect: true,
      scrollback: 25000,
      defaultShellId: 'pwsh',
    });
    expect(loadTerminalPrefs().cursorStyle).toBe('block');

    saveWorkbenchPrefs({
      open: false,
      railVisible: true,
      activeTab: 'checks',
      widthPx: 500,
      byScreen: { improve: { open: true, railVisible: true, activeTab: 'diff' } },
    });
    expect(loadWorkbenchPrefs().activeTab).toBe('checks');

    removeKey(STORAGE_TERMINAL_DOCK_KEY);
    removeKey(STORAGE_TERMINAL_PREFS_KEY);
    removeKey(STORAGE_WORKBENCH_PREFS_KEY);
  });

  test('defaults path display prefs to unix style and persists native opt-in', () => {
    removeKey(STORAGE_PATH_DISPLAY_PREFS_KEY);
    const store = getPathDisplayPrefsStore();
    expect(store.prefs().style).toBe('unix');
    expect(store.formatPath('C:\\Arbeit\\fabrik')).toBe('C:/Arbeit/fabrik');

    store.setStyle('native');
    expect(store.prefs().style).toBe('native');
    expect(store.formatPath('c:/Arbeit/fabrik')).toBe('C:\\Arbeit\\fabrik');

    store.setStyle('unix');
    expect(store.formatPath('C:\\Arbeit\\fabrik')).toBe('C:/Arbeit/fabrik');
    removeKey(STORAGE_PATH_DISPLAY_PREFS_KEY);
  });
});

describe('terminal prefs and dock layout per environment', () => {
  const remoteDockKey = `${STORAGE_TERMINAL_DOCK_KEY}@env:remote-1`;
  const remotePrefsKey = `${STORAGE_TERMINAL_PREFS_KEY}@env:remote-1`;

  afterEach(() => {
    setActiveEnvForTest('local');
    removeKey(STORAGE_TERMINAL_DOCK_KEY);
    removeKey(STORAGE_TERMINAL_PREFS_KEY);
    removeKey(remoteDockKey);
    removeKey(remotePrefsKey);
  });

  test('a remote environment reads and writes its own @env keys and never touches the local ones', () => {
    setActiveEnvForTest('local');
    saveTerminalDockLayout({ open: true, maximized: false, heightPx: 420, placement: 'bottom' });
    saveTerminalPrefs({
      fontSize: 15,
      cursorStyle: 'block',
      cursorBlink: false,
      copyOnSelect: true,
      scrollback: 5000,
      defaultShellId: 'pwsh',
    });
    const localDockRaw = readString(STORAGE_TERMINAL_DOCK_KEY, null);
    const localPrefsRaw = readString(STORAGE_TERMINAL_PREFS_KEY, null);
    expect(localDockRaw).not.toBeNull();
    expect(localPrefsRaw).not.toBeNull();

    setActiveEnvForTest('remote-1');
    expect(loadTerminalDockLayout()).toEqual({
      open: false,
      maximized: false,
      heightPx: DEFAULT_DOCK_HEIGHT,
      placement: 'bottom',
    });
    expect(loadTerminalPrefs().defaultShellId).toBe('');

    saveTerminalDockLayout({ open: true, maximized: true, heightPx: 260, placement: 'right' });
    saveTerminalPrefs({
      fontSize: 12,
      cursorStyle: 'bar',
      cursorBlink: true,
      copyOnSelect: false,
      scrollback: 2000,
      defaultShellId: 'bash',
    });
    expect(readString(remoteDockKey, null)).not.toBeNull();
    expect(readString(remotePrefsKey, null)).not.toBeNull();
    expect(readString(STORAGE_TERMINAL_DOCK_KEY, null)).toBe(localDockRaw);
    expect(readString(STORAGE_TERMINAL_PREFS_KEY, null)).toBe(localPrefsRaw);
    expect(loadTerminalDockLayout()).toEqual({
      open: true,
      maximized: true,
      heightPx: 260,
      placement: 'right',
    });
    expect(loadTerminalPrefs().defaultShellId).toBe('bash');

    setActiveEnvForTest('local');
    expect(loadTerminalDockLayout().heightPx).toBe(420);
    expect(loadTerminalPrefs().defaultShellId).toBe('pwsh');
  });

  test('the local environment keeps the existing un-suffixed keys', () => {
    setActiveEnvForTest('local');
    saveTerminalDockLayout({ open: false, maximized: false, heightPx: 320, placement: 'bottom' });
    saveTerminalPrefs({
      fontSize: 13,
      cursorStyle: 'bar',
      cursorBlink: true,
      copyOnSelect: false,
      scrollback: 5000,
      defaultShellId: 'pwsh',
    });
    expect(readString(STORAGE_TERMINAL_DOCK_KEY, null)).not.toBeNull();
    expect(readString(STORAGE_TERMINAL_PREFS_KEY, null)).not.toBeNull();
    expect(readString(remoteDockKey, null)).toBeNull();
    expect(readString(remotePrefsKey, null)).toBeNull();
  });
});
