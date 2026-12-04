import { For, Show, createMemo, splitProps, untrack, type JSX } from 'solid-js';
import { ResizableHandle } from '../../components/layout/resizable-handle';
import {
  MAX_TERMINAL_SPLIT_RATIO,
  MIN_TERMINAL_SPLIT_RATIO,
  computeSplitGeometry,
  type TerminalSplitHandle,
  type TerminalSplitRect,
} from '../../lib/terminal-split-tree';
import { cn } from '../../lib/utils';
import type { TerminalSplitNode } from '../../types/terminal';

export interface TerminalSplitLayoutProps {
  readonly layout: TerminalSplitNode;
  readonly paneIds: readonly string[];
  readonly minPanePx?: number;
  readonly onResizeSplit: (splitId: string, ratio: number) => void;
  readonly renderPane: (sessionId: string) => JSX.Element;
  readonly class?: string;
}

const FALLBACK_RECT: TerminalSplitRect = { left: 0, top: 0, width: 100, height: 100 };
const FALLBACK_RATIO = 0.5;
const HANDLE_BAR_PX = 6;
const HANDLE_HALF_PX = HANDLE_BAR_PX / 2;
const DEFAULT_MIN_PANE_PX = 120;

function clampRatio(value: number, low: number, high: number): number {
  return Math.min(high, Math.max(low, value));
}

function handleStyle(handle: TerminalSplitHandle): JSX.CSSProperties {
  if (handle.direction === 'horizontal') {
    return {
      left: `calc(${handle.left}% - ${HANDLE_HALF_PX}px)`,
      top: `${handle.top}%`,
      width: `${HANDLE_BAR_PX}px`,
      height: `${handle.height}%`,
    };
  }
  return {
    left: `${handle.left}%`,
    top: `calc(${handle.top}% - ${HANDLE_HALF_PX}px)`,
    width: `${handle.width}%`,
    height: `${HANDLE_BAR_PX}px`,
  };
}

interface RatioBounds {
  readonly low: number;
  readonly high: number;
}

/**
 * Renders a nested terminal split tree as absolutely positioned panes plus
 * draggable dividers. Panes are mounted from one flat keyed `<For>` so that
 * splitting, closing, resizing or flipping orientation never unmounts a
 * surviving `GhosttySurface` (and therefore never reboots its WASM instance).
 */
