import type {
  CanvasArtifactEvent,
  CanvasSuggestedAction,
  CanvasTodoItem,
  CanvasToolEditEvent,
  CanvasToolExecEvent,
  CanvasToolLocation,
} from '../../types/canvas';
import type { ChatAttachment } from '../../lib/chat-attachments';
import type { HtmlRenderRef } from './html-render-events';
import type { ConversationTurn } from './chat-turn-rail';
import {
  isAssistantTurn,
  isStepGroup,
  type AssistantTurn,
  type StreamDisplayItem,
  type TurnDisplayItem,
} from './stream-coalescer';
import { extractSuggestedActionsFromMarkdown } from './suggested-actions';

export type AgentStreamKind =
  | 'text'
  | 'thinking'
  | 'tool_start'
  | 'tool_end'
  | 'activity'
  | 'patch'
  | 'board_dirty'
  | 'suggested_actions'
  | 'todos'
  | 'focus'
  | 'compaction'
  | 'html_render'
  | 'error';

export interface AgentStreamEvent {
  readonly id: string;
  readonly kind: AgentStreamKind;
  readonly label?: string;
  readonly body: string;
  readonly role?: 'user' | 'assistant';
  readonly messageId?: string;
  readonly timestamp?: string;
  readonly taskId?: string;
  readonly agent?: string;
  readonly tool?: string;
  readonly status?: string;
  readonly rawPatchJSON?: string;
  readonly patchOp?: string;
  /** True when the stream event carried a `board_dirty` marker (canvas write happened). */
  readonly board_dirty?: boolean;
  readonly suggestedActions?: readonly CanvasSuggestedAction[];
  readonly attachments?: readonly ChatAttachment[];
  readonly artifact?: CanvasArtifactEvent;
  readonly toolKind?: string;
  readonly parentTaskId?: string;
  readonly durationMs?: number;
  readonly edit?: CanvasToolEditEvent;
  readonly exec?: CanvasToolExecEvent;
  readonly locations?: readonly CanvasToolLocation[];
  readonly todos?: readonly CanvasTodoItem[];
  /** The page an `html_render` part published, or the one a render tool step reported. */
  readonly htmlRender?: HtmlRenderRef;
}

