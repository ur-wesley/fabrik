/**
 * TasksView: Fabrik-native task backlog + queue management.
 * Dense `@tanstack/solid-table` view (J/K) switchable with a flat
 * tonal status board — backed 1:1 by `.fabrik/issues.db`.
 */

import { lazy, Match, Switch, Show, splitProps, Suspense, type JSX } from 'solid-js';
import { SkeletonList } from '../../components/ui/skeleton';
import { requestProjectPickerIntent } from '../workspace/project-picker-intent';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { Button } from '../../components/ui/button';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { TaskList } from './task-list';
import { TaskBoard } from './task-board';
import { TasksToolbar } from './tasks-toolbar';
import { useTasksController } from './use-tasks-controller';
import { HotkeyKbd } from '../../components/hotkey-kbd';

// Detail/create panels carry `@tanstack/solid-form` + `RichMarkdown`, so they load
// only when a panel is actually opened.
const LazyIssueDetailPanel = lazy(() =>
  import('../../components/issues/issue-detail-modal').then((m) => ({
    default: m.IssueDetailPanel,
  })),
);
const LazyCreateIssuePanel = lazy(() =>
  import('../../components/issues/create-issue-modal').then((m) => ({
    default: m.CreateIssuePanel,
  })),
);

export interface TasksViewProps {
  readonly projectId?: string;
  readonly boardId?: string;
}

