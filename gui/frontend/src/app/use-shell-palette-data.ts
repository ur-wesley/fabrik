import { createEffect, createSignal, onCleanup, type Accessor } from 'solid-js';
import type { AppState } from '../context/app-context';
import { isSessionWorking } from '../features/chats/chat-activity';
import { isClosedIssueStatus } from '../features/tasks/task-model';
import {
  computeQueueProgress,
  formatElapsedFromStart,
  resolveQueueJobTitle,
  shortModelLabel,
} from '../features/tracker/queue-progress';
import type { HeaderBarBadges } from '../features/workspace/header-bar';
import { api } from '../lib/api';
import { useChatActivityStore } from '../stores/chat-activity-store';
import { useFlowStore } from '../stores/flow-store';
import type { createGraphStore } from '../stores/graph-store';
import type { QueueStore } from '../stores/queue-store';
import { normalizeTerminalRepoKey, useTerminalStore } from '../stores/terminal-store';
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

  const [paletteSessions, setPaletteSessions] = createSignal<readonly CanvasACPSession[]>([]);
  const [paletteBoards, setPaletteBoards] = createSignal<readonly CanvasBoard[]>([]);
  const [paletteModels, setPaletteModels] = createSignal<readonly CanvasModel[]>([]);
  const [footerNowMs, setFooterNowMs] = createSignal(Date.now());

  createEffect(() => {
    if (!state.commandPaletteOpen) {
      return;
    }
    const pid = activeProjectId();
    const bid = activeBoardId();
    const prov = activeProvider();
    if (bid !== null && bid !== '') {
      void api.canvasListACPSessions(bid).then((res) => {
        if (res.isOk()) {
          setPaletteSessions(res.value);
        }
      });
    }
    if (pid !== null && pid !== '') {
      void api.canvasListBoards(pid).then((res) => {
        if (res.isOk()) {
          setPaletteBoards(res.value);
        }
      });
    }
    if (prov !== '') {
      void api.canvasListModels(prov).then((res) => {
        if (res.isOk()) {
          setPaletteModels(res.value);
        }
      });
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

  const trackerCount = (): number =>
    queueStore.state.jobs().filter((job) => job.status === 'running' || job.status === 'queued')
      .length;

  const pendingOutcomes = (): number =>
    graphStore.state.outcomes().filter((o) => o.status === 'pending').length;

  const tasksCount = (): number =>
    issues().filter((issue) => !isClosedIssueStatus(issue.status)).length;

  const activeFlowCount = (): number => {
    const st = flowStore.runStatus();
    return st === 'running' || st === 'waiting_human' ? 1 : 0;
  };

  const badges = (): HeaderBarBadges => ({
    drop: dropCount(),
    flows: activeFlowCount(),
    tracker: trackerCount(),
    next: pendingOutcomes(),
    tasks: tasksCount(),
  });

  const activeJobLabel = (): string | null => {
    const running = queueStore.state.runningJobs();
    if (running.length > 1) {
      const seq = queueStore.state.runningSequential()[0];
      const lead = seq ?? running[0];
      if (lead !== undefined) {
        return `${resolveQueueJobTitle(lead)} (+${running.length - 1} active)`;
      }
    }
    const job = activeJob();
    if (job === null) {
      return null;
    }
    const modelSuffix = job.model !== '' ? ` · ${shortModelLabel(job.model)}` : '';
    return `${resolveQueueJobTitle(job)}${modelSuffix}`;
  };

  const activeJobElapsed = (): string | null => {
    const job = activeJob();
    if (job === null) {
      return null;
    }
    const progress = computeQueueProgress(queueStore.state.sequential());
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

  const activeQueueByRepo = (): Readonly<Record<string, number>> => {
    const counts: Record<string, number> = {};
    for (const job of queueStore.state.jobs()) {
      if (job.status !== 'running') {
        continue;
      }
      const key = normalizeTerminalRepoKey(
        job.repo_path !== '' ? job.repo_path : state.currentRepo,
      );
      if (key !== '') {
        counts[key] = (counts[key] ?? 0) + 1;
      }
    }
    return counts;
  };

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
    terminalMaximized,
  };
}
