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
import { callResult, hasNativeWindow, isWailsRuntime, requireNonNull, toApiError } from './runtime';

export type DesktopNotificationPayload = DesktopNotificationRequest;
export type {
  CanvasNotification,
  CanvasNotificationInput,
  CanvasNotificationScope,
  DesktopOSNotificationStatus,
};

/** Minimal shape of the Web Notification API used when embedded (no native window). */
interface BrowserNotificationApi {
  readonly permission: string;
  readonly requestPermission?: () => Promise<string>;
  new (title: string, options?: { readonly body?: string; readonly silent?: boolean }): unknown;
}

function browserNotificationApi(): BrowserNotificationApi | null {
  const candidate: unknown = Reflect.get(globalThis, 'Notification');
  if (typeof candidate !== 'function') {
    return null;
  }
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- validated by typeof function above
  return candidate as BrowserNotificationApi;
}

function browserNotificationStatus(): DesktopOSNotificationStatus {
  const api = browserNotificationApi();
  if (api === null) {
    return {
      available: false,
      authorized: false,
      can_request_auth: false,
      muted_by_os: false,
      platform: 'web',
      backend: 'browser',
      detail: 'Browser notifications are not available in this environment.',
    };
  }
  const granted = api.permission === 'granted';
  return {
    available: true,
    authorized: granted,
    can_request_auth: api.permission === 'default' && typeof api.requestPermission === 'function',
    muted_by_os: false,
    platform: 'web',
    backend: 'browser',
    detail: granted
      ? 'Browser notifications are enabled.'
      : 'Browser notification permission has not been granted.',
  };
}

function sendBrowserNotification(req: DesktopNotificationPayload): boolean {
  const api = browserNotificationApi();
  if (api === null || api.permission !== 'granted') {
    return false;
  }
  try {
    const created: unknown = new api(req.title, {
      body: req.body ?? req.subtitle ?? '',
      silent: req.silent,
    });
    return created !== undefined;
  } catch {
    return false;
  }
}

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
    if (!hasNativeWindow()) {
      return fromPromise(Promise.resolve(sendBrowserNotification(req)), toApiError);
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
    if (!hasNativeWindow()) {
      return fromPromise(Promise.resolve(browserNotificationStatus()), toApiError);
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
    if (!hasNativeWindow()) {
      return fromPromise(
        (async () => {
          const api = browserNotificationApi();
          if (api?.requestPermission !== undefined && api.permission === 'default') {
            try {
              await api.requestPermission();
            } catch {
              // A denied or unavailable prompt leaves the current permission in place.
            }
          }
          return browserNotificationStatus();
        })(),
        toApiError,
      );
    }
    return callResult<DesktopOSNotificationStatus>(
      () => DesktopService.RequestOSNotificationPermission(),
      'RequestOSNotificationPermission',
    );
  },

  openOSNotificationSettings(): ResultAsync<void, Error> {
    if (!isWailsRuntime() || !hasNativeWindow()) {
      return fromPromise(Promise.resolve(undefined), toApiError);
    }
    return callResult<void>(
      () => DesktopService.OpenOSNotificationSettings(),
      'OpenOSNotificationSettings',
    );
  },

  isWindowFocused(): ResultAsync<boolean, Error> {
    if (!hasNativeWindow()) {
      const focused =
        typeof document !== 'undefined'
          ? document.visibilityState === 'visible' && document.hasFocus()
          : true;
      return fromPromise(Promise.resolve(focused), toApiError);
    }
    return callResult<boolean>(() => DesktopService.IsWindowFocused(), 'IsWindowFocused');
  },
};
