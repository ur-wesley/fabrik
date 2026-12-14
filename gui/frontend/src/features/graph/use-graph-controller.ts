import { useAppContext } from '../../context/app-context';
import { useChatActivityStore } from '../../stores/chat-activity-store';
import { hasActiveChildren } from './graph-tree-ops';
import type { GraphViewProps } from './graph-view-helpers';
import { useGraphBoardState } from './use-graph-board-state';
import { useGraphBranchRollup } from './use-graph-branch-rollup';
import { useGraphBuildArchiveActions } from './use-graph-build-archive-actions';
import { useGraphBulkActions } from './use-graph-bulk-actions';
import { useGraphChatTabs } from './use-graph-chat-tabs';
import { useGraphCrudActions } from './use-graph-crud-actions';
import { useGraphDerivations } from './use-graph-derivations';
import { useGraphDropIntake } from './use-graph-drop-intake';
import { useGraphEvents } from './use-graph-events';
import { useGraphMoveActions } from './use-graph-move-actions';
import { useGraphViewport } from './use-graph-viewport';

export interface GraphControllerLocal {
  readonly boardId?: string;
  readonly initialNodeId?: string | null;
  readonly repoPath?: string;
}

const NOOP_VOID = (): void => {};
const NOOP_STR = (_value: string): void => {};
const NOOP_OPT_STR = (_value: string | null): void => {};
const NOOP_MULTI = (
  _ids: readonly string[],
  _options?: { readonly additive?: boolean },
): void => {};

/**
 * Orchestrates GraphView state, derivations, canvas viewport, chat tabs, and board actions.
 */
