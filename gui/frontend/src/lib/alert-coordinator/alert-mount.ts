import { logger } from '@ur-wesley/ts-prelude/log';
import { Events } from '@wailsio/runtime';
import {
  CANVAS_EVENT_CHAT_DONE,
  CANVAS_EVENT_CHAT_ERROR,
  CANVAS_EVENT_CHAT_PATCH,
} from '../../types/canvas';
import { FLOW_EVENT_STEP_STREAM, FLOW_EVENT_UPDATED } from '../../types/flow';
import { TERMINAL_EVENT_STATE, type TerminalSessionInfo } from '../../types/terminal';
import type { Screen } from '../../types/workspace';
import {
  useNotificationCenter,
  type NotificationItem,
  type NotificationSource,
} from '../../stores/notification-center-store';
import { useNotificationPrefs } from '../../stores/notification-prefs';
import { isWindowFocused } from '../../stores/window-focus';
import { api } from '../api';
import { playCalmSound } from '../calm-sounds';
import { normalizeProjectRepoPath } from '../canvas-project';
import { routeChatOpen } from '../chat-open-route';
import {
  classifyChatDoneAlert,
  classifyChatErrorAlert,
  classifyChatPatchAlert,
  resolveChatPatchResolveKey,
} from './alert-classifiers-chat';
import {
  classifyFlowNotifyAlert,
  classifyFlowStepAlert,
  classifyFlowUpdatedAlert,
  classifyQueueUpdateAlert,
} from './alert-classifiers-queue-flow';
import { classifyTerminalTransitionAlert } from './alert-classifiers-terminal';
import { dispatchAlert } from './alert-dispatch';
import {
  EVENT_FLOW_NOTIFY,
  EVENT_NOTIFICATION_CLICKED,
  EVENT_QUEUE_UPDATED,
  type AlertDescriptor,
  type AlertDispatchDeps,
  type NotificationClickPayload,
} from './alert-types';
import {
  isDoneEnvelope,
  isErrorEnvelope,
  isFlowNotifyPayload,
  isFlowStepPayload,
  isFlowUpdatedPayload,
  isNotificationClickPayload,
  isPatchEnvelope,
  isQueueUpdatedPayload,
  isTerminalStatePayload,
} from './alert-envelope-guards';

const alertLog = logger.withTag('alerts');

export interface AlertViewedSnapshot {
  readonly screen?: Screen;
  readonly repo: string | null | undefined;
  readonly activeSessionId?: string | null;
  readonly activeGraphSessionId?: string | null;
  readonly visibleTerminalSessionIds?: readonly string[];
  readonly isFocused?: boolean;
}

export function isDescriptorViewed(
  descriptor: AlertDescriptor,
  current: AlertViewedSnapshot,
): boolean {
  if (!(current.isFocused ?? isWindowFocused())) {
    return false;
  }
  const currentRepo = normalizeProjectRepoPath(current.repo);
  const targetRepo = normalizeProjectRepoPath(descriptor.repoPath);
  if (targetRepo !== '' && currentRepo !== targetRepo) {
    return false;
  }
  if (descriptor.inboxKind === 'quota' && current.screen === 'settings') {
    return true;
  }
  if (descriptor.source === 'chat') {
    const sessionId = (descriptor.sessionId ?? '').trim();
    if (sessionId === '') {
      return false;
    }
    if (current.screen === 'chats') {
      return (current.activeSessionId ?? '').trim() === sessionId;
    }
    if (current.screen === 'graph') {
      return (current.activeGraphSessionId ?? '').trim() === sessionId;
    }
    return false;
  }
  if (descriptor.source === 'terminal') {
    const terminalSessionId = (descriptor.terminalSessionId ?? '').trim();
    if (terminalSessionId === '') {
      return false;
    }
    return (current.visibleTerminalSessionIds ?? []).includes(terminalSessionId);
  }
  if (descriptor.source === 'queue') {
    return current.screen === 'chats';
  }
  if (descriptor.source === 'flow') {
    return current.screen === 'flows';
  }
  return false;
}

export interface AutoReadViewSnapshot {
  readonly screen: Screen;
  readonly repo: string | null | undefined;
  readonly activeChatSessionId?: string | null;
  readonly activeGraphChatSessionId?: string | null;
  readonly visibleTerminalSessionIds?: readonly string[];
  readonly isFocused: boolean;
}

export type AutoReadAction =
  | { readonly type: 'sessionRead'; readonly sessionId: string }
  | { readonly type: 'terminalRead'; readonly terminalSessionId: string }
  | {
      readonly type: 'sourceRead';
      readonly source: NotificationSource;
      readonly repoPath: string | null;
    }
  | { readonly type: 'markRead'; readonly notificationId: string };

/**
 * Pure planner for the shell auto-read effect: given unread inbox rows and the
 * currently viewed location, return the scoped RPCs worth firing. Emits nothing
 * when the window is unfocused or no unread row matches the viewed origin.
 */
