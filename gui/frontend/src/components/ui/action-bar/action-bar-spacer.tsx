import type { JSX } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface ActionBarSpacerProps {
  readonly class?: string;
}

export function ActionBarSpacer(props: ActionBarSpacerProps): JSX.Element {
  return <span aria-hidden="true" class={cn('min-w-0 flex-1', props.class)} />;
}
