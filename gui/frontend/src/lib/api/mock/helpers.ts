export function strArg(args: readonly unknown[], index: number, fallback = ''): string {
  const value = args[index];
  return typeof value === 'string' && value !== '' ? value : fallback;
}

export function rawStrArg(args: readonly unknown[], index: number, fallback = ''): string {
  const value = args[index];
  return typeof value === 'string' ? value : fallback;
}

export function numArg(args: readonly unknown[], index: number, fallback = 0): number {
  const value = args[index];
  return typeof value === 'number' && Number.isFinite(value) ? value : fallback;
}

export function boolArg(args: readonly unknown[], index: number): boolean {
  return args[index] === true;
}

export function objArg(args: readonly unknown[], index: number): object | null {
  const value = args[index];
  return typeof value === 'object' && value !== null && !Array.isArray(value) ? value : null;
}

export function strProp(obj: object | null, key: string, fallback = ''): string {
  if (obj === null) {
    return fallback;
  }
  const value: unknown = Reflect.get(obj, key);
  return typeof value === 'string' && value !== '' ? value : fallback;
}

export function rawStrProp(obj: object | null, key: string, fallback = ''): string {
  if (obj === null) {
    return fallback;
  }
  const value: unknown = Reflect.get(obj, key);
  return typeof value === 'string' ? value : fallback;
}

export function numProp(obj: object | null, key: string, fallback = 0): number {
  if (obj === null) {
    return fallback;
  }
  const value: unknown = Reflect.get(obj, key);
  return typeof value === 'number' && Number.isFinite(value) ? value : fallback;
}

export function strArrayProp(obj: object | null, key: string): string[] {
  if (obj === null) {
    return [];
  }
  const value: unknown = Reflect.get(obj, key);
  return Array.isArray(value)
    ? value.filter((item): item is string => typeof item === 'string')
    : [];
}

export function strRecordProp(obj: object | null, key: string): Record<string, string> {
  if (obj === null) {
    return {};
  }
  const value: unknown = Reflect.get(obj, key);
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    return {};
  }
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(value)) {
    if (typeof v === 'string') {
      out[k] = v;
    }
  }
  return out;
}
