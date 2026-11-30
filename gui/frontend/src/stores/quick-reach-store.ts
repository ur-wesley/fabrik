import { Events } from '@wailsio/runtime';
import { createEffect, createRoot, createSignal, onCleanup } from 'solid-js';
import { toast } from 'solid-sonner';
import { api, isWailsRuntime } from '../lib/api';
import {
  DEFAULT_QUICK_REACH_PREFS,
  toQuickReachKind,
  type LauncherProbeResult,
  type LauncherRunningProcess,
  type QuickReachGroup,
  type QuickReachGroupMode,
  type QuickReachItem,
  type QuickReachKind,
  type QuickReachPanelTab,
  type QuickReachPrefs,
  type QuickReachReorderMove,
  type QuickReachRun,
  type QuickReachScopeFilter,
  type QuickReachSortMode,
  type QuickReachStack,
  type QuickReachStackAction,
  type QuickReachTool,
  type QuickReachVariable,
} from '../types/quick-reach';
import {
  FABRIK_FOCUS_QUICK_REACH,
  filterByScope,
  normalizeProjectKey,
  nowISO,
  parseLiveLogEvent,
  sortQuickReachItems,
  type LiveLauncherLogLine,
} from './quick-reach-helpers';
import { createQuickReachIconCache } from './quick-reach-icon-cache';
import { createQuickReachStackActions } from './quick-reach-stack-actions';
import { HOME_EVENT_CHANGED } from '../types/home';

export {
  FABRIK_FOCUS_QUICK_REACH,
  filterByScope,
  normalizeProjectKey,
  sortQuickReachItems,
  type LiveLauncherLogLine,
};

