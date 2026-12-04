import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { RowButton } from '../../components/ui/row-button';
import { StatusBadge } from '../../components/ui/status-badge';
import { writeClipboardText } from '../../lib/clipboard';
import { runStatusTone, toneBadgeVariant } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import type { FlowDefinition, WorkflowEventPayload, WorkflowRunRecord } from '../../types/flow';

export interface FlowRunsViewProps {
  readonly definition: FlowDefinition | null;
  readonly recentRuns: readonly WorkflowRunRecord[];
  readonly selectedRunId: string | null;
  readonly activeRunId: string | null;
  readonly runStatus: string | null;
  readonly stepStates: Readonly<Record<string, WorkflowEventPayload>>;
  readonly stepLogs: Readonly<Record<string, string>>;
  readonly onSelectRun: (run: WorkflowRunRecord) => void;
  readonly onRerun: () => void;
  readonly onCancelRun: (runId: string) => void;
  readonly onResumeRun: (runId: string, choice: 'approve' | 'review' | 'stop') => void;
}

function formatRunTimestamp(raw: string): string {
  if (!raw) return '';
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return raw;
  return d.toLocaleString([], {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

function formatDurationMs(ms?: number): string {
  if (!ms || ms <= 0) return '';
  return ms >= 1000 ? `${(ms / 1000).toFixed(1)}s` : `${ms}ms`;
}

function combinedStepLog(
  step: WorkflowEventPayload | undefined,
  liveChunk: string | undefined,
): string {
  const parts: string[] = [];
  if (liveChunk) {
    parts.push(liveChunk);
  } else {
    if (step?.output?.stdout) parts.push(step.output.stdout);
    if (step?.output?.stderr) parts.push(step.output.stderr);
  }
  if (step?.output?.error && !parts.some((p) => p.includes(step.output?.error ?? ''))) {
    parts.push(`ERROR: ${step.output.error}`);
  }
  if (step?.message && !parts.some((p) => p.includes(step.message ?? ''))) {
    parts.push(step.message);
  }
  return parts.join('\n').trim();
}

export function FlowRunsView(props: FlowRunsViewProps): JSX.Element {
  const [local] = splitProps(props, [
    'definition',
    'recentRuns',
    'selectedRunId',
    'activeRunId',
    'runStatus',
    'stepStates',
    'stepLogs',
    'onSelectRun',
    'onRerun',
    'onCancelRun',
    'onResumeRun',
  ]);
  const [selectedStepId, setSelectedStepId] = createSignal<string | null>(null);

  const selectedRun = createMemo(() => {
    const id = local.selectedRunId ?? local.activeRunId;
    return local.recentRuns.find((r) => r.id === id) ?? local.recentRuns[0] ?? null;
  });

  const orderedNodes = createMemo(() => {
    const defNodes = local.definition?.nodes ?? [];
    const seen = new Set(defNodes.map((n) => n.id));
    const extras = Object.values(local.stepStates)
      .filter((s) => !seen.has(s.node_id))
      .map((s) => ({
        id: s.node_id,
        kind: s.node_kind,
        title: s.title || s.node_id,
      }));
    return [
      ...defNodes.map((n) => ({ id: n.id, kind: n.kind, title: n.title || n.id })),
      ...extras,
    ];
  });

  createEffect(() => {
    const cur = selectedStepId();
    const nodes = orderedNodes();
    if (cur && nodes.some((n) => n.id === cur)) return;
    const firstActive = nodes.find((n) => local.stepStates[n.id]) ?? nodes[0];
    setSelectedStepId(firstActive?.id ?? null);
  });

  const activeStep = createMemo(() => {
    const id = selectedStepId();
    if (!id) return null;
    const meta = orderedNodes().find((n) => n.id === id);
    const ev = local.stepStates[id];
    const log = combinedStepLog(ev, local.stepLogs[id]);
    return { id, title: meta?.title ?? id, kind: meta?.kind ?? '', ev, log };
  });

  return (
    <div class="flex min-h-0 flex-1 overflow-hidden bg-base">
      <div class="flex w-72 shrink-0 flex-col border-r border-line bg-panel/40">
        <div class="flex items-center justify-between border-b border-line px-3 py-2">
          <span class="text-label">Workflow Runs</span>
          <span class="tnum text-meta text-muted">{local.recentRuns.length}</span>
        </div>
        <div class="flex min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto p-2.5">
          <Show
            when={local.recentRuns.length > 0}
            fallback={
              <EmptyState
                variant="compact"
                title="No workflow runs yet — click Run or arm a trigger"
              />
            }
          >
            <For each={local.recentRuns}>
              {(run) => {
                const isSelected = () => selectedRun()?.id === run.id;
                return (
                  <RowButton
                    onClick={() => local.onSelectRun(run)}
                    class={cn(
                      'flex w-full cursor-pointer flex-col gap-1 rounded-control border px-2.5 py-2 text-left transition-colors',
                      isSelected()
                        ? 'border-accent bg-accent/12 text-fg'
                        : 'border-card-line bg-card text-fg hover:border-accent/50',
                    )}
                  >
                    <div class="flex items-center justify-between gap-2">
                      <span class="truncate text-code text-fg">{run.id}</span>
                      <StatusBadge kind="run" value={run.status} />
                    </div>
                    <div class="flex flex-wrap items-center gap-1.5 text-meta text-muted">
                      <Badge variant="neutral">
                        {(run.trigger_kind || 'manual').replace('trigger.', '')}
                      </Badge>
                      <Show when={run.trigger_ref}>
                        <span class="truncate text-code">{run.trigger_ref}</span>
                      </Show>
                    </div>
                    <span class="text-meta text-muted">{formatRunTimestamp(run.created_at)}</span>
                  </RowButton>
                );
              }}
            </For>
          </Show>
        </div>
      </div>

      <div class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden p-3">
        <Show
          when={selectedRun()}
          fallback={
            <EmptyState
              icon="i-mdi-history"
              title="Select a run to inspect step timeline and live logs"
            />
          }
        >
          {(run) => {
            const effectiveStatus = () =>
              run().id === local.activeRunId && local.runStatus ? local.runStatus : run().status;
            return (
              <div class="flex min-h-0 flex-1 flex-col gap-3">
                <div class="flex flex-wrap items-center justify-between gap-2 rounded-card border border-card-line bg-card px-3 py-2">
                  <div class="flex min-w-0 flex-col gap-0.5">
                    <div class="flex items-center gap-2">
                      <span class="text-title text-fg">{local.definition?.title || run().id}</span>
                      <StatusBadge kind="run" value={effectiveStatus()} />
                    </div>
                    <div class="flex flex-wrap items-center gap-2 text-meta text-muted">
                      <span class="text-code">{run().id}</span>
                      <span>·</span>
                      <span>
                        trigger: {(run().trigger_kind || 'manual').replace('trigger.', '')}
                        {run().trigger_ref ? ` (${run().trigger_ref})` : ''}
                      </span>
                      <Show when={run().inputs_json && run().inputs_json !== '{}'}>
                        <span>·</span>
                        <span class="text-code">inputs: {run().inputs_json}</span>
                      </Show>
                    </div>
                  </div>
                  <div class="flex items-center gap-1.5">
                    <Show when={effectiveStatus() === 'running'}>
                      <Button
                        size="sm"
                        variant="outline"
                        class="text-danger"
                        onClick={() => local.onCancelRun(run().id)}
                      >
                        Cancel
                      </Button>
                    </Show>
                    <Button size="sm" variant="outline" onClick={() => local.onRerun()}>
                      Re-run
                    </Button>
                  </div>
                </div>

                <Show when={effectiveStatus() === 'waiting_human'}>
                  <div class="flex items-center justify-between gap-2 rounded-card border border-warning/40 bg-panel px-3 py-2">
                    <span class="text-body-strong text-fg">
                      Workflow paused at Human CTA — choose how to proceed:
                    </span>
                    <div class="flex items-center gap-1.5">
                      <Button
                        size="sm"
                        variant="primary"
                        onClick={() => local.onResumeRun(run().id, 'approve')}
                      >
                        Approve
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => local.onResumeRun(run().id, 'review')}
                      >
                        Review
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        class="text-danger"
                        onClick={() => local.onResumeRun(run().id, 'stop')}
                      >
                        Stop
                      </Button>
                    </div>
                  </div>
                </Show>

                <div class="flex min-h-0 flex-1 gap-3 overflow-hidden">
                  <div class="flex w-64 shrink-0 flex-col gap-1 overflow-y-auto rounded-card border border-card-line bg-card p-2">
                    <span class="px-1 pb-1 text-label">Steps</span>
                    <For each={orderedNodes()}>
                      {(n) => {
                        const ev = () => local.stepStates[n.id];
                        const status = () => ev()?.status ?? 'pending';
                        const dur = () =>
                          formatDurationMs(ev()?.duration_ms ?? ev()?.output?.duration_ms);
                        return (
                          <RowButton
                            onClick={() => setSelectedStepId(n.id)}
                            class={cn(
                              'flex w-full cursor-pointer items-center justify-between gap-2 rounded-control border px-2 py-1.5 text-left transition-colors',
                              selectedStepId() === n.id
                                ? 'border-accent bg-accent/12 text-fg'
                                : 'border-transparent hover:border-line text-fg',
                            )}
                          >
                            <div class="min-w-0 flex-1">
                              <div class="truncate text-body-strong">{n.title}</div>
                              <div class="truncate text-meta text-muted">{n.kind}</div>
                            </div>
                            <div class="flex shrink-0 flex-col items-end gap-0.5">
                              <Badge variant={toneBadgeVariant(runStatusTone(status()))}>
                                {status()}
                              </Badge>
                              <Show when={dur()}>
                                {(d) => <span class="tnum text-code text-muted">{d()}</span>}
                              </Show>
                            </div>
                          </RowButton>
                        );
                      }}
                    </For>
                  </div>

                  <div class="flex min-h-0 min-w-0 flex-1 flex-col rounded-card border border-card-line bg-card p-3">
                    <Show
                      when={activeStep()}
                      fallback={<EmptyState variant="compact" title="Select a step to view logs" />}
                    >
                      {(step) => (
                        <>
                          <div class="mb-2 flex items-center justify-between gap-2 border-b border-line pb-2">
                            <div class="min-w-0">
                              <div class="truncate text-body-strong text-fg">{step().title}</div>
                              <div class="text-code text-muted">
                                {step().id} · {step().kind}
                              </div>
                            </div>
                            <Button
                              size="sm"
                              variant="ghost"
                              disabled={!step().log}
                              onClick={() =>
                                void writeClipboardText(step().log).then(() =>
                                  toast.success('Copied step log'),
                                )
                              }
                            >
                              Copy Log
                            </Button>
                          </div>
                          <pre class="min-h-0 flex-1 overflow-auto rounded-control border border-card-line bg-base p-3 text-code whitespace-pre-wrap text-fg">
                            {step().log || 'No output recorded for this step yet.'}
                          </pre>
                        </>
                      )}
                    </Show>
                  </div>
                </div>
              </div>
            );
          }}
        </Show>
      </div>
    </div>
  );
}
