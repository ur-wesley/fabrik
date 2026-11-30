import { Events } from '@wailsio/runtime';
import { api, type DesktopNotificationPayload } from './api';
import { playCalmSound, type CalmSoundId, type PlayCalmSoundOptions } from './calm-sounds';
import { normalizeRepoPath } from './canvas-project';
import {
  useNotificationCenter,
  type NotificationKind,
  type NotificationSource,
  type NotificationTargetScreen,
} from '../stores/notification-center-store';
import {
  useNotificationPrefs,
  type AlertEventKind,
  type NotificationPrefs,
} from '../stores/notification-prefs';
import type { QueueUpdatedPayload } from '../stores/queue-live-events';
import {
  CANVAS_EVENT_CHAT_DONE,
  CANVAS_EVENT_CHAT_ERROR,
  CANVAS_EVENT_CHAT_PATCH,
  type CanvasChatDoneEnvelope,
  type CanvasChatErrorEnvelope,
  type CanvasChatPatchEnvelope,
} from '../types/canvas';
import {
  FLOW_EVENT_STEP_STREAM,
  FLOW_EVENT_UPDATED,
  type WorkflowEventPayload,
} from '../types/flow';
import {
  TERMINAL_EVENT_STATE,
  type TerminalSessionInfo,
  type TerminalStateEvent,
} from '../types/terminal';
import type { Screen } from '../types/workspace';

export const EVENT_QUEUE_UPDATED = 'canvas-queue-updated';
export const EVENT_NOTIFICATION_CLICKED = 'fabrik-notification-clicked';

export type CanvasQueueUpdatedPayload = QueueUpdatedPayload & {
  readonly board_id: string;
  readonly job_id: string;
  readonly event: string;
  readonly status: string;
};

export interface FlowUpdatedAlertPayload {
  readonly id: string;
  readonly status: string;
  readonly repo_path?: string;
  readonly board_id?: string;
  readonly workflow_id?: string;
  readonly slug?: string;
  readonly title?: string;
  readonly node_id?: string;
}

export interface NotificationClickPayload {
  readonly id?: string;
  readonly screen?: string;
  readonly thread_id?: string;
}

export interface AlertDescriptor {
  readonly alertKind: AlertEventKind;
  readonly inboxKind: NotificationKind;
  readonly source: NotificationSource;
  readonly dedupeKey: string;
  readonly id: string;
  readonly title: string;
  readonly subtitle: string;
  readonly body: string;
  readonly repoPath: string;
  readonly boardId: string;
  readonly threadId: string;
  readonly screen: NotificationTargetScreen;
  readonly sessionId?: string;
  readonly jobId?: string;
  readonly runId?: string;
  readonly flowSlug?: string;
  readonly thoughtId?: string;
  readonly issueId?: string;
  readonly terminalSessionId?: string;
}

export interface AlertDispatchDeps {
  readonly getPrefs: () => NotificationPrefs;
  readonly isWindowFocused: () => boolean;
  readonly playSound: (
    preset: CalmSoundId,
    volume: number,
    options?: PlayCalmSoundOptions,
  ) => boolean;
  readonly notifyOS: (payload: DesktopNotificationPayload) => void;
  readonly seenKeys?: Set<string>;
  readonly isDescriptorViewed?: (descriptor: AlertDescriptor) => boolean;
  readonly recordInbox?: (descriptor: AlertDescriptor, markRead: boolean) => void;
}

const MAX_SEEN_KEYS = 200;

function trimPreview(raw: string, maxLen = 140): string {
  const clean = raw.replace(/\s+/gu, ' ').trim();
  if (clean.length <= maxLen) {
    return clean;
  }
  return `${clean.slice(0, maxLen - 1).trimEnd()}…`;
}

function firstReplyPreview(replies: readonly string[] | null | undefined): string {
  if (!Array.isArray(replies)) {
    return '';
  }
  for (const item of replies) {
    if (typeof item === 'string' && item.trim() !== '') {
      return trimPreview(item);
    }
  }
  return '';
}

