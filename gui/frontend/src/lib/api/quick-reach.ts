import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { QuickReachService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type {
  QuickReachItem as RawItem,
  QuickReachPrefs as RawPrefs,
  QuickReachRun as RawRun,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  DEFAULT_QUICK_REACH_PREFS,
  toQuickReachGroupMode,
  toQuickReachKind,
  toQuickReachPanelTab,
  toQuickReachScopeFilter,
  toQuickReachSortMode,
  type LauncherDiscoverResult,
  type LauncherLaunchResult,
  type LauncherProbeResult,
  type LauncherRunningProcess,
  type QuickReachBootstrap,
  type QuickReachCopyConflict,
  type QuickReachCopyResult,
  type QuickReachGroup,
  type QuickReachIconLookup,
  type QuickReachItem,
  type QuickReachLog,
  type QuickReachPrefs,
  type QuickReachReorderMove,
  type QuickReachRun,
  type QuickReachStack,
  type QuickReachStackAction,
  type QuickReachTool,
  type QuickReachVariable,
} from '../../types/quick-reach';
import { QUICK_REACH_MOCK_HANDLERS } from './mock/mock-quick-reach';
import { callResult, requireNonNull } from './runtime';

function normalizePrefs(raw: Partial<RawPrefs> | null | undefined): QuickReachPrefs {
  const ratio = raw?.sidebar_split_ratio;
  const splitRatio: readonly [number, number] =
    Array.isArray(ratio) &&
    ratio.length === 2 &&
    typeof ratio[0] === 'number' &&
    typeof ratio[1] === 'number'
      ? [ratio[0], ratio[1]]
      : DEFAULT_QUICK_REACH_PREFS.sidebar_split_ratio;

  return {
    sort_mode: toQuickReachSortMode(raw?.sort_mode),
    group_mode: toQuickReachGroupMode(raw?.group_mode),
    scope_filter: toQuickReachScopeFilter(raw?.scope_filter),
    panel_tab: toQuickReachPanelTab(raw?.panel_tab),
    drop_collapsed: raw?.drop_collapsed === true,
    quick_reach_collapsed: raw?.quick_reach_collapsed === true,
    sidebar_split_ratio: splitRatio,
    extra_path_dirs: raw?.extra_path_dirs ?? [],
    log_retention_days:
      typeof raw?.log_retention_days === 'number' && raw.log_retention_days > 0
        ? raw.log_retention_days
        : 14,
  };
}

function normalizeItem(raw: RawItem): QuickReachItem {
  return {
    ...raw,
    kind: toQuickReachKind(raw.kind),
  };
}

function normalizeRun(raw: RawRun): QuickReachRun {
  return {
    ...raw,
    exit_code: raw.exit_code ?? undefined,
  };
}

function toRawPrefs(p: QuickReachPrefs): RawPrefs {
  return {
    ...p,
    sidebar_split_ratio: [...p.sidebar_split_ratio],
    extra_path_dirs: [...p.extra_path_dirs],
  };
}

export const quickReachApi = {
  qrGetState(): ResultAsync<QuickReachBootstrap, Error> {
    return callResult<QuickReachBootstrap>(
      async () => {
        const res = requireNonNull(await QuickReachService.GetState(), 'QuickReach.GetState');
        return {
          groups: res.groups ?? [],
          items: (res.items ?? []).map(normalizeItem),
          stacks: res.stacks ?? [],
          actions: res.actions ?? [],
          variables: res.variables ?? [],
          tools: res.tools ?? [],
          prefs: normalizePrefs(res.prefs),
          runs: (res.runs ?? []).map(normalizeRun),
          running: (res.running ?? []).map((r) => ({ ...r, ports: r.ports ?? [] })),
        };
      },
      'QuickReach.GetState',
      QUICK_REACH_MOCK_HANDLERS.GetState,
    );
  },

  qrSetPrefs(prefs: QuickReachPrefs): ResultAsync<QuickReachPrefs, Error> {
    return callResult<QuickReachPrefs>(
      async () => normalizePrefs(await QuickReachService.SetPrefs(toRawPrefs(prefs))),
      'QuickReach.SetPrefs',
      () => QUICK_REACH_MOCK_HANDLERS.SetPrefs(prefs),
    );
  },

  qrPickPaths(kind: 'file' | 'dir', initialDir = ''): ResultAsync<readonly string[], Error> {
    return callResult<readonly string[]>(
      async () => (await QuickReachService.PickPaths(kind, initialDir)) ?? [],
      'QuickReach.PickPaths',
      QUICK_REACH_MOCK_HANDLERS.PickPaths,
    );
  },

  qrProbePath(rawPath: string): ResultAsync<LauncherProbeResult, Error> {
    return callResult<LauncherProbeResult>(
      async () =>
        requireNonNull(await QuickReachService.ProbePath(rawPath), 'QuickReach.ProbePath'),
      'QuickReach.ProbePath',
      () => QUICK_REACH_MOCK_HANDLERS.ProbePath(rawPath),
    );
  },

  qrDiscoverExecutable(
    command: string,
    workingDir = '',
    extraPaths: readonly string[] = [],
  ): ResultAsync<LauncherDiscoverResult, Error> {
    return callResult<LauncherDiscoverResult>(
      async () => {
        const res = await QuickReachService.DiscoverExecutable({
          command,
          working_dir: workingDir,
          extra_paths: [...extraPaths],
        });
        return {
          found: res.found,
          resolved_path: res.resolved_path,
          candidates_tried: res.candidates_tried ?? [],
          message: res.message,
        };
      },
      'QuickReach.DiscoverExecutable',
      () => QUICK_REACH_MOCK_HANDLERS.DiscoverExecutable(command),
    );
  },

  qrResolveIcons(
    repoPath: string,
    entries: readonly QuickReachIconLookup[],
  ): ResultAsync<Readonly<Record<string, string>>, Error> {
    return callResult<Readonly<Record<string, string>>>(
      async () => {
        const raw =
          (await QuickReachService.ResolveIcons({
            repo_path: repoPath,
            entries: entries.map((e) => ({
              key: e.key,
              kind: e.kind,
              target: e.target,
              working_dir: e.working_dir ?? '',
            })),
          })) ?? {};
        const cleaned: Record<string, string> = {};
        for (const [key, val] of Object.entries(raw)) {
          if (typeof val === 'string' && val !== '') {
            cleaned[key] = val;
          }
        }
        return cleaned;
      },
      'QuickReach.ResolveIcons',
      () => QUICK_REACH_MOCK_HANDLERS.ResolveIcons(entries),
    );
  },

  qrUpsertGroup(group: QuickReachGroup): ResultAsync<QuickReachGroup, Error> {
    return callResult<QuickReachGroup>(
      () => QuickReachService.UpsertGroup(group),
      'QuickReach.UpsertGroup',
      () => QUICK_REACH_MOCK_HANDLERS.UpsertGroup(group),
    );
  },

  qrDeleteGroup(groupID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.DeleteGroup(groupID),
      'QuickReach.DeleteGroup',
      () => QUICK_REACH_MOCK_HANDLERS.DeleteGroup(groupID),
    );
  },

  qrReorderGroups(orderedIDs: readonly string[]): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.ReorderGroups([...orderedIDs]),
      'QuickReach.ReorderGroups',
      () => QUICK_REACH_MOCK_HANDLERS.ReorderGroups(orderedIDs),
    );
  },

  qrUpsertItem(item: QuickReachItem): ResultAsync<QuickReachItem, Error> {
    return callResult<QuickReachItem>(
      async () => normalizeItem(await QuickReachService.UpsertItem(item)),
      'QuickReach.UpsertItem',
      () => QUICK_REACH_MOCK_HANDLERS.UpsertItem(item),
    );
  },

  qrDeleteItem(itemID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.DeleteItem(itemID),
      'QuickReach.DeleteItem',
      () => QUICK_REACH_MOCK_HANDLERS.DeleteItem(itemID),
    );
  },

  qrReorderItems(moves: readonly QuickReachReorderMove[]): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.ReorderItems(moves.map((m) => ({ ...m }))),
      'QuickReach.ReorderItems',
      () => QUICK_REACH_MOCK_HANDLERS.ReorderItems(moves),
    );
  },

  qrLaunchItem(input: {
    readonly itemId: string;
    readonly actionOverride?: string;
    readonly repoPath?: string;
    readonly editorPreset?: string;
    readonly customEditor?: string;
  }): ResultAsync<LauncherLaunchResult, Error> {
    return callResult<LauncherLaunchResult>(
      () =>
        QuickReachService.LaunchItem({
          item_id: input.itemId,
          action_override: input.actionOverride ?? '',
          repo_path: input.repoPath ?? '',
          editor_preset: input.editorPreset ?? '',
          custom_editor: input.customEditor ?? '',
        }),
      'QuickReach.LaunchItem',
      () => QUICK_REACH_MOCK_HANDLERS.LaunchItem(input.itemId),
    );
  },

  qrCopyToItemDir(input: {
    readonly itemId: string;
    readonly sources: readonly string[];
    readonly repoPath?: string;
    readonly conflict?: QuickReachCopyConflict;
  }): ResultAsync<QuickReachCopyResult, Error> {
    return callResult<QuickReachCopyResult>(
      async () => {
        const res = await QuickReachService.CopyToItemDir({
          item_id: input.itemId,
          sources: [...input.sources],
          repo_path: input.repoPath ?? '',
          conflict: input.conflict ?? 'ask',
        });
        return {
          target_dir: res.target_dir,
          copied: res.copied,
          skipped: res.skipped,
          failed: res.failed,
          conflicts: res.conflicts ?? [],
          entries: (res.entries ?? []).map((e) => ({
            source: e.source,
            destination: e.destination,
            status: e.status,
            error: e.error ?? undefined,
          })),
        };
      },
      'QuickReach.CopyToItemDir',
      () =>
        QUICK_REACH_MOCK_HANDLERS.CopyToItemDir({
          itemId: input.itemId,
          sources: input.sources,
          repoPath: input.repoPath ?? '',
          conflict: input.conflict ?? 'ask',
        }),
    );
  },

  qrUpsertStack(stack: QuickReachStack): ResultAsync<QuickReachStack, Error> {
    return callResult<QuickReachStack>(
      () => QuickReachService.UpsertStack(stack),
      'QuickReach.UpsertStack',
      () => QUICK_REACH_MOCK_HANDLERS.UpsertStack(stack),
    );
  },

  qrDuplicateStack(stackID: string): ResultAsync<QuickReachStack, Error> {
    return callResult<QuickReachStack>(
      () => QuickReachService.DuplicateStack(stackID),
      'QuickReach.DuplicateStack',
      () => QUICK_REACH_MOCK_HANDLERS.DuplicateStack(stackID),
    );
  },

  qrDeleteStack(stackID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.DeleteStack(stackID),
      'QuickReach.DeleteStack',
      () => QUICK_REACH_MOCK_HANDLERS.DeleteStack(stackID),
    );
  },

  qrUpsertStackAction(action: QuickReachStackAction): ResultAsync<QuickReachStackAction, Error> {
    return callResult<QuickReachStackAction>(
      () => QuickReachService.UpsertStackAction(action),
      'QuickReach.UpsertStackAction',
      () => QUICK_REACH_MOCK_HANDLERS.UpsertStackAction(action),
    );
  },

  qrDeleteStackAction(actionID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.DeleteStackAction(actionID),
      'QuickReach.DeleteStackAction',
      () => QUICK_REACH_MOCK_HANDLERS.DeleteStackAction(actionID),
    );
  },

  qrReorderStackActions(stackID: string, orderedIDs: readonly string[]): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.ReorderStackActions(stackID, [...orderedIDs]),
      'QuickReach.ReorderStackActions',
      () => QUICK_REACH_MOCK_HANDLERS.ReorderStackActions(stackID, orderedIDs),
    );
  },

  qrUpsertVariable(v: QuickReachVariable): ResultAsync<QuickReachVariable, Error> {
    return callResult<QuickReachVariable>(
      () => QuickReachService.UpsertVariable(v),
      'QuickReach.UpsertVariable',
      () => QUICK_REACH_MOCK_HANDLERS.UpsertVariable(v),
    );
  },

  qrDeleteVariable(id: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.DeleteVariable(id),
      'QuickReach.DeleteVariable',
      () => QUICK_REACH_MOCK_HANDLERS.DeleteVariable(id),
    );
  },

  qrUpsertTool(t: QuickReachTool): ResultAsync<QuickReachTool, Error> {
    return callResult<QuickReachTool>(
      () => QuickReachService.UpsertTool(t),
      'QuickReach.UpsertTool',
      () => QUICK_REACH_MOCK_HANDLERS.UpsertTool(t),
    );
  },

  qrDeleteTool(id: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.DeleteTool(id),
      'QuickReach.DeleteTool',
      () => QUICK_REACH_MOCK_HANDLERS.DeleteTool(id),
    );
  },

  qrLaunchStack(
    stackID: string,
    repoPath = '',
  ): ResultAsync<readonly LauncherLaunchResult[], Error> {
    return callResult<readonly LauncherLaunchResult[]>(
      async () => (await QuickReachService.LaunchStack(stackID, repoPath)) ?? [],
      'QuickReach.LaunchStack',
      () => QUICK_REACH_MOCK_HANDLERS.LaunchStack(stackID),
    );
  },

  qrLaunchStackAction(
    stackID: string,
    actionID: string,
    repoPath = '',
  ): ResultAsync<LauncherLaunchResult, Error> {
    return callResult<LauncherLaunchResult>(
      () => QuickReachService.LaunchStackAction(stackID, actionID, repoPath),
      'QuickReach.LaunchStackAction',
      () => QUICK_REACH_MOCK_HANDLERS.LaunchStackAction(stackID, actionID),
    );
  },

  qrStopStack(stackID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.StopStack(stackID),
      'QuickReach.StopStack',
      () => QUICK_REACH_MOCK_HANDLERS.StopStack(stackID),
    );
  },

  qrStopProcess(pid: number): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.StopProcess(pid),
      'QuickReach.StopProcess',
      () => QUICK_REACH_MOCK_HANDLERS.StopProcess(pid),
    );
  },

  qrListRunning(): ResultAsync<readonly LauncherRunningProcess[], Error> {
    return callResult<readonly LauncherRunningProcess[]>(
      async () =>
        ((await QuickReachService.ListRunning()) ?? []).map((r) => ({
          ...r,
          ports: r.ports ?? [],
        })),
      'QuickReach.ListRunning',
      QUICK_REACH_MOCK_HANDLERS.ListRunning,
    );
  },

  qrListRuns(stackID = '', limit = 50): ResultAsync<readonly QuickReachRun[], Error> {
    return callResult<readonly QuickReachRun[]>(
      async () => ((await QuickReachService.ListRuns(stackID, limit)) ?? []).map(normalizeRun),
      'QuickReach.ListRuns',
      () => QUICK_REACH_MOCK_HANDLERS.ListRuns(stackID),
    );
  },

  qrListLogs(runID = '', stackID = '', limit = 500): ResultAsync<readonly QuickReachLog[], Error> {
    return callResult<readonly QuickReachLog[]>(
      async () => (await QuickReachService.ListLogs(runID, stackID, limit)) ?? [],
      'QuickReach.ListLogs',
      () => QUICK_REACH_MOCK_HANDLERS.ListLogs(runID, stackID),
    );
  },

  qrClearRunHistory(stackID = ''): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.ClearRunHistory(stackID),
      'QuickReach.ClearRunHistory',
      () => QUICK_REACH_MOCK_HANDLERS.ClearRunHistory(stackID),
    );
  },

  qrExportBundle(stackID = ''): ResultAsync<string, Error> {
    return callResult<string>(
      () => QuickReachService.ExportBundle(stackID),
      'QuickReach.ExportBundle',
      () => QUICK_REACH_MOCK_HANDLERS.ExportBundle(stackID),
    );
  },

  qrImportBundle(rawJSON: string, targetProjectKey = ''): ResultAsync<void, Error> {
    return callResult<void>(
      () => QuickReachService.ImportBundle(rawJSON, targetProjectKey),
      'QuickReach.ImportBundle',
      () => QUICK_REACH_MOCK_HANDLERS.ImportBundle(rawJSON),
    );
  },
};
