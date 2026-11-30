import type { CanvasACPSession, CanvasPatchEvent } from '../../types/canvas';
import {
  CANVAS_PATCH_KIND_ACTIVITY,
  CANVAS_PATCH_KIND_BOARD_DIRTY,
  CANVAS_PATCH_KIND_CONFIRM,
  CANVAS_PATCH_KIND_ERROR,
  CANVAS_PATCH_KIND_PATCH,
  CANVAS_PATCH_KIND_SUGGESTED_ACTIONS,
  CANVAS_PATCH_KIND_TEXT,
  CANVAS_PATCH_KIND_THINKING,
  CANVAS_PATCH_KIND_TOOL_END,
  CANVAS_PATCH_KIND_TOOL_START,
} from '../../types/canvas';

export interface ChatThreadItem {
  readonly session: CanvasACPSession;
  readonly boardId: string;
  readonly boardTitle: string;
  readonly projectId: string;
  readonly projectTitle: string;
  readonly thoughtId: string | null;
  readonly thoughtTitle: string;
  readonly thoughtKind: string;
  readonly isHome: boolean;
}

export function parseScopeIds(raw: string | null | undefined): readonly string[] {
  if (raw === null || raw === undefined || raw.trim() === '') {
    return [];
  }
  try {
    const value: unknown = JSON.parse(raw);
    if (!Array.isArray(value)) {
      return [];
    }
    const out: string[] = [];
    for (const entry of value) {
      if (typeof entry === 'string' && entry.trim() !== '') {
        out.push(entry.trim());
      }
    }
    return out;
  } catch {
    return [];
  }
}

function extractFileRefEntry(entry: unknown): string | null {
  if (typeof entry === 'string') {
    const trimmed = entry.trim();
    return trimmed !== '' ? trimmed : null;
  }
  if (typeof entry !== 'object' || entry === null) {
    return null;
  }
  const fields = new Map<string, unknown>(Object.entries(entry));
  for (const key of ['path', 'file', 'filepath', 'symbol_id', 'node_id']) {
    const candidate = fields.get(key);
    if (typeof candidate === 'string' && candidate.trim() !== '') {
      return candidate.trim();
    }
  }
  return null;
}

export function parseFileRefs(raw: string | null | undefined): readonly string[] {
  if (raw === null || raw === undefined || raw.trim() === '') {
    return [];
  }
  try {
    const value: unknown = JSON.parse(raw);
    if (!Array.isArray(value)) {
      return [];
    }
    const out: string[] = [];
    for (const entry of value) {
      const ref = extractFileRefEntry(entry);
      if (ref !== null) {
        out.push(ref);
      }
    }
    return out;
  } catch {
    return [];
  }
}

export function providerBadgeVariant(provider: string): 'info' | 'purple' | 'success' | 'warning' {
  if (provider === 'cursor') {
    return 'purple';
  }
  if (provider === 'antigravity') {
    return 'success';
  }
  if (provider === 'claude') {
    return 'warning';
  }
  return 'info';
}

export function chatSessionTitle(entry: ChatThreadItem): string {
  const custom = (entry.session.title ?? '').trim();
  if (custom !== '') {
    return custom;
  }
  const thought = entry.thoughtTitle.trim();
  if (thought !== '') {
    return thought;
  }
  return 'Untitled thread';
}

const MAX_DERIVED_TITLE_LEN = 52;

const MAX_AUTO_TITLE_LEN = 52;

// Poll cadence for LLM-refined chat titles: the backend GenerateTitle spawns
// a full ACP session (typically 10-30s), so the frontend must keep polling
// well past the first paint. Delays are cumulative sleeps between refetches.
export const AUTO_TITLE_POLL_DELAYS_MS: readonly number[] = [2500, 6000, 15000, 30000];

