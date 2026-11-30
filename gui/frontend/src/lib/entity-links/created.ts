import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import { findEntityRefsInText, pushUniqueEntityRef } from './matchers';
import { parseEntityId } from './parse';
import type { AppEntityRef } from './types';

const CREATION_TOOL_MARKERS = [
  'issue_create',
  'mem_save',
  'mem_save_prompt',
  'mem_session_summary',
  'canvas_patch',
  'canvas_promote',
  'canvas_think',
  'canvas_queue',
  'canvas_decide',
] as const;

const JSON_ENTITY_ID_KEYS = [
  'id',
  'issue_id',
  'thought_id',
  'epic_issue_id',
  'mem_obs_id',
  'session_id',
] as const;

function normalizeToolName(tool: string | undefined): string {
  return (tool ?? '')
    .trim()
    .toLowerCase()
    .replace(/^mcp__fabrik__/u, '')
    .replace(/^fabrik_/u, '')
    .replace(/^tools\.fabrik\./u, '');
}

function isCreationTool(tool: string | undefined, label: string | undefined): boolean {
  const name = normalizeToolName(tool);
  const labelText = (label ?? '').trim().toLowerCase();
  const hay = `${name} ${labelText}`;
  return CREATION_TOOL_MARKERS.some((marker) => hay.includes(marker));
}

function collectIdsFromJsonValue(value: unknown, out: AppEntityRef[], seen: Set<string>): void {
  if (value === null || value === undefined) {
    return;
  }
  if (typeof value === 'string') {
    const ref = parseEntityId(value);
    if (ref !== null) {
      pushUniqueEntityRef(out, seen, ref);
    }
    for (const nested of findEntityRefsInText(value)) {
      pushUniqueEntityRef(out, seen, nested);
    }
    return;
  }
  if (Array.isArray(value)) {
    for (const item of value) {
      collectIdsFromJsonValue(item, out, seen);
    }
    return;
  }
  if (typeof value === 'object') {
    for (const key of JSON_ENTITY_ID_KEYS) {
      const field: unknown = Reflect.get(value, key);
      if (typeof field === 'string') {
        collectIdsFromJsonValue(field, out, seen);
      }
    }
  }
}

export function extractCreatedEntitiesFromText(
  tool: string | undefined,
  body: string,
): readonly AppEntityRef[] {
  const name = normalizeToolName(tool);
  const bodyLower = body.toLowerCase();
  const relevant =
    isCreationTool(tool, undefined) ||
    CREATION_TOOL_MARKERS.some((marker) => name.includes(marker) || bodyLower.includes(marker));
  if (!relevant) {
    return [];
  }
  const out: AppEntityRef[] = [];
  const seen = new Set<string>();
  const trimmed = body.trim();
  if (trimmed.startsWith('{') || trimmed.startsWith('[')) {
    try {
      collectIdsFromJsonValue(JSON.parse(trimmed), out, seen);
    } catch {
      // Fall through to regex scan.
    }
  }
  for (const ref of findEntityRefsInText(body)) {
    pushUniqueEntityRef(out, seen, ref);
  }
  return out;
}

function appendRawPatchEntities(rawPatch: string, out: AppEntityRef[], seen: Set<string>): void {
  try {
    collectIdsFromJsonValue(JSON.parse(rawPatch), out, seen);
  } catch {
    for (const ref of findEntityRefsInText(rawPatch)) {
      pushUniqueEntityRef(out, seen, ref);
    }
  }
}

export function extractCreatedEntities(
  events: readonly AgentStreamEvent[],
): readonly AppEntityRef[] {
  const out: AppEntityRef[] = [];
  const seen = new Set<string>();
  for (const event of events) {
    if (event.kind !== 'tool_end' && event.kind !== 'patch') {
      continue;
    }
    for (const ref of extractCreatedEntitiesFromText(event.tool ?? event.label, event.body)) {
      pushUniqueEntityRef(out, seen, ref);
    }
    if (
      event.kind === 'patch' &&
      typeof event.rawPatchJSON === 'string' &&
      event.rawPatchJSON !== ''
    ) {
      appendRawPatchEntities(event.rawPatchJSON, out, seen);
    }
  }
  return out;
}
