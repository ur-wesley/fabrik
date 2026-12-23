import { afterEach, describe, expect, test } from 'bun:test';
import { createRoot } from 'solid-js';
import { setIdeasMapActive } from '../stores/ideas-focus';
import { resetHotkeyPrefsStoreForTest, useHotkeyPrefs } from '../stores/hotkey-prefs';
import type { Screen } from '../types/workspace';
import { createAppHotkey } from './hotkeys';
import { createNavigationHotkeys } from './navigation-hotkeys';

function pressKey(key: string): void {
  const target = document.body;
  target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
  target.dispatchEvent(new KeyboardEvent('keyup', { key, bubbles: true, cancelable: true }));
  window.dispatchEvent(new window.Event('blur'));
}

function pressAltDigit(digit: string): void {
  const spec = { key: digit, code: `Digit${digit}`, altKey: true };
  window.dispatchEvent(
    new KeyboardEvent('keydown', { ...spec, altKey: true, bubbles: true, cancelable: true }),
  );
  window.dispatchEvent(new KeyboardEvent('keyup', { ...spec, bubbles: true, cancelable: true }));
  window.dispatchEvent(new window.Event('blur'));
}

describe('navigation hotkeys on the Ideas map', () => {
  afterEach(() => {
    setIdeasMapActive(false);
    resetHotkeyPrefsStoreForTest();
  });

  test('ignores g sequences and / while the map is active, keeps custom chords', async () => {
    const store = useHotkeyPrefs();
    const screens: Screen[] = [];
    let quickFocus = 0;
    const dispose = createRoot((d) => {
      createAppHotkey(
        'search.quickFocus',
        () => {
          quickFocus += 1;
        },
        { preventDefault: false, allowInEditable: false },
      );
      createNavigationHotkeys(
        (screen) => screens.push(screen),
        () => false,
      );
      return d;
    });

    try {
      pressKey('g');
      pressKey('t');
      expect(screens).toEqual(['tasks']);

      setIdeasMapActive(true);
      pressKey('g');
      pressKey('t');
      expect(screens).toEqual(['tasks']);

      pressKey('/');
      expect(quickFocus).toBe(0);

      store.setBinding('nav.graph', 'Alt+5');
      await Promise.resolve();
      pressAltDigit('5');
      expect(screens).toEqual(['tasks', 'graph']);

      setIdeasMapActive(false);
      pressKey('/');
      expect(quickFocus).toBe(1);
    } finally {
      dispose();
    }
  });
});