export function toolIcon(label: string | undefined): string {
  const tool = (label ?? '').split(/[\s(]/u)[0]?.toLowerCase() ?? '';
  if (tool.includes('read')) {
    return 'i-mdi-file-eye-outline';
  }
  if (tool.includes('edit') || tool.includes('write')) {
    return 'i-mdi-file-edit-outline';
  }
  if (tool.includes('test') || tool.includes('run')) {
    return 'i-mdi-flask-outline';
  }
  if (tool.includes('search') || tool.includes('grep')) {
    return 'i-mdi-magnify';
  }
  return 'i-mdi-console-line';
}

export function kindBadge(kind: AgentStreamKind): string {
  if (kind === 'error') {
    return 'bg-danger-bg text-danger border-line';
  }
  if (kind === 'tool_end') {
    return 'bg-success-bg text-success border-line';
  }
  if (kind === 'thinking') {
    return 'bg-purple-bg text-purple border-line';
  }
  return 'bg-panel text-muted border-line';
}

export function isCopyableKind(kind: AgentStreamKind): boolean {
  return kind === 'text' || kind === 'thinking' || kind === 'error';
}

export function isUserStart(event: AgentStreamEvent): boolean {
  return event.role === 'user' || event.label === 'You';
}

export function streamEventsForEntityScan(turn: AssistantTurn): readonly AgentStreamEvent[] {
  const events: AgentStreamEvent[] = [];
  for (const part of turn.parts) {
    if (isStepGroup(part)) {
      for (const step of part.steps) {
        if (step.stepKind !== 'tool') {
          continue;
        }
        const body = step.outputBody.trim() !== '' ? step.outputBody : step.body;
        events.push({
          id: `${part.id}:${step.id}`,
          kind: 'tool_end',
          body,
          tool: step.tool,
          label: step.label,
        });
      }
      continue;
    }
    if (part.kind === 'tool_end' || part.kind === 'patch') {
      events.push(part);
    }
  }
  return events;
}

export function formatTimeLabel(raw: string | undefined): string {
  if (raw === undefined || raw.trim() === '') {
    return '--:--';
  }
  const parsed = Date.parse(raw);
  if (Number.isNaN(parsed)) {
    return '--:--';
  }
  const date = new Date(parsed);
  const hours = String(date.getHours()).padStart(2, '0');
  const minutes = String(date.getMinutes()).padStart(2, '0');
  return `${hours}:${minutes}`;
}

export function eventTimeLabel(event: AgentStreamEvent): string {
  return formatTimeLabel(event.timestamp);
}

const MS_MINUTE = 60_000;
const MS_HOUR = 60 * MS_MINUTE;
const MS_DAY = 24 * MS_HOUR;
const DAYS_IN_WEEK = 7;

/** "just now", "5m ago", "2h ago", "3d ago"; older than a week shows the date. */
export function formatSentAgo(raw: string | undefined, nowMs: number): string {
  if (raw === undefined || raw.trim() === '') {
    return '--';
  }
  const parsed = Date.parse(raw);
  if (Number.isNaN(parsed)) {
    return '--';
  }
  const diff = Math.max(0, nowMs - parsed);
  if (diff < MS_MINUTE) {
    return 'just now';
  }
  if (diff < MS_HOUR) {
    return `${Math.floor(diff / MS_MINUTE)}m ago`;
  }
  if (diff < MS_DAY) {
    return `${Math.floor(diff / MS_HOUR)}h ago`;
  }
  const days = Math.floor(diff / MS_DAY);
  if (days < DAYS_IN_WEEK) {
    return `${days}d ago`;
  }
  return new Date(parsed).toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
}

function cleanSnippet(raw: string, max: number): string {
  const collapsed = raw.replace(/\s+/gu, ' ').trim();
  if (collapsed.length <= max) {
    return collapsed;
  }
  return `${collapsed.slice(0, max).trim()}…`;
}

interface TurnBucket {
  anchorId: string;
  prompt: string;
  timestamp: string | undefined;
  preview: string;
}

function previewForItem(bucket: TurnBucket, item: StreamDisplayItem): string {
  if (bucket.preview !== '') {
    return bucket.preview;
  }
  if (item.kind === 'step_group') {
    const headline = item.summaryHeadline.trim() !== '' ? item.summaryHeadline : item.activeTitle;
    return headline.trim() === '' ? bucket.preview : cleanSnippet(headline, 160);
  }
  if (item.kind === 'text' && item.role !== 'user' && item.label !== 'You') {
    return item.body.trim() === '' ? bucket.preview : cleanSnippet(item.body, 160);
  }
  if (item.kind === 'thinking' || item.kind === 'tool_start' || item.kind === 'tool_end') {
    const label = (item.label ?? item.kind).trim();
    const body = cleanSnippet(item.body, 120);
    return body === '' ? label : `${label}: ${body}`;
  }
  if (item.kind === 'activity' || item.kind === 'error') {
    const label = (item.label ?? '').trim();
    const body = cleanSnippet(item.body, 120);
    if (label !== '' && body !== '') {
      return `${label}: ${body}`;
    }
    return label !== '' ? label : body;
  }
  return bucket.preview;
}

export function buildConversationTurns(
  events: readonly StreamDisplayItem[],
): readonly ConversationTurn[] {
  const buckets: TurnBucket[] = [];
  for (const item of events) {
    if (item.kind === 'step_group') {
      const current = buckets[buckets.length - 1];
      if (current === undefined) {
        buckets.push({
          anchorId: item.id,
          prompt: 'Thread start',
          timestamp: undefined,
          preview: previewForItem(
            { anchorId: item.id, prompt: '', timestamp: undefined, preview: '' },
            item,
          ),
        });
        continue;
      }
      buckets[buckets.length - 1] = {
        ...current,
        preview: previewForItem(current, item),
      };
      continue;
    }
    if (isUserStart(item)) {
      buckets.push({
        anchorId: item.id,
        prompt: cleanSnippet(item.body, 140) || cleanSnippet(item.label ?? 'You', 140),
        timestamp: item.timestamp,
        preview: '',
      });
      continue;
    }
    const current = buckets[buckets.length - 1];
    if (current === undefined) {
      buckets.push({
        anchorId: item.id,
        prompt: 'Thread start',
        timestamp: item.timestamp,
        preview: previewForItem(
          { anchorId: item.id, prompt: '', timestamp: item.timestamp, preview: '' },
          item,
        ),
      });
      continue;
    }
    buckets[buckets.length - 1] = {
      ...current,
      preview: previewForItem(current, item),
    };
  }
  const total = buckets.length;
  return buckets.map((bucket, position) => ({
    index: position + 1,
    total,
    anchorId: bucket.anchorId,
    prompt: bucket.prompt === '' ? 'Assistant reply' : bucket.prompt,
    preview: bucket.preview,
    timeLabel: formatTimeLabel(bucket.timestamp),
  }));
}

export async function copyTextBody(text: string): Promise<boolean> {
  if (text.trim() === '') {
    return false;
  }
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    // Fall through to legacy execCommand copy.
  }
  const area = document.createElement('textarea');
  area.value = text;
  document.body.appendChild(area);
  area.select();
  try {
    const ok = document.execCommand('copy');
    area.remove();
    return ok;
  } catch {
    area.remove();
    return false;
  }
}

