import {
  children as resolveChildren,
  createEffect,
  createSignal,
  For,
  type JSX,
  Show,
  splitProps,
  untrack,
} from 'solid-js';
import { readJSON, writeJSON } from '../../core/storage';
import { cn } from '../../lib/utils';
import { ResizableHandle } from './resizable-handle';

interface SplitSizesEnvelope {
  readonly version: 1;
  readonly status: 'ready';
  readonly context: readonly number[];
  readonly savedAt: number;
}

function isSizeList(value: unknown): value is readonly number[] {
  return (
    Array.isArray(value) &&
    value.length > 0 &&
    value.every((item) => typeof item === 'number' && Number.isFinite(item))
  );
}

function isSplitSizesValue(value: unknown): value is readonly number[] {
  if (!isSizeList(value)) {
    return false;
  }
  return value.every((item) => item > 0);
}

/**
 * Plain-JS read of the persisted split distribution. Every split pane on screen
 * reads this on mount, so it deliberately skips the Zod envelope validation and
 * accepts both the `{ version, status, context }` envelope and the legacy raw
 * `number[]` array written before the envelope existed.
 */
function readStoredSizes(storageKey: string, fallback: readonly number[]): readonly number[] {
  const stored = readJSON(storageKey, null);
  if (stored === null) {
    return fallback;
  }
  if (Array.isArray(stored)) {
    return isSplitSizesValue(stored) ? stored : fallback;
  }
  if (typeof stored !== 'object') {
    return fallback;
  }
  const envelope = stored as Partial<SplitSizesEnvelope>;
  if (envelope.version !== 1 || envelope.status !== 'ready') {
    return fallback;
  }
  return isSplitSizesValue(envelope.context) ? envelope.context : fallback;
}

function writeStoredSizes(storageKey: string, sizes: readonly number[]): void {
  const envelope: SplitSizesEnvelope = {
    version: 1,
    status: 'ready',
    context: sizes,
    savedAt: Date.now(),
  };
  writeJSON(storageKey, envelope);
}

export interface ResizableSplitPaneProps {
  readonly direction?: 'horizontal' | 'vertical';
  readonly storageKey?: string;
  readonly defaultSizes?: readonly number[];
  readonly minSize?: number;
  readonly minSizes?: readonly number[];
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly onSizesChange?: (sizes: readonly number[]) => void;
  readonly collapsedIndices?: readonly number[];
  readonly collapsedSizes?: readonly string[];
}

const HANDLE_SIZE_PX = 6;

function equalSizes(count: number): number[] {
  if (count <= 1) {
    return [100];
  }
  const each = 100 / count;
  return Array.from({ length: count }, () => each);
}

function normalizeSizes(input: readonly number[], count: number): number[] {
  if (count <= 1) {
    return [100];
  }
  if (input.length !== count) {
    return equalSizes(count);
  }
  const total = input.reduce((sum, value) => sum + value, 0);
  if (!Number.isFinite(total) || total <= 0) {
    return equalSizes(count);
  }
  return input.map((value) =>
    Number.isFinite(value) && value > 0 ? (value / total) * 100 : 100 / count,
  );
}

/**
 * Multi-pane split container built on `ResizableHandle`.
 * Drag deltas are measured from a `dragStartSizes` snapshot (never compounded),
 * only the dragged pair is touched, and panes use flex-grow distribution
 * so dividers never overflow the container.
 */
