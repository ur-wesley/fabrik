import { For, Show, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { Button } from '../ui/button';
import { cameraMagnification, isRootCamera } from './lattice-camera';
import { useLattice } from './lattice-context';
import { Kbd } from '../ui/kbd';
import { hotkeyModifierLabel } from '../../lib/hotkey-display';

export function LatticeZoomBreadcrumbs(): JSX.Element {
  const lattice = useLattice();
  const crumbs = lattice.zoomBreadcrumbs;
  const zoomed = (): boolean => crumbs().length > 0 || !isRootCamera(lattice.camera());
  const magnification = (): string => `${cameraMagnification(lattice.camera()).toFixed(1)}×`;

  return (
    <Show when={zoomed()}>
      <nav
        aria-label="Zoom breadcrumbs"
        data-testid="lattice-zoom-breadcrumbs"
        class="surface-toolbar lattice-enter flex h-8 shrink-0 items-center justify-between gap-2 border-b border-line px-2.5 text-meta"
      >
        <div class="flex min-w-0 items-center gap-1 overflow-x-auto no-scrollbar">
          <Button
            variant="ghost"
            size="sm"
            type="button"
            onClick={() => lattice.actions.resetZoom()}
            class="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-control px-1.5 py-0.5 text-muted transition-fast hover:bg-panel hover:text-fg active:scale-95 motion-reduce:transition-none"
          >
            <span class="i-mdi-view-grid-outline size-3.5" aria-hidden="true" />
            <span>Workspace</span>
          </Button>
          <For each={crumbs()}>
            {(crumb, index) => (
              <>
                <span class="i-mdi-chevron-right size-3.5 shrink-0 text-muted" aria-hidden="true" />
                <Button
                  variant="ghost"
                  size="sm"
                  type="button"
                  onClick={() => lattice.actions.zoomToDepth(index())}
                  class={cn(
                    'truncate rounded-control px-1.5 py-0.5 font-medium transition-fast active:scale-95 motion-reduce:transition-none',
                    index() === crumbs().length - 1
                      ? 'bg-accent/15 text-accent-text'
                      : 'cursor-pointer text-muted hover:bg-panel hover:text-fg',
                  )}
                >
                  {crumb.label}
                </Button>
              </>
            )}
          </For>
        </div>
        <div class="flex shrink-0 items-center gap-2">
          <span class="hidden text-meta  md:inline">
            {hotkeyModifierLabel()}+Scroll to zoom · Space+Drag to pan
          </span>
          <span
            data-testid="lattice-zoom-scale"
            class="rounded-pill border border-line bg-panel px-2 py-0.5 text-code text-fg tnum transition-base motion-reduce:transition-none"
          >
            {magnification()}
          </span>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => lattice.actions.resetZoom()}
            class="h-6 shrink-0 gap-1 px-2 text-body transition-transform duration-150 active:scale-95 motion-reduce:transition-none"
          >
            <span class="i-mdi-arrow-collapse size-3.5" aria-hidden="true" />
            <span>Reset</span>
            <Kbd combo="Esc" class="ml-0.5" />
          </Button>
        </div>
      </nav>
    </Show>
  );
}
