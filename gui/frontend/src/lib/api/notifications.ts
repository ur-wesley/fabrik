import { fromPromise, type ResultAsync } from '@ur-wesley/ts-prelude/result';
import { DesktopService } from './services.gen';
import type {
  DesktopNotificationRequest,
  DesktopOSNotificationStatus,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type {
  CanvasNotification,
  CanvasNotificationInput,
  CanvasNotificationScope,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models.js';
import { NOTIFICATIONS_MOCK_HANDLERS } from './mock/mock-notifications';
import { callResult, isWailsRuntime, requireNonNull, toApiError } from './runtime';

export type DesktopNotificationPayload = DesktopNotificationRequest;
export type {
  CanvasNotification,
  CanvasNotificationInput,
  CanvasNotificationScope,
  DesktopOSNotificationStatus,
};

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

  notifyOS(req: DesktopNotificationPayload): ResultAsync<boolean, Error> {
    if (!isWailsRuntime()) {
      return fromPromise(Promise.resolve(false), toApiError);
    }
    return callResult<boolean>(() => DesktopService.NotifyOS(req), 'NotifyOS');
  },

  getOSNotificationStatus(): ResultAsync<DesktopOSNotificationStatus, Error> {
    if (!isWailsRuntime()) {
      return fromPromise(
        Promise.resolve<DesktopOSNotificationStatus>({
          available: false,
          authorized: false,
          can_request_auth: false,
          muted_by_os: false,
          platform: 'web',
          backend: 'unavailable',
          detail: 'Desktop notifications require the live Wails runtime.',
        }),
        toApiError,
      );
    }
    return callResult<DesktopOSNotificationStatus>(
      () => DesktopService.GetOSNotificationStatus(),
      'GetOSNotificationStatus',
    );
  },

  requestOSNotificationPermission(): ResultAsync<DesktopOSNotificationStatus, Error> {
    if (!isWailsRuntime()) {
      return this.getOSNotificationStatus();
    }
    return callResult<DesktopOSNotificationStatus>(
      () => DesktopService.RequestOSNotificationPermission(),
      'RequestOSNotificationPermission',
    );
  },

  openOSNotificationSettings(): ResultAsync<void, Error> {
    if (!isWailsRuntime()) {
      return fromPromise(Promise.resolve(undefined), toApiError);
    }
    return callResult<void>(
      () => DesktopService.OpenOSNotificationSettings(),
      'OpenOSNotificationSettings',
    );
  },

  isWindowFocused(): ResultAsync<boolean, Error> {
    if (!isWailsRuntime()) {
      const focused =
        typeof document !== 'undefined'
          ? document.visibilityState === 'visible' && document.hasFocus()
          : true;
      return fromPromise(Promise.resolve(focused), toApiError);
    }
    return callResult<boolean>(() => DesktopService.IsWindowFocused(), 'IsWindowFocused');
  },
};
