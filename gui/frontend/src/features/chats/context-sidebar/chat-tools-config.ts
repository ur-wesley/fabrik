import { isPlainRecord } from '../../../lib/record-utils';

export interface ParsedToolsConfig {
  readonly skills: Record<string, boolean>;
  readonly mcp: Record<string, boolean>;
}

function extractBoolMap(raw: unknown): Record<string, boolean> {
  const out: Record<string, boolean> = {};
  if (!isPlainRecord(raw)) {
    return out;
  }
  for (const [k, v] of Object.entries(raw)) {
    if (typeof v === 'boolean' && k.trim() !== '') {
      out[k.trim()] = v;
    }
  }
  return out;
}

export function parseToolsConfigJSON(raw: string | null | undefined): ParsedToolsConfig {
  const clean = (raw ?? '').trim();
  if (clean === '' || clean === '{}') {
    return { skills: {}, mcp: {} };
  }
  try {
    const parsed: unknown = JSON.parse(clean);
    if (!isPlainRecord(parsed)) {
      return { skills: {}, mcp: {} };
    }
    return {
      skills: extractBoolMap(parsed['skills']),
      mcp: extractBoolMap(parsed['mcp']),
    };
  } catch {
    return { skills: {}, mcp: {} };
  }
}

export interface ApplyToolsOverrideInput {
  readonly raw: string | null | undefined;
  readonly kind: 'skills' | 'mcp';
  readonly key: string;
  readonly nextEnabled: boolean;
  readonly defaultEnabled: boolean;
}

export function applyToolsConfigOverride(input: ApplyToolsOverrideInput): string {
  const parsed = parseToolsConfigJSON(input.raw);
  const nextSkills = { ...parsed.skills };
  const nextMcp = { ...parsed.mcp };
  const bucket = input.kind === 'skills' ? nextSkills : nextMcp;
  const cleanKey = input.key.trim();
  if (cleanKey !== '') {
    if (input.nextEnabled === input.defaultEnabled) {
      delete bucket[cleanKey];
    } else {
      bucket[cleanKey] = input.nextEnabled;
    }
  }
  const out: { skills?: Record<string, boolean>; mcp?: Record<string, boolean> } = {};
  if (Object.keys(nextSkills).length > 0) {
    out.skills = nextSkills;
  }
  if (Object.keys(nextMcp).length > 0) {
    out.mcp = nextMcp;
  }
  return JSON.stringify(out);
}
