import { Events } from '@wailsio/runtime';
import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { FastTip, TruncateTip } from '../../../components/ui/action-tooltip';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { IconButton } from '../../../components/ui/icon-button';
import { SectionLabel } from '../../../components/ui/section-label';
import { computeElkLayout } from '../../../lib/elk-layout';
import { isPlainRecord } from '../../../lib/record-utils';
import { cn } from '../../../lib/utils';
import { CANVAS_EVENT_BOARD_CHANGED } from '../../../types/canvas';
import type { CanvasEdge, CanvasThought } from '../../../types/canvas';
import { thoughtKindIcon } from '../chats-types';
import { filterMiniCanvasGraph, type MiniCanvasDraftNode } from './chat-context-mini-canvas-model';

const MINI_NODE_W = 176;
const MINI_NODE_H = 68;
const MINI_GAP_X = 36;
const MINI_GAP_Y = 28;

function fallbackGridPositions(ids: readonly string[]): Map<string, { x: number; y: number }> {
  const out = new Map<string, { x: number; y: number }>();
  ids.forEach((id, index) => {
    const col = index % 2;
    const row = Math.floor(index / 2);
    out.set(id, {
      x: 16 + col * (MINI_NODE_W + MINI_GAP_X),
      y: 16 + row * (MINI_NODE_H + MINI_GAP_Y),
    });
  });
  return out;
}

function parseBoardChangedPayload(raw: unknown): string | undefined {
  if (!isPlainRecord(raw)) {
    return undefined;
  }
  const boardId: unknown = raw['board_id'];
  return typeof boardId === 'string' && boardId !== '' ? boardId : undefined;
}

export interface ChatContextMiniCanvasProps {
  readonly boardId: string | null;
  readonly thoughts: readonly CanvasThought[];
  readonly edges: readonly CanvasEdge[];
  readonly scopedThoughtIds?: readonly string[];
  readonly rootThoughtId?: string | null;
  readonly drafts?: readonly MiniCanvasDraftNode[];
  readonly onBoardChanged?: () => void;
  readonly onOpenCanvas?: (thoughtId: string | null) => void;
  readonly onMentionNode?: (thought: CanvasThought) => void;
}

/**
 * Interactive scoped mini-canvas for the chat right workbench: a compact
 * pan/zoom stage laid out with the shared ELK helper, live-refreshing on
 * `canvas-changed` for the active board.
 */
