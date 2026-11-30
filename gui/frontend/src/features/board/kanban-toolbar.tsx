import { For, type JSX, Show } from 'solid-js';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { cn } from '../../lib/utils';
import type { Issue, LaneKey } from '../../types/issue';
import { IssueListRow, ListHeaderRow } from './issue-card';
import { type BoardViewMode, FILTERS, LANES, type TierFilter } from './board-model';
import { EmptyState } from '../../components/ui/empty-state';

export interface KanbanToolbarProps {
  readonly activeLaneFilter: LaneKey | 'all';
  readonly tierFilter: TierFilter;
  readonly viewMode: BoardViewMode;
  readonly totalCount: number;
  readonly laneCount: (lane: LaneKey) => number;
  readonly onLaneFilterChange: (filter: LaneKey | 'all') => void;
  readonly onTierFilterChange: (tier: TierFilter) => void;
  readonly onViewModeChange: (mode: BoardViewMode) => void;
}

function isLaneFilter(value: string): value is LaneKey | 'all' {
  return value === 'all' || LANES.some((lane) => lane.key === value);
}

function isTierFilter(value: string): value is TierFilter {
  return value === 'all' || value === 'human' || value === 'agent';
}

function isViewMode(value: string): value is BoardViewMode {
  return value === 'list' || value === 'kanban';
}

export function KanbanToolbar(props: KanbanToolbarProps): JSX.Element {
  return (
    <div class="sticky top-0 z-10 flex h-8 shrink-0 items-center gap-1 overflow-x-auto bg-base px-2">
      <SegmentedControl
        aria-label="Lane filter"
        size="sm"
        class="min-w-0 shrink-0"
        value={props.activeLaneFilter}
        onChange={(value) => {
          if (isLaneFilter(value)) props.onLaneFilterChange(value);
        }}
        options={FILTERS.map((chip) => ({
          value: chip.key,
          icon: <span class={cn(chip.icon, 'size-3.5')} aria-hidden="true" />,
          label: (
            <>
              <span>{chip.label}</span>
              <span class="tabular-nums opacity-70">
                {chip.key === 'all' ? props.totalCount : props.laneCount(chip.key)}
              </span>
            </>
          ),
        }))}
      />
      <div class="flex-1" />
      <SegmentedControl
        aria-label="Ticket tier"
        size="sm"
        class="mr-1 shrink-0"
        value={props.tierFilter}
        onChange={(value) => {
          if (isTierFilter(value)) props.onTierFilterChange(value);
        }}
        options={[
          { value: 'all', label: 'All' },
          { value: 'human', label: 'Product' },
          { value: 'agent', label: 'Agent' },
        ]}
      />
      <SegmentedControl
        aria-label="View mode"
        size="sm"
        class="shrink-0"
        value={props.viewMode}
        onChange={(value) => {
          if (isViewMode(value)) props.onViewModeChange(value);
        }}
        options={[
          {
            value: 'list',
            label: <span class="sr-only">List view</span>,
            icon: <span class="i-mdi-format-list-bulleted size-4" aria-hidden="true" />,
          },
          {
            value: 'kanban',
            label: <span class="sr-only">Kanban view</span>,
            icon: <span class="i-mdi-view-dashboard-outline size-4" aria-hidden="true" />,
          },
        ]}
      />
    </div>
  );
}

export interface KanbanListViewProps {
  readonly activeLaneFilter: LaneKey | 'all';
  readonly visibleList: readonly Issue[];
  readonly totalIssuesCount: number;
  readonly searchQuery: string;
  readonly readyIds: ReadonlySet<string>;
  readonly selectedId: string | null;
  readonly laneOf: (issue: Issue) => LaneKey;
  readonly onSelect: (id: string) => void;
}

export function KanbanListView(props: KanbanListViewProps): JSX.Element {
  return (
    <div class="flex-1 overflow-y-auto">
      <Show
        when={props.activeLaneFilter === 'all'}
        fallback={
          <div>
            <ListHeaderRow />
            <div class="divide-y divide-line">
              <For each={props.visibleList}>
                {(issue) => (
                  <IssueListRow
                    issue={issue}
                    isReady={props.readyIds.has(issue.id)}
                    isSelected={props.selectedId === issue.id}
                    onSelect={props.onSelect}
                  />
                )}
              </For>
            </div>
          </div>
        }
      >
        <ListHeaderRow />
        <For each={LANES}>
          {(lane) => {
            const rows = () => props.visibleList.filter((i) => props.laneOf(i) === lane.key);
            return (
              <Show when={rows().length > 0}>
                <div class="sticky top-7 z-[1] flex h-7 items-center gap-2 bg-base px-2.5 text-label border-b border-line">
                  <span class={cn('size-1.5 rounded-pill', lane.dotColor)} aria-hidden="true" />
                  <span>{lane.label}</span>
                  <span class="tabular-nums opacity-70">{rows().length}</span>
                </div>
                <div class="divide-y divide-line">
                  <For each={rows()}>
                    {(issue) => (
                      <IssueListRow
                        issue={issue}
                        isReady={props.readyIds.has(issue.id)}
                        isSelected={props.selectedId === issue.id}
                        onSelect={props.onSelect}
                      />
                    )}
                  </For>
                </div>
              </Show>
            );
          }}
        </For>
      </Show>
      <Show when={props.visibleList.length === 0}>
        <Show
          when={props.searchQuery.trim() === '' && props.totalIssuesCount === 0}
          fallback={<EmptyState variant="compact" title="No issues match" />}
        >
          <EmptyState
            icon="i-mdi-inbox-outline"
            title="No issues yet"
            hint={'Create one with + New, or `fabrik issue create "title" --json`.'}
          />
        </Show>
      </Show>
    </div>
  );
}
