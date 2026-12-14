import { For, Show, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { GlassSurface } from '../../components/ui/glass-surface';
import { cn } from '../../lib/utils';
import type { CanvasChatAgentId, CanvasEdge, CanvasThought } from '../../types/canvas';
import type { DoneCandidate } from './done-candidates';
import { GraphBackground, type GraphPrefs } from './graph-background';
import type {
  EdgeActivityState,
  NodeActivityState,
  SubtreeBuildProgress,
  ThoughtBuildSummary,
  ThoughtThreadSummary,
} from './graph-build-links';
import { GraphCard } from './graph-card';
import type { SwarmTarget, ThoughtSwarmSummary } from './graph-swarm-links';
import type { GraphNodeMenuMove } from './graph-node-context-menu';
import type { SelectionCapabilities, CanvasInteractionMode, WorldRect } from './graph-selection';
import { GraphSelectionBar } from './graph-selection-bar';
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
  readonly spacePanning: boolean;
  readonly interactionMode: CanvasInteractionMode;
  readonly marqueeScreen: WorldRect | null;
  readonly draggingId: string | null;
  readonly draggingIds: ReadonlySet<string>;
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
  readonly threadSummaries: ReadonlyMap<string, ThoughtThreadSummary>;
  readonly subtreeProgress: ReadonlyMap<string, SubtreeBuildProgress>;
  readonly doneById: ReadonlyMap<string, DoneCandidate>;
  readonly swarmLens?: boolean;
  readonly swarmSummaries?: ReadonlyMap<string, ThoughtSwarmSummary>;
  readonly swarmTargets?: readonly SwarmTarget[];
  readonly onOpenSwarm?: (thoughtId: string) => void;
  readonly onRunWithSwarm?: (thoughtId: string, agentRef: string) => void;
  readonly selectedId: string | null;
  readonly selectedIds: ReadonlySet<string>;
  readonly selectedEdgeId: string | null;
  readonly selectedEdge: CanvasEdge | null;
  readonly thoughtsById: ReadonlyMap<string, CanvasThought>;
  readonly connectFromId: string | null;
  readonly connectHint: string | null;
  readonly selectionCount: number;
  readonly selectionCapabilities: SelectionCapabilities;
  readonly selectionMoveMenu?: GraphNodeMenuMove;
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
  readonly moveMenu?: (id: string) => GraphNodeMenuMove | undefined;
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
  readonly onOpenThreadSession: (sessionId: string) => void;
  readonly onOpenIssue: (issueId: string) => void;
  readonly onOpenGantt: (thoughtId: string) => void;
  readonly onToggleConnectMode: () => void;
  readonly onArchiveSelected: (
    ids: readonly string[],
    opts?: { readonly ship?: boolean; readonly includeSubtree?: boolean },
  ) => void;
  readonly onConvertSelectedKind: (ids: readonly string[], nextKind: string) => void;
  readonly onMaterializeSelected: (ids: readonly string[]) => void;
  readonly onBuildSelected: (ids: readonly string[]) => void;
  readonly onBuildSelectedParallel: (ids: readonly string[]) => void;
  readonly onVerifySelected: (ids: readonly string[]) => void;
  readonly onFoldSelected: (ids: readonly string[], fold: boolean) => void;
  readonly onDeleteSelected: (ids?: readonly string[]) => void;
  readonly onClearSelection: () => void;
  readonly onAutoLayout: () => void;
  readonly onFitToContent: (nodes: readonly PlacedNode[]) => void;
  readonly onSetPan: (pos: WorldPos) => void;
}

