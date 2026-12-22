import { Events } from '@wailsio/runtime';
import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useRemotePermissions } from '../../features/environments/use-remote-permissions';
import { CANVAS_EVENT_DELEGATE_UPDATED } from '../../types/canvas';
import type { DelegatedTask } from '../../types/canvas/control-plane';
import { api } from '../../lib/api';
import { runStatusTone, toneBadgeVariant } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import { ActionTipButton, TruncateTip } from '../ui/action-tooltip';
import { AgentGlyph, agentGlyphName, type AgentGlyphName } from '../ui/agent-glyph';
import { Badge } from '../ui/badge';
import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import { StatusDot } from '../ui/status-dot';
import { formatElapsed, subagentProviderIcon, subagentProviderLabel } from './subagent-roster';

export interface DelegatedThreadCardProps {
  readonly boardId: string;
  readonly parentSessionId: string;
  /** Controlled tasks (unit tests / Wave 5B-2 previews). Unset to load + subscribe live. */
  readonly tasks?: readonly DelegatedTask[];
  readonly busy?: boolean;
  readonly minimized?: boolean;
  readonly defaultMinimized?: boolean;
  readonly onMinimizedChange?: (minimized: boolean) => void;
  readonly onInspect?: (task: DelegatedTask) => void;
  readonly onCancelled?: (taskId: string) => void;
}

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/** Parent session of a `canvas-delegate-updated` envelope; undefined when it is not one. */
function parseDelegateUpdatedEnvelope(
  raw: unknown,
): { readonly parent_session_id: string } | undefined {
  if (!isPlainRecord(raw)) {
    return undefined;
  }
  const parentId: unknown = raw['parent_session_id'];
  if (typeof parentId !== 'string' || parentId === '') {
    return undefined;
  }
  return { parent_session_id: parentId };
}

function isRunningStatus(status: string): boolean {
  return status.trim().toLowerCase() === 'running';
}

function isDoneStatus(status: string): boolean {
  const s = status.trim().toLowerCase();
  return s === 'done' || s === 'completed' || s === 'complete' || s === 'success';
}

function isFailedStatus(status: string): boolean {
  const s = status.trim().toLowerCase();
  return s === 'failed' || s === 'error' || s === 'cancelled' || s === 'canceled';
}

function taskElapsed(task: DelegatedTask, nowMs: number): string | undefined {
  if (!isRunningStatus(task.status)) {
    return undefined;
  }
  const startMs = Date.parse(task.created_at);
  if (Number.isNaN(startMs)) {
    return undefined;
  }
  return formatElapsed(nowMs - startMs);
}

function longestRunningElapsed(list: readonly DelegatedTask[], nowMs: number): string | undefined {
  let oldest = Number.POSITIVE_INFINITY;
  for (const task of list) {
    if (!isRunningStatus(task.status)) {
      continue;
    }
    const startMs = Date.parse(task.created_at);
    if (!Number.isNaN(startMs) && startMs < oldest) {
      oldest = startMs;
    }
  }
  if (!Number.isFinite(oldest)) {
    return undefined;
  }
  return formatElapsed(nowMs - oldest);
}

function taskActivity(task: DelegatedTask): string {
  const summary = (task.summary ?? '').trim();
  if (summary !== '') {
    return summary;
  }
  const error = (task.error_text ?? '').trim();
  if (error !== '') {
    return error;
  }
  return 'No activity yet.';
}

function shortId(id: string): string {
  const clean = id.trim();
  return clean.length > 8 ? clean.slice(0, 8) : clean;
}

/**
 * Live inline card for delegated subagent tasks: role, provider/model pill,
 * isolation badge, status and Inspect / Cancel controls. Renders nothing
 * when the thread has no delegated tasks.
 */
