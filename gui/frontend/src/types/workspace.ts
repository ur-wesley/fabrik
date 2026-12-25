import type { CanvasACPSession } from './canvas';

export type Screen =
  | 'overview'
  | 'next'
  | 'tasks'
  | 'team'
  | 'chats'
  | 'graph'
  | 'flows'
  | 'improve'
  | 'ideas'
  | 'memory'
  | 'lookup'
  | 'settings';

export type OverviewSubroute = 'code' | 'wiki' | 'git';

export function normalizeOverviewSubroute(
  raw: string | undefined,
  fallback: OverviewSubroute = 'code',
): OverviewSubroute {
  if (raw === 'wiki') {
    return 'wiki';
  }
  if (raw === 'code') {
    return 'code';
  }
  if (raw === 'git') {
    return 'git';
  }
  return fallback;
}

export const LOOP_SCREENS: readonly Screen[] = [
  'overview',
  'graph',
  'flows',
  'chats',
  'tasks',
  'team',
  'next',
  'improve',
  'ideas',
] as const;

export const LEGACY_SCREENS: readonly Screen[] = ['memory', 'lookup', 'settings'] as const;

export function isScreen(value: string): value is Screen {
  return (
    value === 'overview' ||
    value === 'next' ||
    value === 'tasks' ||
    value === 'team' ||
    value === 'chats' ||
    value === 'graph' ||
    value === 'flows' ||
    value === 'improve' ||
    value === 'ideas' ||
    value === 'memory' ||
    value === 'lookup' ||
    value === 'settings'
  );
}

export interface RecentRepo {
  readonly path: string;
  readonly name: string;
  readonly parent: string;
}

export interface DirectoryEntry {
  readonly path: string;
  readonly name: string;
  readonly parent: string;
  readonly is_fabrik: boolean;
  readonly is_git: boolean;
}

export interface DirectorySuggestions {
  readonly normalized_input: string;
  readonly base_dir: string;
  readonly exact_exists: boolean;
  readonly exact_entry: DirectoryEntry | null;
  readonly entries: readonly DirectoryEntry[];
}

/** One shortcut destination in the project picker's directory browser sidebar. */
export interface QuickPlace {
  readonly id: string;
  readonly label: string;
  readonly path: string;
  readonly icon: string;
}

/** One directory listing plus the navigation metadata the two-pane picker needs. */
export interface DirectoryBrowseResult {
  readonly current_dir: string;
  readonly parent_dir: string;
  readonly home_dir: string;
  readonly quick_places: readonly QuickPlace[];
  readonly entries: readonly DirectoryEntry[];
  readonly is_fabrik: boolean;
  readonly is_git: boolean;
}

/** A project OpenCode knows about on this machine. */
export interface OpenCodeProject {
  readonly path: string;
  readonly name: string;
  readonly parent: string;
  readonly vcs?: string;
  readonly updated_at: number;
  readonly is_fabrik: boolean;
  readonly is_git: boolean;
}

/** Result of creating a new project folder and registering its canvas project/board. */
export interface CreateWorkspaceProjectResult {
  readonly path: string;
  readonly title: string;
  readonly project_id: string;
  readonly board_id: string;
  readonly git_initialized: boolean;
  readonly fabrik_initialized: boolean;
  readonly warnings?: readonly string[] | null;
}

/** Result of moving a chat session to the project board linked to a repo path. */
export interface MoveChatSessionResult {
  readonly ok: boolean;
  readonly session: CanvasACPSession;
  readonly project_id: string;
  readonly project_title: string;
  readonly board_id: string;
  readonly repo_path: string;
  readonly deferred?: boolean;
  readonly queued?: boolean;
  readonly old_board_id?: string;
}

/** Payload of the `workspace-project-added` event (also accepts a legacy `path` alias). */
export interface WorkspaceProjectAddedEvent {
  readonly repo_path?: string;
  readonly path?: string;
  readonly title?: string;
  readonly project_id?: string;
  readonly board_id?: string;
  readonly open_tab?: boolean;
  readonly switch_to?: boolean;
}