function formatDurationCompact(startedAtIso: string | undefined, nowMs: number): string {
  if (!startedAtIso) {
    return '';
  }
  const startMs = Date.parse(startedAtIso);
  if (!Number.isFinite(startMs)) {
    return '';
  }
  const secs = Math.max(0, Math.floor((nowMs - startMs) / 1000));
  if (secs < 2) {
    return '';
  }
  if (secs < 60) {
    return `${secs}s`;
  }
  const mins = Math.floor(secs / 60);
  const rem = secs % 60;
  return rem > 0 ? `${mins}m ${rem}s` : `${mins}m`;
}

export function resolveChatPatchResolveKey(envelope: CanvasChatPatchEnvelope): string | null {
  const ev = envelope.event;
  const kind = (ev.kind ?? '').trim();
  if (kind !== 'question' && kind !== 'permission') {
    return null;
  }
  const status = (ev.status ?? '').trim().toLowerCase();
  if (status === '' || status === 'pending') {
    return null;
  }
  if (kind === 'question') {
    const key = ev.question?.id || ev.task_id || envelope.session_id;
    return `question:${key}`;
  }
  const key = ev.permission?.id || ev.task_id || envelope.session_id;
  return `permission:${key}`;
}

export function classifyChatPatchAlert(envelope: CanvasChatPatchEnvelope): AlertDescriptor | null {
  const ev = envelope.event;
  const sessionTitle = (envelope.title ?? '').trim();
  const repoPath = (envelope.repo_path ?? '').trim();
  const boardId = (envelope.board_id ?? '').trim();

  if (ev.kind === 'question' && ev.status === 'pending' && ev.question != null) {
    const q = ev.question;
    const key = q.id || ev.task_id || envelope.session_id;
    return {
      alertKind: 'inputRequired',
      inboxKind: 'inputRequired',
      source: 'chat',
      dedupeKey: `question:${key}`,
      id: `fabrik-question-${key}`,
      title: sessionTitle !== '' ? `Input required · ${sessionTitle}` : 'Input required',
      subtitle: 'Chat question',
      body: trimPreview(q.title || 'Assistant is waiting for your answer.'),
      repoPath,
      boardId,
      threadId: envelope.session_id,
      sessionId: envelope.session_id,
      screen: 'chats',
    };
  }
  if (ev.kind === 'permission' && ev.status === 'pending' && ev.permission != null) {
    const p = ev.permission;
    const key = p.id || ev.task_id || envelope.session_id;
    const detail = p.message || p.action || 'Action requires your permission.';
    return {
      alertKind: 'inputRequired',
      inboxKind: 'inputRequired',
      source: 'chat',
      dedupeKey: `permission:${key}`,
      id: `fabrik-permission-${key}`,
      title: sessionTitle !== '' ? `Approval required · ${sessionTitle}` : 'Approval required',
      subtitle: 'Permission prompt',
      body: trimPreview(detail),
      repoPath,
      boardId,
      threadId: envelope.session_id,
      sessionId: envelope.session_id,
      screen: 'chats',
    };
  }
  return null;
}

export function classifyChatDoneAlert(envelope: CanvasChatDoneEnvelope): AlertDescriptor {
  const preview = firstReplyPreview(envelope.replies);
  const sessionTitle = (envelope.title ?? '').trim();
  return {
    alertKind: 'chatReady',
    inboxKind: 'taskDone',
    source: 'chat',
    dedupeKey: '',
    id: `fabrik-chat-done-${envelope.session_id}`,
    title: sessionTitle !== '' ? `Reply ready · ${sessionTitle}` : 'Chat reply ready',
    subtitle: 'Chats',
    body: preview !== '' ? preview : 'Assistant response is ready.',
    repoPath: (envelope.repo_path ?? '').trim(),
    boardId: (envelope.board_id ?? '').trim(),
    threadId: envelope.session_id,
    sessionId: envelope.session_id,
    screen: 'chats',
  };
}