export function TerminalSplitLayout(props: TerminalSplitLayoutProps): JSX.Element {
  const [local] = splitProps(props, [
    'layout',
    'paneIds',
    'minPanePx',
    'onResizeSplit',
    'renderPane',
    'class',
  ]);

  let containerRef: HTMLDivElement | undefined;

  const geometry = createMemo(() => computeSplitGeometry(local.layout));
  const handleIds = createMemo<readonly string[]>(() =>
    geometry().handles.map((handle) => handle.splitId),
  );

  const findHandle = (splitId: string): TerminalSplitHandle | undefined =>
    geometry().handles.find((handle) => handle.splitId === splitId);

  const paneStyle = (sessionId: string): JSX.CSSProperties => {
    const rect = geometry().leafRects.get(sessionId) ?? FALLBACK_RECT;
    return {
      left: `${rect.left}%`,
      top: `${rect.top}%`,
      width: `${rect.width}%`,
      height: `${rect.height}%`,
    };
  };

  const splitDirection = (): string =>
    local.layout.kind === 'split' ? local.layout.direction : 'single';

  const axisPxFor = (handle: TerminalSplitHandle): number => {
    const box = containerRef?.getBoundingClientRect();
    if (box === undefined) {
      return 1;
    }
    const axis = handle.direction === 'horizontal' ? box.width : box.height;
    const containerPct =
      handle.direction === 'horizontal' ? handle.containerWidthPct : handle.containerHeightPct;
    return Math.max(1, axis * (containerPct / 100));
  };

  const ratioBoundsFor = (handle: TerminalSplitHandle, axisPx: number): RatioBounds => {
    const minPx = local.minPanePx ?? DEFAULT_MIN_PANE_PX;
    const firstMin = Math.min(0.45, (minPx * handle.firstSpanCount) / axisPx);
    const secondMin = Math.min(0.45, (minPx * handle.secondSpanCount) / axisPx);
    const low = Math.max(MIN_TERMINAL_SPLIT_RATIO, firstMin);
    const high = Math.min(MAX_TERMINAL_SPLIT_RATIO, 1 - secondMin);
    if (low > high) {
      return { low: FALLBACK_RATIO, high: FALLBACK_RATIO };
    }
    return { low, high };
  };

  return (
    <div
      ref={(el) => {
        containerRef = el;
      }}
      data-testid="terminal-split-layout"
      data-split-direction={splitDirection()}
      class={cn('relative flex min-h-0 min-w-0 flex-1 overflow-hidden', local.class)}
    >
      <For each={local.paneIds}>
        {(sessionId) => (
          <div
            data-testid={`terminal-split-pane-${sessionId}`}
            class="absolute flex min-h-0 min-w-0 flex-col overflow-hidden"
            style={paneStyle(sessionId)}
          >
            {untrack(() => local.renderPane(sessionId))}
          </div>
        )}
      </For>

      <For each={handleIds()}>
        {(splitId) => {
          let dragStartRatio = FALLBACK_RATIO;
          let dragStartAxisPx = 1;
          let dragLowRatio = MIN_TERMINAL_SPLIT_RATIO;
          let dragHighRatio = MAX_TERMINAL_SPLIT_RATIO;

          const handle = (): TerminalSplitHandle | undefined => findHandle(splitId);

          const onDragStart = (): void => {
            const current = handle();
            if (current === undefined) {
              return;
            }
            const axisPx = axisPxFor(current);
            const bounds = ratioBoundsFor(current, axisPx);
            dragStartRatio = current.ratio;
            dragStartAxisPx = axisPx;
            dragLowRatio = bounds.low;
            dragHighRatio = bounds.high;
          };

          const onDragDelta = (deltaPx: number): void => {
            const current = handle();
            if (current === undefined) {
              return;
            }
            const next = clampRatio(
              dragStartRatio + deltaPx / dragStartAxisPx,
              dragLowRatio,
              dragHighRatio,
            );
            local.onResizeSplit(current.splitId, next);
          };

          const onStep = (stepPx: number): void => {
            const current = handle();
            if (current === undefined) {
              return;
            }
            const axisPx = axisPxFor(current);
            const bounds = ratioBoundsFor(current, axisPx);
            const fallbackDelta = stepPx < 0 ? -0.05 : 0.05;
            const delta = axisPx > 1 ? stepPx / axisPx : fallbackDelta;
            const next = clampRatio(current.ratio + delta, bounds.low, bounds.high);
            local.onResizeSplit(current.splitId, next);
          };

          const onReset = (): void => {
            const current = handle();
            if (current === undefined) {
              return;
            }
            local.onResizeSplit(current.splitId, FALLBACK_RATIO);
          };

          return (
            <Show when={handle()}>
              {(resolved) => (
                <div class="absolute z-10 flex" style={handleStyle(resolved())}>
                  <ResizableHandle
                    orientation={resolved().direction === 'horizontal' ? 'vertical' : 'horizontal'}
                    label="Resize terminal panes"
                    value={Math.round(resolved().ratio * 100)}
                    min={Math.round(MIN_TERMINAL_SPLIT_RATIO * 100)}
                    max={Math.round(MAX_TERMINAL_SPLIT_RATIO * 100)}
                    onDragStart={onDragStart}
                    onDragDelta={onDragDelta}
                    onStep={onStep}
                    onReset={onReset}
                  />
                </div>
              )}
            </Show>
          );
        }}
      </For>
    </div>
  );
}
