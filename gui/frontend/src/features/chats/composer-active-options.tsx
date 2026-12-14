import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { cn } from '../../lib/utils';
import type { ActiveComposerOption, ActiveComposerOptionKind } from './composer-options-model';

export interface ComposerActiveOptionsProps {
  readonly items: readonly ActiveComposerOption[];
  readonly disabled?: boolean;
  readonly onOpenOptions: () => void;
  readonly onRemove: (kind: ActiveComposerOptionKind) => void;
}

/**
 * Removable pills for the composer settings that differ from their defaults. Clicking a
 * pill either reopens the options popover (permissions, compression) or turns the
 * one-shot toggle off (Answer only, New worktree); the trailing x always removes it.
 */
export function ComposerActiveOptions(props: ComposerActiveOptionsProps): JSX.Element {
  return (
    <Show when={props.items.length > 0}>
      <div
        data-testid="composer-active-options"
        role="list"
        aria-label="Active composer options"
        class="flex flex-wrap items-center gap-1.5"
      >
        <For each={props.items}>
          {(item) => (
            <div
              role="listitem"
              data-testid={item.testId}
              class={cn(
                'inline-flex h-control-sm items-center gap-1 rounded-pill border pl-2 pr-1 text-meta transition-fast',
                item.chipClass,
              )}
            >
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={props.disabled === true}
                onClick={() => {
                  if (item.opensPopover) {
                    props.onOpenOptions();
                    return;
                  }
                  props.onRemove(item.kind);
                }}
                class="h-auto min-h-0 gap-1 rounded-pill border-0 px-0.5 py-0 text-meta text-current hover:bg-transparent hover:text-current"
              >
                <span class={cn(item.icon, 'size-3.5 shrink-0')} aria-hidden="true" />
                <span>{item.label}</span>
              </Button>
              <IconButton
                size="sm"
                icon="i-mdi-close"
                label={item.removeLabel}
                disabled={props.disabled === true}
                onClick={() => props.onRemove(item.kind)}
                class="size-4 rounded-pill text-current opacity-70 hover:bg-fg/10 hover:text-current hover:opacity-100"
              />
            </div>
          )}
        </For>
      </div>
    </Show>
  );
}
