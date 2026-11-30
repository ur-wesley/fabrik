import { afterEach, describe, expect, test } from 'bun:test';
import { STORAGE_HOTKEY_PREFS_KEY } from '../core/constants';
import { removeKey, writeString } from '../core/storage';
import { DEFAULT_HOTKEYS } from '../lib/hotkey-format';
import {
  defaultHotkeyPrefs,
  loadHotkeyPrefs,
  normalizeHotkeyPrefs,
  resetHotkeyPrefsStoreForTest,
  saveHotkeyPrefs,
  useHotkeyPrefs,
} from './hotkey-prefs';

describe('hotkey-prefs store', () => {
  afterEach(() => {
    resetHotkeyPrefsStoreForTest();
  });

  test('defaults, sparse overrides, persistence round-trip, and corrupt recovery', () => {
    resetHotkeyPrefsStoreForTest();
    const store = useHotkeyPrefs();
    expect(store.bindingFor('workspace.commandPalette')).toBe(
      DEFAULT_HOTKEYS['workspace.commandPalette'],
    );
    expect(store.customizedCount()).toBe(0);
    expect(store.isCustomized('workspace.commandPalette')).toBe(false);

    const setRes = store.setBinding('workspace.commandPalette', 'Ctrl+Alt+K');
    expect(setRes.ok).toBe(true);
    expect(setRes.normalized).toBe('Ctrl+Alt+K');
    expect(setRes.conflicts).toEqual([]);
    expect(store.bindingFor('workspace.commandPalette')).toBe('Ctrl+Alt+K');
    expect(store.isCustomized('workspace.commandPalette')).toBe(true);
    expect(store.customizedCount()).toBe(1);

    const persisted = loadHotkeyPrefs();
    expect(persisted.overrides['workspace.commandPalette']).toBe('Ctrl+Alt+K');

    // Setting back to default removes the override sparsely
    store.setBinding('workspace.commandPalette', 'Mod+K');
    expect(store.isCustomized('workspace.commandPalette')).toBe(false);
    expect(store.customizedCount()).toBe(0);
    expect(loadHotkeyPrefs()).toEqual(defaultHotkeyPrefs());

    // Corrupt JSON and invalid entries recover safely
    writeString(STORAGE_HOTKEY_PREFS_KEY, '{not-json');
    expect(loadHotkeyPrefs()).toEqual(defaultHotkeyPrefs());

    expect(
      normalizeHotkeyPrefs({
        overrides: {
          'unknown.action': 'Mod+X',
          'workspace.projectPicker': 'Control',
          'workspace.dropDrawer': '',
          'workspace.newRoot': 'Mod+N', // equals default, pruned
        },
      }),
    ).toEqual({
      overrides: {
        'workspace.dropDrawer': '',
      },
    });

    saveHotkeyPrefs({ overrides: { 'workspace.dropDrawer': 'Alt+D' } });
    expect(loadHotkeyPrefs().overrides['workspace.dropDrawer']).toBe('Alt+D');
    removeKey(STORAGE_HOTKEY_PREFS_KEY);
  });

  test('supports unbinding, conflict detection across global, chats, and built-in scopes, resetAction, and resetAll', () => {
    const store = useHotkeyPrefs();
    expect(store.overlapCount()).toBe(0);

    store.unbind('workspace.dropDrawer');
    expect(store.bindingFor('workspace.dropDrawer')).toBe('');
    expect(store.format('workspace.dropDrawer')).toBe('Unbound');
    expect(store.format('workspace.dropDrawer', { emptyAsBlank: true })).toBe('');
    expect(store.isCustomized('workspace.dropDrawer')).toBe(true);
    expect(store.overlapCount()).toBe(0);

    // Binding workspace.dropDrawer to Ctrl+P semantically overlaps Mod+P on workspace.projectPicker
    const conflictRes = store.setBinding('workspace.dropDrawer', 'Ctrl+P');
    expect(conflictRes.conflicts.map((c) => c.id)).toContain('workspace.projectPicker');
    expect(conflictRes.overlaps.some((o) => o.kind === 'action')).toBe(true);
    expect(store.overlapCount()).toBe(2);

    // Global overlaps with chats scope
    const chatConflict = store.findConflicts('Mod+B', 'workspace.dropDrawer');
    expect(chatConflict.map((c) => c.id)).toContain('workspace.toggleChatThreads');

    // Built-in overlaps (Mod+R, F5, Mod+W, Mod+C)
    expect(
      store.findOverlaps('Ctrl+R', 'workspace.dropDrawer').some((o) => o.kind === 'builtin'),
    ).toBe(true);
    expect(store.findOverlaps('F5', 'workspace.dropDrawer').some((o) => o.kind === 'builtin')).toBe(
      true,
    );
    expect(
      store.findOverlaps('Mod+W', 'workspace.dropDrawer').some((o) => o.kind === 'builtin'),
    ).toBe(true);
    expect(
      store.findOverlaps('Mod+C', 'workspace.dropDrawer').some((o) => o.kind === 'builtin'),
    ).toBe(true);

    store.resetAction('workspace.dropDrawer');
    expect(store.overlapCount()).toBe(0);
    expect(store.bindingFor('workspace.dropDrawer')).toBe(DEFAULT_HOTKEYS['workspace.dropDrawer']);
    expect(store.isCustomized('workspace.dropDrawer')).toBe(false);

    store.setBinding('nav.tasks', 'Alt+T');
    store.setBinding('search.focus', 'Ctrl+Shift+F');
    expect(store.customizedCount()).toBe(2);

    store.resetAll();
    expect(store.customizedCount()).toBe(0);
    expect(store.bindingFor('nav.tasks')).toBe(DEFAULT_HOTKEYS['nav.tasks']);
    expect(store.bindingFor('search.focus')).toBe(DEFAULT_HOTKEYS['search.focus']);
  });
});
