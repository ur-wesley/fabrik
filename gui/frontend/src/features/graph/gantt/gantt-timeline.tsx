import { For, Show, createEffect, createMemo, createSignal, onCleanup, type JSX } from 'solid-js';
import { ActionTipButton, FastTip, TruncateTooltip } from '../../../components/ui/action-tooltip';
import { cn } from '../../../lib/utils';
import type { FeatureGanttBar, FeatureGanttDep } from '../../../types/canvas';
import { formatTokenCount } from '../../tracker/queue-progress';
import type { LiveTokenMap } from '../graph-build-links';
import type { GanttSelection } from './gantt-inspector';
import {
  buildDependencyPaths,
  buildTimeTicks,
  formatBarWhen,
  formatDurationHuman,
  formatWhenStamp,
  parseIsoMs,
  projectBarTimeBounds,
  summarizeLaneStatus,
  timeToX,
  type GanttGroupMode,
  type GanttLane,
  type GanttTimeWindow,
} from './gantt-model';
import {
  barClasses,
  barStatusIcon,
  laneToneDot,
  laneToneTextClass,
  milestoneClasses,
  milestoneIcon,
} from './gantt-styles';
import { PaneHeader } from '../../../components/ui/pane-header';

export interface GanttTimelineProps {
  readonly lanes: readonly GanttLane[];
  readonly dependencies: readonly FeatureGanttDep[];
  readonly window: GanttTimeWindow;
  readonly nowMs: number;
  readonly zoomFactor: number;
  readonly groupMode: GanttGroupMode;
  readonly selectedId: string | null;
  readonly liveTokens?: LiveTokenMap;
  readonly scrollNowTrigger?: number;
  readonly onSelect: (sel: GanttSelection) => void;
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly onOpenIssue?: (issueId: string) => void;
}

const ROW_HEIGHT_PX = 48;

function formatBarClock(bar: FeatureGanttBar, nowMs: number): string {
  const bounds = projectBarTimeBounds(bar, nowMs);
  if (bar.is_live) {
    return `since ${formatWhenStamp(bounds.startMs, nowMs)}`;
  }
  if (bar.status === 'queued' || bar.status === 'planned') {
    return `~${formatWhenStamp(bounds.endMs, nowMs)}`;
  }
  return formatWhenStamp(bounds.endMs, nowMs);
}