export function planAutoReadActions(
  items: readonly NotificationItem[],
  view: AutoReadViewSnapshot,
): readonly AutoReadAction[] {
  if (!view.isFocused) {
    return [];
  }
  const currentRepo = normalizeProjectRepoPath(view.repo);
  const activeChat = (view.activeChatSessionId ?? '').trim();
  const activeGraph = (view.activeGraphChatSessionId ?? '').trim();
  const visibleTerminalIds = new Set(view.visibleTerminalSessionIds ?? []);
  const sessionReads = new Set<string>();
  const terminalReads = new Set<string>();
  const notificationReads: string[] = [];
  let queueRead = false;
  let flowRead = false;

  for (const item of items) {
    if (item.read) {
      continue;
    }
    const itemRepo = normalizeProjectRepoPath(item.repoPath);
    if (itemRepo !== '' && itemRepo !== currentRepo) {
      continue;
    }
    if (item.kind === 'quota') {
      if (view.screen === 'settings') {
        notificationReads.push(item.id);
      }
      continue;
    }
    if (item.source === 'chat') {
      const sessionId = item.sessionId.trim();
      if (sessionId === '') {
        continue;
      }
      if (view.screen === 'chats' && activeChat !== '' && sessionId === activeChat) {
        sessionReads.add(sessionId);
      } else if (view.screen === 'graph' && activeGraph !== '' && sessionId === activeGraph) {
        sessionReads.add(sessionId);
      }
      continue;
    }
    if (item.source === 'terminal') {
      const terminalSessionId = item.terminalSessionId.trim();
      if (terminalSessionId !== '' && visibleTerminalIds.has(terminalSessionId)) {
        terminalReads.add(terminalSessionId);
      }
      continue;
    }
    if (item.source === 'queue') {
      if (view.screen === 'chats') {
        queueRead = true;
      }
      continue;
    }
    if (item.source === 'flow' && view.screen === 'flows') {
      flowRead = true;
    }
  }

  const actions: AutoReadAction[] = [];
  for (const sessionId of sessionReads) {
    actions.push({ type: 'sessionRead', sessionId });
  }
  for (const terminalSessionId of terminalReads) {
    actions.push({ type: 'terminalRead', terminalSessionId });
  }
  if (queueRead) {
    actions.push({ type: 'sourceRead', source: 'queue', repoPath: view.repo ?? null });
  }
  if (flowRead) {
    actions.push({ type: 'sourceRead', source: 'flow', repoPath: view.repo ?? null });
  }
  for (const notificationId of notificationReads) {
    actions.push({ type: 'markRead', notificationId });
  }
  return actions;
}

export function recordInbox(descriptor: AlertDescriptor, markRead: boolean): void {
  useNotificationCenter().record({
    dedupeKey: descriptor.dedupeKey,
    kind: descriptor.inboxKind,
    source: descriptor.source,
    title: descriptor.title,
    subtitle: descriptor.subtitle,
    body: descriptor.body,
    repoPath: descriptor.repoPath,
    boardId: descriptor.boardId,
    screen: descriptor.screen,
    sessionId: descriptor.sessionId,
    jobId: descriptor.jobId,
    runId: descriptor.runId,
    flowSlug: descriptor.flowSlug,
    thoughtId: descriptor.thoughtId,
    issueId: descriptor.issueId,
    terminalSessionId: descriptor.terminalSessionId,
    markRead,
  });
}

