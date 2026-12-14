import { createSignal, untrack } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import type { RollupTranscriptEntry } from '../../components/graph/rollup-preview-modal';
import type { CanvasACPSession, CanvasBranch, CanvasEdge, CanvasThought } from '../../types/canvas';
import type { DelegatedTask, SessionDiffStat } from '../../types/canvas';
import type { TeamAgent, TeamSquad, TeamSquadActivity } from '../../lib/api/team-api';
import type { Issue } from '../../types/issue';
import type { NewRootForm } from '../../schemas/forms';
import type { DismissedDoneMap } from './done-candidates';
import { loadGraphPrefs, type GraphPrefs } from './graph-background';
import type { LivePhaseMap, LiveTokenMap } from './graph-build-links';
import { createGraphBoardMachine } from './graph-board-machine';
import type { CanvasInteractionMode } from './graph-selection';
import { createNodeGeometryStore, type WorldPos } from './node-geometry-store';

export interface UseGraphBoardStateOptions {
  readonly boardIdProp: () => string | undefined;
  readonly repoPathProp: () => string | undefined;
  readonly initialNodeIdProp: () => string | null | undefined;
  readonly appCurrentRepo: () => string | null;
  readonly onRestoreTabsForBoard: (board: string) => void;
  readonly onResetViewport: () => void;
}

/**
 * Signal store and board-loading machine for GraphView.
 */
