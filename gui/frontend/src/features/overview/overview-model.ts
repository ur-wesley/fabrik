import type {
  CanvasBoard,
  CanvasBranch,
  CanvasDropItem,
  CanvasImproveItem,
  CanvasOutcome,
  CanvasQueueJob,
  CanvasACPSession,
  CanvasThought,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  appendPathSeparator,
  normalizeRepoPath,
  parentOf,
  repoPathKey,
  shortName,
} from '../../lib/repo';
import type { Issue, IssuePriority } from '../../types/issue';
import type { RecentRepo, RepoTaskItem, SiblingProjectEntry } from '../../types/workspace';
import { compareIssues, isClosedIssueStatus, taskLaneOf } from '../tasks/task-model';

export interface IssueOverviewSummary {
  readonly total: number;
  readonly open: number;
  readonly ready: number;
  readonly inProgress: number;
  readonly inReview: number;
  readonly testing: number;
  readonly blocked: number;
  readonly backlog: number;
  readonly done: number;
  readonly completionPct: number;
  readonly byPriority: readonly {
    readonly priority: IssuePriority;
    readonly label: string;
    readonly count: number;
  }[];
  readonly highlights: readonly Issue[];
}

export interface CanvasOverviewSummary {
  readonly boardCount: number;
  readonly thoughtCount: number;
  readonly branchCount: number;
  readonly sessionCount: number;
  readonly unsortedDrops: number;
  readonly pendingOutcomes: number;
  readonly activeJobs: number;
  readonly queuedJobs: number;
  readonly doneJobs: number;
  readonly failedJobs: number;
  readonly openImprove: number;
}

export interface ProjectDirectoryItem {
  readonly path: string;
  readonly name: string;
  readonly parent: string;
  readonly isActive: boolean;
  readonly isOpenTab: boolean;
  readonly isRecent: boolean;
  readonly isFabrik: boolean;
  readonly isGit: boolean;
}

export interface ProjectDirectorySummary {
  readonly items: readonly ProjectDirectoryItem[];
  readonly openTabCount: number;
  readonly recentCount: number;
  readonly siblingCount: number;
  readonly totalKnownCount: number;
}

const LANGUAGE_BAR_CLASSES: readonly string[] = [
  'bg-accent',
  'bg-info',
  'bg-success',
  'bg-purple',
  'bg-warning',
  'bg-muted',
  'bg-fg/40',
  'bg-line',
];

export function isMarkdownFilename(name: string): boolean {
  return /\.(?:md|mdx|markdown)$/iu.test(name.trim());
}

export function resolveOverviewFullPath(repo: string, relPath: string): string {
  const cleanRepo = normalizeRepoPath(repo);
  if (cleanRepo === '') {
    return '';
  }
  const cleanRel = relPath.trim().replace(/^[/\\]+/u, '');
  if (cleanRel === '' || cleanRel === '.') {
    return cleanRepo;
  }
  return normalizeRepoPath(`${appendPathSeparator(cleanRepo)}${cleanRel}`);
}

export function languageBarColorClass(index: number): string {
  return LANGUAGE_BAR_CLASSES[index % LANGUAGE_BAR_CLASSES.length] ?? 'bg-muted';
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return '0 B';
  }
  if (bytes < 1024) {
    return `${Math.round(bytes)} B`;
  }
  const kb = bytes / 1024;
  if (kb < 1024) {
    return `${kb < 10 ? kb.toFixed(1) : Math.round(kb)} KB`;
  }
  const mb = kb / 1024;
  if (mb < 1024) {
    return `${mb < 10 ? mb.toFixed(1) : Math.round(mb)} MB`;
  }
  const gb = mb / 1024;
  return `${gb.toFixed(2)} GB`;
}

export function formatRelativeIso(iso: string, nowMs = Date.now()): string {
  const trimmed = iso.trim();
  if (trimmed === '') {
    return '—';
  }
  const parsed = Date.parse(trimmed);
  if (Number.isNaN(parsed)) {
    return trimmed;
  }
  const diffSec = Math.max(0, Math.floor((nowMs - parsed) / 1000));
  if (diffSec < 60) {
    return 'just now';
  }
  const mins = Math.floor(diffSec / 60);
  if (mins < 60) {
    return `${mins}m ago`;
  }
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) {
    return `${hrs}h ago`;
  }
  const days = Math.floor(hrs / 24);
  if (days < 30) {
    return `${days}d ago`;
  }
  return new Date(parsed).toLocaleDateString();
}