export function mountAlertCoordinator(options: {
  readonly onNavigateScreen: (screen: Screen) => void;
  readonly onOpenNotificationTarget?: (payload: NotificationClickPayload) => void;
  readonly getCurrentRepo?: () => string | null;
  readonly getCurrentScreen?: () => Screen;
  readonly getActiveSessionId?: () => string | null;
  readonly getActiveGraphSessionId?: () => string | null;
  readonly getVisibleTerminalSessionIds?: () => readonly string[];
  readonly isTerminalSessionFocused?: (sessionId: string, repoPath: string) => boolean;
}): () => void {
  const store = useNotificationPrefs();
  const inbox = useNotificationCenter();
  const seenKeys = new Set<string>();
  const terminalPrevById = new Map<string, TerminalSessionInfo>();
  const flowRepoByRunId = new Map<string, string>();

  const viewed = (descriptor: AlertDescriptor): boolean =>
    isDescriptorViewed(descriptor, {
      screen: options.getCurrentScreen?.(),
      repo: options.getCurrentRepo?.(),
      activeSessionId: options.getActiveSessionId?.(),
      activeGraphSessionId: options.getActiveGraphSessionId?.(),
      visibleTerminalSessionIds: options.getVisibleTerminalSessionIds?.(),
      isFocused: isWindowFocused(),
    });

  const deps: AlertDispatchDeps = {
    getPrefs: () => store.prefs(),
    isWindowFocused,
    playSound: playCalmSound,
    notifyOS: (payload) => {
      void api.notifyOS(payload).then((res) => {
        if (res.isErr()) {
          alertLog.warn('Desktop notification failed', res.error.message);
        }
      });
    },
    seenKeys,
    isDescriptorViewed: viewed,
    recordInbox,
  };

  const unsubs: (() => void)[] = [];
  try {
    unsubs.push(
      Events.On(CANVAS_EVENT_CHAT_PATCH, (payload) => {
        if (!isPatchEnvelope(payload.data)) {
          return;
        }
        const resolveKey = resolveChatPatchResolveKey(payload.data);
        if (resolveKey !== null) {
          inbox.resolveByDedupeKey(resolveKey);
        }
        dispatchAlert(classifyChatPatchAlert(payload.data), deps);
      }),
    );
    unsubs.push(
      Events.On(CANVAS_EVENT_CHAT_DONE, (payload) => {
        if (isDoneEnvelope(payload.data)) {
          dispatchAlert(classifyChatDoneAlert(payload.data), deps);
        }
      }),
    );
    unsubs.push(
      Events.On(CANVAS_EVENT_CHAT_ERROR, (payload) => {
        if (isErrorEnvelope(payload.data)) {
          dispatchAlert(classifyChatErrorAlert(payload.data), deps);
        }
      }),
    );
    unsubs.push(
      Events.On(EVENT_QUEUE_UPDATED, (payload) => {
        if (isQueueUpdatedPayload(payload.data)) {
          dispatchAlert(classifyQueueUpdateAlert(payload.data), deps);
        }
      }),
    );
    unsubs.push(
      Events.On(FLOW_EVENT_UPDATED, (payload) => {
        if (!isFlowUpdatedPayload(payload.data)) {
          return;
        }
        const runId = payload.data.id.trim();
        const repoPath = (payload.data.repo_path ?? '').trim();
        if (runId !== '' && repoPath !== '') {
          flowRepoByRunId.set(runId, repoPath);
        }
        const st = payload.data.status.trim().toLowerCase();
        if (st === 'running' || st === 'passed' || st === 'failed' || st === 'cancelled') {
          inbox.resolveByDedupeKey(`flow:${payload.data.id}:waiting_human`);
        }
        if (runId !== '' && (st === 'passed' || st === 'failed' || st === 'cancelled')) {
          flowRepoByRunId.delete(runId);
        }
        dispatchAlert(classifyFlowUpdatedAlert(payload.data), deps);
      }),
    );
    unsubs.push(
      Events.On(FLOW_EVENT_STEP_STREAM, (payload) => {
        if (isFlowStepPayload(payload.data)) {
          const runId = payload.data.run_id.trim();
          const repoPath = (payload.data.repo_path ?? '').trim();
          if (runId !== '' && repoPath !== '') {
            flowRepoByRunId.set(runId, repoPath);
          }
          const fallbackRepo = runId !== '' ? (flowRepoByRunId.get(runId) ?? '') : '';
          dispatchAlert(classifyFlowStepAlert(payload.data, fallbackRepo), deps);
        }
      }),
    );
    unsubs.push(
      Events.On(EVENT_FLOW_NOTIFY, (payload) => {
        if (isFlowNotifyPayload(payload.data)) {
          const runId = payload.data.run_id.trim();
          const fallbackRepo = runId !== '' ? (flowRepoByRunId.get(runId) ?? '') : '';
          dispatchAlert(classifyFlowNotifyAlert(payload.data, fallbackRepo), deps);
        }
      }),
    );
    unsubs.push(
      Events.On(TERMINAL_EVENT_STATE, (payload) => {
        if (!isTerminalStatePayload(payload.data)) {
          return;
        }
        const next = payload.data.session;
        const prev = terminalPrevById.get(next.id);
        terminalPrevById.set(next.id, next);
        const alert = classifyTerminalTransitionAlert(prev, next);
        if (alert === null) {
          return;
        }
        if (
          isWindowFocused() &&
          options.isTerminalSessionFocused?.(next.id, next.repo_path) === true
        ) {
          return;
        }
        dispatchAlert(alert, deps);
      }),
    );
    unsubs.push(
      Events.On(EVENT_NOTIFICATION_CLICKED, (payload) => {
        if (!isNotificationClickPayload(payload.data)) {
          return;
        }
        if (options.onOpenNotificationTarget !== undefined) {
          options.onOpenNotificationTarget(payload.data);
          return;
        }
        if (payload.data.screen === 'chats') {
          routeChatOpen({
            threadId: payload.data.session_id,
            navigate: () => options.onNavigateScreen('chats'),
          });
        } else if (payload.data.screen === 'flows') {
          options.onNavigateScreen(payload.data.screen);
        }
      }),
    );
  } catch {
    /* non-Wails dev runtime */
  }

  return () => {
    for (const off of unsubs) {
      try {
        off();
      } catch {
        /* already unsubscribed */
      }
    }
  };
}
