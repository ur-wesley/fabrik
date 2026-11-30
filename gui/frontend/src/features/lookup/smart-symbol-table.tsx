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
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { cn } from '../../lib/utils';
import type { SmartNode } from '../../types/graph';
function sigPreview(sig: string | undefined): string {
  if (sig === undefined || sig === '') {
    return '';
  }
  return sig.length > 200 ? sig.slice(0, 200) : sig;
}

const symbolFeatures = tableFeatures({
  coreRowModelsFeature,
  columnVisibilityFeature,
  coreRowModel: createCoreRowModel(),
});

const columnHelper = createColumnHelper<typeof symbolFeatures, SmartNode>();

export interface SmartSymbolTableProps {
  readonly nodes: readonly SmartNode[];
  readonly selectedId: string | null;
  readonly onSelect: (id: string) => void;
  readonly onMoveHighlight?: (delta: number) => void;
}

export function SmartSymbolTable(props: SmartSymbolTableProps): JSX.Element {
  const columns = columnHelper.columns([
    columnHelper.accessor('id', {
      header: 'symbol',
      cell: (info) => (
        <span class="flex min-w-0 items-center gap-1.5">
          <TruncateTooltip
            title={
              sigPreview(info.row.original.sig) !== ''
                ? sigPreview(info.row.original.sig)
                : `${info.row.original.path}:${info.row.original.line}`
            }
            triggerClass="min-w-0 flex-1 truncate text-code text-card-fg"
          >
            {info.getValue()}
          </TruncateTooltip>
          <span class="shrink-0 text-code tabular-nums text-muted">
            {info.row.original.pr.toFixed(2)}
          </span>
          {(info.row.original.community ?? 0) !== 0 ? (
            <FastTip label={`c${info.row.original.community ?? 0}`}>
              <Badge variant="default" class="shrink-0">
                c{info.row.original.community ?? 0}
              </Badge>
            </FastTip>
          ) : null}
        </span>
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
          <Badge variant="info" class="shrink-0 justify-self-start">
            {info.getValue()}
          </Badge>
        </FastTip>
      ),
    }),
    columnHelper.accessor('line', {
      header: 'lines',
      cell: (info) => (
        <span class="text-right text-code tabular-nums text-muted">{info.getValue()}</span>
      ),
    }),
  ]);

  const table = createTable({
    features: symbolFeatures,
    columns,
    get data() {
      return [...props.nodes];
    },
    getRowId: (row) => row.id,
  });

  const moveHighlight = (delta: number): void => {
    if (props.onMoveHighlight !== undefined) {
      props.onMoveHighlight(delta);
      return;
    }
    const list = props.nodes;
    if (list.length === 0) {
      return;
    }
    const current = list.findIndex((node) => node.id === props.selectedId);
    const wrapped = (current + delta + list.length) % list.length;
    const fallback = delta > 0 ? 0 : list.length - 1;
    const target = current < 0 ? fallback : wrapped;
    const item = list[target];
    if (item !== undefined) {
      props.onSelect(item.id);
      const el = document.getElementById('lookup-row-'.concat(item.id));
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
    <div class="outline-none" tabIndex={0} onKeyDown={handleKeyDown} aria-label="Symbol matches">
      <Table>
        <TableBody>
          <For each={table.getRowModel().rows}>
            {(row) => {
              const n = row.original;
              return (
                <TableRow
                  id={'lookup-row-'.concat(n.id)}
                  onClick={() => props.onSelect(n.id)}
                  class={cn(
                    'h-row cursor-pointer border-b border-line',
                    props.selectedId === n.id ? 'bg-accent/10' : 'hover:bg-panel',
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
              );
            }}
          </For>
        </TableBody>
      </Table>
    </div>
  );
}
