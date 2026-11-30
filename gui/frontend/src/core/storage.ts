/**
 * Synchronous storage wrappers backed by hydrated AppData/io.w4y.fabrik persistence
 * (settings.toml + canvas.db gui_state). Never relies on `localStorage` at runtime.
 */

import {
  isGuiPersistenceHydrated,
  readCachedString,
  removeCachedKey,
  writeCachedString,
} from './gui-persistence';

const fallbackMemoryStore = new Map<string, string>();

function isUnitTestMode(): boolean {
  if (typeof process !== 'undefined' && process.env?.NODE_ENV === 'test') {
    return true;
  }
  if (typeof navigator !== 'undefined' && /happy-dom|jsdom/iu.test(navigator.userAgent)) {
    return true;
  }
  return import.meta.env?.MODE === 'test';
}

function testLocalStorage(): Storage | null {
  if (typeof globalThis.localStorage !== 'undefined') {
    return globalThis.localStorage;
  }
  if (typeof window !== 'undefined' && typeof window.localStorage !== 'undefined') {
    return window.localStorage;
  }
  return null;
}

export function canUseStorage(): boolean {
  if (isGuiPersistenceHydrated()) {
    return true;
  }
  return isUnitTestMode() ? testLocalStorage() !== null : true;
}

export function readString(key: string, fallback: string | null = null): string | null {
  if (isGuiPersistenceHydrated()) {
    const val = readCachedString(key);
    return val === null ? fallback : val;
  }
  const ls = isUnitTestMode() ? testLocalStorage() : null;
  if (ls !== null) {
    try {
      const raw = ls.getItem(key);
      return raw === null ? fallback : raw;
    } catch {
      return fallback;
    }
  }
  return fallbackMemoryStore.get(key) ?? fallback;
}

export function writeString(key: string, value: string): void {
  if (isGuiPersistenceHydrated()) {
    writeCachedString(key, value);
    return;
  }
  const ls = isUnitTestMode() ? testLocalStorage() : null;
  if (ls !== null) {
    try {
      ls.setItem(key, value);
    } catch {
      // Storage unavailable in test harness: keep running.
    }
    return;
  }
  fallbackMemoryStore.set(key, value);
}

export function removeKey(key: string): void {
  if (isGuiPersistenceHydrated()) {
    removeCachedKey(key);
    return;
  }
  const ls = isUnitTestMode() ? testLocalStorage() : null;
  if (ls !== null) {
    try {
      ls.removeItem(key);
    } catch {
      // Ignore.
    }
    return;
  }
  fallbackMemoryStore.delete(key);
}

export function readJSON(key: string, fallback: unknown): unknown {
  const raw = readString(key, null);
  if (raw === null || raw.trim() === '') {
    return fallback;
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    return parsed;
  } catch {
    return fallback;
  }
}

export function writeJSON(key: string, value: unknown): void {
  try {
    writeString(key, JSON.stringify(value));
  } catch {
    // Unserializable value: ignore.
  }
}

export function readBoolean(key: string, fallback = false): boolean {
  const raw = readString(key, null);
  if (raw === null) {
    return fallback;
  }
  if (raw === '1' || raw === 'true') {
    return true;
  }
  if (raw === '0' || raw === 'false') {
    return false;
  }
  return fallback;
}

export function writeBoolean(key: string, value: boolean): void {
  writeString(key, value ? '1' : '0');
}

export function readNumber(key: string, fallback: number): number {
  const raw = readString(key, null);
  if (raw === null) {
    return fallback;
  }
  const n = Number(raw);
  return Number.isFinite(n) ? n : fallback;
}

export function writeNumber(key: string, value: number): void {
  writeString(key, String(value));
}

export function readStringArray(key: string): readonly string[] {
  const parsed = readJSON(key, []);
  if (!Array.isArray(parsed)) {
    return [];
  }
  return parsed.filter((v): v is string => typeof v === 'string');
}

export function readRecordNumber(key: string): Readonly<Record<string, number>> {
  const parsed = readJSON(key, {});
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
    return {};
  }
  const out: Record<string, number> = {};
  for (const [k, v] of Object.entries(parsed)) {
    if (typeof v === 'number' && Number.isFinite(v)) {
      out[k] = v;
    }
  }
  return out;
}
