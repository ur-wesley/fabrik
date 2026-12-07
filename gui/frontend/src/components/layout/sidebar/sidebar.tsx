import {
  createEffect,
  createSignal,
  onCleanup,
  Show,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { Dynamic, Portal } from 'solid-js/web';
import { z } from 'zod';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../../../lib/decision-machine';
import { cn } from '../../../lib/utils';
import { GlassSurface } from '../../ui/glass-surface';
import { ResizableHandle } from '../resizable-handle';
import { registerEscapeHandler } from './overlay-escape';
import type { SidebarSide } from './sidebar-toggle';
import { createSidebarPresence, type SidebarPresencePhase } from './use-sidebar-presence';

export type SidebarMode = 'docked' | 'split-pane' | 'overlay';

export interface SidebarRenderContext {
  readonly mounted: boolean;
  readonly phase: SidebarPresencePhase;
}

export interface SidebarProps {
  readonly side: SidebarSide;
  readonly mode?: SidebarMode;
  readonly open: boolean;
  readonly onOpenChange?: (open: boolean) => void;
  readonly defaultSize?: number;
  readonly minSize?: number;
  readonly maxSize?: number;
  readonly widthPx?: number;
  readonly onWidthChange?: (widthPx: number) => void;
  readonly storageKey?: string;
  readonly step?: number;
  readonly resizable?: boolean;
  readonly bordered?: boolean;
  readonly rail?: JSX.Element;
  readonly railWidth?: number;
  readonly modal?: boolean;
  readonly closeOnEscape?: boolean;
  readonly portal?: boolean;
  readonly keepMounted?: boolean;
  readonly animate?: boolean;
  readonly as?: 'aside' | 'div' | 'section';
  readonly id?: string;
  readonly ariaLabel?: string;
  readonly tabScope?: string;
  readonly class?: string;
  readonly bodyClass?: string;
  readonly backdropClass?: string;
  readonly 'data-testid'?: string;
  readonly onDragOver?: (event: DragEvent) => void;
  readonly onDrop?: (event: DragEvent) => void;
  readonly children: JSX.Element | ((ctx: SidebarRenderContext) => JSX.Element);
}

const SizeSchema = z.number().finite();

function sizePersistenceConfig(key: string): PersistenceConfig<'ready', number> {
  return {
    storageKey: key,
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: SizeSchema,
  };
}

function clampSize(value: number, min: number, max: number): number {
  if (!Number.isFinite(value)) {
    return min;
  }
  return Math.min(max, Math.max(min, Math.round(value)));
}

function resolveChildren(
  children: SidebarProps['children'],
  ctx: SidebarRenderContext,
): JSX.Element {
  return typeof children === 'function' ? children(ctx) : children;
}

function slideClass(expanded: boolean, side: SidebarSide, distance: 'sm' | 'full'): string {
  if (expanded) {
    return 'translate-x-0 opacity-100';
  }
  if (distance === 'full') {
    return side === 'left'
      ? '-translate-x-full opacity-0 pointer-events-none'
      : 'translate-x-full opacity-0 pointer-events-none';
  }
  return side === 'left'
    ? '-translate-x-2 opacity-0 pointer-events-none'
    : 'translate-x-2 opacity-0 pointer-events-none';
}

function dockedEdgeBorderClass(hideBorder: boolean, side: SidebarSide): string {
  if (hideBorder) {
    return 'border-0';
  }
  return side === 'left' ? 'border-r border-line-subtle' : 'border-l border-line-subtle';
}

/**
 * Unified animated collapsible sidebar supporting `docked` (width-animated push rail/panel),
 * `split-pane` (child of `ResizableSplitPane` with smooth rail cross-fade), and `overlay`
 * (floating slide-over drawer/sheet with optional backdrop and Escape stack).
 */
export function Sidebar(props: SidebarProps): JSX.Element {
  const [local] = splitProps(props, [
    'side',
    'mode',
    'open',
    'onOpenChange',
    'defaultSize',
    'minSize',
    'maxSize',
    'widthPx',
    'onWidthChange',
    'storageKey',
    'step',
    'resizable',
    'bordered',
    'rail',
    'railWidth',
    'modal',
    'closeOnEscape',
    'portal',
    'keepMounted',
    'animate',
    'as',
    'id',
    'ariaLabel',
    'tabScope',
    'class',
    'bodyClass',
    'backdropClass',
    'data-testid',
    'onDragOver',
    'onDrop',
    'children',
  ]);

  const mode = (): SidebarMode => local.mode ?? 'docked';
  const min = (): number => local.minSize ?? 200;
  const max = (): number => local.maxSize ?? 720;
  const defaultWidth = (): number => local.defaultSize ?? 280;
  const step = (): number => local.step ?? 24;
  const railWidth = (): number => {
    if (local.railWidth !== undefined) {
      return Math.max(0, local.railWidth);
    }
    return local.rail !== undefined ? 40 : 0;
  };
  const hasRail = (): boolean => local.rail !== undefined && railWidth() > 0;
  const resizable = (): boolean => local.resizable === true;
  const bordered = (): boolean => local.bordered !== false;

  const readInitialWidth = (): number => {
    const fallback = clampSize(defaultWidth(), min(), max());
    if (local.storageKey === undefined || local.storageKey === '') {
      return fallback;
    }
    const stored = loadZodPersistedOrLegacy({
      config: sizePersistenceConfig(local.storageKey),
      fallback: () => fallback,
      parseLegacy: (raw) => (typeof raw === 'number' && Number.isFinite(raw) ? raw : null),
    });
    return clampSize(stored, min(), max());
  };

  const [internalWidth, setInternalWidth] = createSignal<number>(readInitialWidth());
  const [dragging, setDragging] = createSignal(false);
  const [panelEl, setPanelEl] = createSignal<HTMLElement | undefined>(undefined);

  const activeWidth = (): number =>
    local.widthPx !== undefined ? clampSize(local.widthPx, min(), max()) : internalWidth();

  let dragStartWidth = untrack(activeWidth);

  const updateWidth = (nextRaw: number): void => {
    const next = clampSize(nextRaw, min(), max());
    setInternalWidth(next);
    if (local.storageKey !== undefined && local.storageKey !== '') {
      saveZodPersisted(sizePersistenceConfig(local.storageKey), next);
    }
    local.onWidthChange?.(next);
  };

  // Drag direction: left-docked panels grow rightward (+deltaPx); right-docked panels grow leftward (-deltaPx).
  const resizeSign = (): number => (local.side === 'left' ? 1 : -1);

  const presence = createSidebarPresence({
    open: () => local.open,
    element: panelEl,
    animate: () => local.animate ?? true,
  });

  createEffect(() => {
    if (mode() !== 'overlay' || !local.open || local.closeOnEscape === false) {
      return;
    }
    const cleanup = registerEscapeHandler(() => local.onOpenChange?.(false));
    onCleanup(cleanup);
  });

  const shouldRenderBody = (): boolean => local.keepMounted === true || presence.mounted();
  const isExpanded = (): boolean => presence.expandedVisual();
  const isBodyInert = (): boolean => !local.open || !isExpanded();
  // Expose `mounted` and `phase` via getters so calling `local.children(renderCtx)` does
  // not track those signals at the outer JSX insertion point and remount the entire subtree
  // on every phase transition (`closed -> entering -> open -> closing -> closed`).
  const renderCtx: SidebarRenderContext = {
    get mounted() {
      return presence.mounted();
    },
    get phase() {
      return presence.phase();
    },
  };

  const renderHandle = (): JSX.Element => (
    <ResizableHandle
      orientation="vertical"
      label={`Resize ${local.ariaLabel ?? 'sidebar'}`}
      value={activeWidth()}
      min={min()}
      max={max()}
      step={step()}
      largeStep={step() * 4}
      onDragStart={() => {
        setDragging(true);
        dragStartWidth = activeWidth();
      }}
      onDragDelta={(deltaPx) => {
        updateWidth(dragStartWidth + resizeSign() * deltaPx);
      }}
      onDragEnd={() => {
        setDragging(false);
      }}
      onStep={(stepPx) => {
        updateWidth(activeWidth() + resizeSign() * stepPx);
      }}
      onReset={() => {
        updateWidth(defaultWidth());
      }}
    />
  );

  const renderDockedBody = (): JSX.Element => {
    const handleBefore = (): boolean => resizable() && local.side === 'right';
    const handleAfter = (): boolean => resizable() && local.side === 'left';

    return (
      <div
        data-tab-scope={local.tabScope}
        tabIndex={local.tabScope !== undefined ? -1 : undefined}
        aria-hidden={isBodyInert() ? true : undefined}
        inert={isBodyInert() ? true : undefined}
        style={{ width: `${activeWidth()}px` }}
        class={cn(
          'flex h-full min-h-0 min-w-0 shrink-0 flex-row overflow-hidden outline-none',
          dragging()
            ? ''
            : 'transition-[opacity,transform] duration-200 ease-out motion-reduce:transition-none',
          slideClass(isExpanded(), local.side, 'sm'),
          local.bodyClass,
        )}
      >
        <Show when={handleBefore()}>{renderHandle()}</Show>
        <div class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
          {resolveChildren(local.children, renderCtx)}
        </div>
        <Show when={handleAfter()}>{renderHandle()}</Show>
      </div>
    );
  };

  const renderSplitPane = (): JSX.Element => (
    <Dynamic
      component={local.as ?? 'div'}
      id={local.id}
      aria-label={local.ariaLabel}
      data-testid={local['data-testid']}
      data-sidebar-mode="split-pane"
      data-sidebar-phase={presence.phase()}
      onDragOver={(event: DragEvent) => local.onDragOver?.(event)}
      onDrop={(event: DragEvent) => local.onDrop?.(event)}
      class={cn(
        'relative flex h-full min-h-0 w-full flex-col overflow-hidden bg-sunken',
        local.class,
      )}
    >
      <Show when={hasRail() && (!isExpanded() || presence.animating())}>
        <div
          aria-hidden={isExpanded() ? true : undefined}
          inert={isExpanded() ? true : undefined}
          class={cn(
            'flex h-full min-h-0 w-full flex-col overflow-hidden',
            presence.animating() ? 'absolute inset-0 z-10' : '',
            'transition-opacity duration-200 ease-out motion-reduce:transition-none',
            isExpanded() ? 'opacity-0 pointer-events-none' : 'opacity-100',
          )}
        >
          {local.rail}
        </div>
      </Show>
      <Show when={shouldRenderBody()}>
        <div
          ref={(el: HTMLDivElement) => setPanelEl(el)}
          data-tab-scope={local.tabScope}
          tabIndex={local.tabScope !== undefined ? -1 : undefined}
          aria-hidden={isBodyInert() ? true : undefined}
          inert={isBodyInert() ? true : undefined}
          class={cn(
            'flex h-full min-h-0 w-full flex-col overflow-hidden bg-sunken outline-none',
            'transition-opacity duration-200 ease-out motion-reduce:transition-none',
            isExpanded() ? 'opacity-100' : 'opacity-0 pointer-events-none',
            local.bodyClass,
          )}
        >
          {resolveChildren(local.children, renderCtx)}
        </div>
      </Show>
    </Dynamic>
  );

  const renderDocked = (): JSX.Element => {
    const collapsedPx = (): number => railWidth();
    const targetWidthPx = (): number => (isExpanded() ? activeWidth() : collapsedPx());
    const hideEdgeBorder = (): boolean =>
      !bordered() || (!isExpanded() && collapsedPx() === 0 && !presence.mounted());

    return (
      <Dynamic
        component={local.as ?? 'aside'}
        ref={(el: HTMLElement) => setPanelEl(el)}
        id={local.id}
        aria-label={local.ariaLabel}
        data-testid={local['data-testid']}
        data-sidebar-mode="docked"
        data-sidebar-phase={presence.phase()}
        onDragOver={(event: DragEvent) => local.onDragOver?.(event)}
        onDrop={(event: DragEvent) => local.onDrop?.(event)}
        style={{ width: `${targetWidthPx()}px` }}
        class={cn(
          'relative flex h-full min-h-0 flex-none overflow-hidden bg-sunken',
          dockedEdgeBorderClass(hideEdgeBorder(), local.side),
          dragging()
            ? ''
            : 'transition-[width] duration-200 ease-out motion-reduce:transition-none',
          local.class,
        )}
      >
        <Show when={hasRail() && (!isExpanded() || presence.animating())}>
          <div
            aria-hidden={isExpanded() ? true : undefined}
            inert={isExpanded() ? true : undefined}
            style={{ width: `${railWidth()}px` }}
            class={cn(
              'flex h-full min-h-0 flex-none flex-col overflow-hidden',
              presence.animating()
                ? cn('absolute inset-y-0 z-10', local.side === 'left' ? 'left-0' : 'right-0')
                : '',
              'transition-opacity duration-200 ease-out motion-reduce:transition-none',
              isExpanded() ? 'opacity-0 pointer-events-none' : 'opacity-100',
            )}
          >
            {local.rail}
          </div>
        </Show>
        <Show when={shouldRenderBody()}>
          <div
            class={cn(
              'flex h-full min-h-0 min-w-0 flex-1 overflow-hidden',
              local.side === 'right' ? 'justify-end' : 'justify-start',
            )}
          >
            {renderDockedBody()}
          </div>
        </Show>
      </Dynamic>
    );
  };

  const renderOverlaySurface = (): JSX.Element => {
    const overlayBody = (
      <>
        <Show when={local.modal === true}>
          <div
            data-testid={
              local['data-testid'] !== undefined
                ? `${local['data-testid']}-backdrop`
                : 'sidebar-overlay-backdrop'
            }
            onClick={() => local.onOpenChange?.(false)}
            class={cn(
              'fixed inset-0 z-40 bg-base/45 backdrop-blur-xs transition-opacity duration-200 ease-out motion-reduce:transition-none',
              isExpanded() ? 'opacity-100' : 'opacity-0 pointer-events-none',
              local.backdropClass,
            )}
          />
        </Show>
        <GlassSurface
          tag={local.as ?? 'aside'}
          radius="none"
          ref={(el: HTMLElement) => setPanelEl(el)}
          id={local.id}
          aria-label={local.ariaLabel}
          data-testid={local['data-testid']}
          data-sidebar-mode="overlay"
          data-sidebar-phase={presence.phase()}
          data-tab-scope={local.tabScope}
          tabIndex={local.tabScope !== undefined ? -1 : undefined}
          aria-hidden={isBodyInert() ? true : undefined}
          inert={isBodyInert() ? true : undefined}
          onDragOver={(event: DragEvent) => local.onDragOver?.(event)}
          onDrop={(event: DragEvent) => local.onDrop?.(event)}
          style={{ width: `min(${activeWidth()}px, calc(100vw - 24px))` }}
          class={cn(
            'fixed z-50 flex min-h-0 flex-row overflow-hidden text-fg outline-none',
            local.side === 'left' ? 'left-0 top-0 bottom-0' : 'right-0 top-0 bottom-0',
            dragging()
              ? ''
              : 'transition-[transform,opacity] duration-200 ease-out motion-reduce:transition-none',
            slideClass(isExpanded(), local.side, 'full'),
            local.class,
          )}
        >
          <Show when={resizable() && local.side === 'right'}>{renderHandle()}</Show>
          <div class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
            {resolveChildren(local.children, renderCtx)}
          </div>
          <Show when={resizable() && local.side === 'left'}>{renderHandle()}</Show>
        </GlassSurface>
      </>
    );

    return (
      <Show when={presence.mounted()}>
        <Show when={local.portal !== false} fallback={overlayBody}>
          <Portal>{overlayBody}</Portal>
        </Show>
      </Show>
    );
  };

  const renderMode = (): JSX.Element => {
    if (mode() === 'split-pane') {
      return renderSplitPane();
    }
    if (mode() === 'overlay') {
      return (
        <>
          <Show when={hasRail() && !local.open}>{local.rail}</Show>
          {renderOverlaySurface()}
        </>
      );
    }
    return renderDocked();
  };

  return <>{renderMode()}</>;
}
