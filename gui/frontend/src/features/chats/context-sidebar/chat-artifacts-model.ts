import { splitMarkdownSegments } from '../../../components/markdown/markdown-segments';
import {
  coalesceStreamItemsShared,
  groupAssistantTurns,
  isAssistantTurn,
  isStepGroup,
} from '../../../components/agent-stream/stream-coalescer';
import { isUserStart } from '../../../components/agent-stream/stream-console-helpers';
import type { AgentStreamEvent } from '../../../components/agent-stream/stream-console-helpers';
import {
  artifactBaseName,
  classifyArtifactPath,
  isArtifactKind,
  normalizeArtifactKind,
  normalizeArtifactPath,
  type ArtifactKind,
} from '../../../lib/artifact-kinds';
import type { CanvasArtifactEvent, CanvasChatArtifact } from '../../../types/canvas';
import {
  diagramTitleFor,
  liveSubtitleFor,
  liveTitleFor,
  titleFromPath,
  widgetTitleFor,
} from './artifact-titles';

export type ContextArtifactKind = ArtifactKind;

export interface ContextPersistedArtifact {
  readonly source: 'persisted';
  readonly id: string;
  readonly kind: ContextArtifactKind;
  readonly title: string;
  readonly subtitle: string;
  readonly path: string;
  readonly scope: string;
  readonly revision: number;
  readonly requestFeedback: boolean;
  readonly updatedAt: string;
  readonly artifact: CanvasChatArtifact;
}

export interface ContextLiveArtifact {
  readonly source: 'live';
  readonly id: string;
  readonly kind: ContextArtifactKind;
  readonly title: string;
  readonly subtitle: string;
  readonly path: string;
  readonly requestFeedback: boolean;
  readonly updatedAt: string;
}

export interface ContextInlineArtifact {
  readonly source: 'inline';
  readonly id: string;
  readonly kind: 'diagram' | 'widget';
  readonly title: string;
  readonly subtitle: string;
  readonly anchorId: string;
  readonly updatedAt: string;
}

export type ContextArtifactItem =
  | ContextPersistedArtifact
  | ContextLiveArtifact
  | ContextInlineArtifact;

function normalizedKey(raw: string): string {
  return normalizeArtifactPath(raw).toLowerCase();
}

function artifactEventMeta(ev: CanvasArtifactEvent | null | undefined): CanvasArtifactEvent | null {
  if (ev === null || ev === undefined) {
    return null;
  }
  return ev;
}

function liveKindFor(meta: CanvasArtifactEvent): ContextArtifactKind {
  const explicit = (meta.kind ?? '').trim().toLowerCase();
  if (explicit !== '' && isArtifactKind(explicit)) {
    return explicit;
  }
  const classified = classifyArtifactPath(meta.path, meta);
  if (classified !== '') {
    return classified;
  }
  return 'file';
}

function shouldIncludeLive(meta: CanvasArtifactEvent): boolean {
  const explicit = (meta.kind ?? '').trim().toLowerCase();
  if (explicit !== '' && isArtifactKind(explicit)) {
    return true;
  }
  return classifyArtifactPath(meta.path, meta) !== '';
}

function turnAnchorByPartId(events: readonly AgentStreamEvent[]): ReadonlyMap<string, string> {
  const map = new Map<string, string>();
  try {
    const display = coalesceStreamItemsShared(events, { streaming: false });
    const turns = groupAssistantTurns(display, { streaming: false });
    for (const turn of turns) {
      if (!isAssistantTurn(turn)) {
        map.set(turn.id, turn.id);
        continue;
      }
      map.set(turn.id, turn.id);
      for (const part of turn.parts) {
        if (isStepGroup(part)) {
          map.set(part.id, turn.id);
          continue;
        }
        map.set(part.id, turn.id);
      }
    }
  } catch {
    // Fall back to raw event ids when coalescing is unavailable in tests.
  }
  return map;
}

function currentTurnFallback(events: readonly AgentStreamEvent[]): ReadonlyMap<string, string> {
  const map = new Map<string, string>();
  let current: string | null = null;
  for (const ev of events) {
    if (isUserStart(ev)) {
      current = null;
      map.set(ev.id, ev.id);
      continue;
    }
    if (current === null) {
      current = ev.id;
    }
    if (!map.has(ev.id)) {
      map.set(ev.id, current);
    }
  }
  return map;
}

const KIND_PRIORITY: Record<ContextArtifactKind, number> = {
  plan: 0,
  walkthrough: 1,
  doc: 2,
  diagram: 3,
  widget: 4,
  media: 5,
  data: 6,
  file: 7,
};

function kindPriority(kind: ContextArtifactKind): number {
  return KIND_PRIORITY[kind] ?? 7;
}

function timeValue(raw: string): number {
  if (raw.trim() === '') {
    return 0;
  }
  const parsed = Date.parse(raw);
  return Number.isNaN(parsed) ? 0 : parsed;
}

