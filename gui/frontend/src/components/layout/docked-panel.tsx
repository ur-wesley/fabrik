import { createEffect, createSignal, onCleanup, Show, splitProps, type JSX } from 'solid-js';
import { Portal } from 'solid-js/web';
import { cn } from '../../lib/utils';
import { GlassSurface } from '../ui/glass-surface';
import { IconButton } from '../ui/icon-button';
import { PaneHeader } from '../ui/pane-header';
import { createSidebarPresence, registerEscapeHandler, Sidebar } from './sidebar';

export type DockedPanelVariant = 'edge' | 'peek';

export interface DockedPanelProps {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly ariaLabel: string;
  readonly defaultSize: number;
  readonly minSize?: number;
  readonly maxSize?: number;
  readonly storageKey?: string;
  readonly side?: 'left' | 'right';
  readonly variant?: DockedPanelVariant;
  readonly class?: string;
  readonly 'data-testid'?: string;
  readonly children: JSX.Element;
}

/**
 * Floating Cupertino glass overlay (`edge` non-modal slide-over sheet backed by
 * `Sidebar` `mode="overlay"`, or `peek` wide inset workspace overlay with
 * animated fade + scale). Renders via `<Portal>` so tables, Kanban lanes,
 * and the spatial canvas never reflow or get clipped underneath.
 */
export function DockedPanel(props: DockedPanelProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'onClose',
    'ariaLabel',
    'defaultSize',
    'minSize',
    'maxSize',
    'storageKey',
    'side',
    'variant',
    'class',
    'data-testid',
    'children',
  ]);

  const variant = (): DockedPanelVariant => local.variant ?? 'edge';
  const side = (): 'left' | 'right' => local.side ?? 'right';
  const min = (): number => local.minSize ?? 320;
  const max = (): number => local.maxSize ?? 920;

  const [peekEl, setPeekEl] = createSignal<HTMLElement | undefined>(undefined);
  const peekPresence = createSidebarPresence({
    open: () => variant() === 'peek' && local.open,
    element: peekEl,
  });

  createEffect(() => {
    if (variant() !== 'peek' || !local.open) {
      return;
    }
    const cleanup = registerEscapeHandler(() => local.onClose());
    onCleanup(cleanup);
  });

  const peekExpanded = (): boolean => peekPresence.expandedVisual();

  return (
    <Show
      when={variant() === 'peek'}
      fallback={
        <Sidebar
          side={side()}
          mode="overlay"
          open={local.open}
          onOpenChange={(next) => {
            if (!next) {
              local.onClose();
            }
          }}
          aria-label={local.ariaLabel}
          defaultSize={local.defaultSize}
          minSize={min()}
          maxSize={max()}
          storageKey={local.storageKey}
          resizable
          modal={false}
          data-testid={local['data-testid']}
          class={cn(
            'fixed top-12 bottom-8 z-40 rounded-dialog',
            side() === 'left' ? 'left-3 right-auto' : 'right-3 left-auto',
            local.class,
          )}
        >
          {local.children}
        </Sidebar>
      }
    >
      <Show when={peekPresence.mounted()}>
        <Portal>
          <div
            data-testid={
              local['data-testid'] !== undefined
                ? `${local['data-testid']}-backdrop`
                : 'peek-sheet-backdrop'
            }
            onClick={() => local.onClose()}
            class={cn(
              'fixed inset-0 z-40 bg-base/45 backdrop-blur-xs transition-opacity duration-200 ease-out motion-reduce:transition-none',
              peekExpanded() ? 'opacity-100' : 'opacity-0 pointer-events-none',
            )}
          />
          <GlassSurface
            tag="aside"
            radius="dialog"
            ref={(el) => setPeekEl(el)}
            data-testid={local['data-testid']}
            aria-label={local.ariaLabel}
            aria-hidden={!local.open || !peekExpanded() ? true : undefined}
            inert={!local.open || !peekExpanded() ? true : undefined}
            class={cn(
              'fixed inset-x-4 top-12 bottom-8 z-40 mx-auto flex min-h-0 max-w-6xl flex-col overflow-hidden text-fg sm:inset-x-8',
              'transition-[transform,opacity] duration-200 ease-out motion-reduce:transition-none',
              peekExpanded() ? 'scale-100 opacity-100' : 'scale-95 opacity-0 pointer-events-none',
              local.class,
            )}
          >
            {local.children}
          </GlassSurface>
        </Portal>
      </Show>
    </Show>
  );
}

export const FloatingSheet = DockedPanel;

export interface DockedPanelHeaderProps {
  readonly class?: string;
  readonly onClose?: () => void;
  readonly closeLabel?: string;
  readonly children: JSX.Element;
}

export function DockedPanelHeader(props: DockedPanelHeaderProps): JSX.Element {
  const [local] = splitProps(props, ['class', 'onClose', 'closeLabel', 'children']);
  const label = (): string => local.closeLabel ?? 'Close panel';

  return (
    <PaneHeader variant="toolbar" class={cn('items-start bg-panel/35', local.class)}>
      <div class="min-w-0 flex-1">{local.children}</div>
      <Show when={local.onClose}>
        {(close) => (
          <IconButton
            size="sm"
            label={label()}
            shortcut="Esc"
            aria-label={label()}
            onClick={() => close()()}
            class="mt-0.5 flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel/70 hover:text-fg"
          >
            <span class="i-mdi-close size-4" aria-hidden="true" />
          </IconButton>
        )}
      </Show>
    </PaneHeader>
  );
}

export interface DockedPanelTitleProps {
  readonly class?: string;
  readonly children: JSX.Element;
}

export function DockedPanelTitle(props: DockedPanelTitleProps): JSX.Element {
  const [local] = splitProps(props, ['class', 'children']);
  return <h2 class={cn('text-title leading-snug text-fg', local.class)}>{local.children}</h2>;
}

export interface DockedPanelDescriptionProps {
  readonly class?: string;
  readonly children: JSX.Element;
}

export function DockedPanelDescription(props: DockedPanelDescriptionProps): JSX.Element {
  const [local] = splitProps(props, ['class', 'children']);
  return <p class={cn('mt-0.5 text-meta', local.class)}>{local.children}</p>;
}

export interface DockedPanelFooterProps {
  readonly class?: string;
  readonly children: JSX.Element;
}

export function DockedPanelFooter(props: DockedPanelFooterProps): JSX.Element {
  const [local] = splitProps(props, ['class', 'children']);
  return (
    <footer
      class={cn(
        'flex shrink-0 items-center justify-end gap-2 border-t border-line bg-panel/35 px-4 py-2.5',
        local.class,
      )}
    >
      {local.children}
    </footer>
  );
}
