import type { AgentStreamEvent } from './agent-stream-console';
import {
  coalesceStreamItems,
  groupAssistantTurns,
  isAssistantTurn,
  isStepGroup,
} from './stream-coalescer';
import { extractSuggestedActionsFromMarkdown } from './suggested-actions';

export type OutlineHeadingLevel = 1 | 2 | 3 | 4;

export interface ChatOutlineHeading {
  readonly anchorId: string;
  readonly level: OutlineHeadingLevel;
  readonly text: string;
}

export interface ChatOutlineTurn {
  readonly index: number;
  readonly anchorId: string;
  readonly prompt: string;
  readonly timeLabel: string;
  readonly isLive: boolean;
  readonly headings: readonly ChatOutlineHeading[];
}

export function formatOutlineTimeLabel(raw: string | undefined): string {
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

export function cleanOutlineSnippet(raw: string, max: number): string {
  const collapsed = raw.replace(/\s+/gu, ' ').trim();
  if (collapsed.length <= max) {
    return collapsed;
  }
  return `${collapsed.slice(0, max).trim()}…`;
}

function stripInlineMarkdown(raw: string): string {
  return raw
    .replace(/!\[([^\]]*)\]\([^)]*\)/gu, '$1')
    .replace(/\[([^\]]+)\]\([^)]*\)/gu, '$1')
    .replace(/`([^`]+)`/gu, '$1')
    .replace(/\*\*([^*]+)\*\*/gu, '$1')
    .replace(/__([^_]+)__/gu, '$1')
    .replace(/~~([^~]+)~~/gu, '$1')
    .replace(/(^|[\s(])\*([^*]+)\*(?=[\s).,!?;:]|$)/gu, '$1$2')
    .replace(/(^|[\s(])_([^_]+)_(?=[\s).,!?;:]|$)/gu, '$1$2')
    .replace(/\s+/gu, ' ')
    .trim();
}

function toHeadingLevel(hashes: string): OutlineHeadingLevel {
  if (hashes.length === 1) {
    return 1;
  }
  if (hashes.length === 2) {
    return 2;
  }
  if (hashes.length === 3) {
    return 3;
  }
  return 4;
}

/**
 * Extracts top-level ATX markdown headings (h1-h4) outside fenced code blocks
 * and blockquotes, matching the `.canvas-chat-prose > h1..h4` DOM order.
 */
export function extractMarkdownHeadings(
  markdown: string,
  scopeId: string,
): readonly ChatOutlineHeading[] {
  if (markdown.trim() === '' || scopeId.trim() === '') {
    return [];
  }
  const lines = markdown.split(/\r?\n/u);
  const headings: ChatOutlineHeading[] = [];
  let fenceChar: '`' | '~' | null = null;
  let fenceLen = 0;

  for (const line of lines) {
    const fenceOpen = line.match(/^\s{0,3}(`{3,}|~{3,})/u);
    if (fenceChar !== null) {
      const fenceClose = new RegExp(`^\\s{0,3}${fenceChar}{${fenceLen},}\\s*$`, 'u');
      if (fenceClose.test(line)) {
        fenceChar = null;
        fenceLen = 0;
      }
      continue;
    }
    if (fenceOpen !== null) {
      const marker = fenceOpen[1] ?? '';
      if (marker.length >= 3) {
        fenceChar = marker[0] === '~' ? '~' : '`';
        fenceLen = marker.length;
        continue;
      }
    }
    if (/^\s{0,3}>/u.test(line)) {
      continue;
    }
    const headingMatch = line.match(/^\s{0,3}(#{1,4})[ \t]+(.+?)\s*$/u);
    if (headingMatch === null) {
      continue;
    }
    const hashes = headingMatch[1] ?? '#';
    const rawText = (headingMatch[2] ?? '').replace(/[ \t]+#+\s*$/u, '');
    const text = stripInlineMarkdown(rawText);
    if (text === '') {
      continue;
    }
    headings.push({
      anchorId: `${scopeId}:h:${headings.length}`,
      level: toHeadingLevel(hashes),
      text,
    });
  }
  return headings;
}

interface MutableOutlineTurn {
  readonly index: number;
  readonly anchorId: string;
  readonly prompt: string;
  readonly timeLabel: string;
  isLive: boolean;
  readonly headings: ChatOutlineHeading[];
}

export function buildChatOutline(
  events: readonly AgentStreamEvent[],
  streaming = false,
): readonly ChatOutlineTurn[] {
  if (events.length === 0) {
    return [];
  }
  const filtered = events.filter((entry) => entry.kind !== 'suggested_actions');
  const displayItems = coalesceStreamItems(filtered, { streaming });
  const turnItems = groupAssistantTurns(displayItems, { streaming });
  const buckets: MutableOutlineTurn[] = [];

  for (const item of turnItems) {
    if (!isAssistantTurn(item)) {
      const prompt =
        cleanOutlineSnippet(item.body, 120) ||
        cleanOutlineSnippet(item.label ?? 'You', 120) ||
        'Prompt';
      buckets.push({
        index: buckets.length + 1,
        anchorId: item.id,
        prompt,
        timeLabel: formatOutlineTimeLabel(item.timestamp),
        isLive: false,
        headings: [],
      });
      continue;
    }

    const turnHeadings: ChatOutlineHeading[] = [];
    for (const part of item.parts) {
      if (!isStepGroup(part) && part.kind === 'text') {
        const cleaned = extractSuggestedActionsFromMarkdown(part.body).cleanedMarkdown;
        for (const h of extractMarkdownHeadings(cleaned, part.id)) {
          turnHeadings.push(h);
        }
      }
    }

    const last = buckets[buckets.length - 1];
    if (last === undefined) {
      buckets.push({
        index: 1,
        anchorId: item.id,
        prompt: 'Thread start',
        timeLabel: formatOutlineTimeLabel(item.timestamp),
        isLive: item.isLive,
        headings: turnHeadings,
      });
      continue;
    }

    if (item.isLive) {
      last.isLive = true;
    }
    for (const h of turnHeadings) {
      last.headings.push(h);
    }
  }

  return buckets;
}

export function filterChatOutline(
  turns: readonly ChatOutlineTurn[],
  rawQuery: string,
): readonly ChatOutlineTurn[] {
  const query = rawQuery.trim().toLowerCase();
  if (query === '') {
    return turns;
  }
  const out: ChatOutlineTurn[] = [];
  for (const turn of turns) {
    if (turn.prompt.toLowerCase().includes(query)) {
      out.push(turn);
      continue;
    }
    const matchingHeadings = turn.headings.filter((h) => h.text.toLowerCase().includes(query));
    if (matchingHeadings.length > 0) {
      out.push({
        ...turn,
        headings: matchingHeadings,
      });
    }
  }
  return out;
}

export function countOutlineHeadings(turns: readonly ChatOutlineTurn[]): number {
  let count = 0;
  for (const turn of turns) {
    count += turn.headings.length;
  }
  return count;
}
