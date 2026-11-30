import { Button } from '../../components/ui/button';
import { runStatusTone, toneBadgeVariant } from '../../lib/status-tone';
import { Show, splitProps, type JSX } from 'solid-js';
import { ResizableSplitPane } from '../../components/layout/resizable-split-pane';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { SectionLabel } from '../../components/ui/section-label';
import { cn } from '../../lib/utils';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { ParallelWorkersPane } from './parallel-workers-pane';
import { resolveQueueJobTitle, shortModelLabel } from './queue-progress';
import { QueueProgressHeader } from './queue-progress-header';
import { SequentialQueuePane } from './sequential-queue-pane';
import { TrackerControlsBar } from './tracker-controls-bar';
import { TrackerStreamPane } from './tracker-stream-pane';
import { createTrackerController } from './use-tracker-controller';
import { useAppContext } from '../../context/app-context';
import { openOriginChatForJob } from '../chats/build-flow/origin-session';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { Spinner } from '../../components/ui/spinner';
import { PaneHeader } from '../../components/ui/pane-header';
import { EmptyState } from '../../components/ui/empty-state';

export interface TrackerViewProps {
  readonly boardId?: string;
  readonly repoPath?: string;
}

function jobLabel(
  job: Pick<CanvasQueueJob, 'id' | 'kind' | 'title' | 'issue_id' | 'thought_id' | 'repo_path'>,
): string {
  return resolveQueueJobTitle(job);
}

/**
 * Execution Control Center (`/tracker`):
 * Left: Run-grouped sequential Build/Verify queue + concurrent Parallel Workers
 * with dependency pills, Pause/Resume, and safe reordering.
 * Center: Pre-run dependency/context preview or live streaming agent console.
 * Right (Workbench): Live unified/split git diff.
 */
