import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { cn, trackSignals } from '../../lib/utils';
import { Button } from '../ui/button';
import { TruncateTooltip } from '../ui/action-tooltip';
import { Input } from '../ui/input';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../ui/table';
import { EmptyState } from '../ui/empty-state';

export interface DataGridTableProps {
  readonly columns: readonly string[];
  readonly rows: readonly (readonly string[])[];
  readonly emptyMessage?: string;
  readonly compact?: boolean;
  readonly statusNote?: string | null;
  readonly toolbarExtra?: JSX.Element;
  readonly class?: string;
}

type SortDirection = 'asc' | 'desc';

const PAGE_SIZE = 200;

function compareCellValues(a: string, b: string): number {
  const numA = a.trim() === '' ? Number.NaN : Number(a);
  const numB = b.trim() === '' ? Number.NaN : Number(b);
  if (!Number.isNaN(numA) && !Number.isNaN(numB)) {
    return numA - numB;
  }
  return a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' });
}

export function DataGridTable(props: DataGridTableProps): JSX.Element {
  const [local] = splitProps(props, [
    'columns',
    'rows',
    'emptyMessage',
    'compact',
    'statusNote',
    'toolbarExtra',
    'class',
  ]);

  const [filter, setFilter] = createSignal('');
  const [sortCol, setSortCol] = createSignal<number | null>(null);
  const [sortDir, setSortDir] = createSignal<SortDirection>('asc');
  const [page, setPage] = createSignal(0);

  createEffect(() => {
    trackSignals(local.columns, local.rows);
    setSortCol(null);
    setPage(0);
  });

  const filteredRows = createMemo((): readonly (readonly string[])[] => {
    const q = filter().trim().toLowerCase();
    if (q === '') {
      return local.rows;
    }
    return local.rows.filter((row) => row.some((cell) => cell.toLowerCase().includes(q)));
  });

  const sortedRows = createMemo((): readonly (readonly string[])[] => {
    const base = filteredRows();
    const col = sortCol();
    if (col === null) {
      return base;
    }
    const dir = sortDir() === 'asc' ? 1 : -1;
    return [...base].toSorted((a, b) => dir * compareCellValues(a[col] ?? '', b[col] ?? ''));
  });

  const totalPages = createMemo(() => Math.max(1, Math.ceil(sortedRows().length / PAGE_SIZE)));

  const pagedRows = createMemo(() => {
    const p = Math.min(page(), totalPages() - 1);
    const start = p * PAGE_SIZE;
    return sortedRows().slice(start, start + PAGE_SIZE);
  });

  const toggleSort = (colIdx: number): void => {
    if (sortCol() === colIdx) {
      if (sortDir() === 'asc') {
        setSortDir('desc');
      } else {
        setSortCol(null);
      }
    } else {
      setSortCol(colIdx);
      setSortDir('asc');
    }
    setPage(0);
  };

  return (
    <div
      data-testid="data-grid-table"
      class={cn('flex min-h-0 flex-1 flex-col overflow-hidden bg-base', local.class)}
    >
      <div class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-line bg-panel/40 px-2.5 py-1.5 text-meta">
        <div class="flex min-w-0 items-center gap-2">
          <Input
            type="search"
            value={filter()}
            onInput={(ev) => {
              setFilter(ev.currentTarget.value);
              setPage(0);
            }}
            placeholder="Filter rows…"
            aria-label="Filter table rows"
            class="h-6 w-40 text-body sm:w-52"
          />
          <span class="tnum shrink-0 text-code text-muted">
            {filteredRows().length}
            <Show when={filteredRows().length !== local.rows.length}>
              /{local.rows.length}
            </Show>{' '}
            rows · {local.columns.length} cols
          </span>
        </div>

        <div class="flex flex-wrap items-center gap-1.5">
          {local.toolbarExtra}
          <Show when={totalPages() > 1}>
            <div class="inline-flex items-center gap-1 text-code text-muted">
              <Button
                variant="ghost"
                size="sm"
                disabled={page() <= 0}
                onClick={() => setPage((p) => Math.max(0, p - 1))}
                class="h-6 px-1.5 text-body"
              >
                Prev
              </Button>
              <span class="tnum">
                {page() + 1}/{totalPages()}
              </span>
              <Button
                variant="ghost"
                size="sm"
                disabled={page() >= totalPages() - 1}
                onClick={() => setPage((p) => Math.min(totalPages() - 1, p + 1))}
                class="h-6 px-1.5 text-body"
              >
                Next
              </Button>
            </div>
          </Show>
        </div>
      </div>

      <Show when={local.statusNote}>
        {(note) => (
          <div class="shrink-0 border-b border-line bg-warning-bg px-3 py-1 text-body text-warning">
            {note()}
          </div>
        )}
      </Show>

      <Show
        when={local.columns.length > 0}
        fallback={
          <EmptyState
            class="flex-1"
            icon="i-mdi-table"
            title={local.emptyMessage ?? 'No tabular rows found'}
          />
        }
      >
        <div class="min-h-0 flex-1 overflow-auto select-text">
          <Table class="w-full border-collapse text-left text-code">
            <TableHeader class="sticky top-0 z-10 bg-panel text-fg shadow-xs">
              <TableRow>
                <TableHead class="w-10 border-r border-b border-line px-2 py-1.5 text-right font-medium text-muted">
                  #
                </TableHead>
                <For each={local.columns}>
                  {(col, idx) => {
                    const active = () => sortCol() === idx();
                    return (
                      <TableHead class="border-r border-b border-line px-2.5 py-1.5 font-semibold whitespace-nowrap last:border-r-0">
                        <Button
                          variant="ghost"
                          size="sm"
                          type="button"
                          onClick={() => toggleSort(idx())}
                          class="inline-flex cursor-pointer items-center gap-1 text-left hover:text-accent-text"
                        >
                          <span>{col}</span>
                          <Show when={active()}>
                            <span
                              class={cn(
                                'size-3',
                                sortDir() === 'asc' ? 'i-mdi-arrow-up' : 'i-mdi-arrow-down',
                              )}
                              aria-hidden="true"
                            />
                          </Show>
                        </Button>
                      </TableHead>
                    );
                  }}
                </For>
              </TableRow>
            </TableHeader>
            <TableBody class="divide-y divide-line">
              <For each={pagedRows()}>
                {(row, rowIdx) => (
                  <TableRow class="hover:bg-panel/40">
                    <TableCell class="tnum border-r border-line bg-panel/20 px-2 py-1 text-right text-muted">
                      {page() * PAGE_SIZE + rowIdx() + 1}
                    </TableCell>
                    <For each={local.columns}>
                      {(_, colIdx) => {
                        const cell = () => row[colIdx()] ?? '';
                        return (
                          <TableCell
                            class={cn(
                              'max-w-xs truncate border-r border-line px-2.5 py-1 text-fg last:border-r-0',
                              local.compact ? 'py-1' : 'py-1.5',
                            )}
                          >
                            <TruncateTooltip title={cell()} triggerClass="block truncate">
                              {cell()}
                            </TruncateTooltip>
                          </TableCell>
                        );
                      }}
                    </For>
                  </TableRow>
                )}
              </For>
            </TableBody>
          </Table>
        </div>
      </Show>
    </div>
  );
}
