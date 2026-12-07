import { For, Show, createMemo, createSignal, type JSX } from 'solid-js';
import { EmptyState } from '../../../components/ui/empty-state';
import { glassSurfaceClass } from '../../../components/ui/glass-surface';
import { SectionLabel } from '../../../components/ui/section-label';
import { isDarkTheme } from '../../../lib/theme';
import {
  CATEGORICAL_SERIES_DARK,
  CATEGORICAL_SERIES_LIGHT,
  linearScale,
} from './usage-insights-math';
import { formatTimeLabel, formatUsedPercent } from './usage-format';
import { linePath, nearestPointIndex, type QuotaWindowSeries } from './usage-quota-math';

const VIEW_WIDTH = 720;
const VIEW_HEIGHT = 112;
const PLOT = { top: 6, right: 8, bottom: 18, left: 36 } as const;
const PLOT_WIDTH = VIEW_WIDTH - PLOT.left - PLOT.right;
const PLOT_HEIGHT = VIEW_HEIGHT - PLOT.top - PLOT.bottom;

export interface QuotaHistoryRow {
  readonly providerId: string;
  readonly name: string;
  readonly stale: boolean;
  /** Time-window labels from the live report. They drive the legend and colours. */
  readonly windowLabels: readonly string[];
  readonly series: readonly QuotaWindowSeries[];
}

export interface UsageQuotaHistoryProps {
  readonly rows: readonly QuotaHistoryRow[];
  readonly rangeHours: number;
  /** Range start and end in epoch ms. The x axis covers this span. */
  readonly startMs: number;
  readonly endMs: number;
}

function windowColor(index: number, dark: boolean): string {
  const palette = dark ? CATEGORICAL_SERIES_DARK : CATEGORICAL_SERIES_LIGHT;
  return palette[index % palette.length] ?? '';
}

const isDarkChart = (): boolean => isDarkTheme();

/** Colour follows the window label's position in the live report, not its history order. */
function labelColor(row: QuotaHistoryRow, label: string): string {
  return windowColor(Math.max(0, row.windowLabels.indexOf(label)), isDarkChart());
}

/** Nearest sample per window at time t, flattened across cycles. */
function readoutFor(row: QuotaHistoryRow, t: number): { label: string; pct: number; at: number }[] {
  return row.series.flatMap((window) => {
    const points = window.cycles.flat();
    const index = nearestPointIndex(
      points.map((p) => p.t),
      t,
    );
    const point = points[index];
    return point === undefined
      ? []
      : [{ label: window.label, pct: point.usedPercent, at: point.t }];
  });
}

interface HoverState {
  readonly providerId: string;
  readonly t: number;
  readonly pct: number;
}

/**
 * One small multiple per quota provider: percent used over the range, one line per
 * window label. Resets are vertical hairlines, so a drop after a reset is explained.
 */