/** Payload of the `canvas-chat-session-moved` event. */
export interface ChatSessionMovedEvent {
  readonly board_id?: string;
  readonly session_id?: string;
  readonly project_id?: string;
  readonly project_title?: string;
  readonly repo_path?: string;
  readonly switch_to?: boolean;
  readonly old_board_id?: string;
}

export interface ToastMessage {
  readonly id: string;
  readonly title: string;
  readonly description?: string;
  readonly type: 'info' | 'success' | 'warning' | 'error';
}

export interface LiveStatus {
  readonly live: boolean;
  readonly last_ok: string;
  readonly error?: string;
  readonly repo: string;
  readonly watch_file?: string;
}

export interface ProjectLanguageStat {
  readonly language: string;
  readonly color: string;
  readonly files: number;
  readonly bytes: number;
  readonly percent: number;
}

export interface ProjectLocStat {
  readonly language: string;
  readonly color: string;
  readonly files: number;
  readonly lines: number;
  readonly code: number;
  readonly comments: number;
  readonly blanks: number;
  readonly percent: number;
}

export interface ProjectLocSummary {
  readonly files: number;
  readonly lines: number;
  readonly code: number;
  readonly comments: number;
  readonly blanks: number;
}

export interface ProjectDirStat {
  readonly name: string;
  readonly path: string;
  readonly files: number;
  readonly bytes: number;
}

export interface ProjectFileItem {
  readonly path: string;
  readonly name: string;
  readonly dir: string;
  readonly size_bytes: number;
  readonly modified_at: string;
  readonly language: string;
}

export interface ProjectArtifactItem {
  readonly name: string;
  readonly path: string;
  readonly kind: string;
  readonly size_bytes: number;
  readonly modified_at: string;
}

export interface ProjectCommitInfo {
  readonly sha: string;
  readonly subject: string;
  readonly author: string;
  readonly relative_time: string;
  readonly committed_at: string;
}

export interface ProjectGitInfo {
  readonly is_git: boolean;
  readonly branch: string;
  readonly head_sha: string;
  readonly head_subject: string;
  readonly head_author: string;
  readonly head_at: string;
  readonly remote_url: string;
  readonly dirty_files: number;
  readonly untracked_files: number;
  readonly recent_commits: readonly ProjectCommitInfo[];
}

export interface ProjectConfigSummary {
  readonly agent: string;
  readonly apps: readonly string[];
  readonly skills_count: number;
  readonly subagent_count: number;
}

export interface SiblingProjectEntry {
  readonly path: string;
  readonly name: string;
  readonly parent: string;
  readonly is_fabrik: boolean;
  readonly is_git: boolean;
}

export type RepoTaskRunner =
  | 'mise'
  | 'just'
  | 'task'
  | 'make'
  | 'bun'
  | 'npm'
  | 'pnpm'
  | 'yarn'
  | 'deno'
  | 'go'
  | 'cargo'
  | 'python'
  | 'dotnet'
  | 'maven'
  | 'gradle'
  | 'flutter'
  | 'dart';

export type RepoTaskCategory = 'dev' | 'test' | 'lint' | 'build' | 'other';

export interface RepoTaskItem {
  readonly id: string;
  readonly name: string;
  readonly runner: string;
  readonly runner_bin: string;
  readonly runner_available: boolean;
  readonly command: string;
  readonly raw_command: string;
  readonly description: string;
  readonly source_file: string;
  readonly working_dir: string;
  readonly category: string;
  readonly alias?: string;
  readonly depends?: readonly string[];
}

export interface RepoTaskDiscovery {
  readonly repo_path: string;
  readonly tasks: readonly RepoTaskItem[];
  readonly runners: readonly string[];
  readonly generated_at: string;
}

