import { Show, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { SegmentedControl } from '../../components/ui/segmented-control';
import type { TierFilter } from '../board/board-model';
import type { TasksViewMode } from './task-model';
import { PaneHeader } from '../../components/ui/pane-header';

export type StatusFilter =
  | 'all'
  | 'backlog'
  | 'ready'
  | 'progress'
  | 'review'
  | 'testing'
  | 'blocked'
  | 'done';

const STATUS_FILTERS: readonly { readonly key: StatusFilter; readonly label: string }[] = [
  { key: 'all', label: 'All' },
  { key: 'backlog', label: 'Backlog' },
  { key: 'ready', label: 'Ready' },
  { key: 'progress', label: 'In Progress' },
  { key: 'review', label: 'Review' },
  { key: 'testing', label: 'Testing' },
  { key: 'blocked', label: 'Blocked' },
  { key: 'done', label: 'Done' },
];

export interface TasksToolbarProps {
  readonly count: number;
  readonly statusFilter: StatusFilter;
  readonly tierFilter: TierFilter;
  readonly searchQuery: string;
  readonly view: TasksViewMode;
  readonly hasBoard: boolean;
  readonly loading: boolean;
  readonly onStatusChange: (next: StatusFilter) => void;
  readonly onTierChange: (next: TierFilter) => void;
  readonly onSearchChange: (next: string) => void;
  readonly onRefresh: () => void;
  readonly onViewChange: (next: TasksViewMode) => void;
  readonly onOpenCreate: () => void;
}

export function TasksToolbar(props: TasksToolbarProps): JSX.Element {
  return (
    <PaneHeader divider="subtle" class="overflow-x-auto bg-base/80">
      <span class="i-mdi-checkbox-marked-outline size-4 shrink-0 text-muted" aria-hidden="true" />
      <h2 class="m-0 min-w-0 shrink-0 text-label">
        <TruncateTooltip title={`Tasks · ${props.count}`} triggerClass="block truncate">
          Tasks · {props.count}
        </TruncateTooltip>
      </h2>
      <SegmentedControl
        size="sm"
        aria-label="Status filter"
        value={props.statusFilter}
        onChange={(next) => {
          const entry = STATUS_FILTERS.find((candidate) => candidate.key === next);
          if (entry !== undefined) {
            props.onStatusChange(entry.key);
          }
        }}
        options={STATUS_FILTERS.map((entry) => ({ value: entry.key, label: entry.label }))}
      />
      <SegmentedControl
        size="sm"
        aria-label="Ticket tier"
        value={props.tierFilter}
        onChange={(next) => {
          if (next === 'all' || next === 'human' || next === 'agent') {
            props.onTierChange(next);
          }
        }}
        options={[
          { value: 'all', label: 'All' },
          { value: 'human', label: 'Product' },
          { value: 'agent', label: 'Agent' },
        ]}
      />
      <div class="ml-auto flex shrink-0 items-center gap-1.5">
        <div class="relative">
          <span
            class="i-mdi-magnify pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-muted"
            aria-hidden="true"
          />
          <Input
            data-search-input
            value={props.searchQuery}
            onInput={(event) => props.onSearchChange(event.currentTarget.value)}
            placeholder="Filter tasks…"
            aria-label="Filter tasks"
            class="h-7 w-40 pr-7 pl-7 text-body"
          />
          <Show when={props.searchQuery !== ''}>
            <IconButton
              size="sm"
              label="Clear search"
              icon="i-mdi-close"
              class="absolute top-1/2 right-1 -translate-y-1/2"
              onClick={() => props.onSearchChange('')}
            />
          </Show>
        </div>
        <IconButton
          size="md"
          label="Refresh"
          icon="i-mdi-refresh"
          onClick={() => props.onRefresh()}
        />
        <SegmentedControl
          size="sm"
          aria-label="View"
          value={props.view}
          onChange={(next) => {
            if (next === 'table' || next === 'board') {
              props.onViewChange(next);
            }
          }}
          options={[
            {
              value: 'table',
              label: 'Table',
              icon: <span class="i-mdi-format-list-bulleted size-4" aria-hidden="true" />,
            },
            {
              value: 'board',
              label: 'Board',
              icon: <span class="i-mdi-view-dashboard-outline size-4" aria-hidden="true" />,
            },
          ]}
        />
        <Show when={!props.hasBoard && !props.loading}>
          <Badge variant="neutral">no board</Badge>
        </Show>
        <FastTip label="Create new ticket">
          <Button type="button" variant="primary" size="sm" onClick={() => props.onOpenCreate()}>
            <span class="i-mdi-plus size-4" aria-hidden="true" />
            <span>New</span>
          </Button>
        </FastTip>
      </div>
    </PaneHeader>
  );
}
