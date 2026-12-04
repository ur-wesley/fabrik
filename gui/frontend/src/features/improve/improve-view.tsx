import { Show, createMemo, type JSX } from 'solid-js';
import { ResizableSplitPane } from '../../components/layout/resizable-split-pane';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { PaneHeader } from '../../components/ui/pane-header';
import { SectionLabel } from '../../components/ui/section-label';
import {
  SegmentedControl,
  type SegmentedControlOption,
} from '../../components/ui/segmented-control';
import { SelectField, type SelectFieldOption } from '../../components/ui/select';
import { Spinner } from '../../components/ui/spinner';
import { cn } from '../../lib/utils';
import { useAppContext } from '../../context/app-context';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { ImproveDetailPane } from './improve-detail-pane';
import { ImproveList } from './improve-list';
import {
  IMPROVE_FILTERS,
  IMPROVE_SORT_OPTIONS,
  IMPROVE_STATUS_FILTERS,
  isImproveFilter,
  isImproveSort,
  isImproveStatusFilter,
} from './improve-helpers';
import { useImproveController } from './use-improve-controller';

export interface ImproveViewProps {
  readonly boardId?: string;
  readonly repoPath?: string;
}

/**
 * Split-review layout (`/improve`) for async improve suggestions.
 * Left: compact 2-row filter header + dense left-aligned list.
 * Right: code location + numbered snippet + rationale + context-aware actions.
 */
