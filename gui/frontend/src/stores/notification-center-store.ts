/**
 * SQLite-persisted Notification Center & Unread Tab Attention store.
 *
 * Facade preserving the original module surface. Implementation lives in
 * `./notification-center/*`; zero `localStorage` usage.
 */

import { createRoot } from 'solid-js';
import { createNotificationCenterRoot } from './notification-center/notification-center-root';
import type { NotificationCenterStore } from './notification-center/notification-types';

export type {
  NotificationCenterStore,
  NotificationItem,
  NotificationKind,
  NotificationSource,
  NotificationTargetScreen,
  RecordNotificationInput,
  TabAttention,
} from './notification-center/notification-types';
export { fromCanvasNotification } from './notification-center/notification-backend';
export {
  notificationKindTone,
  pickHigherNotificationKind,
  selectHighestUnreadSeverity,
  selectScreenAttentionForRepo,
  selectSessionAttention,
  selectTabAttentionForRepo,
  selectTerminalTabAttention,
  selectUnreadCount,
} from './notification-center/notification-selectors';

let sharedNotificationCenter: NotificationCenterStore | null = null;

export function useNotificationCenter(): NotificationCenterStore {
  if (sharedNotificationCenter === null) {
    sharedNotificationCenter = createRoot(() => createNotificationCenterRoot());
  }
  return sharedNotificationCenter;
}