export function DelegatedThreadCard(props: DelegatedThreadCardProps): JSX.Element {
  const [local] = splitProps(props, [
    'boardId',
    'parentSessionId',
    'tasks',
    'busy',
    'minimized',
    'defaultMinimized',
    'onMinimizedChange',
    'onInspect',
    'onCancelled',
  ]);
  const perms = useRemotePermissions();
  const canRun = (): boolean => perms.can(Capability.CapRun);
  const controlled = (): boolean => local.tasks !== undefined;
  const [fetched, setFetched] = createSignal<readonly DelegatedTask[] | null>(null);
  const [cancelling, setCancelling] = createSignal<ReadonlySet<string>>(new Set());
  const [now, setNow] = createSignal(Date.now());
  const [internalMinimized, setInternalMinimized] = createSignal(
    untrack(() => local.defaultMinimized ?? false),
  );
  const isMinimized = (): boolean => local.minimized ?? internalMinimized();
  const handleOpenChange = (open: boolean): void => {
    const next = !open;
    if (local.minimized === undefined) {
      setInternalMinimized(next);
    }
    local.onMinimizedChange?.(next);
  };

  const reload = async (bid: string, sid: string): Promise<void> => {
    if (bid === '' || sid === '') {
      return;
    }
    const result = await api.listChatDelegates(bid, sid);
    if (untrack(() => local.boardId !== bid || local.parentSessionId !== sid)) {
      return;
    }
    if (result.isOk()) {
      setFetched(result.value);
    }
  };

  createEffect(() => {
    if (controlled()) {
      return;
    }
    const bid = local.boardId;
    const sid = local.parentSessionId;
    setFetched([]);
    if (bid.trim() === '' || sid.trim() === '') {
      return;
    }
    untrack(() => {
      void reload(bid, sid);
    });
  });

  createEffect(() => {
    if (controlled()) {
      return;
    }
    const sid = local.parentSessionId;
    if (sid.trim() === '') {
      return;
    }
    const bid = local.boardId;
    let off: (() => void) | undefined;
    try {
      off = Events.On(CANVAS_EVENT_DELEGATE_UPDATED, (payload) => {
        const data = parseDelegateUpdatedEnvelope(payload.data);
        if (data === undefined || data.parent_session_id !== sid) {
          return;
        }
        void reload(bid, sid);
      });
    } catch {
      /* browser / unit test runtime: no Wails event bus */
    }
    onCleanup(() => {
      try {
        off?.();
      } catch {
        /* ignore cleanup in non-Wails runtimes */
      }
    });
  });

  const tasks = createMemo(() => local.tasks ?? fetched() ?? []);
  const runningCount = createMemo(
    () => tasks().filter((task) => isRunningStatus(task.status)).length,
  );
  const doneCount = createMemo(() => tasks().filter((task) => isDoneStatus(task.status)).length);
  const failedCount = createMemo(
    () => tasks().filter((task) => isFailedStatus(task.status)).length,
  );
  const headerElapsed = createMemo(() => longestRunningElapsed(tasks(), now()));

  createEffect(() => {
    if (runningCount() === 0) {
      return;
    }
    setNow(Date.now());
    const timer = setInterval(() => {
      setNow(Date.now());
    }, 1000);
    onCleanup(() => {
      clearInterval(timer);
    });
  });

  const cancelTask = async (task: DelegatedTask): Promise<void> => {
    const bid = local.boardId;
    const sid = local.parentSessionId;
    const tid = task.id;
    const notify = local.onCancelled;
    const live = !controlled();
    await api.cancelChatDelegate(bid, tid);
    setCancelling((prev) => {
      const next = new Set(prev);
      next.delete(tid);
      return next;
    });
    notify?.(tid);
    if (live) {
      await reload(bid, sid);
    }
  };

  const handleCancel = (task: DelegatedTask): void => {
    if (!isRunningStatus(task.status) || cancelling().has(task.id)) {
      return;
    }
    setCancelling((prev) => new Set(prev).add(task.id));
    void cancelTask(task);
  };

  return (
    <Show when={tasks().length > 0}>
      <div
        data-testid="delegated-thread-card"
        class="flex flex-col rounded-card border border-card-line bg-card px-2.5 py-1.5 text-card-fg"
      >
        <CollapsibleRoot open={!isMinimized()} onOpenChange={handleOpenChange}>
          <CollapsibleTrigger
            data-testid="delegated-thread-toggle"
            aria-label={
              isMinimized() ? 'Expand delegated subagents' : 'Minimize delegated subagents'
            }
            class="-mx-1 px-1 py-0.5 hover:bg-fg/6"
          >
            <span
              class="i-mdi-account-group-outline size-4 shrink-0 text-purple"
              aria-hidden="true"
            />
            <span class="min-w-0 flex-1 truncate text-meta font-semibold text-fg">
              Delegated subagents
            </span>
            <Show when={runningCount() > 0}>
              <Badge variant="info" dot class="shrink-0">
                {runningCount()} running
              </Badge>
            </Show>
            <Show when={doneCount() > 0}>
              <Badge variant="success" class="shrink-0">
                {doneCount()} done
              </Badge>
            </Show>
            <Show when={failedCount() > 0}>
              <Badge variant="danger" class="shrink-0">
                {failedCount()} failed
              </Badge>
            </Show>
            <Show when={headerElapsed()}>
              {(elapsed) => (
                <span class="shrink-0 font-mono text-code tabular-nums text-muted">
                  {elapsed()}
                </span>
              )}
            </Show>
            <span
              class={cn(
                'i-mdi-chevron-down size-4 shrink-0 text-muted transition-transform duration-fast',
                !isMinimized() && 'rotate-180',
              )}
              aria-hidden="true"
            />
          </CollapsibleTrigger>
          <CollapsibleContent data-testid="delegated-thread-body">
            <ul class="flex max-h-56 flex-col divide-y divide-line/60 overflow-y-auto pt-1.5 pb-0.5">
              <For each={tasks()}>
                {(task) => {
                  const isolated = (): boolean =>
                    task.isolation.trim().toLowerCase() === 'worktree';
                  const providerLabel = (): string => {
                    const provider = task.provider.trim();
                    const model = task.model.trim();
                    if (provider === '' && model === '') {
                      return 'subagent';
                    }
                    return model !== '' ? `${provider} · ${model}` : provider;
                  };
                  const glyph = (): AgentGlyphName | null => agentGlyphName(task.agent);
                  const elapsed = (): string | undefined => taskElapsed(task, now());
                  const cancellingTask = (): boolean => cancelling().has(task.id);
                  return (
                    <li class="flex items-center gap-2 py-1">
                      <span class="relative shrink-0">
                        <span
                          title={subagentProviderLabel(task.provider)}
                          class="flex size-6 items-center justify-center rounded-pill border border-purple/30 bg-purple-bg"
                        >
                          <Show
                            when={glyph()}
                            fallback={
                              <span
                                class={cn(
                                  subagentProviderIcon(task.provider),
                                  'size-3.5 text-purple',
                                )}
                                aria-hidden="true"
                              />
                            }
                          >
                            {(name) => <AgentGlyph name={name()} class="size-3.5" />}
                          </Show>
                        </span>
                        <StatusDot
                          tone={runStatusTone(task.status)}
                          pulse={isRunningStatus(task.status)}
                          class="absolute -bottom-0.5 -right-0.5 size-2 ring-2 ring-card"
                        />
                      </span>
                      <span class="min-w-0 flex-1">
                        <span class="flex min-w-0 items-center gap-1.5">
                          <span class="min-w-0 flex-1 truncate text-body font-medium text-fg">
                            <TruncateTip
                              title={`${task.agent} · ${shortId(task.child_session_id)}`}
                              triggerClass="block truncate"
                            >
                              {task.agent}
                            </TruncateTip>
                          </span>
                          <span class="inline-flex max-w-36 shrink-0 items-center rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted">
                            <TruncateTip title={providerLabel()} triggerClass="block truncate">
                              {providerLabel()}
                            </TruncateTip>
                          </span>
                          <Badge variant={isolated() ? 'purple' : 'neutral'}>
                            {isolated() ? 'Worktree' : 'Shared'}
                          </Badge>
                          <Badge variant={toneBadgeVariant(runStatusTone(task.status))}>
                            {task.status}
                          </Badge>
                          <Show when={elapsed()}>
                            {(text) => (
                              <span class="shrink-0 font-mono text-code tabular-nums text-accent-text">
                                {text()}
                              </span>
                            )}
                          </Show>
                        </span>
                        <span class="mt-0.5 block truncate text-meta text-muted">
                          <TruncateTip title={taskActivity(task)} triggerClass="block truncate">
                            {taskActivity(task)}
                          </TruncateTip>
                        </span>
                      </span>
                      <Show when={local.onInspect !== undefined}>
                        <ActionTipButton
                          label="Inspect in workbench"
                          ariaLabel={`Inspect delegated task ${task.agent}`}
                          onClick={() => local.onInspect?.(task)}
                        >
                          <span class="i-mdi-open-in-new size-3.5" aria-hidden="true" />
                        </ActionTipButton>
                      </Show>
                      <Show when={isRunningStatus(task.status)}>
                        <ActionTipButton
                          label={
                            canRun()
                              ? `Cancel delegated task ${task.agent}`
                              : (perms.deniedTitle(Capability.CapRun) ?? 'Cancel delegated task')
                          }
                          ariaLabel={`Cancel delegated task ${task.agent}`}
                          disabled={local.busy === true || cancellingTask() || !canRun()}
                          onClick={() => handleCancel(task)}
                        >
                          <span class="i-mdi-close size-3.5" aria-hidden="true" />
                        </ActionTipButton>
                      </Show>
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