export function ImproveView(props: ImproveViewProps): JSX.Element {
  const [, appActions] = useAppContext();
  const ctrl = useImproveController(props);
  const hotkeys = useHotkeyPrefs();
  const toggleWorkbenchLabel = (): string => {
    const kbd = hotkeys.format('workspace.toggleWorkbench', { emptyAsBlank: true });
    return kbd !== '' ? `Toggle Files & Diff Workbench (${kbd})` : 'Toggle Files & Diff Workbench';
  };

  const statusOptions = createMemo<readonly SegmentedControlOption[]>(() =>
    IMPROVE_STATUS_FILTERS.map((entry) => ({
      value: entry.id,
      label: (
        <span class="inline-flex items-center gap-1">
          <span>{entry.label}</span>
          <span class="tnum text-muted">{ctrl.statusCountFor(entry.id)}</span>
        </span>
      ),
    })),
  );

  const categoryOptions = createMemo<readonly SelectFieldOption[]>(() => {
    const c = ctrl.counts();
    return IMPROVE_FILTERS.map((entry) => {
      const count = entry.id === 'all' ? c.total : (c.byCategory.get(entry.id) ?? 0);
      return {
        value: entry.id,
        label: `${entry.label} (${count})`,
      };
    });
  });

  return (
    <div class="flex h-full min-h-0 w-full flex-col overflow-hidden bg-base text-fg">
      <PaneHeader divider="subtle">
        <span class="i-mdi-auto-fix size-4 shrink-0 text-muted" aria-hidden="true" />
        <SectionLabel as="h2" class="min-w-0 flex-1 truncate">
          Improve
        </SectionLabel>
        <FastTip label={`${ctrl.statusCounts().open} open`}>
          <Badge variant="neutral" class="tnum hidden sm:inline-flex">
            {ctrl.statusCounts().open} open
          </Badge>
        </FastTip>
        <FastTip label={toggleWorkbenchLabel()}>
          <Button
            variant="outline"
            size="sm"
            onClick={() => ctrl.workbenchStore.toggleForScreen('improve')}
            aria-label={toggleWorkbenchLabel()}
            class={cn(
              'flex h-control-md shrink-0 cursor-pointer items-center gap-1 rounded-control border px-2 text-meta font-medium transition-colors',
              ctrl.workbenchStore.prefsForScreen('improve').open
                ? 'border-accent bg-accent-bg text-accent-text'
                : 'border-line bg-panel text-muted hover:text-fg',
            )}
          >
            <span class="i-mdi-dock-right size-3.5" aria-hidden="true" />
            <span>Files & Diff</span>
            <Show when={ctrl.workbenchStore.changedFileCount() > 0}>
              <span class="tnum rounded-pill bg-base px-1 text-code text-muted">
                {ctrl.workbenchStore.changedFileCount() > 99
                  ? '99+'
                  : ctrl.workbenchStore.changedFileCount()}
              </span>
            </Show>
          </Button>
        </FastTip>
        <FastTip
          label="Run read-only AI review on recent changes and Code Graph hubs"
          disabled={ctrl.busyScanning()}
        >
          <Button
            size="sm"
            variant="secondary"
            disabled={ctrl.busyScanning()}
            onClick={ctrl.handleDeepScan}
          >
            <Show
              when={ctrl.deepScanning()}
              fallback={<span class="i-mdi-creation-outline size-4" aria-hidden="true" />}
            >
              <Spinner size="sm" />
            </Show>
            <span>{ctrl.deepScanning() ? 'Deep scanning…' : 'AI Deep Scan'}</span>
          </Button>
        </FastTip>
        <FastTip label="Fast polyglot static + Code Graph scan" disabled={ctrl.busyScanning()}>
          <Button
            size="sm"
            variant="primary"
            disabled={ctrl.busyScanning()}
            onClick={ctrl.handleScan}
          >
            <Show
              when={ctrl.scanning()}
              fallback={<span class="i-mdi-magnify size-4" aria-hidden="true" />}
            >
              <Spinner size="sm" />
            </Show>
            <span>{ctrl.scanning() ? 'Scanning…' : 'Scan'}</span>
          </Button>
        </FastTip>
      </PaneHeader>

      <Show
        when={ctrl.boardId() !== null}
        fallback={
          <EmptyState
            icon="i-mdi-view-dashboard-outline"
            title="No board selected"
            hint="Open a canvas board via Graph first."
            class="flex-1"
          />
        }
      >
        <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
          <ResizableSplitPane storageKey="improve-split" defaultSizes={[40, 60]} minSize={280}>
            <section
              aria-label="Improve suggestions"
              class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-sunken"
            >
              <div class="shrink-0 border-b border-line-subtle px-2.5 py-2">
                <SegmentedControl
                  size="sm"
                  fullWidth
                  aria-label="Filter by status"
                  options={statusOptions()}
                  value={ctrl.statusFilter()}
                  onChange={(next) => {
                    if (isImproveStatusFilter(next)) ctrl.setStatusFilter(next);
                  }}
                />
              </div>
              <div class="flex shrink-0 items-center gap-1.5 border-b border-line-subtle px-2.5 py-1.5">
                <div class="relative flex min-w-0 flex-1 items-center">
                  <span
                    class="i-mdi-magnify pointer-events-none absolute left-2 size-3.5 text-muted"
                    aria-hidden="true"
                  />
                  <Input
                    type="text"
                    size="sm"
                    value={ctrl.search()}
                    onInput={(event) => ctrl.setSearch(event.currentTarget.value)}
                    placeholder="Filter suggestions…"
                    aria-label="Filter suggestions"
                    class={cn('pl-7 text-body', ctrl.search().trim() !== '' && 'pr-7')}
                  />
                  <Show when={ctrl.search().trim() !== ''}>
                    <IconButton
                      icon="i-mdi-close"
                      label="Clear suggestion filter"
                      size="sm"
                      onClick={() => ctrl.setSearch('')}
                      class="absolute right-0.5 size-6"
                    />
                  </Show>
                </div>
                <SelectField
                  size="sm"
                  aria-label="Filter by category"
                  title="Category filter"
                  options={categoryOptions()}
                  value={ctrl.filter()}
                  onChange={(next) => {
                    if (isImproveFilter(next)) ctrl.setFilter(next);
                  }}
                  class="w-36 shrink-0"
                />
                <SelectField
                  size="sm"
                  aria-label="Sort suggestions"
                  title="Sort order"
                  options={IMPROVE_SORT_OPTIONS}
                  value={ctrl.sortBy()}
                  onChange={(next) => {
                    if (isImproveSort(next)) ctrl.setSortBy(next);
                  }}
                  class="w-24 shrink-0"
                />
              </div>

              <ImproveList
                items={ctrl.filtered()}
                totalCount={ctrl.items().length}
                selectedId={ctrl.selected()?.id ?? null}
                statusFilter={ctrl.statusFilter()}
                loading={ctrl.loading()}
                hasActiveFilters={ctrl.hasActiveFilters()}
                onSelect={(id) => ctrl.setSelectedId(id)}
                onMoveSelection={ctrl.moveSelection}
                onResetFilters={ctrl.resetFilters}
              />
            </section>

            <ImproveDetailPane
              selected={ctrl.selected()}
              actingId={ctrl.acting()}
              onImport={ctrl.handleImport}
              onDismiss={(item) => void ctrl.handleDismiss(item)}
              onDelete={ctrl.handleDelete}
              onUndoDismiss={(item) => void ctrl.handleUndoDismiss(item)}
              onOpenInGraph={ctrl.handleOpenInGraph}
              onOpenWorkbenchFiles={ctrl.handleOpenWorkbenchFiles}
              onOpenFile={(fileRef) => appActions.openFileViewer(fileRef)}
            />
          </ResizableSplitPane>
        </div>
      </Show>
    </div>
  );
}