export function sanitizeAutoTitle(raw: string): string {
  let s = raw.trim();
  if (s === '') {
    return '';
  }
  const nl = s.search(/[\r\n]/u);
  if (nl >= 0) {
    s = s.slice(0, nl).trim();
  }
  while (s.length >= 2) {
    const first = s[0];
    const last = s[s.length - 1];
    const paired =
      (first === '"' && last === '"') ||
      (first === "'" && last === "'") ||
      (first === '`' && last === '`');
    if (!paired) {
      break;
    }
    s = s.slice(1, -1).trim();
  }
  s = s.replace(/["'`“”‘’«»]+/gu, '').trim();
  s = s.replace(/[.!.…]+$/u, '').trim();
  s = s.replace(/\s+/gu, ' ').trim();
  if (s === '') {
    return '';
  }
  const runes = Array.from(s);
  if (runes.length <= MAX_AUTO_TITLE_LEN) {
    return s;
  }
  let cut = MAX_AUTO_TITLE_LEN;
  for (let i = MAX_AUTO_TITLE_LEN; i > Math.floor(MAX_AUTO_TITLE_LEN / 2); i -= 1) {
    if (runes[i] === ' ') {
      cut = i;
      break;
    }
  }
  return runes
    .slice(0, cut)
    .join('')
    .trim()
    .replace(/[.!.…]+$/u, '')
    .trim();
}

export function deriveChatTitle(message: string): string {
  const parts: string[] = [];
  for (const raw of message.trim().split('\n')) {
    let line = raw.trim().replace(/^[#>*]+/, '');
    if (line.startsWith('- ')) {
      line = line.slice(2);
    }
    line = line.trim();
    if (line !== '') {
      parts.push(line);
    }
  }
  let collapsed = parts.join(' ').replace(/\s+/g, ' ').trim();
  if (collapsed === '') {
    return '';
  }
  while (collapsed.startsWith('@')) {
    const spaceIdx = collapsed.indexOf(' ');
    if (spaceIdx === -1) {
      break;
    }
    const rest = collapsed.slice(spaceIdx + 1).trim();
    if (rest === '') {
      break;
    }
    collapsed = rest;
  }
  if (collapsed.length <= MAX_DERIVED_TITLE_LEN) {
    return collapsed;
  }
  let cut = MAX_DERIVED_TITLE_LEN;
  for (let i = MAX_DERIVED_TITLE_LEN; i > Math.floor(MAX_DERIVED_TITLE_LEN / 2); i -= 1) {
    if (collapsed[i] === ' ') {
      cut = i;
      break;
    }
  }
  return `${collapsed.slice(0, cut).trim()}…`;
}

export function shortModelLabel(model: string): string {
  const slash = model.indexOf('/');
  if (slash !== -1 && slash + 1 < model.length) {
    return model.slice(slash + 1);
  }
  return model;
}

export const CHAT_THREAD_HOVER_DELAY_MS = 300;
export const CHAT_THREAD_HOVER_CARD_WIDTH_PX = 288;
export const CHAT_THREAD_HOVER_CARD_GAP_PX = 8;
export const CHAT_THREAD_HOVER_CARD_MIN_BELOW_PX = 240;

export function shouldFlipHoverCard(
  anchorRight: number,
  viewportWidth: number,
  cardWidth: number = CHAT_THREAD_HOVER_CARD_WIDTH_PX,
  gap: number = CHAT_THREAD_HOVER_CARD_GAP_PX,
): boolean {
  return anchorRight + gap + cardWidth > viewportWidth;
}

export function shouldRaiseHoverCard(
  anchorBottom: number,
  viewportHeight: number,
  minBelow: number = CHAT_THREAD_HOVER_CARD_MIN_BELOW_PX,
  gap: number = CHAT_THREAD_HOVER_CARD_GAP_PX,
): boolean {
  return anchorBottom + gap + minBelow > viewportHeight;
}

export function isChatArchived(session: CanvasACPSession): boolean {
  return (session.archived_at ?? '') !== '';
}

export function formatChatTime(raw: string): string {
  if (raw.trim() === '') {
    return '—';
  }
  const parsed = Date.parse(raw);
  if (Number.isNaN(parsed)) {
    return raw;
  }
  return new Date(parsed).toLocaleString();
}

const MS_MINUTE = 60_000;
const MS_HOUR = 60 * MS_MINUTE;
const MS_DAY = 24 * MS_HOUR;
const DAYS_IN_WEEK = 7;

export function formatRelativeChatTime(raw: string, nowMs = Date.now()): string {
  if (raw.trim() === '') {
    return '—';
  }
  const parsed = Date.parse(raw);
  if (Number.isNaN(parsed)) {
    return raw;
  }
  const diff = Math.max(0, nowMs - parsed);
  if (diff < MS_MINUTE) {
    return 'now';
  }
  if (diff < MS_HOUR) {
    return `${Math.floor(diff / MS_MINUTE)}m`;
  }
  if (diff < MS_DAY) {
    return `${Math.floor(diff / MS_HOUR)}h`;
  }
  const days = Math.floor(diff / MS_DAY);
  if (days < DAYS_IN_WEEK) {
    return `${days}d`;
  }
  return new Date(parsed).toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
}

export {
  chatPinsKey,
  getPinned,
  isPinned,
  parsePins,
  serializePins,
  togglePin,
  togglePinned,
} from './chat-pins';

export function activeTimeForSession(session: {
  readonly created_at: string;
  readonly last_message_at?: unknown;
}): string {
  const value = session.last_message_at;
  if (typeof value === 'string' && value.trim() !== '') {
    return value;
  }
  return session.created_at;
}

export function compareChatThreadsDesc(a: ChatThreadItem, b: ChatThreadItem): number {
  return Date.parse(activeTimeForSession(b.session)) - Date.parse(activeTimeForSession(a.session));
}

export function thoughtKindIcon(kind: string): string {
  const normalized = kind.trim().toLowerCase();
  if (normalized === 'thread') {
    return 'i-mdi-message-text-outline';
  }
  if (normalized === 'discuss') {
    return 'i-mdi-call-split';
  }
  if (normalized === 'root') {
    return 'i-mdi-source-commit-start';
  }
  if (normalized === 'task') {
    return 'i-mdi-clipboard-check-outline';
  }
  if (normalized === 'build') {
    return 'i-mdi-hammer-wrench';
  }
  if (normalized === 'spec') {
    return 'i-mdi-file-document-edit-outline';
  }
  if (normalized === 'constraint') {
    return 'i-mdi-shield-lock-outline';
  }
  if (normalized === 'verify') {
    return 'i-mdi-check-decagram-outline';
  }
  if (normalized === 'context') {
    return 'i-mdi-folder-pound-outline';
  }
  if (normalized === 'note') {
    return 'i-mdi-note-text-outline';
  }
  return 'i-mdi-forum-outline';
}

export function canvasPatchKindOf(event: CanvasPatchEvent): string {
  const kind = typeof event.kind === 'string' ? event.kind.trim() : '';
  if (kind !== '') {
    return kind;
  }
  if (event.board_dirty === true) {
    return CANVAS_PATCH_KIND_BOARD_DIRTY;
  }
  if (event.confirm === true) {
    return CANVAS_PATCH_KIND_CONFIRM;
  }
  if (typeof event.op === 'string' && event.op.length > 0) {
    return CANVAS_PATCH_KIND_PATCH;
  }
  if (
    'suggested_actions' in event &&
    Array.isArray(event.suggested_actions) &&
    event.suggested_actions.length > 0
  ) {
    return CANVAS_PATCH_KIND_SUGGESTED_ACTIONS;
  }
  if (typeof event.reply === 'string' && event.reply.trim() !== '') {
    return CANVAS_PATCH_KIND_TEXT;
  }
  return '';
}

export function isPatchReplyChunk(event: CanvasPatchEvent): boolean {
  const kind = canvasPatchKindOf(event);
  if (
    kind === CANVAS_PATCH_KIND_THINKING ||
    kind === CANVAS_PATCH_KIND_TOOL_START ||
    kind === CANVAS_PATCH_KIND_TOOL_END ||
    kind === CANVAS_PATCH_KIND_ACTIVITY ||
    kind === CANVAS_PATCH_KIND_BOARD_DIRTY ||
    kind === CANVAS_PATCH_KIND_ERROR ||
    kind === CANVAS_PATCH_KIND_CONFIRM ||
    kind === CANVAS_PATCH_KIND_SUGGESTED_ACTIONS
  ) {
    return false;
  }
  if (kind === CANVAS_PATCH_KIND_PATCH) {
    return false;
  }
  return typeof event.reply === 'string' && event.reply !== '';
}

export {
  AGENT_MENTIONS,
  activeMentionQuery,
  extractMentionedAgents,
  extractMentionedFiles,
  extractMentionedMCPServers,
  filterMentionOptions,
  type AgentMentionOption,
  type ComposerMentionOption,
  type MCPServerMention,
} from './chat-mentions';