export function summarizeIssues(
  issues: readonly Issue[],
  readyIds: readonly string[],
): IssueOverviewSummary {
  const readySet = new Set(readyIds);
  let ready = 0;
  let inProgress = 0;
  let inReview = 0;
  let testing = 0;
  let blocked = 0;
  let backlog = 0;
  let done = 0;
  const priCounts: Record<IssuePriority, number> = { 0: 0, 1: 0, 2: 0, 3: 0, 4: 0 };
  const activePool: Issue[] = [];

  for (const issue of issues) {
    const lane = taskLaneOf(issue.status, issue.assignee, false, readySet.has(issue.id));
    if (lane === 'done') {
      done += 1;
    } else if (lane === 'ready') {
      ready += 1;
    } else if (lane === 'progress') {
      inProgress += 1;
    } else if (lane === 'review') {
      inReview += 1;
    } else if (lane === 'testing') {
      testing += 1;
    } else if (lane === 'blocked') {
      blocked += 1;
    } else {
      backlog += 1;
    }
    if (!isClosedIssueStatus(issue.status)) {
      priCounts[issue.priority] = (priCounts[issue.priority] ?? 0) + 1;
      activePool.push(issue);
    }
  }

  activePool.sort((a, b) => {
    const aReady = readySet.has(a.id) ? 0 : 1;
    const bReady = readySet.has(b.id) ? 0 : 1;
    if (aReady !== bReady) {
      return aReady - bReady;
    }
    return compareIssues(a, b);
  });

  const total = issues.length;
  const open = total - done;
  const completionPct = total > 0 ? Math.round((done * 100) / total) : 0;

  return {
    total,
    open,
    ready,
    inProgress,
    inReview,
    testing,
    blocked,
    backlog,
    done,
    completionPct,
    byPriority: ([0, 1, 2, 3, 4] as const).map((p) => ({
      priority: p,
      label: `P${p}`,
      count: priCounts[p] ?? 0,
    })),
    highlights: activePool.slice(0, 6),
  };
}

export function summarizeCanvas(input: {
  readonly boards: readonly CanvasBoard[];
  readonly thoughts: readonly CanvasThought[];
  readonly branches: readonly CanvasBranch[];
  readonly sessions: readonly CanvasACPSession[];
  readonly drops: readonly CanvasDropItem[];
  readonly outcomes: readonly CanvasOutcome[];
  readonly jobs: readonly CanvasQueueJob[];
  readonly improveItems: readonly CanvasImproveItem[];
}): CanvasOverviewSummary {
  let activeJobs = 0;
  let queuedJobs = 0;
  let doneJobs = 0;
  let failedJobs = 0;
  for (const job of input.jobs) {
    if (job.status === 'running') {
      activeJobs += 1;
    } else if (job.status === 'queued') {
      queuedJobs += 1;
    } else if (job.status === 'done') {
      doneJobs += 1;
    } else if (job.status === 'failed' || job.status === 'error') {
      failedJobs += 1;
    }
  }
  return {
    boardCount: input.boards.length,
    thoughtCount: input.thoughts.filter((t) => !t.archived_at).length,
    branchCount: input.branches.length,
    sessionCount: input.sessions.length,
    unsortedDrops: input.drops.filter((d) => d.status === 'unsorted').length,
    pendingOutcomes: input.outcomes.filter((o) => o.status === 'pending').length,
    activeJobs,
    queuedJobs,
    doneJobs,
    failedJobs,
    openImprove: input.improveItems.filter((it) => it.status === 'open').length,
  };
}

export function buildProjectDirectory(input: {
  readonly openTabs: readonly string[];
  readonly recentRepos: readonly RecentRepo[];
  readonly siblings: readonly SiblingProjectEntry[];
  readonly currentRepo: string | null;
}): ProjectDirectorySummary {
  const activeKey = repoPathKey(input.currentRepo ?? '');
  const tabKeys = new Set(input.openTabs.map(repoPathKey).filter(Boolean));
  const recentKeys = new Set(input.recentRepos.map((r) => repoPathKey(r.path)).filter(Boolean));
  const siblingMap = new Map<string, SiblingProjectEntry>();
  for (const sib of input.siblings) {
    const k = repoPathKey(sib.path);
    if (k !== '') {
      siblingMap.set(k, sib);
    }
  }

  const byKey = new Map<string, ProjectDirectoryItem>();
  const upsert = (
    rawPath: string,
    meta?: {
      readonly name?: string;
      readonly parent?: string;
      readonly isFabrik?: boolean;
      readonly isGit?: boolean;
    },
  ): void => {
    const key = repoPathKey(rawPath);
    if (key === '') {
      return;
    }
    const existing = byKey.get(key);
    const sib = siblingMap.get(key);
    if (existing !== undefined) {
      byKey.set(key, {
        ...existing,
        isFabrik: existing.isFabrik || (meta?.isFabrik ?? sib?.is_fabrik ?? false),
        isGit: existing.isGit || (meta?.isGit ?? sib?.is_git ?? false),
      });
      return;
    }
    byKey.set(key, {
      path: rawPath,
      name: meta?.name ?? (shortName(rawPath) || rawPath),
      parent: meta?.parent ?? parentOf(rawPath),
      isActive: key === activeKey,
      isOpenTab: tabKeys.has(key),
      isRecent: recentKeys.has(key),
      isFabrik: meta?.isFabrik ?? sib?.is_fabrik ?? false,
      isGit: meta?.isGit ?? sib?.is_git ?? false,
    });
  };

  for (const tab of input.openTabs) {
    upsert(tab);
  }
  for (const rec of input.recentRepos) {
    upsert(rec.path, { name: rec.name, parent: rec.parent });
  }
  for (const sib of input.siblings) {
    upsert(sib.path, {
      name: sib.name,
      parent: sib.parent,
      isFabrik: sib.is_fabrik,
      isGit: sib.is_git,
    });
  }

  const items = Array.from(byKey.values()).toSorted((a, b) => {
    if (a.isActive !== b.isActive) {
      return a.isActive ? -1 : 1;
    }
    if (a.isOpenTab !== b.isOpenTab) {
      return a.isOpenTab ? -1 : 1;
    }
    if (a.isFabrik !== b.isFabrik) {
      return a.isFabrik ? -1 : 1;
    }
    return a.name.localeCompare(b.name);
  });

  return {
    items,
    openTabCount: tabKeys.size,
    recentCount: recentKeys.size,
    siblingCount: siblingMap.size,
    totalKnownCount: items.length,
  };
}