export function classifyChatErrorAlert(envelope: CanvasChatErrorEnvelope): AlertDescriptor {
  const detail = trimPreview(envelope.error || 'Chat stream failed.');
  const sessionTitle = (envelope.title ?? '').trim();
  return {
    alertKind: 'errorAlert',
    inboxKind: 'error',
    source: 'chat',
    dedupeKey: '',
    id: `fabrik-chat-error-${envelope.session_id}`,
    title: sessionTitle !== '' ? `Chat error · ${sessionTitle}` : 'Chat stream error',
    subtitle: 'Chats',
    body: detail,
    repoPath: (envelope.repo_path ?? '').trim(),
    boardId: (envelope.board_id ?? '').trim(),
    threadId: envelope.session_id,
    sessionId: envelope.session_id,
    screen: 'chats',
  };
}

export function classifyQueueUpdateAlert(ev: CanvasQueueUpdatedPayload): AlertDescriptor | null {
  const status = ev.status.trim().toLowerCase();
  const eventName = ev.event.trim().toLowerCase();
  const jobTitle = (ev.title ?? '').trim();
  const repoPath = (ev.repo_path ?? '').trim();

  if (status === 'done' || eventName === 'done') {
    const key = `queue:${ev.job_id}:done`;
    return {
      alertKind: 'jobReady',
      inboxKind: 'taskDone',
      source: 'queue',
      dedupeKey: key,
      id: `fabrik-job-done-${ev.job_id}`,
      title: jobTitle !== '' ? `Done · ${jobTitle}` : 'Queue job finished',
      subtitle: 'Tracker',
      body: trimPreview(ev.message || `Job ${ev.job_id} completed.`),
      repoPath,
      boardId: ev.board_id,
      threadId: ev.board_id,
      jobId: ev.job_id,
      screen: 'tracker',
    };
  }
  if (status === 'failed' || eventName === 'failed') {
    const key = `queue:${ev.job_id}:failed`;
    return {
      alertKind: 'errorAlert',
      inboxKind: 'error',
      source: 'queue',
      dedupeKey: key,
      id: `fabrik-job-failed-${ev.job_id}`,
      title: jobTitle !== '' ? `Failed · ${jobTitle}` : 'Queue job failed',
      subtitle: 'Tracker',
      body: trimPreview(ev.message || `Job ${ev.job_id} failed.`),
      repoPath,
      boardId: ev.board_id,
      threadId: ev.board_id,
      jobId: ev.job_id,
      screen: 'tracker',
    };
  }
  return null;
}

export function classifyFlowUpdatedAlert(raw: FlowUpdatedAlertPayload): AlertDescriptor | null {
  const status = raw.status.trim().toLowerCase();
  const runId = raw.id.trim();
  if (runId === '') {
    return null;
  }
  const flowTitle = (raw.title ?? raw.slug ?? '').trim();
  const repoPath = (raw.repo_path ?? '').trim();
  const boardId = (raw.board_id ?? '').trim();
  const flowSlug = (raw.slug ?? '').trim();

  if (status === 'waiting_human') {
    return {
      alertKind: 'inputRequired',
      inboxKind: 'inputRequired',
      source: 'flow',
      dedupeKey: `flow:${runId}:waiting_human`,
      id: `fabrik-flow-wait-${runId}`,
      title: flowTitle !== '' ? `Flow needs input · ${flowTitle}` : 'Flow awaiting input',
      subtitle: 'Flows',
      body: raw.node_id ? `Paused at step ${raw.node_id}` : 'Workflow run paused for approval.',
      repoPath,
      boardId,
      threadId: runId,
      runId,
      flowSlug,
      screen: 'flows',
    };
  }
  if (status === 'passed') {
    return {
      alertKind: 'jobReady',
      inboxKind: 'taskDone',
      source: 'flow',
      dedupeKey: `flow:${runId}:passed`,
      id: `fabrik-flow-passed-${runId}`,
      title: flowTitle !== '' ? `Flow finished · ${flowTitle}` : 'Flow run completed',
      subtitle: 'Flows',
      body: 'Workflow run passed.',
      repoPath,
      boardId,
      threadId: runId,
      runId,
      flowSlug,
      screen: 'flows',
    };
  }
  if (status === 'failed') {
    return {
      alertKind: 'errorAlert',
      inboxKind: 'error',
      source: 'flow',
      dedupeKey: `flow:${runId}:failed`,
      id: `fabrik-flow-failed-${runId}`,
      title: flowTitle !== '' ? `Flow failed · ${flowTitle}` : 'Flow run failed',
      subtitle: 'Flows',
      body: 'Workflow run failed.',
      repoPath,
      boardId,
      threadId: runId,
      runId,
      flowSlug,
      screen: 'flows',
    };
  }
  return null;
}

