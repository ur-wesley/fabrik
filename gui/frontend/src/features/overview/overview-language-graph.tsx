import { For, Show, createMemo, createSignal, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { RowButton } from '../../components/ui/row-button';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { Tooltip } from '../../components/ui/tooltip';
import { SectionLabel } from '../../components/ui/section-label';
import {
  Table,
  TableBody,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from '../../components/ui/table';
import { cn } from '../../lib/utils';
import type {
  ProjectLanguageStat,
  ProjectLocStat,
  ProjectLocSummary,
  ProjectOverview,
} from '../../types/workspace';
import { formatBytes } from './overview-model';
import { Skeleton } from '../../components/ui/skeleton';
import { EmptyState } from '../../components/ui/empty-state';

export type LanguageScope = 'code' | 'all' | 'loc';

export interface OverviewLanguageGraphProps {
  readonly overview: ProjectOverview | null | undefined;
  readonly loading?: boolean;
  readonly class?: string;
}

interface BarSegment {
  readonly language: string;
  readonly color: string;
  readonly percent: number;
  readonly tooltip: string;
}

const MAX_LOC_BAR_SEGMENTS = 7;
const MIN_LOC_BAR_PERCENT = 0.5;

function formatLangTooltip(lang: ProjectLanguageStat): string {
  const fileWord = lang.files === 1 ? 'file' : 'files';
  return `${lang.language}: ${lang.percent.toFixed(1)}% · ${formatBytes(lang.bytes)} · ${lang.files.toLocaleString()} ${fileWord}`;
}

function formatLocTooltip(stat: ProjectLocStat): string {
  const fileWord = stat.files === 1 ? 'file' : 'files';
  return `${stat.language}: ${stat.percent.toFixed(1)}% · ${stat.code.toLocaleString()} code · ${stat.comments.toLocaleString()} cmts · ${stat.blanks.toLocaleString()} blanks (${stat.files.toLocaleString()} ${fileWord})`;
}

/**
 * The aggregated "Other" slice has no backend color, so it renders with the
 * semantic `bg-muted/50` class instead of a hardcoded hex. Backend-provided
 * language colors stay as inline styles (data, not theme); an empty string
 * there also falls back to the same semantic class.
 */
function isFallbackSegmentColor(color: string): boolean {
  return color === '';
}

function buildLocBarSegments(items: readonly ProjectLocStat[]): readonly BarSegment[] {
  const primary: BarSegment[] = [];
  let otherFiles = 0;
  let otherCode = 0;
  let otherComments = 0;
  let otherBlanks = 0;
  let otherPercent = 0;

  for (const [idx, item] of items.entries()) {
    if (
      idx < MAX_LOC_BAR_SEGMENTS &&
      (item.percent >= MIN_LOC_BAR_PERCENT || items.length <= MAX_LOC_BAR_SEGMENTS)
    ) {
      primary.push({
        language: item.language,
        color: item.color,
        percent: item.percent,
        tooltip: formatLocTooltip(item),
      });
    } else {
      otherFiles += item.files;
      otherCode += item.code;
      otherComments += item.comments;
      otherBlanks += item.blanks;
      otherPercent += item.percent;
    }
  }

  if (otherPercent > 0) {
    const fileWord = otherFiles === 1 ? 'file' : 'files';
    primary.push({
      language: 'Other',
      color: '',
      percent: otherPercent,
      tooltip: `Other: ${otherPercent.toFixed(1)}% · ${otherCode.toLocaleString()} code · ${otherComments.toLocaleString()} cmts · ${otherBlanks.toLocaleString()} blanks (${otherFiles.toLocaleString()} ${fileWord})`,
    });
  }

  return primary;
}

function segmentDimClass(hovered: string | null, language: string): string {
  if (hovered === null || hovered === language) {
    return 'opacity-100';
  }
  return 'opacity-35';
}

function sumLanguageBytes(items: readonly ProjectLanguageStat[]): number {
  let total = 0;
  for (const item of items) {
    total += item.bytes;
  }
  return total;
}

function formatScopeCaption(
  scope: LanguageScope,
  totalBytes: number,
  locTotal: ProjectLocSummary,
  locTruncated: boolean,
): string {
  if (scope === 'loc') {
    const base = `${locTotal.code.toLocaleString()} code · ${locTotal.comments.toLocaleString()} cmts · ${locTotal.blanks.toLocaleString()} blanks`;
    return locTruncated ? `${base} (partial)` : base;
  }
  if (scope === 'code') {
    return `${formatBytes(totalBytes)} Linguist code bytes`;
  }
  return `${formatBytes(totalBytes)} incl. docs & data`;
}

export function OverviewLanguageGraph(props: OverviewLanguageGraphProps): JSX.Element {
  const [scope, setScope] = createSignal<LanguageScope>('code');
  const [hoveredLang, setHoveredLang] = createSignal<string | null>(null);

  const codeLanguages = createMemo(
    (): readonly ProjectLanguageStat[] => props.overview?.languages ?? [],
  );
  const allLanguages = createMemo(
    (): readonly ProjectLanguageStat[] => props.overview?.all_languages ?? [],
  );
  const locLanguages = createMemo(
    (): readonly ProjectLocStat[] => props.overview?.loc_languages ?? [],
  );
  const locTotal = createMemo(
    (): ProjectLocSummary =>
      props.overview?.loc_total ?? { files: 0, lines: 0, code: 0, comments: 0, blanks: 0 },
  );

  const hasAllOption = createMemo((): boolean => {
    const code = codeLanguages();
    const all = allLanguages();
    if (all.length === 0) {
      return false;
    }
    if (all.length !== code.length) {
      return true;
    }
    return sumLanguageBytes(all) !== sumLanguageBytes(code);
  });

  const hasLocOption = createMemo((): boolean => locLanguages().length > 0);
  const showScopeToggle = createMemo((): boolean => hasAllOption() || hasLocOption());

  const activeByteLanguages = createMemo((): readonly ProjectLanguageStat[] => {
    if (scope() === 'all' && allLanguages().length > 0) {
      return allLanguages();
    }
    if (codeLanguages().length > 0) {
      return codeLanguages();
    }
    return allLanguages();
  });

  const barSegments = createMemo((): readonly BarSegment[] => {
    if (scope() === 'loc' && locLanguages().length > 0) {
      return buildLocBarSegments(locLanguages());
    }
    return activeByteLanguages().map((lang) => ({
      language: lang.language,
      color: lang.color,
      percent: lang.percent,
      tooltip: formatLangTooltip(lang),
    }));
  });

  const activeTotalBytes = createMemo((): number => {
    const ov = props.overview;
    if (scope() === 'code' && ov !== undefined && ov !== null && ov.language_total_bytes > 0) {
      return ov.language_total_bytes;
    }
    return sumLanguageBytes(activeByteLanguages());
  });

  const captionText = createMemo((): string =>
    formatScopeCaption(
      scope(),
      activeTotalBytes(),
      locTotal(),
      props.overview?.loc_truncated === true,
    ),
  );

  return (
    <section class={cn('flex flex-col gap-2.5 py-4', props.class)} aria-label="Languages breakdown">
      <div class="flex items-center justify-between gap-2">
        <SectionLabel as="h2">Languages</SectionLabel>
        <Show when={showScopeToggle()}>
          <SegmentedControl
            size="sm"
            aria-label="Language scope"
            value={scope()}
            onChange={(next) => {
              if (next === 'code' || next === 'all' || next === 'loc') {
                setScope(next);
              }
            }}
            options={[
              { value: 'code', label: 'Code' },
              ...(hasAllOption() ? [{ value: 'all', label: 'All' }] : []),
              ...(hasLocOption() ? [{ value: 'loc', label: 'LOC' }] : []),
            ]}
          />
        </Show>
      </div>

      <Show
        when={barSegments().length > 0}
        fallback={
          <Show
            when={props.loading === true}
            fallback={<EmptyState variant="compact" title="No language telemetry yet" />}
          >
            <div role="status" aria-label="Loading language breakdown" class="flex flex-col gap-2">
              <Skeleton variant="block" class="h-2 w-full rounded-pill" />
              <Skeleton variant="line" class="w-2/3" />
            </div>
          </Show>
        }
      >
        <div
          class="flex h-2 w-full gap-px overflow-hidden rounded-pill bg-panel"
          role="img"
          aria-label="Language distribution bar"
        >
          <For each={barSegments()}>
            {(seg) => (
              <Tooltip
                content={
                  <span class="inline-flex items-center gap-1.5">
                    <span
                      class={cn(
                        'size-2 shrink-0 rounded-pill',
                        isFallbackSegmentColor(seg.color) && 'bg-muted/50',
                      )}
                      style={
                        isFallbackSegmentColor(seg.color) ? {} : { 'background-color': seg.color }
                      }
                      aria-hidden="true"
                    />
                    <span>{seg.tooltip}</span>
                  </span>
                }
                triggerAs="button"
                triggerClass={cn(
                  'h-full min-w-1 cursor-pointer transition-opacity focus:outline-none',
                  segmentDimClass(hoveredLang(), seg.language),
                  isFallbackSegmentColor(seg.color) && 'bg-muted/50',
                )}
                triggerProps={{
                  type: 'button',
                  'data-lang': seg.language,
                  'aria-label': seg.tooltip,
                  onMouseEnter: () => setHoveredLang(seg.language),
                  onMouseLeave: () => setHoveredLang(null),
                  onFocus: () => setHoveredLang(seg.language),
                  onBlur: () => setHoveredLang(null),
                  style: {
                    width: `${seg.percent}%`,
                    'flex-grow': String(Math.max(seg.percent, 0.5)),
                    ...(isFallbackSegmentColor(seg.color) ? {} : { 'background-color': seg.color }),
                  },
                }}
              >
                {null}
              </Tooltip>
            )}
          </For>
        </div>

        <Show
          when={scope() === 'loc' && locLanguages().length > 0}
          fallback={
            <div class="grid grid-cols-2 gap-x-4 gap-y-1 text-body">
              <For each={activeByteLanguages()}>
                {(lang) => (
                  <FastTip label={formatLangTooltip(lang)} triggerClass="w-full">
                    <RowButton
                      data-lang-legend={lang.language}
                      onMouseEnter={() => setHoveredLang(lang.language)}
                      onMouseLeave={() => setHoveredLang(null)}
                      onFocus={() => setHoveredLang(lang.language)}
                      onBlur={() => setHoveredLang(null)}
                      class={cn(
                        'min-w-0 justify-between gap-1.5 px-1 py-0.5 transition-opacity hover:bg-panel/70',
                        segmentDimClass(hoveredLang(), lang.language),
                      )}
                    >
                      <span class="flex min-w-0 items-center gap-1.5">
                        <span
                          class={cn(
                            'size-2 shrink-0 rounded-pill',
                            isFallbackSegmentColor(lang.color) && 'bg-muted/50',
                          )}
                          style={
                            isFallbackSegmentColor(lang.color)
                              ? {}
                              : { 'background-color': lang.color }
                          }
                          aria-hidden="true"
                        />
                        <span class="truncate text-body-strong text-fg">{lang.language}</span>
                      </span>
                      <span class="tnum shrink-0 font-mono text-muted">
                        {lang.percent.toFixed(1)}%
                      </span>
                    </RowButton>
                  </FastTip>
                )}
              </For>
            </div>
          }
        >
          <div class="w-full overflow-x-auto">
            <Table aria-label="Tokei lines of code breakdown" class="text-dense">
              <TableHeader>
                <TableRow>
                  <TableHead class="py-1 pr-2 font-medium">Language</TableHead>
                  <TableHead class="px-1.5 py-1 text-right font-medium">Files</TableHead>
                  <TableHead class="px-1.5 py-1 text-right font-medium">Lines</TableHead>
                  <TableHead class="px-1.5 py-1 text-right font-medium text-fg">Code</TableHead>
                  <TableHead class="px-1.5 py-1 text-right font-medium">Cmts</TableHead>
                  <TableHead class="py-1 pl-1.5 text-right font-medium">Blanks</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <For each={locLanguages()}>
                  {(stat) => (
                    <TableRow
                      data-loc-row={stat.language}
                      onMouseEnter={() => setHoveredLang(stat.language)}
                      onMouseLeave={() => setHoveredLang(null)}
                      class={cn(
                        'transition-opacity hover:bg-panel/60',
                        segmentDimClass(hoveredLang(), stat.language),
                      )}
                    >
                      <TableCell class="max-w-28 py-1 pr-2">
                        <FastTip label={formatLocTooltip(stat)} triggerClass="w-full">
                          <span class="flex min-w-0 items-center gap-1.5">
                            <span
                              class={cn(
                                'size-2 shrink-0 rounded-pill',
                                isFallbackSegmentColor(stat.color) && 'bg-muted/50',
                              )}
                              style={
                                isFallbackSegmentColor(stat.color)
                                  ? {}
                                  : { 'background-color': stat.color }
                              }
                              aria-hidden="true"
                            />
                            <span class="truncate font-medium text-fg">{stat.language}</span>
                          </span>
                        </FastTip>
                      </TableCell>
                      <TableCell class="tnum px-1.5 py-1 text-right font-mono text-muted">
                        {stat.files.toLocaleString()}
                      </TableCell>
                      <TableCell class="tnum px-1.5 py-1 text-right font-mono text-muted">
                        {stat.lines.toLocaleString()}
                      </TableCell>
                      <TableCell class="tnum px-1.5 py-1 text-right font-mono font-medium text-fg">
                        {stat.code.toLocaleString()}
                      </TableCell>
                      <TableCell class="tnum px-1.5 py-1 text-right font-mono text-muted">
                        {stat.comments.toLocaleString()}
                      </TableCell>
                      <TableCell class="tnum py-1 pl-1.5 text-right font-mono text-muted">
                        {stat.blanks.toLocaleString()}
                      </TableCell>
                    </TableRow>
                  )}
                </For>
              </TableBody>
              <TableFooter>
                <TableRow class="border-t border-line font-semibold text-fg">
                  <TableCell class="py-1.5 pr-2">Total</TableCell>
                  <TableCell class="tnum px-1.5 py-1.5 text-right font-mono">
                    {locTotal().files.toLocaleString()}
                  </TableCell>
                  <TableCell class="tnum px-1.5 py-1.5 text-right font-mono">
                    {locTotal().lines.toLocaleString()}
                  </TableCell>
                  <TableCell class="tnum px-1.5 py-1.5 text-right font-mono">
                    {locTotal().code.toLocaleString()}
                  </TableCell>
                  <TableCell class="tnum px-1.5 py-1.5 text-right font-mono text-muted">
                    {locTotal().comments.toLocaleString()}
                  </TableCell>
                  <TableCell class="tnum py-1.5 pl-1.5 text-right font-mono text-muted">
                    {locTotal().blanks.toLocaleString()}
                  </TableCell>
                </TableRow>
              </TableFooter>
            </Table>
          </div>
        </Show>

        <p class="tnum m-0 text-code text-muted">{captionText()}</p>
      </Show>
    </section>
  );
}
