import { z } from 'zod';

export type QuickReachKind = 'binary' | 'dir' | 'file' | 'image' | 'url' | 'command' | 'stack';

export type QuickReachAccent = 'default' | 'accent' | 'purple' | 'success' | 'warning' | 'danger';

export type QuickReachOpenWith = 'default' | 'editor' | 'terminal' | 'viewer';

export type QuickReachSortMode = 'manual' | 'name' | 'kind' | 'recent' | 'frequent';

export type QuickReachGroupMode = 'custom' | 'kind' | 'flat';

export type QuickReachScopeFilter = 'all' | 'project' | 'global';

export type QuickReachPanelTab = 'shortcuts' | 'stacks';

export type StackActionType =
  | 'tool'
  | 'cli'
  | 'binary'
  | 'dir'
  | 'file'
  | 'image'
  | 'url'
  | 'delay';

export function toQuickReachKind(raw: string): QuickReachKind {
  switch (raw) {
    case 'binary':
    case 'dir':
    case 'file':
    case 'image':
    case 'url':
    case 'command':
    case 'stack':
      return raw;
    default:
      return 'file';
  }
}

export function toQuickReachOpenWith(raw: string | undefined): QuickReachOpenWith {
  switch (raw) {
    case 'editor':
    case 'terminal':
    case 'viewer':
      return raw;
    default:
      return 'default';
  }
}

export function toQuickReachSortMode(raw: string | undefined): QuickReachSortMode {
  switch (raw) {
    case 'name':
    case 'kind':
    case 'recent':
    case 'frequent':
      return raw;
    default:
      return 'manual';
  }
}

export function toQuickReachGroupMode(raw: string | undefined): QuickReachGroupMode {
  switch (raw) {
    case 'kind':
    case 'flat':
      return raw;
    default:
      return 'custom';
  }
}

export function toQuickReachScopeFilter(raw: string | undefined): QuickReachScopeFilter {
  switch (raw) {
    case 'project':
    case 'global':
      return raw;
    default:
      return 'all';
  }
}

export function toQuickReachPanelTab(raw: string | undefined): QuickReachPanelTab {
  return raw === 'stacks' ? 'stacks' : 'shortcuts';
}

export function toStackActionType(raw: string): StackActionType {
  switch (raw) {
    case 'tool':
    case 'cli':
    case 'binary':
    case 'dir':
    case 'file':
    case 'image':
    case 'url':
    case 'delay':
      return raw;
    default:
      return 'cli';
  }
}

export const QuickReachKindSchema = z.enum([
  'binary',
  'dir',
  'file',
  'image',
  'url',
  'command',
  'stack',
]);

export const QuickReachAccentSchema = z.enum([
  'default',
  'accent',
  'purple',
  'success',
  'warning',
  'danger',
]);

export const QuickReachGroupSchema = z.object({
  id: z.string(),
  name: z.string(),
  icon: z.string(),
  color: z.string(),
  collapsed: z.boolean(),
  sort_order: z.number(),
  project_key: z.string(),
  created_at: z.string(),
  updated_at: z.string(),
});

export type QuickReachGroup = z.infer<typeof QuickReachGroupSchema>;

export const QuickReachItemSchema = z.object({
  id: z.string(),
  label: z.string(),
  kind: QuickReachKindSchema,
  target: z.string(),
  args: z.string(),
  working_dir: z.string(),
  open_with: z.string(),
  group_id: z.string(),
  stack_id: z.string(),
  project_key: z.string(),
  icon: z.string(),
  color: z.string(),
  pinned_to_rail: z.boolean(),
  sort_order: z.number(),
  use_count: z.number(),
  last_used_at: z.string(),
  created_at: z.string(),
  updated_at: z.string(),
});

export type QuickReachItem = z.infer<typeof QuickReachItemSchema>;

export const QuickReachStackSchema = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string(),
  icon: z.string(),
  color: z.string(),
  project_key: z.string(),
  sort_order: z.number(),
  created_at: z.string(),
  updated_at: z.string(),
});

export type QuickReachStack = z.infer<typeof QuickReachStackSchema>;

export const QuickReachStackActionSchema = z.object({
  id: z.string(),
  stack_id: z.string(),
  name: z.string(),
  action_type: z.string(),
  config_json: z.string(),
  dependencies_json: z.string(),
  timeout_seconds: z.number(),
  detached: z.boolean(),
  track_process: z.boolean(),
  auto_launch: z.boolean(),
  os_overrides_json: z.string(),
  sort_order: z.number(),
  created_at: z.string(),
  updated_at: z.string(),
});

export type QuickReachStackAction = z.infer<typeof QuickReachStackActionSchema>;

export const QuickReachVariableSchema = z.object({
  id: z.string(),
  stack_id: z.string(),
  key: z.string(),
  value: z.string(),
  is_secret: z.boolean(),
  enabled: z.boolean(),
  created_at: z.string(),
  updated_at: z.string(),
});

