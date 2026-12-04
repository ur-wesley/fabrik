import { type JSX, Show } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { LookupInspectorSidebar } from './lookup-inspector-sidebar';
import { LookupResultsBody } from './lookup-results-body';
import { GraphOpsToolbar, LookupStatusBar } from './lookup-status';
import { useLookupController } from './use-lookup-controller';
import { HotkeyKbd } from '../../components/hotkey-kbd';
import { PaneHeader } from '../../components/ui/pane-header';
import { EmptyState } from '../../components/ui/empty-state';

/**
 * Code-graph search, WebGL explorer canvas, graph-op toolbars, and symbol inspector view.
 */
export function LookupView(): JSX.Element {
  const ctrl = useLookupController();

  return (
    <div class="flex w-full flex-1 flex-col min-h-0 bg-base">
      <Show
        when={ctrl.repo() !== ''}
        fallback={
          <EmptyState
            icon="i-mdi-source-repo"
            title="No repository selected"
            class="m-3 py-8"
            hint={
              <>
                Pick a Fabrik repo (
                <HotkeyKbd hotkey="workspace.projectPicker" variant="inline" />) to explore its code
                graph.
              </>
            }
            action={
              <Button size="sm" variant="secondary" onClick={() => ctrl.actions.setPicker(true)}>
                <span class="i-mdi-folder-open size-4" aria-hidden="true" />
                <span>
                  Pick a repo (<HotkeyKbd hotkey="workspace.projectPicker" variant="inline" />)
                </span>
              </Button>
            }
          />
        }
      >
        <LookupStatusBar
          status={ctrl.status()}
          busy={ctrl.busy()}
          buildBusy={ctrl.buildBusy()}
          budget={ctrl.budget()}
          nodes={ctrl.nodes()}
          snip={ctrl.snip()}
          onBudget={ctrl.handleBudget}
          onNodes={ctrl.handleNodes}
          onSnip={ctrl.setSnip}
          onBuild={(fresh) => ctrl.handleBuild(fresh)}
          onCheck={ctrl.handleCheck}
          onRepair={ctrl.handleRepair}
          building={ctrl.building()}
        />

        <PaneHeader divider="subtle">
          <div class="relative min-w-0 flex-1">
            <span
              class="i-mdi-magnify pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-muted"
              aria-hidden="true"
            />
            <Input
              data-search-input
              value={ctrl.state.searchQuery}
              onInput={(event) => ctrl.actions.setSearchQuery(event.currentTarget.value)}
              placeholder="Search symbols…"
              aria-label="Search symbols"
              class="h-7 w-full pr-7 pl-7 text-body"
            />
            <Show when={ctrl.state.searchQuery !== ''}>
              <FastTip
                label="Clear search"
                triggerClass="absolute top-1/2 right-1 -translate-y-1/2"
              >
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Clear search"
                  onClick={() => ctrl.actions.setSearchQuery('')}
                  class="size-5 hover:text-fg"
                >
                  <span class="i-mdi-close size-3.5" aria-hidden="true" />
                </Button>
              </FastTip>
            </Show>
          </div>
        </PaneHeader>

        <GraphOpsToolbar
          busy={ctrl.busy()}
          hasAnchor={ctrl.anchor() !== null}
          depth={ctrl.impactDepth()}
          onDepth={ctrl.handleDepth}
          traceTo={ctrl.traceTo()}
          onTraceTo={ctrl.setTraceTo}
          traceVia={ctrl.traceVia()}
          onTraceVia={ctrl.setTraceVia}
          detectRef={ctrl.detectRef()}
          onDetectRef={ctrl.setDetectRef}
          godsTop={ctrl.godsTop()}
          onGodsTop={ctrl.handleGodsTop}
          routeFramework={ctrl.routeFramework()}
          onRouteFramework={ctrl.setRouteFramework}
          renameIncludeGods={ctrl.renameIncludeGods()}
          onRenameIncludeGods={ctrl.setRenameIncludeGods}
          cypherQuery={ctrl.cypherQuery()}
          onCypherQuery={ctrl.setCypherQuery}
          cypherLimit={ctrl.cypherLimit()}
          onCypherLimit={ctrl.handleCypherLimit}
          onContext={ctrl.handleContext}
          onImpact={ctrl.fetchImpact}
          onTrace={ctrl.fetchTrace}
          onDetect={ctrl.fetchDetect}
          onGods={ctrl.fetchGods}
          onRoutes={ctrl.fetchRoutes}
          onRename={ctrl.fetchRename}
          onCypher={ctrl.fetchCypher}
          onClear={ctrl.clearInspect}
        />

        <div
          class={
            ctrl.graphCanvas()
              ? 'grid min-h-0 flex-1 grid-cols-1 grid-rows-[minmax(0,1fr)_auto] overflow-hidden lg:grid-cols-[minmax(0,1fr)_300px] lg:grid-rows-[minmax(0,1fr)]'
              : 'grid min-h-0 flex-1 grid-cols-1 overflow-y-auto lg:grid-cols-[minmax(0,1fr)_300px] lg:overflow-hidden'
          }
        >
          <LookupResultsBody ctrl={ctrl} />
          <LookupInspectorSidebar ctrl={ctrl} />
        </div>
      </Show>
    </div>
  );
}
