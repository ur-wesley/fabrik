/**
 * NextView: Triage & Fokus-Inbox (45% list / 55% live preview).
 * Pending roll-up outcomes, verify/build gates, ready Fabrik issues,
 * unsorted drop thoughts + AI triage — with 1-click actions + Undo toasts.
 */

import { Show, splitProps, type JSX } from 'solid-js';
import { ResizableSplitPane } from '../../components/layout/resizable-split-pane';
import { isChatAvailable } from '../../lib/embed';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { TriageList } from './triage-list';
import { NextPreview } from './next-preview';
import { useNextController } from './use-next-controller';
import { splitPaneKey } from '../../core/constants';
import { HotkeyKbd } from '../../components/hotkey-kbd';
import { PaneHeader } from '../../components/ui/pane-header';
import { Spinner } from '../../components/ui/spinner';
import { Skeleton } from '../../components/ui/skeleton';

export interface NextViewProps {
  readonly projectId?: string;
  readonly boardId?: string;
  readonly repoPath?: string;
}

export function NextView(props: NextViewProps): JSX.Element {
  const [local] = splitProps(props, ['projectId', 'boardId', 'repoPath']);
  const ctrl = useNextController(local);

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-base">
      <PaneHeader divider="subtle">
        <span class="i-mdi-inbox-arrow-down size-4 shrink-0 text-muted" aria-hidden="true" />
        <h2 class="m-0 min-w-0 flex-1 truncate text-label">Triage and Focus Inbox</h2>
        <Badge variant="default" class="tnum tabular-nums">
          {ctrl.total()}
        </Badge>
        <Show when={ctrl.boardCtx() === null && !ctrl.loading()}>
          <Badge variant="warning">no board</Badge>
        </Show>
        <FastTip
          label="Cluster unsorted drops with AI against the graph"
          disabled={ctrl.triaging() || ctrl.boardCtx() === null}
        >
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={ctrl.triaging() || ctrl.boardCtx() === null}
            onClick={() => void ctrl.handleTriage()}
          >
            <Show
              when={ctrl.triaging()}
              fallback={<span class="i-mdi-auto-fix size-4" aria-hidden="true" />}
            >
              <Spinner size="md" />
            </Show>
            <span>AI Triage</span>
          </Button>
        </FastTip>
        <IconButton
          label="Refresh"
          aria-label="Refresh"
          disabled={ctrl.loading()}
          onClick={() => void ctrl.fetchAll()}
          class="inline-flex size-7 items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50"
        >
          <span class="i-mdi-refresh size-4" aria-hidden="true" />
        </IconButton>
      </PaneHeader>
      <Show when={ctrl.loadError() !== null}>
        <div
          role="alert"
          class="mx-2 mt-2 flex shrink-0 items-center gap-2 rounded-card border border-line bg-warning-bg px-3 py-2 text-body text-warning"
        >
          <span class="i-mdi-alert-outline size-4 shrink-0" aria-hidden="true" />
          <TruncateTooltip title={ctrl.loadError() ?? ''} triggerClass="min-w-0 flex-1 truncate">
            {ctrl.loadError() ?? ''}
          </TruncateTooltip>
          <FastTip label="Retry loading">
            <Button
              variant="outline"
              size="sm"
              onClick={() => void ctrl.fetchAll()}
              aria-label="Retry loading"
              class="shrink-0 cursor-pointer font-semibold underline underline-offset-2 hover:no-underline"
            >
              Retry
            </Button>
          </FastTip>
        </div>
      </Show>
      <Show
        when={ctrl.repo() !== null && ctrl.repo() !== ''}
        fallback={
          <div class="flex flex-1 flex-col items-center justify-center gap-2 text-muted">
            <span class="i-mdi-source-branch size-8" aria-hidden="true" />
            <p class="text-body">
              Pick a Fabrik repo to triage (
              <HotkeyKbd hotkey="workspace.projectPicker" variant="inline" />
              ).
            </p>
          </div>
        }
      >
        <Show
          when={!ctrl.loading() || ctrl.rows().length > 0}
          fallback={
            <div
              class="flex flex-1 gap-2 overflow-hidden p-2"
              role="status"
              aria-label="Loading inbox"
            >
              <div class="flex w-[45%] flex-col gap-1.5">
                <Skeleton variant="block" class="h-16" />
                <Skeleton variant="block" class="h-16" />
                <Skeleton variant="block" class="h-16" />
              </div>
              <div class="flex flex-1 flex-col gap-1.5">
                <Skeleton variant="line" class="h-8 w-2/3" />
                <Skeleton variant="block" class="h-32" />
              </div>
            </div>
          }
        >
          <ResizableSplitPane
            direction="horizontal"
            defaultSizes={[45, 55]}
            minSize={240}
            storageKey={splitPaneKey('next')}
          >
            <div class="flex h-full min-h-0 min-w-0 flex-col overflow-hidden bg-sunken">
              <TriageList
                rows={ctrl.rows()}
                selectedId={ctrl.selectedId()}
                dismissedCount={ctrl.dismissedTotal()}
                active={ctrl.screen() === 'next'}
                onSelect={ctrl.setSelectedId}
                onDismiss={ctrl.handleDismiss}
                onResetDismissed={ctrl.handleResetDismissed}
              />
            </div>
            <div class="flex h-full min-h-0 min-w-0 flex-col overflow-hidden border-l border-line-subtle surface-workspace">
              <NextPreview
                selection={ctrl.selected()}
                issueDetail={ctrl.issueDetail()}
                detailLoading={ctrl.detailLoading()}
                decisionClassification={ctrl.selectedDecisionClassification()}
                suggestion={ctrl.selectedSuggestion()}
                busy={ctrl.previewBusy()}
                actions={{
                  onRollupOutcome: (outcome, saveToMemory) =>
                    void ctrl.handleRollupOutcome(outcome, saveToMemory),
                  onClassifyDecision: (id) => void ctrl.handleClassifyDecision(id),
                  onOpenDecisionInGraph: ctrl.handleOpenDecisionInGraph,
                  onApplySuggestion: (s) => void ctrl.handleApplySuggestion(s),
                  onSendDropToGraph: (drop) => ctrl.handleSendDropToGraph(drop),
                  onOpenIssueAsRoot: (id) => void ctrl.openIssueAsRoot(id),
                  onClaimIssue: (id) => void ctrl.handleClaimIssue(id),
                  onEnqueueIssue: (id) => void ctrl.handleEnqueueIssue(id),
                  onRunVerify: (job) => void ctrl.handleRunVerify(job),
                  onInspectDiff: (job) => ctrl.handleInspectDiff(job),
                  onAdoptImprove: (item, createIssue) =>
                    void ctrl.handleAdoptImprove(item, createIssue),
                  onOpenImprove: () => ctrl.handleOpenImprove(),
                  onDismiss: ctrl.handleDismiss,
                  onCopyLogs: (job) => ctrl.handleCopyLogs(job),
                  onOpenChats: isChatAvailable() ? () => ctrl.handleOpenChats() : undefined,
                  onRetryAlert: (alert) => void ctrl.retryAlertRun(alert),
                  onOpenAlertIssue: (id) => void ctrl.openIssueAsRoot(id),
                  onSnoozeAlert: (key, preset) => void ctrl.snoozeAlert(key, preset),
                }}
              />
            </div>
          </ResizableSplitPane>
        </Show>
      </Show>
    </div>
  );
}
