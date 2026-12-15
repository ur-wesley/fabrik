import { createEffect, createSignal, onCleanup, type Accessor } from 'solid-js';
import type { AppState } from '../context/app-context';
import { isSessionWorking } from '../features/chats/chat-activity';
import { isClosedIssueStatus } from '../features/tasks/task-model';
import { useAppUpdatesStore } from '../stores/app-updates-store';
import { formatElapsedFromStart, shortModelLabel } from '../lib/format-metrics';
import type { HeaderBarBadges } from '../features/workspace/header-bar';
import { api } from '../lib/api';
import { fetchCanvasModels } from '../lib/queries';
import { useChatActivityStore } from '../stores/chat-activity-store';
import { useFlowStore } from '../stores/flow-store';
import type { createGraphStore } from '../stores/graph-store';
import type { QueueStore } from '../stores/queue-store';
import { useTerminalStore } from '../stores/terminal-store';
import type { CanvasACPSession, CanvasBoard, CanvasModel } from '../types/canvas';
import type { DropItem } from '../types/drop';
import type { Issue } from '../types/issue';

export interface UseShellPaletteDataOptions {
  readonly state: AppState;
  readonly activeBoardId: Accessor<string | null>;
  readonly activeProjectId: Accessor<string | null>;
  readonly activeProvider: Accessor<string>;
  readonly issues: Accessor<readonly Issue[]>;
  readonly scopedDropItems: Accessor<readonly DropItem[]>;
  readonly graphStore: ReturnType<typeof createGraphStore>;
  readonly queueStore: QueueStore;
}

function resolveActiveJobTitle(job: { readonly id: string; readonly title: string }): string {
  const stored = (job.title ?? '').trim();
  return stored !== '' ? stored : `Build · ${job.id}`;
}

function sequentialProgress(jobs: readonly { readonly status: string }[]): {
  readonly total: number;
  readonly completed: number;
} {
  const total = jobs.length;
  let completed = 0;
  for (const job of jobs) {
    if (job.status === 'done' || job.status === 'failed' || job.status === 'cancelled') {
      completed += 1;
    }
  }
  return { total, completed };
}

