import { afterEach, beforeEach, describe, expect, test } from 'bun:test';
import { STORAGE_THEME_PREF_KEY } from '../core/constants';
import {
  applySessionTheme,
  applyTheme,
  initTheme,
  isThemePref,
  readStoredThemePref,
  refreshSystemTheme,
  resolvedTheme,
  setThemePref,
  startSystemThemeSync,
  themePref,
} from './theme';

type ChangeListener = (event: { readonly matches: boolean }) => void;

interface FakeMedia {
  matches: boolean;
  readonly listeners: ChangeListener[];
}

const originalMatchMedia = window.matchMedia;
let osDark = false;
let media: FakeMedia;

function installMatchMedia(): void {
  media = { matches: osDark, listeners: [] };
  window.matchMedia = ((query: string) => ({
    media: query,
    get matches() {
      return media.matches;
    },
    addEventListener: (_type: string, listener: ChangeListener) => {
      media.listeners.push(listener);
    },
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    onchange: null,
    dispatchEvent: () => false,
  })) as unknown as typeof window.matchMedia;
}

function setOsDark(next: boolean): void {
  osDark = next;
  media.matches = next;
  refreshSystemTheme();
}

beforeEach(() => {
  window.localStorage.removeItem(STORAGE_THEME_PREF_KEY);
  delete document.documentElement.dataset.theme;
  osDark = false;
  installMatchMedia();
  setThemePref('system');
});

afterEach(() => {
  window.matchMedia = originalMatchMedia;
});

describe('theme preference persistence', () => {
  test('applySessionTheme switches the session theme without writing storage', () => {
    setThemePref('light');
    window.localStorage.setItem(STORAGE_THEME_PREF_KEY, 'light');
    applySessionTheme('dark');
    expect(themePref()).toBe('dark');
    expect(resolvedTheme()).toBe('dark');
    expect(document.documentElement.dataset.theme).toBe('dark');
    expect(window.localStorage.getItem(STORAGE_THEME_PREF_KEY)).toBe('light');
    expect(readStoredThemePref()).toBe('light');
  });

  test('defaults to system when nothing is stored', () => {
    expect(readStoredThemePref()).toBe('system');
  });

  test('ignores unknown stored values', () => {
    window.localStorage.setItem(STORAGE_THEME_PREF_KEY, 'sepia');
    expect(readStoredThemePref()).toBe('system');
  });

  test('reads a stored explicit preference', () => {
    window.localStorage.setItem(STORAGE_THEME_PREF_KEY, 'dark');
    expect(readStoredThemePref()).toBe('dark');
  });

  test('setThemePref persists the choice', () => {
    setThemePref('light');
    expect(window.localStorage.getItem(STORAGE_THEME_PREF_KEY)).toBe('light');
    expect(readStoredThemePref()).toBe('light');
    expect(themePref()).toBe('light');
  });

  test('isThemePref accepts only the three values', () => {
    expect(isThemePref('system')).toBe(true);
    expect(isThemePref('light')).toBe(true);
    expect(isThemePref('dark')).toBe(true);
    expect(isThemePref('auto')).toBe(false);
    expect(isThemePref(null)).toBe(false);
  });
});

describe('data-theme application', () => {
  test('explicit light and dark set dataset.theme', () => {
    setThemePref('dark');
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark');
    setThemePref('light');
    expect(document.documentElement.getAttribute('data-theme')).toBe('light');
  });

  test('system removes dataset.theme so the OS media query decides', () => {
    setThemePref('dark');
    setThemePref('system');
    expect(document.documentElement.getAttribute('data-theme')).toBeNull();
  });

  test('applyTheme mirrors the current preference', () => {
    setThemePref('light');
    delete document.documentElement.dataset.theme;
    applyTheme();
    expect(document.documentElement.getAttribute('data-theme')).toBe('light');
  });
});

describe('resolved theme', () => {
  test('system follows the OS scheme', () => {
    setOsDark(false);
    expect(resolvedTheme()).toBe('light');
    setOsDark(true);
    expect(resolvedTheme()).toBe('dark');
  });

  test('explicit preference ignores the OS scheme', () => {
    setOsDark(true);
    setThemePref('light');
    expect(resolvedTheme()).toBe('light');
    setOsDark(false);
    setThemePref('dark');
    expect(resolvedTheme()).toBe('dark');
  });

  test('startSystemThemeSync reacts to live OS changes while on system', () => {
    startSystemThemeSync();
    expect(media.listeners.length).toBeGreaterThan(0);
    setThemePref('system');
    for (const listener of media.listeners) {
      listener({ matches: true });
    }
    expect(resolvedTheme()).toBe('dark');
    for (const listener of media.listeners) {
      listener({ matches: false });
    }
    expect(resolvedTheme()).toBe('light');
  });

  test('initTheme re-applies the current preference to <html>', () => {
    setThemePref('dark');
    delete document.documentElement.dataset.theme;
    initTheme();
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark');
    expect(resolvedTheme()).toBe('dark');
  });
});
