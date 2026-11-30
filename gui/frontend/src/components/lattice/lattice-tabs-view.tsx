import { Button } from '../ui/button';
import { IconButton } from '../ui/icon-button';
import { useDraggable, useDroppable } from '@dnd-kit/solid';
import {
  createEffect,
  createMemo,
  createSignal,
  For,
  onCleanup,
  onMount,
  Show,
  splitProps,
  type JSX,
} from 'solid-js';
import { cn } from '../../lib/utils';
import { ActionTipButton, FastTip } from '../ui/action-tooltip';
import { useLattice, useLatticeRuntime } from './lattice-context';
import { SortableTabItem } from './lattice-tab-item';
import { LatticePanelOverflowButton } from './lattice-tabs-menus';
import type {
  LatticeDragData,
  LatticeDroppableData,
  LatticeDropZone,
  LatticeTabsNode,
} from './lattice-types';

export interface LatticeTabsViewProps {
  readonly node: LatticeTabsNode;
  readonly floatId: string | null;
  readonly parentSplitId: string | null;
}

const ICONIZE_WIDTH_PX = 156;
const ICONIZE_HEIGHT_PX = 96;
const ULTRA_COMPACT_WIDTH_PX = 116;
const ULTRA_COMPACT_HEIGHT_PX = 80;

const ZONE_HIT_CLASSES: Readonly<Record<LatticeDropZone, string>> = {
  top: 'inset-x-3 top-2 h-[26%]',
  bottom: 'inset-x-3 bottom-2 h-[26%]',
  left: 'inset-y-3 left-2 w-[26%]',
  right: 'inset-y-3 right-2 w-[26%]',
  center: 'inset-[28%]',
};

const ZONE_PREVIEW_CLASSES: Readonly<Record<LatticeDropZone, string>> = {
  top: 'inset-x-1 top-1 h-1/2',
  bottom: 'inset-x-1 bottom-1 h-1/2',
  left: 'inset-y-1 left-1 w-1/2',
  right: 'inset-y-1 right-1 w-1/2',
  center: 'inset-1',
};

const ALL_ZONES: readonly LatticeDropZone[] = ['top', 'bottom', 'left', 'right', 'center'];

function PanelZoneDroppable(props: {
  readonly nodeId: string;
  readonly zone: LatticeDropZone;
}): JSX.Element {
  const [local] = splitProps(props, ['nodeId', 'zone']);
  const droppable = useDroppable({
    get id() {
      return `lattice-zone:${local.nodeId}:${local.zone}`;
    },
    get data(): LatticeDroppableData {
      return { kind: 'panel-zone', nodeId: local.nodeId, zone: local.zone };
    },
  });

  return (
    <>
      <div
        ref={droppable.ref}
        data-lattice-drop-zone={`${local.nodeId}:${local.zone}`}
        class={cn(
          'pointer-events-auto absolute z-20 rounded-control transition-base motion-reduce:transition-none',
          ZONE_HIT_CLASSES[local.zone],
          droppable.isDropTarget() ? 'bg-accent/10' : 'bg-transparent',
        )}
      />
      <Show when={droppable.isDropTarget()}>
        <div
          aria-hidden="true"
          class={cn(
            'lattice-pop pointer-events-none absolute z-10 rounded-card border-2 border-accent bg-accent/15 transition-base motion-reduce:transition-none',
            ZONE_PREVIEW_CLASSES[local.zone],
          )}
        />
      </Show>
    </>
  );
}

