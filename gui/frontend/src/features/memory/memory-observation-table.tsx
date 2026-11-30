import { For, Show, type JSX } from 'solid-js';
import {
  columnVisibilityFeature,
  coreRowModelsFeature,
  createColumnHelper,
  createCoreRowModel,
  createTable,
  flexRender,
  tableFeatures,
} from '@tanstack/solid-table';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { cn } from '../../lib/utils';
import type { Observation } from '../../types/memory';
import { kindBadge, shortProject } from './memory-helpers';
import { EmptyState } from '../../components/ui/empty-state';

const memFeatures = tableFeatures({
  coreRowModelsFeature,
  columnVisibilityFeature,
  coreRowModel: createCoreRowModel(),
});

const columnHelper = createColumnHelper<typeof memFeatures, Observation>();

export interface MemoryObservationTableProps {
  readonly observations: readonly Observation[];
  readonly selectedId: string | null;
  readonly onSelect: (obs: Observation) => void;
  readonly onMoveHighlight: (delta: number) => void;
}

export function MemoryObservationTable(props: MemoryObservationTableProps): JSX.Element {
  const columns = columnHelper.columns([
    columnHelper.display({
      id: 'pip',
      header: '',
      cell: (info) => (
        <span
          aria-hidden="true"
          class={cn(
            'size-1.5 rounded-pill',
            props.selectedId === info.row.original.id ? 'bg-accent' : 'bg-line',
          )}
        />
      ),
    }),
    columnHelper.accessor('kind', {
      header: 'Kind',
      cell: (info) => {
        const badge = kindBadge(info.getValue());
        return (
          <FastTip label={badge.label} triggerClass="max-w-full">
            <Badge
              variant={badge.variant}
              class="max-w-full justify-start truncate px-1.5 text-body leading-tight"
            >
              {badge.label}
            </Badge>
          </FastTip>
        );
      },
    }),
    columnHelper.accessor('id', {
      header: 'ID',
      cell: (info) => (
        <TruncateTooltip title={info.getValue()} triggerClass="block truncate text-code text-muted">
          {info.getValue().slice(0, 8)}
        </TruncateTooltip>
      ),
    }),
    columnHelper.accessor((row) => row.title || row.id, {
      id: 'title',
      header: 'Title',
      cell: (info) => (
        <TruncateTooltip
          title={info.row.original.title || info.row.original.id}
          triggerClass="block truncate text-body-strong text-card-fg"
        >
          {info.getValue()}
        </TruncateTooltip>
      ),
    }),
    columnHelper.accessor('project', {
      header: 'Project',
      cell: (info) => (
        <TruncateTooltip
          title={info.getValue() ?? ''}
          triggerClass="block truncate text-code text-muted"
        >
          {shortProject(info.getValue())}
        </TruncateTooltip>
      ),
    }),
    columnHelper.accessor((row) => row.body.length, {
      id: 'size',
      header: 'Len',
      cell: (info) => (
        <span class="truncate text-right text-code text-muted">{info.getValue()}</span>
      ),
    }),
  ]);

  const table = createTable({
    features: memFeatures,
    columns,
    get data() {
      return [...props.observations];
    },
    getRowId: (row) => row.id,
  });

  const handleKeyDown = (event: KeyboardEvent): void => {
    const target = event.target;
    if (target instanceof HTMLElement) {
      const tag = target.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') {
        return;
      }
    }
    const key = event.key;
    if (key === 'j' || key === 'J' || key === 'ArrowDown') {
      event.preventDefault();
      props.onMoveHighlight(1);
      return;
    }
    if (key === 'k' || key === 'K' || key === 'ArrowUp') {
      event.preventDefault();
      props.onMoveHighlight(-1);
    }
  };

  return (
    <div class="divide-y divide-card-line outline-none">
      <table
        class="w-full border-collapse text-left outline-none"
        aria-label="Observations"
        tabIndex={0}
        onKeyDown={handleKeyDown}
      >
        <tbody>
          <For each={table.getRowModel().rows}>
            {(row) => (
              <tr
                id={'mem-row-'.concat(row.original.id)}
                onClick={() => props.onSelect(row.original)}
                aria-current={props.selectedId === row.original.id ? 'true' : undefined}
                class={cn(
                  'h-9 cursor-pointer',
                  props.selectedId === row.original.id ? 'bg-accent/10' : 'hover:bg-panel',
                )}
              >
                <For each={row.getVisibleCells()}>
                  {(cell) => (
                    <td class="px-2 py-0 align-middle">
                      {flexRender(cell.column.columnDef.cell, cell.getContext())}
                    </td>
                  )}
                </For>
              </tr>
            )}
          </For>
        </tbody>
      </table>
      <Show when={props.observations.length === 0}>
        <EmptyState variant="compact" title="No rows" />
      </Show>
    </div>
  );
}