export interface TaskRunnerMeta {
  readonly label: string;
  readonly icon: string;
}

const TASK_RUNNER_META: Readonly<Record<string, TaskRunnerMeta>> = {
  mise: { label: 'mise', icon: 'i-catppuccin-toml' },
  just: { label: 'just', icon: 'i-catppuccin-just' },
  task: { label: 'task', icon: 'i-catppuccin-taskfile' },
  make: { label: 'make', icon: 'i-catppuccin-makefile' },
  bun: { label: 'bun', icon: 'i-catppuccin-bun' },
  pnpm: { label: 'pnpm', icon: 'i-catppuccin-pnpm-lock' },
  yarn: { label: 'yarn', icon: 'i-catppuccin-yarn-lock' },
  npm: { label: 'npm', icon: 'i-catppuccin-package-json' },
  deno: { label: 'deno', icon: 'i-catppuccin-typescript' },
  go: { label: 'go', icon: 'i-catppuccin-go' },
  cargo: { label: 'cargo', icon: 'i-catppuccin-cargo' },
  python: { label: 'python', icon: 'i-catppuccin-python' },
  dotnet: { label: '.NET', icon: 'i-catppuccin-csharp' },
  maven: { label: 'maven', icon: 'i-catppuccin-java' },
  gradle: { label: 'gradle', icon: 'i-catppuccin-java' },
  flutter: { label: 'flutter', icon: 'i-catppuccin-flutter' },
  dart: { label: 'dart', icon: 'i-catppuccin-dart' },
};

export function resolveTaskRunnerMeta(runner: string): TaskRunnerMeta {
  const key = runner.trim().toLowerCase();
  return TASK_RUNNER_META[key] ?? { label: runner || 'task', icon: 'i-mdi-console' };
}

export interface TaskRunnerSummaryItem {
  readonly runner: string;
  readonly label: string;
  readonly icon: string;
  readonly count: number;
}

export function summarizeTaskRunners(
  tasks: readonly RepoTaskItem[],
): readonly TaskRunnerSummaryItem[] {
  const counts = new Map<string, number>();
  const order: string[] = [];
  for (const task of tasks) {
    const cur = counts.get(task.runner);
    if (cur === undefined) {
      order.push(task.runner);
      counts.set(task.runner, 1);
    } else {
      counts.set(task.runner, cur + 1);
    }
  }
  return order.map((runner) => {
    const meta = resolveTaskRunnerMeta(runner);
    return {
      runner,
      label: meta.label,
      icon: meta.icon,
      count: counts.get(runner) ?? 0,
    };
  });
}

export function filterRepoTasks(
  tasks: readonly RepoTaskItem[],
  runnerFilter: string,
  query: string,
): readonly RepoTaskItem[] {
  const q = query.trim().toLowerCase();
  return tasks.filter((task) => {
    if (runnerFilter !== 'all' && task.runner !== runnerFilter) {
      return false;
    }
    if (q === '') {
      return true;
    }
    return (
      task.name.toLowerCase().includes(q) ||
      (task.alias ?? '').toLowerCase().includes(q) ||
      task.command.toLowerCase().includes(q) ||
      task.raw_command.toLowerCase().includes(q) ||
      task.description.toLowerCase().includes(q) ||
      task.source_file.toLowerCase().includes(q) ||
      task.working_dir.toLowerCase().includes(q) ||
      task.runner.toLowerCase().includes(q)
    );
  });
}

export function resolveTaskWorkingDir(repo: string, task: RepoTaskItem): string {
  return resolveOverviewFullPath(repo, task.working_dir);
}

export function buildTaskShellCommand(task: RepoTaskItem): string {
  const wd = task.working_dir.trim();
  if (wd === '') {
    return task.command;
  }
  return `cd ${wd} && ${task.command}`;
}
