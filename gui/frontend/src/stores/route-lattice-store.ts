import { createSignal } from 'solid-js';
import { z } from 'zod';
import {
  activateTab,
  cameraMagnification,
  findFirstTabsNode,
  findTabsNodeForView,
  floatView,
  insertViewIntoTabs,
  isRootCamera,
  latticePersistenceConfig,
  normalizeWorkspace,
  restoreView,
  ROOT_CAMERA_FRAME,
  splitPanelWithView,
  type LatticeCameraFrame,
  type LatticeContextValue,
  type LatticeDockEdge,
  type LatticeNode,
  type LatticeWorkspaceState,
  type LatticeZoomBreadcrumb,
  type LatticeZoomMode,
} from '../components/lattice';
import { STORAGE_ROUTE_LATTICE_KEY, STORAGE_ROUTE_LATTICE_PREFS_KEY } from '../core/constants';
import { buildRoutePreset, type RouteLatticePresetId } from './route-lattice-presets';
import {
  clearPersistedStorage,
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';
import type { Screen } from '../types/workspace';

interface RouteLatticePrefs {
  readonly enabled: boolean;
  readonly zoomMode: LatticeZoomMode;
  readonly hideSingleHeader: boolean;
  readonly presetId: RouteLatticePresetId;
}

const DEFAULT_PREFS: RouteLatticePrefs = {
  enabled: false,
  zoomMode: 'focus',
  hideSingleHeader: false,
  presetId: 'single',
};

const RouteLatticePrefsSchema = z.object({
  enabled: z.boolean().default(false),
  zoomMode: z.enum(['free', 'focus']),
  hideSingleHeader: z.boolean(),
  presetId: z.enum(['single', 'studio', 'cockpit', 'review', 'quad']),
});

// Hoisted once: `latticePersistenceConfig` builds a fresh Zod schema on every call, and both
// `loadInitialWorkspace` and every `commitWorkspace` used to pay for it.
const WORKSPACE_PERSIST_CONFIG = latticePersistenceConfig(STORAGE_ROUTE_LATTICE_KEY);

const PREFS_CONFIG: PersistenceConfig<'ready', RouteLatticePrefs> = {
  storageKey: STORAGE_ROUTE_LATTICE_PREFS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: RouteLatticePrefsSchema,
};

function loadInitialPrefs(): RouteLatticePrefs {
  return loadZodPersistedOrLegacy<RouteLatticePrefs>({
    config: PREFS_CONFIG,
    fallback: () => DEFAULT_PREFS,
    parseLegacy: () => null,
  });
}

function loadInitialWorkspace(): LatticeWorkspaceState {
  return normalizeWorkspace(
    loadZodPersistedOrLegacy<LatticeWorkspaceState>({
      config: WORKSPACE_PERSIST_CONFIG,
      fallback: () => buildRoutePreset('single', 'overview'),
      parseLegacy: () => null,
    }),
  );
}

function countTreeLeaves(node: LatticeNode): number {
  if (node.kind === 'tabs') {
    return 1;
  }
  return node.children.reduce((total, child) => total + countTreeLeaves(child), 0);
}

const initialPrefs = loadInitialPrefs();
const [enabled, setEnabledSignal] = createSignal<boolean>(initialPrefs.enabled);
const initialWorkspace = loadInitialWorkspace();
const [workspaceState, setWorkspaceState] = createSignal<LatticeWorkspaceState>(initialWorkspace);
/** Serialized form of the workspace currently on disk; `''` forces the next commit to persist. */
let persistedWorkspaceJson = JSON.stringify(initialWorkspace);
const [zoomMode, setZoomModeSignal] = createSignal<LatticeZoomMode>(initialPrefs.zoomMode);
const [hideSingleHeader, setHideSingleHeaderSignal] = createSignal<boolean>(
  initialPrefs.hideSingleHeader,
);
const [presetId, setPresetIdSignal] = createSignal<RouteLatticePresetId>(initialPrefs.presetId);
const [mountedContext, setMountedContext] = createSignal<LatticeContextValue | null>(null);

function savePrefs(): void {
  saveZodPersisted(PREFS_CONFIG, {
    enabled: enabled(),
    zoomMode: zoomMode(),
    hideSingleHeader: hideSingleHeader(),
    presetId: presetId(),
  });
}

function commitWorkspace(nextRaw: LatticeWorkspaceState): void {
  const clean = normalizeWorkspace(nextRaw);
  if (clean === workspaceState()) {
    return;
  }
  setWorkspaceState(clean);
  const serialized = JSON.stringify(clean);
  if (serialized === persistedWorkspaceJson) {
    // Same layout as the last persisted snapshot: skip the redundant Zod re-encode + write.
    return;
  }
  persistedWorkspaceJson = serialized;
  saveZodPersisted(WORKSPACE_PERSIST_CONFIG, clean);
}

const getCamera = (): LatticeCameraFrame => mountedContext()?.camera() ?? ROOT_CAMERA_FRAME;
const getBreadcrumbs = (): readonly LatticeZoomBreadcrumb[] =>
  mountedContext()?.zoomBreadcrumbs() ?? [];
const getIsZoomed = (): boolean => getBreadcrumbs().length > 0 || !isRootCamera(getCamera());
const getMagnificationLabel = (): string => `${cameraMagnification(getCamera()).toFixed(1)}×`;
const getPanelCount = (): number => {
  const cur = workspaceState();
  return (
    countTreeLeaves(cur.root) +
    cur.floating.reduce((sum, win) => sum + countTreeLeaves(win.node), 0)
  );
};

function setZoomMode(mode: LatticeZoomMode): void {
  setZoomModeSignal(mode);
  savePrefs();
}

function toggleHideSingleHeader(): void {
  setHideSingleHeaderSignal((v) => !v);
  savePrefs();
}

function activateScreen(screen: Screen): void {
  const cur = workspaceState();
  const existing = findTabsNodeForView(cur, screen);
  if (existing !== null) {
    if (existing.tabs.activeTab === screen && cur.focusedNodeId === existing.tabs.id) {
      return;
    }
    commitWorkspace(activateTab(cur, existing.tabs.id, screen));
    return;
  }

  if (cur.root.kind === 'tabs' && cur.floating.length === 0 && cur.root.tabs.length <= 1) {
    const previousIds = cur.root.tabs;
    const hiddenViewIds = [
      ...new Set([
        ...cur.hiddenViewIds.filter((id) => id !== screen),
        ...previousIds.filter((id) => id !== screen),
      ]),
    ];
    commitWorkspace({
      ...cur,
      focusedNodeId: cur.root.id,
      zoomStack: [],
      hiddenViewIds,
      root: {
        ...cur.root,
        tabs: [screen],
        activeTab: screen,
      },
    });
    return;
  }

  const targetTabs = cur.focusedNodeId ?? findFirstTabsNode(cur.root)?.id;
  commitWorkspace(insertViewIntoTabs(cur, { viewId: screen, tabsId: targetTabs }));
}

function setEnabled(next: boolean, activeScreen?: Screen): void {
  if (next && activeScreen !== undefined) {
    activateScreen(activeScreen);
  }
  setEnabledSignal(next);
  savePrefs();
}

function toggleEnabled(activeScreen: Screen): void {
  setEnabled(!enabled(), activeScreen);
}

function splitScreen(screen: Screen, edge: LatticeDockEdge): void {
  if (!enabled()) {
    setEnabled(true);
  }
  const cur = workspaceState();
  const targetNodeId = cur.focusedNodeId ?? findFirstTabsNode(cur.root)?.id ?? cur.root.id;
  commitWorkspace(splitPanelWithView(cur, { targetNodeId, viewId: screen, edge }));
}

function openOrFocusScreen(screen: Screen): void {
  const cur = workspaceState();
  const existing = findTabsNodeForView(cur, screen);
  if (existing !== null) {
    commitWorkspace(activateTab(cur, existing.tabs.id, screen));
    return;
  }
  const targetTabsId = cur.focusedNodeId ?? findFirstTabsNode(cur.root)?.id;
  commitWorkspace(insertViewIntoTabs(cur, { viewId: screen, tabsId: targetTabsId }));
}

function floatScreen(screen: Screen): void {
  if (!enabled()) {
    setEnabled(true);
  }
  const cur = workspaceState();
  const offset = cur.floating.length * 24;
  commitWorkspace(
    floatView(cur, screen, { x: 80 + offset, y: 64 + offset, width: 540, height: 380 }),
  );
}

function restoreScreen(screen: Screen): void {
  const cur = workspaceState();
  const targetTabs = cur.focusedNodeId ?? findFirstTabsNode(cur.root)?.id;
  commitWorkspace(restoreView(cur, screen, targetTabs));
}

function applyPreset(id: RouteLatticePresetId, activeScreen: Screen): void {
  setPresetIdSignal(id);
  setEnabledSignal(true);
  savePrefs();
  commitWorkspace(buildRoutePreset(id, activeScreen));
}

function resetLayout(activeScreen: Screen): void {
  clearPersistedStorage(STORAGE_ROUTE_LATTICE_KEY);
  setPresetIdSignal('single');
  savePrefs();
  commitWorkspace(buildRoutePreset('single', activeScreen));
}

function registerContext(ctx: LatticeContextValue | null): void {
  setMountedContext(ctx);
}

function zoomToDepth(depthIndex: number): void {
  mountedContext()?.actions.zoomToDepth(depthIndex);
}

function resetZoom(): void {
  mountedContext()?.actions.resetZoom();
}

const routeLatticeStore = {
  enabled,
  setEnabled,
  toggleEnabled,
  state: workspaceState,
  setState: commitWorkspace,
  zoomMode,
  setZoomMode,
  hideSingleHeader,
  toggleHideSingleHeader,
  presetId,
  camera: getCamera,
  breadcrumbs: getBreadcrumbs,
  isZoomed: getIsZoomed,
  magnificationLabel: getMagnificationLabel,
  panelCount: getPanelCount,
  getPanelCount,
  registerContext,
  zoomToDepth,
  resetZoom,
  activateScreen,
  splitScreen,
  openOrFocusScreen,
  floatScreen,
  restoreScreen,
  applyPreset,
  resetLayout,
};

export function resetRouteLatticeStoreForTest(initialScreen: Screen = 'overview'): void {
  clearPersistedStorage(STORAGE_ROUTE_LATTICE_KEY);
  clearPersistedStorage(STORAGE_ROUTE_LATTICE_PREFS_KEY);
  setEnabledSignal(DEFAULT_PREFS.enabled);
  setZoomModeSignal(DEFAULT_PREFS.zoomMode);
  setHideSingleHeaderSignal(DEFAULT_PREFS.hideSingleHeader);
  setPresetIdSignal(DEFAULT_PREFS.presetId);
  setMountedContext(null);
  persistedWorkspaceJson = '';
  setWorkspaceState(buildRoutePreset('single', initialScreen));
}

export function useRouteLatticeStore() {
  return { ...routeLatticeStore, panelCount: getPanelCount };
}

export type RouteLatticeStore = ReturnType<typeof useRouteLatticeStore>;
