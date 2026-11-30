import { Show, type JSX } from 'solid-js';
import { IconButton } from '../../../components/ui/icon-button';

export interface FlowDoneStripProps {
  /** True when the shipped thread still has a plan root, so "Show on Canvas" can act. */
  readonly hasRoot: boolean;
  readonly onOpenCanvas: () => void;
  readonly onDismiss: () => void;
}

/**
 * Slim one-line strip shown when the build flow is done (root archived): "Shipped" plus a hint to
 * describe the next idea. Replaces the full stage bar for finished threads.
 */
export function FlowDoneStrip(props: FlowDoneStripProps): JSX.Element {
  return (
    <div class="flex shrink-0 items-center gap-2 border-b border-line-subtle bg-sunken/45 px-3 py-1.5 text-meta">
      <span class="i-mdi-check-circle-outline size-3.5 shrink-0 text-success" aria-hidden="true" />
      <span class="font-medium text-fg">Shipped</span>
      <span class="min-w-0 truncate text-muted">· describe the next idea to start a new flow</span>
      <div class="flex-1" />
      <Show when={props.hasRoot}>
        <IconButton
          label="Show on Canvas"
          icon="i-mdi-graph-outline"
          size="sm"
          onClick={() => props.onOpenCanvas()}
        />
      </Show>
      <IconButton label="Dismiss" icon="i-mdi-close" size="sm" onClick={() => props.onDismiss()} />
    </div>
  );
}
