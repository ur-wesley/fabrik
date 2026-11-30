import { afterEach, describe, expect, test } from 'bun:test';
import { createRoot } from 'solid-js';
import { resetHotkeyPrefsStoreForTest, useHotkeyPrefs } from '../stores/hotkey-prefs';
import type { Screen } from '../types/workspace';
import { createAppHotkey, markHotkeyEventConsumed, setHotkeyRecording } from './hotkeys';
import { createNavigationHotkeys } from './navigation-hotkeys';

function pressCombo(
  keys: readonly {
    readonly key: string;
    readonly code?: string;
    readonly ctrlKey?: boolean;
    readonly shiftKey?: boolean;
    readonly altKey?: boolean;
    readonly metaKey?: boolean;
  }[],
): KeyboardEvent | null {
  let lastEvent: KeyboardEvent | null = null;
  for (const spec of keys) {
    const ev = new KeyboardEvent('keydown', {
      key: spec.key,
      code: spec.code ?? '',
      ctrlKey: spec.ctrlKey ?? false,
      shiftKey: spec.shiftKey ?? false,
      altKey: spec.altKey ?? false,
      metaKey: spec.metaKey ?? false,
      bubbles: true,
      cancelable: true,
    });
    window.dispatchEvent(ev);
    lastEvent = ev;
  }
  for (let i = keys.length - 1; i >= 0; i -= 1) {
    const spec = keys[i];
    if (spec !== undefined) {
      window.dispatchEvent(
        new KeyboardEvent('keyup', {
          key: spec.key,
          code: spec.code ?? '',
          bubbles: true,
          cancelable: true,
        }),
      );
    }
  }
  window.dispatchEvent(new window.Event('blur'));
  return lastEvent;
}

function pressKey(key: string): KeyboardEvent {
  const ev = new KeyboardEvent('keydown', {
    key,
    bubbles: true,
    cancelable: true,
  });
  window.dispatchEvent(ev);
  window.dispatchEvent(
    new KeyboardEvent('keyup', {
      key,
      bubbles: true,
      cancelable: true,
    }),
  );
  window.dispatchEvent(new window.Event('blur'));
  return ev;
}

describe('hotkeys runtime engine', () => {
  afterEach(() => {
    setHotkeyRecording(false);
    resetHotkeyPrefsStoreForTest();
    window.dispatchEvent(new window.Event('blur'));
  });

  test('reacts to live rebinding and unbinding', async () => {
    const store = useHotkeyPrefs();
    let count = 0;
    const dispose = createRoot((d) => {
      createAppHotkey('workspace.dropDrawer', () => {
        count += 1;
      });
      return d;
    });

    try {
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'd', code: 'KeyD', ctrlKey: true },
      ]);
      expect(count).toBe(1);

      store.setBinding('workspace.dropDrawer', 'Alt+Shift+D');
      await Promise.resolve();

      // Old chord no longer fires
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'd', code: 'KeyD', ctrlKey: true },
      ]);
      expect(count).toBe(1);

      // New chord fires
      pressCombo([
        { key: 'Alt', altKey: true },
        { key: 'Shift', altKey: true, shiftKey: true },
        { key: 'D', code: 'KeyD', altKey: true, shiftKey: true },
      ]);
      expect(count).toBe(2);

      // Unbinding disables firing
      store.unbind('workspace.dropDrawer');
      await Promise.resolve();
      pressCombo([
        { key: 'Alt', altKey: true },
        { key: 'Shift', altKey: true, shiftKey: true },
        { key: 'D', code: 'KeyD', altKey: true, shiftKey: true },
      ]);
      expect(count).toBe(2);
    } finally {
      dispose();
    }
  });

  test('supports navigation sequences, switching nav action to a chord and back, and custom sequences', async () => {
    const store = useHotkeyPrefs();
    const screens: Screen[] = [];
    const dispose = createRoot((d) => {
      createNavigationHotkeys(
        (s) => screens.push(s),
        () => false,
      );
      return d;
    });

    try {
      pressKey('g');
      pressKey('t');
      expect(screens).toEqual(['tasks']);

      // Rebind nav.tasks from sequence `g t` to chord `Alt+5`
      store.setBinding('nav.tasks', 'Alt+5');
      await Promise.resolve();

      pressKey('g');
      pressKey('t');
      expect(screens).toEqual(['tasks']);

      pressCombo([
        { key: 'Alt', altKey: true },
        { key: '5', code: 'Digit5', altKey: true },
      ]);
      expect(screens).toEqual(['tasks', 'tasks']);

      // Rebind nav.memory to custom sequence `v m`
      store.setBinding('nav.memory', 'v m');
      await Promise.resolve();

      pressKey('v');
      pressKey('m');
      expect(screens).toEqual(['tasks', 'tasks', 'memory']);

      // Reset back to `g t`
      store.resetAction('nav.tasks');
      await Promise.resolve();
      pressKey('g');
      pressKey('t');
      expect(screens).toEqual(['tasks', 'tasks', 'memory', 'tasks']);
    } finally {
      dispose();
    }
  });

  test('suppresses all hotkeys while recording and ignores consumed events', () => {
    let fired = 0;
    const dispose = createRoot((d) => {
      createAppHotkey('workspace.commandPalette', () => {
        fired += 1;
      });
      return d;
    });

    try {
      setHotkeyRecording(true);
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'k', code: 'KeyK', ctrlKey: true },
      ]);
      expect(fired).toBe(0);

      setHotkeyRecording(false);
      const ev = new KeyboardEvent('keydown', {
        key: 'k',
        code: 'KeyK',
        ctrlKey: true,
        bubbles: true,
        cancelable: true,
      });
      markHotkeyEventConsumed(ev);
      window.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Control', ctrlKey: true, bubbles: true }),
      );
      window.dispatchEvent(ev);
      window.dispatchEvent(new window.Event('blur'));
      expect(fired).toBe(0);

      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'k', code: 'KeyK', ctrlKey: true },
      ]);
      expect(fired).toBe(1);
    } finally {
      dispose();
    }
  });
});
