import { type JSX, For, Show } from 'solid-js';
import { Button } from '../../components/ui/button';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import type { LaneKey } from '../../types/issue';
import type { LaneConfig } from './board-model';
import { IssueDetailPanel } from './issue-detail-modal';
import { KanbanLaneColumn } from './kanban-lane';
import { KanbanListView, KanbanToolbar } from './kanban-toolbar';
import { useKanbanController } from './use-kanban-controller';
import { Kbd } from '../../components/ui/kbd';
import { EmptyState } from '../../components/ui/empty-state';
import { Skeleton } from '../../components/ui/skeleton';

function computeLaneGridStyle(
  lanes: readonly LaneConfig[],
  collapsedLanes: readonly LaneKey[],
): JSX.CSSProperties {
  const cols = lanes.map((l) =>
    collapsedLanes.includes(l.key) ? '2.25rem' : 'minmax(14.5rem, 1fr)',
  );
  const minPx =
    lanes.reduce((acc, l) => acc + (collapsedLanes.includes(l.key) ? 36 : 232), 0) +
    Math.max(lanes.length - 1, 0) * 8;
  return { 'grid-template-columns': cols.join(' '), 'min-width': `${minPx}px` };
}

export function KanbanBoard(): JSX.Element {
  const ctrl = useKanbanController();

  const staleBanner = (): JSX.Element => (
    <Show when={ctrl.stale()}>
      <div
        role="status"
        class="mx-2 mt-2 flex items-center gap-2 rounded-card border border-line bg-warning-bg px-3 py-2 text-meta text-warning shrink-0"
      >
        <span class="i-mdi-alert-outline size-4 shrink-0" aria-hidden="true" />
        <TruncateTooltip title={ctrl.staleText()} triggerClass="flex-1 min-w-0 truncate">
          {ctrl.staleText()}
        </TruncateTooltip>
        <FastTip label="Retry loading issues" triggerClass="shrink-0">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => void ctrl.fetchIssues()}
            class="h-auto shrink-0 px-1 py-0.5 font-semibold underline underline-offset-2 hover:no-underline"
          >
            Retry
          </Button>
        </FastTip>
      </div>
    </Show>
  );

  return (
    <div
      class="flex-1 flex flex-col overflow-hidden bg-base outline-none"
      tabIndex={0}
      onKeyDown={ctrl.handleBoardKeyDown}
    >
      <KanbanToolbar
        activeLaneFilter={ctrl.state.activeLaneFilter}
        tierFilter={ctrl.tierFilter()}
        viewMode={ctrl.viewMode()}
        totalCount={ctrl.searchFiltered().length}
        laneCount={(lane) => ctrl.getLaneIssues(lane).length}
        onLaneFilterChange={(f) => ctrl.actions.setActiveLaneFilter(f)}
        onTierFilterChange={ctrl.setTierFilter}
        onViewModeChange={ctrl.setViewMode}
      />
      <Show
        when={ctrl.state.currentRepo !== null && ctrl.state.currentRepo !== ''}
        fallback={
          <div class="flex-1 flex flex-col items-center justify-center">
            <EmptyState
              icon="i-mdi-source-branch"
              title={
                <>
                  Pick a Fabrik repo to view issues (
                  <Kbd hotkey="workspace.projectPicker" variant="inline" />
                  ).
                </>
              }
            />
          </div>
        }
      >
        <Show
          when={ctrl.state.repoInitialized}
          fallback={
            <div class="flex-1 flex flex-col items-center justify-center">
              <EmptyState
                icon="i-mdi-folder-alert-outline"
                title="Initialize the project above to view issues."
              />
            </div>
          }
        >
          <Show
            when={!(ctrl.loading() && ctrl.issues().length === 0)}
            fallback={
              <div
                class="flex-1 overflow-x-auto px-2 py-2"
                role="status"
                aria-label="Loading issues"
              >
                <div
                  class="grid h-full min-h-0 w-full gap-2"
                  style={{ 'grid-template-columns': 'repeat(auto-fit, minmax(15rem, 1fr))' }}
                >
                  <For each={[0, 1, 2, 3]}>
                    {() => (
                      <div class="flex flex-col rounded-floating border border-line bg-panel/40 p-3 gap-2.5">
                        <Skeleton variant="line" class="h-4 w-1/2" />
                        <Skeleton variant="block" class="h-20" />
                        <Skeleton variant="block" class="h-20" />
                        <Skeleton variant="block" class="h-20" />
                      </div>
                    )}
                  </For>
                </div>
                <span class="sr-only">loading {ctrl.repoName()}…</span>
              </div>
            }
          >
            <Show
              when={ctrl.viewMode() === 'list'}
              fallback={
                <>
                  {staleBanner()}
                  <div class="flex-1 min-h-0 overflow-x-auto px-2 py-2">
                    <div
                      class="grid h-full min-h-0 w-full gap-2"
                      style={computeLaneGridStyle(ctrl.kanbanLanes(), ctrl.collapsed())}
                    >
                      <For each={ctrl.kanbanLanes()}>
                        {(lane) => (
                          <KanbanLaneColumn
                            lane={lane}
                            issues={ctrl.getLaneIssues(lane.key)}
                            collapsed={ctrl.collapsed().includes(lane.key)}
                            readyIds={ctrl.readyIds()}
                            selectedId={ctrl.selectedId()}
                            quickDraft={
                              lane.key === 'backlog'
                                ? ctrl.quickBacklogTitle()
                                : ctrl.quickReadyTitle()
                            }
                            quickBusy={ctrl.quickBusy() === lane.key}
                            onToggleCollapse={ctrl.toggleLane}
                            onQuickDraftChange={(v) => {
                              if (lane.key === 'backlog') {
                                ctrl.setQuickBacklogTitle(v);
                              } else {
                                ctrl.setQuickReadyTitle(v);
                              }
                            }}
                            onQuickCreate={(k) => void ctrl.handleQuickCreate(k)}
                            onSelectIssue={(id) => void ctrl.handleSelectIssue(id)}
                          />
                        )}
                      </For>
                    </div>
                  </div>
                </>
              }
            >
              <>
                {staleBanner()}
                <KanbanListView
                  activeLaneFilter={ctrl.state.activeLaneFilter}
                  visibleList={ctrl.visibleList()}
                  totalIssuesCount={ctrl.issues().length}
                  searchQuery={ctrl.state.searchQuery}
                  readyIds={ctrl.readyIds()}
                  selectedId={ctrl.selectedId()}
                  laneOf={ctrl.laneOf}
                  onSelect={(id) => void ctrl.handleSelectIssue(id)}
                />
              </>
            </Show>
          </Show>
        </Show>
      </Show>
      <IssueDetailPanel
        open={ctrl.detailModalOpen()}
        onOpenChange={ctrl.setDetailModalOpen}
        issue={ctrl.selectedIssueDetail()}
        onClaim={ctrl.handleClaim}
        onUnclaim={ctrl.handleUnclaim}
        onCloseIssue={ctrl.handleCloseIssue}
        onTransition={ctrl.handleTransition}
        onUpdateIssue={ctrl.handleUpdateIssue}
        onCreateSubtask={ctrl.handleCreateSubtask}
        onAddComment={ctrl.handleAddComment}
        onAddDep={ctrl.handleAddDep}
      />
    </div>
  );
}
