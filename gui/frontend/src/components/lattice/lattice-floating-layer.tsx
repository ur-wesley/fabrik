import { createMemo, createSignal, For, onCleanup, Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { GlassSurface } from '../ui/glass-surface';
import { IconButton } from '../ui/icon-button';
import { useLattice, useLatticeRuntime } from './lattice-context';
import { LatticeNodeView } from './lattice-node-view';
import { attachWindowPointerSession, stringArraysEqual } from './lattice-pointer';
import { findFirstTabsNode } from './lattice-tree-helpers';
import type { LatticeFloatingWindow, LatticeRect } from './lattice-types';

type ResizeEdge = 'n' | 's' | 'e' | 'w' | 'ne' | 'nw' | 'se' | 'sw';

const MIN_FLOAT_W = 220;
const MIN_FLOAT_H = 140;

const RESIZE_HANDLES: readonly { readonly edge: ResizeEdge; readonly class: string }[] = [
  { edge: 'n', class: 'inset-x-2 top-0 h-1 cursor-ns-resize' },
  { edge: 's', class: 'inset-x-2 bottom-0 h-1.5 cursor-ns-resize' },
  { edge: 'w', class: 'inset-y-2 left-0 w-1.5 cursor-ew-resize' },
  { edge: 'e', class: 'inset-y-2 right-0 w-1.5 cursor-ew-resize' },
  { edge: 'nw', class: 'top-0 left-0 size-2.5 cursor-nwse-resize' },
  { edge: 'ne', class: 'top-0 right-0 size-2.5 cursor-nesw-resize' },
  { edge: 'sw', class: 'bottom-0 left-0 size-2.5 cursor-nesw-resize' },
  { edge: 'se', class: 'right-0 bottom-0 size-2.5 cursor-nwse-resize' },
];

function resizeRectForEdge(input: {
  readonly origin: LatticeRect;
  readonly edge: ResizeEdge;
  readonly dx: number;
  readonly dy: number;
}): LatticeRect {
  let { x, y, width, height } = input.origin;
  if (input.edge.includes('e')) {
    width = Math.max(MIN_FLOAT_W, input.origin.width + input.dx);
  }
  if (input.edge.includes('s')) {
    height = Math.max(MIN_FLOAT_H, input.origin.height + input.dy);
  }
  if (input.edge.includes('w')) {
    const nextW = Math.max(MIN_FLOAT_W, input.origin.width - input.dx);
    x = input.origin.x + (input.origin.width - nextW);
    width = nextW;
  }
  if (input.edge.includes('n')) {
    const nextH = Math.max(MIN_FLOAT_H, input.origin.height - input.dy);
    y = input.origin.y + (input.origin.height - nextH);
    height = nextH;
  }
  return {
    x: Math.round(Math.max(0, x)),
    y: Math.round(Math.max(0, y)),
    width: Math.round(width),
    height: Math.round(height),
  };
}

function FloatingWindowCard(props: { readonly win: LatticeFloatingWindow }): JSX.Element {
  const [local] = splitProps(props, ['win']);
  const lattice = useLattice();
  const runtime = useLatticeRuntime();
  const [interacting, setInteracting] = createSignal(false);

  let activeCleanup: (() => void) | undefined;

  const stopPointer = (): void => {
    activeCleanup?.();
    activeCleanup = undefined;
    setInteracting(false);
  };

  onCleanup(stopPointer);

  const startMove = (event: PointerEvent): void => {
    if (event.button !== 0 || !event.isPrimary) {
      return;
    }
    event.preventDefault();
    stopPointer();
    setInteracting(true);
    lattice.actions.focusFloating(local.win.id);
    const startX = event.clientX;
    const startY = event.clientY;
    const origin = local.win.rect;

    const winId = local.win.id;
    const onMove = (moveEvent: PointerEvent): void => {
      const box = runtime.workspaceEl()?.getBoundingClientRect();
      const maxX = box !== undefined ? Math.max(0, box.width - origin.width) : 2000;
      const maxY = box !== undefined ? Math.max(0, box.height - 40) : 2000;
      lattice.actions.moveFloating(winId, {
        ...origin,
        x: Math.round(Math.max(0, Math.min(maxX, origin.x + (moveEvent.clientX - startX)))),
        y: Math.round(Math.max(0, Math.min(maxY, origin.y + (moveEvent.clientY - startY)))),
      });
    };

    activeCleanup = attachWindowPointerSession(onMove, stopPointer);
  };

  const startResize = (edge: ResizeEdge, event: PointerEvent): void => {
    if (event.button !== 0 || !event.isPrimary) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    stopPointer();
    setInteracting(true);
    lattice.actions.focusFloating(local.win.id);
    const startX = event.clientX;
    const startY = event.clientY;
    const origin = local.win.rect;

    const winId = local.win.id;
    const onMove = (moveEvent: PointerEvent): void => {
      lattice.actions.moveFloating(
        winId,
        resizeRectForEdge({
          origin,
          edge,
          dx: moveEvent.clientX - startX,
          dy: moveEvent.clientY - startY,
        }),
      );
    };

    activeCleanup = attachWindowPointerSession(onMove, stopPointer);
  };

  const titleText = (): string => {
    if (local.win.title !== undefined && local.win.title !== '') {
      return local.win.title;
    }
    const first = findFirstTabsNode(local.win.node);
    const active = first?.activeTab;
    return active !== null && active !== undefined
      ? (runtime.getView(active)?.title ?? active)
      : 'Floating Window';
  };

  const dockBack = (): void => {
    const firstRootTabs = findFirstTabsNode(lattice.state().root);
    if (firstRootTabs !== null) {
      lattice.actions.dockFloating(local.win.id, {
        kind: 'tab-insert',
        tabsId: firstRootTabs.id,
        index: firstRootTabs.tabs.length,
      });
      return;
    }
    lattice.actions.dockFloating(local.win.id, { kind: 'root-edge', edge: 'right' });
  };

  const windowStyle = (): JSX.CSSProperties => ({
    left: `${local.win.rect.x}px`,
    top: `${local.win.rect.y}px`,
    width: `${local.win.rect.width}px`,
    height: local.win.minimized === true ? '34px' : `${local.win.rect.height}px`,
    'z-index': String(local.win.zIndex),
  });

  return (
    <GlassSurface
      tag="section"
      data-lattice-float={local.win.id}
      aria-label={titleText()}
      onPointerDown={() => lattice.actions.focusFloating(local.win.id)}
      style={windowStyle()}
      class={cn(
        'lattice-pop pointer-events-auto absolute flex flex-col overflow-hidden text-fg',
        interacting()
          ? undefined
          : 'transition-[height,opacity,box-shadow] duration-200 ease-out motion-reduce:transition-none',
      )}
    >
      <header
        onPointerDown={startMove}
        class="flex h-8 shrink-0 cursor-move select-none items-center justify-between gap-2 border-b border-line bg-panel/60 px-2.5"
      >
        <div class="flex min-w-0 items-center gap-1.5">
          <span class="i-mdi-dock-window size-3.5 text-accent-text" aria-hidden="true" />
          <span class="truncate text-body font-semibold text-fg">{titleText()}</span>
        </div>
        <div
          class="flex shrink-0 items-center gap-0.5"
          onPointerDown={(event) => event.stopPropagation()}
        >
          <IconButton
            size="sm"
            label={
              local.win.minimized === true ? 'Restore floating window' : 'Minimize floating window'
            }
            aria-label={local.win.minimized === true ? 'Restore floating window' : 'Minimize'}
            onClick={() => lattice.actions.toggleMinimizeFloat(local.win.id)}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg"
          >
            <span
              class={cn(
                local.win.minimized === true ? 'i-mdi-window-restore' : 'i-mdi-window-minimize',
                'size-3.5',
              )}
              aria-hidden="true"
            />
          </IconButton>
          <IconButton
            size="sm"
            label="Dock back into workspace"
            aria-label="Dock back into workspace"
            onClick={dockBack}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg"
          >
            <span class="i-mdi-dock-right size-3.5" aria-hidden="true" />
          </IconButton>
        </div>
      </header>

      <Show when={local.win.minimized !== true}>
        <div class="flex h-full w-full min-h-0 flex-1 flex-col overflow-hidden">
          <LatticeNodeView node={local.win.node} floatId={local.win.id} parentSplitId={null} />
        </div>
        <For each={RESIZE_HANDLES}>
          {(handle) => (
            <div
              onPointerDown={(e) => startResize(handle.edge, e)}
              class={cn('absolute', handle.class)}
            />
          )}
        </For>
      </Show>
    </GlassSurface>
  );
}

export function LatticeFloatingLayer(): JSX.Element {
  const lattice = useLattice();
  const floatIds = createMemo(() => lattice.state().floating.map((win) => win.id), undefined, {
    equals: stringArraysEqual,
  });
  const floatById = (id: string): LatticeFloatingWindow | undefined =>
    lattice.state().floating.find((win) => win.id === id);

  return (
    <div class="pointer-events-none absolute inset-0 z-20 overflow-hidden">
      <For each={floatIds()}>
        {(floatId) => (
          <FloatingWindowCard
            win={
              floatById(floatId) ?? {
                id: floatId,
                rect: { x: 0, y: 0, width: 220, height: 140 },
                zIndex: 20,
                node: { id: `${floatId}-empty`, kind: 'tabs', tabs: [], activeTab: null },
              }
            }
          />
        )}
      </For>
    </div>
  );
}
