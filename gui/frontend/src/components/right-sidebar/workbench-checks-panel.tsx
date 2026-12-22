import { For, Show, createMemo, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { useAppContext } from '../../context/app-context';
import { MachineCiFlowsCard } from '../../features/flows/machine-ci-flows-card';
import { api } from '../../lib/api';
import { ensureProjectBoardForRepoDetailed } from '../../lib/canvas-project';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { useQueueStore } from '../../stores/queue-store';
import { cn } from '../../lib/utils';
import type { WorkbenchTab } from '../../stores/workbench-prefs';
import { createWorkbenchRead, WorkbenchWarning } from './workbench-checks-read';
import { Button } from '../ui/button';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { RowButton } from '../ui/row-button';
import { SectionLabel } from '../ui/section-label';
import { Spinner } from '../ui/spinner';
import {
  CHECK_MARKER_FILES,
  buildRepoTerminalChecks,
  type TerminalCheckCommand,
} from './workbench-checks-model';
import { useRemotePermissions } from '../../features/environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface WorkbenchChecksPanelProps {
  readonly repoPath: string | null;
  readonly onRunInTerminal: (title: string, command: string) => void;
  readonly onOpenDiffReview: () => void;
  readonly onOpenTab: (tab: WorkbenchTab) => void;
  readonly class?: string;
}

