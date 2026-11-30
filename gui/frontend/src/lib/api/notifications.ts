import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { DesktopService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type {
  CanvasNotification,
  CanvasNotificationInput,
  CanvasNotificationScope,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models.js';
import { NOTIFICATIONS_MOCK_HANDLERS } from './mock/mock-notifications';
import { callResult, requireNonNull } from './runtime';

export type { CanvasNotification, CanvasNotificationInput, CanvasNotificationScope };

export const notificationsApi = {
  listNotifications(limit = 100): ResultAsync<CanvasNotification[], Error> {
    return callResult<CanvasNotification[]>(
      async () => (await DesktopService.ListNotifications(limit)) ?? [],
      'ListNotifications',
      () => NOTIFICATIONS_MOCK_HANDLERS.ListNotifications(limit),
    );
  },

  createNotification(input: CanvasNotificationInput): ResultAsync<CanvasNotification, Error> {
    return callResult<CanvasNotification>(
      async () =>
        requireNonNull(await DesktopService.CreateNotification(input), 'CreateNotification'),
      'CreateNotification',
      () => NOTIFICATIONS_MOCK_HANDLERS.CreateNotification(input),
    );
  },

  markNotificationRead(id: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.MarkNotificationRead(id),
      'MarkNotificationRead',
      () => NOTIFICATIONS_MOCK_HANDLERS.MarkNotificationRead(id),
    );
  },

  markAllNotificationsRead(): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.MarkAllNotificationsRead(),
      'MarkAllNotificationsRead',
      () => NOTIFICATIONS_MOCK_HANDLERS.MarkAllNotificationsRead(),
    );
  },

  markNotificationsReadByScope(scope: CanvasNotificationScope): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.MarkNotificationsReadByScope(scope),
      'MarkNotificationsReadByScope',
      () => NOTIFICATIONS_MOCK_HANDLERS.MarkNotificationsReadByScope(scope),
    );
  },

  resolveNotificationByDedupeKey(dedupeKey: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.ResolveNotificationByDedupeKey(dedupeKey),
      'ResolveNotificationByDedupeKey',
      () => NOTIFICATIONS_MOCK_HANDLERS.ResolveNotificationByDedupeKey(dedupeKey),
    );
  },

  dismissNotification(id: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.DismissNotification(id),
      'DismissNotification',
      () => NOTIFICATIONS_MOCK_HANDLERS.DismissNotification(id),
    );
  },

  clearNotifications(): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.ClearNotifications(),
      'ClearNotifications',
      () => NOTIFICATIONS_MOCK_HANDLERS.ClearNotifications(),
    );
  },
};
