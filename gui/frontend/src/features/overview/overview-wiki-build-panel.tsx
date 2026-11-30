import { createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { RowButton } from '../../components/ui/row-button';
import { Spinner } from '../../components/ui/spinner';
import type { WikiBuildStage } from '../../lib/api/workspace';
import type { WikiPageStatus } from '../../lib/api/wiki';
import { Progress } from '../../components/ui/progress';
import { cn } from '../../lib/utils';
import type { WikiBuildCounts, WikiBuildState } from './wiki-build-store';
import { buildPageTree } from './wiki-tree';

const BUILD_STEPS: readonly {
  readonly label: string;
  readonly stages: readonly WikiBuildStage[];
}[] = [
  { label: 'Scan', stages: ['graph'] },
  { label: 'Plan', stages: ['planning', 'outline'] },
  { label: 'Write', stages: ['writing'] },
  { label: 'Index', stages: ['indexing', 'site'] },
];

// Human headline for the stage the build is in. Terminal stages never show a headline.
const STAGE_HEADLINES: Partial<Readonly<Record<WikiBuildStage, string>>> = {
  graph: 'Scanning repository',
  planning: 'Planning outline',
  outline: 'Planning outline',
  writing: 'Writing pages',
  indexing: 'Building search index',
  site: 'Building search index',
};

// Index of the stage bar segment a stage belongs to, or -1 for terminal stages.
function buildStepIndex(stage: WikiBuildStage): number {
  return BUILD_STEPS.findIndex((step) => step.stages.includes(stage));
}

const PAGE_STATUS_ORDER: readonly WikiPageStatus[] = [
  'done',
  'writing',
  'queued',
  'cached',
  'updated',
  'reanchored',
  'kept',
  'failed',
];

// The Pages toggle label with the non-zero status counts, e.g. "Pages · 12 done · 2 writing · 30 queued".
export function pageStatusSummary(pages: readonly { readonly status: WikiPageStatus }[]): string {
  const parts = ['Pages'];
  for (const status of PAGE_STATUS_ORDER) {
    const count = pages.filter((page) => page.status === status).length;
    if (count > 0) {
      parts.push(`${count} ${status}`);
    }
  }
  return parts.join(' · ');
}

// Indent per tree level. Tailwind needs the full class names written out.
const TREE_INDENT: readonly string[] = ['', 'pl-4', 'pl-8', 'pl-12'];

// The non-zero outcome counts of a finished build, each prefixed with the " · " separator.
function countsSummary(counts: WikiBuildCounts | null): string {
  if (counts === null) {
    return '';
  }
  const entries: readonly (readonly [number, string])[] = [
    [counts.updated, 'updated'],
    [counts.reanchored, 're-anchored'],
    [counts.written, 'new'],
    [counts.cached, 'unchanged'],
    [counts.kept, 'kept'],
    [counts.failed, 'failed'],
  ];
  return entries
    .filter(([n]) => n > 0)
    .map(([n, label]) => ` · ${n} ${label}`)
    .join('');
}

export function formatBuildClock(ms: number): string {
  const totalSeconds = Math.max(0, Math.floor(ms / 1000));
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = String(totalSeconds % 60).padStart(2, '0');
  return `${minutes}:${seconds}`;
}

// A writing page shows a spinner instead of a glyph, so its entry stays empty.
const PAGE_GLYPHS: Readonly<Record<WikiPageStatus, string>> = {
  queued: '○',
  writing: '',
  done: '✓',
  cached: '↺',
  failed: '⚠',
  updated: '✎',
  reanchored: '⇅',
  kept: '⚠',
};

const PAGE_GLYPH_CLASSES: Readonly<Record<WikiPageStatus, string>> = {
  queued: 'text-muted',
  writing: 'text-accent-text',
  done: 'text-success',
  cached: 'text-muted',
  failed: 'text-warning',
  updated: 'text-success',
  reanchored: 'text-muted',
  kept: 'text-muted',
};

export interface WikiBuildPanelProps {
  readonly state: WikiBuildState;
  readonly elapsedMs: number;
  readonly onCancel: () => void;
  readonly onRetryFailed: () => void;
}

// Progress panel for an AI build. The store keeps a finished build for a short retention window,
// so the same panel also shows the outcome summary after completion.
export function WikiBuildPanel(props: WikiBuildPanelProps): JSX.Element {
  const [local] = splitProps(props, ['state', 'elapsedMs', 'onCancel', 'onRetryFailed']);
  const [pagesOpen, setPagesOpen] = createSignal(false);

  const active = (): boolean => local.state.finishedAt === 0;
  const stepIndex = (): number => buildStepIndex(local.state.stage);
  const modelText = (): string => local.state.model || local.state.provider;
  const modelLabel = (): string =>
    [local.state.provider, local.state.model].filter((part) => part !== '').join(' / ');
  const lastActivity = (): string => local.state.activity[local.state.activity.length - 1] ?? '';
  const headline = (): string => {
    const phase = STAGE_HEADLINES[local.state.stage] ?? 'Building wiki';
    const total = local.state.totalPages;
    return total > 0 ? `${phase} · ${local.state.completedPages} of ${total}` : phase;
  };
  const percent = (): number => {
    const total = local.state.totalPages;
    if (total <= 0) {
      return 0;
    }
    return Math.min(100, Math.round((local.state.completedPages / total) * 100));
  };
  const failedCount = (): number => local.state.counts?.failed ?? 0;

  const isDone = (index: number): boolean => local.state.stage === 'done' || index < stepIndex();
  const isCurrent = (index: number): boolean => active() && index === stepIndex();

  const stepValue = (index: number): number => {
    if (isDone(index)) {
      return 100;
    }
    if (isCurrent(index)) {
      return percent();
    }
    return 0;
  };
  const stepIndeterminate = (index: number): boolean => {
    if (!isCurrent(index) || isDone(index)) {
      return false;
    }
    const writesPages = BUILD_STEPS[index]?.stages.includes('writing') ?? false;
    if (writesPages && local.state.totalPages > 0) {
      return false;
    }
    return true;
  };
  const summary = (): JSX.Element => {
    if (local.state.stage === 'error') {
      return (
        <TruncateTooltip
          title={local.state.error}
          triggerClass="block min-w-0 truncate text-danger"
        >
          {local.state.error !== '' ? `Failed: ${local.state.error}` : 'Failed'}
        </TruncateTooltip>
      );
    }
    if (local.state.stage === 'cancelled') {
      return <span class="text-muted">Cancelled</span>;
    }
    const counts = local.state.counts;
    const duration = formatBuildClock(local.state.finishedAt - local.state.startedAt);
    return (
      <div class="flex flex-wrap items-center gap-2">
        <span class="font-mono tnum text-fg">
          {`Done in ${duration}`}
          <Show when={counts !== null}>{countsSummary(counts)}</Show>
        </span>
        <Show when={failedCount() > 0}>
          <Button variant="outline" size="sm" onClick={() => local.onRetryFailed()}>
            Retry failed
          </Button>
        </Show>
      </div>
    );
  };

  return (
    <div
      role="region"
      aria-label="Wiki build progress"
      class="flex flex-col gap-1.5 border-b border-line bg-panel/30 px-4 py-2.5 text-meta"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex min-w-0 items-center gap-2">
          <Show when={active()}>
            <Spinner size="sm" class="text-accent-text" />
            <span role="status" aria-live="polite" class="truncate text-body-strong text-fg">
              {headline()}
            </span>
          </Show>
        </div>
        <div class="flex min-w-0 items-center gap-2 text-code text-muted tnum">
          <Show when={modelText() !== ''}>
            <TruncateTooltip
              title={modelLabel()}
              triggerClass="block min-w-0 max-w-48 truncate font-mono"
            >
              {modelText()}
            </TruncateTooltip>
            <span aria-hidden="true"> · </span>
          </Show>
          <span class="font-mono" aria-hidden="true">
            {formatBuildClock(local.elapsedMs)}
          </span>
          <Show when={active()}>
            <Button
              variant="ghost"
              size="sm"
              disabled={local.state.runId === ''}
              onClick={() => local.onCancel()}
            >
              Cancel
            </Button>
          </Show>
        </div>
      </div>

      <ol aria-label="Build stages" class="flex w-full items-start gap-1">
        <For each={BUILD_STEPS}>
          {(step, index) => (
            <li
              class="flex min-w-0 flex-1 flex-col gap-1"
              aria-current={isCurrent(index()) ? 'step' : undefined}
            >
              <Show
                when={isDone(index()) || isCurrent(index())}
                fallback={<div class="h-1 w-full overflow-hidden rounded-pill bg-panel" />}
              >
                <Progress
                  value={stepValue(index())}
                  indeterminate={stepIndeterminate(index())}
                  size="xs"
                  aria-label={step.label}
                />
              </Show>
              <span
                class={cn('truncate text-dense', isCurrent(index()) ? 'text-fg' : 'text-muted')}
              >
                {step.label}
              </span>
            </li>
          )}
        </For>
      </ol>

      <Show when={active() && lastActivity() !== ''}>
        <div class="flex min-w-0 items-center gap-1.5 text-meta">
          <span class="i-mdi-subdirectory-arrow-right size-3.5 shrink-0" aria-hidden="true" />
          <TruncateTooltip
            title={lastActivity()}
            triggerClass="block min-w-0 truncate font-mono text-code text-muted"
          >
            {lastActivity()}
          </TruncateTooltip>
        </div>
      </Show>

      <Show when={!active()}>
        <div role="status" aria-live="polite">
          {summary()}
        </div>
      </Show>

      <Show when={local.state.pages.length > 0}>
        <div>
          <RowButton
            class="inline-flex items-center gap-1 px-0 py-0.5 text-muted hover:text-fg"
            aria-expanded={pagesOpen()}
            aria-controls={pagesOpen() ? 'wiki-build-pages' : undefined}
            onClick={() => setPagesOpen((open) => !open)}
          >
            <span aria-hidden="true">{pagesOpen() ? '▾' : '▸'}</span>
            <span>{pageStatusSummary(local.state.pages)}</span>
          </RowButton>
          <Show when={pagesOpen()}>
            <ul id="wiki-build-pages" class="mt-1 flex flex-col gap-0.5">
              <For each={buildPageTree(local.state.pages)}>
                {(node) => (
                  <li
                    data-page-status={node.page.status}
                    class={cn(
                      'flex min-w-0 items-center gap-2 text-code text-muted',
                      TREE_INDENT[Math.min(node.depth, TREE_INDENT.length - 1)],
                    )}
                  >
                    <span data-page-number class="shrink-0 font-mono tnum text-muted/70">
                      {node.number}
                    </span>
                    <Show
                      when={node.page.status !== 'failed'}
                      fallback={
                        <FastTip label={node.page.error ?? 'Failed'}>
                          <span class={cn('w-3 text-center', PAGE_GLYPH_CLASSES.failed)}>⚠</span>
                        </FastTip>
                      }
                    >
                      <Show
                        when={node.page.status !== 'writing'}
                        fallback={
                          <Spinner size="xs" label="Writing page" class="text-accent-text" />
                        }
                      >
                        <span
                          aria-hidden="true"
                          class={cn('w-3 text-center', PAGE_GLYPH_CLASSES[node.page.status])}
                        >
                          {PAGE_GLYPHS[node.page.status]}
                        </span>
                      </Show>
                    </Show>
                    <span class="sr-only">{node.page.status}</span>
                    <TruncateTooltip title={node.page.title} triggerClass="min-w-0 truncate">
                      {node.page.title}
                    </TruncateTooltip>
                  </li>
                )}
              </For>
            </ul>
          </Show>
        </div>
      </Show>
    </div>
  );
}