export function WorkbenchChecksPanel(props: WorkbenchChecksPanelProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'repoPath',
    'onRunInTerminal',
    'onOpenDiffReview',
    'onOpenTab',
    'class',
  ]);

  const [, appActions] = useAppContext();
  const queueStore = useQueueStore();

  const repo = (): string => (local.repoPath ?? '').trim();
  const scope = createMemo(() => repo() || null);
  const git = createWorkbenchRead('workbench-checks:git', scope, async (r) => {
    const result = await api.gitGetDiff(r, 'working', false);
    if (result.isErr()) throw result.error;
    return result.value;
  });
  const queue = createWorkbenchRead('workbench-checks:queue', scope, async (r, signal) => {
    const resolved = await ensureProjectBoardForRepoDetailed(r);
    if (!resolved.ok) throw new Error(resolved.error);
    const boardId = resolved.value?.boardId || null;
    if (boardId === null) return { boardId, jobs: [] };
    const result = await api.canvasListQueueJobs(boardId);
    if (result.isErr()) throw result.error;
    if (!signal.aborted && queueStore.state.boardId() === boardId)
      queueStore.actions.setJobs(result.value);
    return { boardId, jobs: result.value };
  });
  const markers = createWorkbenchRead('workbench-checks:markers', scope, async (r) => {
    const result = await api.existingRepoFiles(r, CHECK_MARKER_FILES);
    if (result.isErr()) throw result.error;
    return result.value;
  });
  const tasks = createWorkbenchRead('workbench-checks:tasks', scope, async (r) => {
    const result = await api.discoverRepoTasks(r);
    if (result.isErr()) throw result.error;
    return result.value.tasks;
  });
  const reads = [git, queue, markers, tasks];
  const loading = () => reads.some((read) => read.loading());
  const refreshAll = () => {
    for (const read of reads) read.refresh();
  };

  const actionMachine = createAsyncDecisionPreset<() => Promise<void>, boolean>({
    id: 'workbench-checks:action',
    run: async (task) => {
      await task();
      return true;
    },
  });

  const busyAction = (): boolean =>
    actionMachine.status() === 'loading' || actionMachine.status() === 'revalidating';
  const boardId = () => queue.data()?.boardId ?? null;
  const terminalChecks = createMemo((): readonly TerminalCheckCommand[] =>
    buildRepoTerminalChecks(markers.data() ?? [], tasks.data() ?? []),
  );

  const jobs = (): readonly CanvasQueueJob[] => {
    const bid = boardId();
    if (bid !== null && bid === queueStore.state.boardId()) {
      return queueStore.state.jobs();
    }
    return queue.data()?.jobs ?? [];
  };

  const queueCounts = createMemo(() => {
    let queued = 0;
    let running = 0;
    let done = 0;
    let failed = 0;
    let activeJob: CanvasQueueJob | null = null;
    for (const j of jobs()) {
      if (j.status === 'running') {
        running += 1;
        activeJob = j;
      } else if (j.status === 'queued') {
        queued += 1;
      } else if (j.status === 'done') {
        done += 1;
      } else if (j.status === 'failed' || j.status === 'error') {
        failed += 1;
      }
    }
    return { queued, running, done, failed, activeJob };
  });

  const handleEnqueue = (kind: 'build' | 'verify'): void => {
    const bId = boardId();
    const r = repo();
    if (bId === null || r === '' || busyAction()) {
      if (bId === null || r === '') {
        toast.error('No canvas board resolved for project');
      }
      return;
    }
    actionMachine.send({
      type: 'LOAD',
      input: async () => {
        const res = await api.canvasSchedulerEnqueue(bId, {
          RepoPath: r,
          ThoughtID: '',
          IssueID: '',
          Title: kind === 'verify' ? 'Verify workspace checks' : 'Build workspace queue',
          Kind: kind,
          Lane: 'sequential',
          Provider: '',
          Model: '',
          Status: 'queued',
          Position: jobs().length,
          RunID: '',
          DependsOnJobID: '',
          StepIndex: 0,
        });
        if (res.isErr()) {
          toast.error(res.error.message);
          return;
        }
        toast.success(`Enqueued ${kind} job`);
        refreshAll();
      },
    });
  };

  const handleRunQueue = (): void => {
    const bId = boardId();
    if (bId === null || busyAction()) {
      if (bId === null) {
        toast.error('No canvas board resolved for project');
      }
      return;
    }
    actionMachine.send({
      type: 'LOAD',
      input: async () => {
        const res = await api.canvasSchedulerStartBoard(bId);
        if (res.isErr()) {
          toast.error(res.error.message);
          return;
        }
        toast.success('Queue started');
        refreshAll();
      },
    });
  };

  return (
    <div class={cn('min-h-0 flex-1 overflow-y-auto bg-base p-2.5', local.class)}>
      <div class="flex flex-col gap-2.5">
        <div class="flex items-center justify-between gap-2">
          <SectionLabel>Workspace Checks</SectionLabel>
          <IconButton
            label="Refresh status"
            aria-label="Refresh status"
            onClick={() => refreshAll()}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
          >
            <Show
              when={loading()}
              fallback={<span class="i-mdi-refresh size-3.5" aria-hidden="true" />}
            >
              <Spinner size="sm" />
            </Show>
          </IconButton>
        </div>

        <Show
          when={repo() !== ''}
          fallback={
            <div class="rounded-card border border-card-line bg-card p-4 text-center text-meta">
              Open a project to inspect git state, queue checks, and quick commands.
            </div>
          }
        >
          <section class="flex flex-col gap-2 px-1 py-2">
            <span class="text-body-strong text-fg">Working tree</span>
            <div role="status" class="tnum flex min-h-7 flex-wrap items-center gap-2 text-body">
              <Show
                when={git.data()}
                fallback={
                  <Show when={git.loading()}>
                    <Spinner size="sm" />
                    Checking working tree…
                  </Show>
                }
              >
                {(snap) => (
                  <>
                    <span aria-hidden="true" class="i-mdi-source-branch size-4" />
                    <span>
                      {!snap().files?.length && !snap().truncated && !git.failed() && !git.loading()
                        ? 'Working tree clean'
                        : String(snap().files?.length ?? 0) + ' files'}
                    </span>
                    <span class="text-code text-success">+{snap().total_adds}</span>
                    <span class="text-code text-danger">−{snap().total_dels}</span>
                    <Show when={snap().truncated}>truncated</Show>
                    <Show when={git.loading()}>Updating…</Show>
                  </>
                )}
              </Show>
            </div>
            <Show when={git.failed()}>
              <WorkbenchWarning
                message={
                  git.data()
                    ? 'Last checked ' + git.checkedAt() + ' · Update failed'
                    : 'Git status unavailable · Changes are unknown'
                }
                action="Retry Git"
                retry={git.refresh}
              />
            </Show>
            <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
              <FastTip label="Inspect working tree diff" triggerClass="inline-flex shrink-0">
                <Button variant="outline" size="sm" onClick={() => local.onOpenTab('diff')}>
                  <span class="i-mdi-file-compare size-3.5" aria-hidden="true" />
                  <span>Inspect Diff</span>
                </Button>
              </FastTip>
              <FastTip label="Open fullscreen diff review" triggerClass="inline-flex shrink-0">
                <Button variant="ghost" size="sm" onClick={() => local.onOpenDiffReview()}>
                  <span class="i-mdi-fullscreen size-3.5" aria-hidden="true" />
                  <span>Review All</span>
                </Button>
              </FastTip>
            </div>
          </section>

          <section class="flex flex-col gap-2 px-1 py-2">
            <div class="flex items-center justify-between gap-2">
              <span class="text-body-strong text-fg">Build & Verify Queue</span>
              <Show when={boardId() !== null}>
                <div class="tnum flex flex-wrap items-center gap-1 text-meta">
                  <span>{queueCounts().running} run</span>
                  <span>·</span>
                  <span>{queueCounts().queued} queued</span>
                </div>
              </Show>
            </div>
            <Show when={queue.loading()}>
              <span class="text-meta">{queue.data() ? 'Updating queue…' : 'Checking queue…'}</span>
            </Show>
            <Show when={queue.failed()}>
              <WorkbenchWarning
                message={
                  queue.data()
                    ? 'Queue update failed · Last checked ' + queue.checkedAt()
                    : 'Queue unavailable'
                }
                action="Retry queue"
                retry={queue.refresh}
              />
            </Show>
            <Show when={queue.data()?.boardId === null && !queue.failed() && !queue.loading()}>
              <div>
                Queue needs a board{' '}
                <Show when={perms.can(Capability.CapEdit)}>
                  <Button size="sm" variant="outline" onClick={() => appActions.setScreen('graph')}>
                    Choose board
                  </Button>
                </Show>
              </div>
            </Show>

            <Show when={queueCounts().activeJob}>
              {(active) => (
                <div class="flex items-center gap-1.5 rounded-control bg-panel/60 px-2 py-1 text-meta">
                  <Spinner size="sm" class="shrink-0 text-accent" />
                  <TruncateTooltip
                    title={active().title || active().kind}
                    triggerClass="min-w-0 flex-1 truncate text-fg"
                  >
                    {active().title || active().kind}
                  </TruncateTooltip>
                </div>
              )}
            </Show>

            <div class="flex flex-wrap items-center gap-1.5">
              <FastTip
                label="Enqueue a build job"
                disabled={busyAction() || boardId() === null}
                triggerClass="inline-flex shrink-0"
              >
                <Button
                  variant="outline"
                  size="sm"
                  disabled={busyAction() || boardId() === null}
                  onClick={() => handleEnqueue('build')}
                >
                  <span class="i-mdi-hammer-wrench size-3.5" aria-hidden="true" />
                  <span>Enqueue Build</span>
                </Button>
              </FastTip>
              <FastTip
                label="Enqueue a verify job"
                disabled={busyAction() || boardId() === null}
                triggerClass="inline-flex shrink-0"
              >
                <Button
                  variant="outline"
                  size="sm"
                  disabled={busyAction() || boardId() === null}
                  onClick={() => handleEnqueue('verify')}
                >
                  <span class="i-mdi-check-decagram-outline size-3.5" aria-hidden="true" />
                  <span>Enqueue Verify</span>
                </Button>
              </FastTip>
              <FastTip
                label="Run queued jobs"
                disabled={busyAction() || boardId() === null || queueCounts().queued === 0}
                triggerClass="inline-flex shrink-0"
              >
                <Button
                  variant="primary"
                  size="sm"
                  disabled={
                    busyAction() ||
                    boardId() === null ||
                    queueCounts().queued === 0 ||
                    !perms.can(Capability.CapRun)
                  }
                  title={perms.deniedTitle(Capability.CapRun)}
                  onClick={() => handleRunQueue()}
                >
                  <span class="i-mdi-play size-3.5" aria-hidden="true" />
                  <span>Run</span>
                </Button>
              </FastTip>
            </div>
          </section>

          <MachineCiFlowsCard repoPath={repo()} onOpenFlows={() => appActions.setScreen('flows')} />

          <section class="flex flex-col gap-1.5 px-1 py-2">
            <div class="flex items-center justify-between gap-2">
              <span class="text-body-strong text-fg">Run in Terminal</span>
              <FastTip label="Open terminal tab" triggerClass="inline-flex shrink-0">
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => local.onOpenTab('terminal')}
                  class="h-auto border-transparent px-1 text-accent-text hover:bg-transparent hover:underline"
                >
                  Open Shell
                </Button>
              </FastTip>
            </div>
            <Show when={tasks.loading() || markers.loading()}>
              <span class="text-meta">Discovering commands…</span>
            </Show>
            <Show when={tasks.failed() || markers.failed()}>
              <WorkbenchWarning
                message="Some commands may be missing or out of date"
                action="Retry discovery"
                retry={() => {
                  if (tasks.failed()) tasks.refresh();
                  if (markers.failed()) markers.refresh();
                }}
              />
            </Show>
            <div class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,11rem),1fr))] gap-1.5">
              <For each={terminalChecks()}>
                {(item) => (
                  <FastTip label={item.command} triggerClass="flex min-w-0 flex-1">
                    <RowButton
                      onClick={() => local.onRunInTerminal(item.title, item.command)}
                      class="w-full min-w-0 flex-1 gap-2 bg-panel/50 px-2 py-1.5 text-body text-fg hover:bg-panel"
                    >
                      <span
                        class={cn(item.icon, 'size-3.5 shrink-0 text-muted')}
                        aria-hidden="true"
                      />
                      <span class="min-w-0 flex-1 truncate">{item.label}</span>
                    </RowButton>
                  </FastTip>
                )}
              </For>
            </div>
          </section>
        </Show>
      </div>
    </div>
  );
}
