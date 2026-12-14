/* oxlint-disable eslint/max-lines -- CanvasSwarmPanel owns board summary, run/job rows, delegates and inline steer controls in one panel component. */
import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  on,
  splitProps,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { StatusDot } from '../../components/ui/status-dot';
import { api } from '../../lib/api';
import { runStatusTone, toneBadgeVariant } from '../../lib/status-tone';
import type { CanvasThought, DelegatedTask } from '../../types/canvas';
import {
  swarmStatus,
  type BoardSwarmOverview,
  type BoardSwarmRun,
  type SwarmTarget,
} from './graph-swarm-links';
import { SwarmRunMenu } from './swarm-run-menu';

export interface CanvasSwarmPanelProps {
  readonly boardId: string;
  readonly overview: BoardSwarmOverview;
  readonly selectedThought?: CanvasThought | null;
  readonly thoughtsById?: ReadonlyMap<string, CanvasThought>;
  readonly swarmTargets?: readonly SwarmTarget[];
  readonly focusThoughtId?: string | null;
  readonly onFocusThought: (thoughtId: string) => void;
  readonly onOpenThread: (sessionId: string, thoughtId?: string) => void;
  readonly onRunWithSwarm?: (thoughtId: string, agentRef: string) => void;
  readonly onClearFocus?: () => void;
  readonly onCancelDelegate?: (task: DelegatedTask) => void | Promise<void>;
  readonly onCancelJob?: (job: CanvasQueueJob) => void | Promise<void>;
  readonly onSteerSession?: (sessionId: string, message: string) => void | Promise<void>;
  readonly onBoardMutated?: () => void;
}

function runPriority(run: BoardSwarmRun): number {
  if (run.activeCount > 0) return 0;
  if (run.failedCount > 0) return 1;
  if (run.queuedCount > 0) return 2;
  return 3;
}

function delegatePriority(task: DelegatedTask): number {
  const status = swarmStatus(task.status);
  if (status === 'running') return 0;
  if (status === 'failed') return 1;
  if (status === 'queued') return 2;
  return 3;
}

function runStatus(run: BoardSwarmRun): string {
  if (run.activeCount > 0) return 'running';
  if (run.failedCount > 0) return 'failed';
  if (run.queuedCount > 0) return 'queued';
  return 'done';
}

function runStatusLabel(run: BoardSwarmRun): string {
  if (run.failedCount > 0) return `${String(run.failedCount)} failed`;
  if (run.activeCount > 0) return `${String(run.activeCount)} active`;
  if (run.queuedCount > 0) return `${String(run.queuedCount)} queued`;
  return `${String(run.doneCount)} done`;
}

function runCountsDetail(run: BoardSwarmRun): string {
  const parts: string[] = [];
  if (run.activeCount > 0) parts.push(`${String(run.activeCount)} working`);
  if (run.queuedCount > 0) parts.push(`${String(run.queuedCount)} queued`);
  if (run.failedCount > 0) parts.push(`${String(run.failedCount)} failed`);
  if (run.doneCount > 0) parts.push(`${String(run.doneCount)} done`);
  return parts.join(' · ');
}

function runLabel(run: BoardSwarmRun): string {
  const name = (run.squadName ?? '').trim();
  if (name !== '') return name;
  const slug = (run.squadSlug ?? '').trim();
  if (slug !== '') return slug;
  const squadId = (run.squadId ?? '').trim();
  if (squadId !== '') return `Squad ${squadId}`;
  const parent = (run.parentSessionId ?? '').trim();
  if (parent !== '') return `Session ${parent.slice(0, 8)}`;
  return 'Swarm run';
}

/**
 * Board-level Swarm workbench: live run/delegate summary, per-item Focus/Thread/
 * Steer/Cancel actions, and a quick launch action for the selected node.
 */