export function useShellPaletteData(opts: UseShellPaletteDataOptions) {
  const {
    state,
    activeBoardId,
    activeProjectId,
    activeProvider,
    issues,
    scopedDropItems,
    graphStore,
    queueStore,
  } = opts;
  const terminalStore = useTerminalStore();
  const chatActivityStore = useChatActivityStore();
  const flowStore = useFlowStore();
  const appUpdatesStore = useAppUpdatesStore();

  const [paletteSessions, setPaletteSessions] = createSignal<readonly CanvasACPSession[]>([]);
  const [paletteBoards, setPaletteBoards] = createSignal<readonly CanvasBoard[]>([]);
  const [paletteModels, setPaletteModels] = createSignal<readonly CanvasModel[]>([]);
  const [footerNowMs, setFooterNowMs] = createSignal(Date.now());
  let lastPaletteModelsProvider = '';
  let paletteModelsSeq = 0;
  let lastPaletteBoardId = '';
  let lastPaletteProjectId = '';
  let paletteWasOpen = false;
  let paletteSessionsSeq = 0;
  let paletteBoardsSeq = 0;

  createEffect(() => {
    const rawBoardId = activeBoardId();
    const rawProjectId = activeProjectId();
    const boardId = (rawBoardId ?? '').trim();
    const projectId = (rawProjectId ?? '').trim();
    const prov = activeProvider();
    const paletteOpen = state.commandPaletteOpen;
    const opening = paletteOpen && !paletteWasOpen;
    paletteWasOpen = paletteOpen;
    const boardChanged = boardId !== lastPaletteBoardId;
    if (boardChanged) {
      lastPaletteBoardId = boardId;
      paletteSessionsSeq += 1;
      setPaletteSessions([]);
    }
    const projectChanged = projectId !== lastPaletteProjectId;
    if (projectChanged) {
      lastPaletteProjectId = projectId;
      paletteBoardsSeq += 1;
      setPaletteBoards([]);
    }
    if (!paletteOpen) {
      return;
    }
    if (boardId !== '' && (boardChanged || opening)) {
      const seq = (paletteSessionsSeq += 1);
      void api.canvasListACPSessions(boardId).then(
        (res) => {
          if (
            res.isOk() &&
            seq === paletteSessionsSeq &&
            (activeBoardId() ?? '').trim() === boardId
          ) {
            setPaletteSessions(res.value);
          }
        },
        () => undefined,
      );
    }
    if (projectId !== '' && (projectChanged || opening)) {
      const seq = (paletteBoardsSeq += 1);
      void api.canvasListBoards(projectId).then(
        (res) => {
          if (
            res.isOk() &&
            seq === paletteBoardsSeq &&
            (activeProjectId() ?? '').trim() === projectId
          ) {
            setPaletteBoards(res.value);
          }
        },
        () => undefined,
      );
    }
    if (prov !== '') {
      if (prov !== lastPaletteModelsProvider) {
        lastPaletteModelsProvider = prov;
        setPaletteModels([]);
      }
      const seq = (paletteModelsSeq += 1);
      void fetchCanvasModels(prov)
        .then((models) => {
          if (seq === paletteModelsSeq && activeProvider() === prov) {
            setPaletteModels(models);
          }
        })
        .catch(() => undefined);
    }
  });

  const activeJob = () => queueStore.state.activeJob();

  createEffect(() => {
    if (activeJob()?.status !== 'running') {
      return;
    }
    setFooterNowMs(Date.now());
    const timer = window.setInterval(() => {
      setFooterNowMs(Date.now());
    }, 1000);
    onCleanup(() => {
      window.clearInterval(timer);
    });
  });

  const paletteThreads = () => {
    const act = chatActivityStore.activity();
    const thoughtsById = new Map(graphStore.state.thoughts().map((t) => [t.id, t]));
    return paletteSessions().map((s) => {
      let thoughtTitle = '';
      try {
        const parsed: unknown = JSON.parse(s.scope_json || '[]');
        if (Array.isArray(parsed) && typeof parsed[0] === 'string') {
          thoughtTitle = thoughtsById.get(parsed[0])?.title ?? '';
        }
      } catch {
        // Ignore malformed scope_json in palette preview.
      }
      return {
        id: s.id,
        boardId: s.board_id,
        title: (s.title ?? '').trim() || thoughtTitle || 'Untitled thread',
        provider: s.provider,
        model: s.model,
        agent: s.agent,
        thoughtTitle,
        lastMessageAt: s.last_message_at,
        working: isSessionWorking(act, s.id),
      };
    });
  };

  const paletteBranches = () =>
    graphStore.state.branches().map((b) => ({
      id: b.id,
      name: b.name,
      status: b.status,
    }));

  const paletteNodes = (): readonly {
    readonly id: string;
    readonly title: string;
    readonly kind: string;
  }[] =>
    graphStore.state.thoughts().map((t) => ({
      id: t.id,
      title: t.title !== '' ? t.title : t.id,
      kind: t.kind,
    }));

  const paletteIssues = (): readonly {
    readonly id: string;
    readonly title: string;
    readonly status: string;
  }[] => issues().map((issue) => ({ id: issue.id, title: issue.title, status: issue.status }));

  const dropCount = (): number => scopedDropItems().filter((it) => it.status === 'unsorted').length;

  const pendingOutcomes = (): number =>
    graphStore.state.outcomes().filter((o) => o.status === 'pending').length;

  const tasksCount = (): number =>
    issues().filter((issue) => !isClosedIssueStatus(issue.status)).length;

  const activeFlowCount = (): number => flowStore.activeFlowCountForRepo(state.currentRepo);

  const activeFlowsByRepo = (): Readonly<Record<string, number>> => flowStore.activeFlowsByRepo();

  const badges = (): HeaderBarBadges => ({
    drop: dropCount(),
    flows: activeFlowCount(),
    chats: chatActivityStore.activeChatsByRepo()[state.currentRepo ?? ''] ?? 0,
    next: pendingOutcomes(),
    tasks: tasksCount(),
    settings: appUpdatesStore.totalUpdateCount(),
  });

  const activeJobLabel = (): string | null => {
    const running = queueStore.state.runningJobs();
    if (running.length > 1) {
      const seq = queueStore.state.runningSequential()[0];
      const lead = seq ?? running[0];
      if (lead !== undefined) {
        return `${resolveActiveJobTitle(lead)} (+${running.length - 1} active)`;
      }
    }
    const job = activeJob();
    if (job === null) {
      return null;
    }
    const modelSuffix = job.model !== '' ? ` · ${shortModelLabel(job.model)}` : '';
    return `${resolveActiveJobTitle(job)}${modelSuffix}`;
  };

  const activeJobElapsed = (): string | null => {
    const job = activeJob();
    if (job === null) {
      return null;
    }
    const progress = sequentialProgress(queueStore.state.sequential());
    const countSuffix = progress.total > 0 ? ` (${progress.completed}/${progress.total})` : '';
    if (job.status === 'running') {
      const elapsed = formatElapsedFromStart(job.started_at, footerNowMs());
      return (elapsed !== '' ? elapsed : 'running').concat(countSuffix);
    }
    if (queueStore.state.paused()) {
      return 'paused'.concat(countSuffix);
    }
    return 'queued'.concat(countSuffix);
  };

  const parallelCount = (): number => {
    const par = queueStore.state.parallel();
    const activePar = par.filter((j) => j.status === 'running' || j.status === 'queued').length;
    return activePar > 0 ? activePar : par.length;
  };

  const activeQueueByRepo = (): Readonly<Record<string, number>> =>
    queueStore.state.runningByRepo();

  const activeChatsByRepo = (): Readonly<Record<string, number>> =>
    chatActivityStore.activeChatsByRepo();

  const terminalMaximized = (): boolean =>
    terminalStore.dock().open &&
    (terminalStore.dock().placement ?? 'bottom') === 'bottom' &&
    terminalStore.dock().maximized;

  return {
    paletteModels,
    paletteBoards,
    paletteThreads,
    paletteBranches,
    paletteNodes,
    paletteIssues,
    tasksCount,
    badges,
    activeJob,
    activeJobLabel,
    activeJobElapsed,
    parallelCount,
    activeQueueByRepo,
    activeFlowsByRepo,
    activeChatsByRepo,
    terminalMaximized,
  };
}