export function ResizableSplitPane(props: ResizableSplitPaneProps): JSX.Element {
  const [local] = splitProps(props, [
    'direction',
    'storageKey',
    'defaultSizes',
    'minSize',
    'minSizes',
    'class',
    'children',
    'onSizesChange',
    'collapsedIndices',
    'collapsedSizes',
  ]);

  const resolved = resolveChildren(() => local.children);
  const count = (): number => Math.max(1, resolved.toArray().length);
  const vertical = (): boolean => local.direction === 'vertical';

  const readStored = (): readonly number[] => {
    const fallback = local.defaultSizes ?? equalSizes(count());
    if (local.storageKey === undefined || local.storageKey === '') {
      return fallback;
    }
    return readStoredSizes(local.storageKey, fallback);
  };

  const [sizes, setSizes] = createSignal<number[]>(normalizeSizes(readStored(), count()));
  let containerRef: HTMLDivElement | undefined;
  let dragStartSizes: number[] = untrack(() => [...sizes()]);
  let dragTotalPx = 1;
  let lastKey = '';

  createEffect(() => {
    const key = `${local.storageKey ?? ''}::${count()}`;
    if (key === lastKey) {
      return;
    }
    lastKey = key;
    setSizes(normalizeSizes(readStored(), count()));
  });

  createEffect(() => {
    const current = sizes();
    if (local.storageKey !== undefined && local.storageKey !== '') {
      writeStoredSizes(local.storageKey, current);
    }
    local.onSizesChange?.(current);
  });

  const minPxFor = (index: number): number => {
    const perPane = local.minSizes?.[index];
    if (perPane !== undefined && Number.isFinite(perPane)) {
      return perPane;
    }
    return local.minSize ?? 200;
  };

  const minPctFor = (index: number): number => {
    const box = containerRef?.getBoundingClientRect();
    if (box === undefined) {
      return 8;
    }
    const total = vertical() ? box.height : box.width;
    if (!Number.isFinite(total) || total <= 0) {
      return 8;
    }
    const usable = total - (count() - 1) * HANDLE_SIZE_PX;
    if (usable <= 0) {
      return 8;
    }
    return Math.min(40, (minPxFor(index) / usable) * 100);
  };

  const clampPair = (
    index: number,
    firstStart: number,
    secondStart: number,
    deltaPct: number,
  ): void => {
    const pairSum = firstStart + secondStart;
    const low = minPctFor(index);
    const high = pairSum - minPctFor(index + 1);
    if (high < low) {
      return;
    }
    const nextFirst = Math.min(high, Math.max(low, firstStart + deltaPct));
    const nextSecond = pairSum - nextFirst;
    setSizes((prev) => {
      const next = [...prev];
      next[index] = nextFirst;
      next[index + 1] = nextSecond;
      return next;
    });
  };

  const handleDragStart = (index: number): void => {
    setDraggingPane(index);
    dragStartSizes = [...sizes()];
    const box = containerRef?.getBoundingClientRect();
    let mainAxis = 0;
    if (box !== undefined) {
      mainAxis = vertical() ? box.height : box.width;
    }
    dragTotalPx = Math.max(1, mainAxis - (count() - 1) * HANDLE_SIZE_PX);
  };

  const handleDragEnd = (): void => {
    setDraggingPane(null);
  };

  const handleDragDelta = (index: number, deltaPx: number): void => {
    const deltaPct = (deltaPx / dragTotalPx) * 100;
    const firstStart = dragStartSizes[index] ?? 0;
    const secondStart = dragStartSizes[index + 1] ?? 0;
    clampPair(index, firstStart, secondStart, deltaPct);
  };

  const handleStep = (index: number, stepPx: number): void => {
    const box = containerRef?.getBoundingClientRect();
    let mainAxis = 0;
    if (box !== undefined) {
      mainAxis = vertical() ? box.height : box.width;
    }
    const usable = mainAxis - (count() - 1) * HANDLE_SIZE_PX;
    let deltaPct: number;
    if (usable > 0) {
      deltaPct = (stepPx / usable) * 100;
    } else if (Math.abs(stepPx) > 30) {
      deltaPct = stepPx < 0 ? -8 : 8;
    } else {
      deltaPct = stepPx < 0 ? -2 : 2;
    }
    const current = sizes();
    const first = current[index] ?? 0;
    const second = current[index + 1] ?? 0;
    clampPair(index, first, second, deltaPct);
  };

  const handleReset = (): void => {
    setSizes(normalizeSizes(local.defaultSizes ?? equalSizes(count()), count()));
  };

  const isCollapsed = (index: number): boolean => local.collapsedIndices?.includes(index) === true;

  const [draggingPane, setDraggingPane] = createSignal<number | null>(null);

  /**
   * Collapse animation: expanded and collapsed panes share `flex-basis: 0%`
   * and only differ in `flex-grow` (proportional share vs `0`) plus a
   * `2.5rem` main-axis floor that matches the `w-10` icon rail. Both
   * properties interpolate, so toggling `collapsedIndices` glides the
   * sidebars open/closed instead of jumping. Pointer drags set
   * `draggingPane` to drop the transition (no rubber-banding), and
   * `motion-reduce:transition-none` makes the toggle instant when the OS
   * requests reduced motion. Persisted `sizes` are never touched by the
   * collapse, so reload restores the exact pre-collapse distribution.
   */
  const paneStyle = (index: number): JSX.CSSProperties => {
    if (isCollapsed(index)) {
      const floor = local.collapsedSizes?.[index] ?? '2.5rem';
      return vertical()
        ? { 'flex-grow': '0', 'flex-shrink': '0', 'flex-basis': '0%', 'min-height': floor }
        : { 'flex-grow': '0', 'flex-shrink': '0', 'flex-basis': '0%', 'min-width': floor };
    }
    const value = sizes()[index] ?? 100 / Math.max(1, count());
    return vertical()
      ? { 'flex-grow': String(value), 'flex-shrink': '1', 'flex-basis': '0%', 'min-height': '0px' }
      : { 'flex-grow': String(value), 'flex-shrink': '1', 'flex-basis': '0%', 'min-width': '0px' };
  };

  const paneTransitionClass = (): string => {
    if (draggingPane() !== null) {
      return '';
    }
    return vertical()
      ? 'transition-[flex-grow,min-height] duration-200 ease-out motion-reduce:transition-none'
      : 'transition-[flex-grow,min-width] duration-200 ease-out motion-reduce:transition-none';
  };

  return (
    <div
      ref={(el) => {
        containerRef = el;
      }}
      data-testid="resizable-split-pane"
      class={cn(
        'flex min-h-0 min-w-0 flex-1 overflow-hidden',
        vertical() ? 'flex-col' : 'flex-row',
        local.class,
      )}
    >
      <For each={resolved.toArray()}>
        {(pane, index) => (
          <>
            <Show when={index() > 0 && !isCollapsed(index() - 1) && !isCollapsed(index())}>
              <ResizableHandle
                orientation={vertical() ? 'horizontal' : 'vertical'}
                label={`Resize pane ${index() + 1}`}
                value={Math.round(sizes()[index()] ?? 0)}
                min={minPctFor(index())}
                max={100 - minPctFor(index() - 1)}
                onDragStart={() => handleDragStart(index() - 1)}
                onDragDelta={(deltaPx) => handleDragDelta(index() - 1, deltaPx)}
                onDragEnd={handleDragEnd}
                onStep={(stepPx) => handleStep(index() - 1, stepPx)}
                onReset={handleReset}
              />
            </Show>
            <div
              data-testid={`split-pane-${index()}`}
              class={cn(
                'flex min-h-0 min-w-0 flex-col overflow-hidden',
                paneTransitionClass(),
                isCollapsed(index()) && 'flex-none',
              )}
              style={paneStyle(index())}
            >
              {pane}
            </div>
          </>
        )}
      </For>
    </div>
  );
}
