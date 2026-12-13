import { afterEach, describe, expect, test } from 'bun:test';
import { createComputed, createRoot } from 'solid-js';
import {
  disposeWindowFocusForTest,
  isWindowFocused,
  setWindowFocusedForTest,
} from './window-focus';

afterEach(() => {
  disposeWindowFocusForTest();
});

describe('window-focus store', () => {
  test('toggles through the test helper and falls back to document focus', () => {
    setWindowFocusedForTest(false);
    expect(isWindowFocused()).toBe(false);

    setWindowFocusedForTest(true);
    expect(isWindowFocused()).toBe(true);

    setWindowFocusedForTest(null);
    expect(typeof isWindowFocused()).toBe('boolean');
  });

  test('notifies reactive consumers when focus changes', () => {
    setWindowFocusedForTest(true);
    const seen: boolean[] = [];
    const dispose = createRoot((disposeRoot) => {
      createComputed(() => {
        seen.push(isWindowFocused());
      });
      return disposeRoot;
    });
    try {
      expect(seen.at(-1)).toBe(true);
      setWindowFocusedForTest(false);
      expect(seen.at(-1)).toBe(false);
      setWindowFocusedForTest(true);
      expect(seen.at(-1)).toBe(true);
    } finally {
      dispose();
    }
  });

  test('browser blur clears focus when no test override is active', () => {
    disposeWindowFocusForTest();
    // Reading the accessor starts the browser listeners.
    expect(typeof isWindowFocused()).toBe('boolean');
    window.dispatchEvent(new Event('blur'));
    expect(isWindowFocused()).toBe(false);
  });
});