export function TrackerView(props: TrackerViewProps): JSX.Element {
  const hotkeys = useHotkeyPrefs();
  const [local] = splitProps(props, ['boardId', 'repoPath']);
  const ctrl = createTrackerController(local);
  const [, appActions] = useAppContext();

  return (
    <div class="flex h-full min-h-0 w-full flex-col bg-base text-fg">
      <PaneHeader divider="subtle">
        <span class="i-mdi-pulse size-4 shrink-0 text-muted" aria-hidden="true" />
        <SectionLabel as="h2" class="min-w-0 flex-1 truncate">
          Tracker
        </SectionLabel>
        <Show when={ctrl.runningJobs().length > 1}>
          <Badge variant="success" class="tnum hidden sm:inline-flex">
            {ctrl.runningJobs().length} active
          </Badge>
        </Show>
        <Show when={ctrl.activeJob()}>
          {(job) => (
            <FastTip label={jobLabel(job())}>
              <Badge
                variant={toneBadgeVariant(runStatusTone(job().status))}
                class="tnum hidden sm:inline-flex"
              >
                {jobLabel(job())}
                <Show when={job().model !== ''}>
                  <span class="ml-1 font-mono opacity-80">· {shortModelLabel(job().model)}</span>
                </Show>
              </Badge>
            </FastTip>
          )}
        </Show>
        <Show when={ctrl.paused()}>
          <Badge variant="warning" class="shrink-0">
            paused
          </Badge>
        </Show>
        <Show when={ctrl.loading()}>
          <Spinner size="md" class="text-muted" />
        </Show>
        <FastTip
          label="Toggle Diff & Workbench Sidebar"
          kbd={hotkeys.format('workspace.toggleWorkbench', { emptyAsBlank: true }) || undefined}
        >
          <Button
            variant="outline"
            size="sm"
            onClick={() => ctrl.workbenchStore.toggleForScreen('tracker')}
            aria-label="Toggle Diff & Workbench Sidebar"
            class={cn(
              'flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-control border px-2 text-body-strong transition-colors',
              ctrl.workbenchStore.prefsForScreen('tracker').open
                ? 'border-accent bg-accent-bg text-accent-text'
                : 'border-line bg-panel text-muted hover:text-fg',
            )}
          >
            <span class="i-mdi-dock-right size-3.5" aria-hidden="true" />
            <span>Workbench</span>
            <Show when={ctrl.workbenchStore.changedFileCount() > 0}>
              <span class="tnum rounded-pill bg-panel px-1 text-code text-muted">
                {ctrl.workbenchStore.changedFileCount() > 99
                  ? '99+'
                  : ctrl.workbenchStore.changedFileCount()}
              </span>
            </Show>
          </Button>
        </FastTip>
      </PaneHeader>

      <Show
        when={ctrl.boardId() !== null}
        fallback={
          <EmptyState
            icon="i-mdi-view-dashboard-outline"
            title="No board selected"
            hint="Open a Canvas board in Graph first."
            class="flex-1"
          />
        }
      >
        <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
          <ResizableSplitPane
            storageKey="tracker-split-2col"
            defaultSizes={[34, 66]}
            minSizes={[240, 320]}
          >
            <section aria-label="Build queue" class="flex h-full min-h-0 flex-col bg-sunken">
              <TrackerControlsBar
                statusFilter={ctrl.statusFilter()}
                sequentialCount={ctrl.sequential().length}
                queuedCount={ctrl.totalQueuedCount()}
                runningCount={ctrl.runningJobs().length}
                finishedCount={ctrl.allFinished().length}
                paused={ctrl.paused()}
                busy={ctrl.busy()}
                provider={ctrl.modelSelection.provider()}
                providerOptions={ctrl.modelSelection.providerOptions()}
                model={ctrl.modelSelection.model()}
                modelOptions={ctrl.modelSelection.modelOptions()}
                orchestrator={ctrl.orchestration.agent()}
                allowedSubagents={ctrl.orchestration.allowedSubagents()}
                subagentModels={ctrl.orchestration.subagentModels()}
                fastSubagentModel={ctrl.orchestration.fastSubagentModel()}
                allProvidersDisabled={ctrl.modelSelection.allProvidersDisabled()}
                enqueueKind={ctrl.enqueueKind()}
                worktreeMode={ctrl.worktreeMode()}
                dependsOnId={ctrl.dependsOnId()}
                dependsOnOptions={ctrl.dependsOnOptions()}
                onStatusFilterChange={(next) => ctrl.setStatusFilter(next)}
                onProviderChange={ctrl.modelSelection.setProvider}
                onModelChange={ctrl.modelSelection.setModel}
                onOrchestrationChange={ctrl.orchestration.setOrchestration}
                onEnqueueKindChange={(next) => ctrl.setEnqueueKind(next)}
                onToggleWorktreeMode={() => ctrl.setWorktreeMode((v) => !v)}
                onDependsOnChange={(next) => ctrl.setDependsOnId(next)}
                onRunQueue={() => void ctrl.handleRunQueue()}
                onPauseQueue={() => void ctrl.handlePauseQueue()}
                onEnqueue={(kind) => void ctrl.enqueueKindPayload(kind)}
                onClearFinished={() => void ctrl.handleClearFinished()}
              />

              <QueueProgressHeader
                summary={ctrl.queueSummary()}
                activePhaseLabel={ctrl.activeHeaderPhase()}
                activeElapsed={ctrl.activeElapsedLabel()}
                totalTokens={ctrl.totalQueueTokens()}
                paused={ctrl.paused()}
                runningParallel={ctrl.runningParallel().length}
              />

              <ResizableSplitPane
                direction="vertical"
                storageKey="tracker-queue-vertical"
                defaultSizes={[66, 34]}
                minSizes={[120, 108]}
              >
                <SequentialQueuePane
                  runs={ctrl.groupedSequential().runs}
                  standalone={ctrl.groupedSequential().standalone}
                  jobsById={ctrl.jobsById()}
                  selectedJobId={ctrl.selectedJob()?.id ?? null}
                  livePhases={ctrl.livePhases()}
                  liveTokens={ctrl.liveTokens()}
                  nowMs={ctrl.nowMs()}
                  busy={ctrl.busy()}
                  onSelect={(id) => ctrl.setSelectedId(id)}
                  onMoveStandalone={ctrl.handleMoveStandalone}
                  onDropStandalone={ctrl.handleDropStandalone}
                  onCancel={(id) => void ctrl.handleCancel(id)}
                  onRetryJob={(job) => void ctrl.handleRetryJob(job)}
                  onRetryRun={(runId) => void ctrl.handleRetryRun(runId)}
                  onDelete={(id) => void ctrl.handleDeleteJob(id)}
                  onOpenChat={(job) => void openOriginChatForJob(job, appActions)}
                />
                <ParallelWorkersPane
                  jobs={ctrl.filteredParallel()}
                  selectedJobId={ctrl.selectedJob()?.id ?? null}
                  livePhases={ctrl.livePhases()}
                  liveTokens={ctrl.liveTokens()}
                  nowMs={ctrl.nowMs()}
                  busy={ctrl.busy()}
                  onSelect={(id) => ctrl.setSelectedId(id)}
                  onEnqueueParallel={(kind) => void ctrl.enqueueKindPayload(kind)}
                  onRunParallel={() => void ctrl.handleRunQueue()}
                  onCancel={(id) => void ctrl.handleCancel(id)}
                  onRetry={(job) => void ctrl.handleRetryJob(job)}
                  onDelete={(id) => void ctrl.handleDeleteJob(id)}
                />
              </ResizableSplitPane>
            </section>

            <TrackerStreamPane
              selectedJob={ctrl.selectedJob()}
              selectedDepState={ctrl.selectedDepState()}
              allJobs={ctrl.jobs()}
              showPreRunPreview={ctrl.showPreRunPreview()}
              streamEvents={ctrl.streamEvents()}
              selectedTokens={ctrl.selectedTokens()}
              providerOptions={ctrl.modelSelection.providerOptions()}
              modelsForProvider={ctrl.modelSelection.modelsForProvider}
              busy={ctrl.busy()}
              onSelectJob={(id) => ctrl.setSelectedId(id)}
              onOpenIssue={(id) => void ctrl.actions.openEntity({ kind: 'issue', id })}
              onOpenThought={(id) => void ctrl.actions.openEntity({ kind: 'thought', id })}
              onOpenGantt={ctrl.handleOpenGantt}
              onCancelJob={(id) => void ctrl.handleCancel(id)}
              onCopyLogs={() => void ctrl.handleCopyLogs()}
              onRetryJob={(job) => void ctrl.handleRetryJob(job)}
              onContinueAfterJob={(job) => void ctrl.handleContinueAfterJob(job)}
              onUpdateModel={ctrl.handleUpdateJobModel}
              onUpdateOrchestration={ctrl.handleUpdateJobOrchestration}
              onRunQueue={() => void ctrl.handleRunQueue()}
            />
          </ResizableSplitPane>
        </div>
      </Show>
    </div>
  );
}