export function CanvasSwarmPanel(props: CanvasSwarmPanelProps): JSX.Element {
  const [local] = splitProps(props, [
    'boardId',
    'overview',
    'selectedThought',
    'thoughtsById',
    'swarmTargets',
    'focusThoughtId',
    'onFocusThought',
    'onOpenThread',
    'onRunWithSwarm',
    'onClearFocus',
    'onCancelDelegate',
    'onCancelJob',
    'onSteerSession',
    'onBoardMutated',
  ]);
  const [steerKey, setSteerKey] = createSignal<string | null>(null);
  const [steerText, setSteerText] = createSignal('');
  const [pending, setPending] = createSignal<ReadonlySet<string>>(new Set());
  const closeSteer = (): void => {
    setSteerKey(null);
    setSteerText('');
  };
  createEffect(
    on(
      () => local.boardId,
      () => {
        closeSteer();
      },
    ),
  );

  const isPending = (key: string): boolean => pending().has(key);
  const setBusy = (key: string, busy: boolean): void => {
    setPending((prev) => {
      const next = new Set(prev);
      if (busy) {
        next.add(key);
      } else {
        next.delete(key);
      }
      return next;
    });
  };

  const delegateThoughtMap = createMemo((): ReadonlyMap<string, string> => {
    const map = new Map<string, string>();
    for (const run of local.overview.runs) {
      const thoughtId = (run.thoughtId ?? '').trim();
      if (thoughtId === '') continue;
      for (const task of run.delegates) {
        map.set(task.id, thoughtId);
      }
    }
    return map;
  });

  const orderedRuns = createMemo((): readonly BoardSwarmRun[] => {
    const focus = (local.focusThoughtId ?? '').trim();
    const filtered =
      focus === ''
        ? local.overview.runs
        : local.overview.runs.filter((run) => (run.thoughtId ?? '') === focus);
    return filtered.toSorted((a, b) => {
      const byPriority = runPriority(a) - runPriority(b);
      if (byPriority !== 0) return byPriority;
      const byRecency = b.updatedAt.localeCompare(a.updatedAt);
      return byRecency !== 0 ? byRecency : a.id.localeCompare(b.id);
    });
  });

  const orderedDelegates = createMemo((): readonly DelegatedTask[] => {
    const focus = (local.focusThoughtId ?? '').trim();
    const thoughtMap = delegateThoughtMap();
    const filtered =
      focus === ''
        ? local.overview.delegates
        : local.overview.delegates.filter((task) => thoughtMap.get(task.id) === focus);
    return filtered.toSorted((a, b) => {
      const byPriority = delegatePriority(a) - delegatePriority(b);
      if (byPriority !== 0) return byPriority;
      const byRecency = (b.updated_at ?? '').localeCompare(a.updated_at ?? '');
      return byRecency !== 0 ? byRecency : a.id.localeCompare(b.id);
    });
  });

  const thoughtLabel = (id: string | undefined): string => {
    const clean = (id ?? '').trim();
    if (clean === '') return '';
    const thought = local.thoughtsById?.get(clean);
    return thought !== undefined && thought.title.trim() !== '' ? thought.title : clean;
  };

  const selectedTitle = (): string => {
    const thought = local.selectedThought;
    if (thought === undefined || thought === null) return '';
    return thought.title.trim() !== '' ? thought.title : thought.id;
  };

  const runAction = async (
    key: string,
    action: () => Promise<string | null>,
    okMessage: string,
  ): Promise<boolean> => {
    if (isPending(key)) return false;
    setBusy(key, true);
    try {
      const error = await action();
      if (error !== null) {
        toast.error(error);
        return false;
      }
      toast.success(okMessage);
      local.onBoardMutated?.();
      return true;
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
      return false;
    } finally {
      setBusy(key, false);
    }
  };

  const cancelDelegate = (task: DelegatedTask, label: string): void => {
    const key = `cancel:delegate:${task.id}`;
    const onCancelDelegate = local.onCancelDelegate;
    const boardId = local.boardId;
    void runAction(
      key,
      async () => {
        if (onCancelDelegate !== undefined) {
          await onCancelDelegate(task);
          return null;
        }
        const res = await api.cancelChatDelegate(boardId, task.id);
        return res.isOk() ? null : `Cancel failed: ${res.error.message}`;
      },
      `Canceled ${label}`,
    );
  };

  const cancelJob = (job: CanvasQueueJob, label: string): void => {
    const key = `cancel:job:${job.id}`;
    const onCancelJob = local.onCancelJob;
    void runAction(
      key,
      async () => {
        if (onCancelJob !== undefined) {
          await onCancelJob(job);
          return null;
        }
        const res = await api.canvasSchedulerCancelJob(job.id);
        return res.isOk() ? null : `Cancel failed: ${res.error.message}`;
      },
      `Canceled ${label}`,
    );
  };

  const submitSteer = (key: string, sessionId: string): void => {
    const text = steerText().trim();
    if (text === '' || sessionId === '') return;
    const pendingKey = `steer:${key}`;
    const onSteerSession = local.onSteerSession;
    void runAction(
      pendingKey,
      async () => {
        if (onSteerSession !== undefined) {
          await onSteerSession(sessionId, text);
          return null;
        }
        const res = await api.canvasChatSteerDirect(sessionId, text, '[]');
        return res.isOk() ? null : `Steer failed: ${res.error.message}`;
      },
      'Steer sent',
    ).then((ok) => {
      if (ok && steerKey() === key) {
        setSteerKey(null);
        setSteerText('');
      }
    });
  };

  const steerForm = (key: string, label: string, sessionId: string): JSX.Element => (
    <div class="flex items-center gap-1 pl-6">
      <Input
        value={steerText()}
        onInput={(event) => setSteerText(event.currentTarget.value)}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault();
            submitSteer(key, sessionId);
          }
          if (event.key === 'Escape') {
            closeSteer();
          }
        }}
        placeholder={`Steer ${label}…`}
        aria-label={`Steer message for ${label}`}
        disabled={isPending(`steer:${key}`)}
        size="sm"
        contextMenu="none"
        class="h-7 flex-1 text-meta"
      />
      <Button
        size="sm"
        variant="primary"
        disabled={steerText().trim() === '' || sessionId === '' || isPending(`steer:${key}`)}
        onClick={() => submitSteer(key, sessionId)}
        class="h-7 px-2 text-meta"
      >
        Send
      </Button>
      <IconButton
        label="Close steer input"
        icon="i-mdi-close"
        size="sm"
        tooltip={false}
        onClick={closeSteer}
        class="size-7"
      />
    </div>
  );

  return (
    <div
      data-testid="canvas-swarm-panel"
      class="flex h-full min-h-0 flex-col overflow-hidden bg-base text-fg"
    >
      <div class="flex shrink-0 flex-col gap-2 border-b border-line px-3 py-2">
        <div class="flex flex-wrap items-center gap-2">
          <span
            class="i-mdi-account-group-outline size-4 shrink-0 text-purple"
            aria-hidden="true"
          />
          <span class="text-body-strong text-fg">Swarm board</span>
          <Show when={local.focusThoughtId}>
            {(id) => (
              <span class="inline-flex min-w-0 items-center gap-1 rounded-pill border border-purple/40 bg-purple-bg px-1.5 py-px text-dense text-purple">
                <span class="i-mdi-crosshairs-gps size-3 shrink-0" aria-hidden="true" />
                <span class="max-w-28 truncate">Focused: {thoughtLabel(id())}</span>
                <Show when={local.onClearFocus !== undefined}>
                  <IconButton
                    label="Clear swarm focus"
                    icon="i-mdi-close"
                    size="sm"
                    tooltip={false}
                    class="size-5"
                    onClick={() => local.onClearFocus?.()}
                  />
                </Show>
              </span>
            )}
          </Show>
          <Show
            when={
              local.selectedThought !== undefined &&
              local.selectedThought !== null &&
              (local.swarmTargets?.length ?? 0) > 0 &&
              local.onRunWithSwarm !== undefined
            }
          >
            <div class="ml-auto flex items-center gap-1">
              <SwarmRunMenu
                targets={local.swarmTargets ?? []}
                onRunWithSwarm={(agentRef) => {
                  const thought = local.selectedThought;
                  if (thought !== undefined && thought !== null) {
                    local.onRunWithSwarm?.(thought.id, agentRef);
                  }
                }}
                label="Run on node"
                triggerClass="h-7 px-2 text-meta"
              />
            </div>
          </Show>
        </div>
        <div class="flex flex-wrap items-center gap-1.5">
          <Badge variant={toneBadgeVariant(runStatusTone('running'))} dot>
            {local.overview.activeWorkersCount} active
          </Badge>
          <Badge variant={toneBadgeVariant(runStatusTone('queued'))} dot>
            {local.overview.queuedCount} queued
          </Badge>
          <Badge variant={toneBadgeVariant(runStatusTone('failed'))} dot>
            {local.overview.failedCount} failed
          </Badge>
          <Badge variant="purple" dot>
            {local.overview.activeSquadsCount} squads
          </Badge>
          <Show when={local.selectedThought}>
            {(thought) => (
              <span class="min-w-0 flex-1 truncate text-meta text-muted">
                Node: {thought().title.trim() !== '' ? thought().title : thought().id}
              </span>
            )}
          </Show>
        </div>
      </div>

      <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-3 py-2">
        <Show when={orderedRuns().length === 0 && orderedDelegates().length === 0}>
          <EmptyState
            variant="compact"
            icon="i-mdi-account-group-outline"
            title="No swarm runs yet"
            hint={
              selectedTitle() !== ''
                ? `Run ${selectedTitle()} with a squad or agent from the header.`
                : 'Select a node, then run it with a squad or agent.'
            }
          />
        </Show>

        <Show when={orderedRuns().length > 0}>
          <section aria-label="Swarm runs" class="flex flex-col gap-2">
            <For each={orderedRuns()}>
              {(run) => {
                const label = runLabel(run);
                const latest = (): (typeof run.activity)[number] | undefined =>
                  run.activity.length > 0 ? run.activity[run.activity.length - 1] : undefined;
                return (
                  <section class="flex flex-col gap-1.5 border-b border-line/60 pb-2 last:border-b-0">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span
                        class="i-mdi-account-group-outline size-3.5 shrink-0 text-purple"
                        aria-hidden="true"
                      />
                      <span class="min-w-0 flex-1 truncate text-body-strong text-fg">{label}</span>
                      <Badge variant={toneBadgeVariant(runStatusTone(runStatus(run)))} dot>
                        {runStatusLabel(run)}
                      </Badge>
                      <Show when={run.thoughtId}>
                        {(thoughtId) => (
                          <IconButton
                            label={`Focus ${label}`}
                            icon="i-mdi-crosshairs-gps"
                            size="sm"
                            class="size-7"
                            onClick={() => local.onFocusThought(thoughtId())}
                          />
                        )}
                      </Show>
                      <Show when={run.parentSessionId}>
                        {(sessionId) => (
                          <IconButton
                            label={`Open thread for ${label}`}
                            icon="i-mdi-forum-outline"
                            size="sm"
                            class="size-7"
                            onClick={() => local.onOpenThread(sessionId(), run.thoughtId)}
                          />
                        )}
                      </Show>
                    </div>
                    <div class="flex flex-wrap items-center gap-1.5 text-meta">
                      <Show when={run.thoughtId}>
                        {(thoughtId) => <span class="truncate">{thoughtLabel(thoughtId())}</span>}
                      </Show>
                      <Show when={runCountsDetail(run) !== ''}>
                        <span class="truncate">{runCountsDetail(run)}</span>
                      </Show>
                    </div>
                    <Show when={latest()}>
                      {(activity) => (
                        <div class="text-meta text-muted">
                          <span class="font-medium capitalize">
                            {activity().verdict.trim() !== '' ? activity().verdict : 'activity'}
                          </span>
                          <Show when={activity().reason.trim() !== ''}>
                            <span> · {activity().reason}</span>
                          </Show>
                        </div>
                      )}
                    </Show>
                    <For each={run.jobs}>
                      {(job) => {
                        const member = () => run.members.find((item) => item.jobId === job.id);
                        const jobLabel = (): string =>
                          member()?.name || job.agent || job.title || job.id;
                        const jobStatus = (): string => member()?.status ?? swarmStatus(job.status);
                        const openSessionId = (): string =>
                          member()?.sessionId ||
                          (job.session_id ?? '').trim() ||
                          (job.origin_session_id ?? '').trim();
                        const steerSessionId = (): string => (job.session_id ?? '').trim();
                        const branch = (): string => member()?.worktreeBranch ?? '';
                        const key = `job:${job.id}`;
                        const canSteer = (): boolean =>
                          jobStatus() === 'running' && steerSessionId() !== '';
                        const canCancel = (): boolean =>
                          jobStatus() === 'running' || jobStatus() === 'queued';
                        return (
                          <div class="flex flex-col gap-1 rounded-control bg-fg/4 px-2 py-1.5">
                            <div class="flex items-center gap-1.5">
                              <StatusDot
                                tone={runStatusTone(jobStatus())}
                                pulse={jobStatus() === 'running'}
                              />
                              <div class="min-w-0 flex-1">
                                <div class="flex min-w-0 items-center gap-1.5">
                                  <span class="truncate text-body-strong text-fg">
                                    {jobLabel()}
                                  </span>
                                  <Badge variant={toneBadgeVariant(runStatusTone(jobStatus()))}>
                                    {jobStatus()}
                                  </Badge>
                                </div>
                                <Show when={(member()?.summary ?? job.title).trim() !== ''}>
                                  <div class="truncate text-meta">
                                    {member()?.summary || job.title}
                                  </div>
                                </Show>
                                <Show when={branch().trim() !== ''}>
                                  <div class="truncate font-mono text-meta">· {branch()}</div>
                                </Show>
                              </div>
                              <Show when={run.thoughtId}>
                                {(thoughtId) => (
                                  <IconButton
                                    label={`Focus ${jobLabel()}`}
                                    icon="i-mdi-crosshairs-gps"
                                    size="sm"
                                    class="size-7"
                                    onClick={() => local.onFocusThought(thoughtId())}
                                  />
                                )}
                              </Show>
                              <Show when={openSessionId() !== ''}>
                                <IconButton
                                  label={`Open thread for ${jobLabel()}`}
                                  icon="i-mdi-forum-outline"
                                  size="sm"
                                  class="size-7"
                                  onClick={() => local.onOpenThread(openSessionId(), run.thoughtId)}
                                />
                              </Show>
                              <Show when={canSteer()}>
                                <IconButton
                                  label={`Steer ${jobLabel()}`}
                                  icon="i-mdi-send-outline"
                                  size="sm"
                                  class="size-7"
                                  onClick={() => {
                                    setSteerText('');
                                    setSteerKey(key);
                                  }}
                                />
                              </Show>
                              <Show when={canCancel()}>
                                <IconButton
                                  label={`Cancel ${jobLabel()}`}
                                  icon="i-mdi-cancel"
                                  size="sm"
                                  variant="danger"
                                  class="size-7"
                                  disabled={isPending(`cancel:job:${job.id}`)}
                                  onClick={() => cancelJob(job, jobLabel())}
                                />
                              </Show>
                            </div>
                            <Show when={steerKey() === key}>
                              {steerForm(key, jobLabel(), steerSessionId())}
                            </Show>
                          </div>
                        );
                      }}
                    </For>
                  </section>
                );
              }}
            </For>
          </section>
        </Show>

        <Show when={orderedDelegates().length > 0}>
          <section aria-label="Delegated tasks" class="flex flex-col gap-2">
            <div class="flex items-center gap-1.5 text-label">
              <span class="i-mdi-account-arrow-right-outline size-3.5" aria-hidden="true" />
              Delegated tasks
            </div>
            <For each={orderedDelegates()}>
              {(task) => {
                const label = (): string => task.agent.trim() || task.id;
                const status = (): string => swarmStatus(task.status);
                const openSessionId = (): string =>
                  (task.child_session_id ?? '').trim() || (task.parent_session_id ?? '').trim();
                const steerSessionId = (): string => (task.child_session_id ?? '').trim();
                const thoughtId = (): string | undefined => delegateThoughtMap().get(task.id);
                const activityText = (): string =>
                  (task.summary ?? '').trim() || (task.error_text ?? '').trim();
                const key = `delegate:${task.id}`;
                const canSteer = (): boolean => status() === 'running' && steerSessionId() !== '';
                const canCancel = (): boolean => status() === 'running' || status() === 'queued';
                return (
                  <div class="flex flex-col gap-1 rounded-control bg-fg/4 px-2 py-1.5">
                    <div class="flex items-center gap-1.5">
                      <StatusDot tone={runStatusTone(status())} pulse={status() === 'running'} />
                      <div class="min-w-0 flex-1">
                        <div class="flex min-w-0 items-center gap-1.5">
                          <span class="truncate text-body-strong text-fg">{label()}</span>
                          <Badge variant={toneBadgeVariant(runStatusTone(status()))}>
                            {status()}
                          </Badge>
                        </div>
                        <Show when={activityText() !== ''}>
                          <div class="truncate text-meta">{activityText()}</div>
                        </Show>
                        <Show when={(task.worktree_branch ?? '').trim() !== ''}>
                          <div class="truncate font-mono text-meta">· {task.worktree_branch}</div>
                        </Show>
                        <Show when={thoughtId() !== undefined}>
                          <div class="truncate text-meta">{thoughtLabel(thoughtId())}</div>
                        </Show>
                      </div>
                      <Show when={thoughtId() !== undefined}>
                        <IconButton
                          label={`Focus ${label()}`}
                          icon="i-mdi-crosshairs-gps"
                          size="sm"
                          class="size-7"
                          onClick={() => {
                            const id = thoughtId();
                            if (id !== undefined) local.onFocusThought(id);
                          }}
                        />
                      </Show>
                      <Show when={openSessionId() !== ''}>
                        <IconButton
                          label={`Open thread for ${label()}`}
                          icon="i-mdi-forum-outline"
                          size="sm"
                          class="size-7"
                          onClick={() => local.onOpenThread(openSessionId(), thoughtId())}
                        />
                      </Show>
                      <Show when={canSteer()}>
                        <IconButton
                          label={`Steer ${label()}`}
                          icon="i-mdi-send-outline"
                          size="sm"
                          class="size-7"
                          onClick={() => {
                            setSteerText('');
                            setSteerKey(key);
                          }}
                        />
                      </Show>
                      <Show when={canCancel()}>
                        <IconButton
                          label={`Cancel ${label()}`}
                          icon="i-mdi-cancel"
                          size="sm"
                          variant="danger"
                          class="size-7"
                          disabled={isPending(`cancel:delegate:${task.id}`)}
                          onClick={() => cancelDelegate(task, label())}
                        />
                      </Show>
                    </div>
                    <Show when={steerKey() === key}>
                      {steerForm(key, label(), steerSessionId())}
                    </Show>
                  </div>
                );
              }}
            </For>
          </section>
        </Show>
      </div>
    </div>
  );
}