function createQuickReachStoreInner() {
  const [loaded, setLoaded] = createSignal(false);
  const [loading, setLoading] = createSignal(false);
  const [groups, setGroups] = createSignal<readonly QuickReachGroup[]>([]);
  const [items, setItems] = createSignal<readonly QuickReachItem[]>([]);
  const [stacks, setStacks] = createSignal<readonly QuickReachStack[]>([]);
  const [actions, setActions] = createSignal<readonly QuickReachStackAction[]>([]);
  const [variables, setVariables] = createSignal<readonly QuickReachVariable[]>([]);
  const [tools, setTools] = createSignal<readonly QuickReachTool[]>([]);
  const [runs, setRuns] = createSignal<readonly QuickReachRun[]>([]);
  const [running, setRunning] = createSignal<readonly LauncherRunningProcess[]>([]);
  const [liveLogs, setLiveLogs] = createSignal<readonly LiveLauncherLogLine[]>([]);
  const [prefs, setPrefs] = createSignal<QuickReachPrefs>({ ...DEFAULT_QUICK_REACH_PREFS });
  const iconCache = createQuickReachIconCache();

  let splitSaveTimer: ReturnType<typeof setTimeout> | undefined;
  let prefsSeq = 0;
  let eventsBound = false;

  const refreshRunning = async (): Promise<void> => {
    const res = await api.qrListRunning();
    if (res.isOk()) {
      setRunning([...res.value]);
    }
  };

  const refreshRuns = async (stackId = ''): Promise<void> => {
    const res = await api.qrListRuns(stackId, 50);
    if (res.isOk()) {
      setRuns([...res.value]);
    }
  };

  const bindRuntimeEvents = (): void => {
    if (eventsBound || !isWailsRuntime()) {
      return;
    }
    eventsBound = true;
    Events.On('launcher:log', (ev) => {
      const payload: unknown = Array.isArray(ev.data) ? ev.data[0] : ev.data;
      const line = parseLiveLogEvent(payload);
      if (line !== null) {
        setLiveLogs((prev) => [...prev.slice(-1000), line]);
      }
    });
    Events.On('launcher:action-state', () => {
      void refreshRunning();
      void refreshRuns();
      setTimeout(() => {
        void refreshRunning();
      }, 900);
    });
    Events.On('quickreach:runs-changed', () => {
      void refreshRunning();
      void refreshRuns();
    });
    Events.On(HOME_EVENT_CHANGED, () => {
      void refresh();
    });
  };

  createEffect(() => {
    if (running().length === 0) {
      return;
    }
    const timer = setInterval(() => {
      void refreshRunning();
    }, 2500);
    onCleanup(() => {
      clearInterval(timer);
    });
  });

  const refresh = async (): Promise<void> => {
    bindRuntimeEvents();
    setLoading(true);
    try {
      const res = await api.qrGetState();
      if (res.isOk()) {
        const s = res.value;
        setGroups([...s.groups]);
        setItems([...s.items]);
        setStacks([...s.stacks]);
        setActions([...s.actions]);
        setVariables([...s.variables]);
        setTools([...s.tools]);
        setPrefs(s.prefs);
        setRuns([...s.runs]);
        setRunning([...s.running]);
        setLoaded(true);
        iconCache.resolveBatchForState(s.items, s.actions);
      }
    } finally {
      setLoading(false);
    }
  };

  const ensureLoaded = async (): Promise<void> => {
    if (!loaded() && !loading()) {
      await refresh();
    }
  };

  const commitPrefs = async (
    updater: (prev: QuickReachPrefs) => QuickReachPrefs,
  ): Promise<void> => {
    const seq = ++prefsSeq;
    const next = updater(prefs());
    setPrefs(next);
    const res = await api.qrSetPrefs(next);
    if (res.isOk() && seq === prefsSeq) {
      setPrefs(res.value);
    }
  };

  const setSidebarSplitSizes = (sizes: readonly number[]): void => {
    if (sizes.length !== 2) {
      return;
    }
    const a = Math.round(sizes[0] ?? 50);
    const b = Math.round(sizes[1] ?? 50);
    const prev = prefs().sidebar_split_ratio;
    if (prev[0] === a && prev[1] === b) {
      return;
    }
    setPrefs((p) => ({ ...p, sidebar_split_ratio: [a, b] }));
    if (splitSaveTimer !== undefined) {
      clearTimeout(splitSaveTimer);
    }
    splitSaveTimer = setTimeout(() => {
      void api.qrSetPrefs(prefs());
    }, 250);
  };

  const upsertGroup = async (
    input: Partial<QuickReachGroup> & { readonly name: string },
  ): Promise<QuickReachGroup | null> => {
    const now = nowISO();
    const existing = input.id !== undefined ? groups().find((g) => g.id === input.id) : undefined;
    const payload: QuickReachGroup = {
      id: existing?.id ?? input.id ?? '',
      name: input.name.trim(),
      icon: input.icon ?? existing?.icon ?? 'i-mdi-folder-outline',
      color: input.color ?? existing?.color ?? 'default',
      collapsed: input.collapsed ?? existing?.collapsed ?? false,
      sort_order: input.sort_order ?? existing?.sort_order ?? groups().length,
      project_key: input.project_key ?? existing?.project_key ?? '',
      created_at: existing?.created_at ?? now,
      updated_at: now,
    };
    const res = await api.qrUpsertGroup(payload);
    if (res.isErr()) {
      toast.error(res.error.message);
      return null;
    }
    const saved = res.value;
    setGroups((prev) => {
      const idx = prev.findIndex((g) => g.id === saved.id);
      if (idx >= 0) {
        const next = [...prev];
        next[idx] = saved;
        return next;
      }
      return [...prev, saved];
    });
    return saved;
  };

  const deleteGroup = async (groupId: string): Promise<void> => {
    const prevGroups = groups();
    const prevItems = items();
    const target = prevGroups.find((g) => g.id === groupId);
    setGroups((cur) => cur.filter((g) => g.id !== groupId));
    setItems((cur) => cur.map((it) => (it.group_id === groupId ? { ...it, group_id: '' } : it)));
    const res = await api.qrDeleteGroup(groupId);
    if (res.isErr()) {
      setGroups(prevGroups);
      setItems(prevItems);
      toast.error(res.error.message);
      return;
    }
    if (target !== undefined) {
      toast('Group removed', {
        description: `${target.name} (items moved to Ungrouped)`,
        action: {
          label: 'Undo',
          onClick: () => {
            void upsertGroup(target);
          },
        },
      });
    }
  };

  const reorderGroups = async (orderedIds: readonly string[]): Promise<void> => {
    const rank = new Map(orderedIds.map((id, i) => [id, i]));
    setGroups((prev) =>
      prev
        .map((g) => ({ ...g, sort_order: rank.get(g.id) ?? g.sort_order }))
        .toSorted((a, b) => a.sort_order - b.sort_order),
    );
    const res = await api.qrReorderGroups(orderedIds);
    if (res.isErr()) {
      toast.error(res.error.message);
    }
  };

  const upsertItem = async (
    input: Partial<QuickReachItem> & {
      readonly label: string;
      readonly kind: QuickReachKind;
      readonly target: string;
    },
  ): Promise<QuickReachItem | null> => {
    const now = nowISO();
    const existing = input.id !== undefined ? items().find((it) => it.id === input.id) : undefined;
    const payload: QuickReachItem = {
      id: existing?.id ?? input.id ?? '',
      label: input.label.trim(),
      kind: input.kind,
      target: input.target.trim(),
      args: input.args ?? existing?.args ?? '',
      working_dir: input.working_dir ?? existing?.working_dir ?? '',
      open_with: input.open_with ?? existing?.open_with ?? 'default',
      group_id: input.group_id ?? existing?.group_id ?? '',
      stack_id: input.stack_id ?? existing?.stack_id ?? '',
      project_key: input.project_key ?? existing?.project_key ?? '',
      icon: input.icon ?? existing?.icon ?? '',
      color: input.color ?? existing?.color ?? 'default',
      pinned_to_rail: input.pinned_to_rail ?? existing?.pinned_to_rail ?? false,
      sort_order: input.sort_order ?? existing?.sort_order ?? items().length,
      use_count: input.use_count ?? existing?.use_count ?? 0,
      last_used_at: input.last_used_at ?? existing?.last_used_at ?? '',
      created_at: existing?.created_at ?? now,
      updated_at: now,
    };
    const res = await api.qrUpsertItem(payload);
    if (res.isErr()) {
      toast.error(res.error.message);
      return null;
    }
    const saved = res.value;
    setItems((prev) => {
      const idx = prev.findIndex((it) => it.id === saved.id);
      if (idx >= 0) {
        const next = [...prev];
        next[idx] = saved;
        return next;
      }
      return [...prev, saved];
    });
    return saved;
  };

  const deleteItem = async (itemId: string): Promise<void> => {
    const snapshot = items().find((it) => it.id === itemId);
    if (snapshot === undefined) {
      return;
    }
    setItems((prev) => prev.filter((it) => it.id !== itemId));
    const res = await api.qrDeleteItem(itemId);
    if (res.isErr()) {
      setItems((prev) => [...prev, snapshot].toSorted((a, b) => a.sort_order - b.sort_order));
      toast.error(res.error.message);
      return;
    }
    toast('Shortcut removed', {
      description: snapshot.label,
      duration: 6000,
      action: {
        label: 'Undo',
        onClick: () => {
          void upsertItem(snapshot);
        },
      },
    });
  };

  const reorderItems = async (moves: readonly QuickReachReorderMove[]): Promise<void> => {
    const map = new Map(moves.map((m) => [m.id, m]));
    setItems((prev) =>
      prev
        .map((it) => {
          const mv = map.get(it.id);
          return mv === undefined
            ? it
            : { ...it, group_id: mv.group_id, sort_order: mv.sort_order };
        })
        .toSorted((a, b) => a.sort_order - b.sort_order),
    );
    const res = await api.qrReorderItems(moves);
    if (res.isErr()) {
      toast.error(res.error.message);
    }
  };

  const addPaths = async (
    rawPaths: readonly string[],
    opts: {
      readonly groupId?: string;
      readonly projectKey?: string;
      readonly pinnedToRail?: boolean;
    } = {},
  ): Promise<number> => {
    let added = 0;
    for (const raw of rawPaths) {
      const trimmed = raw.trim();
      if (trimmed === '') {
        continue;
      }
      if (/^https?:\/\//iu.test(trimmed) || /^mailto:/iu.test(trimmed)) {
        let label = trimmed;
        try {
          label = new URL(trimmed).hostname || trimmed;
        } catch {
          // keep trimmed
        }
        const saved = await upsertItem({
          label,
          kind: 'url',
          target: trimmed,
          group_id: opts.groupId ?? '',
          project_key: opts.projectKey ?? '',
          pinned_to_rail: opts.pinnedToRail === true,
        });
        if (saved !== null) {
          added += 1;
        }
        continue;
      }

      const probeRes = await api.qrProbePath(trimmed);
      const probe: LauncherProbeResult | null = probeRes.isOk() ? probeRes.value : null;
      const kind = toQuickReachKind(probe?.kind ?? 'file');
      const name =
        probe?.name && probe.name !== ''
          ? probe.name
          : (trimmed.replaceAll('\\', '/').split('/').at(-1) ?? trimmed);
      const saved = await upsertItem({
        label: name,
        kind,
        target: probe?.abs_path && probe.abs_path !== '' ? probe.abs_path : trimmed,
        group_id: opts.groupId ?? '',
        project_key: opts.projectKey ?? '',
        pinned_to_rail: opts.pinnedToRail === true,
      });
      if (saved !== null) {
        added += 1;
      }
    }
    return added;
  };

  const pickAndAddPaths = async (
    pickerKind: 'file' | 'dir',
    opts: { readonly groupId?: string; readonly projectKey?: string; readonly initialDir?: string },
  ): Promise<number> => {
    const res = await api.qrPickPaths(pickerKind, opts.initialDir ?? '');
    if (res.isErr()) {
      toast.error(res.error.message);
      return 0;
    }
    if (res.value.length === 0) {
      return 0;
    }
    return addPaths(res.value, opts);
  };

  const stackActions = createQuickReachStackActions({
    stacks,
    setStacks,
    actions,
    setActions,
    variables,
    setVariables,
    tools,
    setTools,
    items,
    setItems,
    prefs,
    setLiveLogs,
    refresh,
    refreshRunning,
    refreshRuns,
    upsertItem,
  });

  return {
    state: {
      loaded,
      loading,
      groups,
      items,
      stacks,
      actions,
      variables,
      tools,
      runs,
      running,
      liveLogs,
      prefs,
      iconDataUrls: iconCache.iconDataUrls,
    },
    actions: {
      refresh,
      ensureLoaded,
      refreshRunning,
      refreshRuns,
      requestIconResolution: iconCache.requestIconResolution,
      setSortMode: (sort_mode: QuickReachSortMode) =>
        void commitPrefs((prev) => ({ ...prev, sort_mode })),
      setGroupMode: (group_mode: QuickReachGroupMode) =>
        void commitPrefs((prev) => ({ ...prev, group_mode })),
      setScopeFilter: (scope_filter: QuickReachScopeFilter) =>
        void commitPrefs((prev) => ({ ...prev, scope_filter })),
      setPanelTab: (panel_tab: QuickReachPanelTab) =>
        void commitPrefs((prev) => ({ ...prev, panel_tab })),
      setDropCollapsed: (drop_collapsed: boolean) =>
        void commitPrefs((prev) => ({ ...prev, drop_collapsed })),
      setQuickReachCollapsed: (quick_reach_collapsed: boolean) =>
        void commitPrefs((prev) => ({ ...prev, quick_reach_collapsed })),
      setSidebarSplitSizes,
      setExtraPathDirs: (dirs: readonly string[]) =>
        void commitPrefs((prev) => ({ ...prev, extra_path_dirs: [...dirs] })),
      upsertGroup,
      toggleGroupCollapsed: (groupId: string) => {
        const grp = groups().find((g) => g.id === groupId);
        if (grp !== undefined) {
          void upsertGroup({ ...grp, collapsed: !grp.collapsed });
        }
      },
      deleteGroup,
      reorderGroups,
      upsertItem,
      deleteItem,
      reorderItems,
      markItemUsed: (itemId: string) => {
        const now = nowISO();
        setItems((prev) =>
          prev.map((it) =>
            it.id === itemId ? { ...it, use_count: it.use_count + 1, last_used_at: now } : it,
          ),
        );
      },
      addPaths,
      pickAndAddPaths,
      ...stackActions,
    },
  };
}

export type QuickReachStore = ReturnType<typeof createQuickReachStoreInner>;

let sharedQuickReachStore: QuickReachStore | null = null;
let sharedQuickReachDispose: (() => void) | null = null;

export function useQuickReachStore(): QuickReachStore {
  if (sharedQuickReachStore === null) {
    sharedQuickReachStore = createRoot((dispose) => {
      sharedQuickReachDispose = dispose;
      return createQuickReachStoreInner();
    });
  }
  return sharedQuickReachStore;
}

export function resetQuickReachStoreForTest(): void {
  sharedQuickReachDispose?.();
  sharedQuickReachDispose = null;
  sharedQuickReachStore = null;
}
