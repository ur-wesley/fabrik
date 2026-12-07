import { matchLeadingSlashCommand } from '../../lib/slash-commands';
import { AGENT_MENTIONS } from './chat-mentions';

export type MentionKind = 'agent' | 'mcp' | 'file';

export type DraftTokenKind = MentionKind | 'slash';

export type DraftToken = { readonly text: string; readonly kind: DraftTokenKind | null };

const MENTION_PATTERN = /(^|\s)(@[a-z0-9_.:/\\-]+)/giu;
const TRAILING_PUNCTUATION = /[.,;:]+$/u;
const AGENT_HANDLES: ReadonlySet<string> = new Set(
  AGENT_MENTIONS.map((agent) => agent.handle.toLowerCase()),
);

/** Classifies a mention core (trailing punctuation already removed, leading `@` kept). */
function classifyCore(core: string, knownPaths?: ReadonlySet<string>): MentionKind | null {
  const lower = core.toLowerCase();
  if (AGENT_HANDLES.has(lower)) {
    return 'agent';
  }
  if (lower.startsWith('@mcp:') && lower.length > '@mcp:'.length) {
    return 'mcp';
  }
  const remainder = core.slice(1).replace(/\\/gu, '/');
  if (remainder === '') {
    return null;
  }
  if (remainder.includes('/') || remainder.includes('.') || knownPaths?.has(remainder) === true) {
    return 'file';
  }
  return null;
}

/**
 * Splits a composer draft into plain text and recognised mention spans.
 * Concatenating every token's `text` always reproduces `draft` exactly.
 * Adjacent plain segments are merged.
 */
export function tokenizeMentions(
  draft: string,
  knownPaths?: ReadonlySet<string>,
): readonly DraftToken[] {
  const out: DraftToken[] = [];
  const push = (text: string, kind: DraftTokenKind | null): void => {
    if (text === '') {
      return;
    }
    const last = out[out.length - 1];
    if (kind === null && last !== undefined && last.kind === null) {
      out[out.length - 1] = { text: last.text + text, kind: null };
      return;
    }
    out.push({ text, kind });
  };

  const pattern = new RegExp(MENTION_PATTERN.source, MENTION_PATTERN.flags);
  const leadingSlash = matchLeadingSlashCommand(draft);
  let cursor = 0;
  if (leadingSlash !== null) {
    push(draft.slice(0, leadingSlash.start), null);
    push(draft.slice(leadingSlash.start, leadingSlash.end), 'slash');
    cursor = leadingSlash.end;
    pattern.lastIndex = cursor;
  }
  for (let match = pattern.exec(draft); match !== null; match = pattern.exec(draft)) {
    const lead = match[1] ?? '';
    const handle = match[2] ?? '';
    const start = match.index + lead.length;
    push(draft.slice(cursor, start), null);

    const trailing = TRAILING_PUNCTUATION.exec(handle)?.[0] ?? '';
    const core = handle.slice(0, handle.length - trailing.length);
    const kind = classifyCore(core, knownPaths);
    if (kind === null) {
      push(handle, null);
    } else {
      push(core, kind);
      push(trailing, null);
    }
    cursor = start + handle.length;
  }
  push(draft.slice(cursor), null);
  return out;
}
