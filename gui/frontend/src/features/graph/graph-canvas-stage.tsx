import { For, Show, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { cn } from '../../lib/utils';
import type { CanvasChatAgentId, CanvasEdge, CanvasThought } from '../../types/canvas';
import type { DoneCandidate } from './done-candidates';
import { GraphBackground, type GraphPrefs } from './graph-background';
import type {
  EdgeActivityState,
  NodeActivityState,
  SubtreeBuildProgress,
  ThoughtBuildSummary,
} from './graph-build-links';
import { GraphCard } from './graph-card';
import { GraphEdgeLayer } from './graph-edge-layer';
import { GraphMinimap, type MinimapEdge, type MinimapNode } from './graph-minimap';
import { hasActiveChildren } from './graph-tree-ops';
import type { PlacedNode } from './graph-view-helpers';
import type { createNodeGeometryStore, WorldPos } from './node-geometry-store';
import { Spinner } from '../../components/ui/spinner';

export interface GraphCanvasStageProps {
  readonly loading: boolean;
  readonly prefs: GraphPrefs;
  readonly onPrefsChange: (next: GraphPrefs) => void;
  readonly pan: WorldPos;
  readonly zoom: number;
  readonly viewportPixels: { readonly w: number; readonly h: number };
  readonly viewportWorld: {
    readonly x: number;
    readonly y: number;
    readonly width: number;
    readonly height: number;
  };
  readonly isPanning: boolean;
  readonly draggingId: string | null;
  readonly layouting: boolean;
  readonly thoughts: readonly CanvasThought[];
  readonly edges: readonly CanvasEdge[];
  readonly visibleThoughts: readonly CanvasThought[];
  readonly visibleEdges: readonly CanvasEdge[];
  readonly nodeGeo: ReturnType<typeof createNodeGeometryStore>;
  readonly fallbackPos: (id: string) => WorldPos | undefined;
  readonly nodePosFor: (id: string) => WorldPos;
  readonly placedSnapshot: () => readonly PlacedNode[];
  readonly nodeActivity: ReadonlyMap<string, NodeActivityState>;
  readonly edgeActivity: ReadonlyMap<string, EdgeActivityState>;
  readonly foldedCountByRoot: ReadonlyMap<string, number>;
  readonly buildSummaries: ReadonlyMap<string, ThoughtBuildSummary>;
  readonly subtreeProgress: ReadonlyMap<string, SubtreeBuildProgress>;
  readonly doneById: ReadonlyMap<string, DoneCandidate>;
  readonly selectedId: string | null;
  readonly selectedIds: ReadonlySet<string>;
  readonly selectedEdgeId: string | null;
  readonly selectedEdge: CanvasEdge | null;
  readonly thoughtsById: ReadonlyMap<string, CanvasThought>;
  readonly connectFromId: string | null;
  readonly connectHint: string | null;
  readonly selectionCount: number;
  readonly minimapNodes: readonly MinimapNode[];
  readonly minimapEdges: readonly MinimapEdge[];
  readonly chatCountFor: (thoughtId: string) => number;
  readonly isThoughtChatStreaming: (thoughtId: string) => boolean;
  readonly bindViewportElement: (el: HTMLDivElement) => void;
  readonly bindCardMeasure: (thoughtId: string, el: HTMLDivElement | undefined) => void;
  readonly onCanvasDrop: (event: DragEvent) => void;
  readonly onViewportDblClick: (event: MouseEvent) => void;
  readonly onViewportPointerDown: (event: PointerEvent) => void;
  readonly onViewportPointerMove: (event: PointerEvent) => void;
  readonly onViewportPointerUp: () => void;
  readonly onViewportPointerCancel: () => void;
  readonly onViewportWheel: (event: WheelEvent) => void;
  readonly onStartNodeDrag: (thoughtId: string, event: PointerEvent) => void;
  readonly onNodeDrop: (event: DragEvent, thoughtId: string) => void;
  readonly onSelectEdge: (edgeId: string) => void;
  readonly onDeselectEdge: () => void;
  readonly onDeleteEdge: (edgeId: string) => void;
  readonly onDismissDone: (ids: readonly string[]) => void;
  readonly onSelectSingle: (id: string | null) => void;
  readonly onToggleSelect: (id: string) => void;
  readonly onSelectSubtree: (ids: readonly string[]) => void;
  readonly onDeleteThought: (id: string) => void;
  readonly onOpenChat: (
    thoughtIds: readonly string[],
    opts?: { readonly sessionId?: string | null; readonly agent?: CanvasChatAgentId },
  ) => void;
  readonly onSpawnChild: (parentId: string, kind: string) => void;
  readonly onConvertKind: (id: string, kind: string) => Promise<void>;
  readonly onSplit: (id: string) => void;
  readonly onRollup: (id: string) => void;
  readonly onMaterialize: (id: string) => void;
  readonly onBuild: (id: string) => void;
  readonly onToggleFold: (id: string) => void;
  readonly onVerify: (id: string) => void;
  readonly onInspectDiff: (job: CanvasQueueJob) => void;
  readonly onArchiveThought: (
    id: string,
    opts: {
      readonly includeSubtree: boolean;
      readonly closeIssues: boolean;
      readonly archiveChats: boolean;
      readonly ship?: boolean;
    },
  ) => void;
  readonly onDebugFailed: (thoughtId: string) => void;
  readonly onOpenJob: (jobId: string) => void;
  readonly onOpenIssue: (issueId: string) => void;
  readonly onOpenGantt: (thoughtId: string) => void;
  readonly onToggleConnectMode: () => void;
  readonly onArchiveSelected: () => void;
  readonly onDeleteSelected: () => void;
  readonly onClearSelection: () => void;
  readonly onAutoLayout: () => void;
  readonly onFitToContent: (nodes: readonly PlacedNode[]) => void;
  readonly onSetPan: (pos: WorldPos) => void;
}

/**
 * Interactive infinite spatial canvas viewport, edge/card layers, and minimap.
 */
export function GraphCanvasStage(props: GraphCanvasStageProps): JSX.Element {
  return (
    <>
      <Show when={props.loading}>
        <div class="flex flex-1 items-center justify-center gap-2 text-meta">
          <Spinner size="md" class="size-5" />
          Loading graph…
        </div>
      </Show>
      <Show when={!props.loading}>
        <div
          ref={props.bindViewportElement}
          role="application"
          aria-label="Graph canvas"
          data-bg-pattern={props.prefs.background}
          onDragOver={(event: DragEvent) => event.preventDefault()}
          onDrop={(event) => props.onCanvasDrop(event)}
          onDblClick={(event) => props.onViewportDblClick(event)}
          onPointerDown={(event) => props.onViewportPointerDown(event)}
          onPointerMove={(event) => props.onViewportPointerMove(event)}
          onPointerUp={() => props.onViewportPointerUp()}
          onPointerCancel={() => props.onViewportPointerCancel()}
          onWheel={(event) => props.onViewportWheel(event)}
          class="relative min-h-0 flex-1 cursor-grab touch-none overflow-hidden active:cursor-grabbing"
        >
          <GraphBackground
            pattern={props.prefs.background}
            spacing={props.prefs.spacing}
            intensity={props.prefs.intensity}
            pan={props.pan}
            zoom={props.zoom}
          />
          <div
            class={cn('absolute left-0 top-0', props.isPanning && 'will-change-transform')}
            style={{
              transform: `translate3d(${props.pan.x}px, ${props.pan.y}px, 0) scale(${props.zoom})`,
              'transform-origin': '0 0',
            }}
          >
            <GraphEdgeLayer
              edges={props.visibleEdges}
              nodeGeo={props.nodeGeo}
              fallbackPos={props.fallbackPos}
              curved={props.prefs.edgeStyle === 'curved'}
              edgeActivity={props.edgeActivity}
              selectedEdgeId={props.selectedEdgeId}
              selectedEdge={props.selectedEdge}
              thoughtsById={props.thoughtsById}
              interactive={props.draggingId === null && !props.isPanning}
              onSelectEdge={props.onSelectEdge}
              onDeselectEdge={props.onDeselectEdge}
              onDeleteEdge={props.onDeleteEdge}
            />
            <For each={props.visibleThoughts}>
              {(thought) => {
                const pos = (): WorldPos => props.nodePosFor(thought.id);
                const activity = () => props.nodeActivity.get(thought.id);
                return (
                  <div
                    ref={(el) => props.bindCardMeasure(thought.id, el)}
                    class={cn(
                      'absolute left-0 top-0 z-10',
                      props.draggingId === thought.id && 'will-change-transform',
                    )}
                    style={{
                      transform: `translate3d(${String(pos().x)}px, ${String(pos().y)}px, 0)`,
                    }}
                    onPointerDown={(event: PointerEvent) => {
                      // Right-click (button 2) opens the card context menu;
                      // never start a drag and never touch selection.
                      if (event.button === 2) {
                        return;
                      }
                      props.onStartNodeDrag(thought.id, event);
                    }}
                    onDragOver={(event: DragEvent) => event.preventDefault()}
                    onDrop={(event: DragEvent) => props.onNodeDrop(event, thought.id)}
                  >
                    <GraphCard
                      thought={thought}
                      edges={props.edges}
                      selected={props.selectedId === thought.id}
                      multiSelected={props.selectedIds.has(thought.id)}
                      connectArmed={props.connectFromId === thought.id}
                      dragging={props.draggingId === thought.id}
                      running={activity()?.running === true}
                      livePhase={activity()?.livePhase ?? ''}
                      hasChildren={hasActiveChildren(thought.id, props.thoughts, props.edges)}
                      foldedCount={props.foldedCountByRoot.get(thought.id) ?? 0}
                      chatCount={props.chatCountFor(thought.id)}
                      chatStreaming={props.isThoughtChatStreaming(thought.id)}
                      buildSummary={props.buildSummaries.get(thought.id)}
                      subtreeProgress={props.subtreeProgress.get(thought.id)}
                      doneCandidate={props.doneById.get(thought.id)}
                      onDismissDone={(id) => props.onDismissDone([id])}
                      onSelect={props.onSelectSingle}
                      onToggleSelect={props.onToggleSelect}
                      onSelectSubtree={props.onSelectSubtree}
                      onDelete={props.onDeleteThought}
                      onOpenChat={(id) => props.onOpenChat([id])}
                      onDiscuss={(id) => props.onSpawnChild(id, 'discuss')}
                      onMakeFeature={(id) => void props.onConvertKind(id, 'feature')}
                      onSplit={props.onSplit}
                      onRollup={props.onRollup}
                      onMaterialize={props.onMaterialize}
                      onBuild={props.onBuild}
                      onToggleFold={props.onToggleFold}
                      onVerify={props.onVerify}
                      onInspectDiff={props.onInspectDiff}
                      onShipArchive={(id) =>
                        props.onArchiveThought(id, {
                          includeSubtree: true,
                          closeIssues: true,
                          archiveChats: true,
                          ship: true,
                        })
                      }
                      onArchiveTree={(id) =>
                        props.onArchiveThought(id, {
                          includeSubtree: true,
                          closeIssues: true,
                          archiveChats: true,
                        })
                      }
                      onDebugFailed={props.onDebugFailed}
                      onOpenJob={props.onOpenJob}
                      onOpenIssue={props.onOpenIssue}
                      onOpenGantt={props.onOpenGantt}
                    />
                  </div>
                );
              }}
            </For>
          </div>
          <Show when={props.connectHint !== null}>
            <div class="surface-toolbar pointer-events-auto absolute left-1/2 top-14 z-20 flex -translate-x-1/2 items-center gap-2 rounded-card border border-accent px-3 py-1.5 text-body-strong text-accent-text">
              <span class="i-mdi-link-variant size-4" aria-hidden="true" />
              {props.connectHint}
              <FastTip label="Exit connect mode">
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={props.onToggleConnectMode}
                  aria-label="Exit connect mode"
                  class="size-6"
                >
                  <span class="i-mdi-close size-3.5" aria-hidden="true" />
                </Button>
              </FastTip>
            </div>
          </Show>
          <Show when={props.selectionCount > 1}>
            <div class="surface-toolbar pointer-events-auto absolute bottom-4 left-1/2 z-20 flex -translate-x-1/2 items-center gap-2 rounded-card border border-line px-3 py-1.5 text-body">
              <span class="font-medium text-fg">{String(props.selectionCount)} selected</span>
              <Button
                variant="primary"
                size="sm"
                onClick={() => props.onOpenChat([...props.selectedIds])}
                class="h-7 gap-1 px-2.5"
              >
                <span class="i-mdi-forum-outline size-3.5" aria-hidden="true" />
                Chat with selected
              </Button>
              <Button
                variant="outline"
                size="sm"
                onClick={props.onArchiveSelected}
                class="h-7 gap-1 px-2"
              >
                <span class="i-mdi-archive-outline size-3.5" aria-hidden="true" />
                Archive selected
              </Button>
              <Button
                variant="danger"
                size="sm"
                onClick={props.onDeleteSelected}
                class="h-7 gap-1 px-2"
              >
                <span class="i-mdi-trash-can-outline size-3.5" aria-hidden="true" />
                Delete selected
              </Button>
              <Button variant="outline" size="sm" onClick={props.onClearSelection} class="h-7 px-2">
                Clear selection
              </Button>
            </div>
          </Show>
          <Show when={props.prefs.showMinimap}>
            <div class="absolute bottom-3 right-3 z-10">
              <GraphMinimap
                nodes={props.minimapNodes}
                edges={props.minimapEdges}
                viewport={props.viewportWorld}
                minimized={props.prefs.minimapMinimized}
                onMinimizedChange={(next) => {
                  if (props.prefs.minimapMinimized !== next) {
                    props.onPrefsChange({ ...props.prefs, minimapMinimized: next });
                  }
                }}
                layouting={props.layouting}
                onAutoLayout={props.onAutoLayout}
                onCenterFit={() => props.onFitToContent(props.placedSnapshot())}
                onNavigate={(x, y) => {
                  const pixels = props.viewportPixels;
                  const factor = props.zoom;
                  props.onSetPan({
                    x: -x * factor + pixels.w / 2,
                    y: -y * factor + pixels.h / 2,
                  });
                }}
              />
            </div>
          </Show>
        </div>
      </Show>
    </>
  );
}
