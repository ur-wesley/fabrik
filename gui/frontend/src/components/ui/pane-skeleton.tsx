import { For, Show, createSignal, onCleanup, onMount, type JSX } from 'solid-js';
import { Skeleton } from './skeleton';

interface PaneSkeletonProps {
  readonly label: string;
  readonly variant?: 'workspace' | 'files' | 'checks' | 'settings';
}

/** Reserve the pane immediately, but skip both animation and announcement for cached views. */
export function PaneSkeleton(props: PaneSkeletonProps): JSX.Element {
  const [visible, setVisible] = createSignal(false);
  onMount(() => {
    const timer = setTimeout(() => setVisible(true), 180);
    onCleanup(() => clearTimeout(timer));
  });
  return (
    <div class="min-h-0 min-w-0 flex-1 overflow-hidden">
      <Show when={visible()}>
        <div role="status" class="flex flex-col gap-4 p-4">
          <span class="sr-only">{props.label}</span>
          <Show when={props.variant !== 'settings'}>
            <Skeleton class={props.variant === 'files' ? 'h-7' : 'h-4 w-2/5'} />
          </Show>
          <For each={props.variant === 'checks' ? [1, 2, 3] : [1, 2, 3, 4, 5]}>
            {() => (
              <Show
                when={props.variant === 'settings'}
                fallback={
                  <Show when={props.variant === 'checks'} fallback={<Skeleton variant="row" />}>
                    <Skeleton class="w-1/3" />
                    <Skeleton variant="block" class="h-14" />
                  </Show>
                }
              >
                <div class="flex items-center justify-between gap-6">
                  <Skeleton class="w-2/5" />
                  <Skeleton class="h-8 w-1/3" />
                </div>
              </Show>
            )}
          </For>
        </div>
      </Show>
    </div>
  );
}
