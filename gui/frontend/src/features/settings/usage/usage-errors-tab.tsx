import { For, Show, createMemo, createSignal, type JSX } from 'solid-js';
import type { UsageAndErrorAnalytics } from '../../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type {
  UsageErrorDailyPoint,
  UsageErrorMix,
} from '../../../../bindings/github.com/ur-wesley/fabrik/cli/internal/canvasstore/models';
import { FAILURE_CLASSES, failureClassVariant } from '../../../lib/api';
import { cn } from '../../../lib/utils';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { EmptyState } from '../../../components/ui/empty-state';
import { SectionLabel } from '../../../components/ui/section-label';
import { formatCompactNumber, formatRatioPercent } from './usage-format';

const CLASS_BAR: Record<string, string> = {
  auth: 'bg-danger',
  rate_limit: 'bg-warning',
  timeout: 'bg-accent',
  provider: 'bg-info',
  runtime: 'bg-purple',
  agent: 'bg-success',
  other: 'bg-muted',
};

function barFor(failureClass: string): string {
  return CLASS_BAR[failureClass] ?? 'bg-muted';
}

interface DayBucket {
  readonly day: string;
  readonly total: number;
  readonly segments: readonly { readonly failureClass: string; readonly count: number }[];
}

function bucketDaily(points: readonly UsageErrorDailyPoint[]): DayBucket[] {
  const byDay = new Map<string, Map<string, number>>();
  for (const point of points) {
    const day = point.day;
    let classes = byDay.get(day);
    if (classes === undefined) {
      classes = new Map<string, number>();
      byDay.set(day, classes);
    }
    classes.set(point.class, (classes.get(point.class) ?? 0) + point.count);
  }
  return [...byDay.entries()]
    .map(([day, classes]) => {
      const segments = [...classes.entries()]
        .map(([failureClass, count]) => ({ failureClass, count }))
        .toSorted((a, b) => b.count - a.count);
      const total = segments.reduce((sum, segment) => sum + segment.count, 0);
      return { day, total, segments };
    })
    .toSorted((a, b) => a.day.localeCompare(b.day));
}

function mixRows(mix: readonly UsageErrorMix[] | null | undefined): UsageErrorMix[] {
  return [...(mix ?? [])].toSorted((a, b) => b.count - a.count);
}