export function useGraphBoardState(opts: UseGraphBoardStateOptions) {
  const [boardId, setBoardId] = createSignal(untrack(() => opts.boardIdProp() ?? ''));
  const [repoPath, setRepoPath] = createSignal(untrack(() => opts.repoPathProp() ?? ''));
  const [thoughts, setThoughts] = createSignal<readonly CanvasThought[]>([]);
  const [edges, setEdges] = createSignal<readonly CanvasEdge[]>([]);
  const nodeGeo = createNodeGeometryStore();
  const [queueJobs, setQueueJobs] = createSignal<readonly CanvasQueueJob[]>([]);
  const [teamAgents, setTeamAgents] = createSignal<readonly TeamAgent[]>([]);
  const [teamSquads, setTeamSquads] = createSignal<readonly TeamSquad[]>([]);
  const [boardDelegates, setBoardDelegates] = createSignal<readonly DelegatedTask[]>([]);
  const [squadActivity, setSquadActivity] = createSignal<readonly TeamSquadActivity[]>([]);
  const [swarmLens, setSwarmLens] = createSignal(false);
  const [issuesById, setIssuesById] = createSignal<ReadonlyMap<string, Issue>>(new Map());
  const [liveTokens, setLiveTokens] = createSignal<LiveTokenMap>({});
  const [livePhases, setLivePhases] = createSignal<LivePhaseMap>({});
  const [layouting, setLayouting] = createSignal(false);
  const initialId = untrack(() => opts.initialNodeIdProp() ?? null);
  const [selectedId, setSelectedId] = createSignal<string | null>(initialId);
  const [selectedIds, setSelectedIds] = createSignal<ReadonlySet<string>>(
    initialId !== null && initialId !== '' ? new Set([initialId]) : new Set<string>(),
  );
  const [selectedEdgeId, setSelectedEdgeId] = createSignal<string | null>(null);
  const [connectMode, setConnectMode] = createSignal(false);
  const [connectFromId, setConnectFromId] = createSignal<string | null>(null);
  const [branches, setBranches] = createSignal<readonly CanvasBranch[]>([]);
  const [activeBranchId, setActiveBranchId] = createSignal<string | null>(null);
  const [sessions, setSessions] = createSignal<readonly CanvasACPSession[]>([]);
  const [diffStats, setDiffStats] = createSignal<readonly SessionDiffStat[]>([]);
  const [diffJob, setDiffJob] = createSignal<CanvasQueueJob | null>(null);
  const [collapsedRootIds, setCollapsedRootIds] = createSignal<ReadonlySet<string>>(new Set());
  const [dismissedDone, setDismissedDone] = createSignal<DismissedDoneMap>({});
  const [rollupTranscript, setRollupTranscript] = createSignal<readonly RollupTranscriptEntry[]>(
    [],
  );
  const [filters, setFilters] = createSignal<ReadonlySet<string>>(new Set());
  const [isolate, setIsolate] = createSignal(false);
  const [interactionMode, setInteractionMode] = createSignal<CanvasInteractionMode>('pan');
  const [prefs, setPrefs] = createSignal<GraphPrefs>(loadGraphPrefs());
  const [rootOpen, setRootOpen] = createSignal(false);
  const [newRootPos, setNewRootPos] = createSignal<WorldPos | null>(null);
  const [newRootKind, setNewRootKind] = createSignal<NewRootForm['kind']>('idea');
  const [rollupId, setRollupId] = createSignal<string | null>(null);
  const [rollupText, setRollupText] = createSignal('');
  const [rollupMemory, setRollupMemory] = createSignal(true);
  const [rolling, setRolling] = createSignal(false);
  const [splitOpen, setSplitOpen] = createSignal(false);

  const activeBoard = (): string => opts.boardIdProp() ?? boardId();
  const effectiveRepoPath = (): string =>
    (opts.repoPathProp() ?? opts.appCurrentRepo() ?? repoPath()).trim();

  const boardMachine = createGraphBoardMachine({
    getRepoPath: () => opts.repoPathProp() ?? repoPath() ?? opts.appCurrentRepo() ?? '',
    onBoardResolved: (resolvedBoardId) => {
      setBoardId(resolvedBoardId);
      opts.onRestoreTabsForBoard(resolvedBoardId);
      void loadBoard(resolvedBoardId);
    },
    onBoardMissing: () => {
      setBoardId('');
      setThoughts([]);
      setEdges([]);
      setQueueJobs([]);
      setTeamAgents([]);
      setTeamSquads([]);
      setBoardDelegates([]);
      setSquadActivity([]);
      nodeGeo.clearPositions();
      setSelectedId(null);
      opts.onRestoreTabsForBoard('');
    },
    onBoardLoaded: (payload) => {
      setThoughts(payload.thoughtList);
      setEdges(payload.edgeList);
      nodeGeo.batchSetPositions(
        payload.layoutList.map((row) => [row.thought_id, { x: row.x, y: row.y }] as const),
        true,
      );
      setQueueJobs(payload.queueList);
      setTeamAgents(payload.teamAgentList ?? []);
      setTeamSquads(payload.teamSquadList ?? []);
      setBoardDelegates(payload.delegateList ?? []);
      setSquadActivity(payload.squadActivityList ?? []);
      setBranches(payload.branchList);
      setSessions(payload.sessionList);
      setDiffStats(payload.diffStatsList ?? []);
      if (payload.issueList !== null) {
        setIssuesById(new Map(payload.issueList.map((item) => [item.id, item] as const)));
      }
    },
    onBoardError: (message) => toast.error(`Board refresh failed: ${message}`),
  });

  const loadBoard = (board: string, silent?: boolean): Promise<void> =>
    boardMachine.loadBoard(board, silent);

  const refreshBoard = (board: string, silent = false): Promise<void> =>
    boardMachine.refreshBoard(board, silent);

  const resolveBoard = async (): Promise<void> => {
    const propRepo = (opts.repoPathProp() ?? '').trim();
    if (propRepo !== '') {
      setRepoPath(propRepo);
    }
    const propBoard = opts.boardIdProp();
    if (propBoard !== undefined && propBoard !== '') {
      setBoardId(propBoard);
      opts.onRestoreTabsForBoard(propBoard);
      await loadBoard(propBoard);
      return;
    }
    if (propRepo !== '') {
      await boardMachine.resolveForRepo(propRepo);
      return;
    }
    boardMachine.cancelAll();
    setBoardId('');
    setThoughts([]);
    setEdges([]);
    nodeGeo.clearPositions();
    setSelectedId(null);
    opts.onRestoreTabsForBoard('');
  };

  const resetBoardTransientState = (resetOpts?: {
    readonly keepSelection?: string | null;
  }): void => {
    const keep = resetOpts?.keepSelection ?? null;
    setSelectedId(keep);
    setSelectedIds(keep !== null && keep !== '' ? new Set([keep]) : new Set<string>());
    setSelectedEdgeId(null);
    setConnectMode(false);
    setConnectFromId(null);
    setActiveBranchId(null);
    setFilters(new Set<string>());
    setIsolate(false);
    opts.onResetViewport();
    setDiffJob(null);
    setRollupId(null);
    setRollupTranscript([]);
    setRootOpen(false);
    setNewRootPos(null);
    setNewRootKind('idea');
    setLiveTokens({});
    setLivePhases({});
    setThoughts([]);
    setEdges([]);
    setQueueJobs([]);
    setTeamAgents([]);
    setTeamSquads([]);
    setBoardDelegates([]);
    setSquadActivity([]);
    setBranches([]);
    setSessions([]);
    setDiffStats([]);
    setIssuesById(new Map<string, Issue>());
    nodeGeo.clearPositions();
  };

  return {
    boardId,
    setBoardId,
    repoPath,
    setRepoPath,
    thoughts,
    setThoughts,
    edges,
    setEdges,
    nodeGeo,
    queueJobs,
    setQueueJobs,
    teamAgents,
    setTeamAgents,
    teamSquads,
    setTeamSquads,
    boardDelegates,
    setBoardDelegates,
    squadActivity,
    setSquadActivity,
    swarmLens,
    setSwarmLens,
    issuesById,
    liveTokens,
    setLiveTokens,
    livePhases,
    setLivePhases,
    layouting,
    setLayouting,
    selectedId,
    setSelectedId,
    selectedIds,
    setSelectedIds,
    selectedEdgeId,
    setSelectedEdgeId,
    connectMode,
    setConnectMode,
    connectFromId,
    setConnectFromId,
    branches,
    setBranches,
    activeBranchId,
    setActiveBranchId,
    sessions,
    setSessions,
    diffStats,
    setDiffStats,
    diffJob,
    setDiffJob,
    collapsedRootIds,
    setCollapsedRootIds,
    dismissedDone,
    setDismissedDone,
    rollupTranscript,
    setRollupTranscript,
    filters,
    setFilters,
    isolate,
    setIsolate,
    interactionMode,
    setInteractionMode,
    prefs,
    setPrefs,
    rootOpen,
    setRootOpen,
    newRootPos,
    setNewRootPos,
    newRootKind,
    setNewRootKind,
    rollupId,
    setRollupId,
    rollupText,
    setRollupText,
    rollupMemory,
    setRollupMemory,
    rolling,
    setRolling,
    splitOpen,
    setSplitOpen,
    activeBoard,
    effectiveRepoPath,
    boardMachine,
    loadBoard,
    refreshBoard,
    resolveBoard,
    resetBoardTransientState,
  };
}
