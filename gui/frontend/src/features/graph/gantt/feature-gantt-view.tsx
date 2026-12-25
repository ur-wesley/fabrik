import { Show, type JSX } from 'solid-js';
import { FastTip } from '../../../components/ui/action-tooltip';
import { DiffReviewPanel } from '../../../components/diff-inspector/diff-fullscreen-dialog';
import { Button } from '../../../components/ui/button';
import { GanttInspector } from './gantt-inspector';
import { GanttSummaryStrip } from './gantt-summary-strip';
import { GanttTimeline } from './gantt-timeline';
import { FeatureGanttToolbar } from './gantt-toolbar';
import { useFeatureGantt } from './use-feature-gantt';
import { Spinner } from '../../../components/ui/spinner';
import { routeChatOpen } from '../../../lib/chat-open-route';

export interface FeatureGanttViewProps {
  readonly boardId: string;
  readonly rootThoughtId: string;
  readonly repoPath?: string;
  readonly onBackToCanvas: (rootThoughtId?: string) => void;
  readonly onSelectRoot: (rootThoughtId: string) => void;
}

export function FeatureGanttView(props: FeatureGanttViewProps): JSX.Element {
  const vm = useFeatureGantt({
    boardId: () => props.boardId,
    rootThoughtId: () => props.rootThoughtId,
    repoPath: () => props.repoPath,
  });

  return (
    <div class="flex h-full min-h-0 w-full flex-1 flex-col overflow-hidden bg-base">
      <FeatureGanttToolbar
        activeRootId={vm.activeRootId()}
        activeRootTitle={vm.snapshot()?.root_thought.title ?? ''}
        rootOptions={vm.rootOptions()}
        groupMode={vm.groupMode()}
        showMilestones={vm.showMilestones()}
        showPlanned={vm.showPlanned()}
        showArchived={vm.showArchived()}
        zoomPreset={vm.zoomPreset()}
        plannedCount={vm.stats().planned}
        failedRunId={vm.latestFailedRunId()}
        busy={vm.busy()}
        onBackToCanvas={() => props.onBackToCanvas(vm.activeRootId())}
        onSelectRoot={props.onSelectRoot}
        onGroupModeChange={vm.setGroupMode}
        onToggleMilestones={() => vm.setShowMilestones((p) => !p)}
        onTogglePlanned={() => vm.setShowPlanned((p) => !p)}
        onToggleArchived={() => vm.setShowArchived((p) => !p)}
        onSelectPreset={(preset) => {
          vm.setZoomPreset(preset);
          vm.setZoomFactor(1);
        }}
        onZoomStep={(factor) => vm.setZoomFactor((z) => Math.max(0.5, Math.min(6, z * factor)))}
        onJumpToNow={() => vm.setScrollNowTrigger((n) => n + 1)}
        onRetryFailed={vm.handleRetryRun}
        onBuildSubtree={vm.handleBuildSubtree}
      />

      <Show when={vm.snapshot()}>
        {(snap) => (
          <GanttSummaryStrip
            snapshot={snap()}
            stats={vm.stats()}
            projectedFinishLabel={vm.projectedFinishLabel()}
          />
        )}
      </Show>

      <Show when={vm.snapshot()?.has_dependency_cycle === true}>
        <div
          role="alert"
          class="flex shrink-0 items-center gap-2 border-b border-warning/30 bg-warning-bg px-3 py-1.5 text-body text-warning"
        >
          <span class="i-mdi-alert-outline size-4 shrink-0" aria-hidden="true" />
          <span>{vm.snapshot()?.cycle_warning}</span>
        </div>
      </Show>

      <Show when={vm.loading()}>
        <div class="flex flex-1 items-center justify-center gap-2 text-meta">
          <Spinner size="md" class="size-5" />
          Loading feature integration timeline…
        </div>
      </Show>

      <Show when={!vm.loading() && vm.error() !== null}>
        <div class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
          <span class="i-mdi-alert-circle-outline size-8 text-danger" aria-hidden="true" />
          <p class="text-body-strong text-fg">Failed to load Feature Gantt</p>
          <p class="max-w-md text-meta">{vm.error()}</p>
          <div class="flex items-center gap-2">
            <FastTip label="Retry loading feature timeline">
              <Button
                variant="outline"
                size="sm"
                onClick={() => void vm.loadSnapshot(props.boardId, props.rootThoughtId, false)}
              >
                Retry
              </Button>
            </FastTip>
            <FastTip label="Back to spatial Canvas">
              <Button variant="primary" size="sm" onClick={() => props.onBackToCanvas()}>
                Back to Canvas
              </Button>
            </FastTip>
          </div>
        </div>
      </Show>

      <Show when={!vm.loading() && vm.error() === null && vm.snapshot() !== null}>
        <div class="flex min-h-0 flex-1 overflow-hidden">
          <Show
            when={vm.lanes().length > 0}
            fallback={
              <div class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
                <span class="i-mdi-chart-gantt size-8 text-muted" aria-hidden="true" />
                <p class="text-body-strong text-fg">
                  No integration timeline items yet for this feature
                </p>
                <p class="max-w-md text-meta">
                  Split this root node into tasks or enqueue a build to visualize past, live, and
                  scheduled steps here.
                </p>
                <FastTip label="Back to spatial Canvas">
                  <Button
                    variant="primary"
                    size="sm"
                    onClick={() => props.onBackToCanvas(vm.activeRootId())}
                  >
                    Back to Canvas
                  </Button>
                </FastTip>
              </div>
            }
          >
            <GanttTimeline
              lanes={vm.lanes()}
              dependencies={vm.snapshot()?.dependencies ?? []}
              window={vm.timeWindow()}
              nowMs={vm.nowMs()}
              zoomFactor={vm.zoomFactor()}
              groupMode={vm.groupMode()}
              selectedId={vm.selectedId()}
              liveTokens={vm.liveTokens()}
              scrollNowTrigger={vm.scrollNowTrigger()}
              onSelect={vm.setSelection}
              onOpenThought={(thoughtId) => {
                vm.appActions.navigateCanvas({
                  sub: 'viewport',
                  boardId: props.boardId,
                  thoughtId,
                });
              }}
              onOpenIssue={(issueId) =>
                void vm.appActions.openEntity({ kind: 'issue', id: issueId })
              }
            />
          </Show>

          <GanttInspector
            selection={vm.selection()}
            nowMs={vm.nowMs()}
            liveTokens={vm.liveTokens()}
            livePhases={vm.livePhases()}
            busy={vm.busy()}
            onClose={() => vm.setSelection(null)}
            onOpenJob={(jobId) => void vm.appActions.openEntity({ kind: 'queue', id: jobId })}
            onInspectDiff={vm.handleInspectDiff}
            onRetryRun={vm.handleRetryRun}
            onCancelJob={vm.handleCancelJob}
            onBuildSubtree={vm.handleBuildSubtree}
            onOpenThought={(thoughtId) => {
              vm.appActions.navigateCanvas({
                sub: 'viewport',
                boardId: props.boardId,
                thoughtId,
              });
            }}
            onOpenIssue={(issueId) => void vm.appActions.openEntity({ kind: 'issue', id: issueId })}
            onOpenChat={(sessionId) =>
              routeChatOpen({
                threadId: sessionId,
                navigate: () => {
                  void vm.appActions.openEntity({ kind: 'chat', id: sessionId });
                },
              })
            }
          />

          <DiffReviewPanel
            open={vm.diffJob() !== null}
            onOpenChange={(open: boolean) => {
              if (!open) {
                vm.setDiffJob(null);
              }
            }}
            title={vm.diffJob()?.title || `Diff · ${vm.diffJob()?.id ?? ''}`}
            diff={vm.diffJob()?.diff_text ?? ''}
            repoPath={props.repoPath ?? ''}
            hasJob={vm.diffJob() !== null}
          />
        </div>
      </Show>
    </div>
  );
}