export function buildContextArtifacts(input: {
  readonly persisted: readonly CanvasChatArtifact[];
  readonly events: readonly AgentStreamEvent[];
}): readonly ContextArtifactItem[] {
  const persistedItems: ContextPersistedArtifact[] = [];
  const persistedKeys = new Set<string>();
  const persistedBases = new Set<string>();
  for (const art of input.persisted) {
    const kind = normalizeArtifactKind(art.kind);
    const titleRaw = art.title.trim();
    const title = titleRaw !== '' ? titleRaw : titleFromPath(art.path);
    const summaryRaw = art.summary.trim();
    const subtitle = summaryRaw !== '' ? summaryRaw : art.path;
    persistedItems.push({
      source: 'persisted',
      id: art.id,
      kind,
      title,
      subtitle,
      path: art.path,
      scope: art.scope,
      revision: art.revision,
      requestFeedback: art.request_feedback,
      updatedAt: art.updated_at,
      artifact: art,
    });
    const key = normalizedKey(art.path);
    if (key !== '') {
      persistedKeys.add(key);
    }
    const base = artifactBaseName(art.path);
    if (base !== '') {
      persistedBases.add(base);
    }
  }

  const liveByKey = new Map<string, ContextLiveArtifact>();
  for (const ev of input.events) {
    const meta = artifactEventMeta(ev.artifact);
    if (meta === null) {
      continue;
    }
    if (meta.path.trim() === '') {
      continue;
    }
    if (!shouldIncludeLive(meta)) {
      continue;
    }
    const key = normalizedKey(meta.path);
    const base = artifactBaseName(meta.path);
    if ((key !== '' && persistedKeys.has(key)) || (base !== '' && persistedBases.has(base))) {
      continue;
    }
    const kind = liveKindFor(meta);
    const title = liveTitleFor(meta);
    const subtitle = liveSubtitleFor(meta);
    const updatedAt = ev.timestamp ?? '';
    const id = `live:${ev.id}:${key !== '' ? key : base}`;
    const prev = key !== '' ? liveByKey.get(key) : undefined;
    const candidate: ContextLiveArtifact = {
      source: 'live',
      id,
      kind,
      title,
      subtitle,
      path: meta.path.trim(),
      requestFeedback: meta.request_feedback === true,
      updatedAt,
    };
    if (prev === undefined) {
      if (key !== '') {
        liveByKey.set(key, candidate);
      } else {
        liveByKey.set(id, candidate);
      }
      continue;
    }
    if (timeValue(candidate.updatedAt) >= timeValue(prev.updatedAt)) {
      liveByKey.set(key, candidate);
    }
  }

  const partToTurn = turnAnchorByPartId(input.events);
  const fallbackTurns = currentTurnFallback(input.events);
  const inlineItems: ContextInlineArtifact[] = [];
  for (const ev of input.events) {
    if (ev.kind !== 'text') {
      continue;
    }
    if (ev.role === 'user') {
      continue;
    }
    if (ev.body.trim() === '') {
      continue;
    }
    const segments = splitMarkdownSegments(ev.body);
    let inlineIndex = 0;
    for (const seg of segments) {
      if (seg.kind !== 'mermaid' && seg.kind !== 'widget') {
        continue;
      }
      const kind: 'diagram' | 'widget' = seg.kind === 'mermaid' ? 'diagram' : 'widget';
      const title = seg.kind === 'mermaid' ? diagramTitleFor(seg.code) : widgetTitleFor(seg.html);
      const subtitle = seg.kind === 'mermaid' ? 'Mermaid · in chat' : 'Widget · in chat';
      const mapped = partToTurn.get(ev.id) ?? fallbackTurns.get(ev.id) ?? ev.id;
      const anchorId = mapped.trim() !== '' ? mapped : ev.id;
      inlineItems.push({
        source: 'inline',
        id: `inline:${ev.id}:${inlineIndex.toString()}:${kind}`,
        kind,
        title,
        subtitle,
        anchorId,
        updatedAt: ev.timestamp ?? '',
      });
      inlineIndex += 1;
    }
  }

  const all: ContextArtifactItem[] = [...persistedItems, ...liveByKey.values(), ...inlineItems];
  all.sort((a, b) => {
    const pa = kindPriority(a.kind);
    const pb = kindPriority(b.kind);
    if (pa !== pb) {
      return pa - pb;
    }
    const ta = timeValue(a.updatedAt);
    const tb = timeValue(b.updatedAt);
    if (ta !== tb) {
      return tb - ta;
    }
    return a.title.localeCompare(b.title);
  });
  return all;
}

export function selectPlanArtifacts(
  items: readonly ContextArtifactItem[],
): readonly ContextArtifactItem[] {
  return items.filter((item) => item.kind === 'plan');
}
