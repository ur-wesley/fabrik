import { Show, type JSX } from 'solid-js';
import { Badge } from '../ui/badge';
import { FastTip } from '../ui/action-tooltip';
import { cn } from '../../lib/utils';

export interface WorkingChipProps {
  /** Display name of the running agent/squad, e.g. "Builder". */
  readonly name: string;
  /** True while the run is actively streaming. */
  readonly running?: boolean;
  /** Tooltip detail, e.g. "queued · open in Tracker". */
  readonly detail?: string;
  readonly onOpen?: () => void;
  readonly class?: string;
}

/**
 * Live working chip for Kanban cards, list rows, and the issue header
 * (e.g. "Builder is working" with a pulsing dot).
 */
export function WorkingChip(props: WorkingChipProps): JSX.Element {
  const label = (): string =>
    props.running === false ? `${props.name} queued` : `${props.name} is working`;
  const chip = (): JSX.Element => (
    <Badge
      variant="info"
      dot
      class={cn('shrink-0 gap-1', props.running !== false && 'animate-pulse', props.class)}
    >
      <Show when={props.running !== false} fallback={<span>queued</span>}>
        <span>{label()}</span>
      </Show>
    </Badge>
  );
  return (
    <Show
      when={props.onOpen !== undefined && (props.detail ?? '') !== ''}
      fallback={
        <Show when={(props.detail ?? '') !== ''} fallback={chip()}>
          <FastTip label={props.detail ?? ''} triggerClass="inline-flex shrink-0">
            {chip()}
          </FastTip>
        </Show>
      }
    >
      <FastTip label={props.detail ?? 'Open run in Tracker'} triggerClass="inline-flex shrink-0">
        {/* guard-allow raw-button: chip is a badge-styled inline run link inside cards */}
        <button type="button" onClick={() => props.onOpen?.()} class="inline-flex shrink-0">
          {chip()}
        </button>
      </FastTip>
    </Show>
  );
}
