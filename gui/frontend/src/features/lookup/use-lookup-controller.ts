import { createEffect, createMemo, createSignal, onCleanup, onMount } from 'solid-js';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { repoPathKey } from '../../lib/repo';
import { FABRIK_REPO_INITIALIZED } from '../../lib/repo-events';
import { withRouterSyncMuted } from '../../lib/router-sync-mute';
import { fabrikRouter } from '../../router';
import type {
  BuildCheckResult,
  BuildResult,
  C360Result,
  CompactNode,
  CypherResult,
  DetectChangesResult,
  EdgeTuple,
  GodsResult,
  ImpactResult,
  RenameResult,
  RepairResult,
  RouteMapResult,
  SmartGroup,
  TraceResult,
} from '../../types/graph';
import {
  GRAPH_BUDGET_DEFAULT,
  GRAPH_CYPHER_LIMIT_DEFAULT,
  GRAPH_NODES_DEFAULT,
  clampBudget,
  clampCypherLimit,
  clampDepth,
  clampNodes,
  clampTop,
} from '../../types/graph';
import { edgeDst, edgeSrc } from './lookup-columns';
import { createLookupMachines } from './lookup-machines';
import { staleCount } from './lookup-status';
import { useLookupOps } from './use-lookup-ops';

const GODS_TOP_DEFAULT = 20;

export type LookupTab = 'smart' | 'routes';

function initialGraphCanvas(): boolean {
  try {
    const search = fabrikRouter.state.location.search as { readonly graph?: unknown };
    if (search.graph === 'lists') {
      return false;
    }
  } catch {
    // Non-browser shell (tests).
  }
  return true;
}

/**
 * State machines, repo graph operations, derived canvas data, and handlers for LookupView.
 */