export function TasksView(props: TasksViewProps): JSX.Element {
  const [local] = splitProps(props, ['projectId', 'boardId']);
  const ctrl = useTasksController(local);
  const permissions = useRemotePermissions();
  const canCreate = () =>
    ctrl.repoActive() && !ctrl.initialLoading() && permissions.can(Capability.CapEdit);
  const openCreate = () => {
    ctrl.setDetailOpen(false);
    ctrl.setCreateOpen(true);
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-base">
      <TasksToolbar
        count={ctrl.filtered().length}
        filters={ctrl.filters()}
        allLabels={ctrl.allLabels()}
        searchQuery={ctrl.searchQuery()}
        view={ctrl.view()}
        hasBoard={ctrl.boardCtx() !== null}
        loading={ctrl.loading()}
        onFiltersChange={ctrl.setFilters}
        onSearchChange={(q) => ctrl.actions.setSearchQuery(q)}
        onRefresh={() => void ctrl.fetchAll(true)}
        onViewChange={ctrl.setView}
        onOpenCreate={openCreate}
        canCreate={canCreate()}
        onClearAll={ctrl.clearAllFilters}
      />
      <Show when={ctrl.repoActive() && ctrl.loadError() !== null}>
        <div
          role="alert"
          class="mx-2 mt-2 flex shrink-0 items-center gap-2 rounded-card border border-line bg-warning-bg px-3 py-2 text-body text-warning"
        >
          <span class="i-mdi-alert-outline size-4 shrink-0" aria-hidden="true" />
          <TruncateTooltip title={ctrl.loadError() ?? ''} triggerClass="min-w-0 flex-1 truncate">
            {ctrl.loadError() ?? ''}
          </TruncateTooltip>
          <FastTip label="Retry loading issues" triggerClass="shrink-0">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => void ctrl.fetchAll(true)}
              class="shrink-0 font-semibold underline underline-offset-2 hover:no-underline"
            >
              Retry
            </Button>
          </FastTip>
        </div>
      </Show>
      <Switch
        fallback={
          <div class="flex flex-1 flex-col items-center justify-center gap-2 p-4 text-center text-muted">
            <span class="i-mdi-filter-off-outline size-8" aria-hidden="true" />
            <h3 class="text-title text-fg">No matching tasks</h3>
            <p>
              Filters hide {ctrl.issues().length} {ctrl.issues().length === 1 ? 'task' : 'tasks'} in
              this project.
            </p>
            <Button onClick={ctrl.clearAllFilters}>Clear all filters</Button>
          </div>
        }
      >
        <Match when={!ctrl.repoActive()}>
          <div class="flex flex-1 flex-wrap items-center justify-center gap-2">
            <Show when={ctrl.repo()}>
              <span class="text-body text-muted">Set up this project or choose another.</span>
            </Show>
            <Button
              onClick={() => {
                requestProjectPickerIntent({ mode: 'browse' });
                ctrl.actions.setPicker(true);
              }}
            >
              Choose project
            </Button>
            <HotkeyKbd hotkey="workspace.projectPicker" variant="inline" />
          </div>
        </Match>
        <Match when={ctrl.initialLoading()}>
          <SkeletonList count={5} label="Loading tasks" />
        </Match>
        <Match when={ctrl.issues().length === 0 && ctrl.issueLoadFailed()}>{null}</Match>
        <Match when={ctrl.issues().length === 0 && !canCreate()}>
          <div class="flex flex-1 flex-col items-center justify-center gap-2 p-4 text-center text-muted">
            <h3 class="text-title text-fg">No tasks yet</h3>
            <p>Tasks will appear here when an editor creates them.</p>
          </div>
        </Match>
        <Match when={ctrl.filtered().length > 0 || ctrl.issues().length === 0}>
          <Show when={ctrl.issues().length === 0}>
            <div class="flex flex-wrap items-center justify-center gap-3 p-3">
              <h3 class="text-title text-fg">No tasks yet</h3>
              <Button onClick={openCreate}>Create first task</Button>
            </div>
          </Show>
          <Show
            when={ctrl.view() === 'table'}
            fallback={
              <TaskBoard
                issues={ctrl.filtered()}
                readyIds={ctrl.readyIds()}
                queuedIds={ctrl.queuedIds()}
                hasBoard={ctrl.boardCtx() !== null}
                latestJobByIssueId={ctrl.latestJobByIssueId()}
                thoughtsByIssueId={ctrl.thoughtsByIssueId()}
                selectedId={ctrl.selectedId()}
                onSelect={(id) => void ctrl.handleSelectIssue(id)}
                onHighlight={ctrl.handleHighlight}
                onOpenJob={(jobId) => void ctrl.actions.openEntity({ kind: 'queue', id: jobId })}
                onOpenThought={(thoughtId) =>
                  void ctrl.actions.openEntity({ kind: 'thought', id: thoughtId })
                }
                onQuickCreate={canCreate() ? ctrl.handleQuickCreate : undefined}
                actions={ctrl.tableActions}
              />
            }
          >
            <TaskList
              issues={ctrl.filtered()}
              laneOf={ctrl.laneOf}
              onSetPriority={ctrl.handleSetPriority}
              onQuickCreate={canCreate() ? ctrl.handleQuickCreate : undefined}
              hasBoard={ctrl.boardCtx() !== null}
              latestJobByIssueId={ctrl.latestJobByIssueId()}
              thoughtsByIssueId={ctrl.thoughtsByIssueId()}
              selectedId={ctrl.selectedId()}
              onSelect={(id) => void ctrl.handleSelectIssue(id)}
              onHighlight={ctrl.handleHighlight}
              onOpenJob={(jobId) => void ctrl.actions.openEntity({ kind: 'queue', id: jobId })}
              onOpenThought={(thoughtId) =>
                void ctrl.actions.openEntity({ kind: 'thought', id: thoughtId })
              }
              actions={ctrl.tableActions}
            />
          </Show>
        </Match>
      </Switch>
      <Show when={ctrl.detailOpen()}>
        <Suspense>
          <LazyIssueDetailPanel
            open={ctrl.detailOpen()}
            onOpenChange={ctrl.setDetailOpen}
            issue={ctrl.detail()}
            linkedJobs={ctrl.detailLinkedJobs()}
            linkedThoughts={ctrl.detailLinkedThoughts()}
            onOpenJob={(jobId) => {
              ctrl.setDetailOpen(false);
              void ctrl.actions.openEntity({ kind: 'queue', id: jobId });
            }}
            onOpenThought={(thoughtId) => {
              ctrl.setDetailOpen(false);
              void ctrl.actions.openEntity({ kind: 'thought', id: thoughtId });
            }}
            onEnqueueBuild={(id) => void ctrl.handleEnqueue(id)}
            onOpenRoot={(id) => {
              ctrl.setDetailOpen(false);
              void ctrl.handleOpenRoot(id);
            }}
            onClaim={ctrl.handleClaim}
            onUnclaim={ctrl.handleUnclaim}
            onCloseIssue={ctrl.handleCloseIssue}
            onTransition={ctrl.handleTransition}
            onUpdateIssue={ctrl.handleUpdateIssue}
            onCreateSubtask={ctrl.handleCreateSubtask}
            onAddComment={ctrl.handleAddComment}
            onAddDep={ctrl.handleAddDep}
          />
        </Suspense>
      </Show>
      <Show when={ctrl.createOpen()}>
        <Suspense>
          <LazyCreateIssuePanel
            open={ctrl.createOpen()}
            onOpenChange={ctrl.setCreateOpen}
            onSubmit={ctrl.handleCreate}
            issues={ctrl.issues()}
          />
        </Suspense>
      </Show>
    </div>
  );
}
