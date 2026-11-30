import { DragDropProvider } from '@dnd-kit/solid';
import { createMemo, createSignal, onCleanup, onMount, Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { isEditable } from '../../lib/shortcuts';
import { isRootCamera } from './lattice-camera';
import {
  LatticeProvider,
  useLattice,
  useLatticeRuntime,
  type LatticeContextValue,
} from './lattice-context';
import {
  createLatticeSensors,
  parseLatticeDragData,
  parseLatticeDroppableData,
  resolveLatticeDropTarget,
  type LatticeDragEndHandler,
  type LatticeDragMoveHandler,
} from './lattice-dnd';
import { LatticeDropOverlay } from './lattice-drop-overlay';
import { LatticeFloatingLayer } from './lattice-floating-layer';
import { LatticeKeepAlivePool } from './lattice-keep-alive';
import { LatticeNodeView } from './lattice-node-view';
import { attachWindowPointerSession } from './lattice-pointer';
import type {
  LatticeDropTarget,
  LatticeDragData,
  LatticeViewDefinition,
  LatticeWorkspaceState,
  LatticeZoomMode,
} from './lattice-types';
import { LatticeZoomBreadcrumbs } from './lattice-zoom-breadcrumbs';

export interface LatticeWorkspaceProps {
  /** Registered panels available to render in docked tabs or floating windows. */
  readonly views: readonly LatticeViewDefinition[];
  /** Optional initial uncontrolled layout (auto-tabbed from `views` if omitted). */
  readonly initialState?: LatticeWorkspaceState;
  /** Controlled layout state owned by the caller. */
  readonly controlledState?: LatticeWorkspaceState;
  /** Wheel-zoom mode: `'focus'` (direct snap-to-level, default) or `'free'`. */
  readonly zoomMode?: LatticeZoomMode;
  readonly onZoomModeChange?: (mode: LatticeZoomMode) => void;
  /** Render built-in top zoom breadcrumb bar (default `true`; set `false` when footer controls handle zoom). */
  readonly showZoomBar?: boolean;
  /** Hide the tab strip when only a single docked panel and no floating windows exist. */
  readonly hideSingleRootHeader?: boolean;
  /** Optional callback invoked with the mounted workspace controller context. */
  readonly onContextReady?: (ctx: LatticeContextValue) => void;
  readonly storageKey?: string;
  readonly persist?: boolean;
  readonly onStateChange?: (state: LatticeWorkspaceState) => void;
  readonly class?: string;
}

function attachModifierTrackers(opts: {
  readonly onAlt: (held: boolean) => void;
  readonly onSpace: (held: boolean) => void;
}): () => void {
  const onKeyDown = (e: KeyboardEvent): void => {
    if (e.key === 'Alt') {
      opts.onAlt(true);
    }
    if (e.code === 'Space' && !isEditable(document.activeElement)) {
      opts.onSpace(true);
    }
  };
  const onKeyUp = (e: KeyboardEvent): void => {
    if (e.key === 'Alt') {
      opts.onAlt(false);
    }
    if (e.code === 'Space') {
      opts.onSpace(false);
    }
  };
  const onBlur = (): void => {
    opts.onAlt(false);
    opts.onSpace(false);
  };
  window.addEventListener('keydown', onKeyDown);
  window.addEventListener('keyup', onKeyUp);
  window.addEventListener('blur', onBlur);
  return () => {
    window.removeEventListener('keydown', onKeyDown);
    window.removeEventListener('keyup', onKeyUp);
    window.removeEventListener('blur', onBlur);
  };
}

function LatticeWorkspaceInner(props: {
  readonly class?: string;
  readonly showZoomBar?: boolean;
}): JSX.Element {
  const [local] = splitProps(props, ['class', 'showZoomBar']);
  const lattice = useLattice();
  const runtime = useLatticeRuntime();
  const sensors = createLatticeSensors();
  const [spaceHeld, setSpaceHeld] = createSignal(false);
  const [panning, setPanning] = createSignal(false);

  let altHeld = false;
  let viewportRef: HTMLDivElement | undefined;
  let panCleanup: (() => void) | undefined;

  const stopPan = (): void => {
    panCleanup?.();
    panCleanup = undefined;
    setPanning(false);
  };

  onMount(() => {
    const cleanupMods = attachModifierTrackers({
      onAlt: (held) => {
        altHeld = held;
      },
      onSpace: (held) => {
        setSpaceHeld(held);
      },
    });

    const onWheel = (event: WheelEvent): void => {
      const isZoomGesture = event.ctrlKey || (event.metaKey && event.altKey);
      if (!isZoomGesture || viewportRef === undefined) {
        return;
      }
      event.preventDefault();
      const box = viewportRef.getBoundingClientRect();
      const width = box.width > 0 ? box.width : 1000;
      const height = box.height > 0 ? box.height : 700;
      const anchorX = (event.clientX - box.left) / width;
      const anchorY = (event.clientY - box.top) / height;
      const targetEl = event.target instanceof Element ? event.target : null;
      const targetNodeId =
        targetEl?.closest('[data-lattice-panel]')?.getAttribute('data-lattice-panel') ?? null;
      lattice.actions.zoomIntoTargetAt({
        targetNodeId,
        deltaY: event.deltaY,
        anchorX,
        anchorY,
      });
    };

    const onPointerDownCapture = (event: PointerEvent): void => {
      const canPan = !isRootCamera(lattice.camera());
      const wantsPan = canPan && (event.button === 1 || (spaceHeld() && event.button === 0));
      if (!wantsPan || viewportRef === undefined) {
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      stopPan();
      setPanning(true);
      let lastX = event.clientX;
      let lastY = event.clientY;
      const targetBox = viewportRef;

      panCleanup = attachWindowPointerSession((moveEvent) => {
        const box = targetBox.getBoundingClientRect();
        if (box.width <= 0 || box.height <= 0) {
          return;
        }
        const dx = (moveEvent.clientX - lastX) / box.width;
        const dy = (moveEvent.clientY - lastY) / box.height;
        lastX = moveEvent.clientX;
        lastY = moveEvent.clientY;
        lattice.actions.panCamera(dx, dy);
      }, stopPan);
    };

    viewportRef?.addEventListener('wheel', onWheel, { passive: false });
    viewportRef?.addEventListener('pointerdown', onPointerDownCapture, { capture: true });
    onCleanup(() => {
      cleanupMods();
      stopPan();
      viewportRef?.removeEventListener('wheel', onWheel);
      viewportRef?.removeEventListener('pointerdown', onPointerDownCapture, { capture: true });
    });
  });

  const stageStyle = createMemo((): JSX.CSSProperties => {
    const cam = lattice.camera();
    if (isRootCamera(cam)) {
      return {
        width: '100%',
        height: '100%',
        transform: 'translate3d(0%, 0%, 0)',
      };
    }
    return {
      width: `${(100 / cam.w).toFixed(4)}%`,
      height: `${(100 / cam.h).toFixed(4)}%`,
      transform: `translate3d(${(-cam.x * 100).toFixed(4)}%, ${(-cam.y * 100).toFixed(4)}%, 0)`,
    };
  });

  const resolveEventTarget = (
    event: LatticeDragMoveHandler | LatticeDragEndHandler,
    drag: LatticeDragData,
  ): LatticeDropTarget => {
    const droppable = parseLatticeDroppableData(event.operation.target?.data);
    const pos = event.operation.position.current;
    const box = runtime.workspaceEl()?.getBoundingClientRect() ?? null;
    return resolveLatticeDropTarget({
      drag,
      droppable,
      pointerX: pos.x,
      pointerY: pos.y,
      workspaceRect: box,
      altKey: altHeld,
    });
  };

  const panCursorClass = (): string | undefined => {
    if (panning()) {
      return 'cursor-grabbing';
    }
    if (spaceHeld() && !isRootCamera(lattice.camera())) {
      return 'cursor-grab';
    }
    return undefined;
  };

  return (
    <DragDropProvider
      sensors={sensors}
      onDragStart={(event) => {
        const drag = parseLatticeDragData(event.operation.source?.data);
        if (drag !== null) {
          runtime.setActiveDrag({ drag, target: null });
        }
      }}
      onDragMove={(event) => {
        const drag = parseLatticeDragData(event.operation.source?.data);
        runtime.setActiveDrag(
          drag !== null ? { drag, target: resolveEventTarget(event, drag) } : null,
        );
      }}
      onDragOver={(event) => {
        const drag = parseLatticeDragData(event.operation.source?.data);
        runtime.setActiveDrag(
          drag !== null ? { drag, target: resolveEventTarget(event, drag) } : null,
        );
      }}
      onDragEnd={(event) => {
        const current = runtime.activeDrag();
        const sourceDrag = parseLatticeDragData(event.operation.source?.data) ?? current?.drag;
        if (!event.canceled && sourceDrag !== null && sourceDrag !== undefined) {
          lattice.actions.applyDrop(sourceDrag, resolveEventTarget(event, sourceDrag));
        }
        runtime.setActiveDrag(null);
      }}
    >
      <div
        data-testid="lattice-workspace"
        class={cn(
          'flex h-full w-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-base',
          local.class,
        )}
      >
        <Show when={local.showZoomBar !== false}>
          <LatticeZoomBreadcrumbs />
        </Show>
        <div
          ref={(el) => {
            runtime.setWorkspaceEl(el);
          }}
          data-lattice-root="true"
          class={cn('relative flex min-h-0 min-w-0 flex-1 overflow-hidden p-1', panCursorClass())}
        >
          <div
            ref={(el) => {
              viewportRef = el;
            }}
            class="relative flex h-full w-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden"
          >
            <div
              data-lattice-camera-stage="true"
              style={stageStyle()}
              class="absolute top-0 left-0 flex min-h-0 min-w-0 flex-col overflow-hidden will-change-transform"
            >
              <LatticeNodeView node={lattice.state().root} floatId={null} parentSplitId={null} />
            </div>
          </div>
          <LatticeFloatingLayer />
          <LatticeDropOverlay />
          <LatticeKeepAlivePool />
        </div>
      </div>
    </DragDropProvider>
  );
}

/**
 * Fractal multi-pane workspace component supporting split nesting, dock/float
 * drag-and-drop, keep-alive Portal views, and direct snap-to-level Ctrl+Scroll zoom.
 */
export function LatticeWorkspace(props: LatticeWorkspaceProps): JSX.Element {
  const [local] = splitProps(props, [
    'views',
    'initialState',
    'controlledState',
    'zoomMode',
    'onZoomModeChange',
    'showZoomBar',
    'hideSingleRootHeader',
    'onContextReady',
    'storageKey',
    'persist',
    'onStateChange',
    'class',
  ]);

  return (
    <LatticeProvider
      views={local.views}
      initialState={local.initialState}
      controlledState={local.controlledState}
      zoomMode={local.zoomMode}
      onZoomModeChange={local.onZoomModeChange}
      hideSingleRootHeader={local.hideSingleRootHeader}
      onContextReady={local.onContextReady}
      storageKey={local.storageKey}
      persist={local.persist}
      onStateChange={local.onStateChange}
    >
      <LatticeWorkspaceInner class={local.class} showZoomBar={local.showZoomBar} />
    </LatticeProvider>
  );
}
