import { createMemo, createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { ResizableHandle } from '../layout/resizable-handle';
import { useLattice } from './lattice-context';
import { LatticeNodeView } from './lattice-node-view';
import { stringArraysEqual } from './lattice-pointer';
import { normalizeSizes } from './lattice-tree-helpers';
import type { LatticeNode, LatticeSplitNode } from './lattice-types';

export interface LatticeSplitViewProps {
  readonly node: LatticeSplitNode;
  readonly floatId: string | null;
  readonly parentSplitId: string | null;
}

const HANDLE_SIZE_PX = 6;
const MIN_PANE_PX = 96;

export function LatticeSplitView(props: LatticeSplitViewProps): JSX.Element {
  const [local] = splitProps(props, ['node', 'floatId', 'parentSplitId']);
  const lattice = useLattice();
  const [draggingIndex, setDraggingIndex] = createSignal<number | null>(null);

  let containerRef: HTMLDivElement | undefined;
  let dragStartSizes: number[] = [];
  let dragTotalPx = 1;

  const isVertical = (): boolean => local.node.direction === 'col';
  const sizes = createMemo(() => normalizeSizes(local.node.sizes, local.node.children.length));

  const childIds = createMemo(() => local.node.children.map((child) => child.id), undefined, {
    equals: stringArraysEqual,
  });

  const childById = (id: string): LatticeNode | undefined =>
    local.node.children.find((child) => child.id === id);

  const minPct = (): number => {
    const box = containerRef?.getBoundingClientRect();
    if (box === undefined) {
      return 8;
    }
    const main = isVertical() ? box.height : box.width;
    const usable = main - (local.node.children.length - 1) * HANDLE_SIZE_PX;
    if (!Number.isFinite(usable) || usable <= 0) {
      return 8;
    }
    return Math.min(35, (MIN_PANE_PX / usable) * 100);
  };

  const clampPair = (
    index: number,
    firstStart: number,
    secondStart: number,
    deltaPct: number,
  ): void => {
    const pairSum = firstStart + secondStart;
    const floor = minPct();
    const high = pairSum - floor;
    if (high < floor) {
      return;
    }
    const nextFirst = Math.min(high, Math.max(floor, firstStart + deltaPct));
    const next = [...sizes()];
    next[index] = nextFirst;
    next[index + 1] = pairSum - nextFirst;
    lattice.actions.resizeSplit(local.node.id, next);
  };

  const mainAxisPx = (): number => {
    const box = containerRef?.getBoundingClientRect();
    if (box === undefined) {
      return 0;
    }
    return isVertical() ? box.height : box.width;
  };

  const handleDragStart = (index: number): void => {
    setDraggingIndex(index);
    dragStartSizes = [...sizes()];
    dragTotalPx = Math.max(1, mainAxisPx() - (local.node.children.length - 1) * HANDLE_SIZE_PX);
  };

  const handleDragDelta = (index: number, deltaPx: number): void => {
    const deltaPct = (deltaPx / dragTotalPx) * 100;
    clampPair(index, dragStartSizes[index] ?? 0, dragStartSizes[index + 1] ?? 0, deltaPct);
  };

  const handleStep = (index: number, stepPx: number): void => {
    const usable = mainAxisPx() - (local.node.children.length - 1) * HANDLE_SIZE_PX;
    let deltaPct: number;
    if (usable > 0) {
      deltaPct = (stepPx / usable) * 100;
    } else if (Math.abs(stepPx) > 30) {
      deltaPct = stepPx < 0 ? -8 : 8;
    } else {
      deltaPct = stepPx < 0 ? -2 : 2;
    }
    const current = sizes();
    clampPair(index, current[index] ?? 0, current[index + 1] ?? 0, deltaPct);
  };

  const handleReset = (): void => {
    const count = Math.max(1, local.node.children.length);
    const each = 100 / count;
    lattice.actions.resizeSplit(
      local.node.id,
      Array.from({ length: count }, () => each),
    );
  };

  const paneStyle = (index: number): JSX.CSSProperties => {
    const weight = sizes()[index] ?? 100 / Math.max(1, local.node.children.length);
    return isVertical()
      ? { 'flex-grow': String(weight), 'flex-shrink': '1', 'flex-basis': '0%', 'min-height': '0px' }
      : { 'flex-grow': String(weight), 'flex-shrink': '1', 'flex-basis': '0%', 'min-width': '0px' };
  };

  return (
    <div
      ref={(el) => {
        containerRef = el;
      }}
      data-lattice-split={local.node.id}
      data-lattice-direction={local.node.direction}
      class={cn(
        'flex min-h-0 min-w-0 flex-1 overflow-hidden',
        isVertical() ? 'flex-col' : 'flex-row',
      )}
    >
      <For each={childIds()}>
        {(childId, index) => (
          <>
            <Show when={index() > 0}>
              <ResizableHandle
                orientation={isVertical() ? 'horizontal' : 'vertical'}
                label={`Resize ${local.node.direction === 'col' ? 'row' : 'column'} ${index() + 1}`}
                value={Math.round(sizes()[index()] ?? 0)}
                min={Math.round(minPct())}
                max={Math.round(100 - minPct())}
                onDragStart={() => handleDragStart(index() - 1)}
                onDragDelta={(deltaPx) => handleDragDelta(index() - 1, deltaPx)}
                onDragEnd={() => setDraggingIndex(null)}
                onStep={(stepPx) => handleStep(index() - 1, stepPx)}
                onReset={handleReset}
              />
            </Show>
            <div
              data-lattice-split-child={childId}
              class={cn(
                'flex min-h-0 min-w-0 flex-col overflow-hidden',
                draggingIndex() === null
                  ? 'transition-[flex-grow] duration-200 ease-out motion-reduce:transition-none'
                  : undefined,
              )}
              style={paneStyle(index())}
            >
              <LatticeNodeView
                node={
                  childById(childId) ?? { id: childId, kind: 'tabs', tabs: [], activeTab: null }
                }
                floatId={local.floatId}
                parentSplitId={local.node.id}
              />
            </div>
          </>
        )}
      </For>
    </div>
  );
}
