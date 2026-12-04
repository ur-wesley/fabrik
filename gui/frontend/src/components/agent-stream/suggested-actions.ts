import { isBuildFlowActionName } from '../../lib/build-flow-actions';
import { isPlainRecord, isUnknownArray } from '../../lib/record-utils';
import {
  isCanvasChatAgentId,
  type CanvasChatAgentId,
  type CanvasSuggestedAction,
  type SuggestedActionKind,
} from '../../types/canvas';
import type { AgentStreamEvent } from './agent-stream-console';

export interface AgentHandoffDirective {
  readonly agent: CanvasChatAgentId;
  readonly reason?: string;
}

export interface MarkdownSuggestedActionsResult {
  readonly actions: readonly CanvasSuggestedAction[];
  readonly handoff?: AgentHandoffDirective | null;
  readonly cleanedMarkdown: string;
}

const MAX_SUGGESTED_ACTIONS = 5;
const MAX_LABEL_CHARS = 56;
const MAX_PROSE_ITEM_CHARS = 180;

const FENCED_ACTIONS_RE = /```(?:actions|suggestions)\s*\r?\n([\s\S]*?)```/giu;
const FENCED_HANDOFF_RE = /```handoff\s*\r?\n([\s\S]*?)```/giu;
const FENCED_JSON_ACTIONS_RE = /```(?:json|text)?\s*\r?\n(\s*\[[\s\S]*?\])\s*\r?\n```/giu;
const NEXT_SECTION_HEADER_RE =
  /^(?:(?:#{1,4}\s*|\*{1,2})?(?:next(?:\s+actions|\s+steps)?|suggested(?:\s+actions|\s+steps)?)(?:\*{1,2})?\s*:\s*(.*)|#{1,4}\s*(?:next(?:\s+actions|\s+steps)?|suggested(?:\s+actions|\s+steps)?)\s*)$/iu;
const LIST_ITEM_RE = /^(?:[-*+]|\d+[.)])\s+(.+)$/u;

function normalizeKind(raw: unknown, prompt: string): SuggestedActionKind {
  if (
    raw === 'send' ||
    raw === 'draft' ||
    raw === 'slash' ||
    raw === 'confirm' ||
    raw === 'action'
  ) {
    return raw;
  }
  if (prompt.trim().startsWith('/')) {
    return 'slash';
  }
  return 'send';
}

function cleanInlineMarkdown(raw: string): string {
  return raw
    .replace(/\*\*([^*]+)\*\*/gu, '$1')
    .replace(/\*([^*]+)\*/gu, '$1')
    .replace(/`([^`]+)`/gu, '$1')
    .replace(/\[([^\]]+)\]\([^)]+\)/gu, '$1')
    .replace(/\s+/gu, ' ')
    .trim();
}

function truncateLabel(text: string): string {
  if (text.length <= MAX_LABEL_CHARS) {
    return text;
  }
  return `${text.slice(0, MAX_LABEL_CHARS - 1).trimEnd()}…`;
}

function optionalTrimmedString(raw: unknown): string | undefined {
  if (typeof raw !== 'string') {
    return undefined;
  }
  const trimmed = raw.trim();
  return trimmed === '' ? undefined : trimmed;
}

function normalizeAction(
  candidate: {
    readonly id?: unknown;
    readonly label?: unknown;
    readonly prompt?: unknown;
    readonly kind?: unknown;
    readonly action?: unknown;
    readonly target?: unknown;
  },
  fallbackId: string,
): CanvasSuggestedAction | null {
  const prompt = typeof candidate.prompt === 'string' ? candidate.prompt.trim() : '';
  const rawLabel = typeof candidate.label === 'string' ? candidate.label.trim() : '';
  const finalPrompt = prompt !== '' ? prompt : rawLabel;
  if (finalPrompt === '') {
    return null;
  }
  const finalLabel = rawLabel !== '' ? rawLabel : truncateLabel(finalPrompt);
  const id =
    typeof candidate.id === 'string' && candidate.id.trim() !== '' ? candidate.id : fallbackId;
  const action = optionalTrimmedString(candidate.action);
  const target = optionalTrimmedString(candidate.target);
  const kind: SuggestedActionKind =
    action !== undefined && isBuildFlowActionName(action)
      ? 'action'
      : normalizeKind(candidate.kind, finalPrompt);
  return {
    id,
    label: finalLabel,
    prompt: finalPrompt,
    kind,
    ...(action !== undefined ? { action } : {}),
    ...(target !== undefined ? { target } : {}),
  };
}

function pushParsedEntry(out: CanvasSuggestedAction[], entry: unknown, startIndex: number): void {
  if (typeof entry === 'string') {
    const action = normalizeAction({ prompt: entry }, `md-${startIndex + out.length}`);
    if (action !== null) {
      out.push(action);
    }
    return;
  }
  if (typeof entry !== 'object' || entry === null) {
    return;
  }
  const rec = new Map(Object.entries(entry));
  const action = normalizeAction(
    {
      id: rec.get('id'),
      label: rec.get('label'),
      prompt: rec.get('prompt'),
      kind: rec.get('kind'),
      action: rec.get('action'),
      target: rec.get('target'),
    },
    `md-${startIndex + out.length}`,
  );
  if (action !== null) {
    out.push(action);
  }
}

function parseFencedBlock(raw: string, startIndex: number): readonly CanvasSuggestedAction[] {
  const trimmed = raw.trim();
  if (trimmed === '') {
    return [];
  }
  if (trimmed.startsWith('[')) {
    try {
      const parsed: unknown = JSON.parse(trimmed);
      if (Array.isArray(parsed)) {
        const out: CanvasSuggestedAction[] = [];
        for (const entry of parsed) {
          pushParsedEntry(out, entry, startIndex);
        }
        return out;
      }
    } catch {
      // Partial or malformed JSON block (e.g. mid-stream): don't emit raw JSON syntax lines as pills.
      return [];
    }
  }
  if (trimmed.startsWith('{')) {
    return [];
  }
  const out: CanvasSuggestedAction[] = [];
  for (const line of trimmed.split(/\r?\n/u)) {
    const cleanedLine = line.replace(/^(?:[-*+]|\d+[.)])\s+/u, '').trim();
    if (cleanedLine === '') {
      continue;
    }
    const pipeIdx = cleanedLine.indexOf('|');
    if (pipeIdx > 0) {
      const label = cleanInlineMarkdown(cleanedLine.slice(0, pipeIdx));
      const prompt = cleanInlineMarkdown(cleanedLine.slice(pipeIdx + 1));
      const action = normalizeAction({ label, prompt }, `md-${startIndex + out.length}`);
      if (action !== null) {
        out.push(action);
      }
      continue;
    }
    const text = cleanInlineMarkdown(cleanedLine);
    const action = normalizeAction({ label: text, prompt: text }, `md-${startIndex + out.length}`);
    if (action !== null) {
      out.push(action);
    }
  }
  return out;
}

function parseStrictActionJSONArray(
  raw: string,
  startIndex: number,
): readonly CanvasSuggestedAction[] {
  const trimmed = raw.trim();
  if (!trimmed.startsWith('[')) {
    return [];
  }
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (!isUnknownArray(parsed) || parsed.length === 0) {
      return [];
    }
    const out: CanvasSuggestedAction[] = [];
    for (const entry of parsed) {
      if (!isPlainRecord(entry)) {
        return [];
      }
      const labelVal = entry['label'];
      const promptVal = entry['prompt'];
      if (typeof labelVal !== 'string' || typeof promptVal !== 'string') {
        return [];
      }
      const action = normalizeAction(
        {
          id: entry['id'],
          label: labelVal,
          prompt: promptVal,
          kind: entry['kind'],
          action: entry['action'],
          target: entry['target'],
        },
        `md-${startIndex + out.length}`,
      );
      if (action === null) {
        return [];
      }
      out.push(action);
    }
    return out;
  } catch {
    return [];
  }
}

function parseNextSectionActions(
  source: string,
  startIndex: number,
): readonly CanvasSuggestedAction[] {
  const lines = source.split(/\r?\n/u);
  let headerIdx = -1;
  let inlineTail = '';
  for (let i = lines.length - 1; i >= 0; i -= 1) {
    const line = (lines[i] ?? '').trim();
    const match = NEXT_SECTION_HEADER_RE.exec(line);
    if (match !== null) {
      headerIdx = i;
      inlineTail = (match[1] ?? '').replace(/^\*+|\*+$/gu, '').trim();
      break;
    }
  }
  if (headerIdx === -1) {
    return [];
  }
  const out: CanvasSuggestedAction[] = [];
  if (
    inlineTail !== '' &&
    inlineTail.length <= MAX_PROSE_ITEM_CHARS &&
    (inlineTail.trim().startsWith('/') || inlineTail.includes('|'))
  ) {
    const cleaned = cleanInlineMarkdown(inlineTail);
    const action = normalizeAction(
      { label: truncateLabel(cleaned), prompt: cleaned },
      `md-${startIndex + out.length}`,
    );
    if (action !== null) {
      out.push(action);
    }
  }
  for (let i = headerIdx + 1; i < lines.length; i += 1) {
    const line = (lines[i] ?? '').trim();
    if (line === '') {
      if (out.length > 0) {
        break;
      }
      continue;
    }
    const listMatch = LIST_ITEM_RE.exec(line);
    if (listMatch === null) {
      if (out.length > 0) {
        break;
      }
      continue;
    }
    const rawItem = (listMatch[1] ?? '').trim();
    const cleaned = cleanInlineMarkdown(rawItem);
    if (cleaned === '' || cleaned.length > MAX_PROSE_ITEM_CHARS) {
      continue;
    }
    const action = normalizeAction(
      { label: truncateLabel(cleaned), prompt: cleaned },
      `md-${startIndex + out.length}`,
    );
    if (action !== null) {
      out.push(action);
    }
  }
  return out;
}

function deduplicateActions(
  actions: readonly CanvasSuggestedAction[],
): readonly CanvasSuggestedAction[] {
  const seen = new Set<string>();
  const out: CanvasSuggestedAction[] = [];
  for (const action of actions) {
    const key = action.prompt.trim().toLowerCase();
    if (key === '' || seen.has(key)) {
      continue;
    }
    seen.add(key);
    out.push(action);
    if (out.length >= MAX_SUGGESTED_ACTIONS) {
      break;
    }
  }
  return out;
}

function parseHandoffBlock(raw: string): AgentHandoffDirective | null {
  const trimmed = raw.trim();
  if (!trimmed.startsWith('{')) {
    return null;
  }
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (!isPlainRecord(parsed)) {
      return null;
    }
    const agentRaw = parsed['agent'];
    if (typeof agentRaw !== 'string') {
      return null;
    }
    const agent = agentRaw.trim().toLowerCase();
    if (!isCanvasChatAgentId(agent)) {
      return null;
    }
    const reason = optionalTrimmedString(parsed['reason']);
    return reason !== undefined ? { agent, reason } : { agent };
  } catch {
    return null;
  }
}

export function extractAgentHandoffFromMarkdown(source: string): AgentHandoffDirective | null {
  if (source.trim() === '') {
    return null;
  }
  let last: AgentHandoffDirective | null = null;
  for (const match of source.matchAll(FENCED_HANDOFF_RE)) {
    const parsed = parseHandoffBlock(match[1] ?? '');
    if (parsed !== null) {
      last = parsed;
    }
  }
  return last;
}

export function extractSuggestedActionsFromMarkdown(
  source: string,
): MarkdownSuggestedActionsResult {
  if (source.trim() === '') {
    return { actions: [], handoff: null, cleanedMarkdown: source };
  }
  let handoff: AgentHandoffDirective | null = null;
  let stripped = source.replace(FENCED_HANDOFF_RE, (full, inner: string) => {
    const parsed = parseHandoffBlock(inner);
    if (parsed === null) {
      return full;
    }
    handoff = parsed;
    return '';
  });
  const fencedActions: CanvasSuggestedAction[] = [];
  stripped = stripped.replace(FENCED_ACTIONS_RE, (_full, inner: string) => {
    const parsed = parseFencedBlock(inner, fencedActions.length);
    fencedActions.push(...parsed);
    return parsed.length > 0 ? '' : _full;
  });
  stripped = stripped.replace(FENCED_JSON_ACTIONS_RE, (full, inner: string) => {
    const parsed = parseStrictActionJSONArray(inner, fencedActions.length);
    if (parsed.length === 0) {
      return full;
    }
    fencedActions.push(...parsed);
    return '';
  });
  stripped = stripped.replace(/\n{3,}/gu, '\n\n').trimEnd();

  if (fencedActions.length > 0) {
    return {
      actions: deduplicateActions(fencedActions),
      handoff,
      cleanedMarkdown: stripped,
    };
  }

  const nextActions = parseNextSectionActions(stripped, 0);
  return {
    actions: deduplicateActions(nextActions),
    handoff,
    cleanedMarkdown: stripped,
  };
}

export function collectTurnSuggestedActions(
  events: readonly AgentStreamEvent[],
  assistantEventIndex: number,
): readonly CanvasSuggestedAction[] {
  const target = events[assistantEventIndex];
  if (target === undefined || target.kind !== 'text') {
    return [];
  }
  let turnStart = 0;
  for (let i = assistantEventIndex - 1; i >= 0; i -= 1) {
    const prev = events[i];
    if (prev !== undefined && (prev.role === 'user' || prev.label === 'You')) {
      turnStart = i + 1;
      break;
    }
  }
  const collected: CanvasSuggestedAction[] = [];
  for (let i = turnStart; i <= assistantEventIndex; i += 1) {
    const item = events[i];
    if (item === undefined) {
      continue;
    }
    if (item.kind === 'suggested_actions' && Array.isArray(item.suggestedActions)) {
      const actionsList: readonly unknown[] = item.suggestedActions;
      for (const action of actionsList) {
        if (typeof action !== 'object' || action === null) continue;
        const rec = new Map(Object.entries(action));
        const normalized = normalizeAction(
          {
            id: rec.get('id'),
            label: rec.get('label'),
            prompt: rec.get('prompt'),
            kind: rec.get('kind'),
            action: rec.get('action'),
            target: rec.get('target'),
          },
          `evt-${i}-${collected.length}`,
        );
        if (normalized !== null) {
          collected.push(normalized);
        }
      }
    }
  }
  const fromMarkdown = extractSuggestedActionsFromMarkdown(target.body).actions;
  collected.push(...fromMarkdown);
  return deduplicateActions(collected);
}
