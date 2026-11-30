import { createEffect, createMemo, createSignal, For, Show, type JSX } from 'solid-js';
import { ActionTipButton, FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { RowButton } from '../../components/ui/row-button';
import { cn } from '../../lib/utils';
import type { RepoTaskItem } from '../../types/workspace';
import {
  buildTaskShellCommand,
  filterRepoTasks,
  resolveTaskRunnerMeta,
  summarizeTaskRunners,
} from './overview-model';
import type { OverviewController } from './use-overview-controller';

export interface OverviewTasksCardProps {
  readonly ctrl: OverviewController;
}

const DEFAULT_VISIBLE_LIMIT = 8;

const CATEGORY_BADGE_VARIANT: Readonly<Record<string, BadgeVariant>> = {
  dev: 'info',
  test: 'success',
  lint: 'warning',
  build: 'purple',
  other: 'neutral',
};

function categoryBadgeVariant(category: string): BadgeVariant {
  return CATEGORY_BADGE_VARIANT[category] ?? 'neutral';
}

export function OverviewTasksCard(props: OverviewTasksCardProps): JSX.Element {
  const [runnerFilter, setRunnerFilter] = createSignal('all');
  const [query, setQuery] = createSignal('');
  const [expanded, setExpanded] = createSignal(false);

  createEffect(() => {
    void props.ctrl.repo();
    setRunnerFilter('all');
    setQuery('');
    setExpanded(false);
  });

  const tasks = createMemo((): readonly RepoTaskItem[] => props.ctrl.overview()?.tasks ?? []);
  const runnerSummaries = createMemo(() => summarizeTaskRunners(tasks()));

  const filteredTasks = createMemo(() => filterRepoTasks(tasks(), runnerFilter(), query()));

  const visibleTasks = createMemo(() => {
    const list = filteredTasks();
    if (expanded() || list.length <= DEFAULT_VISIBLE_LIMIT) {
      return list;
    }
    return list.slice(0, DEFAULT_VISIBLE_LIMIT);
  });

  const hiddenCount = createMemo(() => Math.max(0, filteredTasks().length - visibleTasks().length));

  return (
    <section
      aria-label="Runnable tasks"
      class="overflow-hidden rounded-card border border-line bg-card/60"
    >
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line bg-panel/30 px-4 py-2 text-meta">
        <div class="flex items-center gap-2">
          <span
            class="i-mdi-play-box-multiple-outline size-4 shrink-0 text-accent-text"
            aria-hidden="true"
          />
          <span class="font-medium text-fg">Runnable Tasks</span>
          <Badge variant="neutral" class="tnum px-1.5 py-0 font-mono">
            {tasks().length}
          </Badge>
        </div>

        <Show when={tasks().length > 6}>
          <div class="relative min-w-40 flex-1 sm:max-w-56">
            <span
              class="i-mdi-magnify pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-muted"
              aria-hidden="true"
            />
            <Input
              type="search"
              size="sm"
              value={query()}
              onInput={(e) => setQuery(e.currentTarget.value)}
              placeholder="Filter tasks…"
              aria-label="Filter runnable tasks"
              class="h-6 rounded-control pr-2 pl-7"
            />
          </div>
        </Show>
      </div>

      <Show when={runnerSummaries().length > 1}>
        <div
          role="group"
          aria-label="Filter tasks by runner"
          class="flex items-center gap-1 overflow-x-auto border-b border-line bg-base/40 px-3.5 py-1.5 no-scrollbar"
        >
          <RowButton
            onClick={() => setRunnerFilter('all')}
            aria-pressed={runnerFilter() === 'all'}
            class={cn(
              'inline-flex w-auto shrink-0 cursor-pointer gap-1 rounded-pill px-2 py-0.5 text-meta transition-colors hover:bg-panel/60',
              runnerFilter() === 'all'
                ? 'bg-panel font-semibold text-fg'
                : 'text-muted hover:text-fg',
            )}
          >
            <span>All</span>
            <span class="tnum font-mono text-muted">{tasks().length}</span>
          </RowButton>

          <For each={runnerSummaries()}>
            {(item) => (
              <RowButton
                onClick={() => setRunnerFilter(item.runner)}
                aria-pressed={runnerFilter() === item.runner}
                class={cn(
                  'inline-flex w-auto shrink-0 cursor-pointer gap-1 rounded-pill px-2 py-0.5 text-meta transition-colors hover:bg-panel/60',
                  runnerFilter() === item.runner
                    ? 'bg-panel font-semibold text-fg'
                    : 'text-muted hover:bg-panel/60 hover:text-fg',
                )}
              >
                <span class={cn(item.icon, 'size-3.5 shrink-0')} aria-hidden="true" />
                <span>{item.label}</span>
                <span class="tnum font-mono text-muted">{item.count}</span>
              </RowButton>
            )}
          </For>
        </div>
      </Show>

      <Show
        when={visibleTasks().length > 0}
        fallback={
          <p class="m-0 px-4 py-5 text-center text-meta text-muted">
            No runnable tasks match the current filter.
          </p>
        }
      >
        <ul class="divide-y divide-line">
          <For each={visibleTasks()}>
            {(task) => {
              const runnerMeta = resolveTaskRunnerMeta(task.runner);
              const detailText = (): string => {
                if (
                  task.description !== '' &&
                  task.raw_command !== '' &&
                  task.raw_command !== task.command
                ) {
                  return `${task.description} · ${task.raw_command}`;
                }
                return task.description || task.raw_command || task.command;
              };

              return (
                <li class="flex items-center justify-between gap-3 px-3.5 py-2 text-body transition-colors hover:bg-panel/40">
                  <div class="flex min-w-0 flex-1 items-start gap-2.5">
                    <FastTip label={runnerMeta.label}>
                      <span
                        class={cn(runnerMeta.icon, 'mt-0.5 size-4 shrink-0')}
                        aria-hidden="true"
                      />
                    </FastTip>

                    <div class="min-w-0 flex-1">
                      <div class="flex flex-wrap items-center gap-1.5">
                        <span class="font-mono font-semibold text-fg">{task.name}</span>
                        <Show when={(task.alias ?? '') !== ''}>
                          <span class="rounded-control bg-panel px-1.5 py-0.5 text-code text-muted">
                            {task.alias}
                          </span>
                        </Show>
                        <Badge
                          variant={categoryBadgeVariant(task.category)}
                          class="px-1.5 py-0 text-meta"
                        >
                          {task.category}
                        </Badge>
                        <Show when={task.working_dir !== ''}>
                          <span class="rounded-control bg-panel px-1.5 py-0.5 text-code text-muted">
                            {task.working_dir}
                          </span>
                        </Show>
                        <Show when={!task.runner_available}>
                          <FastTip
                            label={`${task.runner_bin || task.runner} was not found on GUI PATH (may still resolve in interactive shell)`}
                          >
                            <span
                              class="i-mdi-alert-circle-outline size-3.5 shrink-0 text-warning"
                              aria-label={`${task.runner_bin || task.runner} not found on PATH`}
                            />
                          </FastTip>
                        </Show>
                      </div>

                      <TruncateTooltip
                        title={detailText()}
                        triggerClass="mt-0.5 block truncate text-code text-muted"
                      >
                        {detailText()}
                      </TruncateTooltip>
                    </div>
                  </div>

                  <div class="flex shrink-0 items-center gap-1">
                    <FastTip label={`Open ${task.source_file}`}>
                      <RowButton
                        onClick={() => props.ctrl.handleOpenFile(task.source_file)}
                        class="hidden w-auto max-w-36 cursor-pointer truncate px-1.5 py-0.5 text-code text-muted transition-colors hover:bg-panel hover:text-fg sm:inline-block"
                      >
                        {task.source_file}
                      </RowButton>
                    </FastTip>

                    <ActionTipButton
                      label={`Pin ${task.name} to Quick Reach`}
                      ariaLabel={`Pin ${task.name} to Quick Reach`}
                      onClick={() => props.ctrl.handlePinTask(task)}
                      class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                    >
                      <span class="i-mdi-pin-outline size-3.5" aria-hidden="true" />
                    </ActionTipButton>

                    <ActionTipButton
                      label={`Copy: ${buildTaskShellCommand(task)}`}
                      ariaLabel={`Copy command for ${task.name}`}
                      onClick={() => props.ctrl.handleCopyTaskCommand(task)}
                      class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                    >
                      <span class="i-mdi-content-copy size-3.5" aria-hidden="true" />
                    </ActionTipButton>

                    <ActionTipButton
                      label={`Run in terminal: ${task.command}`}
                      ariaLabel={`Run ${task.name}`}
                      onClick={() => props.ctrl.handleRunTask(task)}
                      class="inline-flex h-6 cursor-pointer items-center gap-1 rounded-control bg-accent/15 px-2 font-medium text-accent-text transition-colors hover:bg-accent/25"
                    >
                      <span class="i-mdi-play size-3.5" aria-hidden="true" />
                      <span>Run</span>
                    </ActionTipButton>
                  </div>
                </li>
              );
            }}
          </For>
        </ul>
      </Show>

      <Show when={filteredTasks().length > DEFAULT_VISIBLE_LIMIT}>
        <div class="flex items-center justify-center border-t border-line bg-panel/20 px-3 py-1.5">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setExpanded((prev) => !prev)}
            class="h-6 text-meta text-accent-text hover:text-fg"
          >
            <span>
              {expanded()
                ? 'Show fewer tasks'
                : `Show all ${filteredTasks().length} tasks (${hiddenCount()} more)`}
            </span>
          </Button>
        </div>
      </Show>
    </section>
  );
}