export interface ProjectOverview {
  readonly repo_path: string;
  readonly name: string;
  readonly parent: string;
  readonly exists: boolean;
  readonly is_fabrik: boolean;
  readonly is_git: boolean;
  readonly has_issues_db: boolean;
  readonly has_graph_db: boolean;
  readonly file_count: number;
  readonly dir_count: number;
  readonly total_bytes: number;
  readonly walk_truncated: boolean;
  readonly language_total_bytes: number;
  readonly languages: readonly ProjectLanguageStat[];
  readonly all_languages: readonly ProjectLanguageStat[];
  readonly loc_languages: readonly ProjectLocStat[];
  readonly loc_total: ProjectLocSummary;
  readonly loc_truncated: boolean;
  readonly top_dirs: readonly ProjectDirStat[];
  readonly recent_files: readonly ProjectFileItem[];
  readonly readme_path: string;
  readonly readme_title: string;
  readonly readme_excerpt: string;
  readonly specs: readonly ProjectArtifactItem[];
  readonly spec_count: number;
  readonly docs: readonly ProjectArtifactItem[];
  readonly doc_count: number;
  readonly flows: readonly ProjectArtifactItem[];
  readonly flow_count: number;
  readonly key_files: readonly ProjectArtifactItem[];
  readonly tasks: readonly RepoTaskItem[];
  readonly config: ProjectConfigSummary;
  readonly git: ProjectGitInfo;
  readonly sibling_repos: readonly SiblingProjectEntry[];
  readonly sibling_project_count: number;
  readonly canvas_project_count: number;
  readonly canvas_board_count: number;
  readonly generated_at: string;
}

export interface RepoDirEntry {
  readonly name: string;
  readonly path: string;
  readonly is_dir: boolean;
  readonly size_bytes: number;
  readonly modified_at: string;
  readonly language: string;
}

export interface RepoDirListing {
  readonly repo_path: string;
  readonly rel_dir: string;
  readonly entries: readonly RepoDirEntry[];
}

export type CLICheckState = 'ok' | 'missing' | 'outdated' | 'mismatch' | 'broken';

export interface CLIStatus {
  readonly status: string;
  readonly gui_version: string;
  readonly cli_version: string;
  readonly resolved_path: string;
  readonly source: string;
  readonly supports_mcp: boolean;
  readonly supports_snapshot: boolean;
  readonly managed_install_path: string;
  readonly custom_path: string;
  readonly attempted_paths: readonly string[];
  readonly error?: string;
}

export interface RTKStatus {
  readonly installed: boolean;
  readonly version: string;
  readonly resolved_path: string;
  readonly source: string;
  readonly managed_install_path: string;
  readonly enabled: boolean;
  readonly auto_rewrite_workflows: boolean;
  readonly ultra_compact: boolean;
  readonly error?: string;
}

export interface RTKGainSummary {
  readonly available: boolean;
  readonly total_commands: number;
  readonly total_input: number;
  readonly total_output: number;
  readonly total_saved: number;
  readonly avg_savings_pct: number;
  readonly total_time_ms: number;
  readonly avg_time_ms: number;
  readonly project_only: boolean;
  readonly error?: string;
}

export interface MCPHostRegistration {
  readonly app: string;
  readonly label: string;
  readonly config_path: string;
  readonly registered: boolean;
  readonly command?: string;
  readonly scope: string;
  readonly error?: string;
}

export type AppUpdateState = 'up_to_date' | 'update_available' | 'dev' | 'unknown';

export interface AppUpdateStatus {
  readonly status: string;
  readonly current_version: string;
  readonly latest_version?: string;
  readonly update_available: boolean;
  readonly release_url?: string;
  readonly download_url?: string;
  readonly asset_name?: string;
  readonly published_at?: string;
  readonly checked_at: string;
  readonly error?: string;
  /** Authoritative only from a real check; absent means the install cannot self-update. */
  readonly can_self_update?: boolean;
  readonly unsupported_reason?: string;
}

export type AppUpdatePhase =
  | 'idle'
  | 'checking'
  | 'available'
  | 'downloading'
  | 'verifying'
  | 'ready'
  | 'applying'
  | 'error'
  | 'unsupported';

/** Payload of the "app-update:progress" event and of GetAppUpdateState. */
export interface AppUpdateProgress {
  readonly phase: AppUpdatePhase;
  readonly version?: string;
  readonly percent: number;
  readonly bytes_done: number;
  readonly bytes_total: number;
  readonly error?: string;
  readonly unsupported_reason?: string;
  readonly cli_notice?: string;
}
