import { afterEach, beforeEach, describe, expect, test } from 'bun:test';
import { STORAGE_APPEARANCE_PREFS_KEY } from '../core/constants';
import {
  ACCENT_PRESETS,
  accentPreset,
  appearancePrefs,
  applyAppearance,
  clampDitherStrength,
  DEFAULT_APPEARANCE_PREFS,
  ditherMode,
  ditherStrength,
  DITHER_MODES,
  initAppearance,
  isAccentPreset,
  isDefaultAppearancePrefs,
  isDitherMode,
  isReduceMotionPref,
  isUiDensity,
  ligaturesEnabled,
  prefersReducedMotion,
  readStoredAppearancePrefs,
  reduceMotionPref,
  reduceTransparency,
  REDUCE_MOTION_PREFS,
  refreshSystemReducedMotion,
  resetAppearancePrefs,
  setAccentPreset,
  setAppearancePrefs,
  setDitherMode,
  setDitherStrength,
  setLigaturesEnabled,
  setReduceMotionPref,
  setReduceTransparency,
  setUiDensity,
  UI_DENSITIES,
  uiDensity,
} from './appearance';

type ChangeListener = (event: { readonly matches: boolean }) => void;

interface FakeMedia {
  matches: boolean;
  readonly listeners: ChangeListener[];
}

const originalMatchMedia = window.matchMedia;
let osReduced = false;
let media: FakeMedia;

