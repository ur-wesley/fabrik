import {
  QuickReachExportBundleSchema,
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
} from '../../../types/quick-reach';
import { createInitialMockDB, type MockQuickReachDB, nowISO } from './mock-quick-reach-seed';

let db: MockQuickReachDB = createInitialMockDB();
let mockResolvedIcons: Record<string, string> = {};
let mockCopyCalls: {
  readonly itemId: string;
  readonly sources: readonly string[];
  readonly repoPath: string;
  readonly conflict: QuickReachCopyConflict;
}[] = [];
let mockConflictNames: readonly string[] = [];

export function resetMockQuickReachDB(): void {
  db = createInitialMockDB();
  mockResolvedIcons = {};
  mockCopyCalls = [];
  mockConflictNames = [];
}

export function setMockCopyConflictsForTest(conflicts: readonly string[]): void {
  mockConflictNames = [...conflicts];
}

export function getMockCopyCallsForTest() {
  return [...mockCopyCalls];
}

export function setMockResolvedIconsForTest(icons: Readonly<Record<string, string>>): void {
  mockResolvedIcons = { ...icons };
}

export function pushMockLogForTest(entry: Omit<QuickReachLog, 'id'>): void {
  db.logs.push({ id: db.logs.length + 1, ...entry });
}

export function setMockRunningForTest(running: readonly LauncherRunningProcess[]): void {
  db.running = [...running];
}

function nextMockId(prefix: string): string {
  db.seq += 1;
  return `${prefix}-mock-${db.seq}`;
}

