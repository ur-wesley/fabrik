import { createMemo, type Accessor } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import {
  normalizeCardType,
  type CanvasACPSession,
  type CanvasEdge,
  type CanvasThought,
  type DelegatedTask,
  type SessionDiffStat,
} from '../../types/canvas';
import type { TeamAgent, TeamSquad, TeamSquadActivity } from '../../lib/api/team-api';
import type { Issue } from '../../types/issue';
import { isSessionWorking, type ChatActivityState } from '../chats/chat-activity';
import { computeDoneCandidates, type DismissedDoneMap } from './done-candidates';
import type { GraphPrefs } from './graph-background';
import {
  buildEdgeActivityMap,
  buildNodeActivityMap,
  buildSubtreeProgressMap,
  buildThoughtSummaries,
  buildThoughtThreadSummaries,
  type LivePhaseMap,
  type LiveTokenMap,
} from './graph-build-links';
import { buildBoardSwarmOverview, buildThoughtSwarmSummaries } from './graph-swarm-links';
import { computeHiddenByFold } from './graph-tree-ops';
import { computeSelectionCapabilities } from './graph-selection';
import { scopeIncludes, type PlacedNode } from './graph-view-helpers';
import type { createNodeGeometryStore, WorldPos } from './node-geometry-store';

export interface UseGraphDerivationsOptions {
  readonly thoughts: Accessor<readonly CanvasThought[]>;
  readonly edges: Accessor<readonly CanvasEdge[]>;
  readonly queueJobs: Accessor<readonly CanvasQueueJob[]>;
  readonly issuesById: Accessor<ReadonlyMap<string, Issue>>;
  readonly liveTokens: Accessor<LiveTokenMap>;
  readonly livePhases: Accessor<LivePhaseMap>;
  readonly sessions: Accessor<readonly CanvasACPSession[]>;
  readonly diffStats: Accessor<readonly SessionDiffStat[]>;
  readonly collapsedRootIds: Accessor<ReadonlySet<string>>;
  readonly filters: Accessor<ReadonlySet<string>>;
  readonly activeBranchId: Accessor<string | null>;
  readonly isolate: Accessor<boolean>;
  readonly selectedId: Accessor<string | null>;
  readonly selectedIds: Accessor<ReadonlySet<string>>;
  readonly selectedEdgeId: Accessor<string | null>;
  readonly dismissedDone: Accessor<DismissedDoneMap>;
  readonly prefs: Accessor<GraphPrefs>;
  readonly chatActivity: Accessor<ChatActivityState>;
  readonly nodeGeo: ReturnType<typeof createNodeGeometryStore>;
  readonly canvasThoughtId: Accessor<string | null>;
  readonly teamAgents?: Accessor<readonly TeamAgent[]>;
  readonly teamSquads?: Accessor<readonly TeamSquad[]>;
  readonly boardDelegates?: Accessor<readonly DelegatedTask[]>;
  readonly squadActivity?: Accessor<readonly TeamSquadActivity[]>;
}

export function collectIsolatedPathIds(
  centerId: string,
  edges: readonly CanvasEdge[],
): ReadonlySet<string> {
  const pathIds = new Set<string>([centerId]);
  // Walk all ancestors (incoming edges) and all descendants (outgoing edges)
  // so path-isolation focuses the full root-to-leaf branch.
  const upQueue: string[] = [centerId];
  const upSeen = new Set<string>([centerId]);
  while (upQueue.length > 0) {
    const cur = upQueue.shift();
    if (cur === undefined) break;
    for (const edge of edges) {
      if (edge.to_id === cur && !upSeen.has(edge.from_id)) {
        upSeen.add(edge.from_id);
        pathIds.add(edge.from_id);
        upQueue.push(edge.from_id);
      }
    }
  }
  const downQueue: string[] = [centerId];
  const downSeen = new Set<string>([centerId]);
  while (downQueue.length > 0) {
    const cur = downQueue.shift();
    if (cur === undefined) break;
    for (const edge of edges) {
      if (edge.from_id === cur && !downSeen.has(edge.to_id)) {
        downSeen.add(edge.to_id);
        pathIds.add(edge.to_id);
        downQueue.push(edge.to_id);
      }
    }
  }
  return pathIds;
}

