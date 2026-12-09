/**
 * Appearance preferences: accent, dither, transparency, motion, ligatures, density.
 *
 * Persisted through `core/storage` (sync, FOUC-safe). `applyAppearance()` mirrors the prefs onto
 * `document.documentElement.dataset.*`, which the `[data-*]` selectors in `index.css` key off.
 * `prefersReducedMotion()` is the single JS source of truth for reduced-motion consumers: it
 * honours both the in-app override and the OS `(prefers-reduced-motion: reduce)` query.
 */

import { createSignal } from 'solid-js';
import { STORAGE_APPEARANCE_PREFS_KEY } from '../core/constants';
import { onExternalSettingsReload } from '../core/gui-persistence';
import { readString, writeString } from '../core/storage';

export type AccentPreset = 'cobalt' | 'indigo' | 'emerald' | 'amber' | 'rose' | 'graphite';

export const ACCENT_PRESETS: readonly AccentPreset[] = [
  'cobalt',
  'indigo',
  'emerald',
  'amber',
  'rose',
  'graphite',
] as const;

export type DitherMode = 'off' | 'bayer' | 'grain' | 'halftone';

export const DITHER_MODES: readonly DitherMode[] = ['off', 'bayer', 'grain', 'halftone'] as const;

export type ReduceMotionPref = 'system' | 'reduce';

export const REDUCE_MOTION_PREFS: readonly ReduceMotionPref[] = ['system', 'reduce'] as const;

export type UiDensity = 'compact' | 'default' | 'comfortable';

export const UI_DENSITIES: readonly UiDensity[] = ['compact', 'default', 'comfortable'] as const;

export interface AppearancePrefs {
  readonly accent: AccentPreset;
  readonly dither: DitherMode;
  readonly ditherStrength: number;
  readonly reduceTransparency: boolean;
  readonly reduceMotion: ReduceMotionPref;
  readonly ligatures: boolean;
  readonly density: UiDensity;
}

export const DEFAULT_APPEARANCE_PREFS: AppearancePrefs = {
  accent: 'cobalt',
  dither: 'off',
  ditherStrength: 0.35,
  reduceTransparency: false,
  reduceMotion: 'system',
  ligatures: true,
  density: 'default',
};

const REDUCED_MOTION_QUERY = '(prefers-reduced-motion: reduce)';

export function isAccentPreset(value: unknown): value is AccentPreset {
  return typeof value === 'string' && (ACCENT_PRESETS as readonly string[]).includes(value);
}

export function isDitherMode(value: unknown): value is DitherMode {
  return typeof value === 'string' && (DITHER_MODES as readonly string[]).includes(value);
}

export function isReduceMotionPref(value: unknown): value is ReduceMotionPref {
  return typeof value === 'string' && (REDUCE_MOTION_PREFS as readonly string[]).includes(value);
}

export function isUiDensity(value: unknown): value is UiDensity {
  return typeof value === 'string' && (UI_DENSITIES as readonly string[]).includes(value);
}

/** NaN/Infinity fall back to the default; everything else clamps to [0, 1] and rounds to 2 dp. */
export function clampDitherStrength(value: number): number {
  if (!Number.isFinite(value)) {
    return DEFAULT_APPEARANCE_PREFS.ditherStrength;
  }
  const clamped = Math.min(1, Math.max(0, value));
  return Math.round(clamped * 100) / 100;
}

export function isDefaultAppearancePrefs(prefs: AppearancePrefs): boolean {
  return (
    prefs.accent === DEFAULT_APPEARANCE_PREFS.accent &&
    prefs.dither === DEFAULT_APPEARANCE_PREFS.dither &&
    prefs.ditherStrength === DEFAULT_APPEARANCE_PREFS.ditherStrength &&
    prefs.reduceTransparency === DEFAULT_APPEARANCE_PREFS.reduceTransparency &&
    prefs.reduceMotion === DEFAULT_APPEARANCE_PREFS.reduceMotion &&
    prefs.ligatures === DEFAULT_APPEARANCE_PREFS.ligatures &&
    prefs.density === DEFAULT_APPEARANCE_PREFS.density
  );
}

interface RawAppearance {
  readonly accent?: unknown;
  readonly dither?: unknown;
  readonly ditherStrength?: unknown;
  readonly reduceTransparency?: unknown;
  readonly reduceMotion?: unknown;
  readonly ligatures?: unknown;
  readonly density?: unknown;
}