export const QUICK_REACH_MOCK_HANDLERS = {
  GetState: (): QuickReachBootstrap => ({
    groups: [...db.groups],
    items: [...db.items],
    stacks: [...db.stacks],
    actions: [...db.actions],
    variables: [...db.variables],
    tools: [...db.tools],
    prefs: { ...db.prefs },
    runs: [...db.runs],
    running: [...db.running],
  }),

  SetPrefs: (prefs: QuickReachPrefs): QuickReachPrefs => {
    db.prefs = { ...prefs };
    return { ...db.prefs };
  },

  PickPaths: (): string[] => [],

  ProbePath: (rawPath: string): LauncherProbeResult => {
    const clean = rawPath.trim();
    const parts = clean.replaceAll('\\', '/').split('/');
    const name = parts.at(-1) ?? clean;
    const dot = name.lastIndexOf('.');
    const ext = dot > 0 ? name.slice(dot).toLowerCase() : '';
    let kind = 'file';
    let isExec = false;
    if (ext === '') {
      kind = 'dir';
    } else if (['.exe', '.bat', '.cmd', '.ps1', '.sh'].includes(ext)) {
      kind = 'binary';
      isExec = true;
    } else if (['.png', '.jpg', '.jpeg', '.webp', '.gif', '.svg'].includes(ext)) {
      kind = 'image';
    }
    return {
      exists: true,
      is_dir: kind === 'dir',
      is_executable: isExec,
      kind,
      name,
      abs_path: clean,
      ext,
      mime_type: kind === 'image' ? 'image/png' : 'text/plain',
    };
  },

  DiscoverExecutable: (command: string): LauncherDiscoverResult => ({
    found: command.trim() !== '',
    resolved_path: command.trim(),
    candidates_tried: command.trim() === '' ? [] : [command.trim()],
    message: command.trim() === '' ? 'Command is empty' : `Mock found: ${command.trim()}`,
  }),

  ResolveIcons: (entries: readonly QuickReachIconLookup[]): Readonly<Record<string, string>> => {
    const out: Record<string, string> = {};
    for (const entry of entries) {
      const hit = mockResolvedIcons[entry.key];
      if (hit !== undefined && hit !== '') {
        out[entry.key] = hit;
      }
    }
    return out;
  },

  UpsertGroup: (group: QuickReachGroup): QuickReachGroup => {
    const now = nowISO();
    const saved: QuickReachGroup = {
      ...group,
      id: group.id === '' ? nextMockId('qrg') : group.id,
      created_at: group.created_at === '' ? now : group.created_at,
      updated_at: now,
    };
    const idx = db.groups.findIndex((g) => g.id === saved.id);
    if (idx >= 0) {
      db.groups[idx] = saved;
    } else {
      db.groups.push(saved);
    }
    return saved;
  },

  DeleteGroup: (groupID: string): void => {
    db.items = db.items.map((it) => (it.group_id === groupID ? { ...it, group_id: '' } : it));
    db.groups = db.groups.filter((g) => g.id !== groupID);
  },

  ReorderGroups: (orderedIDs: readonly string[]): void => {
    const rank = new Map(orderedIDs.map((id, i) => [id, i]));
    db.groups = db.groups
      .map((g) => ({ ...g, sort_order: rank.get(g.id) ?? g.sort_order }))
      .toSorted((a, b) => a.sort_order - b.sort_order);
  },

  UpsertItem: (item: QuickReachItem): QuickReachItem => {
    const now = nowISO();
    const saved: QuickReachItem = {
      ...item,
      id: item.id === '' ? nextMockId('qri') : item.id,
      created_at: item.created_at === '' ? now : item.created_at,
      updated_at: now,
    };
    const idx = db.items.findIndex((it) => it.id === saved.id);
    if (idx >= 0) {
      db.items[idx] = saved;
    } else {
      db.items.push(saved);
    }
    return saved;
  },

  DeleteItem: (itemID: string): void => {
    db.items = db.items.filter((it) => it.id !== itemID);
  },

  ReorderItems: (moves: readonly QuickReachReorderMove[]): void => {
    const map = new Map(moves.map((m) => [m.id, m]));
    db.items = db.items
      .map((it) => {
        const mv = map.get(it.id);
        return mv === undefined ? it : { ...it, group_id: mv.group_id, sort_order: mv.sort_order };
      })
      .toSorted((a, b) => a.sort_order - b.sort_order);
  },

  LaunchItem: (itemID: string): LauncherLaunchResult => {
    const idx = db.items.findIndex((it) => it.id === itemID);
    const existing = idx >= 0 ? db.items[idx] : undefined;
    if (existing === undefined) {
      return { success: false, message: 'Item not found' };
    }
    db.items[idx] = {
      ...existing,
      use_count: existing.use_count + 1,
      last_used_at: nowISO(),
    };
    return { success: true, message: `Mock launched ${existing.label}` };
  },

  CopyToItemDir: (input: {
    readonly itemId: string;
    readonly sources: readonly string[];
    readonly repoPath: string;
    readonly conflict: QuickReachCopyConflict;
  }): QuickReachCopyResult => {
    const item = db.items.find((it) => it.id === input.itemId);
    if (item === undefined) {
      throw new Error(`Quick Reach item ${input.itemId} not found`);
    }
    if (item.kind !== 'dir') {
      throw new Error(`Quick Reach item ${item.label} is not a directory`);
    }
    mockCopyCalls.push({
      itemId: input.itemId,
      sources: [...input.sources],
      repoPath: input.repoPath,
      conflict: input.conflict,
    });
    if (input.conflict === 'ask' && mockConflictNames.length > 0) {
      return {
        target_dir: item.target,
        copied: 0,
        skipped: 0,
        failed: 0,
        conflicts: [...mockConflictNames],
        entries: mockConflictNames.map((name) => ({
          source: name,
          destination: `${item.target}/${name}`,
          status: 'conflict',
        })),
      };
    }
    if (input.conflict === 'skip') {
      return {
        target_dir: item.target,
        copied: 0,
        skipped: input.sources.length,
        failed: 0,
        conflicts: [],
        entries: input.sources.map((src) => ({
          source: src,
          destination: item.target,
          status: 'skipped',
        })),
      };
    }
    const idx = db.items.findIndex((it) => it.id === input.itemId);
    if (idx >= 0) {
      const existing = db.items[idx];
      if (existing !== undefined) {
        db.items[idx] = {
          ...existing,
          use_count: existing.use_count + 1,
          last_used_at: nowISO(),
        };
      }
    }
    return {
      target_dir: item.target,
      copied: input.sources.length,
      skipped: 0,
      failed: 0,
      conflicts: [],
      entries: input.sources.map((src) => {
        const name = src.replaceAll('\\', '/').split('/').at(-1) ?? src;
        return {
          source: src,
          destination: `${item.target}/${name}`,
          status: 'copied',
        };
      }),
    };
  },

  UpsertStack: (stack: QuickReachStack): QuickReachStack => {
    const now = nowISO();
    const saved: QuickReachStack = {
      ...stack,
      id: stack.id === '' ? nextMockId('stk') : stack.id,
      created_at: stack.created_at === '' ? now : stack.created_at,
      updated_at: now,
    };
    const idx = db.stacks.findIndex((s) => s.id === saved.id);
    if (idx >= 0) {
      db.stacks[idx] = saved;
    } else {
      db.stacks.push(saved);
    }
    return saved;
  },

  DuplicateStack: (stackID: string): QuickReachStack => {
    const src = db.stacks.find((s) => s.id === stackID);
    const now = nowISO();
    const clone: QuickReachStack = {
      id: nextMockId('stk'),
      name: `${src?.name ?? 'Stack'} (Copy)`,
      description: src?.description ?? '',
      icon: src?.icon ?? 'i-mdi-layers-outline',
      color: src?.color ?? 'accent',
      project_key: src?.project_key ?? '',
      sort_order: db.stacks.length,
      created_at: now,
      updated_at: now,
    };
    db.stacks.push(clone);
    for (const ac of db.actions.filter((a) => a.stack_id === stackID)) {
      db.actions.push({ ...ac, id: nextMockId('act'), stack_id: clone.id });
    }
    for (const v of db.variables.filter((x) => x.stack_id === stackID)) {
      db.variables.push({ ...v, id: nextMockId('var'), stack_id: clone.id });
    }
    return clone;
  },

  DeleteStack: (stackID: string): void => {
    db.stacks = db.stacks.filter((s) => s.id !== stackID);
    db.actions = db.actions.filter((a) => a.stack_id !== stackID);
    db.variables = db.variables.filter((v) => v.stack_id !== stackID);
    db.items = db.items.filter((it) => it.stack_id !== stackID);
  },

  UpsertStackAction: (action: QuickReachStackAction): QuickReachStackAction => {
    const now = nowISO();
    const saved: QuickReachStackAction = {
      ...action,
      id: action.id === '' ? nextMockId('act') : action.id,
      created_at: action.created_at === '' ? now : action.created_at,
      updated_at: now,
    };
    const idx = db.actions.findIndex((a) => a.id === saved.id);
    if (idx >= 0) {
      db.actions[idx] = saved;
    } else {
      db.actions.push(saved);
    }
    return saved;
  },

  DeleteStackAction: (actionID: string): void => {
    db.actions = db.actions.filter((a) => a.id !== actionID);
  },

  ReorderStackActions: (stackID: string, orderedIDs: readonly string[]): void => {
    const rank = new Map(orderedIDs.map((id, i) => [id, i]));
    db.actions = db.actions.map((a) =>
      a.stack_id === stackID ? { ...a, sort_order: rank.get(a.id) ?? a.sort_order } : a,
    );
  },

  UpsertVariable: (v: QuickReachVariable): QuickReachVariable => {
    const now = nowISO();
    const saved: QuickReachVariable = {
      ...v,
      id: v.id === '' ? nextMockId('var') : v.id,
      created_at: v.created_at === '' ? now : v.created_at,
      updated_at: now,
    };
    const idx = db.variables.findIndex(
      (x) => x.id === saved.id || (x.stack_id === saved.stack_id && x.key === saved.key),
    );
    if (idx >= 0) {
      db.variables[idx] = saved;
    } else {
      db.variables.push(saved);
    }
    return saved;
  },

  DeleteVariable: (id: string): void => {
    db.variables = db.variables.filter((v) => v.id !== id);
  },

  UpsertTool: (t: QuickReachTool): QuickReachTool => {
    const now = nowISO();
    const saved: QuickReachTool = {
      ...t,
      id: t.id === '' ? nextMockId('tool') : t.id,
      created_at: t.created_at === '' ? now : t.created_at,
      updated_at: now,
    };
    const idx = db.tools.findIndex((x) => x.id === saved.id);
    if (idx >= 0) {
      db.tools[idx] = saved;
    } else {
      db.tools.push(saved);
    }
    return saved;
  },

  DeleteTool: (id: string): void => {
    db.tools = db.tools.filter((t) => t.id !== id);
  },

  LaunchStack: (stackID: string): LauncherLaunchResult[] => {
    const actions = db.actions.filter((a) => a.stack_id === stackID && a.auto_launch);
    const ts = nowISO();
    for (const a of actions) {
      db.logs.push({
        id: db.logs.length + 1,
        run_id: `run-${stackID}`,
        stack_id: stackID,
        action_id: a.id,
        level: 'info',
        message: `Mock started ${a.name}`,
        timestamp: ts,
      });
    }
    return actions.map((a) => ({ success: true, message: `Mock launched ${a.name}` }));
  },

  LaunchStackAction: (stackID: string, actionID: string): LauncherLaunchResult => {
    const found = db.actions.find((a) => a.id === actionID);
    db.logs.push({
      id: db.logs.length + 1,
      run_id: `run-${stackID}`,
      stack_id: stackID,
      action_id: actionID,
      level: 'info',
      message: `Mock started ${found?.name ?? actionID}`,
      timestamp: nowISO(),
    });
    return {
      success: true,
      message: `Mock launched action ${actionID}`,
    };
  },

  ListRunning: (): LauncherRunningProcess[] => [...db.running],

  StopStack: (stackID: string): void => {
    db.running = db.running.filter((r) => r.stack_id !== stackID);
  },

  StopProcess: (pid: number): void => {
    db.running = db.running.filter((r) => r.pid !== pid);
  },

  ListRuns: (stackID: string): QuickReachRun[] =>
    stackID === '' ? [...db.runs] : db.runs.filter((r) => r.stack_id === stackID),

  ListLogs: (runID: string, stackID: string): QuickReachLog[] =>
    db.logs.filter((l) => {
      if (runID !== '') {
        return l.run_id === runID;
      }
      return stackID === '' ? true : l.stack_id === stackID;
    }),

  ClearRunHistory: (stackID: string): void => {
    if (stackID === '') {
      db.runs = [];
      db.logs = [];
    } else {
      db.runs = db.runs.filter((r) => r.stack_id !== stackID);
      db.logs = db.logs.filter((l) => l.stack_id !== stackID);
    }
  },

  ExportBundle: (stackID: string): string =>
    JSON.stringify(
      {
        version: 1,
        groups: stackID === '' ? db.groups : [],
        items: stackID === '' ? db.items : [],
        stacks: stackID === '' ? db.stacks : db.stacks.filter((s) => s.id === stackID),
        actions: stackID === '' ? db.actions : db.actions.filter((a) => a.stack_id === stackID),
        variables:
          stackID === '' ? db.variables : db.variables.filter((v) => v.stack_id === stackID),
        tools: stackID === '' ? db.tools : [],
      },
      null,
      2,
    ),

  ImportBundle: (rawJSON: string): void => {
    const parsed = QuickReachExportBundleSchema.parse(JSON.parse(rawJSON));
    for (const g of parsed.groups) {
      QUICK_REACH_MOCK_HANDLERS.UpsertGroup(g);
    }
    for (const it of parsed.items) {
      QUICK_REACH_MOCK_HANDLERS.UpsertItem(it);
    }
    for (const s of parsed.stacks) {
      QUICK_REACH_MOCK_HANDLERS.UpsertStack(s);
    }
    for (const a of parsed.actions) {
      QUICK_REACH_MOCK_HANDLERS.UpsertStackAction(a);
    }
    for (const v of parsed.variables) {
      QUICK_REACH_MOCK_HANDLERS.UpsertVariable(v);
    }
    for (const t of parsed.tools) {
      QUICK_REACH_MOCK_HANDLERS.UpsertTool(t);
    }
  },
};
