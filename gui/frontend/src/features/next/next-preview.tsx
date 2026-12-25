/**
 * Next live preview: outcome summary, queue gate, issue acceptance/body,
 * or AI drop triage suggestion — with 1-click triage actions.
 */

import { Show, type JSX } from 'solid-js';
import { ActionBarButton, ActionBarGroup, ActionBarSpacer } from '../../components/ui/action-bar';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { cn } from '../../lib/utils';
import { Badge } from '../../components/ui/badge';
import { SectionLabel } from '../../components/ui/section-label';
import { SectionTitle } from '../../components/issues/detail-sections';
import type {
  CanvasDropItem,
  CanvasImproveItem,
  CanvasOutcome,
  CanvasQueueJob,
  CanvasTriageSuggestion,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { NextAlert } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type { CanvasDecideClassifyOut } from '../../types/canvas';
import type { IssueDetail } from '../../types/issue';
import { DecisionPreview } from './decision-preview';
import { AlertPreview } from './alert-preview';
import { ImprovePreview } from './next-preview-improve';
import { ActionBar, copyText, DismissButton, OutcomePreview } from './next-preview-outcome';
import type { TriageSelection } from './triage-model';
import { EmptyState } from '../../components/ui/empty-state';

export interface NextPreviewActions {
  readonly onRollupOutcome: (outcome: CanvasOutcome, saveToMemory: boolean) => void;
  readonly onClassifyDecision: (thoughtId: string) => void;
  readonly onOpenDecisionInGraph: (thoughtId: string) => void;
  readonly onApplySuggestion: (suggestion: CanvasTriageSuggestion) => void;
  readonly onSendDropToGraph: (drop: CanvasDropItem) => void;
  readonly onOpenIssueAsRoot: (issueId: string) => void;
  readonly onClaimIssue: (issueId: string) => void;
  readonly onEnqueueIssue: (issueId: string) => void;
  readonly onRunVerify: (job: CanvasQueueJob) => void;
  readonly onInspectDiff: (job: CanvasQueueJob) => void;
  readonly onAdoptImprove: (item: CanvasImproveItem, createIssue: boolean) => void;
  readonly onOpenImprove: () => void;
  readonly onDismiss: (selection: TriageSelection) => void;
  readonly onCopyLogs: (job: CanvasQueueJob) => void;
  readonly onOpenChats?: () => void;
  readonly onRetryAlert: (alert: NextAlert) => void;
  readonly onOpenAlertIssue: (issueId: string) => void;
  readonly onSnoozeAlert: (key: string, preset: string) => void;
}

export interface NextPreviewProps {
  readonly selection: TriageSelection | null;
  readonly issueDetail: IssueDetail | null;
  readonly detailLoading: boolean;
  readonly decisionClassification?: CanvasDecideClassifyOut | null;
  readonly suggestion: CanvasTriageSuggestion | null;
  readonly busy: boolean;
  readonly actions: NextPreviewActions;
}

function QueuePreview(props: {
  readonly selection: Extract<TriageSelection, { kind: 'queue' }>;
  readonly busy: boolean;
  readonly actions: NextPreviewActions;
}): JSX.Element {
  const job = (): CanvasQueueJob => props.selection.job;
  const ref = (): string => job().issue_id ?? job().thought_id ?? job().id;
  return (
    <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-3 py-2.5">
      <div class="flex items-center gap-2">
        <span
          class="i-mdi-check-decagram-outline size-4 shrink-0 text-accent-text"
          aria-hidden="true"
        />
        <SectionLabel class="flex-1">
          {job().kind} Gate · {job().status}
        </SectionLabel>
        <Badge variant="info">{job().lane}</Badge>
      </div>
      <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 text-body">
        <dt class="text-muted">Ref</dt>
        <dd class="min-w-0 font-mono text-fg">
          <TruncateTooltip title={ref()} triggerClass="block truncate font-mono text-fg">
            {ref()}
          </TruncateTooltip>
        </dd>
        <dt class="text-muted">Provider</dt>
        <dd class="min-w-0 text-fg">
          <TruncateTooltip
            title={job().provider || 'opencode'}
            triggerClass="block truncate text-fg"
          >
            {job().provider || 'opencode'}
          </TruncateTooltip>
        </dd>
        <dt class="text-muted">Model</dt>
        <dd class="min-w-0 font-mono text-fg">
          <TruncateTooltip
            title={job().model || 'default'}
            triggerClass="block truncate font-mono text-fg"
          >
            {job().model || 'default'}
          </TruncateTooltip>
        </dd>
        <dt class="text-muted">Tokens</dt>
        <dd class="tnum tabular-nums text-fg">{job().tokens_in + job().tokens_out}</dd>
      </dl>
      <Show when={job().log_text.trim() !== ''}>
        <pre class="max-h-48 overflow-auto rounded-card border border-card-line bg-card p-2 text-code text-muted">
          {job().log_text.slice(0, 2000)}
        </pre>
      </Show>
      <ActionBar>
        <ActionBarGroup variant="attached" label="Queue job actions">
          <Show when={job().kind === 'build' && job().status === 'done'}>
            <ActionBarButton
              label="Run Verify"
              tooltip="Enqueue verify gate for this completed build"
              icon="i-mdi-check-decagram-outline"
              variant="primary"
              collapseLabel="never"
              disabled={props.busy}
              onClick={() => props.actions.onRunVerify(job())}
            />
          </Show>
          <Show
            when={
              job().diff_text.trim() !== '' || (job().kind === 'build' && job().status === 'done')
            }
          >
            <ActionBarButton
              label="Inspect Diff"
              tooltip="Open diff review"
              icon="i-mdi-file-compare"
              variant="secondary"
              collapseLabel="auto"
              onClick={() => props.actions.onInspectDiff(job())}
            />
          </Show>
          <ActionBarButton
            label="Copy logs"
            icon="i-mdi-content-copy"
            variant="secondary"
            collapseLabel="auto"
            onClick={() => props.actions.onCopyLogs(job())}
          />
          <Show when={props.actions.onOpenChats !== undefined}>
            <ActionBarButton
              label="Open in Chat"
              icon="i-mdi-forum-outline"
              variant="outline"
              collapseLabel="auto"
              onClick={() => props.actions.onOpenChats?.()}
            />
          </Show>
        </ActionBarGroup>
        <ActionBarSpacer />
        <DismissButton
          selection={props.selection}
          busy={props.busy}
          onDismiss={props.actions.onDismiss}
        />
      </ActionBar>
    </div>
  );
}

function IssuePreview(props: {
  readonly selection: Extract<TriageSelection, { kind: 'issue' }>;
  readonly detail: IssueDetail | null;
  readonly loading: boolean;
  readonly busy: boolean;
  readonly actions: NextPreviewActions;
}): JSX.Element {
  const issue = (): {
    readonly id: string;
    readonly kind: string;
    readonly status: string;
    readonly priority: number;
    readonly title: string;
  } => props.selection.issue;
  const body = (): string => props.detail?.body ?? props.detail?.description ?? '';
  const acceptance = (): string =>
    props.detail?.acceptance ?? props.detail?.acceptance_criteria ?? '';
  return (
    <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-3 py-2.5">
      <div class="flex flex-wrap items-center gap-2">
        <span
          class="i-mdi-checkbox-marked-outline size-4 shrink-0 text-accent-text"
          aria-hidden="true"
        />
        <span class="text-code font-semibold text-muted">{issue().id}</span>
        <Badge variant="purple" class="capitalize">
          {issue().kind}
        </Badge>
        <Badge variant="info" class="capitalize">
          {issue().status}
        </Badge>
        <FastTip label={`Priority ${issue().priority}`}>
          <Badge variant="default">P{issue().priority}</Badge>
        </FastTip>
      </div>
      <h4 class="m-0 text-body font-semibold leading-snug text-fg">{issue().title}</h4>
      <Show when={props.loading}>
        <p class="text-meta italic">Loading issue detail…</p>
      </Show>
      <Show when={!props.loading && body() !== ''}>
        <p class="whitespace-pre-wrap text-meta leading-relaxed">{body().slice(0, 1200)}</p>
      </Show>
      <Show when={!props.loading && acceptance() !== ''}>
        <div>
          <SectionTitle quiet icon="i-mdi-check" label="Acceptance" />
          <p class="mt-1 whitespace-pre-wrap text-body leading-relaxed text-fg">
            {acceptance().slice(0, 1200)}
          </p>
        </div>
      </Show>
      <ActionBar>
        <ActionBarGroup variant="attached" label="Issue triage actions">
          <ActionBarButton
            label="Open as root node"
            tooltip="Open issue as new root node in graph"
            icon="i-mdi-source-commit-start"
            variant="primary"
            collapseLabel="never"
            disabled={props.busy}
            onClick={() => props.actions.onOpenIssueAsRoot(issue().id)}
          />
          <ActionBarButton
            label="Claim"
            tooltip="Claim issue"
            icon="i-mdi-account-plus-outline"
            variant="secondary"
            collapseLabel="auto"
            disabled={props.busy}
            onClick={() => props.actions.onClaimIssue(issue().id)}
          />
          <ActionBarButton
            label="Build queue"
            tooltip="Enqueue into build queue"
            icon="i-mdi-hammer-wrench"
            variant="outline"
            collapseLabel="auto"
            disabled={props.busy}
            onClick={() => props.actions.onEnqueueIssue(issue().id)}
          />
        </ActionBarGroup>
        <ActionBarSpacer />
        <DismissButton
          selection={props.selection}
          busy={props.busy}
          onDismiss={props.actions.onDismiss}
        />
      </ActionBar>
    </div>
  );
}

function DropPreview(props: {
  readonly selection: Extract<TriageSelection, { kind: 'drop' }>;
  readonly suggestion: CanvasTriageSuggestion | null;
  readonly busy: boolean;
  readonly actions: NextPreviewActions;
}): JSX.Element {
  const drop = (): CanvasDropItem => props.selection.drop;
  return (
    <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-3 py-2.5">
      <div class="flex items-center gap-2">
        <span class="i-mdi-tray-arrow-down size-4 shrink-0 text-accent-text" aria-hidden="true" />
        <SectionLabel class="flex-1">Drop · {drop().kind}</SectionLabel>
        <Badge variant="warning">{drop().status}</Badge>
      </div>
      <p class="whitespace-pre-wrap text-body leading-relaxed text-fg">{drop().body}</p>
      <Show
        when={props.suggestion !== null}
        fallback={<EmptyState variant="compact" title="No AI suggestion yet — run AI Triage" />}
      >
        <div class="rounded-card border border-card-line bg-card p-2">
          <SectionTitle quiet icon="i-mdi-auto-fix" label="AI suggestion" />
          <p class="mt-1 text-body text-fg">
            <span class="font-semibold capitalize">{props.suggestion?.action ?? ''}</span>
            <Show when={(props.suggestion?.target_thought_id ?? '') !== ''}>
              <span class="font-mono text-muted">
                {' '}
                → {props.suggestion?.target_thought_id ?? ''}
              </span>
            </Show>
          </p>
          <p class="mt-1 text-meta leading-relaxed">{props.suggestion?.rationale ?? ''}</p>
          <p class="tnum mt-1 text-meta tabular-nums">
            Confidence {(props.suggestion?.confidence ?? 0).toFixed(2)}
          </p>
        </div>
      </Show>
      <ActionBar>
        <ActionBarGroup variant="attached" label="Drop triage actions">
          <Show when={props.suggestion !== null}>
            <ActionBarButton
              label="Apply to graph"
              tooltip="Apply suggestion to graph"
              icon="i-mdi-graph-outline"
              variant="primary"
              collapseLabel="never"
              disabled={props.busy}
              onClick={() => {
                const s = props.suggestion;
                if (s !== null) {
                  props.actions.onApplySuggestion(s);
                }
              }}
            />
          </Show>
          <ActionBarButton
            label="Send to Graph"
            tooltip="Send drop to graph as new node"
            icon="i-mdi-send"
            variant="secondary"
            collapseLabel="auto"
            disabled={props.busy}
            onClick={() => props.actions.onSendDropToGraph(drop())}
          />
          <ActionBarButton
            label="Copy"
            tooltip="Copy drop body"
            icon="i-mdi-content-copy"
            variant="ghost"
            collapseLabel="auto"
            onClick={() => copyText(drop().body, 'Drop body')}
          />
        </ActionBarGroup>
        <ActionBarSpacer />
        <DismissButton
          selection={props.selection}
          busy={props.busy}
          onDismiss={props.actions.onDismiss}
        />
      </ActionBar>
    </div>
  );
}

export function NextPreview(props: NextPreviewProps): JSX.Element {
  return (
    <div class={cn('flex min-h-0 min-w-0 flex-1 flex-col bg-base')}>
      <Show
        when={props.selection !== null}
        fallback={
          <div class="flex flex-1 flex-col items-center justify-center gap-2 px-4 text-center text-muted">
            <span class="i-mdi-eye-outline size-8" aria-hidden="true" />
            <p class="text-body">Pick an entry for live preview and actions.</p>
          </div>
        }
      >
        <Show when={props.selection?.kind === 'outcome' ? props.selection : null}>
          {(sel) => (
            <OutcomePreview
              selection={sel()}
              busy={props.busy}
              onRollupOutcome={props.actions.onRollupOutcome}
              onDismiss={props.actions.onDismiss}
            />
          )}
        </Show>
        <Show when={props.selection?.kind === 'decision' ? props.selection : null}>
          {(sel) => (
            <DecisionPreview
              selection={sel()}
              classification={props.decisionClassification ?? null}
              busy={props.busy}
              onOpenInGraph={props.actions.onOpenDecisionInGraph}
              onClassify={props.actions.onClassifyDecision}
              onDismiss={props.actions.onDismiss}
            />
          )}
        </Show>
        <Show when={props.selection?.kind === 'alert' ? props.selection : null}>
          {(sel) => <AlertPreview selection={sel()} busy={props.busy} actions={props.actions} />}
        </Show>
        <Show when={props.selection?.kind === 'queue' ? props.selection : null}>
          {(sel) => <QueuePreview selection={sel()} busy={props.busy} actions={props.actions} />}
        </Show>
        <Show when={props.selection?.kind === 'issue' ? props.selection : null}>
          {(sel) => (
            <IssuePreview
              selection={sel()}
              detail={props.issueDetail}
              loading={props.detailLoading}
              busy={props.busy}
              actions={props.actions}
            />
          )}
        </Show>
        <Show when={props.selection?.kind === 'improve' ? props.selection : null}>
          {(sel) => (
            <ImprovePreview
              selection={sel()}
              busy={props.busy}
              onAdoptImprove={props.actions.onAdoptImprove}
              onOpenImprove={props.actions.onOpenImprove}
              onDismiss={props.actions.onDismiss}
            />
          )}
        </Show>
        <Show when={props.selection?.kind === 'drop' ? props.selection : null}>
          {(sel) => (
            <DropPreview
              selection={sel()}
              suggestion={props.suggestion}
              busy={props.busy}
              actions={props.actions}
            />
          )}
        </Show>
      </Show>
    </div>
  );
}