function isRawAppearance(value: unknown): value is RawAppearance {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

interface RawEnvelope {
  readonly context?: unknown;
}

function isRawEnvelope(value: unknown): value is RawEnvelope {
  return typeof value === 'object' && value !== null && 'context' in value;
}

/** Accepts both the `{ version, status, context, savedAt }` envelope and a plain prefs object. */
function unwrapEnvelope(raw: string | null): unknown {
  if (raw === null || raw.trim() === '') {
    return null;
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    if (isRawEnvelope(parsed)) {
      return parsed.context;
    }
    return parsed;
  } catch {
    return null;
  }
}

function parseAppearancePrefs(raw: unknown): AppearancePrefs {
  const fallback = DEFAULT_APPEARANCE_PREFS;
  if (!isRawAppearance(raw)) {
    return fallback;
  }
  return {
    accent: isAccentPreset(raw.accent) ? raw.accent : fallback.accent,
    dither: isDitherMode(raw.dither) ? raw.dither : fallback.dither,
    ditherStrength:
      typeof raw.ditherStrength === 'number'
        ? clampDitherStrength(raw.ditherStrength)
        : fallback.ditherStrength,
    reduceTransparency:
      typeof raw.reduceTransparency === 'boolean'
        ? raw.reduceTransparency
        : fallback.reduceTransparency,
    reduceMotion: isReduceMotionPref(raw.reduceMotion) ? raw.reduceMotion : fallback.reduceMotion,
    ligatures: typeof raw.ligatures === 'boolean' ? raw.ligatures : fallback.ligatures,
    density: isUiDensity(raw.density) ? raw.density : fallback.density,
  };
}

export function readStoredAppearancePrefs(): AppearancePrefs {
  return parseAppearancePrefs(unwrapEnvelope(readString(STORAGE_APPEARANCE_PREFS_KEY, null)));
}

function persistAppearancePrefs(prefs: AppearancePrefs): void {
  writeString(
    STORAGE_APPEARANCE_PREFS_KEY,
    JSON.stringify({ version: 1, status: 'ready', context: prefs, savedAt: Date.now() }),
  );
}

function queryOsReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return false;
  }
  try {
    return window.matchMedia(REDUCED_MOTION_QUERY).matches;
  } catch {
    return false;
  }
}

const [appearancePrefsSignal, setAppearancePrefsSignal] = createSignal<AppearancePrefs>(
  readStoredAppearancePrefs(),
);
const [osReducedMotionSignal, setOsReducedMotionSignal] =
  createSignal<boolean>(queryOsReducedMotion());

/** Current appearance preferences (reactive). */
export function appearancePrefs(): AppearancePrefs {
  return appearancePrefsSignal();
}

export function accentPreset(): AccentPreset {
  return appearancePrefsSignal().accent;
}

export function ditherMode(): DitherMode {
  return appearancePrefsSignal().dither;
}

export function ditherStrength(): number {
  return appearancePrefsSignal().ditherStrength;
}

export function reduceTransparency(): boolean {
  return appearancePrefsSignal().reduceTransparency;
}

export function reduceMotionPref(): ReduceMotionPref {
  return appearancePrefsSignal().reduceMotion;
}

export function ligaturesEnabled(): boolean {
  return appearancePrefsSignal().ligatures;
}

export function uiDensity(): UiDensity {
  return appearancePrefsSignal().density;
}

/** Centralized reduced-motion check: in-app override wins, else the live OS media query. */
export function prefersReducedMotion(): boolean {
  if (appearancePrefsSignal().reduceMotion === 'reduce') {
    return true;
  }
  // Touch the signal so Solid computations re-run when the OS `change` listener fires.
  osReducedMotionSignal();
  return queryOsReducedMotion();
}

