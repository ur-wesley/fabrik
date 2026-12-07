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
import { ActionTipButton } from '../ui/action-tooltip';
import { Badge } from '../ui/badge';
import { TruncateTip } from '../ui/action-tooltip';
import { StatusDot } from '../ui/status-dot';

export interface DelegatedThreadCardProps {
  readonly boardId: string;
  readonly parentSessionId: string;
  /** Controlled tasks (unit tests / Wave 5B-2 previews). Unset to load + subscribe live. */
  readonly tasks?: readonly DelegatedTask[];
  readonly busy?: boolean;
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
    'onInspect',
    'onCancelled',
  ]);
  const perms = useRemotePermissions();
  const canRun = (): boolean => perms.can(Capability.CapRun);
  const controlled = (): boolean => local.tasks !== undefined;
  const [fetched, setFetched] = createSignal<readonly DelegatedTask[] | null>(null);
  const [cancelling, setCancelling] = createSignal<ReadonlySet<string>>(new Set());

  const reload = async (bid: string, sid: string): Promise<void> => {
    if (bid === '' || sid === '') {
      return;
    }
    const result = await api.listChatDelegates(bid, sid);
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
        class="flex flex-col gap-1.5 rounded-card border border-card-line bg-card p-2.5 text-card-fg"
      >
        <div class="flex items-center gap-2">
          <span
            class="i-mdi-account-group-outline size-4 shrink-0 text-purple"
            aria-hidden="true"
          />
          <span class="min-w-0 flex-1 truncate text-meta font-semibold text-fg">
            Delegated subagents
          </span>
          <Show when={runningCount() > 0}>
            <Badge variant="info" dot>
              {runningCount()} running
            </Badge>
          </Show>
        </div>
        <ul class="flex flex-col divide-y divide-line/60">
          <For each={tasks()}>
            {(task) => {
              const isolated = (): boolean => task.isolation.trim().toLowerCase() === 'worktree';
              const providerLabel = (): string => {
                const provider = task.provider.trim();
                const model = task.model.trim();
                if (provider === '' && model === '') {
                  return 'subagent';
                }
                return model !== '' ? `${provider} · ${model}` : provider;
              };
              const cancellingTask = (): boolean => cancelling().has(task.id);
              return (
                <li class="flex items-center gap-1.5 py-1">
                  <StatusDot
                    tone={runStatusTone(task.status)}
                    pulse={isRunningStatus(task.status)}
                  />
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
      </div>
    </Show>
  );
}
