export { LatticeProvider, useLattice } from './lattice-context';
export type { LatticeContextValue, LatticeProviderProps } from './lattice-context';
export { LatticeWorkspace } from './lattice-workspace';
export type { LatticeWorkspaceProps } from './lattice-workspace';
// Pure tree helpers and types live in `./lattice-tree-helpers` (re-exported through
// `./lattice-tree-ops` below). Non-UI consumers import that module directly so this
// barrel's `lattice-workspace`/`@dnd-kit` graph stays out of the initial chunk.
export {
  createAutoLayout,
  latticeCol,
  latticeFloat,
  latticeLayout,
  latticeRow,
  latticeTabs,
  type LatticeFloatOptions,
  type LatticeLayoutInput,
  type LatticeTabsOptions,
} from './lattice-builders';
export { cameraMagnification, isRootCamera, ROOT_CAMERA_FRAME } from './lattice-camera';
export {
  latticePersistenceConfig,
  LatticeWorkspaceStateSchema,
  parseLatticeWorkspace,
  type LatticeParseResult,
} from './lattice-schema';
export {
  activateTab,
  closeView,
  dockFloatingWindow,
  findFirstTabsNode,
  findTabsNodeForView,
  floatView,
  focusNode,
  hideView,
  insertViewIntoTabs,
  normalizeWorkspace,
  restoreView,
  splitPanelWithView,
} from './lattice-tree-ops';
export type {
  LatticeCameraFrame,
  LatticeDockEdge,
  LatticeDropTarget,
  LatticeDropZone,
  LatticeFloatingWindow,
  LatticeNode,
  LatticeRect,
  LatticeSplitDirection,
  LatticeSplitNode,
  LatticeTabsNode,
  LatticeViewDefinition,
  LatticeViewRenderContext,
  LatticeWorkspaceState,
  LatticeZoomBreadcrumb,
  LatticeZoomMode,
} from './lattice-types';
