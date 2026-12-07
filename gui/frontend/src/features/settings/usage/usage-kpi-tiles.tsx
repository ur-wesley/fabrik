import { For, type JSX } from 'solid-js';
import type { UsageKpis } from './usage-breakdown-math';
import { formatCompactNumber, formatRatioPercent, formatUsd } from './usage-format';

interface KpiTile {
  readonly key: string;
  readonly label: string;
  readonly value: string;
  readonly hint: string;
}

function buildTiles(kpis: UsageKpis): readonly KpiTile[] {
  return [
    {
      key: 'tokens-in',
      label: 'Tokens in',
      value: formatCompactNumber(kpis.tokensIn),
      hint: 'Includes cache reads',
    },
    {
      key: 'tokens-out',
      label: 'Tokens out',
      value: formatCompactNumber(kpis.tokensOut),
      hint: 'Model output',
    },
    {
      key: 'cost',
      label: 'Est. cost',
      value: formatUsd(kpis.costUsd),
      hint: 'est. at API rates, not your bill',
    },
    {
      key: 'cache-hit',
      label: 'Cache hit rate',
      value: formatRatioPercent(kpis.cacheHitRate),
      hint: 'Cache reads over tokens in',
    },
    {
      key: 'events',
      label: 'Turns & jobs',
      value: formatCompactNumber(kpis.events),
      hint: 'Chat turns and queued jobs',
    },
  ];
}

/** Five headline numbers for the selected range. Stat tiles, not charts. */
export function UsageKpiTiles(props: { readonly kpis: UsageKpis }): JSX.Element {
  return (
    <div data-testid="usage-kpis" class="grid grid-cols-2 gap-2 md:grid-cols-5">
      <For each={buildTiles(props.kpis)}>
        {(tile) => (
          <div
            data-testid={`usage-kpi-${tile.key}`}
            class="surface-card flex min-w-0 flex-col gap-1 rounded-card px-3 py-2.5"
          >
            <p class="truncate text-meta text-muted">{tile.label}</p>
            <p class="text-2xl font-semibold text-fg">{tile.value}</p>
            <p class="truncate text-meta text-muted" title={tile.hint}>
              {tile.hint}
            </p>
          </div>
        )}
      </For>
    </div>
  );
}
