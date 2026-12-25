import { normalizeProjectRepoPath } from './canvas-project';
import { routeChatOpen } from './chat-open-route';
import { isScreen, type Screen } from '../types/workspace';
import type { NotificationSource } from '../stores/notification-center-store';

export interface NotificationNavigationTarget {
  readonly id?: string;
  readonly dedupeKey?: string;
  readonly source?: string;
  readonly screen?: string;
  readonly repoPath?: string;
  readonly boardId?: string;
  readonly sessionId?: string;
  readonly flowSlug?: string;
  readonly terminalSessionId?: string;
}

export interface NotificationNavigationDeps {
  readonly getCurrentRepo: () => string | null;
  readonly setCurrentRepo: (repoPath: string) => void;
  readonly setScreen: (screen: Screen) => void;
  readonly navigateCanvas: (patch: {
    readonly boardId?: string | null;
    readonly sessionId?: string | null;
  }) => void;
  readonly openTerminalDock: (repoPath: string | null) => Promise<unknown>;
  readonly selectTerminalTabBySession: (repoPath: string, sessionId: string) => void;
  readonly loadWorkflowBySlug: (slug: string) => Promise<unknown>;
  readonly markReadById?: (id: string) => void;
  readonly markSessionRead?: (sessionId: string) => void;
  readonly markTerminalSessionRead?: (terminalSessionId: string) => void;
  readonly markSourceRead?: (source: NotificationSource, repoPath?: string | null) => void;
}

function markTargetRead(
  target: NotificationNavigationTarget,
  deps: NotificationNavigationDeps,
): void {
  const id = (target.id ?? '').trim();
  const sid = (target.sessionId ?? '').trim();
  const tid = (target.terminalSessionId ?? '').trim();
  const src = (target.source ?? '').trim();
  const repo = (target.repoPath ?? '').trim();

  if (id !== '' && !id.startsWith('fabrik-')) {
    deps.markReadById?.(id);
  }
  if (sid !== '') {
    deps.markSessionRead?.(sid);
  }
  if (tid !== '') {
    deps.markTerminalSessionRead?.(tid);
  }
  if (src === 'queue' || src === 'flow') {
    deps.markSourceRead?.(src, repo !== '' ? repo : deps.getCurrentRepo());
  }
}

export function navigateToNotificationTarget(
  target: NotificationNavigationTarget,
  deps: NotificationNavigationDeps,
): void {
  markTargetRead(target, deps);

  const currentRepo = deps.getCurrentRepo();
  const targetRepo = (target.repoPath ?? '').trim();
  if (
    targetRepo !== '' &&
    normalizeProjectRepoPath(targetRepo) !== normalizeProjectRepoPath(currentRepo)
  ) {
    deps.setCurrentRepo(targetRepo);
  }

  const source = (target.source ?? '').trim();
  if (source === 'terminal') {
    const repoForTerm = targetRepo !== '' ? targetRepo : currentRepo;
    const terminalSessionId = (target.terminalSessionId ?? '').trim();
    void deps.openTerminalDock(repoForTerm || null).then(() => {
      if (terminalSessionId !== '' && repoForTerm) {
        deps.selectTerminalTabBySession(repoForTerm, terminalSessionId);
      }
    });
    return;
  }

  if (source === 'chat') {
    const boardId = (target.boardId ?? '').trim();
    const sessionId = (target.sessionId ?? '').trim();
    routeChatOpen({
      threadId: sessionId,
      navigate: () => {
        deps.navigateCanvas({
          boardId: boardId !== '' ? boardId : null,
          sessionId: sessionId !== '' ? sessionId : null,
        });
        deps.setScreen('chats');
      },
    });
    return;
  }

  if (source === 'queue') {
    routeChatOpen({ navigate: () => deps.setScreen('chats') });
    return;
  }

  if (source === 'flow') {
    const flowSlug = (target.flowSlug ?? '').trim();
    if (flowSlug !== '') {
      void deps.loadWorkflowBySlug(flowSlug);
    }
    deps.setScreen('flows');
    return;
  }

  const screen = (target.screen ?? '').trim();
  if (isScreen(screen)) {
    if (screen === 'chats') {
      routeChatOpen({
        threadId: target.sessionId,
        navigate: () => deps.setScreen('chats'),
      });
    } else {
      deps.setScreen(screen);
    }
  }
}
