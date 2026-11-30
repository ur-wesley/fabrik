import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { cn } from '../../lib/utils';
import type { CanvasSuggestedAction } from '../../types/canvas';
import { FastTip } from '../ui/action-tooltip';

export interface SuggestedActionChipsProps {
  readonly actions: readonly CanvasSuggestedAction[];
  readonly disabled?: boolean;
  readonly onAction: (action: CanvasSuggestedAction, mode: 'send' | 'draft') => void;
}

function actionIcon(action: CanvasSuggestedAction): string {
  if (action.kind === 'action') {
    return 'i-mdi-lightning-bolt-outline';
  }
  if (action.kind === 'slash' || action.prompt.trim().startsWith('/')) {
    return 'i-mdi-slash-forward';
  }
  if (action.kind === 'confirm') {
    return 'i-mdi-check-circle-outline';
  }
  return 'i-mdi-arrow-right';
}

export function SuggestedActionChips(props: SuggestedActionChipsProps): JSX.Element {
  return (
    <Show when={props.actions.length > 0}>
      <div
        role="group"
        aria-label="Suggested actions"
        class="mt-3 flex flex-wrap items-center gap-1.5 border-t border-line/60 pt-2.5"
      >
        <For each={props.actions}>
          {(action) => (
            <div
              class={cn(
                'inline-flex max-w-full items-center overflow-hidden rounded-pill border transition-colors',
                action.kind === 'confirm'
                  ? 'border-accent/40 bg-accent/10 text-accent-text'
                  : 'border-line bg-panel/70 text-fg',
                props.disabled === true ? 'opacity-50' : 'hover:border-accent/45 hover:bg-accent/5',
              )}
            >
              <FastTip label={action.prompt} triggerClass="min-w-0 flex-1">
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={props.disabled === true}
                  aria-label={action.prompt}
                  onClick={() => {
                    props.onAction(action, 'send');
                  }}
                  class="h-auto min-w-0 w-full gap-1.5 py-1 pl-2.5 pr-1.5 text-left text-meta"
                >
                  <span
                    class={cn(actionIcon(action), 'size-3.5 shrink-0 text-accent')}
                    aria-hidden="true"
                  />
                  <span class="truncate">{action.label}</span>
                </Button>
              </FastTip>
              <Show when={action.kind !== 'action'}>
                <FastTip label={`Insert "${action.label}" into composer`}>
                  <Button
                    variant="ghost"
                    size="icon"
                    disabled={props.disabled === true}
                    aria-label={`Edit "${action.label}" in composer`}
                    onClick={() => {
                      props.onAction(action, 'draft');
                    }}
                    class="h-6 w-6 shrink-0 rounded-none border-l border-line/60"
                  >
                    <span class="i-mdi-pencil-outline size-3" aria-hidden="true" />
                  </Button>
                </FastTip>
              </Show>
            </div>
          )}
        </For>
      </div>
    </Show>
  );
}