export function useGraphController(local: GraphControllerLocal) {
  const [appState, appActions] = useAppContext();
  const chatActivity = useChatActivityStore().activity;

  let restoreTabs: (board: string) => void = NOOP_STR;
  let resetViewport: () => void = NOOP_VOID;
  let onSelectSingle: (id: string | null) => void = NOOP_OPT_STR;
  let onSelectMultiple: (
    ids: readonly string[],
    options?: { readonly additive?: boolean },
  ) => void = NOOP_MULTI;
  let onClearSelection: () => void = NOOP_VOID;
  let onToggleSelect: (id: string) => void = NOOP_STR;

  const state = useGraphBoardState({
    boardIdProp: () => local.boardId,
    repoPathProp: () => local.repoPath,
    initialNodeIdProp: () => local.initialNodeId,
    appCurrentRepo: () => appState.currentRepo,
    onRestoreTabsForBoard: (board) => restoreTabs(board),
    onResetViewport: () => resetViewport(),
  });

  const derivations = useGraphDerivations({
    thoughts: state.thoughts,
    edges: state.edges,
    queueJobs: state.queueJobs,
    issuesById: state.issuesById,
    liveTokens: state.liveTokens,
    livePhases: state.livePhases,
    sessions: state.sessions,
    diffStats: state.diffStats,
    collapsedRootIds: state.collapsedRootIds,
    filters: state.filters,
    activeBranchId: state.activeBranchId,
    isolate: state.isolate,
    selectedId: state.selectedId,
    selectedIds: state.selectedIds,
    selectedEdgeId: state.selectedEdgeId,
    dismissedDone: state.dismissedDone,
    prefs: state.prefs,
    chatActivity,
    nodeGeo: state.nodeGeo,
    canvasThoughtId: () => appState.canvas.thoughtId,
    teamAgents: state.teamAgents,
    teamSquads: state.teamSquads,
    boardDelegates: state.boardDelegates,
    squadActivity: state.squadActivity,
  });

  const chatTabs = useGraphChatTabs({
    activeBoard: state.activeBoard,
    appActions,
    thoughtsById: derivations.thoughtsById,
    sessions: state.sessions,
    setSessions: state.setSessions,
    setCollapsedRootIds: state.setCollapsedRootIds,
    setDismissedDone: state.setDismissedDone,
  });
  restoreTabs = chatTabs.restoreTabsForBoard;

  const viewport = useGraphViewport({
    prefs: state.prefs,
    nodeGeo: state.nodeGeo,
    visibleThoughtIds: derivations.visibleThoughtIds,
    visibleThoughts: derivations.visibleThoughts,
    selectedIds: state.selectedIds,
    interactionMode: state.interactionMode,
    nodePosFor: derivations.nodePosFor,
    setSelectedId: state.setSelectedId,
    selectSingle: (id) => onSelectSingle(id),
    selectMultiple: (ids, options) => onSelectMultiple(ids, options),
    clearSelection: () => onClearSelection(),
    toggleSelect: (id) => onToggleSelect(id),
    setNewRootPos: state.setNewRootPos,
    setNewRootKind: state.setNewRootKind,
    setRootOpen: state.setRootOpen,
  });
  resetViewport = viewport.resetView;

  const crud = useGraphCrudActions({
    activeBoard: state.activeBoard,
    currentRepo: () => appState.currentRepo,
    thoughts: state.thoughts,
    visibleThoughts: derivations.visibleThoughts,
    setThoughts: state.setThoughts,
    edges: state.edges,
    setEdges: state.setEdges,
    selectedId: state.selectedId,
    setSelectedId: state.setSelectedId,
    selectedIds: state.selectedIds,
    setSelectedIds: state.setSelectedIds,
    selectedEdgeId: state.selectedEdgeId,
    setSelectedEdgeId: state.setSelectedEdgeId,
    connectMode: state.connectMode,
    setConnectMode: state.setConnectMode,
    connectFromId: state.connectFromId,
    setConnectFromId: state.setConnectFromId,
    setActivePanelTab: chatTabs.setActivePanelTab,
    setSplitOpen: state.setSplitOpen,
    nodeGeo: state.nodeGeo,
    nodePosFor: derivations.nodePosFor,
    refreshBoard: state.refreshBoard,
    onSyncThoughtParam: (thoughtId) => {
      if (appState.canvas.thoughtId !== thoughtId) {
        appActions.navigateCanvas({ thoughtId });
      }
    },
  });
  onSelectSingle = crud.selectSingle;
  onSelectMultiple = crud.selectMultiple;
  onClearSelection = crud.clearSelection;
  onToggleSelect = crud.toggleSelect;

  const move = useGraphMoveActions({
    activeBoard: state.activeBoard,
    thoughts: state.thoughts,
    edges: state.edges,
    queueJobs: state.queueJobs,
    selectedIds: state.selectedIds,
    setThoughts: state.setThoughts,
    setEdges: state.setEdges,
    setSelectedId: state.setSelectedId,
    setSelectedIds: state.setSelectedIds,
    nodeGeo: state.nodeGeo,
  });

  const intake = useGraphDropIntake({
    activeBoard: state.activeBoard,
    activeBranchId: state.activeBranchId,
    thoughts: state.thoughts,
    setSelectedId: state.setSelectedId,
    setSelectedIds: state.setSelectedIds,
    nodeGeo: state.nodeGeo,
    fallbackPos: derivations.fallbackPos,
    prefs: state.prefs,
    viewportWorld: viewport.viewportWorld,
    nodePosFor: derivations.nodePosFor,
    snapPoint: viewport.snapPoint,
    toWorld: viewport.toWorld,
    refreshBoard: state.refreshBoard,
    openChatForThoughts: chatTabs.openChatForThoughts,
  });

  const branchRollup = useGraphBranchRollup({
    activeBoard: state.activeBoard,
    thoughts: state.thoughts,
    setThoughts: state.setThoughts,
    edges: state.edges,
    branches: state.branches,
    setBranches: state.setBranches,
    activeBranchId: state.activeBranchId,
    setActiveBranchId: state.setActiveBranchId,
    sessions: state.sessions,
    selectedThought: derivations.selectedThought,
    rollupId: state.rollupId,
    setRollupId: state.setRollupId,
    rollupText: state.rollupText,
    setRollupText: state.setRollupText,
    setRollupTranscript: state.setRollupTranscript,
    rollupMemory: state.rollupMemory,
    setRolling: state.setRolling,
    setSelectedId: state.setSelectedId,
    setSelectedIds: state.setSelectedIds,
    setActivePanelTab: chatTabs.setActivePanelTab,
    setSplitOpen: state.setSplitOpen,
    refreshBoard: state.refreshBoard,
  });

  const buildArchive = useGraphBuildArchiveActions({
    activeBoard: state.activeBoard,
    repoPath: state.repoPath,
    currentRepo: () => appState.currentRepo,
    thoughts: state.thoughts,
    setThoughts: state.setThoughts,
    edges: state.edges,
    setEdges: state.setEdges,
    thoughtsById: derivations.thoughtsById,
    visibleThoughts: derivations.visibleThoughts,
    visibleEdges: derivations.visibleEdges,
    prefs: state.prefs,
    layouting: state.layouting,
    setLayouting: state.setLayouting,
    selectedId: state.selectedId,
    setSelectedId: state.setSelectedId,
    selectedIds: state.selectedIds,
    setSelectedIds: state.setSelectedIds,
    collapsedRootIds: state.collapsedRootIds,
    setCollapsedRootIds: state.setCollapsedRootIds,
    dismissedDone: state.dismissedDone,
    setDismissedDone: state.setDismissedDone,
    doneById: () => derivations.doneResult().byId,
    nodeGeo: state.nodeGeo,
    nodePosFor: derivations.nodePosFor,
    placedSnapshot: derivations.placedSnapshot,
    fitToContent: viewport.fitToContent,
    centerOnThought: viewport.centerOnThought,
    clearSelection: crud.clearSelection,
    refreshBoard: state.refreshBoard,
    openChatForThoughts: chatTabs.openChatForThoughts,
    appActions,
  });

  const bulk = useGraphBulkActions({
    activeBoard: state.activeBoard,
    repoPath: state.repoPath,
    currentRepo: () => appState.currentRepo,
    thoughts: state.thoughts,
    setThoughts: state.setThoughts,
    thoughtsById: derivations.thoughtsById,
    collapsedRootIds: state.collapsedRootIds,
    setCollapsedRootIds: state.setCollapsedRootIds,
    clearSelection: crud.clearSelection,
    refreshBoard: state.refreshBoard,
    restoreArchivedThought: buildArchive.restoreArchivedThought,
    appActions,
  });

  useGraphEvents({
    appState,
    consumeNewRoot: appActions.consumeNewRoot,
    boardIdProp: () => local.boardId,
    repoPathProp: () => local.repoPath,
    initialNodeIdProp: () => local.initialNodeId,
    activeBoard: state.activeBoard,
    boardId: state.boardId,
    setBoardId: state.setBoardId,
    setRepoPath: state.setRepoPath,
    repoPath: state.effectiveRepoPath,
    thoughts: state.thoughts,
    visibleThoughts: derivations.visibleThoughts,
    sessions: state.sessions,
    queueJobs: state.queueJobs,
    setQueueJobs: state.setQueueJobs,
    setBoardDelegates: state.setBoardDelegates,
    setSquadActivity: state.setSquadActivity,
    setTeamAgents: state.setTeamAgents,
    setTeamSquads: state.setTeamSquads,
    setLiveTokens: state.setLiveTokens,
    setLivePhases: state.setLivePhases,
    prefs: state.prefs,
    setPrefs: state.setPrefs,
    pan: viewport.pan,
    zoom: viewport.zoom,
    nodeGeo: state.nodeGeo,
    fallbackPos: derivations.fallbackPos,
    centerOnThought: viewport.centerOnThought,
    fitToContent: viewport.fitToContent,
    placedSnapshot: derivations.placedSnapshot,
    selectedId: state.selectedId,
    setSelectedId: state.setSelectedId,
    selectedIds: state.selectedIds,
    setSelectedIds: state.setSelectedIds,
    selectedEdgeId: state.selectedEdgeId,
    setSelectedEdgeId: state.setSelectedEdgeId,
    connectMode: state.connectMode,
    setConnectMode: state.setConnectMode,
    setConnectFromId: state.setConnectFromId,
    rootOpen: state.rootOpen,
    setRootOpen: state.setRootOpen,
    setNewRootPos: state.setNewRootPos,
    setNewRootKind: state.setNewRootKind,
    activePanelTab: chatTabs.activePanelTab,
    setActivePanelTab: () => chatTabs.setActivePanelTab('node'),
    setActiveBranchId: state.setActiveBranchId,
    rollupId: state.rollupId,
    setRollupTranscript: state.setRollupTranscript,
    resolveBoard: state.resolveBoard,
    loadBoard: state.loadBoard,
    refreshBoard: state.refreshBoard,
    resetBoardTransientState: state.resetBoardTransientState,
    cancelBoardMachine: state.boardMachine.cancelAll,
    restoreTabsForBoard: chatTabs.restoreTabsForBoard,
    selectMultiple: crud.selectMultiple,
    interactionMode: state.interactionMode,
    setInteractionMode: state.setInteractionMode,
    setSpacePanning: viewport.setSpacePanning,
    clearSelection: crud.clearSelection,
    deleteEdgeUndo: crud.deleteEdgeUndo,
    deleteSelectedNodes: crud.deleteSelectedNodes,
    deleteThoughtUndo: crud.deleteThoughtUndo,
    openBoardChat: chatTabs.openBoardChat,
    handleSelectBranch: branchRollup.handleSelectBranch,
    createThoughtAt: intake.createThoughtAt,
    cleanupViewport: viewport.cleanupViewport,
  });

  const selectedPanelFoldCount = (): number => {
    const selected = derivations.selectedThought();
    return selected === null
      ? 0
      : (derivations.foldState().foldedCountByRoot.get(selected.id) ?? 0);
  };

  const selectedPanelHasChildren = (): boolean => {
    const selected = derivations.selectedThought();
    return selected !== null && hasActiveChildren(selected.id, state.thoughts(), state.edges());
  };

  const connectHint = (): string | null => {
    if (!state.connectMode()) {
      return null;
    }
    return state.connectFromId() === null
      ? 'Connect: click source node'
      : 'Connect: click target node (Esc cancels)';
  };

  const toggleFilter = (kind: string): void => {
    state.setFilters((prev) => {
      const next = new Set(prev);
      if (next.has(kind)) {
        next.delete(kind);
      } else {
        next.add(kind);
      }
      return next;
    });
  };

  const toggleConnectMode = (): void => {
    state.setConnectMode((prev) => !prev);
    state.setConnectFromId(null);
  };

  return {
    appState,
    appActions,
    state,
    derivations,
    chatTabs,
    viewport,
    crud,
    move,
    intake,
    branchRollup,
    buildArchive,
    bulk,
    selectedPanelFoldCount,
    selectedPanelHasChildren,
    connectHint,
    toggleFilter,
    toggleConnectMode,
    swarmSummaries: derivations.swarmSummaries,
    boardSwarmOverview: derivations.boardSwarmOverview,
  };
}

export type { GraphViewProps };
