import { type JSX, Show } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { FastTip } from '../../components/ui/action-tooltip';
import { GlassSurface } from '../../components/ui/glass-surface';
import { SectionLabel } from '../../components/ui/section-label';

export type CanvasViewMode = 'clusters' | 'cluster' | 'full';

export interface HoveredNodeInfo {
  readonly label: string;
  readonly kind: string;
  readonly degree: number;
}

export function GraphCanvasToolbar(props: {
  readonly renderedCount: number;
  readonly viewMode: CanvasViewMode;
  readonly layoutNote: string;
  readonly focusedClusterLabel: string;
  readonly hasClusters: boolean;
  readonly canRefine: boolean;
  readonly refining: boolean;
  readonly refineDisabledReason: string;
  readonly onBackToClusters: () => void;
  readonly onToggleFullGraph: () => void;
  readonly onRefine: () => void;
  readonly onFit: () => void;
}): JSX.Element {
  return (
    <div class="surface-toolbar flex h-8 shrink-0 items-center gap-1.5 border-b border-line px-2">
      <SectionLabel as="p" class="truncate">
        graph · {props.renderedCount} {props.viewMode === 'clusters' ? 'clusters' : 'nodes'} ·{' '}
        {props.layoutNote}
      </SectionLabel>
      <Show when={props.viewMode === 'cluster' && props.focusedClusterLabel !== ''}>
        <Badge variant="info" class="max-w-44 shrink-0 truncate text-code">
          {props.focusedClusterLabel}
        </Badge>
      </Show>
      <div class="ml-auto flex shrink-0 items-center gap-1">
        <Show when={props.viewMode === 'cluster'}>
          <FastTip label="Back to all community clusters">
            <Button
              variant="secondary"
              size="sm"
              onClick={props.onBackToClusters}
              class="h-6 px-2 text-code"
            >
              ← clusters
            </Button>
          </FastTip>
        </Show>
        <Show when={props.hasClusters}>
          <FastTip
            label={props.viewMode === 'full' ? 'Switch to community clusters' : 'Show full graph'}
          >
            <Button
              variant="secondary"
              size="sm"
              onClick={props.onToggleFullGraph}
              class="h-6 px-2 text-code"
            >
              {props.viewMode === 'full' ? 'clusters' : 'full graph'}
            </Button>
          </FastTip>
        </Show>
        <FastTip label={props.refineDisabledReason} disabled={!props.canRefine}>
          <Button
            variant="secondary"
            size="sm"
            disabled={!props.canRefine}
            onClick={props.onRefine}
            class="h-6 px-2 text-code"
          >
            {props.refining ? 'refining…' : 'refine'}
          </Button>
        </FastTip>
        <FastTip label="Fit graph to view">
          <Button variant="secondary" size="sm" onClick={props.onFit} class="h-6 px-2 text-code">
            fit
          </Button>
        </FastTip>
      </div>
    </div>
  );
}

export function GraphCanvasOverlays(props: {
  readonly viewMode: CanvasViewMode;
  readonly hoveredInfo: HoveredNodeInfo | null;
  readonly canFocusSelected: boolean;
  readonly onZoomIn: () => void;
  readonly onZoomOut: () => void;
  readonly onFocusSelected: () => void;
  readonly onResetView: () => void;
}): JSX.Element {
  return (
    <>
      <GlassSurface class="pointer-events-auto absolute top-2 right-2 flex items-center gap-0.5 px-1 py-1">
        <FastTip label="Zoom in">
          <Button
            variant="ghost"
            size="icon"
            onClick={props.onZoomIn}
            aria-label="Zoom in"
            class="size-6 hover:text-fg"
          >
            <span class="i-mdi-plus size-4" aria-hidden="true" />
          </Button>
        </FastTip>
        <FastTip label="Zoom out">
          <Button
            variant="ghost"
            size="icon"
            onClick={props.onZoomOut}
            aria-label="Zoom out"
            class="size-6 hover:text-fg"
          >
            <span class="i-mdi-minus size-4" aria-hidden="true" />
          </Button>
        </FastTip>
        <Show when={props.canFocusSelected}>
          <FastTip label="Center on selected symbol">
            <Button
              variant="ghost"
              size="icon"
              onClick={props.onFocusSelected}
              aria-label="Center on selected symbol"
              class="size-6 hover:text-fg"
            >
              <span class="i-mdi-crosshairs-gps size-4" aria-hidden="true" />
            </Button>
          </FastTip>
        </Show>
        <FastTip label="Reset view">
          <Button
            variant="ghost"
            size="icon"
            onClick={props.onResetView}
            aria-label="Reset view"
            class="size-6 hover:text-fg"
          >
            <span class="i-mdi-fit-to-screen-outline size-4" aria-hidden="true" />
          </Button>
        </FastTip>
      </GlassSurface>
      <GlassSurface class="pointer-events-none absolute bottom-2 left-2 flex max-w-[75%] items-center gap-1.5 px-2 py-1 text-body">
        <Show
          when={props.hoveredInfo}
          fallback={
            <span class="truncate text-muted">
              {props.viewMode === 'clusters'
                ? 'Click a cluster to inspect · Scroll to zoom · Drag to pan'
                : 'Click a node to inspect · Scroll to zoom · Drag to pan'}
            </span>
          }
        >
          {(info) => (
            <>
              <Badge variant="info" class="shrink-0">
                {info().kind}
              </Badge>
              <span class="truncate text-code text-fg">{info().label}</span>
              <span class="shrink-0 text-code text-muted">· {info().degree} edges</span>
            </>
          )}
        </Show>
      </GlassSurface>
    </>
  );
}
