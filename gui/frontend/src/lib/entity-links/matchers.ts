import {
  FILE_REF_IN_TEXT,
  HEX_SUFFIX,
  parseEntityId,
  parseFabrikUri,
  parseFileRef,
  PREFIX_ALTERNATION,
} from './parse';
import { entityRefKey, type AppEntityRef, type EntityTextMatch } from './types';

const ENTITY_ID_GLOBAL = new RegExp(
  `(?:^|[^a-z0-9_])((?:${PREFIX_ALTERNATION})${HEX_SUFFIX})(?![0-9a-f])`,
  'giu',
);

const ENTITY_ID_IN_TEXT = new RegExp(
  `(?<![0-9a-f])((?:${PREFIX_ALTERNATION})${HEX_SUFFIX})(?![0-9a-f])`,
  'giu',
);

const SYM_ID_IN_TEXT = /\bsym:[^\s<>"']+/giu;

const CANVAS_AGENT_IN_TEXT =
  /(?:^|[^\w@])@?(canvas-(?:context|planner|tasks|writer|queue))(?![\w-])/giu;

export function pushUniqueEntityRef(
  out: AppEntityRef[],
  seen: Set<string>,
  ref: AppEntityRef,
): void {
  const key = entityRefKey(ref);
  if (!seen.has(key)) {
    seen.add(key);
    out.push(ref);
  }
}

export function findEntityRefsInText(text: string): readonly AppEntityRef[] {
  const out: AppEntityRef[] = [];
  const seen = new Set<string>();
  for (const match of text.matchAll(ENTITY_ID_GLOBAL)) {
    const full = match[1];
    if (full === undefined) {
      continue;
    }
    const ref = parseEntityId(full);
    if (ref !== null) {
      pushUniqueEntityRef(out, seen, ref);
    }
  }
  for (const match of text.matchAll(/\bsym:[^\s<>"']+/giu)) {
    const id = match[0]?.trim() ?? '';
    if (id !== '') {
      pushUniqueEntityRef(out, seen, { kind: 'symbol', id });
    }
  }
  for (const match of text.matchAll(/fabrik:\/\/[^/\s"'<>]+?\/[^/\s"'<>]+/giu)) {
    const ref = parseFabrikUri(match[0] ?? '');
    if (ref !== null) {
      pushUniqueEntityRef(out, seen, ref);
    }
  }
  return out;
}

function collectCanvasAgentMatches(text: string): EntityTextMatch[] {
  const matches: EntityTextMatch[] = [];
  for (const match of text.matchAll(CANVAS_AGENT_IN_TEXT)) {
    const full = match[0];
    const agentId = match[1];
    const start = match.index;
    if (full === undefined || agentId === undefined || start === undefined) {
      continue;
    }
    const inFull = full.indexOf(agentId);
    const idStart = start + (inFull >= 0 ? inFull : 0);
    matches.push({
      start: idStart,
      end: idStart + agentId.length,
      ref: { kind: 'agent', id: agentId.toLowerCase() },
    });
  }
  return matches;
}

function collectFileTextMatches(text: string): EntityTextMatch[] {
  const matches: EntityTextMatch[] = [];
  for (const match of text.matchAll(FILE_REF_IN_TEXT)) {
    const full = match[0];
    const rawPath = match[1];
    const start = match.index;
    if (full === undefined || rawPath === undefined || start === undefined) {
      continue;
    }
    const inFull = full.indexOf(rawPath);
    const pathStart = start + (inFull >= 0 ? inFull : 0);
    const label =
      rawPath +
      (match[2] !== undefined ? `:${match[2]}` : '') +
      (match[3] !== undefined ? `:${match[3]}` : '');
    const ref = parseFileRef(label);
    if (ref !== null) {
      matches.push({ start: pathStart, end: pathStart + label.length, ref });
    }
  }
  return matches;
}

function mergeEntityTextMatches(
  primary: readonly EntityTextMatch[],
  secondary: readonly EntityTextMatch[],
): EntityTextMatch[] {
  const combined = [...primary, ...secondary].toSorted((a, b) => a.start - b.start);
  const out: EntityTextMatch[] = [];
  let cursor = 0;
  for (const entry of combined) {
    if (entry.start < cursor) {
      continue;
    }
    out.push(entry);
    cursor = entry.end;
  }
  return out;
}

export function matchEntityIdsInPlainText(text: string): readonly EntityTextMatch[] {
  const matches: EntityTextMatch[] = [];
  for (const match of text.matchAll(ENTITY_ID_IN_TEXT)) {
    const id = match[1];
    const start = match.index;
    if (id === undefined || start === undefined) {
      continue;
    }
    const ref = parseEntityId(id);
    if (ref !== null) {
      matches.push({ start, end: start + match[0].length, ref });
    }
  }
  for (const match of text.matchAll(SYM_ID_IN_TEXT)) {
    const id = match[0]?.trim() ?? '';
    const start = match.index;
    if (id !== '' && start !== undefined) {
      matches.push({ start, end: start + match[0].length, ref: { kind: 'symbol', id } });
    }
  }
  return mergeEntityTextMatches(
    mergeEntityTextMatches(matches, collectFileTextMatches(text)),
    collectCanvasAgentMatches(text),
  );
}
