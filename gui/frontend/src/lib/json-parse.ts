export type JsonValue =
  | null
  | boolean
  | number
  | string
  | readonly JsonValue[]
  | { readonly [key: string]: JsonValue };

export interface JsonLineRecord {
  readonly line: number;
  readonly value?: JsonValue;
  readonly error?: string;
  readonly raw: string;
}

export interface JsonTableProjection {
  readonly columns: readonly string[];
  readonly rows: readonly (readonly string[])[];
}

export interface ParsedJsonDocument {
  readonly kind: 'json' | 'jsonl';
  readonly root: JsonValue | null;
  readonly lines: readonly JsonLineRecord[];
  readonly error: string | null;
  readonly errorCount: number;
  readonly table: JsonTableProjection | null;
}

function isPlainJsonObject(value: unknown): value is Record<string, JsonValue> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function toJsonValue(raw: unknown): JsonValue {
  if (
    raw === null ||
    typeof raw === 'boolean' ||
    typeof raw === 'number' ||
    typeof raw === 'string'
  ) {
    return raw;
  }
  if (Array.isArray(raw)) {
    return raw.map((item) => toJsonValue(item));
  }
  if (typeof raw === 'object') {
    const out: Record<string, JsonValue> = {};
    for (const [k, v] of Object.entries(raw)) {
      out[k] = toJsonValue(v);
    }
    return out;
  }
  return null;
}

export function formatJsonCellSummary(value: unknown): string {
  if (value === undefined) return '';
  if (value === null) return 'null';
  if (typeof value === 'string') return value;
  if (typeof value === 'number' || typeof value === 'boolean') return String(value);
  if (Array.isArray(value)) return `[${value.length}]`;
  if (typeof value === 'object') {
    const keys = Object.keys(value);
    return keys.length === 0
      ? '{}'
      : `{${keys.slice(0, 3).join(', ')}${keys.length > 3 ? ', …' : ''}}`;
  }
  return '';
}

function buildObjectArrayTable(items: readonly JsonValue[]): JsonTableProjection | null {
  const objects = items.filter(isPlainJsonObject);
  if (objects.length === 0 || objects.length !== items.length) {
    return null;
  }
  const seen = new Set<string>();
  const columns: string[] = [];
  for (const obj of objects) {
    for (const key of Object.keys(obj)) {
      if (!seen.has(key)) {
        seen.add(key);
        columns.push(key);
      }
    }
  }
  if (columns.length === 0) {
    return null;
  }
  const rows = objects.map((obj) => columns.map((col) => formatJsonCellSummary(obj[col])));
  return { columns, rows };
}

export function parseJsonDocument(
  rawText: string,
  mode: 'json' | 'jsonl',
  options?: { readonly truncated?: boolean },
): ParsedJsonDocument {
  const clean = rawText.startsWith('\uFEFF') ? rawText.slice(1) : rawText;
  if (clean.trim() === '') {
    return {
      kind: mode,
      root: null,
      lines: [],
      error: 'Empty document',
      errorCount: 0,
      table: null,
    };
  }

  if (mode === 'json') {
    try {
      const rawParsed: unknown = JSON.parse(clean);
      const parsed = toJsonValue(rawParsed);
      const table = Array.isArray(parsed) ? buildObjectArrayTable(parsed) : null;
      return {
        kind: 'json',
        root: parsed,
        lines: [],
        error: null,
        errorCount: 0,
        table,
      };
    } catch (err) {
      return {
        kind: 'json',
        root: null,
        lines: [],
        error: err instanceof Error ? err.message : 'Invalid JSON',
        errorCount: 1,
        table: null,
      };
    }
  }

  const rawLines = clean.replace(/\r\n/gu, '\n').replace(/\r/gu, '\n').split('\n');
  if (options?.truncated === true && rawLines.length > 1 && !clean.endsWith('\n')) {
    rawLines.pop();
  }

  const records: JsonLineRecord[] = [];
  const validValues: JsonValue[] = [];
  let errorCount = 0;

  for (let i = 0; i < rawLines.length; i += 1) {
    const raw = (rawLines[i] ?? '').trim();
    if (raw === '') {
      continue;
    }
    try {
      const rawParsed: unknown = JSON.parse(raw);
      const value = toJsonValue(rawParsed);
      records.push({ line: i + 1, value, raw });
      validValues.push(value);
    } catch (err) {
      errorCount += 1;
      records.push({
        line: i + 1,
        error: err instanceof Error ? err.message : 'Invalid JSON line',
        raw,
      });
    }
  }

  const objectValues = validValues.filter(isPlainJsonObject);
  const table = objectValues.length > 0 ? buildObjectArrayTable(objectValues) : null;

  return {
    kind: 'jsonl',
    root: validValues,
    lines: records,
    error: validValues.length === 0 && errorCount > 0 ? 'No valid JSON lines found' : null,
    errorCount,
    table,
  };
}