export function classifyFlowStepAlert(ev: WorkflowEventPayload): AlertDescriptor | null {
  if (ev.status !== 'waiting_human' || ev.run_id.trim() === '') {
    return null;
  }
  const stepTitle = (ev.title ?? '').trim();
  return {
    alertKind: 'inputRequired',
    inboxKind: 'inputRequired',
    source: 'flow',
    dedupeKey: `flow:${ev.run_id}:waiting_human`,
    id: `fabrik-flow-wait-${ev.run_id}`,
    title: stepTitle !== '' ? `Flow needs input · ${stepTitle}` : 'Flow awaiting input',
    subtitle: 'Flows',
    body: trimPreview(ev.message || `Step ${ev.node_id} paused for approval.`),
    repoPath: '',
    boardId: '',
    threadId: ev.run_id,
    runId: ev.run_id,
    screen: 'flows',
  };
}

export function classifyTerminalTransitionAlert(
  prev: TerminalSessionInfo | undefined,
  next: TerminalSessionInfo,
  nowMs = Date.now(),
): AlertDescriptor | null {
  if (prev === undefined) {
    return null;
  }
  const finishedTask = prev.running_task && !next.running_task;
  const exitedSession = prev.status === 'running' && next.status === 'exited';
  if (!finishedTask && !exitedSession) {
    return null;
  }
  const cmdLabel =
    prev.active_command?.trim() || next.title.trim() || next.shell_label.trim() || 'Terminal';
  const duration = formatDurationCompact(prev.task_started_at, nowMs);
  const exitCode = next.exit_code;
  const failed = exitCode !== undefined && exitCode !== null && exitCode !== 0;

  if (failed) {
    return {
      alertKind: 'errorAlert',
      inboxKind: 'error',
      source: 'terminal',
      dedupeKey: '',
      id: `fabrik-term-err-${next.id}`,
      title: cmdLabel,
      subtitle: 'Terminal',
      body:
        duration !== ''
          ? `Exited with code ${exitCode} (${duration})`
          : `Exited with code ${exitCode}`,
      repoPath: next.repo_path,
      boardId: '',
      threadId: next.id,
      terminalSessionId: next.id,
      screen: 'tasks',
    };
  }

  return {
    alertKind: 'jobReady',
    inboxKind: 'taskDone',
    source: 'terminal',
    dedupeKey: '',
    id: `fabrik-term-done-${next.id}`,
    title: cmdLabel,
    subtitle: 'Terminal',
    body: duration !== '' ? `Command finished in ${duration}` : 'Command finished',
    repoPath: next.repo_path,
    boardId: '',
    threadId: next.id,
    terminalSessionId: next.id,
    screen: 'tasks',
  };
}

function recordDedupeKey(seen: Set<string>, key: string): boolean {
  if (key === '') {
    return true;
  }
  if (seen.has(key)) {
    return false;
  }
  if (seen.size >= MAX_SEEN_KEYS) {
    const first = seen.values().next();
    if (!first.done) {
      seen.delete(first.value);
    }
  }
  seen.add(key);
  return true;
}

