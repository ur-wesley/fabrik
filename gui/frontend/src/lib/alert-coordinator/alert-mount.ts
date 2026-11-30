import { Events } from '@wailsio/runtime';
import {
  CANVAS_EVENT_CHAT_DONE,
  CANVAS_EVENT_CHAT_ERROR,
  CANVAS_EVENT_CHAT_PATCH,
} from '../../types/canvas';
import { FLOW_EVENT_STEP_STREAM, FLOW_EVENT_UPDATED } from '../../types/flow';
import { TERMINAL_EVENT_STATE, type TerminalSessionInfo } from '../../types/terminal';
import type { Screen } from '../../types/workspace';
import { useNotificationCenter } from '../../stores/notification-center-store';
import { useNotificationPrefs } from '../../stores/notification-prefs';
import { api } from '../api';
import { playCalmSound } from '../calm-sounds';
import { normalizeRepoPath } from '../canvas-project';
import {
  classifyChatDoneAlert,
  classifyChatErrorAlert,
  classifyChatPatchAlert,
  resolveChatPatchResolveKey,
} from './alert-classifiers-chat';
import {
  classifyFlowStepAlert,
  classifyFlowUpdatedAlert,
  classifyQueueUpdateAlert,
} from './alert-classifiers-queue-flow';
import { classifyTerminalTransitionAlert } from './alert-classifiers-terminal';
import { defaultIsWindowFocused, dispatchAlert } from './alert-dispatch';
import {
  EVENT_NOTIFICATION_CLICKED,
  EVENT_QUEUE_UPDATED,
  type AlertDescriptor,
  type AlertDispatchDeps,
} from './alert-types';
import {
  isDoneEnvelope,
  isErrorEnvelope,
  isFlowStepPayload,
  isFlowUpdatedPayload,
  isNotificationClickPayload,
  isPatchEnvelope,
  isQueueUpdatedPayload,
  isTerminalStatePayload,
} from './alert-envelope-guards';

export function isDescriptorViewed(
  descriptor: AlertDescriptor,
  current: {
    readonly screen?: Screen;
    readonly repo: string | null | undefined;
    readonly activeSessionId?: string | null;
  },
): boolean {
  if (!defaultIsWindowFocused()) {
    return false;
  }
  const currentRepo = normalizeRepoPath(current.repo);
  const targetRepo = normalizeRepoPath(descriptor.repoPath);
  if (targetRepo !== '' && currentRepo !== targetRepo) {
    return false;
  }
  if (descriptor.source === 'chat') {
    const inChatView = current.screen === 'chats';
    const activeSid = current.activeSessionId;
    if (inChatView && activeSid && descriptor.sessionId === activeSid) {
      return true;
    }
    return false;
  }
  if (descriptor.source === 'queue') {
    return current.screen === 'tracker';
  }
  if (descriptor.source === 'flow') {
    return current.screen === 'flows';
  }
  return false;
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
  readonly getCurrentRepo?: () => string | null;
  readonly getCurrentScreen?: () => Screen;
  readonly getActiveSessionId?: () => string | null;
  readonly isTerminalSessionFocused?: (sessionId: string, repoPath: string) => boolean;
}): () => void {
  const store = useNotificationPrefs();
  const inbox = useNotificationCenter();
  const seenKeys = new Set<string>();
  const terminalPrevById = new Map<string, TerminalSessionInfo>();

  const viewed = (descriptor: AlertDescriptor): boolean =>
    isDescriptorViewed(descriptor, {
      screen: options.getCurrentScreen?.(),
      repo: options.getCurrentRepo?.(),
      activeSessionId: options.getActiveSessionId?.(),
    });

  const deps: AlertDispatchDeps = {
    getPrefs: () => store.prefs(),
    isWindowFocused: defaultIsWindowFocused,
    playSound: playCalmSound,
    notifyOS: (payload) => {
      void api.notifyOS(payload);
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
        const st = payload.data.status.trim().toLowerCase();
        if (st === 'running' || st === 'passed' || st === 'failed' || st === 'cancelled') {
          inbox.resolveByDedupeKey(`flow:${payload.data.id}:waiting_human`);
        }
        dispatchAlert(classifyFlowUpdatedAlert(payload.data), deps);
      }),
    );
    unsubs.push(
      Events.On(FLOW_EVENT_STEP_STREAM, (payload) => {
        if (isFlowStepPayload(payload.data)) {
          dispatchAlert(classifyFlowStepAlert(payload.data), deps);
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
        if (options.isTerminalSessionFocused?.(next.id, next.repo_path) === true) {
          return;
        }
        dispatchAlert(alert, deps);
      }),
    );
    unsubs.push(
      Events.On(EVENT_NOTIFICATION_CLICKED, (payload) => {
        if (
          isNotificationClickPayload(payload.data) &&
          (payload.data.screen === 'chats' ||
            payload.data.screen === 'tracker' ||
            payload.data.screen === 'flows')
        ) {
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
