/**
 * App colour theme: System / Light / Dark.
 *
 * The preference is persisted via `core/storage` (sync, FOUC-safe). `applyTheme()` mirrors it
 * onto `document.documentElement.dataset.theme`, which the `[data-theme]` selectors in
 * `index.css` key off. `resolvedTheme()` is the concrete 'light' | 'dark' value for JS consumers
 * (Sigma, Ghostty, Pierre, widget iframes); it follows the OS when the preference is 'system'.
 */

import { createSignal } from 'solid-js';
import { STORAGE_THEME_PREF_KEY } from '../core/constants';
import { onExternalSettingsReload } from '../core/gui-persistence';
import { readString, writeString } from '../core/storage';

export type ThemePref = 'system' | 'light' | 'dark';
export type ResolvedTheme = 'light' | 'dark';

export const THEME_PREFS: readonly ThemePref[] = ['system', 'light', 'dark'] as const;

const DARK_QUERY = '(prefers-color-scheme: dark)';

export function isThemePref(value: unknown): value is ThemePref {
  return value === 'system' || value === 'light' || value === 'dark';
}

export function readStoredThemePref(): ThemePref {
  const raw = readString(STORAGE_THEME_PREF_KEY, null);
  return isThemePref(raw) ? raw : 'system';
}

function queryOsDark(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return false;
  }
  try {
    return window.matchMedia(DARK_QUERY).matches;
  } catch {
    return false;
  }
}

const [themePrefSignal, setThemePrefSignal] = createSignal<ThemePref>(readStoredThemePref());
const [osDarkSignal, setOsDarkSignal] = createSignal<boolean>(queryOsDark());

/** Current user preference (System / Light / Dark). */
export function themePref(): ThemePref {
  return themePrefSignal();
}

/** Concrete theme in effect. Reactive: re-evaluates when the preference or the OS scheme changes. */
export function resolvedTheme(): ResolvedTheme {
  const pref = themePrefSignal();
  if (pref === 'system') {
    return osDarkSignal() ? 'dark' : 'light';
  }
  return pref;
}

/** Reactive boolean for canvas / terminal / iframe consumers. */
export function isDarkTheme(): boolean {
  return resolvedTheme() === 'dark';
}

/** Sets `data-theme` on <html>; removes it for 'system' so the OS media query decides. */
export function applyTheme(): void {
  if (typeof document === 'undefined') {
    return;
  }
  const root = document.documentElement;
  const pref = themePrefSignal();
  if (pref === 'system') {
    delete root.dataset.theme;
  } else {
    root.dataset.theme = pref;
  }
}

export function setThemePref(pref: ThemePref): void {
  setThemePrefSignal(pref);
  writeString(STORAGE_THEME_PREF_KEY, pref);
  applyTheme();
}

/**
 * Applies a concrete theme for this session only (embedded host sync). Never
 * writes the user's saved theme preference.
 */
export function applySessionTheme(theme: ResolvedTheme): void {
  setThemePrefSignal(theme);
  applyTheme();
}

/** Re-reads the OS colour scheme into the reactive signal. */
export function refreshSystemTheme(): void {
  setOsDarkSignal(queryOsDark());
}

let systemListenerAttached = false;

/** Follows OS dark/light changes. Attaches a single `change` listener per session. */
export function startSystemThemeSync(): void {
  if (systemListenerAttached) {
    return;
  }
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return;
  }
  try {
    const mq = window.matchMedia(DARK_QUERY);
    mq.addEventListener('change', (event: MediaQueryListEvent) => {
      setOsDarkSignal(event.matches);
    });
    systemListenerAttached = true;
  } catch {
    // No media query support: 'system' falls back to light.
  }
  refreshSystemTheme();
}

let reloadListenerAttached = false;

function handleExternalThemeReload(): void {
  setThemePrefSignal(readStoredThemePref());
  applyTheme();
}

/** Boot hook: call before the first render so the first paint already uses the saved theme. */
export function initTheme(): void {
  setThemePrefSignal(readStoredThemePref());
  applyTheme();
  startSystemThemeSync();
  if (!reloadListenerAttached) {
    reloadListenerAttached = true;
    onExternalSettingsReload(handleExternalThemeReload);
  }
}
