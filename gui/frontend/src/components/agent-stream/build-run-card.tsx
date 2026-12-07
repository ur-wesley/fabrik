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
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useRemotePermissions } from '../../features/environments/use-remote-permissions';
import {
  CANVAS_EVENT_CHAT_CONTINUATION,
  CANVAS_EVENT_QUEUE_STREAM,
  CANVAS_EVENT_QUEUE_UPDATED,
} from '../../types/canvas';
import { sessionAutoContinue, sessionAutoContinueCount } from '../../types/canvas/control-plane';
import { api } from '../../lib/api';
import { runStatusTone, toneBadgeVariant } from '../../lib/status-tone';
import { parseQueueStreamEnvelope, parseQueueUpdatedPayload } from '../../stores/queue-live-events';
import {
  firstErrorLine,
  formatDurationMs,
  formatTokens,
  isActiveStatus,
  isDoneStatus,
  isFailedStatus,
  jobDurationMs,
  jobTokens,
  type BuildRunJob,
} from './build-run-helpers';
import { ActionTipButton } from '../ui/action-tooltip';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { FastTip, TruncateTip } from '../ui/action-tooltip';
import { StatusDot } from '../ui/status-dot';
import { cn } from '../../lib/utils';

export interface BuildRunCardProps {
  readonly boardId: string;
  readonly sessionId: string;
  /** Controlled jobs (unit tests / Wave 5B-2 previews). Unset to load + subscribe live. */
  readonly jobs?: readonly BuildRunJob[];
  readonly autoContinue?: boolean;
  readonly autoContinueCount?: number;
  readonly busy?: boolean;
  readonly onPause?: () => void | Promise<void>;
  readonly onResume?: () => void | Promise<void>;
  readonly onCancel?: () => void | Promise<void>;
  readonly onRetryFailed?: () => void | Promise<void>;
  readonly onInspectDiff?: (jobId: string) => void;
  readonly onAutoContinueChange?: (next: boolean) => void | Promise<void>;
}

function jobDurationText(job: BuildRunJob, now: number): string {
  const ms = jobDurationMs(job, now);
  return ms === null ? '—' : formatDurationMs(ms);
}

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/** Session id of a `canvas-chat-continuation` envelope; undefined when it is not one. */
function parseContinuationEnvelope(raw: unknown): { readonly session_id: string } | undefined {
  if (!isPlainRecord(raw)) {
    return undefined;
  }
  const sessionId: unknown = raw['session_id'];
  if (typeof sessionId !== 'string' || sessionId === '') {
    return undefined;
  }
  return { session_id: sessionId };
}

/**
 * Live inline card for the thread's scheduler runs: progress summary,
 * per-job rows and Pause / Resume / Cancel / Retry / Inspect Diff /
 * Auto-continue controls. Renders nothing when the thread has no runs.
 */
