import {
  createEffect,
  createMemo,
  For,
  onCleanup,
  Show,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { Portal } from 'solid-js/web';
import { ScopedErrorBoundary } from '../scoped-error-boundary';
import { useLattice, useLatticeRuntime } from './lattice-context';
import { findTabsNodeForView } from './lattice-tree-ops';
import type { LatticeViewRenderContext } from './lattice-types';

interface KeepAliveViewItemProps {
  readonly viewId: string;
}

function KeepAliveViewContent(props: { readonly viewId: string }): JSX.Element {
  const [local] = splitProps(props, ['viewId']);
  const lattice = useLattice();
  const runtime = useLatticeRuntime();

  const locationInfo = createMemo(() => findTabsNodeForView(lattice.state(), local.viewId));
  const isActive = createMemo(() => {
    const info = locationInfo();
    return info !== null && info.tabs.activeTab === local.viewId;
  });
  const isFloating = createMemo(() => {
    const info = locationInfo();
    return info !== null && info.floatId !== null;
  });
  const isZoomed = createMemo(() => {
    const zoomed = lattice.activeZoomNodeId();
    const info = locationInfo();
    return zoomed !== null && info !== null && zoomed === info.tabs.id;
  });

  return untrack(() => {
    const def = runtime.getView(local.viewId);
    if (def === undefined) {
      return (
        <div class="flex flex-1 items-center justify-center p-4 text-meta">
          Unknown view: <span class="ml-1 font-mono">{local.viewId}</span>
        </div>
      );
    }
    const renderCtx: LatticeViewRenderContext = {
      viewId: local.viewId,
      get nodeId() {
        return locationInfo()?.tabs.id ?? null;
      },
      get isActive() {
        return isActive();
      },
      get isFloating() {
        return isFloating();
      },
      get isZoomed() {
        return isZoomed();
      },
      focusPanel: () => {
        const current = locationInfo();
        if (current !== null) {
          lattice.actions.focusNode(current.tabs.id);
        }
      },
      zoomPanel: () => {
        const current = locationInfo();
        if (current !== null && current.floatId === null) {
          lattice.actions.zoomInto(current.tabs.id);
        }
      },
    };
    return def.render(renderCtx);
  });
}

function KeepAliveViewItem(props: KeepAliveViewItemProps): JSX.Element {
  const [local] = splitProps(props, ['viewId']);
  const lattice = useLattice();
  const runtime = useLatticeRuntime();

  const container = document.createElement('div');
  container.className = 'flex h-full w-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden';

  createEffect(() => {
    container.dataset.latticeViewRoot = local.viewId;
  });

  const viewDef = createMemo(() => runtime.getView(local.viewId));
  const locationInfo = createMemo(() => findTabsNodeForView(lattice.state(), local.viewId));

  const targetHost = createMemo(() => {
    const info = locationInfo();
    const staging = runtime.stagingHost();
    if (info === null || info.tabs.activeTab !== local.viewId) {
      return staging;
    }
    return runtime.slotHosts().get(info.tabs.id) ?? staging;
  });

  createEffect(() => {
    const host = targetHost();
    if (host !== undefined && container.parentElement !== host) {
      host.appendChild(container);
    }
  });

  onCleanup(() => {
    container.remove();
  });

  return (
    <Portal
      mount={container}
      ref={(portalEl: HTMLDivElement) => {
        portalEl.className = 'flex h-full w-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden';
      }}
    >
      <ScopedErrorBoundary
        scope={`lattice:${local.viewId}`}
        title={`${viewDef()?.title ?? local.viewId} failed to render`}
        variant="panel"
      >
        <KeepAliveViewContent viewId={local.viewId} />
      </ScopedErrorBoundary>
    </Portal>
  );
}

/**
 * Mounts each active or hidden keep-alive view once inside a stable container
 * element and moves that container across panel slots and the hidden staging
 * pool without unmounting SolidJS reactive state.
 */
export function LatticeKeepAlivePool(): JSX.Element {
  const runtime = useLatticeRuntime();

  return (
    <>
      <div
        ref={(el) => runtime.setStagingHost(el)}
        data-testid="lattice-keep-alive-staging"
        class="hidden"
        aria-hidden="true"
        inert={true}
      />
      <Show when={runtime.stagingHost() !== undefined}>
        <For each={runtime.mountedViewIds()}>
          {(viewId) => <KeepAliveViewItem viewId={viewId} />}
        </For>
      </Show>
    </>
  );
}
