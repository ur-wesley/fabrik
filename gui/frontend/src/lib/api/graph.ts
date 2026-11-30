import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { GraphService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import {
  GRAPH_BUDGET_DEFAULT,
  GRAPH_NODES_DEFAULT,
  type BuildCheckResult,
  type BuildResult,
  type C360Result,
  type CypherResult,
  type DetectChangesResult,
  type GodsResult,
  type GraphStatus,
  type ImpactResult,
  type RenameResult,
  type RepairResult,
  type RouteMapResult,
  type SmartResult,
  type SnapshotResult,
  type TraceResult,
} from '../../types/graph';
import {
  normalizeBuildCheckTuple,
  normalizeBuildResult,
  normalizeC360Result,
  normalizeCypherResult,
  normalizeDetectChangesResult,
  normalizeGodsResult,
  normalizeImpactResult,
  normalizeRenameResult,
  normalizeRouteMapResult,
  normalizeSmartResult,
  normalizeTraceResult,
} from './graph-normalizers';
import { GRAPH_MOCK_HANDLERS } from './mock/mock-graph';
import { callResult, requireNonNull } from './runtime';

export interface GraphBudgetOptions {
  readonly budget?: number;
  readonly nodes?: number;
  readonly snip?: boolean;
}

export const graphApi = {
  getGraphStatus(repo: string): ResultAsync<GraphStatus, Error> {
    return callResult<GraphStatus>(
      async () => requireNonNull(await GraphService.Status(repo), 'GetGraphStatus'),
      'GetGraphStatus',
      GRAPH_MOCK_HANDLERS.GetGraphStatus,
    );
  },

  buildGraph(repo: string, fresh = false, jobs = 0): ResultAsync<BuildResult, Error> {
    return callResult<BuildResult>(
      async () =>
        normalizeBuildResult(
          requireNonNull(await GraphService.Build(repo, fresh, jobs), 'BuildGraph'),
        ),
      'BuildGraph',
      GRAPH_MOCK_HANDLERS.BuildGraph,
    );
  },

  graphBuildCheck(repo: string): ResultAsync<readonly [BuildCheckResult | null, boolean], Error> {
    return callResult<readonly [BuildCheckResult | null, boolean]>(
      async () => normalizeBuildCheckTuple(await GraphService.BuildCheck(repo)),
      'GraphBuildCheck',
      GRAPH_MOCK_HANDLERS.GraphBuildCheck,
    );
  },

  repairFTS(repo: string): ResultAsync<RepairResult, Error> {
    return callResult<RepairResult>(
      async () => requireNonNull(await GraphService.RepairFTS(repo), 'RepairFTS'),
      'RepairFTS',
      GRAPH_MOCK_HANDLERS.RepairFTS,
    );
  },

  graphSmart(
    repo: string,
    question: string,
    opts?: GraphBudgetOptions,
  ): ResultAsync<SmartResult, Error> {
    const budget = opts?.budget ?? GRAPH_BUDGET_DEFAULT;
    const nodes = opts?.nodes ?? GRAPH_NODES_DEFAULT;
    const snip = opts?.snip ?? false;
    return callResult<SmartResult>(
      async () =>
        normalizeSmartResult(
          requireNonNull(
            await GraphService.Smart(repo, question, budget, nodes, snip),
            'GraphSmart',
          ),
        ),
      'GraphSmart',
      () => GRAPH_MOCK_HANDLERS.GraphSmart([repo, question, budget, nodes, snip]),
    );
  },

  graphContext360(
    repo: string,
    symbol: string,
    opts?: GraphBudgetOptions,
  ): ResultAsync<C360Result, Error> {
    const budget = opts?.budget ?? GRAPH_BUDGET_DEFAULT;
    const nodes = opts?.nodes ?? GRAPH_NODES_DEFAULT;
    const snip = opts?.snip ?? false;
    return callResult<C360Result>(
      async () =>
        normalizeC360Result(
          requireNonNull(
            await GraphService.Context360(repo, symbol, budget, nodes, snip),
            'GraphContext360',
          ),
        ),
      'GraphContext360',
    );
  },

  graphImpact(
    repo: string,
    symbol: string,
    opts?: GraphBudgetOptions & { readonly depth?: number },
  ): ResultAsync<ImpactResult, Error> {
    const depth = opts?.depth ?? 3;
    const budget = opts?.budget ?? GRAPH_BUDGET_DEFAULT;
    const nodes = opts?.nodes ?? GRAPH_NODES_DEFAULT;
    return callResult<ImpactResult>(
      async () =>
        normalizeImpactResult(
          requireNonNull(
            await GraphService.Impact(repo, symbol, depth, budget, nodes),
            'GraphImpact',
          ),
        ),
      'GraphImpact',
    );
  },

  graphTrace(
    repo: string,
    from: string,
    to: string,
    opts?: GraphBudgetOptions & { readonly via?: string },
  ): ResultAsync<TraceResult, Error> {
    const via = opts?.via ?? '';
    const budget = opts?.budget ?? GRAPH_BUDGET_DEFAULT;
    const nodes = opts?.nodes ?? GRAPH_NODES_DEFAULT;
    return callResult<TraceResult>(
      async () =>
        normalizeTraceResult(
          requireNonNull(
            await GraphService.Trace(repo, from, to, via, budget, nodes),
            'GraphTrace',
          ),
        ),
      'GraphTrace',
    );
  },

  graphDetectChanges(
    repo: string,
    ref = 'HEAD',
    budget = GRAPH_BUDGET_DEFAULT,
    nodes = GRAPH_NODES_DEFAULT,
  ): ResultAsync<DetectChangesResult, Error> {
    return callResult<DetectChangesResult>(
      async () =>
        normalizeDetectChangesResult(
          requireNonNull(
            await GraphService.DetectChanges(repo, ref, budget, nodes),
            'GraphDetectChanges',
          ),
        ),
      'GraphDetectChanges',
    );
  },

  graphGodNodes(
    repo: string,
    top = 20,
    budget = GRAPH_BUDGET_DEFAULT,
    nodes = GRAPH_NODES_DEFAULT,
  ): ResultAsync<GodsResult, Error> {
    return callResult<GodsResult>(
      async () =>
        normalizeGodsResult(
          requireNonNull(await GraphService.GodNodes(repo, top, budget, nodes), 'GraphGodNodes'),
        ),
      'GraphGodNodes',
    );
  },

  graphSnapshot(repo: string, includeExternal = false): ResultAsync<SnapshotResult, Error> {
    return callResult<SnapshotResult>(
      async () =>
        requireNonNull(await GraphService.Snapshot(repo, includeExternal), 'GraphSnapshot'),
      'GraphSnapshot',
      GRAPH_MOCK_HANDLERS.GraphSnapshot,
    );
  },

  graphRouteMap(
    repo: string,
    framework: string,
    budget = GRAPH_BUDGET_DEFAULT,
    nodes = GRAPH_NODES_DEFAULT,
  ): ResultAsync<RouteMapResult, Error> {
    return callResult<RouteMapResult>(
      async () =>
        normalizeRouteMapResult(
          requireNonNull(
            await GraphService.RouteMap(repo, framework, budget, nodes),
            'GraphRouteMap',
          ),
        ),
      'GraphRouteMap',
    );
  },

  graphRename(
    repo: string,
    symbol: string,
    includeGods: boolean,
    opts?: GraphBudgetOptions,
  ): ResultAsync<RenameResult, Error> {
    const budget = opts?.budget ?? GRAPH_BUDGET_DEFAULT;
    const nodes = opts?.nodes ?? GRAPH_NODES_DEFAULT;
    return callResult<RenameResult>(
      async () =>
        normalizeRenameResult(
          requireNonNull(
            await GraphService.Rename(repo, symbol, includeGods, budget, nodes),
            'GraphRename',
          ),
        ),
      'GraphRename',
    );
  },

  graphCypher(
    repo: string,
    query: string,
    opts?: GraphBudgetOptions & { readonly limit?: number },
  ): ResultAsync<CypherResult, Error> {
    const limit = opts?.limit ?? 50;
    const budget = opts?.budget ?? GRAPH_BUDGET_DEFAULT;
    const nodes = opts?.nodes ?? GRAPH_NODES_DEFAULT;
    return callResult<CypherResult>(
      async () =>
        normalizeCypherResult(
          requireNonNull(
            await GraphService.Cypher(repo, query, limit, budget, nodes),
            'GraphCypher',
          ),
        ),
      'GraphCypher',
    );
  },
};
