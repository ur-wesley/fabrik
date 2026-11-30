import {
  createContext,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  splitProps,
  untrack,
  useContext,
  type Accessor,
  type JSX,
  type ParentProps,
} from 'solid-js';
import { loadZodPersistedOrLegacy, saveZodPersisted } from '../../lib/decision-machine';
import { registerEscapeHandler } from '../layout';
import { createAutoLayout } from './lattice-builders';
import { findEnclosingZoomPath, isRootCamera, ROOT_CAMERA_FRAME } from './lattice-camera';
import {
  createLatticeCameraController,
  type LatticeWheelZoomInput,
} from './lattice-camera-controller';
import { latticePersistenceConfig } from './lattice-schema';
import {
  activateTab,
  buildZoomBreadcrumbs,
  closeView,
  collectMountedViewIds,
  dockFloatingWindow,
  findNodeLocation,
  floatNode,
  floatView,
  focusFloatingWindow,
  focusNode,
  hideView,
  insertViewIntoTabs,
  moveFloatingWindow,
  moveNodeToTarget,
  moveViewToTarget,
  normalizeWorkspace,
  reorderTab,
  resizeSplitPair,
  restoreView,
  splitPanelWithView,
  toggleMinimizeFloat,
  togglePinTab,
} from './lattice-tree-ops';
import type {
  LatticeCameraFrame,
  LatticeDockEdge,
  LatticeDragData,
  LatticeDropTarget,
  LatticeRect,
  LatticeViewDefinition,
  LatticeWorkspaceState,
  LatticeZoomBreadcrumb,
  LatticeZoomMode,
} from './lattice-types';

export interface LatticeActiveDrag {
  readonly drag: LatticeDragData;
  readonly target: LatticeDropTarget | null;
}

export interface LatticeContextValue {
  readonly state: Accessor<LatticeWorkspaceState>;
  readonly camera: Accessor<LatticeCameraFrame>;
  readonly zoomMode: Accessor<LatticeZoomMode>;
  readonly setZoomMode: (mode: LatticeZoomMode) => void;
  readonly zoomBreadcrumbs: Accessor<readonly LatticeZoomBreadcrumb[]>;
  readonly activeZoomNodeId: Accessor<string | null>;
  readonly actions: {
    readonly activateTab: (tabsId: string, viewId: string) => void;
    readonly focusNode: (nodeId: string | null) => void;
    readonly reorderTab: (tabsId: string, viewId: string, toIndex: number) => void;
    readonly togglePinTab: (tabsId: string, viewId: string) => void;
    readonly closeView: (viewId: string) => void;
    readonly hideView: (viewId: string) => void;
    readonly restoreView: (viewId: string, targetTabsId?: string) => void;
    readonly insertView: (viewId: string, targetTabsId?: string) => void;
    readonly splitPanelWithView: (
      targetNodeId: string,
      viewId: string,
      edge: LatticeDockEdge,
    ) => void;
    readonly resizeSplit: (splitId: string, sizes: readonly number[]) => void;
    readonly applyDrop: (drag: LatticeDragData, target: LatticeDropTarget) => void;
    readonly floatView: (viewId: string, rect?: LatticeRect) => void;
    readonly floatNode: (nodeId: string, rect?: LatticeRect) => void;
    readonly dockFloating: (floatId: string, target: LatticeDropTarget) => void;
    readonly moveFloating: (floatId: string, rect: LatticeRect) => void;
    readonly focusFloating: (floatId: string) => void;
    readonly toggleMinimizeFloat: (floatId: string) => void;
    readonly zoomInto: (nodeId: string) => void;
    readonly zoomOut: () => void;
    readonly zoomToDepth: (depthIndex: number) => void;
    readonly resetZoom: () => void;
    readonly zoomIntoTargetAt: (input: LatticeWheelZoomInput) => void;
    readonly panCamera: (deltaNormX: number, deltaNormY: number) => void;
  };
}

