import {
  PopoverBody,
  PopoverContent,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import { For, Show, type JSX } from 'solid-js';
import { findFirstTabsNode } from '../../components/lattice';
import { FastTip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { RowButton } from '../../components/ui/row-button';
import { useAppContext } from '../../context/app-context';
import { cn } from '../../lib/utils';
import { useRouteLatticeStore } from '../../stores/route-lattice-store';
import type { Screen } from '../../types/workspace';
import { ROUTE_LATTICE_PRESETS, ROUTE_SCREEN_LIST } from './route-lattice-presets';
import { hotkeyModifierLabel } from '../../lib/hotkey-display';

function findRouteTitle(id: string): string {
  return ROUTE_SCREEN_LIST.find((item) => item.id === id)?.label ?? id;
}

function findFirstScreenInState(screens: readonly string[]): Screen | null {
  for (const id of screens) {
    const match = ROUTE_SCREEN_LIST.find((item) => item.id === id);
    if (match !== undefined) {
      return match.id;
    }
  }
  return null;
}

export function FooterLatticeControls(): JSX.Element {
  const [appState, appActions] = useAppContext();
  const routeLattice = useRouteLatticeStore();

  const hiddenScreens = (): readonly Screen[] => {
    const out: Screen[] = [];
    for (const id of routeLattice.state().hiddenViewIds) {
      const match = ROUTE_SCREEN_LIST.find((item) => item.id === id);
      if (match !== undefined) {
        out.push(match.id);
      }
    }
    return out;
  };

  const activePresetLabel = (): string =>
    ROUTE_LATTICE_PRESETS.find((p) => p.id === routeLattice.presetId())?.label ?? 'Layout';

  const nextZoomMode = (): 'focus' | 'free' =>
    routeLattice.zoomMode() === 'focus' ? 'free' : 'focus';

  return (
    <div
      data-testid="footer-lattice-controls"
      class="flex shrink-0 items-center gap-1 whitespace-nowrap"
    >
      <FastTip
        label={
          routeLattice.enabled()
            ? 'Exit multi-pane Lattice workspace (return to Classic view)'
            : `Enable optional multi-pane Lattice workspace (split, float & ${hotkeyModifierLabel()}+Scroll zoom)`
        }
      >
        <Button
          variant={routeLattice.enabled() ? 'secondary' : 'ghost'}
          size="sm"
          data-testid="footer-lattice-toggle"
          aria-pressed={routeLattice.enabled()}
          aria-label="Toggle Lattice workspace view"
          onClick={() => routeLattice.toggleEnabled(appState.screen)}
          class="h-5 shrink-0 gap-1 px-1.5 py-0 text-dense"
        >
          <span
            class={cn(
              routeLattice.enabled() ? 'i-mdi-view-grid' : 'i-mdi-view-grid-plus-outline',
              'size-3.5',
              routeLattice.enabled() ? 'text-accent-text' : 'text-muted',
            )}
            aria-hidden="true"
          />
          <span>Lattice</span>
          <Show when={routeLattice.enabled() && routeLattice.panelCount() > 1}>
            <Badge variant="info" class="h-4 px-1 tnum">
              {routeLattice.panelCount()}
            </Badge>
          </Show>
        </Button>
      </FastTip>

      <Show when={routeLattice.enabled()}>
        <Show when={routeLattice.isZoomed()}>
          <div
            data-testid="footer-zoom-trail"
            class="flex h-5 items-center gap-1 rounded-control border border-accent/35 bg-accent/10 px-1.5 text-dense"
          >
            <span
              data-testid="footer-zoom-scale"
              class="text-code font-medium text-accent-text tnum"
            >
              {routeLattice.magnificationLabel()}
            </span>
            <For each={routeLattice.breadcrumbs().slice(-2)}>
              {(crumb, idx) => (
                <>
                  <span class="i-mdi-chevron-right size-3 text-muted" aria-hidden="true" />
                  <RowButton
                    onClick={() => {
                      const total = routeLattice.breadcrumbs().length;
                      const offset = Math.max(0, total - 2);
                      routeLattice.zoomToDepth(offset + idx());
                    }}
                    class="inline-block w-auto max-w-20 cursor-pointer truncate text-body text-fg hover:text-accent-text"
                  >
                    {crumb.label}
                  </RowButton>
                </>
              )}
            </For>
            <IconButton
              label="Reset workspace zoom"
              aria-label="Reset zoom"
              shortcut="Esc"
              onClick={() => routeLattice.resetZoom()}
              class="ml-0.5 flex size-4 cursor-pointer items-center justify-center rounded-control text-accent-text hover:bg-accent/20"
            >
              <span class="i-mdi-arrow-collapse size-3" aria-hidden="true" />
            </IconButton>
          </div>
        </Show>

        <FastTip
          label={
            routeLattice.zoomMode() === 'focus'
              ? `${hotkeyModifierLabel()}+Scroll: Snap directly to next pane (click for Free Zoom)`
              : `${hotkeyModifierLabel()}+Scroll: Free smooth zoom (click for Snap Focus)`
          }
        >
          <Button
            variant="ghost"
            size="sm"
            data-testid="footer-zoom-mode"
            aria-label={`Toggle ${hotkeyModifierLabel()}+Scroll zoom mode`}
            onClick={() => routeLattice.setZoomMode(nextZoomMode())}
            class="h-5 shrink-0 gap-1 px-1.5 py-0 text-dense text-muted hover:text-fg"
          >
            <span
              class={cn(
                routeLattice.zoomMode() === 'focus' ? 'i-mdi-target' : 'i-mdi-magnify',
                'size-3.5 text-accent-text',
              )}
              aria-hidden="true"
            />
            <span>{routeLattice.zoomMode() === 'focus' ? 'Snap' : 'Free'}</span>
          </Button>
        </FastTip>

        <PopoverRoot placement="top-end" gutter={6} flip fitViewport overflowPadding={8}>
          <FastTip label="Open or split another route pane" triggerClass="shrink-0">
            <PopoverTrigger
              as={Button}
              variant="ghost"
              size="sm"
              data-testid="footer-split-trigger"
              aria-label="Split or float a route panel"
              class="h-5 shrink-0 gap-1 px-1.5 py-0 text-dense"
            >
              <span class="i-mdi-view-split-vertical size-3.5 text-muted" aria-hidden="true" />
              <span>Split</span>
              <Show when={hiddenScreens().length > 0}>
                <span class="rounded-pill border border-line bg-panel px-1 text-dense tnum text-muted">
                  {hiddenScreens().length}
                </span>
              </Show>
            </PopoverTrigger>
          </FastTip>

          <PopoverContent>
            <PopoverHeader title="Split or Float Routes" description="Focus stays mounted" />
            <PopoverBody>
              <Show when={hiddenScreens().length > 0}>
                <div class="mb-2 flex flex-wrap items-center gap-1 rounded-card border border-line bg-panel/60 p-1.5">
                  <span class="text-meta">Hidden:</span>
                  <For each={hiddenScreens()}>
                    {(hiddenId) => (
                      <RowButton
                        onClick={() => routeLattice.restoreScreen(hiddenId)}
                        class="inline-flex w-auto cursor-pointer rounded-control bg-accent/15 px-1.5 py-0.5 text-body-strong text-accent-text hover:bg-accent/25"
                      >
                        + {findRouteTitle(hiddenId)}
                      </RowButton>
                    )}
                  </For>
                </div>
              </Show>

              <div class="flex max-h-72 flex-col gap-1 overflow-y-auto pr-0.5">
                <For each={ROUTE_SCREEN_LIST}>
                  {(item) => (
                    <div class="flex items-center justify-between gap-2 rounded-card px-2 py-1 hover:bg-panel/80">
                      <RowButton
                        onClick={() => {
                          routeLattice.openOrFocusScreen(item.id);
                          appActions.setScreen(item.id);
                        }}
                        class="min-w-0 flex-1 cursor-pointer gap-2 text-body-strong text-fg hover:text-accent-text"
                      >
                        <span
                          class={cn(item.icon, 'size-3.5 shrink-0 text-muted')}
                          aria-hidden="true"
                        />
                        <span class="truncate">{item.label}</span>
                      </RowButton>
                      <div class="flex shrink-0 items-center gap-0.5">
                        <IconButton
                          label={`Split ${item.label} right`}
                          aria-label={`Split ${item.label} right`}
                          onClick={() => routeLattice.splitScreen(item.id, 'right')}
                          class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-card hover:text-fg"
                        >
                          <span class="i-mdi-dock-right size-3.5" aria-hidden="true" />
                        </IconButton>
                        <IconButton
                          label={`Split ${item.label} down`}
                          aria-label={`Split ${item.label} down`}
                          onClick={() => routeLattice.splitScreen(item.id, 'bottom')}
                          class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-card hover:text-fg"
                        >
                          <span class="i-mdi-dock-bottom size-3.5" aria-hidden="true" />
                        </IconButton>
                        <IconButton
                          label={`Float ${item.label}`}
                          aria-label={`Float ${item.label}`}
                          onClick={() => routeLattice.floatScreen(item.id)}
                          class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-card hover:text-fg"
                        >
                          <span
                            class="i-mdi-picture-in-picture-top-right size-3.5"
                            aria-hidden="true"
                          />
                        </IconButton>
                      </div>
                    </div>
                  )}
                </For>
              </div>
            </PopoverBody>
          </PopoverContent>
        </PopoverRoot>

        <PopoverRoot placement="top-end" gutter={6} flip fitViewport overflowPadding={8}>
          <FastTip label="Workspace layout presets & reset" triggerClass="shrink-0">
            <PopoverTrigger
              as={Button}
              variant={routeLattice.panelCount() > 1 ? 'secondary' : 'ghost'}
              size="sm"
              data-testid="footer-layout-trigger"
              aria-label="Workspace layout presets"
              class="h-5 shrink-0 gap-1 px-1.5 py-0 text-dense"
            >
              <span class="i-mdi-view-grid-outline size-3.5 text-muted" aria-hidden="true" />
              <span>{activePresetLabel()}</span>
            </PopoverTrigger>
          </FastTip>

          <PopoverContent size="sm">
            <PopoverHeader
              title="Workspace Layouts"
              description={
                <span class="text-code tnum">
                  {routeLattice.panelCount()} {routeLattice.panelCount() === 1 ? 'pane' : 'panes'}
                </span>
              }
            />
            <PopoverBody>
              <div class="flex flex-col gap-1">
                <For each={ROUTE_LATTICE_PRESETS}>
                  {(preset) => (
                    <RowButton
                      onClick={() => {
                        routeLattice.applyPreset(preset.id, appState.screen);
                        const next = routeLattice.state();
                        const firstLeaf = findFirstTabsNode(next.root);
                        const targetScreen = findFirstScreenInState(
                          firstLeaf !== null && firstLeaf.activeTab !== null
                            ? [firstLeaf.activeTab]
                            : [appState.screen],
                        );
                        if (targetScreen !== null && preset.id !== 'single') {
                          appActions.setScreen(targetScreen);
                        }
                      }}
                      class={cn(
                        'cursor-pointer flex-col items-start rounded-card border px-2.5 py-1.5 transition-colors',
                        routeLattice.presetId() === preset.id
                          ? 'border-accent bg-accent/12 text-fg'
                          : 'border-transparent hover:bg-panel text-fg',
                      )}
                    >
                      <span class="text-body-strong">{preset.label}</span>
                      <span class="text-meta">{preset.description}</span>
                    </RowButton>
                  )}
                </For>
              </div>

              <div class="flex items-center justify-between gap-1.5 border-t border-line pt-2">
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => routeLattice.toggleHideSingleHeader()}
                  class="h-7 flex-1 gap-1 px-2 text-body"
                >
                  <span class="i-mdi-tab size-3.5" aria-hidden="true" />
                  <span>
                    {routeLattice.hideSingleHeader() ? 'Show Single Tabs' : 'Clean Single View'}
                  </span>
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => routeLattice.resetLayout(appState.screen)}
                  class="h-7 gap-1 px-2 text-body"
                >
                  <span class="i-mdi-restore size-3.5" aria-hidden="true" />
                  <span>Reset</span>
                </Button>
              </div>
            </PopoverBody>
          </PopoverContent>
        </PopoverRoot>
      </Show>
    </div>
  );
}