export function useGraphDerivations(opts: UseGraphDerivationsOptions) {
  const activeThoughts = createMemo((): readonly CanvasThought[] =>
    opts.thoughts().filter((thought) => (thought.archived_at ?? '') === ''),
  );

  const archivedThoughts = createMemo((): readonly CanvasThought[] =>
    opts.thoughts().filter((thought) => (thought.archived_at ?? '') !== ''),
  );

  const foldState = createMemo(() =>
    computeHiddenByFold(opts.thoughts(), opts.edges(), opts.collapsedRootIds()),
  );

  const visibleThoughts = createMemo((): readonly CanvasThought[] => {
    const hidden = opts.filters();
    const foldedHidden = foldState().hiddenIds;
    const branch = opts.activeBranchId();
    const filtered = activeThoughts().filter(
      (thought) => !foldedHidden.has(thought.id) && !hidden.has(normalizeCardType(thought.kind)),
    );
    const scoped =
      branch === null
        ? filtered
        : filtered.filter((thought) => (thought.branch_id ?? '') === branch);
    if (opts.isolate() && opts.selectedId() !== null) {
      const center = opts.selectedId();
      if (center === null) {
        return scoped;
      }
      const pathIds = collectIsolatedPathIds(center, opts.edges());
      return scoped.filter((thought) => pathIds.has(thought.id));
    }
    return scoped;
  });

  const fallbackPosById = createMemo((): ReadonlyMap<string, WorldPos> => {
    const hidden = opts.filters();
    const foldedHidden = foldState().hiddenIds;
    const branch = opts.activeBranchId();
    const map = new Map<string, WorldPos>();
    let slot = 0;
    for (const thought of activeThoughts()) {
      if (foldedHidden.has(thought.id) || hidden.has(normalizeCardType(thought.kind))) {
        continue;
      }
      if (branch !== null && (thought.branch_id ?? '') !== branch) {
        continue;
      }
      map.set(thought.id, { x: (slot % 4) * 300, y: Math.floor(slot / 4) * 230 });
      slot += 1;
    }
    return map;
  });

  const visibleThoughtIds = createMemo((): ReadonlySet<string> => {
    const ids = new Set<string>();
    for (const thought of visibleThoughts()) {
      ids.add(thought.id);
    }
    return ids;
  });

  const fallbackPos = (id: string): WorldPos | undefined => fallbackPosById().get(id);

  const nodePosFor = (id: string): WorldPos =>
    opts.nodeGeo.getPos(id) ?? fallbackPos(id) ?? { x: 0, y: 0 };

  const placedSnapshot = (): readonly PlacedNode[] => {
    const stored = opts.nodeGeo.snapshotPositions();
    const fallback = fallbackPosById();
    return visibleThoughts().map((thought) => {
      const pos = stored[thought.id] ?? fallback.get(thought.id) ?? { x: 0, y: 0 };
      return { thought, x: pos.x, y: pos.y };
    });
  };

  const thoughtsById = createMemo((): ReadonlyMap<string, CanvasThought> => {
    const map = new Map<string, CanvasThought>();
    for (const item of opts.thoughts()) {
      map.set(item.id, item);
    }
    return map;
  });

  const buildSummaries = createMemo(() =>
    buildThoughtSummaries(opts.thoughts(), opts.edges(), opts.queueJobs(), {
      issuesById: opts.issuesById(),
      liveTokens: opts.liveTokens(),
    }),
  );

  const threadSummaries = createMemo(() =>
    buildThoughtThreadSummaries(opts.thoughts(), opts.edges(), opts.sessions(), {
      chatActivity: opts.chatActivity(),
      diffStats: opts.diffStats(),
    }),
  );

  const swarmContext = () => ({
    sessions: opts.sessions(),
    delegates: opts.boardDelegates?.() ?? [],
    teamAgents: opts.teamAgents?.() ?? [],
    teamSquads: opts.teamSquads?.() ?? [],
    squadActivity: opts.squadActivity?.() ?? [],
  });

  const swarmSummaries = createMemo(() =>
    buildThoughtSwarmSummaries(opts.thoughts(), opts.edges(), opts.queueJobs(), swarmContext()),
  );

  const boardSwarmOverview = createMemo(() =>
    buildBoardSwarmOverview(opts.thoughts(), opts.queueJobs(), swarmContext()),
  );

  const doneResult = createMemo(() =>
    computeDoneCandidates(opts.thoughts(), opts.edges(), buildSummaries(), opts.dismissedDone()),
  );

  const chatStreamingIds = createMemo((): ReadonlySet<string> => {
    const active = new Set<string>();
    const state = opts.chatActivity();
    for (const thought of visibleThoughts()) {
      for (const sess of opts.sessions()) {
        if (
          (sess.archived_at ?? '') === '' &&
          scopeIncludes(sess.scope_json, thought.id) &&
          isSessionWorking(state, sess.id)
        ) {
          active.add(thought.id);
          break;
        }
      }
    }
    return active;
  });

  const nodeActivity = createMemo(() =>
    buildNodeActivityMap(opts.thoughts(), opts.edges(), opts.queueJobs(), {
      chatStreamingIds: chatStreamingIds(),
      livePhases: opts.livePhases(),
    }),
  );

  const visibleEdges = createMemo((): readonly CanvasEdge[] => {
    const ids = visibleThoughtIds();
    const showAuto = opts.prefs().showAutoLinks;
    return opts
      .edges()
      .filter(
        (edge) => (showAuto || !edge.auto_linked) && ids.has(edge.from_id) && ids.has(edge.to_id),
      );
  });

  const edgeActivity = createMemo(() =>
    buildEdgeActivityMap(visibleEdges(), nodeActivity(), thoughtsById()),
  );

  const subtreeProgress = createMemo(() =>
    buildSubtreeProgressMap(opts.thoughts(), opts.edges(), buildSummaries()),
  );

  const selectedThought = createMemo((): CanvasThought | null => {
    const id = opts.selectedId();
    if (id === null) {
      return null;
    }
    return opts.thoughts().find((item) => item.id === id) ?? null;
  });

  const selectedThoughtJobs = createMemo(() => {
    const th = selectedThought();
    return th === null ? [] : (buildSummaries().get(th.id)?.jobs ?? []);
  });

  const selectedEdge = createMemo((): CanvasEdge | null => {
    const id = opts.selectedEdgeId();
    if (id === null) {
      return null;
    }
    return opts.edges().find((item) => item.id === id) ?? null;
  });

  const sessionsForThought = (thoughtId: string): readonly CanvasACPSession[] =>
    opts
      .sessions()
      .filter(
        (session) =>
          (session.archived_at ?? '') === '' && scopeIncludes(session.scope_json, thoughtId),
      );

  const isThoughtChatStreaming = (thoughtId: string): boolean => {
    const state = opts.chatActivity();
    for (const sess of sessionsForThought(thoughtId)) {
      if (isSessionWorking(state, sess.id)) {
        return true;
      }
    }
    return false;
  };

  const featureRoots = createMemo((): readonly CanvasThought[] =>
    opts.thoughts().filter((th) => {
      const k = normalizeCardType(th.kind);
      return k === 'root' || k === 'feature' || k === 'spec';
    }),
  );

  const ganttRootId = createMemo((): string => {
    const linked = opts.canvasThoughtId();
    if (linked !== null && linked !== '' && opts.thoughts().some((t) => t.id === linked)) {
      return linked;
    }
    const sel = opts.selectedId();
    if (sel !== null && sel !== '' && opts.thoughts().some((t) => t.id === sel)) {
      return sel;
    }
    return featureRoots()[0]?.id ?? opts.thoughts()[0]?.id ?? '';
  });

  const minimapNodes = createMemo(() => {
    const selected = opts.selectedIds();
    const fallback = fallbackPosById();
    return visibleThoughts().map((thought) => {
      const pos = opts.nodeGeo.getPos(thought.id) ?? fallback.get(thought.id) ?? { x: 0, y: 0 };
      const size = opts.nodeGeo.getSize(thought.id);
      return {
        id: thought.id,
        x: pos.x,
        y: pos.y,
        w: size.w,
        h: size.h,
        kind: thought.kind,
        selected: selected.has(thought.id),
      };
    });
  });

  const minimapEdges = createMemo(
    (): readonly { readonly fromId: string; readonly toId: string }[] =>
      visibleEdges().map((edge) => ({ fromId: edge.from_id, toId: edge.to_id })),
  );

  const selectionCapabilities = createMemo(() =>
    computeSelectionCapabilities({
      ids: [...opts.selectedIds()],
      thoughtsById: thoughtsById(),
      thoughts: opts.thoughts(),
      edges: opts.edges(),
      collapsedRootIds: opts.collapsedRootIds(),
    }),
  );

  return {
    activeThoughts,
    archivedThoughts,
    foldState,
    visibleThoughts,
    fallbackPosById,
    visibleThoughtIds,
    fallbackPos,
    nodePosFor,
    placedSnapshot,
    thoughtsById,
    buildSummaries,
    threadSummaries,
    swarmSummaries,
    boardSwarmOverview,
    doneResult,
    nodeActivity,
    visibleEdges,
    edgeActivity,
    subtreeProgress,
    selectedThought,
    selectedThoughtJobs,
    selectedEdge,
    selectionCapabilities,
    sessionsForThought,
    isThoughtChatStreaming,
    featureRoots,
    ganttRootId,
    minimapNodes,
    minimapEdges,
  };
}