export interface LatticeRuntimeContextValue {
  readonly getView: (viewId: string) => LatticeViewDefinition | undefined;
  readonly mountedViewIds: Accessor<readonly string[]>;
  readonly hideSingleRootHeader: Accessor<boolean>;
  readonly slotHosts: Accessor<ReadonlyMap<string, HTMLElement>>;
  readonly registerSlotHost: (tabsId: string, el: HTMLElement | undefined, token?: symbol) => void;
  readonly unregisterSlotHost: (
    tabsId: string,
    expectedEl: HTMLElement | undefined,
    token?: symbol,
  ) => void;
  readonly stagingHost: Accessor<HTMLElement | undefined>;
  readonly setStagingHost: (el: HTMLElement | undefined) => void;
  readonly workspaceEl: Accessor<HTMLElement | undefined>;
  readonly setWorkspaceEl: (el: HTMLElement | undefined) => void;
  readonly activeDrag: Accessor<LatticeActiveDrag | null>;
  readonly setActiveDrag: (next: LatticeActiveDrag | null) => void;
}

const LatticeContext = createContext<LatticeContextValue>();
const LatticeRuntimeContext = createContext<LatticeRuntimeContextValue>();

export interface LatticeProviderProps extends ParentProps {
  /** View definitions rendered inside panel tabs and floating windows. */
  readonly views: readonly LatticeViewDefinition[];
  /** Initial uncontrolled workspace tree. Optional when using `controlledState` or auto-layout. */
  readonly initialState?: LatticeWorkspaceState;
  /** Controlled workspace tree managed by a parent state store. */
  readonly controlledState?: LatticeWorkspaceState;
  /** Wheel-zoom behavior: `'focus'` (direct snap-to-level, default) or `'free'`. */
  readonly zoomMode?: LatticeZoomMode;
  readonly onZoomModeChange?: (mode: LatticeZoomMode) => void;
  /** Hide the tab strip when only a single docked tabs panel and no floating windows exist. */
  readonly hideSingleRootHeader?: boolean;
  /** Optional callback invoked once with the imperative workspace handle. */
  readonly onContextReady?: (ctx: LatticeContextValue) => void;
  readonly storageKey?: string;
  readonly persist?: boolean;
  readonly onStateChange?: (state: LatticeWorkspaceState) => void;
}

function defaultFloatRect(workspaceEl: HTMLElement | undefined): LatticeRect {
  const box = workspaceEl?.getBoundingClientRect();
  const width = Math.min(480, Math.max(260, Math.round((box?.width ?? 900) * 0.42)));
  const height = Math.min(360, Math.max(200, Math.round((box?.height ?? 640) * 0.52)));
  const x = Math.max(24, Math.round(((box?.width ?? 900) - width) / 2));
  const y = Math.max(24, Math.round(((box?.height ?? 640) - height) / 2));
  return { x, y, width, height };
}

