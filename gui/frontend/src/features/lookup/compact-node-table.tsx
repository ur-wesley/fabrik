import { For, type JSX } from 'solid-js';
import {
  columnVisibilityFeature,
  coreRowModelsFeature,
  createColumnHelper,
  createCoreRowModel,
  createTable,
  flexRender,
  tableFeatures,
} from '@tanstack/solid-table';
import { Badge } from '../../components/ui/badge';
import { Table, TableBody, TableCell, TableRow } from '../../components/ui/table';
import { FastTip } from '../../components/ui/action-tooltip';
import { useAppContext } from '../../context/app-context';
import { repoFileDragAttrs } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import type { CompactNode } from '../../types/graph';
import { compactTitle } from './lookup-columns';

const nodeFeatures = tableFeatures({
  coreRowModelsFeature,
  columnVisibilityFeature,
  coreRowModel: createCoreRowModel(),
});

const columnHelper = createColumnHelper<typeof nodeFeatures, CompactNode>();

export interface CompactNodeTableProps {
  readonly nodes: readonly CompactNode[];
  readonly selectedId?: string | null;
  readonly onSelect: (id: string) => void;
}

export function CompactNodeTable(props: CompactNodeTableProps): JSX.Element {
  const [state] = useAppContext();
  const columns = columnHelper.columns([
    columnHelper.accessor('id', {
      header: 'id',
      cell: (info) => (
        <span class="truncate text-code text-card-fg">{compactTitle(info.row.original)}</span>
      ),
    }),
    columnHelper.display({
      id: 'path',
      header: 'path',
      cell: (info) => {
        const n = info.row.original;
        return (
          <span class="truncate text-code text-muted">
            {n.path !== '' ? `${n.path}:${n.line}` : n.id}
          </span>
        );
      },
    }),
    columnHelper.accessor('kind', {
      header: 'kind',
      cell: (info) => (
        <FastTip label={info.getValue()}>
          <Badge variant="info" class="shrink-0">
            {info.getValue()}
          </Badge>
        </FastTip>
      ),
    }),
  ]);

  const table = createTable({
    features: nodeFeatures,
    columns,
    get data() {
      return [...props.nodes];
    },
    getRowId: (row) => row.id,
  });

  const moveHighlight = (delta: number): void => {
    const list = props.nodes;
    if (list.length === 0) {
      return;
    }
    const selected = props.selectedId ?? null;
    const current = list.findIndex((node) => node.id === selected);
    const wrapped = (current + delta + list.length) % list.length;
    const fallback = delta > 0 ? 0 : list.length - 1;
    const target = current < 0 ? fallback : wrapped;
    const item = list[target];
    if (item !== undefined) {
      props.onSelect(item.id);
      const el = document.getElementById('compact-node-'.concat(item.id));
      el?.scrollIntoView({ block: 'nearest' });
    }
  };

  const handleKeyDown = (event: KeyboardEvent): void => {
    const key = event.key;
    if (key === 'j' || key === 'J' || key === 'ArrowDown') {
      event.preventDefault();
      moveHighlight(1);
      return;
    }
    if (key === 'k' || key === 'K' || key === 'ArrowUp') {
      event.preventDefault();
      moveHighlight(-1);
    }
  };

  return (
    <div
      class="outline-none"
      tabIndex={0}
      onKeyDown={handleKeyDown}
      aria-label="Symbol list — J/K move highlight"
    >
      <Table>
        <TableBody>
          <For each={table.getRowModel().rows}>
            {(row) => (
              <TableRow
                id={'compact-node-'.concat(row.original.id)}
                {...repoFileDragAttrs(state.currentRepo, row.original.path, false)}
                onClick={() => props.onSelect(row.original.id)}
                class={cn(
                  'h-row cursor-pointer border-b border-line',
                  row.original.path !== '' &&
                    (state.currentRepo ?? '').trim() !== '' &&
                    'select-none',
                  props.selectedId === row.original.id ? 'bg-accent/10' : 'hover:bg-panel',
                )}
              >
                <For each={row.getVisibleCells()}>
                  {(cell) => (
                    <TableCell class="px-2 py-0">
                      {flexRender(cell.column.columnDef.cell, cell.getContext())}
                    </TableCell>
                  )}
                </For>
              </TableRow>
            )}
          </For>
        </TableBody>
      </Table>
    </div>
  );
}
