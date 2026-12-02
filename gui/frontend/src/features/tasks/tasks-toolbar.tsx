import { Show, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { FastTip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { PaneHeader } from '../../components/ui/pane-header';
import { SegmentedControl } from '../../components/ui/segmented-control';
import {
  EMPTY_TASK_FILTERS,
  PRIORITY_OPTIONS,
  toggleInSet,
  type TaskFilters,
} from './task-list-model';
import { TASK_LANES, type TasksViewMode } from './task-model';
import { TaskFilterChip, type TaskFilterChipOption } from './task-filter-chip';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface TasksToolbarProps {
  readonly count: number;
  readonly filters: TaskFilters;
  readonly allLabels: readonly string[];
  readonly searchQuery: string;
  readonly view: TasksViewMode;
  readonly hasBoard: boolean;
  readonly loading: boolean;
  readonly onFiltersChange: (next: TaskFilters) => void;
  readonly onSearchChange: (next: string) => void;
  readonly onRefresh: () => void;
  readonly onViewChange: (next: TasksViewMode) => void;
  readonly onOpenCreate: () => void;
}

const STATUS_OPTIONS: readonly TaskFilterChipOption[] = TASK_LANES.map((lane) => ({
  value: lane.key,
  label: lane.label,
  iconClass: lane.icon,
}));

const PRIORITY_CHIP_OPTIONS: readonly TaskFilterChipOption[] = PRIORITY_OPTIONS.map((p) => ({
  value: String(p.value),
  label: p.label,
}));

const TYPE_OPTIONS: readonly TaskFilterChipOption[] = [
  { value: 'human', label: 'Product' },
  { value: 'agent', label: 'Agent' },
];

function asStrings(values: Iterable<string | number>): ReadonlySet<string> {
  return new Set(Array.from(values, (value) => String(value)));
}

export function TasksToolbar(props: TasksToolbarProps): JSX.Element {
  const perms = useRemotePermissions();
  const toggleLane = (value: string): void => {
    const lane = TASK_LANES.find((candidate) => candidate.key === value);
    if (lane === undefined) return;
    props.onFiltersChange({
      ...props.filters,
      lanes: toggleInSet(props.filters.lanes, lane.key),
    });
  };

  const togglePriority = (value: string): void => {
    const option = PRIORITY_OPTIONS.find((candidate) => String(candidate.value) === value);
    if (option === undefined) return;
    props.onFiltersChange({
      ...props.filters,
      priorities: toggleInSet(props.filters.priorities, option.value),
    });
  };

  const toggleTier = (value: string): void => {
    if (value !== 'human' && value !== 'agent') return;
    props.onFiltersChange({
      ...props.filters,
      tiers: toggleInSet(props.filters.tiers, value),
    });
  };

  const toggleLabel = (value: string): void => {
    props.onFiltersChange({
      ...props.filters,
      labels: toggleInSet(props.filters.labels, value),
    });
  };

  const labelOptions = (): readonly TaskFilterChipOption[] =>
    props.allLabels.map((label) => ({ value: label, label }));

  return (
    <div class="border-b border-line-subtle bg-base/80">
      <PaneHeader divider="none" class="px-2.5">
        <span class="i-mdi-checkbox-marked-outline size-4 shrink-0 text-muted" aria-hidden="true" />
        <h2 class="m-0 min-w-0 shrink-0 text-label">Tasks</h2>
        <div class="ml-auto flex shrink-0 items-center gap-1.5">
          <IconButton
            size="md"
            label="Refresh"
            icon="i-mdi-refresh"
            onClick={() => props.onRefresh()}
          />
          <Show when={!props.hasBoard && !props.loading}>
            <Badge variant="neutral">no board</Badge>
          </Show>
          <FastTip label="Create new ticket">
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={!perms.can(Capability.CapEdit)}
              title={perms.deniedTitle(Capability.CapEdit)}
              onClick={() => props.onOpenCreate()}
            >
              <span class="i-mdi-plus size-4" aria-hidden="true" />
              <span>New task</span>
            </Button>
          </FastTip>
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
                label: 'List',
                icon: <span class="i-mdi-format-list-bulleted size-4" aria-hidden="true" />,
              },
              {
                value: 'board',
                label: 'Board',
                icon: <span class="i-mdi-view-dashboard-outline size-4" aria-hidden="true" />,
              },
            ]}
          />
        </div>
      </PaneHeader>
      <div class="flex items-center gap-1.5 px-2 py-1.5">
        <TaskFilterChip
          label="Status"
          iconClass="i-mdi-tray-full"
          options={STATUS_OPTIONS}
          selected={asStrings(props.filters.lanes)}
          onToggle={toggleLane}
          onClear={() =>
            props.onFiltersChange({ ...props.filters, lanes: EMPTY_TASK_FILTERS.lanes })
          }
        />
        <TaskFilterChip
          label="Priority"
          iconClass="i-mdi-flag-outline"
          options={PRIORITY_CHIP_OPTIONS}
          selected={asStrings(props.filters.priorities)}
          onToggle={togglePriority}
          onClear={() =>
            props.onFiltersChange({ ...props.filters, priorities: EMPTY_TASK_FILTERS.priorities })
          }
        />
        <TaskFilterChip
          label="Label"
          iconClass="i-mdi-tag-outline"
          options={labelOptions()}
          selected={asStrings(props.filters.labels)}
          onToggle={toggleLabel}
          onClear={() =>
            props.onFiltersChange({ ...props.filters, labels: EMPTY_TASK_FILTERS.labels })
          }
        />
        <TaskFilterChip
          label="Type"
          iconClass="i-mdi-shape-outline"
          options={TYPE_OPTIONS}
          selected={asStrings(props.filters.tiers)}
          onToggle={toggleTier}
          onClear={() =>
            props.onFiltersChange({ ...props.filters, tiers: EMPTY_TASK_FILTERS.tiers })
          }
        />
        <div class="relative ml-1">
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
        <span class="ml-auto shrink-0 text-dense text-muted">{props.count} tasks</span>
      </div>
    </div>
  );
}
