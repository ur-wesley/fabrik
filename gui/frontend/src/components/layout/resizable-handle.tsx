import { createSignal, onCleanup, splitProps, type JSX } from 'solid-js';
import { FastTip } from '../ui/action-tooltip';
import { GlassSurface } from '../ui/glass-surface';
import { cn } from '../../lib/utils';

export interface ResizableHandleProps {
  readonly orientation?: 'vertical' | 'horizontal';
  readonly label: string;
  readonly value?: number;
  readonly min?: number;
  readonly max?: number;
  readonly step?: number;
  readonly largeStep?: number;
  readonly onDragStart?: (event: PointerEvent) => void;
  readonly onDragDelta: (deltaPx: number, event: PointerEvent) => void;
  readonly onDragEnd?: () => void;
  readonly onStep?: (deltaPx: number) => void;
  readonly onReset?: () => void;
  readonly class?: string;
}

/**
 * Base drag + keyboard handle for all resizable panes and drawers.
 * Pointer deltas are always measured from `pointerdown` (never compounded),
 * listeners and body locks are cleaned up on release and unmount.
 */
export function ResizableHandle(props: ResizableHandleProps): JSX.Element {
  const [local] = splitProps(props, [
    'orientation',
    'label',
    'value',
    'min',
    'max',
    'step',
    'largeStep',
    'onDragStart',
    'onDragDelta',
    'onDragEnd',
    'onStep',
    'onReset',
    'class',
  ]);

  const vertical = (): boolean => (local.orientation ?? 'vertical') === 'vertical';
  const [dragging, setDragging] = createSignal(false);

  let startPos = 0;
  let prevUserSelect = '';
  let prevCursor = '';
  let listening = false;

  const handleMove = (moveEvent: PointerEvent): void => {
    const current = vertical() ? moveEvent.clientX : moveEvent.clientY;
    const deltaPx = current - startPos;
    local.onDragDelta(deltaPx, moveEvent);
  };

  const stopDrag = (): void => {
    if (!listening && !dragging()) {
      return;
    }
    listening = false;
    window.removeEventListener('pointermove', handleMove);
    window.removeEventListener('pointerup', handleUp);
    window.removeEventListener('pointercancel', handleCancel);
    window.removeEventListener('blur', handleBlur);
    document.body.style.userSelect = prevUserSelect;
    document.body.style.cursor = prevCursor;
    if (dragging()) {
      setDragging(false);
      local.onDragEnd?.();
    }
  };

  function handleUp(): void {
    stopDrag();
  }

  function handleCancel(): void {
    stopDrag();
  }

  function handleBlur(): void {
    stopDrag();
  }

  const handlePointerDown = (event: PointerEvent): void => {
    if (event.button !== 0) {
      return;
    }
    if (!event.isPrimary) {
      return;
    }
    event.preventDefault();
    try {
      if (event.currentTarget instanceof HTMLElement) {
        event.currentTarget.setPointerCapture(event.pointerId);
      }
    } catch {
      // Pointer capture is best-effort; window listeners still track the drag.
    }
    startPos = vertical() ? event.clientX : event.clientY;
    prevUserSelect = document.body.style.userSelect;
    prevCursor = document.body.style.cursor;
    document.body.style.userSelect = 'none';
    document.body.style.cursor = vertical() ? 'col-resize' : 'row-resize';
    setDragging(true);
    listening = true;
    window.addEventListener('pointermove', handleMove);
    window.addEventListener('pointerup', handleUp);
    window.addEventListener('pointercancel', handleCancel);
    window.addEventListener('blur', handleBlur);
    local.onDragStart?.(event);
  };

  const handleReset = (): void => {
    local.onReset?.();
  };

  const handleKeyDown = (event: KeyboardEvent): void => {
    if (event.key === 'Home') {
      event.preventDefault();
      local.onReset?.();
      return;
    }
    const small = local.step ?? 24;
    const large = local.largeStep ?? 96;
    const amount = event.shiftKey ? large : small;
    if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
      event.preventDefault();
      local.onStep?.(-amount);
    } else if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
      event.preventDefault();
      local.onStep?.(amount);
    }
  };

  onCleanup(() => {
    stopDrag();
  });

  return (
    <FastTip
      label={local.label}
      triggerClass={vertical() ? 'h-full flex-none' : 'w-full flex-none'}
    >
      <div
        role="separator"
        tabindex={0}
        aria-orientation={vertical() ? 'vertical' : 'horizontal'}
        aria-label={local.label}
        aria-valuenow={local.value}
        aria-valuemin={local.min}
        aria-valuemax={local.max}
        data-dragging={dragging() ? 'true' : 'false'}
        onPointerDown={handlePointerDown}
        onDblClick={handleReset}
        onKeyDown={handleKeyDown}
        class={cn(
          'group relative flex flex-none select-none touch-none items-center justify-center outline-none transition-colors',
          vertical() ? 'h-full w-1.5 cursor-col-resize' : 'h-1.5 w-full cursor-row-resize',
          dragging()
            ? 'bg-accent/20'
            : 'bg-transparent hover:bg-accent/20 focus-visible:bg-accent/20',
          local.class,
        )}
      >
        <span
          aria-hidden="true"
          class={cn(
            'pointer-events-none transition-colors',
            vertical() ? 'h-full w-px' : 'h-px w-full',
            dragging()
              ? 'bg-accent'
              : 'bg-line-subtle/70 group-hover:bg-accent/70 group-focus-visible:bg-accent',
          )}
        />
        <GlassSurface
          tag="span"
          radius="pill"
          aria-hidden="true"
          class={cn(
            'pointer-events-none absolute flex items-center justify-center opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100',
            dragging() ? 'opacity-100' : '',
            vertical() ? 'px-0 py-1' : 'px-1 py-0',
          )}
        >
          <span
            aria-hidden="true"
            class={cn(
              'size-3 text-muted',
              vertical() ? 'i-mdi-drag-vertical' : 'i-mdi-drag-horizontal',
            )}
          />
        </GlassSurface>
      </div>
    </FastTip>
  );
}
