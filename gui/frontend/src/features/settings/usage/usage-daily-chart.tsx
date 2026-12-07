import { For, Show, createMemo, createSignal, type JSX } from 'solid-js';
import { Button } from '../../../components/ui/button';
import { glassSurfaceClass } from '../../../components/ui/glass-surface';
import { EmptyState } from '../../../components/ui/empty-state';
import { SectionLabel } from '../../../components/ui/section-label';
import { isDarkTheme } from '../../../lib/theme';
import { cn } from '../../../lib/utils';
import {
  linearScale,
  niceScale,
  roundedTopRectPath,
  seriesColor,
  stackedBarGeometry,
  type DailyBar,
  type DailyBarChartModel,
  type SeriesEntry,
} from './usage-insights-math';
import { formatCompactNumber, formatDayLabel, formatUsd } from './usage-format';

const VIEW_WIDTH = 720;
const VIEW_HEIGHT = 200;
const PLOT = { top: 10, right: 8, bottom: 24, left: 44 } as const;
const PLOT_WIDTH = VIEW_WIDTH - PLOT.left - PLOT.right;
const PLOT_HEIGHT = VIEW_HEIGHT - PLOT.top - PLOT.bottom;
const MAX_X_LABELS = 7;

export interface UsageDailyChartProps {
  readonly model: DailyBarChartModel;
}

const isDarkChart = (): boolean => isDarkTheme();

function bandAriaLabel(bar: DailyBar): string {
  return bar.total === 0
    ? `${formatDayLabel(bar.day)}: no usage`
    : `${formatDayLabel(bar.day)}: ${formatCompactNumber(bar.total)} tokens, ${formatUsd(bar.cost)} estimated`;
}

function rectPath(x: number, y: number, width: number, height: number): string {
  return `M ${x} ${y + height} L ${x} ${y} L ${x + width} ${y} L ${x + width} ${y + height} Z`;
}

/** Series that carry at least one token in the range, in plan order. */
function presentSeries(model: DailyBarChartModel): SeriesEntry[] {
  return model.plan.filter((entry) =>
    model.bars.some((bar) => bar.segments.some((segment) => segment.seriesKey === entry.key)),
  );
}

function tokensFor(bar: DailyBar, seriesKey: string): number {
  return bar.segments.find((segment) => segment.seriesKey === seriesKey)?.tokens ?? 0;
}

function costFor(bar: DailyBar, seriesKey: string): number {
  return bar.segments.find((segment) => segment.seriesKey === seriesKey)?.cost ?? 0;
}

