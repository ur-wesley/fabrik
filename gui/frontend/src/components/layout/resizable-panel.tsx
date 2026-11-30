import { createSignal, Show, splitProps, untrack, type JSX } from 'solid-js';
import { Dynamic } from 'solid-js/web';
import { z } from 'zod';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../../lib/decision-machine';
import { cn } from '../../lib/utils';
import { ResizableHandle } from './resizable-handle';
import { Sidebar } from './sidebar';

const PanelSizeSchema = z.number().finite();

function panelSizeConfig(key: string): PersistenceConfig<'ready', number> {
  return {
    storageKey: key,
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: PanelSizeSchema,
  };
}

export interface ResizablePanelProps {
  readonly side: 'left' | 'right' | 'top' | 'bottom';
  readonly defaultSize: number;
  readonly minSize?: number;
  readonly maxSize?: number;
  readonly storageKey?: string;
  readonly step?: number;
  readonly as?: 'aside' | 'div' | 'section';
  readonly 'aria-label'?: string;
  readonly class?: string;
  readonly children?: JSX.Element;
}

function clampSize(value: number, min: number, max: number): number {
  if (!Number.isFinite(value)) {
    return min;
  }
  return Math.min(max, Math.max(min, Math.round(value)));
}

/**
 * Single-edge resizable sidebar/panel built on `ResizableHandle`.
 * `side` is the edge where the handle sits (e.g. `'left'` for a
 * right-docked inspector). Drag deltas are measured from `pointerdown`
 * via a `dragStartSize` snapshot, so there is zero drift or acceleration.
 */
export function ResizablePanel(props: ResizablePanelProps): JSX.Element {
  const [local] = splitProps(props, [
    'side',
    'defaultSize',
    'minSize',
    'maxSize',
    'storageKey',
    'step',
    'as',
    'aria-label',
    'class',
    'children',
  ]);

  const min = (): number => local.minSize ?? 200;
  const max = (): number => local.maxSize ?? 720;
  const step = (): number => local.step ?? 24;
  const vertical = (): boolean => local.side === 'left' || local.side === 'right';
  const sign = (): number => (local.side === 'left' || local.side === 'top' ? -1 : 1);
  const label = (): string => local['aria-label'] ?? 'Resize panel';

  const readInitial = (): number => {
    const fallback = clampSize(local.defaultSize, min(), max());
    if (local.storageKey === undefined || local.storageKey === '') {
      return fallback;
    }
    const stored = loadZodPersistedOrLegacy({
      config: panelSizeConfig(local.storageKey),
      fallback: () => fallback,
      parseLegacy: (raw) => (typeof raw === 'number' && Number.isFinite(raw) ? raw : null),
    });
    return clampSize(stored, min(), max());
  };

  const [currentSize, setCurrentSize] = createSignal<number>(readInitial());
  let dragStartSize = untrack(() => currentSize());

  const persist = (next: number): void => {
    if (local.storageKey !== undefined && local.storageKey !== '') {
      saveZodPersisted(panelSizeConfig(local.storageKey), next);
    }
  };

  const handleDragStart = (): void => {
    dragStartSize = currentSize();
  };

  const handleDragDelta = (deltaPx: number): void => {
    const next = clampSize(dragStartSize + sign() * deltaPx, min(), max());
    setCurrentSize(next);
    persist(next);
  };

  const handleStep = (stepPx: number): void => {
    const next = clampSize(currentSize() + sign() * stepPx, min(), max());
    setCurrentSize(next);
    persist(next);
  };

  const handleReset = (): void => {
    const next = clampSize(local.defaultSize, min(), max());
    setCurrentSize(next);
    persist(next);
  };

  return (
    <Show
      when={!vertical()}
      fallback={
        <Sidebar
          side={local.side === 'left' ? 'right' : 'left'}
          mode="docked"
          open={true}
          resizable
          bordered={false}
          defaultSize={local.defaultSize}
          minSize={min()}
          maxSize={max()}
          storageKey={local.storageKey}
          step={step()}
          as={local.as}
          ariaLabel={local['aria-label']}
          class={local.class}
        >
          {local.children}
        </Sidebar>
      }
    >
      <Dynamic
        component={local.as ?? 'aside'}
        aria-label={local['aria-label']}
        style={{ height: `${currentSize()}px` }}
        class={cn('flex min-h-0 min-w-0 flex-none flex-col overflow-hidden', local.class)}
      >
        {local.side === 'bottom' ? (
          <>
            <div class="min-h-0 min-w-0 flex-1 overflow-hidden">{local.children}</div>
            <ResizableHandle
              orientation="horizontal"
              label={label()}
              value={currentSize()}
              min={min()}
              max={max()}
              step={step()}
              largeStep={step() * 4}
              onDragStart={handleDragStart}
              onDragDelta={handleDragDelta}
              onStep={handleStep}
              onReset={handleReset}
            />
          </>
        ) : (
          <>
            <ResizableHandle
              orientation="horizontal"
              label={label()}
              value={currentSize()}
              min={min()}
              max={max()}
              step={step()}
              largeStep={step() * 4}
              onDragStart={handleDragStart}
              onDragDelta={handleDragDelta}
              onStep={handleStep}
              onReset={handleReset}
            />
            <div class="min-h-0 min-w-0 flex-1 overflow-hidden">{local.children}</div>
          </>
        )}
      </Dynamic>
    </Show>
  );
}