export function BuildRunCard(props: BuildRunCardProps): JSX.Element {
  const [local] = splitProps(props, [
    'boardId',
    'sessionId',
    'jobs',
    'autoContinue',
    'autoContinueCount',
    'busy',
    'onPause',
    'onResume',
    'onCancel',
    'onRetryFailed',
    'onInspectDiff',
    'onAutoContinueChange',
  ]);
  const perms = useRemotePermissions();
  const canRun = (): boolean => perms.can(Capability.CapRun);
  const canChat = (): boolean => perms.can(Capability.CapChat);
  const controlled = (): boolean => local.jobs !== undefined;

  const [fetched, setFetched] = createSignal<readonly CanvasQueueJob[] | null>(null);
  const [phases, setPhases] = createSignal<ReadonlyMap<string, string>>(new Map());
  const [loadedAuto, setLoadedAuto] = createSignal<boolean | null>(null);
  const [loadedAutoCount, setLoadedAutoCount] = createSignal<number | null>(null);
  const [acting, setActing] = createSignal(false);
  const [now, setNow] = createSignal(Date.now());

  const reload = async (bid: string, sid: string): Promise<void> => {
    if (bid === '' || sid === '') {
      return;
    }
    const result = await api.canvasListQueueJobs(bid);
    if (!result.isOk()) {
      return;
    }
    setFetched(result.value.filter((job) => (job.origin_session_id ?? '') === sid));
    const session = await api.canvasGetACPSession(sid);
    if (session.isOk()) {
      setLoadedAuto(sessionAutoContinue(session.value));
      setLoadedAutoCount(sessionAutoContinueCount(session.value));
    }
  };

  createEffect(() => {
    if (controlled()) {
      return;
    }
    const bid = local.boardId.trim();
    const sid = local.sessionId.trim();
    if (bid === '' || sid === '') {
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
    const bid = local.boardId.trim();
    const sid = local.sessionId;
    let offUpdated: (() => void) | undefined;
    let offStream: (() => void) | undefined;
    let offContinuation: (() => void) | undefined;
    try {
      offUpdated = Events.On(CANVAS_EVENT_QUEUE_UPDATED, (payload) => {
        const data = parseQueueUpdatedPayload(payload.data);
        if ((data.board_id ?? '').trim() !== bid) {
          return;
        }
        void reload(bid, sid);
      });
      offStream = Events.On(CANVAS_EVENT_QUEUE_STREAM, (payload) => {
        const data = parseQueueStreamEnvelope(payload.data);
        if (data === undefined || data.board_id.trim() !== bid) {
          return;
        }
        const phase = (data.phase ?? '').trim();
        if (phase === '') {
          return;
        }
        setPhases((prev) => new Map(prev).set(data.job_id, phase));
      });
      offContinuation = Events.On(CANVAS_EVENT_CHAT_CONTINUATION, (payload) => {
        const data = parseContinuationEnvelope(payload.data);
        if (data === undefined || data.session_id !== sid) {
          return;
        }
        void reload(bid, sid);
      });
    } catch {
      /* browser / unit test runtime: no Wails event bus */
    }
    onCleanup(() => {
      try {
        offUpdated?.();
        offStream?.();
        offContinuation?.();
      } catch {
        /* ignore cleanup in non-Wails runtimes */
      }
    });
  });

  createEffect(() => {
    const list = local.jobs ?? fetched() ?? [];
    if (!list.some((job) => isActiveStatus(job.status))) {
      return;
    }
    setNow(Date.now());
    const timer = setInterval(() => {
      setNow(Date.now());
    }, 5000);
    onCleanup(() => {
      clearInterval(timer);
    });
  });

  const jobs = createMemo<readonly BuildRunJob[]>(() => {
    const list = local.jobs ?? fetched() ?? [];
    const overlay = phases();
    if (overlay.size === 0) {
      return list;
    }
    return list.map((job) => {
      const phase = overlay.get(job.id);
      return phase === undefined ? job : { ...job, phase };
    });
  });

  const done = createMemo(() => jobs().filter((job) => isDoneStatus(job.status)).length);
  const failedJobs = createMemo(() => jobs().filter((job) => isFailedStatus(job.status)));
  const firstFailed = createMemo(() => failedJobs()[0]);
  const firstError = createMemo(() => {
    const job = firstFailed();
    return job === undefined ? '' : firstErrorLine(job);
  });
  const hasActive = createMemo(() => jobs().some((job) => isActiveStatus(job.status)));
  const autoOn = createMemo(() => local.autoContinue ?? loadedAuto() ?? true);
  const autoCount = createMemo(() => local.autoContinueCount ?? loadedAutoCount() ?? 0);
  const working = (): boolean => local.busy === true || acting();

  const runAction = (action: () => unknown): void => {
    if (working()) {
      return;
    }
    setActing(true);
    const bid = local.boardId;
    const sid = local.sessionId;
    const live = !controlled();
    void Promise.resolve()
      .then(() => action())
      .finally(() => {
        setActing(false);
        if (live) {
          void reload(bid, sid);
        }
      });
  };

  const handlePause = (): void => {
    if (local.onPause !== undefined) {
      runAction(local.onPause);
      return;
    }
    const bid = local.boardId;
    runAction(() => api.canvasSchedulerPauseBoard(bid));
  };

  const handleResume = (): void => {
    if (local.onResume !== undefined) {
      runAction(local.onResume);
      return;
    }
    const bid = local.boardId;
    runAction(() => api.canvasSchedulerResumeBoard(bid));
  };

  const handleCancel = (): void => {
    if (local.onCancel !== undefined) {
      runAction(local.onCancel);
      return;
    }
    const current = jobs();
    runAction(async () => {
      for (const job of current) {
        if (isActiveStatus(job.status)) {
          await api.canvasSchedulerCancelJob(job.id);
        }
      }
    });
  };

  const handleRetry = (): void => {
    if (local.onRetryFailed !== undefined) {
      runAction(local.onRetryFailed);
      return;
    }
    const bid = local.boardId;
    const failed = failedJobs();
    runAction(async () => {
      for (const job of failed) {
        await api.canvasSchedulerRetryFromJob(bid, job.id, false);
      }
    });
  };

  const handleAutoContinue = (): void => {
    const next = !autoOn();
    if (local.onAutoContinueChange !== undefined) {
      const callback = local.onAutoContinueChange;
      runAction(() => callback(next));
      return;
    }
    const bid = local.boardId;
    const sid = local.sessionId;
    runAction(() => api.setChatAutoContinue(bid, sid, next));
  };

  const runTitle = (): string =>
    jobs().length === 1 ? 'Build run · 1 job' : `Build run · ${jobs().length} jobs`;

  return (
    <Show when={jobs().length > 0}>
      <div
        data-testid="build-run-card"
        class="flex flex-col gap-1.5 rounded-card border border-card-line bg-card p-2.5 text-card-fg"
      >
        <div class="flex items-center gap-2">
          <span class="i-mdi-hammer-wrench size-4 shrink-0 text-accent" aria-hidden="true" />
          <span class="min-w-0 flex-1 truncate text-meta font-semibold text-fg">{runTitle()}</span>
          <Badge variant="success" dot>
            {done()}/{jobs().length} done
          </Badge>
          <Show when={failedJobs().length > 0}>
            <Badge variant="danger">{failedJobs().length} failed</Badge>
          </Show>
        </div>
        <Show when={firstError() !== ''}>
          <p class="truncate text-meta text-danger">
            <TruncateTip title={firstError()} triggerClass="block truncate">
              {firstError()}
            </TruncateTip>
          </p>
        </Show>
        <ul class="flex flex-col divide-y divide-line/60">
          <For each={jobs()}>
            {(job) => {
              const phase = (): string => (job.phase ?? '').trim();
              return (
                <li class="flex items-center gap-1.5 py-1">
                  <StatusDot tone={runStatusTone(job.status)} pulse={isActiveStatus(job.status)} />
                  <span class="min-w-0 flex-1 truncate text-body text-fg">
                    <TruncateTip
                      title={
                        (job.thought_id ?? '').trim() !== ''
                          ? `${job.title} · ${job.thought_id ?? ''}`
                          : job.title
                      }
                      triggerClass="block truncate"
                    >
                      {job.title}
                    </TruncateTip>
                  </span>
                  <Show when={phase() !== ''}>
                    <span class="shrink-0 text-code text-muted">{phase()}</span>
                  </Show>
                  <Badge variant={toneBadgeVariant(runStatusTone(job.status))}>{job.status}</Badge>
                  <span class="shrink-0 text-code tabular-nums text-muted">
                    {formatTokens(jobTokens(job))} · {jobDurationText(job, now())}
                  </span>
                  <Show when={local.onInspectDiff !== undefined}>
                    <ActionTipButton
                      label="Inspect diff in workbench"
                      ariaLabel={`Inspect diff for ${job.title}`}
                      onClick={() => local.onInspectDiff?.(job.id)}
                    >
                      <span class="i-mdi-file-compare size-3.5" aria-hidden="true" />
                    </ActionTipButton>
                  </Show>
                </li>
              );
            }}
          </For>
        </ul>
        <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
          <Show
            when={hasActive()}
            fallback={
              <FastTip
                label={
                  canRun() ? 'Resume the board queue' : (perms.deniedTitle(Capability.CapRun) ?? '')
                }
              >
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={working() || !canRun()}
                  title={perms.deniedTitle(Capability.CapRun)}
                  onClick={handleResume}
                >
                  <span class="i-mdi-play size-3.5" aria-hidden="true" />
                  <span>Resume</span>
                </Button>
              </FastTip>
            }
          >
            <FastTip
              label={
                canRun() ? 'Pause the board queue' : (perms.deniedTitle(Capability.CapRun) ?? '')
              }
            >
              <Button
                variant="secondary"
                size="sm"
                disabled={working() || !canRun()}
                title={perms.deniedTitle(Capability.CapRun)}
                onClick={handlePause}
              >
                <span class="i-mdi-pause size-3.5" aria-hidden="true" />
                <span>Pause</span>
              </Button>
            </FastTip>
          </Show>
          <Show when={hasActive()}>
            <FastTip
              label={
                canRun()
                  ? 'Cancel the active jobs of this run'
                  : (perms.deniedTitle(Capability.CapRun) ?? '')
              }
            >
              <Button
                variant="danger"
                size="sm"
                disabled={working() || !canRun()}
                title={perms.deniedTitle(Capability.CapRun)}
                onClick={handleCancel}
              >
                <span class="i-mdi-stop size-3.5" aria-hidden="true" />
                <span>Cancel</span>
              </Button>
            </FastTip>
          </Show>
          <Show when={failedJobs().length > 0}>
            <FastTip
              label={
                canRun()
                  ? 'Retry the failed jobs of this run'
                  : (perms.deniedTitle(Capability.CapRun) ?? '')
              }
            >
              <Button
                variant="secondary"
                size="sm"
                disabled={working() || !canRun()}
                title={perms.deniedTitle(Capability.CapRun)}
                onClick={handleRetry}
              >
                <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
                <span>Retry failed</span>
              </Button>
            </FastTip>
          </Show>
          <span class="flex-1" />
          <FastTip
            label={
              canChat()
                ? 'Toggle automatic continuation wakes'
                : (perms.deniedTitle(Capability.CapChat) ?? '')
            }
          >
            <Button
              variant={autoOn() ? 'primary' : 'ghost'}
              size="sm"
              aria-pressed={autoOn()}
              disabled={working() || !canChat()}
              title={perms.deniedTitle(Capability.CapChat)}
              onClick={handleAutoContinue}
            >
              <span
                class={cn('size-3.5', autoOn() ? 'i-mdi-autorenew' : 'i-mdi-autorenew-off')}
                aria-hidden="true"
              />
              <span>Auto-continue</span>
              <Show when={autoCount() > 0}>
                <span class="text-code tabular-nums opacity-80">{autoCount()}/3</span>
              </Show>
            </Button>
          </FastTip>
        </div>
      </div>
    </Show>
  );
}
