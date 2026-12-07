import { For, Show, createMemo, createSignal, type JSX } from 'solid-js';
import { Button } from '../../../components/ui/button';
import { EmptyState } from '../../../components/ui/empty-state';
import { SectionLabel } from '../../../components/ui/section-label';
import { cn } from '../../../lib/utils';
import {
  DEFAULT_MODEL_SORT,
  sortModelRows,
  type ModelRow,
  type ModelSortKey,
  type SortDirection,
} from './usage-breakdown-math';
import { providerDisplayName } from './usage-insights-math';
import { formatCompactNumber, formatRatioPercent, formatUsd } from './usage-format';

interface ColumnDef {
  readonly key: ModelSortKey;
  readonly label: string;
  readonly align: 'left' | 'right';
}

const COLUMNS: readonly ColumnDef[] = [
  { key: 'provider', label: 'Provider', align: 'left' },
  { key: 'model', label: 'Model', align: 'left' },
  { key: 'tokens', label: 'Tokens', align: 'right' },
  { key: 'cacheHitRate', label: 'Cache hit', align: 'right' },
  { key: 'costUsd', label: 'Est. cost', align: 'right' },
  { key: 'events', label: 'Turns', align: 'right' },
];

function ariaSort(active: boolean, dir: SortDirection): 'ascending' | 'descending' | 'none' {
  if (!active) {
    return 'none';
  }
  return dir === 'asc' ? 'ascending' : 'descending';
}

export interface UsageModelsTableProps {
  readonly rows: readonly ModelRow[];
}

/** Per provider and model usage. Sorted by tokens, descending, unless the header changes it. */
export function UsageModelsTable(props: UsageModelsTableProps): JSX.Element {
  const [sortKey, setSortKey] = createSignal<ModelSortKey>(DEFAULT_MODEL_SORT.key);
  const [sortDir, setSortDir] = createSignal<SortDirection>(DEFAULT_MODEL_SORT.dir);

  const sorted = createMemo(() => sortModelRows(props.rows, sortKey(), sortDir()));

  const sortIconClass = (key: ModelSortKey): string => {
    if (sortKey() !== key) {
      return 'invisible';
    }
    return sortDir() === 'asc' ? 'i-mdi-arrow-up' : 'i-mdi-arrow-down';
  };

  const toggleSort = (key: ModelSortKey): void => {
    if (sortKey() === key) {
      setSortDir((prev) => (prev === 'asc' ? 'desc' : 'asc'));
      return;
    }
    setSortKey(key);
    setSortDir(key === 'provider' || key === 'model' ? 'asc' : 'desc');
  };

  return (
    <div class="flex flex-col gap-3" data-testid="usage-models">
      <SectionLabel as="h3">Models</SectionLabel>
      <Show
        when={props.rows.length > 0}
        fallback={
          <EmptyState
            variant="compact"
            icon="i-mdi-cube-outline"
            title="No model usage in this range"
          />
        }
      >
        <div class="surface-card overflow-x-auto rounded-card">
          <table class="w-full min-w-max text-dense tabular-nums">
            <thead class="bg-card text-muted">
              <tr>
                <For each={COLUMNS}>
                  {(column) => (
                    <th
                      scope="col"
                      aria-sort={ariaSort(sortKey() === column.key, sortDir())}
                      class={cn(
                        'px-3 py-1.5 font-semibold',
                        column.align === 'right' ? 'text-right' : 'text-left',
                      )}
                    >
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        data-testid={`usage-models-sort-${column.key}`}
                        onClick={() => toggleSort(column.key)}
                        class={cn(
                          'h-6 gap-1 px-1.5 text-dense',
                          column.align === 'right' && 'flex-row-reverse',
                        )}
                      >
                        {column.label}
                        <span aria-hidden="true" class={cn('size-3', sortIconClass(column.key))} />
                      </Button>
                    </th>
                  )}
                </For>
              </tr>
            </thead>
            <tbody>
              <For each={sorted()}>
                {(row) => (
                  <tr class="border-t border-line-subtle text-fg" data-testid="usage-model-row">
                    <td class="px-3 py-1.5">{providerDisplayName(row.provider)}</td>
                    <td class="px-3 py-1.5 font-mono text-code">{row.model}</td>
                    <td class="px-3 py-1.5 text-right">
                      <span class="font-semibold">{formatCompactNumber(row.tokens)}</span>
                      <span class="ml-1 text-muted">
                        ({formatCompactNumber(row.tokensIn)} in /{' '}
                        {formatCompactNumber(row.tokensOut)} out)
                      </span>
                    </td>
                    <td class="px-3 py-1.5 text-right">{formatRatioPercent(row.cacheHitRate)}</td>
                    <td class="px-3 py-1.5 text-right">{formatUsd(row.costUsd)}</td>
                    <td class="px-3 py-1.5 text-right">{formatCompactNumber(row.events)}</td>
                  </tr>
                )}
              </For>
            </tbody>
          </table>
        </div>
      </Show>
    </div>
  );
}
