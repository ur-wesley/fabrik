import { createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import { extractActionTarget, resolveAccentClasses } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import type {
  LauncherRunningProcess,
  QuickReachStack,
  QuickReachStackAction,
} from '../../types/quick-reach';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { Button } from '../ui/button';
import { RowButton } from '../ui/row-button';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../ui/dropdown-menu';
import { ExposedPortPills } from './exposed-port-pills';
import { QuickReachIcon } from './quick-reach-icon';
import { QuickReachStackIcon } from './quick-reach-stack-icon';

export interface QuickReachStackRowProps {
  readonly stack: QuickReachStack;
  readonly actions: readonly QuickReachStackAction[];
  readonly running: readonly LauncherRunningProcess[];
  readonly activeProjectKey: string;
  readonly activeProjectLabel: string;
  readonly repoPath: string | null;
  readonly onLaunchStack: (stack: QuickReachStack) => void;
  readonly onStopStack: (stack: QuickReachStack) => void;
  readonly onStopProcess: (pid: number) => void;
  readonly onLaunchStep: (stack: QuickReachStack, action: QuickReachStackAction) => void;
  readonly onInspectStepLogs: (stack: QuickReachStack, action: QuickReachStackAction) => void;
  readonly onPinToShortcuts: (stack: QuickReachStack) => void;
  readonly onToggleScope: (stack: QuickReachStack) => void;
  readonly onOpenManager: (stack: QuickReachStack) => void;
  readonly onDuplicateStack: (stack: QuickReachStack) => void;
  readonly onDeleteStack: (stack: QuickReachStack) => void;
}

export function QuickReachStackRow(props: QuickReachStackRowProps): JSX.Element {
  const [local] = splitProps(props, [
    'stack',
    'actions',
    'running',
    'activeProjectKey',
    'activeProjectLabel',
    'repoPath',
    'onLaunchStack',
    'onStopStack',
    'onStopProcess',
    'onLaunchStep',
    'onInspectStepLogs',
    'onPinToShortcuts',
    'onToggleScope',
    'onOpenManager',
    'onDuplicateStack',
    'onDeleteStack',
  ]);
  const [expanded, setExpanded] = createSignal(false);

  const runningCount = (): number => local.running.length;
  const runningForStep = (actionId: string): LauncherRunningProcess | undefined =>
    local.running.find((proc) => proc.action_id === actionId);
  const isScoped = (): boolean => local.stack.project_key.trim() !== '';
  const accent = (): ReturnType<typeof resolveAccentClasses> =>
    resolveAccentClasses(local.stack.color);

  return (
    <li class="rounded-card border border-card-line bg-card p-2 text-card-fg transition-colors hover:border-line">
      <div class="flex items-center gap-1.5">
        <RowButton
          onClick={() => setExpanded((prev) => !prev)}
          aria-label={`Toggle stack ${local.stack.name} actions`}
          class="min-w-0 flex-1 gap-2.5 px-0.5 py-0.5"
        >
          <QuickReachStackIcon
            stackId={local.stack.id}
            actions={local.actions}
            customIcon={local.stack.icon}
            repoPath={local.repoPath}
            size="lg"
          />
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-1.5">
              <span class={cn('size-1.5 shrink-0 rounded-pill', accent().dotClass)} />
              <TruncateTooltip
                title={local.stack.description || local.stack.name}
                triggerClass="min-w-0 flex-1 truncate text-body-strong text-fg"
              >
                {local.stack.name}
              </TruncateTooltip>
              <Show when={runningCount() > 0}>
                <span class="inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-pill bg-success-bg px-1.5 py-0.5 text-body font-medium text-success tnum">
                  <span class="size-1.5 rounded-pill bg-success" aria-hidden="true" />
                  {runningCount()} running
                </span>
              </Show>
            </div>
            <div class="mt-0.5 flex items-center gap-1.5 text-meta">
              <span class="shrink-0 whitespace-nowrap tnum">
                {local.actions.length} step{local.actions.length === 1 ? '' : 's'}
              </span>
              <Show when={isScoped()}>
                <span class="shrink-0 text-muted/60" aria-hidden="true">
                  ·
                </span>
                <span class="min-w-0 truncate text-accent-text">{local.activeProjectLabel}</span>
              </Show>
              <Show when={!isScoped()}>
                <span class="shrink-0 text-muted/60" aria-hidden="true">
                  ·
                </span>
                <span class="shrink-0 whitespace-nowrap text-muted">Global</span>
              </Show>
            </div>
          </div>
        </RowButton>

        <Show
          when={runningCount() > 0}
          fallback={
            <FastTip label="Start stack">
              <Button
                variant="secondary"
                size="icon"
                aria-label={`Start stack ${local.stack.name}`}
                onClick={() => local.onLaunchStack(local.stack)}
                class="size-7"
              >
                <span class="i-mdi-play size-4 text-success" aria-hidden="true" />
              </Button>
            </FastTip>
          }
        >
          <FastTip label="Stop running stack processes">
            <Button
              variant="danger"
              size="icon"
              aria-label={`Stop stack ${local.stack.name}`}
              onClick={() => local.onStopStack(local.stack)}
              class="size-7"
            >
              <span class="i-mdi-stop size-4" aria-hidden="true" />
            </Button>
          </FastTip>
        </Show>

        <DropdownMenuRoot>
          <DropdownMenuTrigger
            as={Button}
            variant="ghost"
            size="icon"
            aria-label={`Manage stack ${local.stack.name}`}
            class="size-7"
          >
            <span class="i-mdi-dots-vertical size-3.5" aria-hidden="true" />
          </DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuItem
              iconClass="i-mdi-play-outline"
              onSelect={() => local.onLaunchStack(local.stack)}
            >
              Start All Steps
            </DropdownMenuItem>
            <Show when={runningCount() > 0}>
              <DropdownMenuItem
                iconClass="i-mdi-stop-circle-outline"
                onSelect={() => local.onStopStack(local.stack)}
              >
                Stop Running Processes
              </DropdownMenuItem>
            </Show>
            <DropdownMenuItem
              iconClass="i-mdi-pin-outline"
              onSelect={() => local.onPinToShortcuts(local.stack)}
            >
              Pin to Shortcuts & Rail
            </DropdownMenuItem>
            <Show when={isScoped() || local.activeProjectKey !== ''}>
              <DropdownMenuItem
                iconClass={isScoped() ? 'i-mdi-earth' : 'i-mdi-folder-outline'}
                onSelect={() => local.onToggleScope(local.stack)}
              >
                {isScoped() ? 'Make Global' : `Scope to ${local.activeProjectLabel}`}
              </DropdownMenuItem>
            </Show>
            <DropdownMenuItem
              iconClass="i-mdi-tune"
              onSelect={() => local.onOpenManager(local.stack)}
            >
              Edit Stack & Logs…
            </DropdownMenuItem>
            <DropdownMenuItem
              iconClass="i-mdi-content-duplicate"
              onSelect={() => local.onDuplicateStack(local.stack)}
            >
              Duplicate Stack
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              variant="destructive"
              iconClass="i-mdi-trash-can-outline"
              onSelect={() => local.onDeleteStack(local.stack)}
            >
              Delete Stack
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenuRoot>
      </div>

      <Show when={expanded()}>
        <div class="mt-1.5 flex flex-col gap-1 border-t border-line pt-1.5">
          <Show
            when={local.actions.length > 0}
            fallback={
              <Button
                variant="ghost"
                size="sm"
                onClick={() => local.onOpenManager(local.stack)}
                class="h-auto justify-center border-transparent py-1 text-accent-text hover:bg-transparent hover:underline"
              >
                No steps yet — click to configure
              </Button>
            }
          >
            <For each={local.actions}>
              {(step) => {
                const actionLoc = () => extractActionTarget(step);
                const proc = () => runningForStep(step.id);
                return (
                  <div class="group flex items-center gap-2 rounded-control px-1.5 py-1 text-body transition-colors hover:bg-panel/80">
                    <span
                      class={cn(
                        'size-1.5 shrink-0 rounded-pill',
                        proc() !== undefined ? 'bg-success' : 'bg-line',
                      )}
                      aria-hidden="true"
                    />
                    <QuickReachIcon
                      kind={step.action_type}
                      target={actionLoc().target}
                      workingDir={actionLoc().workingDir}
                      repoPath={local.repoPath}
                      class="size-4 text-muted"
                    />
                    <span class="min-w-0 flex-1 truncate font-medium text-fg">{step.name}</span>
                    <Show when={proc()}>
                      {(p) => (
                        <ExposedPortPills
                          ports={p().ports}
                          pid={p().pid}
                          maxVisible={2}
                          showPidWhenEmpty
                        />
                      )}
                    </Show>
                    <FastTip label={`View logs for ${step.name}`}>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`View logs for ${step.name}`}
                        onClick={() => local.onInspectStepLogs(local.stack, step)}
                        class="size-6 text-muted hover:text-fg"
                      >
                        <span class="i-mdi-text-box-outline size-3.5" aria-hidden="true" />
                      </Button>
                    </FastTip>
                    <Show
                      when={proc()}
                      fallback={
                        <FastTip label={`Run step ${step.name}`}>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={`Run step ${step.name}`}
                            onClick={() => local.onLaunchStep(local.stack, step)}
                            class="size-6"
                          >
                            <span class="i-mdi-play size-3.5 text-success" aria-hidden="true" />
                          </Button>
                        </FastTip>
                      }
                    >
                      {(p) => (
                        <FastTip label={`Stop ${step.name}`}>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={`Stop ${step.name}`}
                            onClick={() => local.onStopProcess(p().pid)}
                            class="size-6"
                          >
                            <span class="i-mdi-stop size-3.5 text-danger" aria-hidden="true" />
                          </Button>
                        </FastTip>
                      )}
                    </Show>
                  </div>
                );
              }}
            </For>
          </Show>
        </div>
      </Show>
    </li>
  );
}
