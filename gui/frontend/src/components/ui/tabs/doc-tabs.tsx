import { type JSX, splitProps, type ValidComponent } from 'solid-js';
import { Dynamic } from 'solid-js/web';
import { cn } from '../../../lib/utils';
import { docTabClass } from './doc-tab-classes';

export interface DocTabListProps extends JSX.HTMLAttributes<HTMLDivElement> {
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly ref?: HTMLDivElement | ((el: HTMLDivElement) => void);
}

/** Horizontal document tab strip (project, terminal, lattice tabs). Not for content switching. */
export function DocTabList(props: DocTabListProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children', 'ref']);
  return (
    <div
      {...others}
      ref={local.ref}
      role="tablist"
      class={cn('flex min-w-0 items-center gap-1 overflow-x-auto', local.class)}
    >
      {local.children}
    </div>
  );
}

export interface DocTabProps extends JSX.HTMLAttributes<HTMLElement> {
  /** Selected styling via `docTabClass`. */
  readonly active?: boolean;
  readonly disabled?: boolean;
  /** Polymorphic trigger (`div` default) so drag-and-drop and `ContextMenuTrigger` work. */
  readonly as?: ValidComponent;
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly ref?: HTMLElement | ((el: HTMLElement) => void);
}

/**
 * Document tab item with `role="tab"`. Renders a `div` by default because native
 * `<button draggable>` suppresses HTML5 dragstart in Blink/WebView2; Enter/Space
 * activate it like a button.
 */
export function DocTab(props: DocTabProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'as',
    'active',
    'disabled',
    'class',
    'children',
    'onClick',
    'onKeyDown',
    'tabIndex',
    'ref',
  ]);
  const component = (): ValidComponent => local.as ?? 'div';
  const isButton = (): boolean => component() === 'button';
  return (
    <Dynamic
      component={component()}
      {...others}
      ref={local.ref}
      role="tab"
      aria-selected={local.active === true ? 'true' : 'false'}
      aria-disabled={local.disabled === true ? 'true' : undefined}
      disabled={isButton() && local.disabled === true ? true : undefined}
      tabIndex={local.disabled === true ? -1 : (local.tabIndex ?? 0)}
      data-active={local.active === true ? 'true' : undefined}
      class={docTabClass(local.active === true, local.class)}
      onClick={(event: MouseEvent & { currentTarget: HTMLElement; target: Element }) => {
        if (local.disabled === true) {
          event.preventDefault();
          return;
        }
        if (typeof local.onClick === 'function') {
          local.onClick(event);
        }
      }}
      onKeyDown={(event: KeyboardEvent & { currentTarget: HTMLElement; target: Element }) => {
        if (typeof local.onKeyDown === 'function') {
          local.onKeyDown(event);
        }
        if (event.defaultPrevented || local.disabled === true) {
          return;
        }
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          event.currentTarget.click();
        }
      }}
    >
      {local.children}
    </Dynamic>
  );
}

export interface DocTabTriggerProps extends JSX.ButtonHTMLAttributes<HTMLButtonElement> {
  /**
   * Standalone tab styling via `docTabClass`. Omit inside compound tab containers
   * (e.g. `canvas-side-panel-tabs.tsx`) where the outer strip already carries it
   * and this button is the inner `flex min-w-0 flex-1 … text-left` label.
   */
  readonly active?: boolean;
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly ref?: HTMLButtonElement | ((el: HTMLButtonElement) => void);
}

/** Label button inside a document tab: standalone (`active`) or compound inner label. */
export function DocTabTrigger(props: DocTabTriggerProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'active',
    'class',
    'children',
    'disabled',
    'type',
    'ref',
  ]);
  const baseClass = (): string =>
    local.active === undefined
      ? 'flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 text-left transition-fast outline-hidden focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50'
      : docTabClass(local.active);
  return (
    <button
      {...others}
      ref={local.ref}
      type={local.type ?? 'button'}
      disabled={local.disabled}
      class={cn(baseClass(), local.class)}
    >
      {local.children}
    </button>
  );
}