export function cleanedAssistantCopyText(raw: string): string {
  return extractSuggestedActionsFromMarkdown(raw).cleanedMarkdown.trim();
}

export function findOutlineTarget(root: HTMLElement, anchorId: string): HTMLElement | null {
  const candidates = root.querySelectorAll<HTMLElement>(
    '[data-outline-anchor], [data-turn-anchor]',
  );
  for (const node of candidates) {
    if (node.getAttribute('data-outline-anchor') === anchorId) {
      return node;
    }
  }
  for (const node of candidates) {
    if (node.getAttribute('data-turn-anchor') === anchorId) {
      return node;
    }
  }
  return null;
}

/**
 * Parts folded into a turn's work log. Errors stay outside the fold so they remain
 * visible while the fold is collapsed.
 */
export function isStreamWorkPart(part: StreamDisplayItem): boolean {
  if (isStepGroup(part)) {
    return true;
  }
  return part.kind === 'activity';
}

/**
 * Maps every rendered `[data-turn-anchor]` item id (both user prompts and assistant replies)
 * to its 1-based conversation turn index so tall turns stay tracked when user bubbles scroll offscreen.
 */
export function buildTurnAnchorIndexMap(
  displayItems: readonly StreamDisplayItem[],
  turnItems: readonly TurnDisplayItem[],
  centered: boolean,
): ReadonlyMap<string, number> {
  const map = new Map<string, number>();
  let turnIndex = 0;
  if (centered) {
    for (const item of turnItems) {
      if (isAssistantTurn(item)) {
        if (turnIndex === 0) {
          turnIndex = 1;
        }
        map.set(item.id, turnIndex);
        continue;
      }
      turnIndex += 1;
      map.set(item.id, turnIndex);
    }
    return map;
  }
  for (const item of displayItems) {
    if (item.kind !== 'step_group' && isUserStart(item)) {
      turnIndex += 1;
      map.set(item.id, turnIndex);
      continue;
    }
    if (turnIndex === 0) {
      turnIndex = 1;
    }
    map.set(item.id, turnIndex);
  }
  return map;
}