export function ChatContextMiniCanvas(props: ChatContextMiniCanvasProps): JSX.Element {
  const [local] = splitProps(props, [
    'boardId',
    'thoughts',
    'edges',
    'scopedThoughtIds',
    'rootThoughtId',
    'drafts',
    'onBoardChanged',
    'onOpenCanvas',
    'onMentionNode',
  ]);

  const graph = createMemo(() =>
    filterMiniCanvasGraph({
      thoughts: local.thoughts,
      edges: local.edges,
      scopedIds: local.scopedThoughtIds,
      rootId: local.rootThoughtId,
      drafts: local.drafts ?? [],
    }),
  );

  const [positions, setPositions] = createSignal<Map<string, { x: number; y: number }>>(
    fallbackGridPositions([]),
  );
  const [selectedId, setSelectedId] = createSignal<string | null>(null);
  const [pan, setPan] = createSignal({ x: 0, y: 0 });
  const [zoom, setZoom] = createSignal(1);

  // Keep selection valid when the graph narrows.
  createEffect(() => {
    const current = selectedId();
    if (current !== null && !graph().nodes.some((node) => node.id === current)) {
      setSelectedId(null);
    }
  });

  // Synchronous grid fallback first (keeps the stage crisp before ELK and in tests),
  // then upgrade to the shared ELK layout asynchronously.
  createEffect(() => {
    const nodes = graph().nodes;
    const links = graph().links;
    const ids = nodes.map((node) => node.id);
    const fallback = fallbackGridPositions(ids);
    setPositions(fallback);
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    if (ids.length === 0) {
      return;
    }
    void computeElkLayout(
      nodes.map((node) => ({
        id: node.id,
        width: MINI_NODE_W,
        height: MINI_NODE_H,
        kind: node.kind,
      })),
      links.map((link) => ({ id: link.id, from_id: link.from, to_id: link.to })),
      { direction: 'RIGHT' },
    )
      .then((laidOut) => {
        if (cancelled || laidOut.length === 0) {
          return;
        }
        const next = new Map<string, { x: number; y: number }>();
        for (const entry of laidOut) {
          next.set(entry.thought_id, { x: entry.x, y: entry.y });
        }
        for (const id of ids) {
          if (!next.has(id)) {
            const fb = fallback.get(id);
            if (fb !== undefined) {
              next.set(id, fb);
            }
          }
        }
        setPositions(next);
      })
      .catch(() => {
        /* keep the grid fallback when layout is unavailable */
      });
  });

  // Live-refresh when the board mutates elsewhere.
  createEffect(() => {
    const bid = (local.boardId ?? '').trim();
    if (bid === '') {
      return;
    }
    const notify = local.onBoardChanged;
    let off: (() => void) | undefined;
    try {
      off = Events.On(CANVAS_EVENT_BOARD_CHANGED, (payload) => {
        if (parseBoardChangedPayload(payload.data) === bid) {
          untrack(() => notify?.());
        }
      });
    } catch {
      /* browser / unit test runtime: no Wails event bus */
    }
    onCleanup(() => {
      try {
        off?.();
      } catch {
        /* ignore cleanup in non-Wails runtimes */
      }
    });
  });

  const selectedNode = createMemo(() => {
    const id = selectedId();
    return id === null ? null : (graph().nodes.find((node) => node.id === id) ?? null);
  });
  const selectedThought = createMemo(() => {
    const node = selectedNode();
    return node === null ? null : (local.thoughts.find((t) => t.id === node.id) ?? null);
  });

  const posFor = (id: string): { x: number; y: number } => positions().get(id) ?? { x: 16, y: 16 };

  let dragOrigin: { x: number; y: number } | null = null;
  let panOrigin = { x: 0, y: 0 };

  const handleStagePointerDown = (event: PointerEvent): void => {
    if (event.button !== 0) {
      return;
    }
    dragOrigin = { x: event.clientX, y: event.clientY };
    panOrigin = pan();
    const target = event.currentTarget;
    if (target instanceof HTMLElement) {
      target.setPointerCapture?.(event.pointerId);
    }
  };

  const handleStagePointerMove = (event: PointerEvent): void => {
    if (dragOrigin === null) {
      return;
    }
    setPan({
      x: panOrigin.x + (event.clientX - dragOrigin.x),
      y: panOrigin.y + (event.clientY - dragOrigin.y),
    });
  };

  const handleStagePointerUp = (): void => {
    dragOrigin = null;
  };

  const zoomBy = (delta: number): void => {
    setZoom((prev) => Math.min(2, Math.max(0.5, Math.round((prev + delta) * 10) / 10)));
  };

  const focusNode = (id: string): void => {
    const pos = posFor(id);
    setPan({ x: 110 - pos.x * zoom(), y: 70 - pos.y * zoom() });
    setSelectedId(id);
  };

  const stageLabel = (): string =>
    graph().scoped
      ? `Scoped subtree · ${graph().nodes.length}`
      : `Board roots · ${graph().nodes.length}`;

  return (
    <section aria-label="Scoped mini canvas" class="flex flex-col gap-2">
      <div class="flex items-center gap-1.5">
        <SectionLabel as="h4" class="min-w-0 flex-1 truncate">
          {stageLabel()}
        </SectionLabel>
        <FastTip label="Zoom out" triggerClass="inline-flex shrink-0">
          <IconButton
            label="Zoom out"
            aria-label="Zoom mini canvas out"
            onClick={() => zoomBy(-0.1)}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
          >
            <span class="i-mdi-minus size-3.5" aria-hidden="true" />
          </IconButton>
        </FastTip>
        <FastTip label="Zoom in" triggerClass="inline-flex shrink-0">
          <IconButton
            label="Zoom in"
            aria-label="Zoom mini canvas in"
            onClick={() => zoomBy(0.1)}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
          >
            <span class="i-mdi-plus size-3.5" aria-hidden="true" />
          </IconButton>
        </FastTip>
        <Button
          type="button"
          variant="secondary"
          size="sm"
          class="h-6 shrink-0 px-2 text-meta"
          onClick={() => local.onOpenCanvas?.(selectedId())}
        >
          <span class="i-mdi-open-in-new size-3.5" aria-hidden="true" />
          <span>Open Full Canvas</span>
        </Button>
      </div>

      <Show
        when={graph().nodes.length > 0}
        fallback={
          <p class="rounded-card border border-card-line bg-card px-2.5 py-4 text-center text-meta">
            No scoped nodes yet. Link this thread to a graph node to preview it here.
          </p>
        }
      >
        <div
          role="application"
          aria-label="Scoped board preview"
          data-testid="mini-canvas-stage"
          onPointerDown={handleStagePointerDown}
          onPointerMove={handleStagePointerMove}
          onPointerUp={handleStagePointerUp}
          onPointerCancel={handleStagePointerUp}
          class="relative h-64 cursor-grab touch-none overflow-hidden rounded-card border border-card-line bg-base active:cursor-grabbing"
        >
          <div
            class="absolute left-0 top-0 will-change-transform"
            style={{
              transform: `translate3d(${pan().x}px, ${pan().y}px, 0) scale(${zoom()})`,
              'transform-origin': '0 0',
            }}
          >
            <svg
              aria-hidden="true"
              class="pointer-events-none absolute left-0 top-0 overflow-visible"
              style={{ width: '1600px', height: '900px' }}
            >
              <For each={graph().links}>
                {(link) => {
                  const from = () => posFor(link.from);
                  const to = () => posFor(link.to);
                  const x1 = () => from().x + MINI_NODE_W;
                  const y1 = () => from().y + MINI_NODE_H / 2;
                  const x2 = () => to().x;
                  const y2 = () => to().y + MINI_NODE_H / 2;
                  return (
                    <path
                      d={`M ${x1()} ${y1()} C ${x1() + 24} ${y1()}, ${x2() - 24} ${y2()}, ${x2()} ${y2()}`}
                      fill="none"
                      stroke-width="1.5"
                      class="stroke-line"
                    />
                  );
                }}
              </For>
            </svg>
            <For each={graph().nodes}>
              {(node) => (
                // guard-allow raw-button: absolutely-positioned canvas node needs fixed pixel size and custom layout that Button/RowButton control sizes cannot provide
                <button
                  type="button"
                  data-testid={`mini-canvas-node:${node.id}`}
                  aria-label={`Inspect ${node.title || node.id}`}
                  aria-pressed={selectedId() === node.id}
                  onClick={(event) => {
                    event.stopPropagation();
                    setSelectedId(node.id);
                  }}
                  onDblClick={() => local.onOpenCanvas?.(node.id)}
                  class={cn(
                    'absolute left-0 top-0 flex cursor-pointer flex-col justify-center gap-0.5 rounded-card border bg-card px-2 py-1.5 text-left transition-colors hover:border-accent',
                    selectedId() === node.id ? 'border-accent' : 'border-card-line',
                    node.draft && 'border-dashed border-accent/70',
                  )}
                  style={{
                    width: `${MINI_NODE_W}px`,
                    height: `${MINI_NODE_H}px`,
                    transform: `translate3d(${posFor(node.id).x}px, ${posFor(node.id).y}px, 0)`,
                  }}
                >
                  <span class="flex items-center gap-1">
                    <span
                      class={cn(thoughtKindIcon(node.kind), 'size-3.5 shrink-0 text-muted')}
                      aria-hidden="true"
                    />
                    <TruncateTip
                      title={node.title || node.id}
                      triggerClass="min-w-0 flex-1 truncate"
                    >
                      <span class="block truncate text-body-strong text-fg">
                        {node.title || node.id}
                      </span>
                    </TruncateTip>
                  </span>
                  <span class="flex items-center gap-1">
                    <Badge variant={node.draft ? 'warning' : 'neutral'} class="shrink-0">
                      {node.draft ? 'Draft' : node.kind}
                    </Badge>
                    <Show when={node.archived}>
                      <Badge variant="neutral" class="shrink-0">
                        Archived
                      </Badge>
                    </Show>
                  </span>
                </button>
              )}
            </For>
          </div>
        </div>
      </Show>

      <Show when={selectedNode()} keyed>
        {(node) => (
          <div
            data-testid="mini-canvas-inspector"
            class="flex flex-col gap-1.5 rounded-card border border-card-line bg-card px-2.5 py-2"
          >
            <div class="flex items-center gap-1.5">
              <span
                class={cn(thoughtKindIcon(node.kind), 'size-4 shrink-0 text-muted')}
                aria-hidden="true"
              />
              <span class="min-w-0 flex-1 truncate text-body-strong text-fg">
                {node.title || node.id}
              </span>
              <Badge variant="neutral" class="shrink-0">
                {node.kind}
              </Badge>
              <Badge variant={node.archived ? 'neutral' : 'info'} class="shrink-0">
                {node.archived ? 'Archived' : 'Active'}
              </Badge>
            </div>
            <div class="flex items-center gap-1.5">
              <Show when={selectedThought() !== null && local.onMentionNode !== undefined}>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  class="h-6 px-2 text-meta"
                  onClick={() => {
                    const thought = selectedThought();
                    if (thought !== null) {
                      local.onMentionNode?.(thought);
                    }
                  }}
                >
                  <span class="i-mdi-at size-3.5" aria-hidden="true" />
                  <span>Mention</span>
                </Button>
              </Show>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                class="h-6 px-2 text-meta"
                onClick={() => focusNode(node.id)}
              >
                <span class="i-mdi-crosshairs-gps size-3.5" aria-hidden="true" />
                <span>Focus</span>
              </Button>
              <span class="flex-1" />
              <Button
                type="button"
                variant="secondary"
                size="sm"
                class="h-6 px-2 text-meta"
                onClick={() => local.onOpenCanvas?.(node.id)}
              >
                <span>Open in Canvas</span>
              </Button>
            </div>
          </div>
        )}
      </Show>
    </section>
  );
}
