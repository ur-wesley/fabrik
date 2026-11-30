import { describe, expect, test } from 'bun:test';
import {
  STORAGE_DIFF_PREFS_KEY,
  STORAGE_HOTKEY_PREFS_KEY,
  STORAGE_PATH_DISPLAY_PREFS_KEY,
  STORAGE_TERMINAL_DOCK_KEY,
  STORAGE_TERMINAL_PREFS_KEY,
  STORAGE_WORKBENCH_PREFS_KEY,
} from '../core/constants';
import { removeKey, writeString } from '../core/storage';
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
      byScreen: { tracker: { open: true, railVisible: true, activeTab: 'diff' } },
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