export function UsageQuotaHistory(props: UsageQuotaHistoryProps): JSX.Element {
  const [hover, setHover] = createSignal<HoverState | null>(null);
  const x = createMemo(() =>
    linearScale([props.startMs, props.endMs], [PLOT.left, PLOT.left + PLOT_WIDTH]),
  );
  const y = createMemo(() => linearScale([0, 100], [PLOT.top + PLOT_HEIGHT, PLOT.top]));

  const timeFromPointer = (event: PointerEvent, svg: SVGSVGElement): number => {
    const rect = svg.getBoundingClientRect();
    const viewX = ((event.clientX - rect.left) / Math.max(1, rect.width)) * VIEW_WIDTH;
    const clamped = Math.min(PLOT.left + PLOT_WIDTH, Math.max(PLOT.left, viewX));
    const fraction = (clamped - PLOT.left) / PLOT_WIDTH;
    return props.startMs + fraction * (props.endMs - props.startMs);
  };

  return (
    <div class="flex flex-col gap-3" data-testid="usage-quota-history">
      <SectionLabel as="h3">Quota history</SectionLabel>
      <Show
        when={props.rows.length > 0}
        fallback={
          <EmptyState
            variant="compact"
            icon="i-mdi-gauge"
            title="No time-based quota windows yet"
            hint="Refresh live quota from the footer to start recording windows."
          />
        }
      >
        <For each={props.rows}>
          {(row) => {
            const hasData = (): boolean => row.series.some((window) => window.cycles.length > 0);
            return (
              <div
                data-testid={`usage-quota-${row.providerId}`}
                class="surface-card flex flex-col gap-2 rounded-card px-3 py-2.5"
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <p class="text-body-strong text-fg">{row.name}</p>
                  <div class="flex flex-wrap items-center gap-3 text-meta text-muted">
                    <For each={row.windowLabels}>
                      {(label, index) => (
                        <span class="flex items-center gap-1.5">
                          <span
                            class="h-0.5 w-3 shrink-0 rounded-pill"
                            style={{ 'background-color': windowColor(index(), isDarkChart()) }}
                            aria-hidden="true"
                          />
                          {label}
                        </span>
                      )}
                    </For>
                    <Show when={row.stale}>
                      <span>last known data</span>
                    </Show>
                  </div>
                </div>
                <Show
                  when={hasData()}
                  fallback={
                    <p class="py-3 text-center text-meta text-muted">
                      No snapshots in this range yet.
                    </p>
                  }
                >
                  <div class="relative">
                    <svg
                      role="img"
                      aria-label={`${row.name} quota percent used over the selected range`}
                      viewBox={`0 0 ${VIEW_WIDTH} ${VIEW_HEIGHT}`}
                      class="block h-auto w-full overflow-visible"
                      onPointerMove={(event) => {
                        const svg = event.currentTarget;
                        const t = timeFromPointer(event, svg);
                        const readout = readoutFor(row, t);
                        const first = readout[0];
                        setHover(
                          first === undefined
                            ? null
                            : { providerId: row.providerId, t: first.at, pct: first.pct },
                        );
                      }}
                      onPointerLeave={() => setHover(null)}
                    >
                      <For each={[0, 50, 100]}>
                        {(tick) => (
                          <g>
                            <line
                              x1={PLOT.left}
                              x2={PLOT.left + PLOT_WIDTH}
                              y1={y()(tick)}
                              y2={y()(tick)}
                              class={tick === 0 ? 'stroke-line' : 'stroke-line-subtle'}
                              stroke-width="1"
                            />
                            <text
                              x={PLOT.left - 6}
                              y={y()(tick) + 4}
                              text-anchor="end"
                              class="fill-muted text-meta tabular-nums"
                            >
                              {tick}%
                            </text>
                          </g>
                        )}
                      </For>
                      <text x={PLOT.left} y={VIEW_HEIGHT - 4} class="fill-muted text-meta">
                        {formatTimeLabel(props.startMs, props.rangeHours)}
                      </text>
                      <text
                        x={PLOT.left + PLOT_WIDTH}
                        y={VIEW_HEIGHT - 4}
                        text-anchor="end"
                        class="fill-muted text-meta"
                      >
                        {formatTimeLabel(props.endMs, props.rangeHours)}
                      </text>

                      <For each={row.series}>
                        {(window) => (
                          <For each={window.resetTimes}>
                            {(resetAt) => (
                              <line
                                x1={x()(resetAt)}
                                x2={x()(resetAt)}
                                y1={PLOT.top}
                                y2={PLOT.top + PLOT_HEIGHT}
                                class="stroke-line"
                                stroke-width="1"
                                data-testid="usage-quota-reset"
                              />
                            )}
                          </For>
                        )}
                      </For>

                      <For each={row.series}>
                        {(window) => (
                          <For each={window.cycles}>
                            {(cycle) => (
                              <>
                                <path
                                  d={linePath(
                                    cycle.map((p) => ({ x: x()(p.t), y: y()(p.usedPercent) })),
                                  )}
                                  fill="none"
                                  stroke={labelColor(row, window.label)}
                                  stroke-width="2"
                                  stroke-linecap="round"
                                  stroke-linejoin="round"
                                />
                                <Show when={cycle.length > 0}>
                                  <circle
                                    cx={x()(cycle[cycle.length - 1]?.t ?? props.endMs)}
                                    cy={y()(cycle[cycle.length - 1]?.usedPercent ?? 0)}
                                    r="4"
                                    fill={labelColor(row, window.label)}
                                  />
                                </Show>
                              </>
                            )}
                          </For>
                        )}
                      </For>

                      <Show when={hover()?.providerId === row.providerId ? hover() : null}>
                        {(state) => (
                          <line
                            x1={x()(state().t)}
                            x2={x()(state().t)}
                            y1={PLOT.top}
                            y2={PLOT.top + PLOT_HEIGHT}
                            class="stroke-fg/40"
                            stroke-width="1"
                            pointer-events="none"
                          />
                        )}
                      </Show>
                    </svg>
                    <Show when={hover()?.providerId === row.providerId ? hover() : null}>
                      {(state) => (
                        <div
                          data-testid="usage-quota-tooltip"
                          class={glassSurfaceClass({
                            class:
                              'pointer-events-none absolute top-1 z-10 flex -translate-x-1/2 flex-col gap-0.5 px-2.5 py-1.5 text-meta',
                          })}
                          style={{
                            left: `${Math.min(88, Math.max(12, (x()(state().t) / VIEW_WIDTH) * 100))}%`,
                          }}
                        >
                          <p class="text-muted">{formatTimeLabel(state().t, props.rangeHours)}</p>
                          <For each={readoutFor(row, state().t)}>
                            {(item) => (
                              <p class="flex items-center gap-2">
                                <span class="font-semibold tabular-nums text-fg">
                                  {formatUsedPercent(item.pct)}
                                </span>
                                <span class="text-muted">used · {item.label}</span>
                              </p>
                            )}
                          </For>
                        </div>
                      )}
                    </Show>
                  </div>
                </Show>
              </div>
            );
          }}
        </For>
      </Show>
    </div>
  );
}
