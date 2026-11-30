import { DragOverlay, useDroppable } from '@dnd-kit/solid';
import { Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { useLatticeRuntime } from './lattice-context';
import { parseLatticeDragData } from './lattice-dnd';
import type { LatticeDockEdge, LatticeDroppableData } from './lattice-types';

const EDGE_CLASSES: Readonly<Record<LatticeDockEdge, string>> = {
  left: 'inset-y-2 left-1 w-6',
  right: 'inset-y-2 right-1 w-6',
  top: 'inset-x-2 top-1 h-5',
  bottom: 'inset-x-2 bottom-1 h-5',
};

const EDGE_PREVIEW_CLASSES: Readonly<Record<LatticeDockEdge, string>> = {
  left: 'inset-y-1 left-1 w-1/4',
  right: 'inset-y-1 right-1 w-1/4',
  top: 'inset-x-1 top-1 h-1/4',
  bottom: 'inset-x-1 bottom-1 h-1/4',
};

function RootEdgeZone(props: { readonly edge: LatticeDockEdge }): JSX.Element {
  const [local] = splitProps(props, ['edge']);
  const droppable = useDroppable({
    get id() {
      return `lattice-root-edge:${local.edge}`;
    },
    get data(): LatticeDroppableData {
      return { kind: 'root-edge', edge: local.edge };
    },
  });

  return (
    <>
      <div
        ref={droppable.ref}
        data-lattice-root-edge={local.edge}
        class={cn(
          'pointer-events-auto absolute z-30 rounded-card border border-dashed transition-base motion-reduce:transition-none',
          EDGE_CLASSES[local.edge],
          droppable.isDropTarget()
            ? 'scale-100 border-accent bg-accent/20'
            : 'scale-[0.98] border-line/70 bg-panel/35 hover:scale-100 hover:border-accent/60',
        )}
      />
      <Show when={droppable.isDropTarget()}>
        <div
          aria-hidden="true"
          class={cn(
            'lattice-pop pointer-events-none absolute z-20 rounded-floating border-2 border-accent bg-accent/15 transition-base motion-reduce:transition-none',
            EDGE_PREVIEW_CLASSES[local.edge],
          )}
        />
      </Show>
    </>
  );
}

export function LatticeDropOverlay(): JSX.Element {
  const runtime = useLatticeRuntime();
  const isDragging = (): boolean => runtime.activeDrag() !== null;

  return (
    <>
      <Show when={isDragging()}>
        <div class="lattice-enter pointer-events-none absolute inset-0 z-30">
          <RootEdgeZone edge="left" />
          <RootEdgeZone edge="right" />
          <RootEdgeZone edge="top" />
          <RootEdgeZone edge="bottom" />
        </div>
      </Show>
      <DragOverlay dropAnimation={null}>
        {(source) => {
          const parsed = parseLatticeDragData(source.data);
          const view =
            parsed !== null && parsed.kind === 'tab' ? runtime.getView(parsed.viewId) : undefined;
          let label = 'Panel';
          if (parsed !== null) {
            label = parsed.kind === 'tab' ? (view?.title ?? parsed.viewId) : parsed.label;
          }
          const icon =
            parsed !== null && parsed.kind === 'tab'
              ? (view?.icon ?? 'i-mdi-tab')
              : 'i-mdi-dock-window';
          const floatingHint = runtime.activeDrag()?.target?.kind === 'float-new';

          return (
            <div class="surface-floating lattice-pop pointer-events-none flex scale-105 items-center gap-2 rounded-floating px-3 py-1.5 text-body-strong text-fg">
              <span class={cn(icon, 'size-3.5 text-accent-text')} aria-hidden="true" />
              <span>{label}</span>
              <Show when={floatingHint}>
                <span class="rounded-pill border border-accent/30 bg-accent/15 px-1.5 py-0.5 text-body text-accent-text">
                  Float
                </span>
              </Show>
            </div>
          );
        }}
      </DragOverlay>
    </>
  );
}