/** Errors tab: failure KPIs, daily stacked errors, mix (codes toggle), by agent/squad. */
export function UsageErrorsTab(props: {
  readonly analytics: UsageAndErrorAnalytics | null;
}): JSX.Element {
  const [showCodes, setShowCodes] = createSignal(false);

  const totals = createMemo(() => props.analytics?.totals);
  const errors = createMemo(() => props.analytics?.errors);
  const daily = createMemo(() => bucketDaily(errors()?.daily_by_class ?? []));
  const mix = createMemo(() =>
    mixRows(showCodes() ? errors()?.mix_by_code : errors()?.mix_by_class),
  );
  const maxMix = createMemo(() => mix().reduce((max, row) => Math.max(max, row.count), 0));
  const maxDay = createMemo(() => daily().reduce((max, day) => Math.max(max, day.total), 0));
  const agentsAffected = createMemo(() => (errors()?.by_agent ?? []).length);

  return (
    <Show
      when={props.analytics !== null}
      fallback={
        <EmptyState
          variant="compact"
          icon="i-mdi-shield-check-outline"
          title="No error analytics yet"
          hint="Failure attribution appears after attributed runs complete."
        />
      }
    >
      <div class="flex flex-col gap-6" data-testid="usage-errors">
        <div class="grid grid-cols-2 gap-2 md:grid-cols-3" data-testid="usage-error-kpis">
          <div class="surface-card flex min-w-0 flex-col gap-1 rounded-card px-3 py-2.5">
            <p class="truncate text-meta text-muted">Failed runs</p>
            <p class="text-2xl font-semibold text-fg tabular-nums">
              {formatCompactNumber(totals()?.failed_runs ?? 0)}
            </p>
            <p class="truncate text-meta text-muted">non-retryable + exhausted</p>
          </div>
          <div class="surface-card flex min-w-0 flex-col gap-1 rounded-card px-3 py-2.5">
            <p class="truncate text-meta text-muted">Failure rate</p>
            <p class="text-2xl font-semibold text-fg tabular-nums">
              {formatRatioPercent(totals()?.failure_rate ?? 0)}
            </p>
            <p class="truncate text-meta text-muted">failed over finished</p>
          </div>
          <div class="surface-card flex min-w-0 flex-col gap-1 rounded-card px-3 py-2.5">
            <p class="truncate text-meta text-muted">Agents affected</p>
            <p class="text-2xl font-semibold text-fg tabular-nums">{agentsAffected()}</p>
            <p class="truncate text-meta text-muted">agents with failures</p>
          </div>
        </div>

        <div class="flex flex-col gap-3">
          <SectionLabel as="h3">Daily errors by class</SectionLabel>
          <Show
            when={daily().length > 0}
            fallback={
              <EmptyState
                variant="compact"
                icon="i-mdi-check-circle-outline"
                title="No failures recorded"
              />
            }
          >
            <ul class="surface-card flex flex-col gap-2 rounded-card px-3 py-2.5">
              <For each={daily()}>
                {(day) => (
                  <li>
                    <div class="mb-1 flex items-baseline justify-between gap-2 text-meta">
                      <span class="text-code text-muted">{day.day}</span>
                      <span class="tabular-nums text-fg">{day.total} failed</span>
                    </div>
                    <div
                      class="flex h-2.5 w-full overflow-hidden rounded-pill bg-raised"
                      role="img"
                      aria-label={`${day.day}: ${day.total} failures`}
                    >
                      <For each={day.segments}>
                        {(segment) => (
                          <span
                            class={cn(barFor(segment.failureClass), 'h-full')}
                            style={{
                              width: `${maxDay() > 0 ? (segment.count / maxDay()) * 100 : 0}%`,
                            }}
                            title={`${segment.failureClass}: ${segment.count}`}
                          />
                        )}
                      </For>
                    </div>
                  </li>
                )}
              </For>
            </ul>
            <ul
              class="flex flex-wrap items-center gap-x-4 gap-y-1 text-meta"
              aria-label="Failure class legend"
            >
              <For each={FAILURE_CLASSES}>
                {(failureClass) => (
                  <li class="flex items-center gap-1.5 text-fg">
                    <span
                      class={cn('size-2.5 shrink-0 rounded-control', barFor(failureClass))}
                      aria-hidden="true"
                    />
                    {failureClass}
                  </li>
                )}
              </For>
            </ul>
          </Show>
        </div>

        <div class="flex flex-col gap-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <SectionLabel as="h3">Failure mix</SectionLabel>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              aria-pressed={showCodes()}
              onClick={() => setShowCodes((prev) => !prev)}
              class="h-6 px-1.5 text-meta"
            >
              {showCodes() ? 'Show classes' : 'Show raw codes'}
            </Button>
          </div>
          <Show
            when={mix().length > 0}
            fallback={<EmptyState variant="compact" title="No failures to mix" />}
          >
            <ul class="surface-card flex flex-col gap-1.5 rounded-card px-3 py-2.5">
              <For each={mix()}>
                {(row) => (
                  <li class="flex items-center gap-2 text-body">
                    <Show
                      when={!showCodes()}
                      fallback={
                        <span class="w-56 shrink-0 truncate text-code text-muted" title={row.key}>
                          {row.key}
                        </span>
                      }
                    >
                      <Badge
                        variant={failureClassVariant(row.key)}
                        class="w-24 shrink-0 capitalize"
                      >
                        {row.key}
                      </Badge>
                    </Show>
                    <span
                      class="h-2 min-w-1 rounded-pill bg-accent"
                      style={{
                        width: `${maxMix() > 0 ? Math.max(4, (row.count / maxMix()) * 100) : 4}%`,
                      }}
                      aria-hidden="true"
                    />
                    <span class="ml-auto tabular-nums text-fg">{row.count}</span>
                  </li>
                )}
              </For>
            </ul>
          </Show>
        </div>

        <div class="grid gap-6 md:grid-cols-2">
          <div class="flex flex-col gap-3">
            <SectionLabel as="h3">Errors by agent</SectionLabel>
            <Show
              when={(errors()?.by_agent ?? []).length > 0}
              fallback={<EmptyState variant="compact" title="No agent errors" />}
            >
              <ul class="surface-card flex flex-col gap-1.5 rounded-card px-3 py-2.5">
                <For each={mixRows(errors()?.by_agent)}>
                  {(row) => (
                    <li class="flex items-center gap-2 text-body">
                      <span class="min-w-0 flex-1 truncate text-code text-fg" title={row.key}>
                        {row.key}
                      </span>
                      <span class="tabular-nums text-muted">{row.count}</span>
                    </li>
                  )}
                </For>
              </ul>
            </Show>
          </div>
          <div class="flex flex-col gap-3">
            <SectionLabel as="h3">Errors by squad</SectionLabel>
            <Show
              when={(errors()?.by_squad ?? []).length > 0}
              fallback={<EmptyState variant="compact" title="No squad errors" />}
            >
              <ul class="surface-card flex flex-col gap-1.5 rounded-card px-3 py-2.5">
                <For each={mixRows(errors()?.by_squad)}>
                  {(row) => (
                    <li class="flex items-center gap-2 text-body">
                      <span class="min-w-0 flex-1 truncate text-code text-fg" title={row.key}>
                        {row.key}
                      </span>
                      <span class="tabular-nums text-muted">{row.count}</span>
                    </li>
                  )}
                </For>
              </ul>
            </Show>
          </div>
        </div>
      </div>
    </Show>
  );
}