export function dispatchAlert(
  descriptor: AlertDescriptor | null,
  deps: AlertDispatchDeps,
): { readonly soundPlayed: boolean; readonly osSent: boolean } {
  if (descriptor === null) {
    return { soundPlayed: false, osSent: false };
  }
  if (deps.seenKeys !== undefined && !recordDedupeKey(deps.seenKeys, descriptor.dedupeKey)) {
    return { soundPlayed: false, osSent: false };
  }

  if (deps.recordInbox !== undefined) {
    const viewed = deps.isDescriptorViewed?.(descriptor) ?? false;
    deps.recordInbox(descriptor, viewed && descriptor.inboxKind === 'taskDone');
  }

  const prefs = deps.getPrefs();
  const eventCfg = prefs.events[descriptor.alertKind];
  const focused = deps.isWindowFocused();

  const soundAllowed =
    prefs.soundsEnabled &&
    eventCfg.sound &&
    eventCfg.preset !== 'none' &&
    (!prefs.onlyWhenUnfocusedSounds || !focused);

  const osAllowed =
    prefs.osNotificationsEnabled && eventCfg.os && (!prefs.onlyWhenUnfocusedOS || !focused);

  let soundPlayed = false;
  if (soundAllowed) {
    soundPlayed = deps.playSound(eventCfg.preset, prefs.volume, {
      cooldownKey: descriptor.alertKind,
    });
  }

  if (osAllowed) {
    deps.notifyOS({
      id: descriptor.id,
      title: descriptor.title,
      subtitle: descriptor.subtitle,
      body: descriptor.body,
      thread_id: descriptor.threadId,
      screen: descriptor.screen,
      silent: soundPlayed,
    });
  }

  return { soundPlayed, osSent: osAllowed };
}

export function defaultIsWindowFocused(): boolean {
  if (typeof document === 'undefined') {
    return true;
  }
  return document.visibilityState === 'visible' && document.hasFocus();
}

function isObjectRecord(raw: unknown): raw is Record<string, unknown> {
  return typeof raw === 'object' && raw !== null;
}

function isPatchEnvelope(raw: unknown): raw is CanvasChatPatchEnvelope {
  return isObjectRecord(raw) && 'session_id' in raw && 'event' in raw;
}

function isDoneEnvelope(raw: unknown): raw is CanvasChatDoneEnvelope {
  return isObjectRecord(raw) && 'session_id' in raw;
}

function isErrorEnvelope(raw: unknown): raw is CanvasChatErrorEnvelope {
  return isObjectRecord(raw) && 'session_id' in raw;
}

function isQueueUpdatedPayload(raw: unknown): raw is CanvasQueueUpdatedPayload {
  return isObjectRecord(raw) && 'job_id' in raw && 'status' in raw;
}

function isFlowUpdatedPayload(raw: unknown): raw is FlowUpdatedAlertPayload {
  return isObjectRecord(raw) && typeof raw.id === 'string' && typeof raw.status === 'string';
}

function isFlowStepPayload(raw: unknown): raw is WorkflowEventPayload {
  return (
    isObjectRecord(raw) &&
    typeof raw.run_id === 'string' &&
    typeof raw.node_id === 'string' &&
    typeof raw.status === 'string'
  );
}

function isTerminalStatePayload(raw: unknown): raw is TerminalStateEvent {
  return (
    isObjectRecord(raw) &&
    isObjectRecord(raw.session) &&
    typeof raw.session.id === 'string' &&
    typeof raw.session.repo_path === 'string'
  );
}

function isNotificationClickPayload(raw: unknown): raw is NotificationClickPayload {
  return isObjectRecord(raw);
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

  const isDescriptorViewed = (descriptor: AlertDescriptor): boolean => {
    if (!defaultIsWindowFocused()) {
      return false;
    }
    const currentScreen = options.getCurrentScreen?.();
    const currentRepo = normalizeRepoPath(options.getCurrentRepo?.());
    const targetRepo = normalizeRepoPath(descriptor.repoPath);
    if (targetRepo !== '' && currentRepo !== targetRepo) {
      return false;
    }
    if (descriptor.source === 'chat') {
      const inChatView = currentScreen === 'chats';
      const activeSid = options.getActiveSessionId?.();
      if (inChatView && activeSid && descriptor.sessionId === activeSid) {
        return true;
      }
      return false;
    }
    if (descriptor.source === 'queue') {
      return currentScreen === 'tracker';
    }
    if (descriptor.source === 'flow') {
      return currentScreen === 'flows';
    }
    return false;
  };

  const deps: AlertDispatchDeps = {
    getPrefs: () => store.prefs(),
    isWindowFocused: defaultIsWindowFocused,
    playSound: playCalmSound,
    notifyOS: (payload) => {
      void api.notifyOS(payload);
    },
    seenKeys,
    isDescriptorViewed,
    recordInbox: (descriptor, markRead) => {
      inbox.record({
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
    },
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