export function useLookupController() {
  const [state, actions] = useAppContext();
  const machines = createLookupMachines({
    onSnapshotError: (msg) => toast.error(`Snapshot failed: ${msg}`),
  });

  const status = () => machines.statusMachine.context().data;
  const statusLoading = () =>
    machines.statusMachine.status() === 'loading' ||
    machines.statusMachine.status() === 'revalidating';
  const statusError = () => machines.statusMachine.context().error;
  const smart = () => machines.smartMachine.context().data;
  const smartLoading = () =>
    machines.smartMachine.status() === 'debouncing' || machines.smartMachine.status() === 'loading';
  const smartError = () => machines.smartMachine.context().error;
  const c360Loading = () =>
    machines.inspectMachine.status() === 'loading' ||
    machines.inspectMachine.status() === 'revalidating';
  const snapshot = () => machines.snapshotMachine.context().data;
  const snapshotLoading = () =>
    machines.snapshotMachine.status() === 'loading' ||
    machines.snapshotMachine.status() === 'revalidating';
  const building = () =>
    machines.buildMachine.status() === 'loading' ||
    machines.buildMachine.status() === 'revalidating';

  const [budget, setBudget] = createSignal(GRAPH_BUDGET_DEFAULT);
  const [nodes, setNodes] = createSignal(GRAPH_NODES_DEFAULT);
  const [snip, setSnip] = createSignal(false);
  const [tab, setTab] = createSignal<LookupTab>('smart');
  const [anchor, setAnchor] = createSignal<string | null>(null);
  const [c360, setC360] = createSignal<C360Result | null>(null);
  const [impact, setImpact] = createSignal<ImpactResult | null>(null);
  const [impactDepth, setImpactDepth] = createSignal(3);
  const [trace, setTrace] = createSignal<TraceResult | null>(null);
  const [traceTo, setTraceTo] = createSignal('');
  const [traceVia, setTraceVia] = createSignal('');
  const [detect, setDetect] = createSignal<DetectChangesResult | null>(null);
  const [detectRef, setDetectRef] = createSignal('HEAD');
  const [gods, setGods] = createSignal<GodsResult | null>(null);
  const [godsTop, setGodsTop] = createSignal(GODS_TOP_DEFAULT);
  const [routes, setRoutes] = createSignal<RouteMapResult | null>(null);
  const [routeFramework, setRouteFramework] = createSignal('');
  const [rename, setRename] = createSignal<RenameResult | null>(null);
  const [renameIncludeGods, setRenameIncludeGods] = createSignal(false);
  const [cypher, setCypher] = createSignal<CypherResult | null>(null);
  const [cypherError, setCypherError] = createSignal<string | null>(null);
  const [cypherQuery, setCypherQuery] = createSignal('');
  const [cypherLimit, setCypherLimit] = createSignal(GRAPH_CYPHER_LIMIT_DEFAULT);
  const [buildInfo, setBuildInfo] = createSignal<BuildResult | null>(null);
  const [checkInfo, setCheckInfo] = createSignal<
    readonly [BuildCheckResult | null, boolean] | null
  >(null);
  const [repairInfo, setRepairInfo] = createSignal<RepairResult | null>(null);
  const [graphCanvas, setGraphCanvas] = createSignal(initialGraphCanvas());

  const busy = () =>
    statusLoading() || smartLoading() || c360Loading() || building() || snapshotLoading();
  const buildBusy = () => statusLoading() || building();
  const repo = () => state.currentRepo ?? '';
  const query = () => state.searchQuery.trim();

  const fetchStatus = async (r: string, fresh = true): Promise<void> => {
    machines.statusMachine.send({ type: 'LOAD', input: { repoPath: r, fresh } });
    await machines.statusMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  const runSmartImmediate = (r: string, q: string): void => {
    if (q === '') {
      machines.smartMachine.send({ type: 'CLEAR' });
      return;
    }
    machines.smartMachine.send({
      type: 'RUN_NOW',
      params: { repo: r, query: q, budget: budget(), nodes: nodes(), snip: snip() },
    });
  };

  const ops = useLookupOps({
    machines,
    repo,
    busy,
    buildBusy,
    budget,
    nodes,
    snip,
    anchor,
    traceTo,
    traceVia,
    detectRef,
    godsTop,
    routeFramework,
    renameIncludeGods,
    cypherQuery,
    cypherLimit,
    setTab,
    setAnchor,
    setC360,
    setImpact,
    setImpactDepth,
    setTrace,
    setTraceTo,
    setTraceVia,
    setDetect,
    setGods,
    setRoutes,
    setRename,
    setCypher,
    setCypherError,
    setBuildInfo,
    setCheckInfo,
    setRepairInfo,
    fetchStatus,
  });

  createEffect(() => {
    const r = repo();
    machines.resetAll();
    setTab('smart');
    setBuildInfo(null);
    setRepairInfo(null);
    ops.clearInspect();
    setCheckInfo(null);
    if (r !== '') {
      void fetchStatus(r, false);
    }
  });

  const handleRepoInitialized = (event: Event): void => {
    const detail: unknown = Reflect.get(event, 'detail');
    const r = repo();
    if (r === '') {
      return;
    }
    if (typeof detail === 'string' && detail !== '' && repoPathKey(detail) !== repoPathKey(r)) {
      return;
    }
    void fetchStatus(r);
  };

  onMount(() => {
    window.addEventListener(FABRIK_REPO_INITIALIZED, handleRepoInitialized);
    onCleanup(() => {
      window.removeEventListener(FABRIK_REPO_INITIALIZED, handleRepoInitialized);
    });
  });

  createEffect(() => {
    const q = query();
    const r = repo();
    if (r === '') {
      return;
    }
    if (q === '') {
      machines.smartMachine.send({ type: 'CLEAR' });
      return;
    }
    machines.smartMachine.send({
      type: 'SEARCH',
      params: { repo: r, query: q, budget: budget(), nodes: nodes(), snip: snip() },
    });
  });

  createEffect(() => {
    const symbolId = state.navTarget.symbolId;
    if (symbolId === null || symbolId === '') {
      return;
    }
    if (tab() !== 'smart') {
      setTab('smart');
    }
    ops.selectNode(symbolId);
  });

  const needsBuild = (): boolean => {
    const s = status();
    if (s === null) {
      return false;
    }
    return !s.indexed || s.needs_fresh === true || staleCount(s) > 0 || s.fts_ok === false;
  };

  const staleFiles = (): readonly string[] => checkInfo()?.[0]?.stale ?? [];
  const flatNodes = (): readonly CompactNode[] => smart()?.nodes ?? [];
  const flatEdges = (): readonly EdgeTuple[] => smart()?.edges ?? [];

  const canvasNodes = createMemo((): readonly CompactNode[] => {
    const snapNodes = snapshot()?.nodes ?? [];
    if (snapNodes.length > 0) {
      return snapNodes
        .filter((n) => n.kind !== 'file')
        .map((n) => ({ id: n.id, kind: n.kind, path: n.path ?? '', line: n.line ?? 0 }));
    }
    return smart()?.nodes ?? gods()?.nodes ?? [];
  });

  const canvasEdges = createMemo((): readonly EdgeTuple[] => {
    const snapEdges = snapshot()?.edges ?? [];
    if (snapEdges.length > 0) {
      return snapEdges.map((e) => [e.src, e.dst, e.kind] as EdgeTuple);
    }
    return smart()?.edges ?? gods()?.edges ?? [];
  });

  const layoutSeeds = createMemo(() => {
    const snap = snapshot();
    const map = new Map<
      string,
      { x: number; y: number; pr?: number; comm?: number; name?: string }
    >();
    for (const n of snap?.nodes ?? []) {
      map.set(n.id, { x: n.x, y: n.y, pr: n.pr, comm: n.comm, name: n.name });
    }
    return map;
  });

  const overlayHighlight = createMemo((): ReadonlySet<string> => {
    const ids = new Set<string>();
    for (const n of smart()?.nodes ?? []) {
      ids.add(n.id);
    }
    for (const n of gods()?.nodes ?? []) {
      ids.add(n.id);
    }
    for (const n of impact()?.nodes ?? []) {
      ids.add(n.id);
    }
    return ids;
  });

  const peerEdges = (match: (e: EdgeTuple) => boolean): readonly EdgeTuple[] => {
    const fromC360 = c360()?.edges ?? [];
    const all = fromC360.length > 0 ? fromC360 : flatEdges();
    return all.filter(match);
  };

  const outgoingEdges = (): readonly EdgeTuple[] => {
    const a = anchor();
    return a === null ? [] : peerEdges((e) => edgeSrc(e) === a);
  };

  const incomingEdges = (): readonly EdgeTuple[] => {
    const a = anchor();
    return a === null ? [] : peerEdges((e) => edgeDst(e) === a);
  };

  const selectedNode = (): CompactNode | null => {
    const a = anchor();
    if (a === null) {
      return null;
    }
    const fromSmart = flatNodes().find((n) => n.id === a) ?? null;
    if (fromSmart !== null) {
      return fromSmart;
    }
    const sym = c360()?.symbol;
    if (sym !== undefined && sym.id === a) {
      return { id: sym.id, kind: sym.kind, path: sym.path, line: sym.line, sig: sym.signature };
    }
    return { id: a, kind: 'symbol', path: '', line: 0 };
  };

  const syncGraphParam = (canvas: boolean): void => {
    try {
      // Muted: this is a bookkeeping param, so RouterLocationSync must not re-enter navigation.
      const pending = withRouterSyncMuted(() =>
        fabrikRouter.navigate({
          to: '/$screen',
          params: { screen: state.screen },
          replace: true,
          search: (prev) => ({ ...prev, graph: canvas ? 'canvas' : 'lists' }),
        }),
      );
      if (pending instanceof Promise) {
        pending.catch(() => {
          // Non-browser shell.
        });
      }
    } catch {
      // Non-browser shell.
    }
  };

  const smartGroups = (): readonly SmartGroup[] => smart()?.extra.groups ?? [];
  const trimmedBadge = (): boolean =>
    (smart()?.budget ?? c360()?.budget ?? impact()?.budget)?.trimmed === true;

  return {
    state,
    actions,
    status,
    statusLoading,
    statusError,
    smart,
    smartLoading,
    smartError,
    c360,
    c360Loading,
    snapshot,
    snapshotLoading,
    building,
    budget,
    nodes,
    snip,
    setSnip,
    tab,
    setTab,
    anchor,
    impact,
    impactDepth,
    trace,
    traceTo,
    setTraceTo,
    traceVia,
    setTraceVia,
    detect,
    detectRef,
    setDetectRef,
    gods,
    godsTop,
    routes,
    routeFramework,
    setRouteFramework,
    rename,
    renameIncludeGods,
    setRenameIncludeGods,
    cypher,
    cypherError,
    cypherQuery,
    setCypherQuery,
    cypherLimit,
    buildInfo,
    checkInfo,
    repairInfo,
    graphCanvas,
    busy,
    buildBusy,
    repo,
    query,
    ...ops,
    needsBuild,
    staleFiles,
    flatEdges,
    canvasNodes,
    canvasEdges,
    layoutSeeds,
    overlayHighlight,
    outgoingEdges,
    incomingEdges,
    selectedNode,
    smartGroups,
    smartStaleWarn: () => smart()?.extra.stale_warn,
    trimmedBadge,
    handleBudget: (b: number) => {
      setBudget(clampBudget(b));
      if (repo() !== '' && query() !== '') {
        runSmartImmediate(repo(), query());
      }
    },
    handleNodes: (n: number) => {
      setNodes(clampNodes(n));
      if (repo() !== '' && query() !== '') {
        runSmartImmediate(repo(), query());
      }
    },
    handleDepth: (d: number) => {
      const clamped = clampDepth(d);
      setImpactDepth(clamped);
      if (anchor() !== null) {
        ops.fetchImpact(clamped);
      }
    },
    handleGodsTop: (t: number) => setGodsTop(clampTop(t)),
    handleCypherLimit: (l: number) => setCypherLimit(clampCypherLimit(l)),
    handleRetrySmart: () => {
      if (repo() !== '' && query() !== '') {
        runSmartImmediate(repo(), query());
      }
    },
    handleRetryStatus: () => {
      if (repo() !== '') {
        void fetchStatus(repo());
      }
    },
    handleCanvasLists: () => {
      setGraphCanvas(false);
      syncGraphParam(false);
    },
    handleCanvasGraph: () => {
      setGraphCanvas(true);
      syncGraphParam(true);
    },
    handleContext: () => {
      const a = anchor();
      if (a !== null) {
        ops.selectNode(a);
      }
    },
  };
}

export type LookupController = ReturnType<typeof useLookupController>;