export function GanttTimeline(props: GanttTimelineProps): JSX.Element {
  const [scrollerEl, setScrollerEl] = createSignal<HTMLDivElement | null>(null);
  const [viewportWidth, setViewportWidth] = createSignal(640);

  createEffect(() => {
    const el = scrollerEl();
    if (el === null) {
      return;
    }
    const updateWidth = (): void => {
      setViewportWidth(Math.max(240, el.clientWidth));
    };
    updateWidth();
    const ro = new ResizeObserver(updateWidth);
    ro.observe(el);
    onCleanup(() => ro.disconnect());
  });

  const chartWidthPx = createMemo(() =>
    Math.round(viewportWidth() * (props.zoomFactor > 1 ? props.zoomFactor : 1)),
  );

  const ticks = createMemo(() =>
    buildTimeTicks(props.window.startMs, props.window.endMs, chartWidthPx()),
  );

  const nowX = createMemo(() => timeToX(props.nowMs, props.window, chartWidthPx()));
  const showNowLine = createMemo(() => nowX() >= 0 && nowX() <= chartWidthPx());

  const depPaths = createMemo(() =>
    buildDependencyPaths({
      lanes: props.lanes,
      deps: props.dependencies,
      window: props.window,
      nowMs: props.nowMs,
      widthPx: chartWidthPx(),
      rowHeightPx: ROW_HEIGHT_PX,
    }),
  );

  const totalHeightPx = createMemo(() => Math.max(1, props.lanes.length) * ROW_HEIGHT_PX);

  createEffect(() => {
    const trig = props.scrollNowTrigger ?? 0;
    const el = scrollerEl();
    if (trig <= 0 || el === null) {
      return;
    }
    const x = nowX();
    el.scrollTo({ left: Math.max(0, x - el.clientWidth * 0.4), behavior: 'smooth' });
  });

  return (
    <div class="flex min-h-0 flex-1 overflow-y-auto overflow-x-hidden bg-base">
      <div class="w-64 shrink-0 border-r border-line bg-base">
        <PaneHeader class="sticky top-0 z-20 justify-between bg-panel">
          <span class="text-label">
            {props.groupMode === 'run' ? 'Integration Runs' : 'Feature Tasks'}
          </span>
          <span class="tnum text-code text-muted">{props.lanes.length}</span>
        </PaneHeader>
        <For each={props.lanes}>
          {(lane) => {
            const summary = () => summarizeLaneStatus(lane, props.nowMs);
            return (
              <div
                class="flex h-12 flex-col justify-center gap-0.5 border-b border-card-line/70 px-3"
                style={{ 'padding-left': `${String(12 + Math.min(lane.depth, 3) * 10)}px` }}
              >
                <div class="flex min-w-0 items-center gap-1.5">
                  <span
                    class={cn(
                      'size-2 shrink-0 rounded-pill',
                      laneToneDot(summary().tone, lane.kind),
                    )}
                    aria-hidden="true"
                  />
                  <Show
                    when={lane.thoughtId !== '' && props.onOpenThought !== undefined}
                    fallback={
                      <TruncateTooltip title={lane.label} triggerClass="min-w-0 flex-1 truncate">
                        <span class="min-w-0 flex-1 truncate text-body-strong leading-4 text-fg">
                          {lane.label}
                        </span>
                      </TruncateTooltip>
                    }
                  >
                    <FastTip
                      label={`${lane.label} (${lane.kind}) — Open on Canvas`}
                      triggerClass="min-w-0 flex-1"
                    >
                      {/* guard-allow raw-button: inline text link naming a timeline lane */}
                      <button
                        type="button"
                        onClick={() => props.onOpenThought?.(lane.thoughtId)}
                        class="min-w-0 flex-1 cursor-pointer truncate text-left text-body-strong leading-4 text-fg transition-colors hover:text-accent-text"
                      >
                        {lane.label}
                      </button>
                    </FastTip>
                  </Show>
                  <Show when={lane.archived}>
                    <span class="shrink-0 rounded-pill border border-line bg-panel px-1.5 py-px text-dense text-muted">
                      arch
                    </span>
                  </Show>
                  <Show when={lane.issueId !== ''}>
                    <FastTip label={`Open issue ${lane.issueId}`}>
                      {/* guard-allow raw-button: inline id chip linking to an issue */}
                      <button
                        type="button"
                        onClick={() => props.onOpenIssue?.(lane.issueId)}
                        class="shrink-0 cursor-pointer rounded-pill border border-line bg-panel px-1.5 py-px text-code text-accent-text hover:border-accent"
                      >
                        {lane.issueId}
                      </button>
                    </FastTip>
                  </Show>
                </div>
                <FastTip
                  label={`${summary().badge} · ${summary().whenLabel}`}
                  triggerClass="min-w-0 flex-1"
                >
                  <div class="tnum flex min-w-0 flex-1 items-center gap-1.5 pl-3.5 text-body leading-4">
                    <span class={cn('shrink-0 font-medium', laneToneTextClass(summary().tone))}>
                      {summary().badge}
                    </span>
                    <Show when={summary().progressLabel !== ''}>
                      <span class="shrink-0 font-mono text-muted">{summary().progressLabel}</span>
                    </Show>
                    <span class="min-w-0 flex-1 truncate font-mono text-muted">
                      {summary().whenLabel}
                    </span>
                  </div>
                </FastTip>
              </div>
            );
          }}
        </For>
      </div>

      <div ref={setScrollerEl} class="min-w-0 flex-1 overflow-x-auto bg-base">
        <div class="relative" style={{ width: `${String(chartWidthPx())}px` }}>
          <PaneHeader class="sticky top-0 z-20 overflow-hidden bg-panel px-0">
            <For each={ticks()}>
              {(tick) => (
                <div
                  class="absolute top-0 flex h-full items-center border-l border-line/60 pl-1.5"
                  style={{ left: `${String(tick.x)}px` }}
                >
                  <span class="tnum whitespace-nowrap text-code text-muted">{tick.label}</span>
                </div>
              )}
            </For>
            <Show when={showNowLine()}>
              <div
                class="pointer-events-none absolute top-1 z-30 -translate-x-1/2 rounded-pill bg-accent px-1.5 py-px text-code font-semibold text-on-accent"
                style={{ left: `${String(nowX())}px` }}
              >
                NOW
              </div>
            </Show>
          </PaneHeader>

          <div class="relative overflow-hidden" style={{ height: `${String(totalHeightPx())}px` }}>
            <For each={ticks()}>
              {(tick) => (
                <div
                  class="pointer-events-none absolute inset-y-0 border-l border-line/35"
                  style={{ left: `${String(tick.x)}px` }}
                />
              )}
            </For>

            <For each={props.lanes}>
              {(_, idx) => (
                <div
                  class="pointer-events-none absolute inset-x-0 h-12 border-b border-card-line/60"
                  style={{ top: `${String(idx() * ROW_HEIGHT_PX)}px` }}
                />
              )}
            </For>

            <Show when={showNowLine()}>
              <div
                class="pointer-events-none absolute inset-y-0 z-10 w-0.5 bg-accent/80"
                style={{ left: `${String(nowX())}px` }}
              />
            </Show>

            <svg
              class="pointer-events-none absolute inset-0 z-10 overflow-hidden"
              width={chartWidthPx()}
              height={totalHeightPx()}
              aria-hidden="true"
            >
              <defs>
                <marker
                  id="gantt-arrow-default"
                  viewBox="0 0 8 8"
                  refX="7"
                  refY="4"
                  markerWidth="6"
                  markerHeight="6"
                  orient="auto"
                >
                  <path d="M 0 1 L 7 4 L 0 7 z" class="fill-muted/70" />
                </marker>
                <marker
                  id="gantt-arrow-critical"
                  viewBox="0 0 8 8"
                  refX="7"
                  refY="4"
                  markerWidth="6"
                  markerHeight="6"
                  orient="auto"
                >
                  <path d="M 0 1 L 7 4 L 0 7 z" class="fill-accent" />
                </marker>
              </defs>
              <For each={depPaths()}>
                {(dep) => (
                  <path
                    d={dep.path}
                    fill="none"
                    stroke-width={dep.isCritical ? '2' : '1.25'}
                    stroke-dasharray={dep.kind === 'blocks' ? '4 3' : undefined}
                    marker-end={
                      dep.isCritical ? 'url(#gantt-arrow-critical)' : 'url(#gantt-arrow-default)'
                    }
                    class={dep.isCritical ? 'stroke-accent/80' : 'stroke-muted/50'}
                  />
                )}
              </For>
            </svg>

            <For each={props.lanes}>
              {(lane, idx) => (
                <div
                  class="absolute inset-x-0 h-12"
                  style={{ top: `${String(idx() * ROW_HEIGHT_PX)}px` }}
                >
                  <For each={lane.milestones}>
                    {(milestone) => {
                      const ms = () => parseIsoMs(milestone.start_at) ?? props.nowMs;
                      const x = () => timeToX(ms(), props.window, chartWidthPx());
                      const inWindow = () => x() >= -12 && x() <= chartWidthPx() + 12;
                      const spanW = () => {
                        const endMs = parseIsoMs(milestone.end_at);
                        if (endMs === null || endMs - ms() <= 5000) {
                          return 0;
                        }
                        return Math.max(8, timeToX(endMs, props.window, chartWidthPx()) - x());
                      };
                      return (
                        <Show when={inWindow()}>
                          <Show when={spanW() > 0}>
                            <div
                              class="pointer-events-none absolute top-5 h-2 rounded-pill bg-accent/20"
                              style={{ left: `${String(x())}px`, width: `${String(spanW())}px` }}
                            />
                          </Show>
                          <ActionTipButton
                            label={`${milestone.title} (${milestone.kind}) @ ${formatWhenStamp(ms(), props.nowMs)}`}
                            ariaLabel={milestone.title}
                            onClick={() => props.onSelect({ type: 'milestone', milestone })}
                            class={milestoneClasses(
                              milestone.kind,
                              props.selectedId === milestone.id,
                            )}
                            style={{ left: `${String(x())}px` }}
                          >
                            <span
                              class={cn('size-3.5', milestoneIcon(milestone.kind))}
                              aria-hidden="true"
                            />
                          </ActionTipButton>
                        </Show>
                      );
                    }}
                  </For>

                  <For each={lane.bars}>
                    {(bar) => {
                      const bounds = (): { readonly startMs: number; readonly endMs: number } =>
                        projectBarTimeBounds(bar, props.nowMs);
                      const leftPx = (): number =>
                        timeToX(bounds().startMs, props.window, chartWidthPx());
                      const widthPx = (): number => {
                        if (bar.is_milestone) {
                          return 24;
                        }
                        const raw =
                          timeToX(bounds().endMs, props.window, chartWidthPx()) - leftPx();
                        return Math.max(26, raw);
                      };
                      const durationLabel = (): string =>
                        formatDurationHuman((bounds().endMs - bounds().startMs) / 1000);
                      const clockLabel = (): string => formatBarClock(bar, props.nowMs);
                      const statusIcon = (): string | null => barStatusIcon(bar.status);
                      const liveTok = (): number => {
                        const live = bar.job_id ? props.liveTokens?.[bar.job_id] : undefined;
                        return (
                          Math.max(bar.tokens_in, live?.in ?? 0) +
                          Math.max(bar.tokens_out, live?.out ?? 0)
                        );
                      };
                      const barWhen = (): string => formatBarWhen(bar, props.nowMs);

                      return (
                        <Show
                          when={!bar.is_milestone}
                          fallback={
                            <ActionTipButton
                              label={`${bar.title} (${bar.status}, ${barWhen()})`}
                              ariaLabel={`${bar.title} ${barWhen()}`}
                              onClick={() => props.onSelect({ type: 'bar', bar })}
                              class={cn(
                                'absolute top-3 z-10 flex size-6 -translate-x-1/2 cursor-pointer items-center justify-center rounded-pill border border-danger/60 bg-danger-bg text-danger hover:scale-110 focus-visible:ring-2 focus-visible:ring-accent',
                                props.selectedId === bar.id && 'ring-2 ring-accent',
                              )}
                              style={{ left: `${String(leftPx())}px` }}
                            >
                              <span
                                class="i-mdi-alert-circle-outline size-3.5"
                                aria-hidden="true"
                              />
                            </ActionTipButton>
                          }
                        >
                          <ActionTipButton
                            label={`${bar.title} (${bar.status}, ${durationLabel()} · ${clockLabel()})`}
                            ariaLabel={`${bar.title} (${bar.status}, ${barWhen()})`}
                            onClick={() => props.onSelect({ type: 'bar', bar })}
                            class={cn(barClasses(bar, props.selectedId === bar.id), 'z-10')}
                            style={{
                              left: `${String(leftPx())}px`,
                              width: `${String(widthPx())}px`,
                            }}
                          >
                            <Show when={bar.is_live}>
                              <span
                                class="size-2 shrink-0 animate-pulse rounded-pill bg-accent"
                                aria-hidden="true"
                              />
                            </Show>
                            <Show when={!bar.is_live && statusIcon() !== null}>
                              <span
                                class={cn('size-3.5 shrink-0 opacity-85', statusIcon() ?? '')}
                                aria-hidden="true"
                              />
                            </Show>
                            <span class="min-w-0 flex-1 truncate font-medium">{bar.title}</span>
                            <Show when={widthPx() > 75}>
                              <span class="shrink-0 font-mono opacity-80">{durationLabel()}</span>
                            </Show>
                            <Show when={widthPx() > 165}>
                              <span class="shrink-0 font-mono opacity-75">· {clockLabel()}</span>
                            </Show>
                            <Show when={widthPx() > 240 && liveTok() > 0}>
                              <span class="shrink-0 font-mono opacity-75">
                                · {formatTokenCount(liveTok())}t
                              </span>
                            </Show>
                          </ActionTipButton>
                        </Show>
                      );
                    }}
                  </For>
                </div>
              )}
            </For>
          </div>
        </div>
      </div>
    </div>
  );
}