function viewportCursorClass(
  isPanning: boolean,
  spacePanning: boolean,
  mode: CanvasInteractionMode,
): string {
  if (isPanning) {
    return 'cursor-grabbing';
  }
  if (mode === 'select' && !spacePanning) {
    return 'cursor-crosshair';
  }
  return 'cursor-grab active:cursor-grabbing';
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
          class={cn(
            'relative min-h-0 flex-1 touch-none overflow-hidden',
            viewportCursorClass(props.isPanning, props.spacePanning, props.interactionMode),
          )}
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
              swarmLens={props.swarmLens === true}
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
                const swarm = () => props.swarmSummaries?.get(thought.id);
                const swarmInvolved = (): boolean => {
                  const summary = swarm();
                  return (
                    summary !== undefined &&
                    summary.activeCount + summary.queuedCount + summary.failedCount > 0
                  );
                };
                return (
                  <div
                    ref={(el) => props.bindCardMeasure(thought.id, el)}
                    class={cn(
                      'absolute left-0 top-0 z-10',
                      (props.draggingId === thought.id || props.draggingIds.has(thought.id)) &&
                        'will-change-transform',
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
                      dragging={
                        props.draggingId === thought.id || props.draggingIds.has(thought.id)
                      }
                      running={activity()?.running === true}
                      livePhase={activity()?.livePhase ?? ''}
                      hasChildren={hasActiveChildren(thought.id, props.thoughts, props.edges)}
                      foldedCount={props.foldedCountByRoot.get(thought.id) ?? 0}
                      chatCount={props.chatCountFor(thought.id)}
                      chatStreaming={props.isThoughtChatStreaming(thought.id)}
                      buildSummary={props.buildSummaries.get(thought.id)}
                      threadSummary={props.threadSummaries.get(thought.id)}
                      subtreeProgress={props.subtreeProgress.get(thought.id)}
                      doneCandidate={props.doneById.get(thought.id)}
                      swarmSummary={swarm()}
                      swarmDimmed={props.swarmLens === true && !swarmInvolved()}
                      swarmLens={props.swarmLens === true}
                      swarmTargets={props.swarmTargets}
                      onOpenSwarm={props.onOpenSwarm}
                      onRunWithSwarm={
                        props.onRunWithSwarm === undefined
                          ? undefined
                          : (agentRef) => props.onRunWithSwarm?.(thought.id, agentRef)
                      }
                      onDismissDone={(id) => props.onDismissDone([id])}
                      onSelect={props.onSelectSingle}
                      onToggleSelect={props.onToggleSelect}
                      onSelectSubtree={props.onSelectSubtree}
                      moveMenu={props.moveMenu}
                      multiMenu={
                        props.selectionCount > 1 && props.selectedIds.has(thought.id)
                          ? {
                              selectedIds: props.selectedIds,
                              capabilities: props.selectionCapabilities,
                              move: props.moveMenu?.(thought.id),
                              onOpenChat: (ids) => props.onOpenChat(ids),
                              onConvertKind: props.onConvertSelectedKind,
                              onMaterialize: props.onMaterializeSelected,
                              onBuild: props.onBuildSelected,
                              onVerify: props.onVerifySelected,
                              onFold: props.onFoldSelected,
                              onShip: (ids) => props.onArchiveSelected(ids, { ship: true }),
                              onArchive: (ids) => props.onArchiveSelected(ids),
                              onDelete: props.onDeleteSelected,
                              onClearSelection: props.onClearSelection,
                            }
                          : undefined
                      }
                      onDelete={props.onDeleteThought}
                      onOpenChat={(id) => props.onOpenChat([id])}
                      onDiscuss={(id) => props.onSpawnChild(id, 'discuss')}
                      onAddTask={(id) => props.onSpawnChild(id, 'task')}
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
                      onOpenThread={props.onOpenThreadSession}
                      onOpenIssue={props.onOpenIssue}
                      onOpenGantt={props.onOpenGantt}
                    />
                  </div>
                );
              }}
            </For>
          </div>
          <Show when={props.marqueeScreen}>
            {(rect) => (
              <div
                data-testid="canvas-marquee"
                class="pointer-events-none absolute z-20 rounded-control border border-accent bg-accent/12"
                style={{
                  left: `${String(rect().x)}px`,
                  top: `${String(rect().y)}px`,
                  width: `${String(rect().width)}px`,
                  height: `${String(rect().height)}px`,
                }}
              />
            )}
          </Show>
          <Show when={props.connectHint !== null}>
            <GlassSurface class="pointer-events-auto absolute left-1/2 top-14 z-20 flex -translate-x-1/2 items-center gap-2 border-accent px-3 py-1.5 text-body-strong text-accent-text">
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
            </GlassSurface>
          </Show>
          <Show when={props.selectionCount > 1}>
            <GraphSelectionBar
              selectedIds={props.selectedIds}
              capabilities={props.selectionCapabilities}
              moveMenu={props.selectionMoveMenu}
              onOpenChat={(ids) => props.onOpenChat(ids)}
              onConvertKind={props.onConvertSelectedKind}
              onMaterialize={props.onMaterializeSelected}
              onBuild={props.onBuildSelected}
              onBuildParallel={props.onBuildSelectedParallel}
              onVerify={props.onVerifySelected}
              onFold={props.onFoldSelected}
              onShip={(ids) => props.onArchiveSelected(ids, { ship: true })}
              onArchive={(ids) => props.onArchiveSelected(ids)}
              onDelete={props.onDeleteSelected}
              onClear={props.onClearSelection}
            />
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
