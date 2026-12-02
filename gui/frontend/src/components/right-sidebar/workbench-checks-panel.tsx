import { For, Show, createEffect, createMemo, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type {
  CanvasQueueJob,
  GitDiffSnapshot,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { useAppContext } from '../../context/app-context';
import { MachineCiFlowsCard } from '../../features/flows/machine-ci-flows-card';
import { api } from '../../lib/api';
import { ensureProjectBoardForRepo } from '../../lib/canvas-project';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { useQueueStore } from '../../stores/queue-store';
import { cn } from '../../lib/utils';
import type { WorkbenchTab } from '../../stores/workbench-prefs';
import { Badge } from '../ui/badge';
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

  interface ChecksSnap {
    readonly boardId: string | null;
    readonly jobs: readonly CanvasQueueJob[];
    readonly gitSnap: GitDiffSnapshot | null;
    readonly terminalChecks: readonly TerminalCheckCommand[];
  }

  const checksMachine = createAsyncDecisionPreset<string, ChecksSnap>({
    id: 'workbench-checks:load',
    run: async (targetRepo, signal) => {
      const [diffRes, resolved, markerRes, taskRes] = await Promise.all([
        api.gitGetDiff(targetRepo, 'working', false),
        ensureProjectBoardForRepo(targetRepo).catch(() => null),
        api.existingRepoFiles(targetRepo, CHECK_MARKER_FILES),
        api.discoverRepoTasks(targetRepo),
      ]);
      const gitSnap = diffRes.isOk() ? diffRes.value : null;
      const terminalChecks = buildRepoTerminalChecks(
        markerRes.isOk() ? markerRes.value : [],
        taskRes.isOk() ? taskRes.value.tasks : [],
      );
      if (resolved === null) {
        return { boardId: null, jobs: [], gitSnap, terminalChecks };
      }
      const jobsRes = await api.canvasListQueueJobs(resolved.boardId);
      const nextJobs = jobsRes.isOk() ? jobsRes.value : [];
      if (!signal.aborted && jobsRes.isOk() && queueStore.state.boardId() === resolved.boardId) {
        queueStore.actions.setJobs(jobsRes.value);
      }
      return { boardId: resolved.boardId, jobs: nextJobs, gitSnap, terminalChecks };
    },
  });

  const actionMachine = createAsyncDecisionPreset<() => Promise<void>, boolean>({
    id: 'workbench-checks:action',
    run: async (task) => {
      await task();
      return true;
    },
  });

  const loading = (): boolean =>
    checksMachine.status() === 'loading' || checksMachine.status() === 'revalidating';
  const busyAction = (): boolean =>
    actionMachine.status() === 'loading' || actionMachine.status() === 'revalidating';
  const boardId = (): string | null => checksMachine.context().data?.boardId ?? null;
  const gitSnap = (): GitDiffSnapshot | null => checksMachine.context().data?.gitSnap ?? null;
  const terminalChecks = (): readonly TerminalCheckCommand[] =>
    checksMachine.context().data?.terminalChecks ?? buildRepoTerminalChecks([]);

  const jobs = (): readonly CanvasQueueJob[] => {
    const bid = boardId();
    if (bid !== null && bid === queueStore.state.boardId()) {
      return queueStore.state.jobs();
    }
    return checksMachine.context().data?.jobs ?? [];
  };

  const repo = (): string => (local.repoPath ?? '').trim();

  const refreshAll = async (): Promise<void> => {
    const r = repo();
    if (r === '') {
      checksMachine.send({ type: 'RESET' });
      return;
    }
    checksMachine.send({ type: 'LOAD', input: r });
    await checksMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  createEffect(() => {
    void repo();
    void refreshAll();
  });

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
        void refreshAll();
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
        void refreshAll();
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
            onClick={() => void refreshAll()}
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
          <section class="flex flex-col gap-2 rounded-card border border-card-line bg-card p-2.5">
            <div class="flex items-center justify-between gap-2">
              <span class="text-body-strong text-fg">Working Tree Diff</span>
              <Badge
                variant={(gitSnap()?.files?.length ?? 0) > 0 ? 'info' : 'neutral'}
                class="tnum"
              >
                {gitSnap()?.files?.length ?? 0} files
              </Badge>
            </div>
            <div class="tnum flex items-center gap-3 text-code text-muted">
              <span class="text-success">+{gitSnap()?.total_adds ?? 0}</span>
              <span class="text-danger">-{gitSnap()?.total_dels ?? 0}</span>
              <Show when={gitSnap()?.truncated}>
                <span class="text-warning">truncated</span>
              </Show>
            </div>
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

          <section class="flex flex-col gap-2 rounded-card border border-card-line bg-card p-2.5">
            <div class="flex items-center justify-between gap-2">
              <span class="text-body-strong text-fg">Build & Verify Queue</span>
              <div class="tnum flex items-center gap-1 text-meta">
                <span>{queueCounts().running} run</span>
                <span>·</span>
                <span>{queueCounts().queued} queued</span>
              </div>
            </div>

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

          <section class="flex flex-col gap-1.5 rounded-card border border-card-line bg-card p-2.5">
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
            <div class="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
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
