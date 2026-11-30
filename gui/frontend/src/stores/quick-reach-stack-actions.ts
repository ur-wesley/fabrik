import type { Accessor, Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../lib/api';
import type {
  LauncherDiscoverResult,
  QuickReachItem,
  QuickReachKind,
  QuickReachLog,
  QuickReachPrefs,
  QuickReachStack,
  QuickReachStackAction,
  QuickReachTool,
  QuickReachVariable,
} from '../types/quick-reach';
import { nowISO, type LiveLauncherLogLine } from './quick-reach-helpers';

export interface StackActionsDeps {
  readonly stacks: Accessor<readonly QuickReachStack[]>;
  readonly setStacks: Setter<readonly QuickReachStack[]>;
  readonly actions: Accessor<readonly QuickReachStackAction[]>;
  readonly setActions: Setter<readonly QuickReachStackAction[]>;
  readonly variables: Accessor<readonly QuickReachVariable[]>;
  readonly setVariables: Setter<readonly QuickReachVariable[]>;
  readonly tools: Accessor<readonly QuickReachTool[]>;
  readonly setTools: Setter<readonly QuickReachTool[]>;
  readonly items: Accessor<readonly QuickReachItem[]>;
  readonly setItems: Setter<readonly QuickReachItem[]>;
  readonly prefs: Accessor<QuickReachPrefs>;
  readonly setLiveLogs: Setter<readonly LiveLauncherLogLine[]>;
  readonly refresh: () => Promise<void>;
  readonly refreshRunning: () => Promise<void>;
  readonly refreshRuns: (stackId?: string) => Promise<void>;
  readonly upsertItem: (
    input: Partial<QuickReachItem> & {
      readonly label: string;
      readonly kind: QuickReachKind;
      readonly target: string;
    },
  ) => Promise<QuickReachItem | null>;
}

export async function fetchQuickReachLogs(
  runId = '',
  stackId = '',
): Promise<readonly QuickReachLog[]> {
  const res = await api.qrListLogs(runId, stackId, 500);
  return res.isOk() ? res.value : [];
}

export async function exportQuickReachBundle(stackId = ''): Promise<string | null> {
  const res = await api.qrExportBundle(stackId);
  if (res.isErr()) {
    toast.error(res.error.message);
    return null;
  }
  return res.value;
}

export function createQuickReachStackActions(deps: StackActionsDeps) {
  const upsertStack = async (
    input: Partial<QuickReachStack> & { readonly name: string },
  ): Promise<QuickReachStack | null> => {
    const now = nowISO();
    const existing =
      input.id !== undefined ? deps.stacks().find((s) => s.id === input.id) : undefined;
    const payload: QuickReachStack = {
      id: existing?.id ?? input.id ?? '',
      name: input.name.trim(),
      description: input.description ?? existing?.description ?? '',
      icon: input.icon ?? existing?.icon ?? 'i-mdi-layers-outline',
      color: input.color ?? existing?.color ?? 'accent',
      project_key: input.project_key ?? existing?.project_key ?? '',
      sort_order: input.sort_order ?? existing?.sort_order ?? deps.stacks().length,
      created_at: existing?.created_at ?? now,
      updated_at: now,
    };
    const res = await api.qrUpsertStack(payload);
    if (res.isErr()) {
      toast.error(res.error.message);
      return null;
    }
    const saved = res.value;
    deps.setStacks((prev) => {
      const idx = prev.findIndex((s) => s.id === saved.id);
      if (idx >= 0) {
        const next = [...prev];
        next[idx] = saved;
        return next;
      }
      return [...prev, saved];
    });
    return saved;
  };

  const duplicateStack = async (stackId: string): Promise<QuickReachStack | null> => {
    const res = await api.qrDuplicateStack(stackId);
    if (res.isErr()) {
      toast.error(res.error.message);
      return null;
    }
    await deps.refresh();
    return res.value;
  };

  const deleteStack = async (stackId: string): Promise<void> => {
    const res = await api.qrDeleteStack(stackId);
    if (res.isErr()) {
      toast.error(res.error.message);
      return;
    }
    deps.setStacks((prev) => prev.filter((s) => s.id !== stackId));
    deps.setActions((prev) => prev.filter((a) => a.stack_id !== stackId));
    deps.setVariables((prev) => prev.filter((v) => v.stack_id !== stackId));
    deps.setItems((prev) => prev.filter((it) => it.stack_id !== stackId));
  };

  const upsertStackAction = async (
    input: Partial<QuickReachStackAction> & {
      readonly stack_id: string;
      readonly name: string;
      readonly action_type: string;
    },
  ): Promise<QuickReachStackAction | null> => {
    const now = nowISO();
    const existing =
      input.id !== undefined ? deps.actions().find((a) => a.id === input.id) : undefined;
    const count = deps.actions().filter((a) => a.stack_id === input.stack_id).length;
    const payload: QuickReachStackAction = {
      id: existing?.id ?? input.id ?? '',
      stack_id: input.stack_id,
      name: input.name.trim(),
      action_type: input.action_type,
      config_json: input.config_json ?? existing?.config_json ?? '{}',
      dependencies_json: input.dependencies_json ?? existing?.dependencies_json ?? '[]',
      timeout_seconds: input.timeout_seconds ?? existing?.timeout_seconds ?? 0,
      detached: input.detached ?? existing?.detached ?? true,
      track_process: input.track_process ?? existing?.track_process ?? false,
      auto_launch: input.auto_launch ?? existing?.auto_launch ?? true,
      os_overrides_json: input.os_overrides_json ?? existing?.os_overrides_json ?? '{}',
      sort_order: input.sort_order ?? existing?.sort_order ?? count,
      created_at: existing?.created_at ?? now,
      updated_at: now,
    };
    const res = await api.qrUpsertStackAction(payload);
    if (res.isErr()) {
      toast.error(res.error.message);
      return null;
    }
    const saved = res.value;
    deps.setActions((prev) => {
      const idx = prev.findIndex((a) => a.id === saved.id);
      if (idx >= 0) {
        const next = [...prev];
        next[idx] = saved;
        return next;
      }
      return [...prev, saved];
    });
    return saved;
  };

  const deleteStackAction = async (actionId: string): Promise<void> => {
    const res = await api.qrDeleteStackAction(actionId);
    if (res.isErr()) {
      toast.error(res.error.message);
      return;
    }
    deps.setActions((prev) => prev.filter((a) => a.id !== actionId));
  };

  const reorderStackActions = async (
    stackId: string,
    orderedIds: readonly string[],
  ): Promise<void> => {
    const rank = new Map(orderedIds.map((id, i) => [id, i]));
    deps.setActions((prev) =>
      prev
        .map((a) =>
          a.stack_id === stackId ? { ...a, sort_order: rank.get(a.id) ?? a.sort_order } : a,
        )
        .toSorted((a, b) => a.sort_order - b.sort_order),
    );
    const res = await api.qrReorderStackActions(stackId, orderedIds);
    if (res.isErr()) {
      toast.error(res.error.message);
    }
  };

  const upsertVariable = async (
    input: Partial<QuickReachVariable> & { readonly key: string; readonly value: string },
  ): Promise<QuickReachVariable | null> => {
    const now = nowISO();
    const existing =
      input.id !== undefined ? deps.variables().find((v) => v.id === input.id) : undefined;
    const payload: QuickReachVariable = {
      id: existing?.id ?? input.id ?? '',
      stack_id: input.stack_id ?? existing?.stack_id ?? '',
      key: input.key.trim(),
      value: input.value,
      is_secret: input.is_secret ?? existing?.is_secret ?? false,
      enabled: input.enabled ?? existing?.enabled ?? true,
      created_at: existing?.created_at ?? now,
      updated_at: now,
    };
    const res = await api.qrUpsertVariable(payload);
    if (res.isErr()) {
      toast.error(res.error.message);
      return null;
    }
    const saved = res.value;
    deps.setVariables((prev) => {
      const idx = prev.findIndex(
        (v) => v.id === saved.id || (v.stack_id === saved.stack_id && v.key === saved.key),
      );
      if (idx >= 0) {
        const next = [...prev];
        next[idx] = saved;
        return next;
      }
      return [...prev, saved];
    });
    return saved;
  };

  const deleteVariable = async (id: string): Promise<void> => {
    const res = await api.qrDeleteVariable(id);
    if (res.isErr()) {
      toast.error(res.error.message);
      return;
    }
    deps.setVariables((prev) => prev.filter((v) => v.id !== id));
  };

  const upsertTool = async (
    input: Partial<QuickReachTool> & { readonly name: string; readonly template: string },
  ): Promise<QuickReachTool | null> => {
    const now = nowISO();
    const existing =
      input.id !== undefined ? deps.tools().find((t) => t.id === input.id) : undefined;
    const payload: QuickReachTool = {
      id: existing?.id ?? input.id ?? '',
      name: input.name.trim(),
      description: input.description ?? existing?.description ?? '',
      icon: input.icon ?? existing?.icon ?? 'i-mdi-wrench-outline',
      enabled: input.enabled ?? existing?.enabled ?? true,
      tool_type: input.tool_type ?? existing?.tool_type ?? 'cli',
      template: input.template.trim(),
      placeholders_json: input.placeholders_json ?? existing?.placeholders_json ?? '[]',
      category: input.category ?? existing?.category ?? 'Custom',
      created_at: existing?.created_at ?? now,
      updated_at: now,
    };
    const res = await api.qrUpsertTool(payload);
    if (res.isErr()) {
      toast.error(res.error.message);
      return null;
    }
    const saved = res.value;
    deps.setTools((prev) => {
      const idx = prev.findIndex((t) => t.id === saved.id);
      if (idx >= 0) {
        const next = [...prev];
        next[idx] = saved;
        return next;
      }
      return [...prev, saved];
    });
    return saved;
  };

  const deleteTool = async (id: string): Promise<void> => {
    const res = await api.qrDeleteTool(id);
    if (res.isErr()) {
      toast.error(res.error.message);
      return;
    }
    deps.setTools((prev) => prev.filter((t) => t.id !== id));
  };

  const launchStack = async (stackId: string, repoPath: string | null): Promise<boolean> => {
    const res = await api.qrLaunchStack(stackId, repoPath ?? '');
    if (res.isErr()) {
      toast.error(res.error.message);
      return false;
    }
    const failed = res.value.filter((r) => !r.success);
    if (failed.length > 0) {
      toast.error(failed[0]?.message ?? 'One or more stack steps failed');
    } else {
      toast.success(
        `Launched stack (${res.value.length} step${res.value.length === 1 ? '' : 's'})`,
      );
    }
    void deps.refreshRunning();
    void deps.refreshRuns(stackId);
    return failed.length === 0;
  };

  const launchStackAction = async (
    stackId: string,
    actionId: string,
    repoPath: string | null,
  ): Promise<boolean> => {
    const res = await api.qrLaunchStackAction(stackId, actionId, repoPath ?? '');
    if (res.isErr()) {
      toast.error(res.error.message);
      return false;
    }
    if (!res.value.success) {
      toast.error(res.value.message || 'Action failed');
      return false;
    }
    toast.success(res.value.message || 'Action launched');
    void deps.refreshRunning();
    void deps.refreshRuns(stackId);
    return true;
  };

  const stopStack = async (stackId: string): Promise<void> => {
    const res = await api.qrStopStack(stackId);
    if (res.isErr()) {
      toast.error(res.error.message);
      return;
    }
    toast.message('Stopped stack processes');
    void deps.refreshRunning();
    void deps.refreshRuns(stackId);
  };

  const stopProcess = async (pid: number): Promise<void> => {
    const res = await api.qrStopProcess(pid);
    if (res.isErr()) {
      toast.error(res.error.message);
      return;
    }
    void deps.refreshRunning();
    void deps.refreshRuns();
  };

  const pinStackToShortcuts = async (stack: QuickReachStack): Promise<QuickReachItem | null> => {
    const existing = deps.items().find((it) => it.stack_id === stack.id);
    if (existing !== undefined) {
      return deps.upsertItem({ ...existing, pinned_to_rail: true });
    }
    return deps.upsertItem({
      label: stack.name,
      kind: 'stack',
      target: stack.id,
      stack_id: stack.id,
      project_key: stack.project_key,
      icon: stack.icon,
      color: stack.color,
      pinned_to_rail: true,
    });
  };

  const discoverExecutable = async (
    command: string,
    workingDir = '',
  ): Promise<LauncherDiscoverResult> => {
    const res = await api.qrDiscoverExecutable(command, workingDir, deps.prefs().extra_path_dirs);
    if (res.isOk()) {
      return res.value;
    }
    return { found: false, resolved_path: '', candidates_tried: [], message: res.error.message };
  };

  const clearRunHistory = async (stackId = ''): Promise<void> => {
    const res = await api.qrClearRunHistory(stackId);
    if (res.isErr()) {
      toast.error(res.error.message);
      return;
    }
    deps.setLiveLogs([]);
    await deps.refreshRuns();
  };

  const importBundle = async (rawJson: string, targetProjectKey = ''): Promise<boolean> => {
    const res = await api.qrImportBundle(rawJson, targetProjectKey);
    if (res.isErr()) {
      toast.error(res.error.message);
      return false;
    }
    await deps.refresh();
    toast.success('Quick Reach bundle imported');
    return true;
  };

  return {
    upsertStack,
    duplicateStack,
    deleteStack,
    upsertStackAction,
    deleteStackAction,
    reorderStackActions,
    upsertVariable,
    deleteVariable,
    upsertTool,
    deleteTool,
    launchStack,
    launchStackAction,
    stopStack,
    stopProcess,
    pinStackToShortcuts,
    discoverExecutable,
    fetchLogs: fetchQuickReachLogs,
    clearRunHistory,
    exportBundle: exportQuickReachBundle,
    importBundle,
  };
}
