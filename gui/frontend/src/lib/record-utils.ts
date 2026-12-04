/**
 * Safe runtime narrowing helpers for untyped JSON payloads without type assertions.
 */

export function isPlainRecord(value: unknown): value is Readonly<Record<string, unknown>> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function isUnknownArray(value: unknown): value is readonly unknown[] {
  return Array.isArray(value);
}

export function recordString(
  record: Readonly<Record<string, unknown>>,
  key: string,
  fallback = '',
): string {
  const value = record[key];
  return typeof value === 'string' ? value : fallback;
}

export function recordNumber(
  record: Readonly<Record<string, unknown>>,
  key: string,
  fallback = 0,
): number {
  const value = record[key];
  return typeof value === 'number' ? value : fallback;
}

export function recordBoolean(
  record: Readonly<Record<string, unknown>>,
  key: string,
  fallback = false,
): boolean {
  const value = record[key];
  return typeof value === 'boolean' ? value : fallback;
}

export function recordStringArray(
  record: Readonly<Record<string, unknown>>,
  key: string,
): readonly string[] {
  const value = record[key];
  return isUnknownArray(value)
    ? value.filter((item): item is string => typeof item === 'string')
    : [];
}

export function stringArraysEqual(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((item, idx) => item === b[idx]);
}
