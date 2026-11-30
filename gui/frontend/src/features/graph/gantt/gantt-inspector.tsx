import { runStatusTone, toneBadgeVariant } from '../../../lib/status-tone';
import { Show, createMemo, type JSX } from 'solid-js';
import { FastTip } from '../../../components/ui/action-tooltip';
import { Sidebar } from '../../../components/layout/sidebar';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { IconButton } from '../../../components/ui/icon-button';
import { DEFAULT_SPLIT_WIDTHS, SPLIT_MIN_WIDTH, splitPaneKey } from '../../../core/constants';
import type { FeatureGanttBar, FeatureGanttMilestone } from '../../../types/canvas';
import { formatTokenCount, shortModelLabel } from '../../tracker/queue-progress';
import type { LiveTokenMap } from '../graph-build-links';
import { formatDurationHuman, formatTimeShort, parseIsoMs } from './gantt-model';
import { PaneHeader } from '../../../components/ui/pane-header';

export type GanttSelection =
  | { readonly type: 'bar'; readonly bar: FeatureGanttBar }
  | { readonly type: 'milestone'; readonly milestone: FeatureGanttMilestone };

export interface GanttInspectorProps {
  readonly selection: GanttSelection | null;
  readonly nowMs: number;
  readonly liveTokens?: LiveTokenMap;
  readonly livePhases?: Readonly<Record<string, string>>;
  readonly busy?: boolean;
  readonly onClose: () => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onInspectDiff?: (jobId: string) => void;
  readonly onRetryRun?: (runId: string) => void;
  readonly onCancelJob?: (jobId: string) => void;
  readonly onBuildSubtree?: (thoughtId: string) => void;
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly onOpenIssue?: (issueId: string) => void;
  readonly onOpenChat?: (sessionId: string) => void;
}

function formatStamp(iso: string | undefined): string {
  const ms = parseIsoMs(iso);
  if (ms === null) {
    return '—';
  }
  return formatTimeShort(ms, true);
}