function installMatchMedia(): void {
  media = { matches: osReduced, listeners: [] };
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

function clearAppearanceRoot(): void {
  const root = document.documentElement;
  delete root.dataset.accent;
  delete root.dataset.dither;
  delete root.dataset.reduceTransparency;
  delete root.dataset.reduceMotion;
  delete root.dataset.ligatures;
  delete root.dataset.density;
  root.style.removeProperty('--fabrik-dither-strength');
}

beforeEach(() => {
  window.localStorage.removeItem(STORAGE_APPEARANCE_PREFS_KEY);
  clearAppearanceRoot();
  osReduced = false;
  installMatchMedia();
  resetAppearancePrefs();
  refreshSystemReducedMotion();
});

afterEach(() => {
  // Reset the shared module signal so other test files (same Bun process) start from defaults.
  resetAppearancePrefs();
  window.matchMedia = originalMatchMedia;
  window.localStorage.removeItem(STORAGE_APPEARANCE_PREFS_KEY);
  clearAppearanceRoot();
});

describe('appearance constants and guards', () => {
  test('exposes the expected preset lists and defaults', () => {
    expect(ACCENT_PRESETS).toEqual(['cobalt', 'indigo', 'emerald', 'amber', 'rose', 'graphite']);
    expect(DITHER_MODES).toEqual(['off', 'bayer', 'grain', 'halftone']);
    expect(REDUCE_MOTION_PREFS).toEqual(['system', 'reduce']);
    expect(UI_DENSITIES).toEqual(['compact', 'default', 'comfortable']);
    expect(DEFAULT_APPEARANCE_PREFS).toEqual({
      accent: 'cobalt',
      dither: 'off',
      ditherStrength: 0.35,
      reduceTransparency: false,
      reduceMotion: 'system',
      ligatures: true,
      density: 'default',
    });
  });

  test('guards accept only known values', () => {
    expect(isAccentPreset('emerald')).toBe(true);
    expect(isAccentPreset('teal')).toBe(false);
    expect(isAccentPreset(null)).toBe(false);
    expect(isDitherMode('bayer')).toBe(true);
    expect(isDitherMode('noise')).toBe(false);
    expect(isReduceMotionPref('reduce')).toBe(true);
    expect(isReduceMotionPref('slow')).toBe(false);
    expect(isUiDensity('compact')).toBe(true);
    expect(isUiDensity('wide')).toBe(false);
  });

  test('isDefaultAppearancePrefs detects the default shape', () => {
    expect(isDefaultAppearancePrefs(DEFAULT_APPEARANCE_PREFS)).toBe(true);
    expect(isDefaultAppearancePrefs({ ...DEFAULT_APPEARANCE_PREFS, accent: 'rose' })).toBe(false);
    expect(isDefaultAppearancePrefs({ ...DEFAULT_APPEARANCE_PREFS, density: 'compact' })).toBe(
      false,
    );
  });

  test('clampDitherStrength clamps to [0,1], rounds to 2dp, and falls back for NaN/Inf', () => {
    expect(clampDitherStrength(-1)).toBe(0);
    expect(clampDitherStrength(2)).toBe(1);
    expect(clampDitherStrength(0.567)).toBe(0.57);
    expect(clampDitherStrength(0.5)).toBe(0.5);
    expect(clampDitherStrength(Number.NaN)).toBe(0.35);
    expect(clampDitherStrength(Number.POSITIVE_INFINITY)).toBe(0.35);
  });
});

describe('appearance storage read', () => {
  test('falls back to defaults when nothing is stored', () => {
    expect(readStoredAppearancePrefs()).toEqual(DEFAULT_APPEARANCE_PREFS);
  });

  test('falls back to defaults for invalid JSON', () => {
    window.localStorage.setItem(STORAGE_APPEARANCE_PREFS_KEY, 'not-json');
    expect(readStoredAppearancePrefs()).toEqual(DEFAULT_APPEARANCE_PREFS);
  });

  test('reads an envelope context', () => {
    window.localStorage.setItem(
      STORAGE_APPEARANCE_PREFS_KEY,
      JSON.stringify({
        version: 1,
        status: 'ready',
        context: {
          accent: 'emerald',
          dither: 'grain',
          ditherStrength: 0.8,
          reduceTransparency: true,
          reduceMotion: 'reduce',
          ligatures: false,
          density: 'compact',
        },
        savedAt: 1,
      }),
    );
    expect(readStoredAppearancePrefs()).toEqual({
      accent: 'emerald',
      dither: 'grain',
      ditherStrength: 0.8,
      reduceTransparency: true,
      reduceMotion: 'reduce',
      ligatures: false,
      density: 'compact',
    });
  });

  test('reads a plain prefs object and clamps out-of-range strength', () => {
    window.localStorage.setItem(
      STORAGE_APPEARANCE_PREFS_KEY,
      JSON.stringify({ accent: 'rose', ditherStrength: 4 }),
    );
    const prefs = readStoredAppearancePrefs();
    expect(prefs.accent).toBe('rose');
    expect(prefs.ditherStrength).toBe(1);
    expect(prefs.dither).toBe('off');
    expect(prefs.ligatures).toBe(true);
  });

  test('ignores unknown values and keeps defaults per field', () => {
    window.localStorage.setItem(
      STORAGE_APPEARANCE_PREFS_KEY,
      JSON.stringify({ accent: 'neon', dither: 'plasma', reduceMotion: 'fast', density: 'wide' }),
    );
    const prefs = readStoredAppearancePrefs();
    expect(prefs.accent).toBe('cobalt');
    expect(prefs.dither).toBe('off');
    expect(prefs.reduceMotion).toBe('system');
    expect(prefs.density).toBe('default');
  });
});

describe('appearance setters and persistence', () => {
  test('granular setters update the reactive getters and persist an envelope', () => {
    setAccentPreset('indigo');
    setDitherMode('halftone');
    setDitherStrength(0.72);
    setReduceTransparency(true);
    setReduceMotionPref('reduce');
    setLigaturesEnabled(false);
    setUiDensity('comfortable');

    expect(accentPreset()).toBe('indigo');
    expect(ditherMode()).toBe('halftone');
    expect(ditherStrength()).toBe(0.72);
    expect(reduceTransparency()).toBe(true);
    expect(reduceMotionPref()).toBe('reduce');
    expect(ligaturesEnabled()).toBe(false);
    expect(uiDensity()).toBe('comfortable');
    expect(appearancePrefs()).toEqual({
      accent: 'indigo',
      dither: 'halftone',
      ditherStrength: 0.72,
      reduceTransparency: true,
      reduceMotion: 'reduce',
      ligatures: false,
      density: 'comfortable',
    });

    const raw = window.localStorage.getItem(STORAGE_APPEARANCE_PREFS_KEY);
    expect(raw).not.toBeNull();
    const parsed = JSON.parse(raw ?? '{}') as {
      version: number;
      status: string;
      context: { accent: string; ditherStrength: number };
    };
    expect(parsed.version).toBe(1);
    expect(parsed.status).toBe('ready');
    expect(parsed.context.accent).toBe('indigo');
    expect(parsed.context.ditherStrength).toBe(0.72);
    expect(readStoredAppearancePrefs().density).toBe('comfortable');
  });

  test('setAppearancePrefs sanitizes unknown values and clamps strength', () => {
    setAppearancePrefs({
      accent: 'neon' as never,
      dither: 'plasma' as never,
      ditherStrength: 9,
      reduceTransparency: true,
      reduceMotion: 'sometimes' as never,
      ligatures: false,
      density: 'wide' as never,
    });
    expect(appearancePrefs()).toEqual({
      accent: 'cobalt',
      dither: 'off',
      ditherStrength: 1,
      reduceTransparency: true,
      reduceMotion: 'system',
      ligatures: false,
      density: 'default',
    });
  });
});

describe('applyAppearance mirrors prefs onto <html>', () => {
  test('accent sets and clears data-accent', () => {
    setAccentPreset('emerald');
    expect(document.documentElement.getAttribute('data-accent')).toBe('emerald');
    setAccentPreset('cobalt');
    expect(document.documentElement.getAttribute('data-accent')).toBeNull();
  });

  test('dither sets data-dither and the strength custom property, then clears both', () => {
    setDitherMode('bayer');
    setDitherStrength(0.6);
    expect(document.documentElement.getAttribute('data-dither')).toBe('bayer');
    expect(document.documentElement.style.getPropertyValue('--fabrik-dither-strength')).toBe('0.6');

    setDitherMode('off');
    expect(document.documentElement.getAttribute('data-dither')).toBeNull();
    expect(document.documentElement.style.getPropertyValue('--fabrik-dither-strength')).toBe('');

    setDitherMode('grain');
    setDitherStrength(0);
    expect(document.documentElement.getAttribute('data-dither')).toBeNull();
    expect(document.documentElement.style.getPropertyValue('--fabrik-dither-strength')).toBe('');
  });

  test('reduceTransparency sets and clears data-reduce-transparency', () => {
    setReduceTransparency(true);
    expect(document.documentElement.getAttribute('data-reduce-transparency')).toBe('true');
    setReduceTransparency(false);
    expect(document.documentElement.getAttribute('data-reduce-transparency')).toBeNull();
  });

  test('reduceMotion sets and clears data-reduce-motion', () => {
    setReduceMotionPref('reduce');
    expect(document.documentElement.getAttribute('data-reduce-motion')).toBe('reduce');
    setReduceMotionPref('system');
    expect(document.documentElement.getAttribute('data-reduce-motion')).toBeNull();
  });

  test('ligatures off sets data-ligatures, on clears it', () => {
    setLigaturesEnabled(false);
    expect(document.documentElement.getAttribute('data-ligatures')).toBe('off');
    setLigaturesEnabled(true);
    expect(document.documentElement.getAttribute('data-ligatures')).toBeNull();
  });

  test('density sets non-default values and clears at default', () => {
    setUiDensity('compact');
    expect(document.documentElement.getAttribute('data-density')).toBe('compact');
    setUiDensity('comfortable');
    expect(document.documentElement.getAttribute('data-density')).toBe('comfortable');
    setUiDensity('default');
    expect(document.documentElement.getAttribute('data-density')).toBeNull();
  });

  test('applyAppearance re-applies the current prefs after the attributes are stripped', () => {
    setUiDensity('compact');
    setAccentPreset('amber');
    clearAppearanceRoot();
    applyAppearance();
    expect(document.documentElement.getAttribute('data-density')).toBe('compact');
    expect(document.documentElement.getAttribute('data-accent')).toBe('amber');
  });
});

describe('prefersReducedMotion', () => {
  test('follows the live OS query while the preference is system', () => {
    expect(prefersReducedMotion()).toBe(false);
    media.matches = true;
    expect(prefersReducedMotion()).toBe(true);
    media.matches = false;
    expect(prefersReducedMotion()).toBe(false);
  });

  test('the in-app reduce override wins over the OS query', () => {
    media.matches = false;
    setReduceMotionPref('reduce');
    expect(prefersReducedMotion()).toBe(true);

    setReduceMotionPref('system');
    expect(prefersReducedMotion()).toBe(false);
    media.matches = true;
    expect(prefersReducedMotion()).toBe(true);
  });

  test('refreshSystemReducedMotion tracks the OS query', () => {
    osReduced = true;
    media.matches = true;
    refreshSystemReducedMotion();
    expect(prefersReducedMotion()).toBe(true);
    osReduced = false;
    media.matches = false;
    refreshSystemReducedMotion();
    expect(prefersReducedMotion()).toBe(false);
  });
});

describe('resetAppearancePrefs', () => {
  test('returns every pref to its default and cleans the DOM attributes', () => {
    setAccentPreset('rose');
    setDitherMode('halftone');
    setDitherStrength(0.9);
    setReduceTransparency(true);
    setReduceMotionPref('reduce');
    setLigaturesEnabled(false);
    setUiDensity('compact');

    resetAppearancePrefs();

    expect(appearancePrefs()).toEqual(DEFAULT_APPEARANCE_PREFS);
    expect(isDefaultAppearancePrefs(appearancePrefs())).toBe(true);
    expect(document.documentElement.getAttribute('data-accent')).toBeNull();
    expect(document.documentElement.getAttribute('data-dither')).toBeNull();
    expect(document.documentElement.getAttribute('data-reduce-transparency')).toBeNull();
    expect(document.documentElement.getAttribute('data-reduce-motion')).toBeNull();
    expect(document.documentElement.getAttribute('data-ligatures')).toBeNull();
    expect(document.documentElement.getAttribute('data-density')).toBeNull();
    expect(document.documentElement.style.getPropertyValue('--fabrik-dither-strength')).toBe('');
    expect(readStoredAppearancePrefs()).toEqual(DEFAULT_APPEARANCE_PREFS);
  });
});

describe('initAppearance', () => {
  test('applies stored prefs to <html>', () => {
    window.localStorage.setItem(
      STORAGE_APPEARANCE_PREFS_KEY,
      JSON.stringify({
        version: 1,
        status: 'ready',
        context: {
          accent: 'rose',
          dither: 'halftone',
          ditherStrength: 0.4,
          reduceTransparency: true,
          reduceMotion: 'reduce',
          ligatures: false,
          density: 'compact',
        },
        savedAt: 1,
      }),
    );
    clearAppearanceRoot();
    initAppearance();
    expect(document.documentElement.getAttribute('data-accent')).toBe('rose');
    expect(document.documentElement.getAttribute('data-dither')).toBe('halftone');
    expect(document.documentElement.getAttribute('data-reduce-transparency')).toBe('true');
    expect(document.documentElement.getAttribute('data-reduce-motion')).toBe('reduce');
    expect(document.documentElement.getAttribute('data-ligatures')).toBe('off');
    expect(document.documentElement.getAttribute('data-density')).toBe('compact');
    expect(document.documentElement.style.getPropertyValue('--fabrik-dither-strength')).toBe('0.4');
  });
});