export type QuickReachVariable = z.infer<typeof QuickReachVariableSchema>;

export const QuickReachToolSchema = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string(),
  icon: z.string(),
  enabled: z.boolean(),
  tool_type: z.string(),
  template: z.string(),
  placeholders_json: z.string(),
  category: z.string(),
  created_at: z.string(),
  updated_at: z.string(),
});

export type QuickReachTool = z.infer<typeof QuickReachToolSchema>;

export interface QuickReachRun {
  readonly id: string;
  readonly stack_id: string;
  readonly action_id: string;
  readonly status: string;
  readonly pid: number;
  readonly started_at: string;
  readonly completed_at: string;
  readonly exit_code?: number;
  readonly error_message: string;
  readonly created_at: string;
}

export interface QuickReachLog {
  readonly id: number;
  readonly run_id: string;
  readonly stack_id: string;
  readonly action_id: string;
  readonly level: string;
  readonly message: string;
  readonly timestamp: string;
}

export interface QuickReachPrefs {
  readonly sort_mode: QuickReachSortMode;
  readonly group_mode: QuickReachGroupMode;
  readonly scope_filter: QuickReachScopeFilter;
  readonly panel_tab: QuickReachPanelTab;
  readonly drop_collapsed: boolean;
  readonly quick_reach_collapsed: boolean;
  readonly sidebar_split_ratio: readonly [number, number];
  readonly extra_path_dirs: readonly string[];
  readonly log_retention_days: number;
}

export interface LauncherExposedPort {
  readonly port: number;
  readonly protocol: string;
  readonly address: string;
  readonly pid: number;
  readonly url?: string;
}

export interface LauncherRunningProcess {
  readonly id: string;
  readonly stack_id: string;
  readonly action_id: string;
  readonly action_name: string;
  readonly pid: number;
  readonly run_id: string;
  readonly command: string;
  readonly working_dir: string;
  readonly started_at: string;
  readonly status: string;
  readonly ports?: readonly LauncherExposedPort[];
}

export interface QuickReachBootstrap {
  readonly groups: readonly QuickReachGroup[];
  readonly items: readonly QuickReachItem[];
  readonly stacks: readonly QuickReachStack[];
  readonly actions: readonly QuickReachStackAction[];
  readonly variables: readonly QuickReachVariable[];
  readonly tools: readonly QuickReachTool[];
  readonly prefs: QuickReachPrefs;
  readonly runs: readonly QuickReachRun[];
  readonly running: readonly LauncherRunningProcess[];
}

export interface LauncherProbeResult {
  readonly exists: boolean;
  readonly is_dir: boolean;
  readonly is_executable: boolean;
  readonly kind: string;
  readonly name: string;
  readonly abs_path: string;
  readonly ext: string;
  readonly mime_type: string;
}

export interface LauncherDiscoverResult {
  readonly found: boolean;
  readonly resolved_path: string;
  readonly candidates_tried: readonly string[];
  readonly message: string;
}

export interface LauncherLaunchResult {
  readonly success: boolean;
  readonly message: string;
  readonly pid?: number;
  readonly run_id?: string;
  readonly resolved_binary?: string;
  readonly working_dir?: string;
}

export interface QuickReachReorderMove {
  readonly id: string;
  readonly group_id: string;
  readonly sort_order: number;
}

export interface QuickReachIconLookup {
  readonly key: string;
  readonly kind: string;
  readonly target: string;
  readonly working_dir?: string;
}

export type QuickReachCopyConflict = 'ask' | 'rename' | 'skip' | 'overwrite';

export interface QuickReachCopyEntry {
  readonly source: string;
  readonly destination: string;
  readonly status: string;
  readonly error?: string;
}

export interface QuickReachCopyResult {
  readonly target_dir: string;
  readonly copied: number;
  readonly skipped: number;
  readonly failed: number;
  readonly conflicts: readonly string[];
  readonly entries: readonly QuickReachCopyEntry[];
}

export const QuickReachExportBundleSchema = z.object({
  version: z.number(),
  groups: z.array(QuickReachGroupSchema).optional().default([]),
  items: z.array(QuickReachItemSchema).optional().default([]),
  stacks: z.array(QuickReachStackSchema).optional().default([]),
  actions: z.array(QuickReachStackActionSchema).optional().default([]),
  variables: z.array(QuickReachVariableSchema).optional().default([]),
  tools: z.array(QuickReachToolSchema).optional().default([]),
});

export const DEFAULT_QUICK_REACH_PREFS: QuickReachPrefs = {
  sort_mode: 'manual',
  group_mode: 'custom',
  scope_filter: 'all',
  panel_tab: 'shortcuts',
  drop_collapsed: false,
  quick_reach_collapsed: false,
  sidebar_split_ratio: [50, 50],
  extra_path_dirs: [],
  log_retention_days: 14,
};
