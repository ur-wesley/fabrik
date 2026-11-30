import type { Accessor, Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import type {
  BuildCheckResult,
  BuildResult,
  C360Result,
  CypherResult,
  DetectChangesResult,
  GodsResult,
  ImpactResult,
  RenameResult,
  RepairResult,
  RouteMapResult,
  TraceResult,
} from '../../types/graph';
import { clampCypherLimit, clampDepth, clampTop } from '../../types/graph';
import type { createLookupMachines } from './lookup-machines';
import type { LookupTab } from './use-lookup-controller';

export interface UseLookupOpsOptions {
  readonly machines: ReturnType<typeof createLookupMachines>;
  readonly repo: () => string;
  readonly busy: () => boolean;
  readonly buildBusy: () => boolean;
  readonly budget: Accessor<number>;
  readonly nodes: Accessor<number>;
  readonly snip: Accessor<boolean>;
  readonly anchor: Accessor<string | null>;
  readonly traceTo: Accessor<string>;
  readonly traceVia: Accessor<string>;
  readonly detectRef: Accessor<string>;
  readonly godsTop: Accessor<number>;
  readonly routeFramework: Accessor<string>;
  readonly renameIncludeGods: Accessor<boolean>;
  readonly cypherQuery: Accessor<string>;
  readonly cypherLimit: Accessor<number>;
  readonly setTab: Setter<LookupTab>;
  readonly setAnchor: Setter<string | null>;
  readonly setC360: Setter<C360Result | null>;
  readonly setImpact: Setter<ImpactResult | null>;
  readonly setImpactDepth: Setter<number>;
  readonly setTrace: Setter<TraceResult | null>;
  readonly setTraceTo: Setter<string>;
  readonly setTraceVia: Setter<string>;
  readonly setDetect: Setter<DetectChangesResult | null>;
  readonly setGods: Setter<GodsResult | null>;
  readonly setRoutes: Setter<RouteMapResult | null>;
  readonly setRename: Setter<RenameResult | null>;
  readonly setCypher: Setter<CypherResult | null>;
  readonly setCypherError: Setter<string | null>;
  readonly setBuildInfo: Setter<BuildResult | null>;
  readonly setCheckInfo: Setter<readonly [BuildCheckResult | null, boolean] | null>;
  readonly setRepairInfo: Setter<RepairResult | null>;
  readonly fetchStatus: (r: string) => Promise<void>;
}

/**
 * Build, check, repair-FTS, and graph inspection actions for LookupView.
 */
export function useLookupOps(opts: UseLookupOpsOptions) {
  const runInspect = (task: (signal: AbortSignal) => Promise<void>): void => {
    opts.machines.inspectMachine.send({ type: 'LOAD', input: task });
  };

  const handleBuild = (fresh: boolean): void => {
    const r = opts.repo();
    if (r === '' || opts.buildBusy()) {
      return;
    }
    opts.machines.buildMachine.send({
      type: 'LOAD',
      input: async (signal) => {
        const res = await api.buildGraph(r, fresh, 0);
        if (signal.aborted) {
          return;
        }
        if (res.isOk()) {
          opts.setBuildInfo(res.value);
          toast.success(fresh ? 'Code graph rebuilt' : 'Code graph indexed');
          await opts.fetchStatus(r);
        } else {
          toast.error(`Build failed: ${res.error.message}`);
        }
      },
    });
  };

  const handleCheck = (): void => {
    const r = opts.repo();
    if (r === '' || opts.buildBusy()) {
      return;
    }
    opts.machines.buildMachine.send({
      type: 'LOAD',
      input: async (signal) => {
        const res = await api.graphBuildCheck(r);
        if (signal.aborted) {
          return;
        }
        if (res.isOk()) {
          opts.setCheckInfo(res.value);
          const [payload, stale] = res.value;
          toast[stale ? 'warning' : 'success'](
            stale ? `Graph stale: ${payload?.stale_files ?? 0} files` : 'Graph fresh',
          );
          await opts.fetchStatus(r);
        } else {
          toast.error(`Check failed: ${res.error.message}`);
        }
      },
    });
  };

  const handleRepair = (): void => {
    const r = opts.repo();
    if (r === '' || opts.buildBusy()) {
      return;
    }
    opts.machines.buildMachine.send({
      type: 'LOAD',
      input: async (signal) => {
        const res = await api.repairFTS(r);
        if (signal.aborted) {
          return;
        }
        if (res.isOk()) {
          opts.setRepairInfo(res.value);
          toast.success(
            res.value.repaired ? `FTS repaired: ${res.value.fts_rows} rows` : 'FTS already healthy',
          );
          await opts.fetchStatus(r);
        } else {
          toast.error(`Repair failed: ${res.error.message}`);
        }
      },
    });
  };

  const selectNode = (id: string): void => {
    opts.setAnchor(id);
    const r = opts.repo();
    if (r === '') {
      return;
    }
    const curBudget = opts.budget();
    const curNodes = opts.nodes();
    const curSnip = opts.snip();
    runInspect(async (signal) => {
      const res = await api.graphContext360(r, id, {
        budget: curBudget,
        nodes: curNodes,
        snip: curSnip,
      });
      if (!signal.aborted) {
        if (res.isOk()) {
          opts.setC360(res.value);
        } else {
          toast.error(`context360 failed: ${res.error.message}`);
        }
      }
    });
  };

  const fetchImpact = (depth: number): void => {
    const a = opts.anchor();
    const r = opts.repo();
    if (a === null || r === '' || opts.busy()) {
      return;
    }
    const clamped = clampDepth(depth);
    opts.setImpactDepth(clamped);
    const curBudget = opts.budget();
    const curNodes = opts.nodes();
    runInspect(async (signal) => {
      const res = await api.graphImpact(r, a, {
        depth: clamped,
        budget: curBudget,
        nodes: curNodes,
      });
      if (!signal.aborted) {
        if (res.isOk()) {
          opts.setImpact(res.value);
        } else {
          toast.error(`impact failed: ${res.error.message}`);
        }
      }
    });
  };

  const fetchTrace = (): void => {
    const a = opts.anchor();
    const r = opts.repo();
    const to = opts.traceTo().trim();
    if (a === null || to === '' || r === '' || opts.busy()) {
      return;
    }
    const via = opts.traceVia().trim();
    const curBudget = opts.budget();
    const curNodes = opts.nodes();
    runInspect(async (signal) => {
      const res = await api.graphTrace(r, a, to, { via, budget: curBudget, nodes: curNodes });
      if (!signal.aborted) {
        if (res.isOk()) {
          opts.setTrace(res.value);
        } else {
          toast.error(`trace failed: ${res.error.message}`);
        }
      }
    });
  };

  const fetchDetect = (): void => {
    const r = opts.repo();
    if (r === '' || opts.busy()) {
      return;
    }
    const ref = opts.detectRef().trim() || 'HEAD';
    const curBudget = opts.budget();
    const curNodes = opts.nodes();
    runInspect(async (signal) => {
      const res = await api.graphDetectChanges(r, ref, curBudget, curNodes);
      if (!signal.aborted) {
        if (res.isOk()) {
          opts.setDetect(res.value);
        } else {
          toast.error(`detect failed: ${res.error.message}`);
        }
      }
    });
  };

  const fetchGods = (): void => {
    const r = opts.repo();
    if (r === '' || opts.busy()) {
      return;
    }
    const top = clampTop(opts.godsTop());
    const curBudget = opts.budget();
    const curNodes = opts.nodes();
    runInspect(async (signal) => {
      const res = await api.graphGodNodes(r, top, curBudget, curNodes);
      if (!signal.aborted) {
        if (res.isOk()) {
          opts.setGods(res.value);
        } else {
          toast.error(`god-nodes failed: ${res.error.message}`);
        }
      }
    });
  };

  const fetchRoutes = (): void => {
    const r = opts.repo();
    if (r === '' || opts.busy()) {
      return;
    }
    const fw = opts.routeFramework().trim();
    const curBudget = opts.budget();
    const curNodes = opts.nodes();
    runInspect(async (signal) => {
      const res = await api.graphRouteMap(r, fw, curBudget, curNodes);
      if (!signal.aborted) {
        if (res.isOk()) {
          opts.setRoutes(res.value);
          opts.setTab('routes');
        } else {
          toast.error(`route-map failed: ${res.error.message}`);
        }
      }
    });
  };

  const fetchRename = (): void => {
    const a = opts.anchor();
    const r = opts.repo();
    if (a === null || r === '' || opts.busy()) {
      return;
    }
    const includeGods = opts.renameIncludeGods();
    const curBudget = opts.budget();
    const curNodes = opts.nodes();
    runInspect(async (signal) => {
      const res = await api.graphRename(r, a, includeGods, { budget: curBudget, nodes: curNodes });
      if (signal.aborted) {
        return;
      }
      if (res.isOk()) {
        opts.setRename(res.value);
        if ((res.value.extra.refused ?? '') !== '') {
          toast.warning(`rename refused: ${res.value.extra.refused ?? ''}`);
        } else {
          toast.success(`rename dry-run: ${res.value.extra.occurrences.length} occurrences`);
        }
      } else {
        toast.error(`rename failed: ${res.error.message}`);
      }
    });
  };

  const fetchCypher = (): void => {
    const r = opts.repo();
    const q = opts.cypherQuery().trim();
    if (r === '' || q === '' || opts.busy()) {
      return;
    }
    opts.setCypherError(null);
    const limit = clampCypherLimit(opts.cypherLimit());
    const curBudget = opts.budget();
    const curNodes = opts.nodes();
    runInspect(async (signal) => {
      const res = await api.graphCypher(r, q, { limit, budget: curBudget, nodes: curNodes });
      if (!signal.aborted) {
        if (res.isOk()) {
          opts.setCypher(res.value);
        } else {
          opts.setCypherError(res.error.message);
        }
      }
    });
  };

  const clearInspect = (): void => {
    opts.setAnchor(null);
    opts.setC360(null);
    opts.setImpact(null);
    opts.setTrace(null);
    opts.setTraceTo('');
    opts.setTraceVia('');
    opts.setDetect(null);
    opts.setGods(null);
    opts.setRoutes(null);
    opts.setRename(null);
    opts.setCypher(null);
    opts.setCypherError(null);
  };

  return {
    handleBuild,
    handleCheck,
    handleRepair,
    selectNode,
    fetchImpact,
    fetchTrace,
    fetchDetect,
    fetchGods,
    fetchRoutes,
    fetchRename,
    fetchCypher,
    clearInspect,
  };
}
