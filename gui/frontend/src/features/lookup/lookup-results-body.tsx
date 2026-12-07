import { EmptyState } from '../../components/ui/empty-state';
import { For, Show, Suspense, lazy, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { SectionLabel } from '../../components/ui/section-label';
import { GRAPH_BUDGET_MAX, GRAPH_CYPHER_LIMIT_MAX, GRAPH_NODES_MAX } from '../../types/graph';
import { edgeDst, edgeSrc } from './lookup-columns';
import { GodsPanel, RoutesPanel, SmartGroupsPanel } from './lookup-panels';
import { BuildBanner, OverviewErrorCard, StatusErrorCard } from './lookup-status';
import type { LookupController } from './use-lookup-controller';
import { Spinner } from '../../components/ui/spinner';
import { PaneHeader } from '../../components/ui/pane-header';
import { SkeletonList } from '../../components/ui/skeleton';

// The canvas pulls `sigma` + `graphology`; the toolbar, search and inspector paint without them.
const LazyGraphCanvas = lazy(() =>
  import('./graph-canvas').then((m) => ({ default: m.GraphCanvas })),
);

function smartListEmptyText(query: string, smartLoading: boolean, c360Loading: boolean): string {
  if (query !== '') {
    return smartLoading ? 'searching…' : 'no matches — try another symbol.';
  }
  return c360Loading
    ? 'loading overview…'
    : 'Search a symbol to explore the graph (smart groups by process, then community).';
}

/**
 * Main code-graph results column: banners, smart canvas/lists explorer, routes tab, clamp notes.
 */
export function LookupResultsBody(props: { readonly ctrl: LookupController }): JSX.Element {
  const c = () => props.ctrl;

  return (
    <section
      aria-label="Lookup results"
      class={
        c().graphCanvas()
          ? 'flex min-h-0 flex-col overflow-hidden surface-workspace'
          : 'min-h-0 surface-workspace lg:overflow-y-auto'
      }
    >
      <Show when={c().status() !== null && c().needsBuild()}>
        <BuildBanner
          indexed={c().status()?.indexed === true}
          needsFresh={c().status()?.needs_fresh === true}
          schemaVersion={c().status()?.schema_version ?? 0}
          building={c().building()}
          busy={c().buildBusy()}
          staleFiles={c().staleFiles()}
          onBuild={() => c().handleBuild(c().status()?.needs_fresh === true)}
        />
      </Show>

      <Show when={c().buildInfo()}>
        {(build) => (
          <p class="flex h-7 shrink-0 items-center gap-2 border-b border-line px-2 text-meta">
            build: {build().nodes} nodes · {build().edges} edges · {build().files} files (
            {build().parsed} parsed, {build().skipped} skipped)
          </p>
        )}
      </Show>

      <Show when={c().checkInfo()}>
        {(check) => (
          <p class="flex h-7 shrink-0 items-center border-b border-line px-2 text-meta">
            check: {check()[1] ? `stale (${check()[0]?.stale_files ?? 0})` : 'fresh'}
            {(check()[0]?.stale ?? []).length > 0
              ? ` — ${(check()[0]?.stale ?? []).slice(0, 5).join(', ')}`
              : ''}
          </p>
        )}
      </Show>

      <Show when={c().repairInfo()}>
        {(repair) => (
          <p class="flex h-7 shrink-0 items-center border-b border-line px-2 text-meta">
            repair-fts: {repair().symbols} symbols · {repair().fts_rows} fts ·{' '}
            {repair().trigram_rows} trigrams · {repair().repaired ? 'repaired' : 'healthy'}
          </p>
        )}
      </Show>

      <StatusErrorCard
        error={c().statusError()}
        busy={c().statusLoading()}
        onRetry={c().handleRetryStatus}
      />
      <OverviewErrorCard
        error={c().smartError()}
        busy={c().busy()}
        onRetry={c().handleRetrySmart}
      />

      <Show when={c().smartLoading() && c().smart() === null && c().query() !== ''}>
        <SkeletonList count={4} label="Loading code graph" class="border-b border-line" />
      </Show>

      <PaneHeader>
        <Show when={c().smart()}>
          {(result) => (
            <>
              <Badge variant="neutral" class="shrink-0">
                {result().nodes.length} nodes · {result().edges.length} edges · used ~
                {result().budget.used_est}/{c().budget()} tokens
              </Badge>
              <Show when={c().trimmedBadge()}>
                <Badge variant="warning" class="shrink-0">
                  trimmed — raise budget/nodes
                </Badge>
              </Show>
              <Show when={result().extra.stale_warn === true}>
                <Badge variant="warning" class="shrink-0">
                  stale
                </Badge>
              </Show>
              <Badge variant="default" class="hidden shrink-0 xl:inline-flex">
                gods excluded — run gods for hubs
              </Badge>
            </>
          )}
        </Show>
        <div class="ml-auto flex shrink-0 items-center gap-0.5">
          <FastTip label="Whole-repo discovery canvas" disabled={c().busy()}>
            <Button
              size="sm"
              variant={c().graphCanvas() ? 'secondary' : 'ghost'}
              class="h-7"
              disabled={c().busy()}
              onClick={c().handleCanvasGraph}
            >
              <span>canvas</span>
            </Button>
          </FastTip>
          <FastTip label="List view" disabled={c().busy()}>
            <Button
              size="sm"
              variant={c().graphCanvas() ? 'ghost' : 'secondary'}
              class="h-7"
              disabled={c().busy()}
              onClick={c().handleCanvasLists}
            >
              <span>lists</span>
            </Button>
          </FastTip>
          <span class="mx-0.5 h-4 w-px bg-line" aria-hidden="true" />
          <Button
            size="sm"
            variant={c().tab() === 'smart' ? 'secondary' : 'ghost'}
            class="h-7"
            disabled={c().busy()}
            onClick={() => c().setTab('smart')}
          >
            <span>explore</span>
          </Button>
          <Button
            size="sm"
            variant={c().tab() === 'routes' ? 'secondary' : 'ghost'}
            class="h-7"
            disabled={c().busy()}
            onClick={() => c().setTab('routes')}
          >
            <span>routes</span>
          </Button>
        </div>
      </PaneHeader>

      <Show when={c().tab() === 'smart'}>
        <Show when={c().graphCanvas() && (c().snapshot() !== null || c().canvasNodes().length > 0)}>
          <Suspense
            fallback={
              <div class="flex min-h-[260px] flex-1 items-center justify-center gap-2 text-meta">
                <Spinner size="md" />
                <span>Loading graph canvas…</span>
              </div>
            }
          >
            <LazyGraphCanvas
              nodes={c().canvasNodes()}
              edges={c().canvasEdges()}
              groups={c().smartGroups()}
              communities={c().snapshot()?.communities ?? []}
              layoutSeeds={c().layoutSeeds()}
              highlightIds={c().overlayHighlight()}
              selectedId={c().anchor()}
              fullBleed
              onSelect={c().selectNode}
            />
          </Suspense>
        </Show>
        <Show when={c().graphCanvas() && c().snapshot() === null && c().snapshotLoading()}>
          <div class="flex min-h-[260px] flex-1 items-center justify-center gap-2 text-meta">
            <Spinner size="md" />
            <span>Loading graph snapshot…</span>
          </div>
        </Show>
        <Show
          when={
            c().graphCanvas() &&
            c().snapshot() === null &&
            !c().snapshotLoading() &&
            c().canvasNodes().length === 0
          }
        >
          <EmptyState
            variant="compact"
            class="px-2 py-2 "
            title="Index the repo (Build) to load the whole-graph canvas."
          />
        </Show>
        <Show
          when={
            !c().graphCanvas() ||
            c().smartGroups().length > 0 ||
            (c().gods() !== null && c().query() === '') ||
            c().flatEdges().length > 0
          }
        >
          <div
            class={
              c().graphCanvas()
                ? 'max-h-[42%] shrink-0 overflow-y-auto border-t border-line bg-base'
                : undefined
            }
          >
            <Show
              when={c().smartGroups().length > 0}
              fallback={
                <div>
                  <Show when={c().gods() !== null && c().query() === ''}>
                    <p class="px-2 py-1 text-meta">
                      Indexed: {c().status()?.files ?? 0} files {c().status()?.symbols ?? 0} symbols
                      — search above or pick below
                    </p>
                    <GodsPanel gods={c().gods()} onSelect={c().selectNode} />
                  </Show>
                  <Show when={!c().graphCanvas() && (c().gods() === null || c().query() !== '')}>
                    <EmptyState
                      variant="compact"
                      class="px-2 py-1"
                      title={smartListEmptyText(c().query(), c().smartLoading(), c().c360Loading())}
                    />
                  </Show>
                </div>
              }
            >
              <SmartGroupsPanel
                groups={c().smartGroups()}
                staleWarn={c().smartStaleWarn()}
                selectedId={c().anchor()}
                onSelect={c().selectNode}
              />
              <Show when={c().flatEdges().length > 0}>
                <div>
                  <SectionLabel as="h4" class="flex h-7 items-center border-b border-line px-2">
                    edges ({c().flatEdges().length})
                  </SectionLabel>
                  <div class="divide-y divide-line border-b border-line">
                    <For each={c().flatEdges().slice(0, 40)}>
                      {(e) => (
                        <p class="flex h-7 items-center truncate px-2 text-code text-muted">
                          {edgeSrc(e)} · {e[2]} -&gt; {edgeDst(e)}
                        </p>
                      )}
                    </For>
                  </div>
                  <Show when={c().flatEdges().length > 40}>
                    <EmptyState
                      variant="compact"
                      class="px-2 py-1"
                      title={`+${c().flatEdges().length - 40} more (raise nodes)`}
                    />
                  </Show>
                </div>
              </Show>
            </Show>
            <Show when={c().flatEdges().length > 0 && c().smartGroups().length === 0}>
              <div>
                <SectionLabel as="h4" class="flex h-7 items-center border-b border-line px-2">
                  edges ({c().flatEdges().length})
                </SectionLabel>
                <div class="divide-y divide-line border-b border-line">
                  <For each={c().flatEdges().slice(0, 40)}>
                    {(e) => (
                      <p class="flex h-7 items-center truncate px-2 text-code text-muted">
                        {edgeSrc(e)} · {e[2]} -&gt; {edgeDst(e)}
                      </p>
                    )}
                  </For>
                </div>
              </div>
            </Show>
          </div>
        </Show>
      </Show>

      <Show when={c().tab() === 'routes'}>
        <RoutesPanel routes={c().routes()} onSelect={c().selectNode} />
        <Show when={c().routes() === null}>
          <EmptyState
            variant="compact"
            class="px-2 py-1 "
            title="No route-map loaded — set an optional framework filter and hit routes."
          />
        </Show>
      </Show>

      <Show when={c().budget() > GRAPH_BUDGET_MAX || c().nodes() > GRAPH_NODES_MAX}>
        <p class="px-2 py-1 text-body text-warning">
          budget clamped to {GRAPH_BUDGET_MAX}, nodes clamped to {GRAPH_NODES_MAX} (CLI maxima).
        </p>
      </Show>
      <Show when={c().cypherLimit() > GRAPH_CYPHER_LIMIT_MAX}>
        <p class="px-2 py-1 text-body text-warning">
          cypher limit clamped to {GRAPH_CYPHER_LIMIT_MAX}.
        </p>
      </Show>
    </section>
  );
}
