import type { DesktopNotificationPayload } from '../api';
import type { CalmSoundId, PlayCalmSoundOptions } from '../calm-sounds';
import type {
  NotificationKind,
  NotificationSource,
  NotificationTargetScreen,
} from '../../stores/notification-center-store';
import type { AlertEventKind, NotificationPrefs } from '../../stores/notification-prefs';
import type { QueueUpdatedPayload } from '../../stores/queue-live-events';

export const EVENT_QUEUE_UPDATED = 'canvas-queue-updated';
export const EVENT_FLOW_NOTIFY = 'flow-notify';
export const EVENT_NOTIFICATION_CLICKED = 'fabrik-notification-clicked';
export const EVENT_WINDOW_FOCUS_CHANGED = 'desktop:window-focus-changed';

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

export interface FlowNotifyAlertPayload {
  readonly run_id: string;
  readonly node_id: string;
  readonly title: string;
  readonly message: string;
  readonly level?: string;
  readonly repo_path?: string;
}

export interface WindowFocusPayload {
  readonly focused: boolean;
}

export interface NotificationClickPayload {
  readonly id?: string;
  readonly screen?: string;
  readonly thread_id?: string;
  readonly source?: string;
  readonly repo_path?: string;
  readonly board_id?: string;
  readonly session_id?: string;
  readonly job_id?: string;
  readonly run_id?: string;
  readonly flow_slug?: string;
  readonly terminal_session_id?: string;
  readonly dedupe_key?: string;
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