/** Stacked bar chart of tokens per UTC day, coloured by provider. */
export function UsageDailyChart(props: UsageDailyChartProps): JSX.Element {
  const [hoverIndex, setHoverIndex] = createSignal<number | null>(null);
  const [showTable, setShowTable] = createSignal(false);

  const series = createMemo(() => presentSeries(props.model));
  const scale = createMemo(() => niceScale(props.model.maxTotal, 4));
  const yFor = createMemo(() => linearScale([0, scale().max], [PLOT.top + PLOT_HEIGHT, PLOT.top]));
  const bandWidth = createMemo(() => PLOT_WIDTH / Math.max(1, props.model.bars.length));
  const labelStep = createMemo(() =>
    Math.max(1, Math.ceil(props.model.bars.length / MAX_X_LABELS)),
  );

  const colorFor = (seriesKey: string): string => {
    const entry = props.model.plan.find((item) => item.key === seriesKey);
    return entry === undefined ? '' : seriesColor(entry, isDarkChart());
  };

  const bandX = (index: number): number => PLOT.left + index * bandWidth();
  const bandCenter = (index: number): number => bandX(index) + bandWidth() / 2;

  const tooltipLeft = (index: number): string => {
    const pct = (bandCenter(index) / VIEW_WIDTH) * 100;
    return `${Math.min(88, Math.max(12, pct))}%`;
  };

  const hovered = (): DailyBar | null => {
    const index = hoverIndex();
    return index === null ? null : (props.model.bars[index] ?? null);
  };

  return (
    <div class="flex flex-col gap-3" data-testid="usage-daily-chart">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <SectionLabel as="h3">Daily tokens</SectionLabel>
        <Show when={props.model.maxTotal > 0}>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-pressed={showTable()}
            data-testid="usage-daily-table-toggle"
            onClick={() => setShowTable((prev) => !prev)}
          >
            {showTable() ? 'View as chart' : 'View as table'}
          </Button>
        </Show>
      </div>

      <Show
        when={props.model.maxTotal > 0}
        fallback={
          <EmptyState
            variant="compact"
            icon="i-mdi-chart-bar"
            title="No token usage in this range"
            hint="Usage is recorded from the moment this build first ran. Earlier activity is not backfilled."
          />
        }
      >
        <Show
          when={!showTable()}
          fallback={
            <div class="surface-card max-h-72 overflow-auto rounded-card">
              <table class="w-full text-dense tabular-nums">
                <caption class="sr-only">Daily tokens by provider</caption>
                <thead class="sticky top-0 bg-card text-muted">
                  <tr>
                    <th scope="col" class="px-3 py-1.5 text-left font-semibold">
                      Day (UTC)
                    </th>
                    <For each={series()}>
                      {(entry) => (
                        <th scope="col" class="px-3 py-1.5 text-right font-semibold">
                          {entry.label}
                        </th>
                      )}
                    </For>
                    <th scope="col" class="px-3 py-1.5 text-right font-semibold">
                      Total
                    </th>
                    <th scope="col" class="px-3 py-1.5 text-right font-semibold">
                      Est. cost
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <For each={props.model.bars}>
                    {(bar) => (
                      <tr class="border-t border-line-subtle text-fg">
                        <td class="px-3 py-1">{formatDayLabel(bar.day)}</td>
                        <For each={series()}>
                          {(entry) => (
                            <td class="px-3 py-1 text-right">
                              {formatCompactNumber(tokensFor(bar, entry.key))}
                            </td>
                          )}
                        </For>
                        <td class="px-3 py-1 text-right font-semibold">
                          {formatCompactNumber(bar.total)}
                        </td>
                        <td class="px-3 py-1 text-right">{formatUsd(bar.cost)}</td>
                      </tr>
                    )}
                  </For>
                </tbody>
              </table>
            </div>
          }
        >
          <div class="surface-card relative rounded-card px-3 pt-3 pb-2">
            <svg
              role="img"
              aria-label="Stacked bar chart of daily tokens by provider"
              viewBox={`0 0 ${VIEW_WIDTH} ${VIEW_HEIGHT}`}
              class="block h-auto w-full overflow-visible"
              onPointerLeave={() => setHoverIndex(null)}
            >
              <For each={scale().ticks}>
                {(tick) => (
                  <g>
                    <line
                      x1={PLOT.left}
                      x2={VIEW_WIDTH - PLOT.right}
                      y1={yFor()(tick)}
                      y2={yFor()(tick)}
                      class={tick === 0 ? 'stroke-line' : 'stroke-line-subtle'}
                      stroke-width="1"
                    />
                    <text
                      x={PLOT.left - 6}
                      y={yFor()(tick) + 4}
                      text-anchor="end"
                      class="fill-muted text-meta tabular-nums"
                    >
                      {formatCompactNumber(tick)}
                    </text>
                  </g>
                )}
              </For>

              <For each={props.model.bars}>
                {(bar, index) => {
                  const geometry = (): ReturnType<typeof stackedBarGeometry> =>
                    stackedBarGeometry(bar, bandX(index()), bandWidth(), yFor());
                  return (
                    <g data-testid="usage-daily-bar" data-day={bar.day}>
                      <For each={geometry().segments}>
                        {(segment) => (
                          <Show
                            when={segment.roundedTop}
                            fallback={
                              <path
                                d={rectPath(segment.x, segment.y, segment.width, segment.height)}
                                fill={colorFor(segment.seriesKey)}
                              />
                            }
                          >
                            <path
                              d={roundedTopRectPath(segment)}
                              fill={colorFor(segment.seriesKey)}
                            />
                          </Show>
                        )}
                      </For>
                    </g>
                  );
                }}
              </For>

              <For each={props.model.bars}>
                {(bar, index) => (
                  <g>
                    <text
                      x={bandCenter(index())}
                      y={VIEW_HEIGHT - 6}
                      text-anchor="middle"
                      class={cn('fill-muted text-meta', index() % labelStep() !== 0 && 'invisible')}
                    >
                      {formatDayLabel(bar.day)}
                    </text>
                  </g>
                )}
              </For>

              <For each={props.model.bars}>
                {(bar, index) => (
                  <rect
                    tabindex="0"
                    role="img"
                    aria-label={bandAriaLabel(bar)}
                    data-testid="usage-daily-band"
                    x={bandX(index())}
                    y={PLOT.top}
                    width={bandWidth()}
                    height={PLOT_HEIGHT}
                    class={cn(
                      'cursor-default fill-transparent outline-none',
                      hoverIndex() === index() && 'fill-fg/6',
                      'focus-visible:fill-accent/12',
                    )}
                    onPointerEnter={() => setHoverIndex(index())}
                    onFocus={() => setHoverIndex(index())}
                    onBlur={() => setHoverIndex(null)}
                  />
                )}
              </For>
            </svg>

            <Show when={hovered()}>
              {(bar) => (
                <div
                  data-testid="usage-daily-tooltip"
                  class={glassSurfaceClass({
                    class:
                      'pointer-events-none absolute top-3 z-10 flex w-56 -translate-x-1/2 flex-col gap-1 px-3 py-2 text-meta',
                  })}
                  style={{ left: tooltipLeft(hoverIndex() ?? 0) }}
                >
                  <p class="text-body-strong text-fg">{formatDayLabel(bar().day)}</p>
                  <Show when={bar().total > 0} fallback={<p class="text-muted">No usage</p>}>
                    <For each={series()}>
                      {(entry) => (
                        <Show when={tokensFor(bar(), entry.key) > 0}>
                          <div class="flex items-center gap-2">
                            <span
                              class="h-0.5 w-3 shrink-0 rounded-pill"
                              style={{ 'background-color': colorFor(entry.key) }}
                              aria-hidden="true"
                            />
                            <span class="font-semibold tabular-nums text-fg">
                              {formatCompactNumber(tokensFor(bar(), entry.key))}
                            </span>
                            <span class="min-w-0 truncate text-muted">{entry.label}</span>
                            <span class="ml-auto tabular-nums text-muted">
                              {formatUsd(costFor(bar(), entry.key))}
                            </span>
                          </div>
                        </Show>
                      )}
                    </For>
                    <div class="mt-0.5 flex items-center justify-between gap-2 border-t border-line-subtle pt-1">
                      <span class="text-muted">Total</span>
                      <span class="font-semibold tabular-nums text-fg">
                        {formatCompactNumber(bar().total)} · {formatUsd(bar().cost)}
                      </span>
                    </div>
                  </Show>
                </div>
              )}
            </Show>
          </div>

          <ul class="flex flex-wrap items-center gap-x-4 gap-y-1 text-meta" aria-label="Legend">
            <For each={series()}>
              {(entry) => (
                <li class="flex items-center gap-1.5 text-fg">
                  <span
                    class="size-2.5 shrink-0 rounded-control"
                    style={{ 'background-color': colorFor(entry.key) }}
                    aria-hidden="true"
                  />
                  {entry.label}
                </li>
              )}
            </For>
          </ul>
        </Show>
      </Show>
    </div>
  );
}
