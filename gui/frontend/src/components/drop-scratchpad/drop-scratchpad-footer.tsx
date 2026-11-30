import { Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { FastTip } from '../ui/action-tooltip';
import { Button } from '../ui/button';
import { Spinner } from '../ui/spinner';

export interface DropScratchpadFooterProps {
  readonly isSorting: boolean;
  readonly hasItems: boolean;
  readonly hasUnsorted: boolean;
  readonly hasClearAll: boolean;
  readonly clearArmed: boolean;
  readonly onAutoSort: () => void;
  readonly onClearAll: () => void;
}

export function DropScratchpadFooter(props: DropScratchpadFooterProps): JSX.Element {
  const [local] = splitProps(props, [
    'isSorting',
    'hasItems',
    'hasUnsorted',
    'hasClearAll',
    'clearArmed',
    'onAutoSort',
    'onClearAll',
  ]);

  return (
    <div class="flex gap-1.5 border-t border-line-subtle p-2">
      <FastTip label="AI Auto-Sort" disabled={local.isSorting || !local.hasItems}>
        <Button
          variant="secondary"
          size="sm"
          disabled={local.isSorting || !local.hasItems}
          onClick={local.onAutoSort}
          class="h-8 min-w-0 flex-1 text-body"
        >
          <Show
            when={local.isSorting}
            fallback={<span class="i-mdi-auto-fix size-4" aria-hidden="true" />}
          >
            <Spinner size="md" />
          </Show>
          AI Auto-Sort
        </Button>
      </FastTip>
      <Show when={local.hasUnsorted && local.hasClearAll}>
        <FastTip label="Clear all drops">
          <Button
            variant={local.clearArmed ? 'danger' : 'ghost'}
            size="sm"
            aria-label="Clear all drops"
            onClick={local.onClearAll}
            class="h-8 shrink-0 gap-1.5 px-2.5 text-body"
          >
            <span
              class={cn('size-4', local.clearArmed ? 'i-mdi-alert-outline' : 'i-mdi-broom')}
              aria-hidden="true"
            />
            <span>{local.clearArmed ? 'Confirm' : 'Clear'}</span>
          </Button>
        </FastTip>
      </Show>
    </div>
  );
}
