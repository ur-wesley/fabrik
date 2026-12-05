import {
  createEffect,
  createMemo,
  createSignal,
  For,
  Show,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import {
  CollapsibleContent,
  CollapsibleRoot,
  CollapsibleTrigger,
} from '../../components/ui/collapsible';
import { cn } from '../../lib/utils';
import { summarizeTodos, type ChatTodosState } from './chat-todos';

export interface ChatTodoChecklistProps {
  readonly state: ChatTodosState;
  readonly class?: string;
}

/** Live agent todos above the composer: collapsible summary with per-task rows. */
export function ChatTodoChecklist(props: ChatTodoChecklistProps): JSX.Element {
  const [local] = splitProps(props, ['state', 'class']);
  const summary = createMemo(() => summarizeTodos(local.state.items));
  const hasActive = createMemo(() =>
    local.state.items.some((item) => item.status === 'in_progress'),
  );
  const allDone = createMemo(() => {
    const s = summary();
    return s.total > 0 && s.done === s.total;
  });

  const [open, setOpen] = createSignal(untrack(() => !local.state.finished));
  let prevFinished = untrack(() => local.state.finished);
  let prevTurn: string | null = untrack(() => local.state.turnId);
  let manualAfterFinish = false;

  createEffect(() => {
    const finished = local.state.finished;
    const turnId = local.state.turnId;
    if (turnId !== prevTurn) {
      prevTurn = turnId;
      prevFinished = finished;
      manualAfterFinish = false;
      setOpen(!finished);
      return;
    }
    if (!prevFinished && finished && !manualAfterFinish) {
      setOpen(false);
    }
    prevFinished = finished;
  });

  const handleOpenChange = (next: boolean): void => {
    if (local.state.finished) {
      manualAfterFinish = true;
    }
    setOpen(next);
  };

  const progressPct = createMemo(() => {
    const s = summary();
    if (s.total === 0) {
      return 0;
    }
    return Math.round((s.done / s.total) * 100);
  });

  return (
    <Show when={local.state.items.length > 0}>
      <div
        class={cn(
          'pointer-events-auto mx-auto mb-1.5 w-full max-w-3xl rounded-card border border-card-line bg-card/95 px-2.5 py-1.5',
          local.class,
        )}
      >
        <CollapsibleRoot open={open()} onOpenChange={handleOpenChange}>
          <CollapsibleTrigger class={cn('items-center gap-2')}>
            <Show
              when={!local.state.finished && hasActive()}
              fallback={
                <Show
                  when={allDone()}
                  fallback={
                    <span
                      class={cn('i-mdi-format-list-checks size-4 shrink-0 text-muted')}
                      aria-hidden="true"
                    />
                  }
                >
                  <span
                    class={cn('i-mdi-check-circle-outline size-4 shrink-0 text-success')}
                    aria-hidden="true"
                  />
                </Show>
              }
            >
              <span
                class={cn('size-1.5 shrink-0 animate-pulse rounded-pill bg-accent')}
                aria-hidden="true"
              />
            </Show>
            <Show
              when={local.state.finished}
              fallback={
                <span class={cn('min-w-0 flex-1 truncate text-body-strong text-fg')}>
                  {summary().activeLabel ?? 'Working through tasks'}
                </span>
              }
            >
              <span
                data-testid="todo-summary"
                class={cn('min-w-0 flex-1 truncate text-body-strong text-fg')}
              >
                Tasks · {summary().done}/{summary().total} done
              </span>
            </Show>
            <span
              aria-hidden="true"
              class={cn('h-1.5 w-14 shrink-0 overflow-hidden rounded-pill bg-panel')}
            >
              <span
                aria-hidden="true"
                class={cn(
                  'block h-full rounded-pill transition-fast',
                  local.state.finished || allDone() ? 'bg-success' : 'bg-accent',
                )}
                style={{ width: `${progressPct()}%` }}
              />
            </span>
            <span class={cn('shrink-0 text-code tabular-nums text-muted')}>
              {summary().done}/{summary().total}
            </span>
            <Show
              when={open()}
              fallback={
                <span
                  class={cn('i-mdi-chevron-down size-4 shrink-0 text-muted')}
                  aria-hidden="true"
                />
              }
            >
              <span class={cn('i-mdi-chevron-up size-4 shrink-0 text-muted')} aria-hidden="true" />
            </Show>
          </CollapsibleTrigger>
          <CollapsibleContent>
            <ul class={cn('flex max-h-44 flex-col gap-1 overflow-y-auto pt-1.5')}>
              <For each={local.state.items}>
                {(item) => {
                  const display = (): string =>
                    item.status === 'in_progress' && (item.activeForm ?? '').trim() !== ''
                      ? (item.activeForm ?? item.content)
                      : item.content;
                  const cancelled = (): boolean =>
                    item.status === 'completed' && item.cancelled === true;
                  return (
                    <li class={cn('flex items-start gap-1.5')}>
                      <Show
                        when={item.status === 'pending'}
                        fallback={
                          <Show
                            when={item.status === 'in_progress'}
                            fallback={
                              <Show
                                when={cancelled()}
                                fallback={
                                  <span
                                    class={cn(
                                      'i-mdi-check-circle-outline mt-0.5 size-3.5 shrink-0 text-success',
                                    )}
                                    aria-hidden="true"
                                  />
                                }
                              >
                                <span
                                  class={cn(
                                    'i-mdi-minus-circle-outline mt-0.5 size-3.5 shrink-0 text-muted',
                                  )}
                                  aria-hidden="true"
                                />
                              </Show>
                            }
                          >
                            <span
                              class={cn(
                                'i-mdi-progress-clock mt-0.5 size-3.5 shrink-0 text-accent',
                              )}
                              aria-hidden="true"
                            />
                          </Show>
                        }
                      >
                        <span
                          class={cn(
                            'i-mdi-checkbox-blank-circle-outline mt-0.5 size-3.5 shrink-0 text-muted',
                          )}
                          aria-hidden="true"
                        />
                      </Show>
                      <span
                        class={cn(
                          'min-w-0 flex-1 text-body',
                          item.status === 'in_progress' && 'font-medium text-fg',
                          item.status === 'pending' && 'text-fg',
                          item.status === 'completed' && !cancelled() && 'text-muted',
                          cancelled() && 'text-muted line-through',
                        )}
                      >
                        {display()}
                      </span>
                    </li>
                  );
                }}
              </For>
            </ul>
          </CollapsibleContent>
        </CollapsibleRoot>
      </div>
    </Show>
  );
}
