import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Capability } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { api } from '../../../lib/api';
import { cn } from '../../../lib/utils';
import type { CanvasACPSession } from '../../../types/canvas';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { RowButton } from '../../../components/ui/row-button';
import { SectionLabel } from '../../../components/ui/section-label';
import { useRemotePermissions } from '../../environments/use-remote-permissions';
import type { ThreadBuildState } from '../build-flow/build-flow-model';
import { formatTokens } from '../chat-center-helpers';

export interface ChatContextBuildsProps {
  readonly state: ThreadBuildState;
  readonly boardId: string | null;
  readonly sessionId: string | null;
  readonly autoContinue?: boolean;
  readonly onOpenJob: (jobId: string) => void;
  readonly onRetry: () => void;
  readonly onRefresh?: () => void;
  readonly onAutoContinueChange?: (session: CanvasACPSession) => void;
}

/** Last N non-empty lines of a job log for the expandable tail. */
export function takeLogTail(log: string, maxLines = 15): readonly string[] {
  const lines = log.split('\n');
  const tail = lines.slice(Math.max(0, lines.length - maxLines));
  let end = tail.length;
  while (end > 0 && (tail[end - 1] ?? '').trim() === '') {
    end -= 1;
  }
  return tail.slice(0, end);
}

function newestFirst(a: CanvasQueueJob, b: CanvasQueueJob): number {
  if (a.created_at === b.created_at) {
    return 0;
  }
  return a.created_at > b.created_at ? -1 : 1;
}

function isRunningStatus(status: string): boolean {
  return status.trim().toLowerCase() === 'running';
}

