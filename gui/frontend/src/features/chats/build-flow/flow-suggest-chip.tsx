import type { JSX } from 'solid-js';
import { FastTip } from '../../../components/ui/action-tooltip';
import { Button } from '../../../components/ui/button';
import { IconButton } from '../../../components/ui/icon-button';

export interface FlowSuggestChipProps {
  readonly onStart: () => void;
  readonly onDismiss: () => void;
}

/**
 * Compact "Start build flow" pill for the right side of the chat header. Shown when a thread looks
 * build-ish but has no flow yet. The small close button hides the suggestion for this thread.
 */
export function FlowSuggestChip(props: FlowSuggestChipProps): JSX.Element {
  return (
    <div class="inline-flex shrink-0 items-center gap-0.5">
      <FastTip label="Turn this chat into a plan · Shape › Plan › Build">
        <Button variant="ghost" size="sm" onClick={() => props.onStart()}>
          <span class="i-mdi-lightning-bolt size-3.5" aria-hidden="true" />
          Start build flow
        </Button>
      </FastTip>
      <IconButton label="Not now" icon="i-mdi-close" size="sm" onClick={() => props.onDismiss()} />
    </div>
  );
}
