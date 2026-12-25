import { For, Show, splitProps, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { isChatAvailable } from '../../lib/embed';
import { createConfirmGatePreset } from '../../lib/decision-machine';
import {
  PopoverBody,
  PopoverContent,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import type { CanvasBranch, CanvasThought } from '../../types/canvas';
import { CanvasOptionsPopover } from './canvas-options-popover';
import type { DoneCandidate } from './done-candidates';
import { DoneCleanupPopover } from './done-cleanup-popover';
import type { GraphPrefs } from './graph-background';
import type { CanvasInteractionMode } from './graph-selection';
import { ArchivedNodesPopover, BranchesPopover, NodeTypesPopover } from './graph-toolbar-popovers';
import { Spinner } from '../../components/ui/spinner';
import { RowButton } from '../../components/ui/row-button';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface GraphToolbarProps {
  readonly prefs: GraphPrefs;
  readonly onPrefsChange: (next: GraphPrefs) => void;
  readonly onResetView: () => void;
  readonly zoom: number;
  readonly onZoomIn: () => void;
  readonly onZoomOut: () => void;
  readonly onResetZoom: () => void;
  readonly onFit: () => void;
  readonly isolate: boolean;
  readonly onToggleIsolate: () => void;
  readonly interactionMode?: CanvasInteractionMode;
  readonly onInteractionModeChange?: (mode: CanvasInteractionMode) => void;
  readonly layouting: boolean;
  readonly onAutoLayout: () => void;
  readonly onNewRoot: () => void;
  readonly onOpenBoardChat?: () => void;
  readonly filters: ReadonlySet<string>;
  readonly onToggleFilter: (kind: string) => void;
  readonly onClearFilters: () => void;
  readonly connectMode: boolean;
  readonly onToggleConnect: () => void;
  readonly branches: readonly CanvasBranch[];
  readonly activeBranchId: string | null;
  readonly onSelectBranch: (id: string | null) => void;
  readonly onCreateBranch: (name: string) => void;
  readonly onDeleteBranch: (id: string) => void;
  readonly onMergeBranch: (id: string) => void;
  readonly onClearCanvas: () => void;
  readonly archivedThoughts?: readonly CanvasThought[];
  readonly onRestoreThought?: (id: string, includeSubtree: boolean) => void;
  readonly onDeleteArchivedThought?: (id: string) => void;
  readonly doneCandidates?: readonly DoneCandidate[];
  readonly onArchiveDoneBatch?: (ids: readonly string[]) => void;
  readonly onDismissDone?: (ids: readonly string[]) => void;
  readonly onFocusThought?: (id: string) => void;
  readonly featureRoots?: readonly CanvasThought[];
  readonly onOpenGantt?: (thoughtId: string) => void;
  readonly swarmLens?: boolean;
  readonly onToggleSwarmLens?: () => void;
  readonly swarmActiveCount?: number;
  readonly onOpenSwarmPanel?: () => void;
}

const pillGroupClass =
  'surface-toolbar pointer-events-auto flex items-center gap-1 rounded-card border border-line px-1.5 py-1';

const triggerClass =
  'inline-flex h-7 items-center gap-1 rounded-control px-2 text-meta font-medium hover:text-fg';

const graphPopoverClass = 'max-w-[min(20rem,92vw)]';

/**
 * Grouped desktop toolbar overlay for the graph canvas.
 * Four floating pills: Create & Arrange, Filter & Branch, Connect & Clear, View & Background.
 */
export function GraphToolbar(props: GraphToolbarProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'prefs',
    'onPrefsChange',
    'onResetView',
    'zoom',
    'onZoomIn',
    'onZoomOut',
    'onResetZoom',
    'onFit',
    'isolate',
    'onToggleIsolate',
    'interactionMode',
    'onInteractionModeChange',
    'layouting',
    'onAutoLayout',
    'onNewRoot',
    'onOpenBoardChat',
    'filters',
    'onToggleFilter',
    'onClearFilters',
    'connectMode',
    'onToggleConnect',
    'branches',
    'activeBranchId',
    'onSelectBranch',
    'onDeleteBranch',
    'onCreateBranch',
    'onMergeBranch',
    'onClearCanvas',
    'archivedThoughts',
    'onRestoreThought',
    'onDeleteArchivedThought',
    'doneCandidates',
    'onArchiveDoneBatch',
    'onDismissDone',
    'onFocusThought',
    'featureRoots',
    'onOpenGantt',
    'swarmLens',
    'onToggleSwarmLens',
    'swarmActiveCount',
    'onOpenSwarmPanel',
  ]);

  const clearGate = createConfirmGatePreset<'clear'>({
    id: 'graph-toolbar-clear',
    timeoutMs: 3000,
    onConfirm: () => {
      local.onClearCanvas();
    },
  });
  const confirmClear = (): boolean => clearGate.isArmed('clear');
  const archivedList = (): readonly CanvasThought[] => local.archivedThoughts ?? [];
  const zoomLabel = (): string => `${String(Math.round(local.zoom * 100))}%`;
  const toggleMinimap = (): void => {
    if (local.prefs.showMinimap) {
      local.onPrefsChange({ ...local.prefs, showMinimap: false });
      return;
    }
    local.onPrefsChange({ ...local.prefs, showMinimap: true, minimapMinimized: false });
  };

  return (
    <div
      role="toolbar"
      aria-label="Graph controls"
      class="pointer-events-none absolute inset-x-0 top-0 z-10 flex flex-wrap items-center justify-between gap-2 p-3"
    >
      <div class={pillGroupClass} aria-label="Create and arrange">
        <FastTip label="New idea or root node">
          <Button
            variant="primary"
            size="sm"
            onClick={local.onNewRoot}
            aria-label="New idea or root node"
            disabled={!perms.can(Capability.CapEdit)}
            title={perms.deniedTitle(Capability.CapEdit)}
          >
            <span class="i-mdi-plus size-4" aria-hidden="true" />
            Idea
          </Button>
        </FastTip>
        <Show when={local.onOpenBoardChat !== undefined && isChatAvailable()}>
          <FastTip label="Open chat on Canvas">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => local.onOpenBoardChat?.()}
              aria-label="Open board chat"
            >
              <span class="i-mdi-forum-outline size-4 text-accent" aria-hidden="true" />
              Chat
            </Button>
          </FastTip>
        </Show>
        <Show when={local.onOpenGantt !== undefined && (local.featureRoots ?? []).length > 0}>
          <Show
            when={(local.featureRoots ?? []).length > 1}
            fallback={
              <FastTip label="Open feature build Gantt timeline">
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    const first = local.featureRoots?.[0];
                    if (first !== undefined) {
                      local.onOpenGantt?.(first.id);
                    }
                  }}
                  aria-label="Open feature build Gantt"
                >
                  <span class="i-mdi-chart-gantt size-4 text-accent" aria-hidden="true" />
                  Gantt
                </Button>
              </FastTip>
            }
          >
            <FastTip
              label="Pick a feature root to open its build Gantt"
              triggerClass="inline-flex h-7 items-center"
            >
              <PopoverRoot>
                <PopoverTrigger class={triggerClass} aria-label="Open feature build Gantt">
                  <span class="i-mdi-chart-gantt size-4 text-accent" aria-hidden="true" />
                  Gantt
                </PopoverTrigger>
                <PopoverContent class={graphPopoverClass}>
                  <PopoverHeader
                    title="Feature Build Gantt"
                    description="Select a root or feature node to inspect its build integration timeline."
                  />
                  <PopoverBody class="max-h-64 gap-1">
                    <For each={local.featureRoots ?? []}>
                      {(root) => (
                        <RowButton
                          onClick={() => local.onOpenGantt?.(root.id)}
                          class="cursor-pointer gap-2 border border-card-line bg-card px-2 py-1.5 text-body transition-colors hover:border-accent"
                        >
                          <span class="min-w-0 flex-1 truncate font-medium text-fg">
                            {root.title !== '' ? root.title : root.id}
                          </span>
                          <span class="shrink-0 rounded-pill border border-line bg-panel px-1.5 py-px text-dense capitalize text-muted">
                            {root.kind}
                          </span>
                        </RowButton>
                      )}
                    </For>
                  </PopoverBody>
                </PopoverContent>
              </PopoverRoot>
            </FastTip>
          </Show>
        </Show>
        <Show when={local.onInteractionModeChange !== undefined}>
          <span class="mx-0.5 h-4 w-px bg-line" aria-hidden="true" />
          <FastTip label="Pan canvas (H)">
            <Button
              variant={(local.interactionMode ?? 'pan') === 'pan' ? 'secondary' : 'ghost'}
              size="icon"
              onClick={() => local.onInteractionModeChange?.('pan')}
              aria-pressed={(local.interactionMode ?? 'pan') === 'pan'}
              aria-label="Pan tool"
              class="size-7"
            >
              <span class="i-mdi-hand-back-left-outline size-4" aria-hidden="true" />
            </Button>
          </FastTip>
          <FastTip label="Box-select nodes (V · or Shift+Drag)">
            <Button
              variant={local.interactionMode === 'select' ? 'secondary' : 'ghost'}
              size="icon"
              onClick={() => local.onInteractionModeChange?.('select')}
              aria-pressed={local.interactionMode === 'select'}
              aria-label="Select tool"
              class="size-7"
            >
              <span class="i-mdi-selection-drag size-4" aria-hidden="true" />
            </Button>
          </FastTip>
        </Show>
        <FastTip label="Auto layout" disabled={local.layouting}>
          <Button
            variant="ghost"
            size="sm"
            onClick={local.onAutoLayout}
            disabled={local.layouting}
            aria-label="Auto layout"
          >
            <Show
              when={local.layouting}
              fallback={<span class="size-4 i-mdi-auto-fix" aria-hidden="true" />}
            >
              <Spinner size="md" />
            </Show>
            Layout
          </Button>
        </FastTip>
        <FastTip label="Path isolation focus">
          <Button
            variant={local.isolate ? 'secondary' : 'ghost'}
            size="sm"
            onClick={local.onToggleIsolate}
            aria-pressed={local.isolate}
            aria-label="Path isolation focus"
          >
            <span class="i-mdi-crosshairs-gps size-4" aria-hidden="true" />
            Isolate
          </Button>
        </FastTip>
        <FastTip label="Connect: pick node A then node B">
          <Button
            variant={local.connectMode ? 'secondary' : 'ghost'}
            size="sm"
            onClick={local.onToggleConnect}
            aria-pressed={local.connectMode}
            aria-label="Connect nodes"
          >
            <span class="i-mdi-link-variant size-4" aria-hidden="true" />
            Connect
          </Button>
        </FastTip>
        <Show when={local.onToggleSwarmLens !== undefined}>
          <span class="mx-0.5 h-4 w-px bg-line" aria-hidden="true" />
          <FastTip label="Swarm lens: spotlight active squads and workers">
            <Button
              variant={local.swarmLens === true ? 'secondary' : 'ghost'}
              size="sm"
              onClick={() => local.onToggleSwarmLens?.()}
              aria-pressed={local.swarmLens === true}
              aria-label="Toggle Swarm lens"
            >
              <span class="i-mdi-account-group-outline size-4 text-purple" aria-hidden="true" />
              Swarm
              <Show when={(local.swarmActiveCount ?? 0) > 0}>
                <span
                  class="tnum rounded-pill bg-purple-bg px-1.5 py-px text-dense font-medium text-purple"
                  aria-label={`${String(local.swarmActiveCount ?? 0)} active swarm workers`}
                >
                  {local.swarmActiveCount}
                </span>
              </Show>
            </Button>
          </FastTip>
          <Show when={local.onOpenSwarmPanel !== undefined}>
            <FastTip label="Open Swarm board panel">
              <Button
                variant="ghost"
                size="icon"
                onClick={() => local.onOpenSwarmPanel?.()}
                aria-label="Open Swarm panel"
                class="size-7"
              >
                <span class="i-mdi-account-supervisor-outline size-4" aria-hidden="true" />
              </Button>
            </FastTip>
          </Show>
        </Show>
        <FastTip label={confirmClear() ? 'Confirm clear canvas' : 'Clear canvas'}>
          <Button
            variant={confirmClear() ? 'danger' : 'ghost'}
            size="sm"
            onClick={() => clearGate.trigger('clear')}
            aria-label={confirmClear() ? 'Confirm clear canvas' : 'Clear canvas'}
          >
            <span class="i-mdi-trash-can-outline size-4" aria-hidden="true" />
            {confirmClear() ? 'Confirm clear?' : 'Clear'}
          </Button>
        </FastTip>
      </div>

      <div class={pillGroupClass} aria-label="Filter and branches">
        <NodeTypesPopover
          filters={local.filters}
          triggerClass={triggerClass}
          popoverClass={graphPopoverClass}
          onToggleFilter={local.onToggleFilter}
          onClearFilters={local.onClearFilters}
        />
        <BranchesPopover
          branches={local.branches}
          activeBranchId={local.activeBranchId}
          triggerClass={triggerClass}
          popoverClass={graphPopoverClass}
          onSelectBranch={local.onSelectBranch}
          onCreateBranch={local.onCreateBranch}
          onDeleteBranch={local.onDeleteBranch}
          onMergeBranch={local.onMergeBranch}
        />
        <DoneCleanupPopover
          candidates={local.doneCandidates ?? []}
          triggerClass={triggerClass}
          popoverClass={graphPopoverClass}
          onArchiveBatch={(ids) => local.onArchiveDoneBatch?.(ids)}
          onDismiss={(ids) => local.onDismissDone?.(ids)}
          onFocusThought={local.onFocusThought}
        />
        <Show when={archivedList().length > 0 && local.onRestoreThought !== undefined}>
          <ArchivedNodesPopover
            archivedThoughts={archivedList()}
            triggerClass={triggerClass}
            popoverClass={graphPopoverClass}
            onRestoreThought={(id, sub) => local.onRestoreThought?.(id, sub)}
            onDeleteArchivedThought={local.onDeleteArchivedThought}
          />
        </Show>
      </div>

      <div class="flex items-center gap-2">
        <div class={pillGroupClass} aria-label="View and background">
          <div class="flex items-center gap-0.5" aria-label="Zoom controls">
            <FastTip label="Zoom out">
              <Button
                variant="ghost"
                size="icon"
                onClick={local.onZoomOut}
                aria-label="Zoom out"
                class="size-7"
              >
                <span class="i-mdi-minus size-4" aria-hidden="true" />
              </Button>
            </FastTip>
            <FastTip label="Reset zoom">
              <Button
                variant="ghost"
                size="sm"
                onClick={local.onResetZoom}
                aria-label="Reset zoom"
                class="h-7 min-w-12 px-1 text-center text-code tabular-nums"
              >
                {zoomLabel()}
              </Button>
            </FastTip>
            <FastTip label="Zoom in">
              <Button
                variant="ghost"
                size="icon"
                onClick={local.onZoomIn}
                aria-label="Zoom in"
                class="size-7"
              >
                <span class="i-mdi-plus size-4" aria-hidden="true" />
              </Button>
            </FastTip>
            <FastTip label="Zoom to fit">
              <Button
                variant="ghost"
                size="icon"
                onClick={local.onFit}
                aria-label="Zoom to fit"
                class="size-7"
              >
                <span class="i-mdi-fit-to-screen-outline size-4" aria-hidden="true" />
              </Button>
            </FastTip>
          </div>
          <span class="mx-1 h-4 w-px bg-line" aria-hidden="true" />
          <FastTip label="Toggle minimap">
            <Button
              variant={local.prefs.showMinimap ? 'secondary' : 'ghost'}
              size="icon"
              onClick={toggleMinimap}
              aria-pressed={local.prefs.showMinimap}
              aria-label="Toggle minimap"
              class="size-7"
            >
              <span class="i-mdi-map-outline size-4" aria-hidden="true" />
            </Button>
          </FastTip>
          <CanvasOptionsPopover
            prefs={local.prefs}
            triggerClass={triggerClass}
            popoverClass={graphPopoverClass}
            onPrefsChange={local.onPrefsChange}
            onToggleMinimap={toggleMinimap}
            onResetView={local.onResetView}
          />
        </div>
      </div>
    </div>
  );
}