/** Mirrors the prefs onto `document.documentElement`; removes attributes at their defaults. */
export function applyAppearance(): void {
  if (typeof document === 'undefined') {
    return;
  }
  const root = document.documentElement;
  const prefs = appearancePrefsSignal();

  if (prefs.accent === 'cobalt') {
    delete root.dataset.accent;
  } else {
    root.dataset.accent = prefs.accent;
  }

  if (prefs.dither === 'off' || prefs.ditherStrength <= 0) {
    delete root.dataset.dither;
    root.style.removeProperty('--fabrik-dither-strength');
  } else {
    root.dataset.dither = prefs.dither;
    root.style.setProperty('--fabrik-dither-strength', String(prefs.ditherStrength));
  }

  if (prefs.reduceTransparency) {
    root.dataset.reduceTransparency = 'true';
  } else {
    delete root.dataset.reduceTransparency;
  }

  if (prefs.reduceMotion === 'reduce') {
    root.dataset.reduceMotion = 'reduce';
  } else {
    delete root.dataset.reduceMotion;
  }

  if (prefs.ligatures) {
    delete root.dataset.ligatures;
  } else {
    root.dataset.ligatures = 'off';
  }

  if (prefs.density === 'default') {
    delete root.dataset.density;
  } else {
    root.dataset.density = prefs.density;
  }
}

function sanitizeAppearancePrefs(prefs: AppearancePrefs): AppearancePrefs {
  return {
    accent: isAccentPreset(prefs.accent) ? prefs.accent : DEFAULT_APPEARANCE_PREFS.accent,
    dither: isDitherMode(prefs.dither) ? prefs.dither : DEFAULT_APPEARANCE_PREFS.dither,
    ditherStrength: clampDitherStrength(prefs.ditherStrength),
    reduceTransparency: prefs.reduceTransparency,
    reduceMotion: isReduceMotionPref(prefs.reduceMotion)
      ? prefs.reduceMotion
      : DEFAULT_APPEARANCE_PREFS.reduceMotion,
    ligatures: prefs.ligatures,
    density: isUiDensity(prefs.density) ? prefs.density : DEFAULT_APPEARANCE_PREFS.density,
  };
}

/** Replaces all appearance prefs, persists them, and re-applies the DOM attributes. */
export function setAppearancePrefs(next: AppearancePrefs): void {
  const sanitized = sanitizeAppearancePrefs(next);
  setAppearancePrefsSignal(sanitized);
  persistAppearancePrefs(sanitized);
  applyAppearance();
}

export function setAccentPreset(accent: AccentPreset): void {
  setAppearancePrefs({ ...appearancePrefsSignal(), accent });
}

export function setDitherMode(dither: DitherMode): void {
  setAppearancePrefs({ ...appearancePrefsSignal(), dither });
}

export function setDitherStrength(strength: number): void {
  setAppearancePrefs({ ...appearancePrefsSignal(), ditherStrength: strength });
}

export function setReduceTransparency(enabled: boolean): void {
  setAppearancePrefs({ ...appearancePrefsSignal(), reduceTransparency: enabled });
}

export function setReduceMotionPref(pref: ReduceMotionPref): void {
  setAppearancePrefs({ ...appearancePrefsSignal(), reduceMotion: pref });
}

export function setLigaturesEnabled(enabled: boolean): void {
  setAppearancePrefs({ ...appearancePrefsSignal(), ligatures: enabled });
}

export function setUiDensity(density: UiDensity): void {
  setAppearancePrefs({ ...appearancePrefsSignal(), density });
}

export function resetAppearancePrefs(): void {
  setAppearancePrefs(DEFAULT_APPEARANCE_PREFS);
}

/** Re-reads the OS reduced-motion preference into the reactive signal. */
export function refreshSystemReducedMotion(): void {
  setOsReducedMotionSignal(queryOsReducedMotion());
}

let systemListenerAttached = false;

/** Follows OS reduced-motion changes. Attaches a single `change` listener per session. */
export function startSystemReducedMotionSync(): void {
  if (systemListenerAttached) {
    return;
  }
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return;
  }
  try {
    const mq = window.matchMedia(REDUCED_MOTION_QUERY);
    mq.addEventListener('change', (event: MediaQueryListEvent) => {
      setOsReducedMotionSignal(event.matches);
    });
    systemListenerAttached = true;
  } catch {
    // No media query support: 'system' falls back to motion enabled.
  }
  refreshSystemReducedMotion();
}

let reloadListenerAttached = false;

function handleExternalAppearanceReload(): void {
  setAppearancePrefsSignal(readStoredAppearancePrefs());
  applyAppearance();
  refreshSystemReducedMotion();
}

/** Boot hook: call before the first render so the first paint already uses the saved appearance. */
export function initAppearance(): void {
  setAppearancePrefsSignal(readStoredAppearancePrefs());
  applyAppearance();
  startSystemReducedMotionSync();
  if (!reloadListenerAttached) {
    reloadListenerAttached = true;
    onExternalSettingsReload(handleExternalAppearanceReload);
  }
}
