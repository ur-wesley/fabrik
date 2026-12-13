import { normalizeSubagentModels, type SubagentModelMap } from '../../../lib/build-orchestration';
import { isPlainRecord } from '../../../lib/record-utils';
import type { CanvasChatSessionToolsState } from '../../../types/canvas';

export interface ParsedToolsConfig {
  readonly skills: Record<string, boolean>;
  readonly mcp: Record<string, boolean>;
  readonly subagentModels: Record<string, string>;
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

/** Plain `Record<string, string>` view of a normalized subagent model map. */
function toSubagentRecord(models: SubagentModelMap): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(models)) {
    if (typeof value === 'string' && value.trim() !== '') {
      out[key] = value;
    }
  }
  return out;
}

function extractSubagentModels(raw: unknown): Record<string, string> {
  if (!isPlainRecord(raw)) {
    return {};
  }
  const models: Record<string, string> = {};
  for (const [k, v] of Object.entries(raw)) {
    if (typeof v === 'string') {
      models[k] = v;
    }
  }
  return toSubagentRecord(normalizeSubagentModels(models));
}

export function parseToolsConfigJSON(raw: string | null | undefined): ParsedToolsConfig {
  const clean = (raw ?? '').trim();
  if (clean === '' || clean === '{}') {
    return { skills: {}, mcp: {}, subagentModels: {} };
  }
  try {
    const parsed: unknown = JSON.parse(clean);
    if (!isPlainRecord(parsed)) {
      return { skills: {}, mcp: {}, subagentModels: {} };
    }
    return {
      skills: extractBoolMap(parsed['skills']),
      mcp: extractBoolMap(parsed['mcp']),
      subagentModels: extractSubagentModels(parsed['subagent_models']),
    };
  } catch {
    return { skills: {}, mcp: {}, subagentModels: {} };
  }
}

/** Folds `tools_config_json` overrides onto the server-reported skill and MCP state. */
export function applyClientToolsOverrides(
  base: CanvasChatSessionToolsState,
  configJSON: string,
): CanvasChatSessionToolsState {
  const parsed = parseToolsConfigJSON(configJSON);
  let hasOverrides = false;
  const skills = (base.skills ?? []).map((item) => {
    const ov = parsed.skills[item.id];
    const enabled = ov !== undefined ? ov : item.default_enabled;
    const overridden = enabled !== item.default_enabled;
    if (overridden) {
      hasOverrides = true;
    }
    return { ...item, enabled, overridden };
  });
  const mcp = (base.mcp ?? []).map((item) => {
    const available = item.available;
    const ov = parsed.mcp[item.name];
    const enabled = available && (ov !== undefined ? ov : item.default_enabled);
    const overridden = available && enabled !== item.default_enabled;
    if (overridden) {
      hasOverrides = true;
    }
    return { ...item, available, enabled, overridden };
  });
  return { ...base, skills, mcp, has_overrides: hasOverrides };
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
  return serializeToolOverrides(input.raw, {
    skills: nextSkills,
    mcp: nextMcp,
    subagentModels: parsed.subagentModels,
  });
}

export interface ApplySubagentModelOverrideInput {
  readonly raw: string | null | undefined;
  readonly agent: string;
  readonly nextModel: string;
  readonly globalDefault?: string;
}

/**
 * Sets, or clears, one per-thread subagent model in `tools_config_json`. Clearing (empty value,
 * or the same value as the global default) drops the key so the thread follows global settings.
 */
export function applySubagentModelOverride(input: ApplySubagentModelOverrideInput): string {
  const parsed = parseToolsConfigJSON(input.raw);
  const cleanAgent = input.agent.trim().toLowerCase();
  const nextModel = input.nextModel.trim();
  const globalDefault = (input.globalDefault ?? '').trim();
  const nextSubagentModels: Record<string, string> = { ...parsed.subagentModels };
  if (cleanAgent !== '') {
    if (nextModel === '' || (input.globalDefault !== undefined && nextModel === globalDefault)) {
      delete nextSubagentModels[cleanAgent];
    } else {
      nextSubagentModels[cleanAgent] = nextModel;
    }
  }
  const subagentModels = toSubagentRecord(normalizeSubagentModels(nextSubagentModels));
  return serializeToolOverrides(input.raw, { ...parsed, subagentModels });
}

/** Reset only the three tool settings owned by this panel. Ticket links and tracking belong to the thread. */
export function resetToolOverrides(raw: string | null | undefined): string {
  return serializeToolOverrides(raw, { skills: {}, mcp: {}, subagentModels: {} });
}

function serializeToolOverrides(raw: string | null | undefined, next: ParsedToolsConfig): string {
  const doc = toolDocument(raw);
  const settings = { skills: next.skills, mcp: next.mcp, subagent_models: next.subagentModels };
  for (const [key, values] of Object.entries(settings)) {
    // Reinsert in canonical order so equivalent settings serialize identically.
    delete doc[key];
    if (Object.keys(values).length > 0) doc[key] = values;
  }
  return JSON.stringify(doc);
}

function toolDocument(raw: string | null | undefined): Record<string, unknown> {
  try {
    const parsed: unknown = JSON.parse(raw ?? '{}');
    return isPlainRecord(parsed) ? parsed : {};
  } catch {
    return {};
  }
}
export function linkedIssueIds(raw: string | null | undefined): readonly string[] {
  const ids: unknown = toolDocument(raw)['linked_issues'];
  return Array.isArray(ids)
    ? [
        ...new Set(
          ids.filter(
            (item: unknown): item is string =>
              typeof item === 'string' && /^f-[a-z0-9-]+$/iu.test(item),
          ),
        ),
      ]
    : [];
}
export function withLinkedIssues(raw: string | null | undefined, ids: readonly string[]): string {
  const doc = toolDocument(raw);
  if (ids.length === 0) delete doc['linked_issues'];
  else doc['linked_issues'] = [...new Set(ids)];
  return JSON.stringify(doc);
}