export function LatticeProvider(props: LatticeProviderProps): JSX.Element {
  const [local] = splitProps(props, [
    'views',
    'initialState',
    'controlledState',
    'zoomMode',
    'onZoomModeChange',
    'hideSingleRootHeader',
    'onContextReady',
    'storageKey',
    'persist',
    'onStateChange',
    'children',
  ]);

  const loadInitial = (): LatticeWorkspaceState => {
    if (local.controlledState !== undefined) {
      return normalizeWorkspace(local.controlledState);
    }
    const baseState = (): LatticeWorkspaceState =>
      local.initialState ?? createAutoLayout(local.views);
    if (local.persist !== false && local.storageKey !== undefined && local.storageKey !== '') {
      return normalizeWorkspace(
        loadZodPersistedOrLegacy<LatticeWorkspaceState>({
          config: latticePersistenceConfig(local.storageKey),
          fallback: () => normalizeWorkspace(baseState()),
          parseLegacy: () => null,
        }),
      );
    }
    return normalizeWorkspace(baseState());
  };

  const initial = untrack(() => loadInitial());
  const [internalState, setInternalState] = createSignal<LatticeWorkspaceState>(initial);
  const [internalZoomMode, setInternalZoomMode] = createSignal<LatticeZoomMode>('focus');
  const [slotHosts, setSlotHosts] = createSignal<ReadonlyMap<string, HTMLElement>>(new Map());
  const [stagingHost, setStagingHost] = createSignal<HTMLElement | undefined>(undefined);
  const [workspaceEl, setWorkspaceEl] = createSignal<HTMLElement | undefined>(undefined);
  const [activeDrag, setActiveDrag] = createSignal<LatticeActiveDrag | null>(null);

  let lastCommittedState: LatticeWorkspaceState | undefined;

  const zoomMode = (): LatticeZoomMode => local.zoomMode ?? internalZoomMode();
  const setZoomMode = (mode: LatticeZoomMode): void => {
    if (local.zoomMode === undefined) {
      setInternalZoomMode(mode);
    }
    local.onZoomModeChange?.(mode);
  };

  const state = (): LatticeWorkspaceState =>
    local.controlledState !== undefined ? local.controlledState : internalState();

  const commitState = (nextRaw: LatticeWorkspaceState, skipNormalize = false): void => {
    const next = skipNormalize ? nextRaw : normalizeWorkspace(nextRaw);
    if (next === state()) {
      return;
    }
    lastCommittedState = next;
    if (local.controlledState === undefined) {
      setInternalState(next);
    }
    if (local.persist !== false && local.storageKey !== undefined && local.storageKey !== '') {
      saveZodPersisted(latticePersistenceConfig(local.storageKey), next);
    }
    local.onStateChange?.(next);
  };

  const viewsById = createMemo(() => {
    const map = new Map<string, LatticeViewDefinition>();
    for (const view of local.views) {
      map.set(view.id, view);
    }
    return map;
  });

  const getView = (viewId: string): LatticeViewDefinition | undefined => viewsById().get(viewId);
  const mountedViewIds = createMemo(() => collectMountedViewIds(state()));
  const resolveTitle = (viewId: string): string => getView(viewId)?.title ?? viewId;

  const cam = createLatticeCameraController({
    initialCamera: initial.camera ?? ROOT_CAMERA_FRAME,
    state,
    commitState,
    resolveTitle,
    zoomMode,
  });

  let prevControlled = untrack(() => local.controlledState);
  createEffect(() => {
    const nextControlled = local.controlledState;
    if (nextControlled === undefined || nextControlled === prevControlled) {
      prevControlled = nextControlled;
      return;
    }
    prevControlled = nextControlled;
    if (nextControlled === lastCommittedState) {
      return;
    }
    cam.syncCameraToState(nextControlled);
  });

  const zoomBreadcrumbs = createMemo(() => {
    const explicit = buildZoomBreadcrumbs(state(), resolveTitle);
    if (explicit.length > 0) {
      return explicit;
    }
    return findEnclosingZoomPath(state().root, cam.camera(), resolveTitle);
  });

  const activeZoomNodeId = createMemo((): string | null => {
    const stack = state().zoomStack;
    for (let i = stack.length - 1; i >= 0; i -= 1) {
      const candidate = stack[i];
      if (candidate !== undefined && findNodeLocation(state(), candidate) !== null) {
        return candidate;
      }
    }
    const auto = findEnclosingZoomPath(state().root, cam.camera(), resolveTitle);
    return auto.at(-1)?.nodeId ?? null;
  });

  const slotTokens = new Map<string, symbol>();

  const registerSlotHost = (tabsId: string, el: HTMLElement | undefined, token?: symbol): void => {
    if (el === undefined) {
      slotTokens.delete(tabsId);
    } else if (token !== undefined) {
      slotTokens.set(tabsId, token);
    }
    setSlotHosts((prev) => {
      if (prev.get(tabsId) === el) {
        return prev;
      }
      const next = new Map(prev);
      if (el === undefined) {
        next.delete(tabsId);
      } else {
        next.set(tabsId, el);
      }
      return next;
    });
  };

  const unregisterSlotHost = (
    tabsId: string,
    expectedEl: HTMLElement | undefined,
    token?: symbol,
  ): void => {
    if (expectedEl === undefined) {
      return;
    }
    if (token !== undefined && slotTokens.get(tabsId) !== token) {
      return;
    }
    slotTokens.delete(tabsId);
    setSlotHosts((prev) => {
      if (prev.get(tabsId) !== expectedEl) {
        return prev;
      }
      const next = new Map(prev);
      next.delete(tabsId);
      return next;
    });
  };

  createEffect(() => {
    if (state().zoomStack.length === 0 && isRootCamera(cam.camera())) {
      return;
    }
    const unregister = registerEscapeHandler(() => {
      if (activeDrag() !== null) {
        return;
      }
      cam.zoomOut();
    });
    onCleanup(unregister);
  });

  const publicValue: LatticeContextValue = {
    state,
    camera: cam.camera,
    zoomMode,
    setZoomMode,
    zoomBreadcrumbs,
    activeZoomNodeId,
    actions: {
      activateTab: (tabsId, viewId) => commitState(activateTab(state(), tabsId, viewId)),
      focusNode: (nodeId) => commitState(focusNode(state(), nodeId), true),
      reorderTab: (tabsId, viewId, toIndex) =>
        commitState(reorderTab(state(), { tabsId, viewId, toIndex })),
      togglePinTab: (tabsId, viewId) => commitState(togglePinTab(state(), tabsId, viewId)),
      closeView: (viewId) => commitState(closeView(state(), viewId)),
      hideView: (viewId) => commitState(hideView(state(), viewId)),
      restoreView: (viewId, targetTabsId) =>
        commitState(restoreView(state(), viewId, targetTabsId)),
      insertView: (viewId, targetTabsId) =>
        commitState(insertViewIntoTabs(state(), { viewId, tabsId: targetTabsId })),
      splitPanelWithView: (targetNodeId, viewId, edge) =>
        commitState(splitPanelWithView(state(), { targetNodeId, viewId, edge })),
      resizeSplit: (splitId, sizes) => commitState(resizeSplitPair(state(), { splitId, sizes })),
      applyDrop: (drag, target) => {
        if (drag.kind === 'tab') {
          commitState(moveViewToTarget(state(), drag.viewId, target));
          return;
        }
        commitState(moveNodeToTarget(state(), drag.nodeId, target));
      },
      floatView: (viewId, rect) =>
        commitState(floatView(state(), viewId, rect ?? defaultFloatRect(workspaceEl()))),
      floatNode: (nodeId, rect) =>
        commitState(floatNode(state(), nodeId, rect ?? defaultFloatRect(workspaceEl()))),
      dockFloating: (floatId, target) => commitState(dockFloatingWindow(state(), floatId, target)),
      moveFloating: (floatId, rect) =>
        commitState(moveFloatingWindow(state(), floatId, rect), true),
      focusFloating: (floatId) => commitState(focusFloatingWindow(state(), floatId), true),
      toggleMinimizeFloat: (floatId) => commitState(toggleMinimizeFloat(state(), floatId), true),
      zoomInto: cam.zoomInto,
      zoomOut: cam.zoomOut,
      zoomToDepth: cam.zoomToDepth,
      resetZoom: cam.resetZoom,
      zoomIntoTargetAt: cam.zoomIntoTargetAt,
      panCamera: cam.panCamera,
    },
  };

  const hideSingleRootHeader = (): boolean =>
    local.hideSingleRootHeader === true &&
    state().root.kind === 'tabs' &&
    state().floating.length === 0;

  const runtimeValue: LatticeRuntimeContextValue = {
    getView,
    mountedViewIds,
    hideSingleRootHeader,
    slotHosts,
    registerSlotHost,
    unregisterSlotHost,
    stagingHost,
    setStagingHost,
    workspaceEl,
    setWorkspaceEl,
    activeDrag,
    setActiveDrag,
  };

  createEffect(() => {
    local.onContextReady?.(publicValue);
  });

  return (
    <LatticeContext.Provider value={publicValue}>
      <LatticeRuntimeContext.Provider value={runtimeValue}>
        {local.children}
      </LatticeRuntimeContext.Provider>
    </LatticeContext.Provider>
  );
}

export function useLattice(): LatticeContextValue {
  const ctx = useContext(LatticeContext);
  if (ctx === undefined) {
    throw new Error('useLattice must be used inside <LatticeProvider>');
  }
  return ctx;
}

export function useLatticeRuntime(): LatticeRuntimeContextValue {
  const ctx = useContext(LatticeRuntimeContext);
  if (ctx === undefined) {
    throw new Error('useLatticeRuntime must be used inside <LatticeProvider>');
  }
  return ctx;
}
