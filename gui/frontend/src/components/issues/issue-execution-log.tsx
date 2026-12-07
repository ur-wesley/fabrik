import { createMemo, createSignal, For, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { RunContextReceipt } from '../../lib/api';
import { api, formatRunTokens, formatSpend, isActiveRunStatus, summarizeRuns } from '../../lib/api';
import { runStatusTone, toneBadgeVariant, toneTintClass } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import { FastTip } from '../ui/action-tooltip';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { Checkbox } from '../ui/checkbox';
import { Dialog, DialogBody, DialogContent, DialogHeader, DialogTitle } from '../ui/dialog';
import { IconButton } from '../ui/icon-button';
import {
  PopoverBody,
  PopoverContent,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../ui/popover';
import { Spinner } from '../ui/spinner';
import { SectionTitle } from './detail-sections';

export interface IssueExecutionLogProps {
  readonly issueId: string;
  readonly runs: readonly CanvasQueueJob[];
  readonly loading?: boolean;
  readonly busyJobId?: string | null;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onStop?: (jobId: string) => void;
  readonly onRetry?: (jobId: string, fresh: boolean) => void;
}

function shortHash(hash: string): string {
  const clean = hash.trim();
  if (clean === '') return '—';
  return clean.length > 12 ? `${clean.slice(0, 12)}…` : clean;
}

function runDuration(run: CanvasQueueJob): string {
  if ((run.started_at ?? null) === null) return '—';
  const start = Date.parse(run.started_at ?? '');
  const end = (run.finished_at ?? '') !== '' ? Date.parse(run.finished_at ?? '') : Date.now();
  if (!Number.isFinite(start) || !Number.isFinite(end)) return '—';
  const secs = Math.max(0, Math.round((end - start) / 1000));
  if (secs < 60) return `${secs}s`;
  const mins = Math.floor(secs / 60);
  if (mins < 60) return `${mins}m ${secs % 60}s`;
  return `${Math.floor(mins / 60)}h ${mins % 60}m`;
}

function ReceiptPopover(props: { readonly jobId: string }): JSX.Element {
  const [receipt, setReceipt] = createSignal<RunContextReceipt | null>(null);
  const [loading, setLoading] = createSignal(false);
  const [failed, setFailed] = createSignal(false);

  const load = async (): Promise<void> => {
    if (receipt() !== null || loading()) return;
    setLoading(true);
    setFailed(false);
    const res = await api.getRunContextReceipt(props.jobId);
    setLoading(false);
    if (res.isErr()) {
      setFailed(true);
      return;
    }
    setReceipt(res.value);
  };

  return (
    <PopoverRoot onOpenChange={(open) => open && void load()}>
      <PopoverTrigger
        as={Button}
        variant="ghost"
        size="sm"
        class="h-6 px-1.5 text-meta text-muted"
        aria-label="View context receipt"
      >
        <span class="i-mdi-receipt-text-outline size-3.5" aria-hidden="true" />
        <span>Context</span>
      </PopoverTrigger>
      <PopoverContent size="sm">
        <PopoverHeader title="Context Received" />
        <PopoverBody class="flex flex-col gap-1.5">
          <Show when={loading()}>
            <span class="flex items-center gap-1.5 text-meta text-muted">
              <Spinner size="xs" />
              <span>Loading receipt…</span>
            </span>
          </Show>
          <Show when={failed()}>
            <p class="text-meta text-muted">No receipt recorded for this run yet.</p>
          </Show>
          <Show when={receipt()}>
            {(r) => (
              <>
                <p class="text-meta">
                  Brief <span class="text-code text-fg">{shortHash(r().brief_sha256)}</span>
                </p>
                <p class="text-meta text-muted">Skills · {(r().skills ?? []).length}</p>
                <For each={r().skills ?? []}>
                  {(skill) => (
                    <span class="truncate text-code text-fg" title={skill}>
                      {skill}
                    </span>
                  )}
                </For>
                <p class="text-meta text-muted">
                  Materialized · {(r().materialized_paths ?? []).length}
                </p>
                <For each={(r().materialized_paths ?? []).slice(0, 6)}>
                  {(path) => (
                    <span class="truncate text-code text-fg" title={path}>
                      {path}
                    </span>
                  )}
                </For>
              </>
            )}
          </Show>
        </PopoverBody>
      </PopoverContent>
    </PopoverRoot>
  );
}

function RunRow(props: {
  readonly run: CanvasQueueJob;
  readonly busy: boolean;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onStop?: (jobId: string) => void;
  readonly onRetry?: (jobId: string, fresh: boolean) => void;
}): JSX.Element {
  const [fresh, setFresh] = createSignal(false);
  const active = (): boolean => isActiveRunStatus(props.run.status);
  return (
    <div class="flex flex-col gap-1 rounded-card border border-card-line bg-card px-2 py-1.5">
      <div class="flex min-w-0 items-center gap-1.5">
        <Badge variant={toneBadgeVariant(runStatusTone(props.run.status))} dot class="capitalize">
          {props.run.status}
        </Badge>
        <span class="min-w-0 flex-1 truncate text-body font-medium text-fg" title={props.run.title}>
          {props.run.title || props.run.kind}
        </span>
        <Show when={props.busy}>
          <Spinner size="xs" />
        </Show>
      </div>
      <p class="tnum truncate text-code text-muted">
        {(props.run.agent_profile_id ?? props.run.agent ?? '') !== ''
          ? `${props.run.agent_profile_id || props.run.agent} · `
          : ''}
        {formatRunTokens(props.run.tokens_in, props.run.tokens_out)} ·{' '}
        {formatSpend(props.run.cost_usd ?? 0)} · {runDuration(props.run)}
        <Show when={(props.run.failure_code ?? '') !== ''}>
          {' '}
          · <span class="text-danger">{props.run.failure_code}</span>
        </Show>
      </p>
      <div class="flex flex-wrap items-center gap-1">
        <Show when={props.onOpenJob !== undefined}>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => props.onOpenJob?.(props.run.id)}
            class="h-6 px-1.5 text-meta"
          >
            <span class="i-mdi-pulse size-3.5" aria-hidden="true" />
            <span>{active() ? 'Watch' : 'Transcript'}</span>
          </Button>
        </Show>
        <ReceiptPopover jobId={props.run.id} />
        <Show when={active() && props.onStop !== undefined}>
          <Button
            variant="ghost"
            size="sm"
            disabled={props.busy}
            onClick={() => props.onStop?.(props.run.id)}
            class="h-6 px-1.5 text-meta text-danger"
          >
            <span class="i-mdi-stop-circle-outline size-3.5" aria-hidden="true" />
            <span>Stop</span>
          </Button>
        </Show>
        <Show when={!active() && props.onRetry !== undefined}>
          <FastTip label="Retry with the same agent" triggerClass="inline-flex items-center gap-1">
            <Button
              variant="ghost"
              size="sm"
              disabled={props.busy}
              onClick={() => props.onRetry?.(props.run.id, fresh())}
              class="h-6 px-1.5 text-meta"
            >
              <span class="i-mdi-reload size-3.5" aria-hidden="true" />
              <span>Retry</span>
            </Button>
            <Checkbox
              aria-label="Fresh session"
              checked={fresh()}
              onChange={setFresh}
              title="Fresh session (drop the resumed worktree state)"
            />
          </FastTip>
        </Show>
      </div>
    </div>
  );
}

/** Per-issue execution log: spend header, pinned active runs, recent runs, timeline dialog. */
export function IssueExecutionLog(props: IssueExecutionLogProps): JSX.Element {
  const [timelineOpen, setTimelineOpen] = createSignal(false);

  const totals = createMemo(() => summarizeRuns(props.runs));
  const activeRuns = createMemo(() => props.runs.filter((r) => isActiveRunStatus(r.status)));
  const finishedRuns = createMemo(() =>
    props.runs.filter((r) => !isActiveRunStatus(r.status)).slice(0, 3),
  );

  const copySpend = async (): Promise<void> => {
    try {
      await navigator.clipboard.writeText(
        `${props.issueId}: ${formatSpend(totals().spend)} across ${props.runs.length} runs`,
      );
      toast.success('Spend summary copied');
    } catch {
      toast.error('Copy failed');
    }
  };

  return (
    <div data-testid="issue-execution-log">
      <SectionTitle
        quiet
        icon="i-mdi-timer-play-outline"
        label="Execution Log"
        count={props.runs.length}
      />
      <Show when={props.loading === true}>
        <span class="flex items-center gap-1.5 text-meta text-muted">
          <Spinner size="xs" />
          <span>Loading runs…</span>
        </span>
      </Show>
      <Show when={props.loading !== true}>
        <div
          class={cn(
            'mb-1.5 flex items-center gap-1.5 rounded-card border border-line-subtle bg-sunken px-2 py-1.5',
            toneTintClass(runStatusTone(activeRuns().length > 0 ? 'running' : 'done')),
          )}
        >
          <span class="min-w-0 flex-1 truncate text-body font-medium text-fg">
            {formatSpend(totals().spend)} · {props.runs.length} runs
          </span>
          <FastTip label="Copy spend summary" triggerClass="shrink-0">
            <IconButton
              icon="i-mdi-content-copy"
              label="Copy spend summary"
              tooltip={false}
              variant="ghost"
              size="sm"
              onClick={() => void copySpend()}
              class="size-6"
            />
          </FastTip>
          <Show when={props.runs.length > 4}>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => setTimelineOpen(true)}
              class="h-6 shrink-0 px-1.5 text-meta"
            >
              Open timeline
            </Button>
          </Show>
        </div>
        <Show
          when={props.runs.length > 0}
          fallback={<p class="text-meta italic text-muted">No runs yet for this issue.</p>}
        >
          <div class="flex flex-col gap-1.5">
            <For each={activeRuns()}>
              {(run) => (
                <RunRow
                  run={run}
                  busy={props.busyJobId === run.id}
                  onOpenJob={props.onOpenJob}
                  onStop={props.onStop}
                  onRetry={props.onRetry}
                />
              )}
            </For>
            <For each={finishedRuns()}>
              {(run) => (
                <RunRow
                  run={run}
                  busy={props.busyJobId === run.id}
                  onOpenJob={props.onOpenJob}
                  onStop={props.onStop}
                  onRetry={props.onRetry}
                />
              )}
            </For>
            <Show when={props.runs.length > finishedRuns().length + activeRuns().length}>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setTimelineOpen(true)}
                class="h-6 justify-center text-meta"
              >
                +{props.runs.length - finishedRuns().length - activeRuns().length} more in timeline
              </Button>
            </Show>
          </div>
        </Show>
      </Show>
      <Dialog open={timelineOpen()} onOpenChange={setTimelineOpen}>
        <DialogContent size="md">
          <DialogHeader>
            <DialogTitle>Run timeline · {props.issueId}</DialogTitle>
          </DialogHeader>
          <DialogBody class="flex max-h-[60vh] flex-col gap-1.5 overflow-y-auto">
            <p class="tnum text-meta text-muted">
              {formatSpend(totals().spend)} total · {totals().tokens} tokens · {totals().active}{' '}
              active · {totals().finished} finished
            </p>
            <For each={props.runs}>
              {(run) => (
                <RunRow
                  run={run}
                  busy={props.busyJobId === run.id}
                  onOpenJob={(id) => {
                    setTimelineOpen(false);
                    props.onOpenJob?.(id);
                  }}
                  onStop={props.onStop}
                  onRetry={props.onRetry}
                />
              )}
            </For>
          </DialogBody>
        </DialogContent>
      </Dialog>
    </div>
  );
}