export function LatticeTabsView(props: LatticeTabsViewProps): JSX.Element {
  const [local] = splitProps(props, ['node', 'floatId', 'parentSplitId']);
  const lattice = useLattice();
  const runtime = useLatticeRuntime();

  const [panelSize, setPanelSize] = createSignal<{ readonly w: number; readonly h: number }>({
    w: 400,
    h: 300,
  });
  const [slotEl, setSlotEl] = createSignal<HTMLDivElement | undefined>(undefined);
  let rootRef: HTMLElement | undefined;

  const isIconized = createMemo(() => {
    if (local.floatId !== null) {
      return false;
    }
    const size = panelSize();
    return size.w < ICONIZE_WIDTH_PX || size.h < ICONIZE_HEIGHT_PX;
  });

  const isUltraCompact = createMemo(() => {
    const size = panelSize();
    return size.w < ULTRA_COMPACT_WIDTH_PX || size.h < ULTRA_COMPACT_HEIGHT_PX;
  });

  const isFocused = (): boolean => lattice.state().focusedNodeId === local.node.id;
  const isZoomed = (): boolean => lattice.activeZoomNodeId() === local.node.id;
  const isDragging = (): boolean => runtime.activeDrag() !== null;
  const hideHeader = (): boolean =>
    runtime.hideSingleRootHeader() && local.floatId === null && local.parentSplitId === null;
  const activeView = () =>
    local.node.activeTab !== null ? runtime.getView(local.node.activeTab) : undefined;

  const groupDrag = useDraggable({
    get id() {
      return `lattice-group:${local.node.id}`;
    },
    get data(): LatticeDragData {
      return {
        kind: 'group',
        nodeId: local.node.id,
        fromFloatId: local.floatId,
        label: activeView()?.title ?? 'Panel Group',
      };
    },
  });

  const tabbarDrop = useDroppable({
    get id() {
      return `lattice-tabbar:${local.node.id}`;
    },
    get data(): LatticeDroppableData {
      return { kind: 'tabbar', tabsId: local.node.id };
    },
  });

  onMount(() => {
    if (rootRef !== undefined && typeof ResizeObserver === 'function') {
      const observer = new ResizeObserver((entries) => {
        const rect = entries[0]?.contentRect;
        if (rect !== undefined) {
          setPanelSize({ w: rect.width, h: rect.height });
        }
      });
      observer.observe(rootRef);
      onCleanup(() => observer.disconnect());
    }
  });

  const nodeId = createMemo(() => local.node.id);

  createEffect(() => {
    const el = slotEl();
    const id = nodeId();
    if (isIconized() || el === undefined) {
      runtime.registerSlotHost(id, undefined);
      return;
    }
    const token = Symbol('lattice-slot');
    runtime.registerSlotHost(id, el, token);
    onCleanup(() => {
      queueMicrotask(() => {
        runtime.unregisterSlotHost(id, el, token);
      });
    });
  });

  const handleHeaderDoubleClick = (): void => {
    if (local.floatId !== null) {
      return;
    }
    if (isZoomed()) {
      lattice.actions.zoomOut();
      return;
    }
    lattice.actions.zoomInto(local.node.id);
  };

  return (
    <section
      ref={(el) => {
        rootRef = el;
      }}
      data-lattice-panel={local.node.id}
      data-focused={isFocused() ? 'true' : 'false'}
      data-iconized={isIconized() ? 'true' : 'false'}
      onPointerDown={() => lattice.actions.focusNode(local.node.id)}
      class={cn(
        'relative flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-card text-fg transition-shadow duration-200 ease-out motion-reduce:transition-none',
        isFocused() ? 'ring-1 ring-inset ring-accent/40' : 'border border-card-line/60',
      )}
    >
      <Show
        when={!isIconized()}
        fallback={
          <div class="flex flex-1 flex-col items-center justify-center bg-panel/45 p-1 text-center">
            <FastTip label={`Zoom into ${activeView()?.title ?? 'panel'}`}>
              <Button
                variant="ghost"
                size="sm"
                type="button"
                aria-label={`Zoom into ${activeView()?.title ?? 'panel'}`}
                onPointerDown={(e) => e.stopPropagation()}
                onClick={() => lattice.actions.zoomInto(local.node.id)}
                class={cn(
                  'lattice-pop flex cursor-pointer flex-col items-center justify-center rounded-card border border-line bg-card text-fg transition-base hover:scale-[1.04] hover:border-accent/60 hover:bg-panel active:scale-95 motion-reduce:transition-none',
                  isUltraCompact() ? 'size-9 p-1' : 'gap-1 px-2.5 py-2',
                )}
              >
                <span
                  class={cn(
                    activeView()?.icon ?? 'i-mdi-dock-window',
                    'size-5',
                    isUltraCompact() ? 'text-fg' : 'text-accent-text',
                  )}
                  aria-hidden="true"
                />
                <Show when={!isUltraCompact()}>
                  <span class="max-w-24 truncate text-meta font-medium">
                    {activeView()?.title ?? 'Panel'}
                  </span>
                  <span class="text-meta">Zoom</span>
                </Show>
              </Button>
            </FastTip>
          </div>
        }
      >
        <Show when={!hideHeader()}>
          <header
            ref={tabbarDrop.ref}
            data-lattice-tabbar={local.node.id}
            onDblClick={handleHeaderDoubleClick}
            class={cn(
              'flex h-8 shrink-0 items-center gap-1 border-b border-line bg-panel/45 px-1.5 transition-colors duration-150 ease-out motion-reduce:transition-none',
              tabbarDrop.isDropTarget() ? 'bg-accent/15' : undefined,
            )}
          >
            <Show when={local.floatId === null}>
              <FastTip label="Drag panel group">
                <IconButton
                  size="sm"
                  icon="i-mdi-drag-vertical"
                  label="Drag panel group"
                  ref={groupDrag.ref}
                  type="button"
                  class="flex size-6 shrink-0 cursor-grab items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg active:cursor-grabbing"
                />
              </FastTip>
            </Show>

            <div
              role="tablist"
              class="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto no-scrollbar"
            >
              <For each={local.node.tabs}>
                {(viewId, index) => (
                  <SortableTabItem
                    node={local.node}
                    viewId={viewId}
                    index={index()}
                    active={local.node.activeTab === viewId}
                    floatId={local.floatId}
                    parentSplitId={local.parentSplitId}
                  />
                )}
              </For>
            </div>

            <div
              class="flex shrink-0 items-center gap-0.5"
              onPointerDown={(e) => e.stopPropagation()}
            >
              <Show when={local.floatId === null}>
                <ActionTipButton
                  label={isZoomed() ? 'Exit panel zoom' : 'Zoom panel (double-click header)'}
                  kbd={isZoomed() ? 'Esc' : undefined}
                  ariaLabel={isZoomed() ? 'Exit panel zoom' : 'Zoom panel'}
                  onClick={() =>
                    isZoomed() ? lattice.actions.zoomOut() : lattice.actions.zoomInto(local.node.id)
                  }
                  class={cn(
                    'flex size-6 cursor-pointer items-center justify-center rounded-control transition-fast active:scale-90 motion-reduce:transition-none',
                    isZoomed()
                      ? 'bg-accent text-on-accent'
                      : 'text-muted hover:bg-panel hover:text-fg',
                  )}
                >
                  <span
                    class={cn(
                      isZoomed() ? 'i-mdi-arrow-collapse' : 'i-mdi-arrow-expand',
                      'size-3.5',
                    )}
                    aria-hidden="true"
                  />
                </ActionTipButton>
              </Show>
              <LatticePanelOverflowButton
                node={local.node}
                activeViewId={local.node.activeTab}
                floatId={local.floatId}
                parentSplitId={local.parentSplitId}
              />
            </div>
          </header>
        </Show>

        <div class="relative flex h-full w-full min-h-0 flex-1 flex-col overflow-hidden">
          <div
            ref={(el) => setSlotEl(el)}
            data-lattice-slot={local.node.id}
            class="flex h-full w-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden"
          />
          <Show when={local.node.tabs.length === 0}>
            <div class="flex flex-1 flex-col items-center justify-center gap-1 p-4 text-center text-meta">
              <span class="i-mdi-view-grid-plus-outline size-5" aria-hidden="true" />
              <span>Empty workspace slot — add or drop a panel here</span>
            </div>
          </Show>

          <Show when={isDragging()}>
            <div class="pointer-events-none absolute inset-0 z-20">
              <For each={ALL_ZONES}>
                {(zone) => <PanelZoneDroppable nodeId={local.node.id} zone={zone} />}
              </For>
            </div>
          </Show>
        </div>
      </Show>
    </section>
  );
}