export function ChatContextBuilds(props: ChatContextBuildsProps): JSX.Element {
  const [local] = splitProps(props, [
    'state',
    'boardId',
    'sessionId',
    'autoContinue',
    'onOpenJob',
    'onRetry',
    'onRefresh',
    'onAutoContinueChange',
  ]);
  const perms = useRemotePermissions();
  const canRun = (): boolean => perms.can(Capability.CapRun);
  const canChat = (): boolean => perms.can(Capability.CapChat);

  const [paused, setPaused] = createSignal(false);
  const [busy, setBusy] = createSignal(false);
  const [expandedId, setExpandedId] = createSignal<string | null>(null);

  const boardId = (): string => (local.boardId ?? '').trim();

  const refreshBoardState = (bid: string): void => {
    if (bid === '') {
      return;
    }
    void api.canvasSchedulerGetBoardState(bid).then((res) => {
      if (res.isOk()) {
        setPaused(res.value.paused);
      }
    });
  };

  createEffect(() => {
    refreshBoardState(boardId());
  });

  const sortedJobs = createMemo(() => local.state.jobs.toSorted(newestFirst));
  const runningJobs = createMemo(() => sortedJobs().filter((job) => isRunningStatus(job.status)));

  const handlePause = (): void => {
    const bid = boardId();
    const notify = local.onRefresh;
    if (bid === '' || busy() || !canRun()) {
      return;
    }
    setBusy(true);
    void api.canvasSchedulerPauseBoard(bid).then((res) => {
      setBusy(false);
      if (!res.isOk()) {
        toast.error(`Pause failed: ${res.error.message}`);
        return;
      }
      setPaused(true);
      notify?.();
    });
  };

  const handleResume = (): void => {
    const bid = boardId();
    const notify = local.onRefresh;
    if (bid === '' || busy() || !canRun()) {
      return;
    }
    setBusy(true);
    void api.canvasSchedulerResumeBoard(bid).then((res) => {
      if (!res.isOk()) {
        setBusy(false);
        toast.error(`Resume failed: ${res.error.message}`);
        return;
      }
      setPaused(false);
      notify?.();
      void api.canvasSchedulerStartBoard(bid).then((started) => {
        setBusy(false);
        if (!started.isOk()) {
          toast.error(`Failed to start builds: ${started.error.message}`);
        }
      });
    });
  };

  const handleCancelJob = (job: CanvasQueueJob): void => {
    const notify = local.onRefresh;
    if (busy() || !isRunningStatus(job.status) || !canRun()) {
      return;
    }
    setBusy(true);
    void api.canvasSchedulerCancelJob(job.id).then((res) => {
      setBusy(false);
      if (!res.isOk()) {
        toast.error(`Cancel failed: ${res.error.message}`);
        return;
      }
      toast.success('Build cancelled');
      notify?.();
    });
  };

  const handleAutoContinue = (): void => {
    const bid = boardId();
    const sid = (local.sessionId ?? '').trim();
    const next = !(local.autoContinue === true);
    const notify = local.onAutoContinueChange;
    if (bid === '' || sid === '' || busy() || !canChat()) {
      return;
    }
    setBusy(true);
    void api.setChatAutoContinue(bid, sid, next).then((res) => {
      setBusy(false);
      if (!res.isOk()) {
        toast.error(`Auto-continue update failed: ${res.error.message}`);
        return;
      }
      notify?.(res.value);
    });
  };

  const autoOn = (): boolean => local.autoContinue === true;

  return (
    <div class="flex flex-col gap-2">
      <div class="flex items-center gap-1.5 px-1">
        <SectionLabel as="h4" class="min-w-0 flex-1 truncate">
          {local.state.activeCount} running · {local.state.failedCount} failed ·{' '}
          {local.state.jobs.length} jobs
        </SectionLabel>
        <Show when={paused()}>
          <Badge variant="warning" class="shrink-0">
            Paused
          </Badge>
        </Show>
      </div>

      <Show when={(local.sessionId ?? '').trim() !== ''}>
        <RowButton
          onClick={handleAutoContinue}
          disabled={!canChat() || busy()}
          title={canChat() ? undefined : (perms.deniedTitle(Capability.CapChat) ?? undefined)}
          aria-pressed={autoOn()}
          aria-label="Toggle auto-continue"
          class="gap-1.5 rounded-card border border-card-line bg-card px-2 py-1.5 hover:bg-panel"
        >
          <span
            class={cn(
              'relative h-4 w-7 shrink-0 rounded-pill transition-colors',
              autoOn() ? 'bg-accent' : 'bg-line',
            )}
            aria-hidden="true"
          >
            <span
              class={cn(
                'absolute top-0.5 size-3 rounded-pill bg-base transition-fast',
                autoOn() ? 'left-3.5' : 'left-0.5',
              )}
              aria-hidden="true"
            />
          </span>
          <span class="min-w-0 flex-1 truncate text-left text-body text-fg">Auto-continue</span>
          <span class="shrink-0 text-code text-muted">{autoOn() ? 'On' : 'Off'}</span>
        </RowButton>
      </Show>

      <div class="flex flex-wrap items-center gap-1.5">
        <Show
          when={paused()}
          fallback={
            <Button
              type="button"
              size="sm"
              variant="secondary"
              class="h-7"
              disabled={busy() || !canRun() || boardId() === ''}
              title={canRun() ? undefined : (perms.deniedTitle(Capability.CapRun) ?? undefined)}
              onClick={handlePause}
            >
              <span class="i-mdi-pause size-4" aria-hidden="true" />
              <span>Pause</span>
            </Button>
          }
        >
          <Button
            type="button"
            size="sm"
            variant="secondary"
            class="h-7"
            disabled={busy() || !canRun() || boardId() === ''}
            title={canRun() ? undefined : (perms.deniedTitle(Capability.CapRun) ?? undefined)}
            onClick={handleResume}
          >
            <span class="i-mdi-play size-4" aria-hidden="true" />
            <span>Resume</span>
          </Button>
        </Show>
        <Show when={local.state.failedCount > 0}>
          <Button
            type="button"
            size="sm"
            variant="secondary"
            class="h-7"
            onClick={() => local.onRetry()}
          >
            <span class="i-mdi-replay size-4" aria-hidden="true" />
            <span>Retry failed</span>
          </Button>
        </Show>
        <Show when={runningJobs().length > 0}>
          <span class="px-1 text-meta text-muted tabular-nums">{runningJobs().length} running</span>
        </Show>
      </div>

      <Show
        when={sortedJobs().length > 0}
        fallback={<p class="px-1 text-meta text-muted">No builds yet.</p>}
      >
        <ul aria-label="Thread builds" class="flex flex-col gap-0.5">
          <For each={sortedJobs()}>
            {(job: CanvasQueueJob) => {
              const expanded = (): boolean => expandedId() === job.id;
              const logTail = createMemo(() => takeLogTail(job.log_text ?? ''));
              const errorText = (): string => (job.error_text ?? '').trim();
              return (
                <li class="rounded-card border border-card-line bg-card">
                  <RowButton
                    onClick={() => setExpandedId(expanded() ? null : job.id)}
                    aria-expanded={expanded()}
                    aria-label={`${expanded() ? 'Collapse' : 'Expand'} build ${job.title || job.id}`}
                    class="flex-col items-start gap-0.5 px-1.5 py-1.5 hover:bg-panel"
                  >
                    <span class="flex w-full items-center gap-1">
                      <span
                        class={cn(
                          'i-mdi-chevron-down size-3.5 shrink-0 text-muted transition-transform',
                          !expanded() && '-rotate-90',
                        )}
                        aria-hidden="true"
                      />
                      <span class="block min-w-0 flex-1 truncate text-body text-fg">
                        {job.title || job.id}
                      </span>
                    </span>
                    <span class="flex w-full items-center gap-1.5 pl-5 text-code text-muted tabular-nums">
                      <span>{job.kind}</span>
                      <span>·</span>
                      <span>{job.status}</span>
                      <span>·</span>
                      <span>{formatTokens(job.tokens_in + job.tokens_out)} tok</span>
                    </span>
                  </RowButton>
                  <Show when={expanded()}>
                    <div class="flex flex-col gap-1.5 border-t border-line-subtle px-2 py-1.5">
                      <div class="flex flex-wrap items-center gap-1.5 text-code text-muted">
                        <span>
                          {job.provider} · {job.model}
                        </span>
                        <span>·</span>
                        <span>{job.lane}</span>
                        <Show when={(job.isolation ?? '').trim() !== ''}>
                          <Badge variant="neutral" class="shrink-0">
                            {job.isolation ?? ''}
                          </Badge>
                        </Show>
                      </div>
                      <Show when={errorText() !== ''}>
                        <p class="rounded-control bg-danger-bg px-2 py-1 text-code text-danger">
                          {errorText()}
                        </p>
                      </Show>
                      <Show
                        when={logTail().length > 0}
                        fallback={<p class="px-1 text-meta text-muted">No log output yet.</p>}
                      >
                        <pre class="max-h-40 overflow-y-auto rounded-control border border-line-subtle bg-base p-2 text-code text-muted">
                          {logTail().join('\n')}
                        </pre>
                      </Show>
                      <div class="flex items-center gap-1.5">
                        <Button
                          type="button"
                          size="sm"
                          variant="secondary"
                          class="h-6 px-2 text-meta"
                          onClick={() => local.onOpenJob(job.id)}
                        >
                          Open job
                        </Button>
                        <Show when={isRunningStatus(job.status)}>
                          <Button
                            type="button"
                            size="sm"
                            variant="secondary"
                            class="h-6 px-2 text-meta"
                            disabled={busy() || !canRun()}
                            title={
                              canRun()
                                ? undefined
                                : (perms.deniedTitle(Capability.CapRun) ?? undefined)
                            }
                            onClick={() => handleCancelJob(job)}
                          >
                            <span class="i-mdi-close size-3.5" aria-hidden="true" />
                            <span>Cancel</span>
                          </Button>
                        </Show>
                      </div>
                    </div>
                  </Show>
                </li>
              );
            }}
          </For>
        </ul>
      </Show>
    </div>
  );
}
