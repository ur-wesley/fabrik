/**
 * FOUC-free sync storage wrappers (solidjs-ui contract).
 *
 * Boot-critical prefs read synchronously via these helpers; large domains
 * use memory cache + IndexedDB elsewhere. Never touch `localStorage`
 * directly outside this module — import keys from `./constants.ts`.
 */

function hasWindow(): boolean {
  return typeof window !== 'undefined' && typeof window.localStorage !== 'undefined';
}

export function canUseStorage(): boolean {
  if (!hasWindow()) {
    return false;
  }
  try {
    const probe = '__fabrik_probe__';
    window.localStorage.setItem(probe, '1');
    window.localStorage.removeItem(probe);
    return true;
  } catch {
    return false;
  }
}

export function readString(key: string, fallback: string | null = null): string | null {
  if (!hasWindow()) {
    return fallback;
  }
  try {
    const raw = window.localStorage.getItem(key);
    return raw === null ? fallback : raw;
  } catch {
    return fallback;
  }
}

export function writeString(key: string, value: string): void {
  if (!hasWindow()) {
    return;
  }
  try {
    window.localStorage.setItem(key, value);
  } catch {
    // Storage full or unavailable: caller keeps in-memory state.
  }
}

export function removeKey(key: string): void {
  if (!hasWindow()) {
    return;
  }
  try {
    window.localStorage.removeItem(key);
  } catch {
    // Ignore: key simply won't persist.
  }
}

export function readJSON(key: string, fallback: unknown): unknown {
  if (!hasWindow()) {
    return fallback;
  }
  try {
    const raw = window.localStorage.getItem(key);
    if (raw === null || raw.trim() === '') {
      return fallback;
    }
    const parsed: unknown = JSON.parse(raw);
    return parsed;
  } catch {
    return fallback;
  }
}

export function writeJSON(key: string, value: unknown): void {
  if (!hasWindow()) {
    return;
  }
  try {
    window.localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // Storage full or unavailable: caller keeps in-memory state.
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
