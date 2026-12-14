function isRecord(value: unknown): value is Readonly<Record<string, unknown>> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/**
 * Reads the payload object carried by a Wails event. Wails wraps the event data in a
 * `{ data }` envelope; some tests and older emitters pass the object directly. The data
 * may also be a JSON string when it came through the remote event bridge.
 */
export function eventDataRecord(raw: unknown): Readonly<Record<string, unknown>> {
  if (!isRecord(raw)) {
    return {};
  }
  const inner = 'data' in raw ? raw.data : raw;
  if (typeof inner === 'string') {
    try {
      const parsed: unknown = JSON.parse(inner);
      return isRecord(parsed) ? parsed : {};
    } catch {
      return {};
    }
  }
  return isRecord(inner) ? inner : {};
}

export function eventString(record: Readonly<Record<string, unknown>>, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value.trim() : '';
}

export function eventBool(record: Readonly<Record<string, unknown>>, key: string): boolean {
  return record[key] === true;
}
