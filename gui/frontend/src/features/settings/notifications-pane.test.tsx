import { beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { api, type DesktopOSNotificationStatus } from '../../lib/api';
import { queryClient } from '../../lib/query-client';
import { NotificationsPane } from './notifications-pane';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 25));
};

describe('NotificationsPane', () => {
  beforeEach(() => {
    queryClient.clear();
  });

  it('displays Ready badge, OS settings action on Windows, and fires Test banner', async () => {
    const statusPayload: DesktopOSNotificationStatus = {
      available: true,
      authorized: true,
      can_request_auth: false,
      muted_by_os: false,
      platform: 'windows',
      backend: 'wails-winrt',
      detail: 'Windows Toast notifications ready.',
    };
    const sStatus = spyOn(api, 'getOSNotificationStatus').mockImplementation(() =>
      okResult(statusPayload),
    );
    const sNotify = spyOn(api, 'notifyOS').mockImplementation(() => okResult(true));
    const sOpenSettings = spyOn(api, 'openOSNotificationSettings').mockImplementation(() =>
      okResult(undefined),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <NotificationsPane />, host);

    try {
      await flush();
      const badge = host.querySelector('[data-testid="os-notification-status-badge"]');
      expect(badge?.textContent).toContain('Ready');
      expect(host.textContent).toContain('Windows Toast notifications ready.');

      const osSettingsBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('OS settings'),
      );
      expect(osSettingsBtn).toBeDefined();
      osSettingsBtn?.click();
      await flush();
      expect(sOpenSettings).toHaveBeenCalledTimes(1);

      const testBannerBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Test banner'),
      );
      expect(testBannerBtn).toBeDefined();
      testBannerBtn?.click();
      await flush();
      expect(sNotify).toHaveBeenCalledTimes(1);
    } finally {
      dispose();
      host.remove();
      sStatus.mockRestore();
      sNotify.mockRestore();
      sOpenSettings.mockRestore();
    }
  });

  it('shows Request permission button when authorization is needed', async () => {
    const sStatus = spyOn(api, 'getOSNotificationStatus').mockImplementation(() =>
      okResult({
        available: true,
        authorized: false,
        can_request_auth: true,
        muted_by_os: false,
        platform: 'darwin',
        backend: 'wails-macos',
        detail: 'Permission needed in macOS Notification Center.',
      }),
    );
    const sReqPerm = spyOn(api, 'requestOSNotificationPermission').mockImplementation(() =>
      okResult({
        available: true,
        authorized: true,
        can_request_auth: false,
        muted_by_os: false,
        platform: 'darwin',
        backend: 'wails-macos',
        detail: 'macOS notifications ready.',
      }),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <NotificationsPane />, host);

    try {
      await flush();
      const badge = host.querySelector('[data-testid="os-notification-status-badge"]');
      expect(badge?.textContent).toContain('Permission needed');

      const permBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Request permission'),
      );
      expect(permBtn).toBeDefined();
      permBtn?.click();
      await flush();
      expect(sReqPerm).toHaveBeenCalledTimes(1);
    } finally {
      dispose();
      host.remove();
      sStatus.mockRestore();
      sReqPerm.mockRestore();
    }
  });

  it('shows Muted in OS badge when Windows has disabled notifications', async () => {
    const sStatus = spyOn(api, 'getOSNotificationStatus').mockImplementation(() =>
      okResult({
        available: true,
        authorized: true,
        can_request_auth: false,
        muted_by_os: true,
        platform: 'windows',
        backend: 'wails-winrt',
        detail: 'Notifications for Fabrik are turned off in Windows Settings.',
      }),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <NotificationsPane />, host);

    try {
      await flush();
      const badge = host.querySelector('[data-testid="os-notification-status-badge"]');
      expect(badge?.textContent).toContain('Muted in OS');
    } finally {
      dispose();
      host.remove();
      sStatus.mockRestore();
    }
  });
});