export function GanttInspector(props: GanttInspectorProps): JSX.Element {
  const selectedBar = createMemo((): FeatureGanttBar | null => {
    const sel = props.selection;
    return sel !== null && sel.type === 'bar' ? sel.bar : null;
  });

  const selectedMilestone = createMemo((): FeatureGanttMilestone | null => {
    const sel = props.selection;
    return sel !== null && sel.type === 'milestone' ? sel.milestone : null;
  });

  return (
    <Sidebar
      side="right"
      mode="docked"
      open={props.selection !== null}
      resizable
      defaultSize={DEFAULT_SPLIT_WIDTHS['graph-inspector'] ?? 380}
      minSize={SPLIT_MIN_WIDTH}
      maxSize={560}
      storageKey={splitPaneKey('gantt-inspector')}
      ariaLabel="Timeline item details"
      class="h-full bg-base"
    >
      <div class="flex h-full min-h-0 flex-col">
        <PaneHeader class="justify-between">
          <span class="text-label">
            {props.selection?.type === 'milestone' ? 'Milestone' : 'Integration Step'}
          </span>
          <IconButton
            icon="i-mdi-close"
            label="Close details"
            aria-label="Close timeline inspector"
            onClick={() => props.onClose()}
          />
        </PaneHeader>

        <div class="min-h-0 flex-1 overflow-y-auto p-3">
          <Show when={selectedBar()}>
            {(bar) => {
              const liveTok = () => {
                const b = bar();
                const live = b.job_id ? props.liveTokens?.[b.job_id] : undefined;
                const tokIn = Math.max(b.tokens_in, live?.in ?? 0);
                const tokOut = Math.max(b.tokens_out, live?.out ?? 0);
                return { in: tokIn, out: tokOut, total: tokIn + tokOut };
              };
              const liveDurationSec = () => {
                const b = bar();
                if (!b.is_live) {
                  return b.duration_sec;
                }
                const startMs = parseIsoMs(b.start_at);
                if (startMs === null) {
                  return b.duration_sec;
                }
                return Math.max(1, Math.floor((props.nowMs - startMs) / 1000));
              };
              const phase = () => {
                const jid = bar().job_id ?? '';
                return jid !== '' ? (props.livePhases?.[jid] ?? '') : '';
              };
              const jobId = (): string => bar().job_id ?? '';
              const runId = (): string => bar().run_id ?? '';
              const thoughtId = (): string => bar().thought_id ?? '';
              const issueId = (): string => bar().issue_id ?? '';

              return (
                <div class="flex flex-col gap-3">
                  <div>
                    <p class="text-sm font-semibold leading-snug text-fg">{bar().title}</p>
                    <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
                      <Badge
                        variant={toneBadgeVariant(runStatusTone(bar().status))}
                        class="capitalize"
                      >
                        {bar().status.replace('_', ' ')}
                      </Badge>
                      <Badge variant="neutral" class="capitalize">
                        {bar().kind}
                      </Badge>
                      <Show when={bar().is_critical}>
                        <Badge variant="purple">Critical path</Badge>
                      </Show>
                      <Show when={bar().is_projected}>
                        <Badge variant="neutral">Estimated ({bar().duration_source})</Badge>
                      </Show>
                      <Show when={bar().archived}>
                        <Badge variant="neutral">Archived</Badge>
                      </Show>
                      <Show when={phase() !== ''}>
                        <Badge variant="info" class="capitalize">
                          {phase()}
                        </Badge>
                      </Show>
                    </div>
                  </div>

                  <div class="grid grid-cols-2 gap-2 rounded-card border border-card-line bg-card p-2.5 text-body">
                    <div>
                      <span class="block text-muted">Start</span>
                      <span class="tnum font-mono text-fg">{formatStamp(bar().start_at)}</span>
                    </div>
                    <div>
                      <span class="block text-muted">
                        {bar().is_projected ? 'Projected End' : 'End'}
                      </span>
                      <span class="tnum font-mono text-fg">
                        {bar().is_live ? 'Running now' : formatStamp(bar().end_at)}
                      </span>
                    </div>
                    <div>
                      <span class="block text-muted">Duration</span>
                      <span class="tnum font-mono font-medium text-fg">
                        {bar().is_milestone ? 'Instant' : formatDurationHuman(liveDurationSec())}
                      </span>
                    </div>
                    <div>
                      <span class="block text-muted">Tokens</span>
                      <span class="tnum font-mono text-fg">
                        {liveTok().total > 0
                          ? `${formatTokenCount(liveTok().total)} (${formatTokenCount(liveTok().in)}/${formatTokenCount(liveTok().out)})`
                          : '—'}
                      </span>
                    </div>
                    <Show when={(bar().model ?? '') !== ''}>
                      <div class="col-span-2">
                        <span class="block text-muted">Agent</span>
                        <span class="font-mono text-fg">
                          {bar().provider || 'opencode'} · {shortModelLabel(bar().model ?? '')}
                        </span>
                      </div>
                    </Show>
                    <Show when={runId() !== ''}>
                      <div class="col-span-2">
                        <span class="block text-muted">Batch / Run</span>
                        <span class="font-mono text-fg">
                          {runId()} (step #{bar().step_index + 1})
                        </span>
                      </div>
                    </Show>
                  </div>

                  <Show when={(bar().error_text ?? '').trim() !== ''}>
                    <div class="rounded-card border border-danger/30 bg-danger-bg p-2.5 text-body text-danger">
                      <p class="font-semibold">Failure Detail</p>
                      <p class="mt-1 whitespace-pre-wrap break-words font-mono">
                        {bar().error_text}
                      </p>
                    </div>
                  </Show>

                  <div class="flex flex-wrap gap-1.5 border-t border-line pt-2">
                    <Show when={jobId() !== '' && props.onOpenJob !== undefined}>
                      <Button
                        variant="primary"
                        size="sm"
                        onClick={() => props.onOpenJob?.(jobId())}
                        class="h-7 gap-1 px-2.5 text-body"
                      >
                        <span class="i-mdi-pulse size-3.5" aria-hidden="true" />
                        Open in Tracker
                      </Button>
                    </Show>
                    <Show when={bar().has_diff && jobId() !== ''}>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => props.onInspectDiff?.(jobId())}
                        class="h-7 gap-1 px-2.5 text-body"
                      >
                        <span class="i-mdi-file-compare size-3.5" aria-hidden="true" />
                        Inspect Diff
                      </Button>
                    </Show>
                    <Show
                      when={
                        (bar().status === 'failed' ||
                          bar().status === 'cancelled' ||
                          bar().status === 'blocked_instant') &&
                        runId() !== '' &&
                        runId() !== 'planned'
                      }
                    >
                      <FastTip label="Retry run" disabled={props.busy}>
                        <Button
                          variant="secondary"
                          size="sm"
                          disabled={props.busy}
                          onClick={() => props.onRetryRun?.(runId())}
                          class="h-7 gap-1 px-2.5 text-body"
                        >
                          <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
                          Retry Run
                        </Button>
                      </FastTip>
                    </Show>
                    <Show
                      when={
                        (bar().status === 'running' || bar().status === 'queued') && jobId() !== ''
                      }
                    >
                      <FastTip label="Cancel job" disabled={props.busy}>
                        <Button
                          variant="danger"
                          size="sm"
                          disabled={props.busy}
                          onClick={() => props.onCancelJob?.(jobId())}
                          class="h-7 gap-1 px-2.5 text-body"
                        >
                          <span class="i-mdi-stop-circle-outline size-3.5" aria-hidden="true" />
                          Cancel
                        </Button>
                      </FastTip>
                    </Show>
                    <Show
                      when={
                        bar().status === 'planned' &&
                        thoughtId() !== '' &&
                        props.onBuildSubtree !== undefined
                      }
                    >
                      <FastTip label="Enqueue build" disabled={props.busy}>
                        <Button
                          variant="primary"
                          size="sm"
                          disabled={props.busy}
                          onClick={() => props.onBuildSubtree?.(thoughtId())}
                          class="h-7 gap-1 px-2.5 text-body"
                        >
                          <span class="i-mdi-hammer-wrench size-3.5" aria-hidden="true" />
                          Enqueue Build
                        </Button>
                      </FastTip>
                    </Show>
                    <Show when={thoughtId() !== ''}>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => props.onOpenThought?.(thoughtId())}
                        class="h-7 gap-1 px-2.5 text-body"
                      >
                        <span class="i-mdi-graph-outline size-3.5" aria-hidden="true" />
                        Canvas Node
                      </Button>
                    </Show>
                    <Show when={issueId() !== ''}>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => props.onOpenIssue?.(issueId())}
                        class="h-7 gap-1 px-2.5 text-code"
                      >
                        <span class="i-mdi-checkbox-marked-outline size-3.5" aria-hidden="true" />
                        {issueId()}
                      </Button>
                    </Show>
                  </div>
                </div>
              );
            }}
          </Show>

          <Show when={selectedMilestone()}>
            {(milestone) => {
              const entityId = (): string => milestone().entity_id ?? '';
              const thoughtId = (): string => milestone().thought_id ?? '';
              return (
                <div class="flex flex-col gap-3">
                  <div>
                    <p class="text-sm font-semibold leading-snug text-fg">{milestone().title}</p>
                    <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
                      <Badge variant="purple" class="capitalize">
                        {milestone().kind.replace('_', ' ')}
                      </Badge>
                      <Show when={(milestone().subtitle ?? '') !== ''}>
                        <Badge variant="neutral">{milestone().subtitle}</Badge>
                      </Show>
                    </div>
                  </div>

                  <div class="grid grid-cols-2 gap-2 rounded-card border border-card-line bg-card p-2.5 text-body">
                    <div>
                      <span class="block text-muted">At</span>
                      <span class="tnum font-mono text-fg">
                        {formatStamp(milestone().start_at)}
                      </span>
                    </div>
                    <div>
                      <span class="block text-muted">End</span>
                      <span class="tnum font-mono text-fg">{formatStamp(milestone().end_at)}</span>
                    </div>
                  </div>

                  <div class="flex flex-wrap gap-1.5 border-t border-line pt-2">
                    <Show when={milestone().entity_kind === 'chat' && entityId() !== ''}>
                      <Button
                        variant="primary"
                        size="sm"
                        onClick={() => props.onOpenChat?.(entityId())}
                        class="h-7 gap-1 px-2.5 text-body"
                      >
                        <span class="i-mdi-forum-outline size-3.5" aria-hidden="true" />
                        Open Chat
                      </Button>
                    </Show>
                    <Show when={milestone().entity_kind === 'issue' && entityId() !== ''}>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => props.onOpenIssue?.(entityId())}
                        class="h-7 gap-1 px-2.5 text-code"
                      >
                        <span class="i-mdi-checkbox-marked-outline size-3.5" aria-hidden="true" />
                        {entityId()}
                      </Button>
                    </Show>
                    <Show when={thoughtId() !== ''}>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => props.onOpenThought?.(thoughtId())}
                        class="h-7 gap-1 px-2.5 text-body"
                      >
                        <span class="i-mdi-graph-outline size-3.5" aria-hidden="true" />
                        Canvas Node
                      </Button>
                    </Show>
                  </div>
                </div>
              );
            }}
          </Show>
        </div>
      </div>
    </Sidebar>
  );
}
