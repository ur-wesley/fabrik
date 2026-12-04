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
import { useNotificationCenter } from '../../stores/notification-center-store';
import { useNotificationPrefs } from '../../stores/notification-prefs';
import { api, isWailsRuntime } from '../api';
import { playCalmSound } from '../calm-sounds';
import { normalizeProjectRepoPath } from '../canvas-project';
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
import { defaultIsWindowFocused, dispatchAlert } from './alert-dispatch';
import {
  EVENT_FLOW_NOTIFY,
  EVENT_NOTIFICATION_CLICKED,
  EVENT_QUEUE_UPDATED,
  EVENT_WINDOW_FOCUS_CHANGED,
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
  isWindowFocusPayload,
} from './alert-envelope-guards';

const alertLog = logger.withTag('alerts');

export function isDescriptorViewed(
  descriptor: AlertDescriptor,
  current: {
    readonly screen?: Screen;
    readonly repo: string | null | undefined;
    readonly activeSessionId?: string | null;
    readonly isFocused?: boolean;
  },
): boolean {
  if (!(current.isFocused ?? defaultIsWindowFocused())) {
    return false;
  }
  const currentRepo = normalizeProjectRepoPath(current.repo);
  const targetRepo = normalizeProjectRepoPath(descriptor.repoPath);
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
  readonly onOpenNotificationTarget?: (payload: NotificationClickPayload) => void;
  readonly getCurrentRepo?: () => string | null;
  readonly getCurrentScreen?: () => Screen;
  readonly getActiveSessionId?: () => string | null;
  readonly isTerminalSessionFocused?: (sessionId: string, repoPath: string) => boolean;
}): () => void {
  const store = useNotificationPrefs();
  const inbox = useNotificationCenter();
  const seenKeys = new Set<string>();
  const terminalPrevById = new Map<string, TerminalSessionInfo>();
  const flowRepoByRunId = new Map<string, string>();
  let nativeFocused: boolean | null = null;
  let disposed = false;

  const isWindowFocused = (): boolean =>
    nativeFocused !== null ? nativeFocused : defaultIsWindowFocused();

  if (isWailsRuntime()) {
    void api.isWindowFocused().then((res) => {
      if (!disposed && res.isOk()) {
        nativeFocused = res.value;
      }
    });
  }

  const viewed = (descriptor: AlertDescriptor): boolean =>
    isDescriptorViewed(descriptor, {
      screen: options.getCurrentScreen?.(),
      repo: options.getCurrentRepo?.(),
      activeSessionId: options.getActiveSessionId?.(),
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
      Events.On(EVENT_WINDOW_FOCUS_CHANGED, (payload) => {
        if (isWindowFocusPayload(payload.data)) {
          nativeFocused = payload.data.focused;
        }
      }),
    );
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
        if (
          payload.data.screen === 'chats' ||
          payload.data.screen === 'tracker' ||
          payload.data.screen === 'flows'
        ) {
          options.onNavigateScreen(payload.data.screen);
        }
      }),
    );
  } catch {
    /* non-Wails dev runtime */
  }

  return () => {
    disposed = true;
    for (const off of unsubs) {
      try {
        off();
      } catch {
        /* already unsubscribed */
      }
    }
  };
}
