import { EmptyState } from '../../components/ui/empty-state';
import { Show, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import type { CompactNode, EdgeTuple, SmartGroup, SnapshotCommunity } from '../../types/graph';
import { GraphCanvasOverlays, GraphCanvasToolbar } from './graph-canvas-controls';
import type { LayoutSeed } from './graph-canvas-model';
import { GRAPH_CANVAS_REFINE_LIMIT, useGraphCanvasRuntime } from './use-graph-canvas-runtime';

export type { LayoutSeed, RenderableNode, Supernode } from './graph-canvas-model';
export {
  communityColor,
  compressOutliers,
  kindColor,
  nodeSize,
  shortSymbolLabel,
  toRenderable,
  toSupernodes,
  toSupernodesFromCommunities,
} from './graph-canvas-model';

export interface GraphCanvasProps {
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly groups: readonly SmartGroup[];
  readonly communities?: readonly SnapshotCommunity[];
  readonly layoutSeeds?: ReadonlyMap<string, LayoutSeed>;
  readonly highlightIds?: ReadonlySet<string>;
  readonly selectedId?: string | null;
  readonly fullBleed?: boolean;
  readonly onSelect: (id: string) => void;
}

/**
 * Interactive WebGL Sigma.js repository graph explorer with cluster/full views.
 */
export function GraphCanvas(props: GraphCanvasProps): JSX.Element {
  const runtime = useGraphCanvasRuntime({
    nodes: () => props.nodes,
    edges: () => props.edges,
    groups: () => props.groups,
    communities: () => props.communities,
    layoutSeeds: () => props.layoutSeeds,
    highlightIds: () => props.highlightIds,
    selectedId: () => props.selectedId,
    onSelect: (id) => props.onSelect(id),
  });

  const refineReason = (): string =>
    runtime.renderedCount() >= GRAPH_CANVAS_REFINE_LIMIT
      ? 'FA2 refine supports under 5,000 nodes — use clusters or click a cluster first'
      : 'Barnes-Hut FA2 refine layout';

  return (
    <div
      class={cn(
        'relative flex min-h-0 flex-col border-b border-line',
        props.fullBleed === true && 'flex-1',
      )}
    >
      <GraphCanvasToolbar
        renderedCount={runtime.renderedCount()}
        viewMode={runtime.viewMode()}
        layoutNote={runtime.layoutNote()}
        focusedClusterLabel={runtime.focusedClusterLabel()}
        hasClusters={runtime.hasClusters()}
        canRefine={runtime.canRefine()}
        refining={runtime.refining()}
        refineDisabledReason={refineReason()}
        onBackToClusters={runtime.handleBackToClusters}
        onToggleFullGraph={runtime.handleToggleFullGraph}
        onRefine={runtime.runRefine}
        onFit={runtime.resetView}
      />
      <Show
        when={props.nodes.length > 0}
        fallback={
          <EmptyState
            variant="compact"
            class="px-2 py-2 "
            title="Build or load the repo graph to explore."
          />
        }
      >
        <div
          class={cn(
            'relative min-h-[260px] w-full overflow-hidden bg-base',
            props.fullBleed === true ? 'flex-1' : 'h-[min(70vh,560px)]',
          )}
        >
          <div
            ref={runtime.setContainer}
            class="absolute inset-0 select-none"
            role="application"
            aria-label="Code graph canvas"
          />
          <GraphCanvasOverlays
            viewMode={runtime.viewMode()}
            hoveredInfo={runtime.hoveredInfo()}
            canFocusSelected={runtime.canFocusSelected()}
            onZoomIn={runtime.zoomIn}
            onZoomOut={runtime.zoomOut}
            onFocusSelected={runtime.handleFocusSelected}
            onResetView={runtime.resetView}
          />
        </div>
      </Show>
    </div>
  );
}
