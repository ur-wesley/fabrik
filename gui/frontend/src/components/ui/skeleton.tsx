import { For, Show, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';

export type SkeletonVariant = 'line' | 'block' | 'row';

export interface SkeletonProps {
  readonly variant?: SkeletonVariant;
  readonly class?: string;
}

const placeholder = 'bg-fg/8 animate-pulse motion-reduce:animate-none';

/** Loading placeholder. Decorative: the surrounding region carries the busy state. */
export function Skeleton(props: SkeletonProps): JSX.Element {
  const variant = (): SkeletonVariant => props.variant ?? 'line';
  return (
    <Show
      when={variant() !== 'row'}
      fallback={
        <div aria-hidden="true" class={cn('h-row flex items-center gap-2 px-2.5', props.class)}>
          <span class={cn(placeholder, 'size-4 shrink-0 rounded-pill')} />
          <span class={cn(placeholder, 'h-3 min-w-0 flex-1 rounded-control')} />
        </div>
      }
    >
      <span
        aria-hidden="true"
        class={cn(
          placeholder,
          'block',
          variant() === 'line' ? 'h-3 w-full rounded-control' : 'rounded-card',
          props.class,
        )}
      />
    </Show>
  );
}

export interface SkeletonListProps {
  readonly count?: number;
  readonly variant?: SkeletonVariant;
  /** Accessible name for the busy region; defaults to "Loading". */
  readonly label?: string;
  readonly class?: string;
}

/** A busy region of `count` skeleton placeholders. */
export function SkeletonList(props: SkeletonListProps): JSX.Element {
  const items = (): number[] => Array.from({ length: props.count ?? 3 }, (_, i) => i);
  return (
    <div
      role="status"
      aria-label={props.label ?? 'Loading'}
      class={cn('flex flex-col gap-1', props.class)}
    >
      <For each={items()}>{() => <Skeleton variant={props.variant ?? 'row'} />}</For>
    </div>
  );
}
