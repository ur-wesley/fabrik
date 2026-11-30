import { Collapsible as CollapsiblePrimitive } from '@kobalte/core/collapsible';
import { type JSX, Show, createSignal, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface CollapsibleRootProps {
  readonly open?: boolean;
  readonly defaultOpen?: boolean;
  readonly disabled?: boolean;
  readonly onOpenChange?: (open: boolean) => void;
  readonly class?: string;
  readonly children?: JSX.Element;
}

/** Expand/collapse container built on Kobalte Collapsible. */
export function CollapsibleRoot(props: CollapsibleRootProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'defaultOpen',
    'disabled',
    'onOpenChange',
    'class',
    'children',
  ]);
  return (
    <CollapsiblePrimitive
      open={local.open}
      defaultOpen={local.defaultOpen}
      disabled={local.disabled}
      onOpenChange={local.onOpenChange}
      class={cn('flex flex-col', local.class)}
    >
      {local.children}
    </CollapsiblePrimitive>
  );
}

export interface CollapsibleTriggerProps {
  readonly disabled?: boolean;
  readonly class?: string;
  readonly children?: JSX.Element;
}

/** Toggle button for the collapsible region with the standard focus ring. */
export function CollapsibleTrigger(props: CollapsibleTriggerProps): JSX.Element {
  const [local] = splitProps(props, ['disabled', 'class', 'children']);
  return (
    <CollapsiblePrimitive.Trigger
      disabled={local.disabled}
      class={cn(
        'flex w-full cursor-pointer items-center gap-2 rounded-control text-left transition-fast outline-hidden focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50',
        local.class,
      )}
    >
      {local.children}
    </CollapsiblePrimitive.Trigger>
  );
}

export interface CollapsibleContentProps {
  readonly class?: string;
  readonly children?: JSX.Element;
}

/** Collapsible region body. Mounts only while open (unless force-mounted by Kobalte). */
export function CollapsibleContent(props: CollapsibleContentProps): JSX.Element {
  const [local] = splitProps(props, ['class', 'children']);
  return (
    <CollapsiblePrimitive.Content
      class={cn(
        'overflow-hidden outline-hidden focus-visible:ring-2 focus-visible:ring-accent',
        local.class,
      )}
    >
      {local.children}
    </CollapsiblePrimitive.Content>
  );
}

export interface DisclosureProps {
  readonly summary: JSX.Element;
  readonly defaultOpen?: boolean;
  readonly open?: boolean;
  readonly onOpenChange?: (open: boolean) => void;
  readonly class?: string;
  readonly summaryClass?: string;
  readonly contentClass?: string;
  readonly children: JSX.Element;
}

/**
 * Themed disclosure helper replacing raw `<details>`/`<summary>`.
 * Uncontrolled by default (`defaultOpen`); pass `open` + `onOpenChange` to control it.
 */
export function Disclosure(props: DisclosureProps): JSX.Element {
  const [local] = splitProps(props, [
    'summary',
    'defaultOpen',
    'open',
    'onOpenChange',
    'class',
    'summaryClass',
    'contentClass',
    'children',
  ]);
  const [internalOpen, setInternalOpen] = createSignal(local.defaultOpen ?? false);
  const isOpen = (): boolean => local.open ?? internalOpen();
  const handleChange = (next: boolean): void => {
    if (local.open === undefined) {
      setInternalOpen(next);
    }
    local.onOpenChange?.(next);
  };
  return (
    <CollapsiblePrimitive
      open={isOpen()}
      onOpenChange={handleChange}
      class={cn('flex flex-col', local.class)}
    >
      <CollapsiblePrimitive.Trigger
        class={cn(
          'flex w-full cursor-pointer items-center gap-2 rounded-control text-left transition-fast outline-hidden focus-visible:ring-2 focus-visible:ring-accent',
          local.summaryClass,
        )}
      >
        <span class="min-w-0 flex-1">{local.summary}</span>
        <Show
          when={isOpen()}
          fallback={
            <span class="i-mdi-chevron-down size-4 shrink-0 text-muted" aria-hidden="true" />
          }
        >
          <span class="i-mdi-chevron-up size-4 shrink-0 text-muted" aria-hidden="true" />
        </Show>
      </CollapsiblePrimitive.Trigger>
      <CollapsiblePrimitive.Content
        class={cn(
          'overflow-hidden outline-hidden focus-visible:ring-2 focus-visible:ring-accent',
          local.contentClass,
        )}
      >
        {local.children}
      </CollapsiblePrimitive.Content>
    </CollapsiblePrimitive>
  );
}
