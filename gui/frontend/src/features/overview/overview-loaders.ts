import { toast } from 'solid-sonner';
import type {
  CanvasACPSession,
  CanvasBoard,
  CanvasBranch,
  CanvasDropItem,
  CanvasImproveItem,
  CanvasOutcome,
  CanvasQueueJob,
  CanvasThought,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { AppActions } from '../../context/app-context';
import { api } from '../../lib/api';
import { ensureProjectBoardForRepo } from '../../lib/canvas-project';
import {
  fetchCanvasACPSessions,
  fetchCanvasBoards,
  fetchCanvasBranches,
  fetchCanvasOutcomes,
  fetchCanvasThoughts,
  fetchDropItems,
  fetchGraphStatus,
  fetchImproveItems,
  fetchIssues,
  fetchMemoryPage,
  fetchQueueJobs,
  fetchReadyIssueIds,
} from '../../lib/queries';
import { formatCurrentDisplayPath } from '../../stores/path-display-prefs';
import type { Issue } from '../../types/issue';
import type { MemContext } from '../../types/memory';
import type { ProjectOverview, RepoDirListing, RepoTaskItem, Screen } from '../../types/workspace';
import type { OverviewWorkspaceMeta } from './overview-cache';
import {
  buildTaskShellCommand,
  resolveTaskWorkingDir,
  summarizeCanvas,
  type CanvasOverviewSummary,
} from './overview-model';

export interface OverviewBundle extends OverviewWorkspaceMeta {
  readonly repo: string;
  readonly overview: ProjectOverview | null;
}

export const EMPTY_CANVAS_SUMMARY: CanvasOverviewSummary = {
  boardCount: 0,
  thoughtCount: 0,
  branchCount: 0,
  sessionCount: 0,
  unsortedDrops: 0,
  pendingOutcomes: 0,
  activeJobs: 0,
  queuedJobs: 0,
  doneJobs: 0,
  failedJobs: 0,
  openImprove: 0,
};

export async function loadCanvasSnapshot(repo: string): Promise<{
  readonly boards: readonly CanvasBoard[];
  readonly activeBoardId: string | null;
  readonly summary: CanvasOverviewSummary;
}> {
  const resolved = await ensureProjectBoardForRepo(repo).catch(() => null);
  if (resolved === null) {
    return { boards: [], activeBoardId: null, summary: EMPTY_CANVAS_SUMMARY };
  }
  const [boards, thoughts, branches, sessions, drops, outcomes, jobs, improveItems] =
    await Promise.all([
      fetchCanvasBoards(resolved.projectId).catch(() => [] as readonly CanvasBoard[]),
      fetchCanvasThoughts(resolved.boardId).catch(() => [] as readonly CanvasThought[]),
      fetchCanvasBranches(resolved.boardId).catch(() => [] as readonly CanvasBranch[]),
      fetchCanvasACPSessions(resolved.boardId).catch(() => [] as readonly CanvasACPSession[]),
      fetchDropItems(resolved.projectId).catch(() => [] as readonly CanvasDropItem[]),
      fetchCanvasOutcomes(resolved.boardId).catch(() => [] as readonly CanvasOutcome[]),
      fetchQueueJobs(resolved.boardId).catch(() => [] as readonly CanvasQueueJob[]),
      fetchImproveItems(resolved.boardId).catch(() => [] as readonly CanvasImproveItem[]),
    ]);

  return {
    boards,
    activeBoardId: resolved.boardId,
    summary: summarizeCanvas({
      boards,
      thoughts,
      branches,
      sessions,
      drops,
      outcomes,
      jobs,
      improveItems,
    }),
  };
}

export async function loadOverviewMeta(targetRepo: string): Promise<OverviewWorkspaceMeta> {
  const [issuesRes, readyRes, graphStatus, memPage, memStatsRes, canvasSnap] = await Promise.all([
    fetchIssues(targetRepo).catch(() => [] as readonly Issue[]),
    fetchReadyIssueIds(targetRepo).catch(() => [] as readonly string[]),
    fetchGraphStatus(targetRepo).catch(() => null),
    fetchMemoryPage(targetRepo, { limit: 6, offset: 0, project: targetRepo }).catch(() => null),
    api.memStats(targetRepo),
    loadCanvasSnapshot(targetRepo),
  ]);
  const recentObservations = memPage?.observations ?? [];
  let memContext: MemContext | null = null;
  if (recentObservations.length === 0) {
    const memCtxRes = await api.getMemContext(targetRepo);
    memContext = memCtxRes.isOk() ? memCtxRes.value : null;
  }
  return {
    issues: issuesRes,
    readyIds: readyRes,
    graphStatus,
    memStats: memStatsRes.isOk() ? memStatsRes.value : null,
    memContext,
    recentObservations,
    boards: canvasSnap.boards,
    activeBoardId: canvasSnap.activeBoardId,
    canvasSummary: canvasSnap.summary,
  };
}

export function resolveActiveMdPath(input: {
  readonly selectedMdPath: string | null;
  readonly overview: ProjectOverview | null;
  readonly currentDir: string;
  readonly dirListing: RepoDirListing | null;
}): string {
  if (input.selectedMdPath !== null && input.selectedMdPath !== '') {
    return input.selectedMdPath;
  }
  const ov = input.overview;
  const readme = ov?.readme_path ?? '';
  if (readme !== '') {
    return readme;
  }
  if (input.currentDir === '') {
    const rootEntries = input.dirListing?.entries ?? [];
    const exactReadme = rootEntries.find(
      (e) => !e.is_dir && /^readme\.(?:md|mdx|markdown)$/iu.test(e.name),
    );
    if (exactReadme !== undefined) {
      return exactReadme.path;
    }
    const anyRootMd = rootEntries.find((e) => !e.is_dir && /\.(?:md|mdx|markdown)$/iu.test(e.name));
    if (anyRootMd !== undefined) {
      return anyRootMd.path;
    }
  }
  const firstKeyMd = ov?.key_files.find((f) => /\.(?:md|mdx|markdown)$/iu.test(f.name))?.path;
  if (firstKeyMd !== undefined && firstKeyMd !== '') {
    return firstKeyMd;
  }
  return ov?.specs[0]?.path ?? ov?.docs[0]?.path ?? 'README.md';
}

export function createOverviewNavHandlers(deps: {
  readonly repo: () => string;
  readonly actions: AppActions;
  readonly openTerminalDock: (repo: string) => Promise<void>;
  readonly runTerminalTask: (opts: {
    readonly repo: string;
    readonly title: string;
    readonly command: string;
    readonly workingDir: string;
  }) => Promise<void>;
  readonly pinTaskToQuickReach: (task: RepoTaskItem, workingDir: string) => Promise<void>;
}) {
  return {
    handleCopyPath: (): void => {
      const r = deps.repo();
      if (r === '') {
        return;
      }
      void navigator.clipboard
        .writeText(formatCurrentDisplayPath(r))
        .then(() => toast.success('Project path copied'))
        .catch(() => toast.error('Copy failed'));
    },
    handleRevealInExplorer: (): void => {
      const r = deps.repo();
      if (r === '') {
        return;
      }
      void api.revealInExplorer(r).then((res) => {
        if (res.isErr()) {
          toast.error(res.error.message);
        }
      });
    },
    handleOpenInEditor: (): void => {
      if (deps.repo() !== '') {
        void deps.actions.openFileInExternalEditor('.');
      }
    },
    handleOpenTerminal: (): void => {
      const r = deps.repo();
      if (r !== '') {
        void deps.openTerminalDock(r);
      }
    },
    handleRunTask: (task: RepoTaskItem): void => {
      const r = deps.repo();
      if (r === '') {
        return;
      }
      if (!task.runner_available) {
        toast.warning(`${task.runner_bin || task.runner} not found on GUI PATH — running in shell`);
      }
      const workingDir = resolveTaskWorkingDir(r, task);
      void deps.runTerminalTask({
        repo: r,
        title: task.name,
        command: task.command,
        workingDir,
      });
    },
    handleCopyTaskCommand: (task: RepoTaskItem): void => {
      const fullCmd = buildTaskShellCommand(task);
      void navigator.clipboard
        .writeText(fullCmd)
        .then(() => toast.success(`Copied: ${fullCmd}`))
        .catch(() => toast.error('Copy failed'));
    },
    handlePinTask: (task: RepoTaskItem): void => {
      const r = deps.repo();
      if (r === '') {
        return;
      }
      const workingDir = resolveTaskWorkingDir(r, task);
      void deps.pinTaskToQuickReach(task, workingDir);
    },
    handleOpenFile: (fileRef: string): void => {
      void deps.actions.openEntity({ kind: 'file', id: fileRef });
    },
    handleOpenIssue: (issueId: string): void => {
      void deps.actions.openEntity({ kind: 'issue', id: issueId });
    },
    handleOpenMemory: (obsId: string): void => {
      void deps.actions.openEntity({ kind: 'observation', id: obsId });
    },
    handleOpenBoard: (boardId: string): void => {
      deps.actions.navigateCanvas({ boardId });
      deps.actions.setScreen('graph');
    },
    handleOpenScreen: (screen: Screen): void => {
      deps.actions.setScreen(screen);
    },
    handleSwitchProject: (path: string): void => {
      deps.actions.setCurrentRepo(path);
    },
    handleOpenExternalUrl: (url: string): void => {
      if (url.trim() !== '') {
        void api.openExternalURL(url);
      }
    },
    handleBrowseFolder: (): void => {
      void api.selectDirectory(deps.repo()).then((res) => {
        if (res.isErr()) {
          toast.error(res.error.message);
          return;
        }
        if (res.value !== '') {
          deps.actions.setCurrentRepo(res.value);
        }
      });
    },
  };
}
