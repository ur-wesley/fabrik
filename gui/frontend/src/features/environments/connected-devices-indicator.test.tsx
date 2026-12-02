import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import type { ConnectedDevice } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import type { ShareState } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { ShareService } from '../../lib/api/services.gen';
import { ConnectedDeviceList, ConnectedDevicesIndicator } from './connected-devices-indicator';
import {
  makeRemoteActive,
  resetEnvRuntimeForTest,
  resolvedCall,
  shareStateView,
} from './env-test-support';
import { resetEnvironmentsStoreForTest, useEnvironmentsStore } from './use-environments';

const laptop: ConnectedDevice = {
  device_id: 'dev-a',
  name: 'Laptop',
  ip: '10.0.0.2',
  since: '2026-12-02T10:00:00Z',
};
const phone: ConnectedDevice = {
  device_id: 'dev-b',
  name: 'Phone',
  ip: '10.0.0.3',
  since: '2026-12-02T10:05:00Z',
};

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 10));
};

function setShare(state: ShareState): void {
  useEnvironmentsStore().setShareState(state);
}

function mountIndicator(onOpenSettings: () => void = () => undefined): {
  host: HTMLElement;
  dispose: () => void;
} {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <ConnectedDevicesIndicator onOpenSettings={onOpenSettings} />, host);
  return { host, dispose };
}

function indicatorButton(host: HTMLElement): HTMLButtonElement | null {
  return host.querySelector<HTMLButtonElement>('[data-testid="connected-devices"]');
}

describe('ConnectedDevicesIndicator', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
    spyOn(ShareService, 'GetShareState').mockImplementation(() => resolvedCall(shareStateView()));
  });

  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('is hidden when no device is connected', async () => {
    setShare(shareStateView({ running: true, connected: [] }));
    const { host, dispose } = mountIndicator();
    try {
      await flush();
      expect(indicatorButton(host)).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('is hidden while sharing is not running, even with a device listed', async () => {
    setShare(shareStateView({ running: false, connected: [laptop] }));
    const { host, dispose } = mountIndicator();
    try {
      await flush();
      expect(indicatorButton(host)).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('is hidden on a remote environment', async () => {
    await makeRemoteActive('remote-1');
    setShare(shareStateView({ running: true, connected: [laptop, phone] }));
    const { host, dispose } = mountIndicator();
    try {
      await flush();
      expect(indicatorButton(host)).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows the count of connected devices', async () => {
    setShare(shareStateView({ running: true, connected: [laptop, phone] }));
    const { host, dispose } = mountIndicator();
    try {
      await flush();
      expect(indicatorButton(host)?.textContent).toContain('2 connected');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('uses the singular for one device', async () => {
    setShare(shareStateView({ running: true, connected: [laptop] }));
    const { host, dispose } = mountIndicator();
    try {
      await flush();
      expect(indicatorButton(host)?.textContent).toContain('1 connected');
      expect(indicatorButton(host)?.textContent).not.toContain('1 connected devices');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('disappears as soon as the last device leaves', async () => {
    setShare(shareStateView({ running: true, connected: [laptop] }));
    const { host, dispose } = mountIndicator();
    try {
      await flush();
      expect(indicatorButton(host)).not.toBeNull();
      setShare(shareStateView({ running: true, connected: [] }));
      await flush();
      expect(indicatorButton(host)).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('opens This machine settings when clicked', async () => {
    setShare(shareStateView({ running: true, connected: [laptop] }));
    let opened = 0;
    const { host, dispose } = mountIndicator(() => {
      opened += 1;
    });
    try {
      await flush();
      indicatorButton(host)?.click();
      expect(opened).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('ConnectedDeviceList', () => {
  it('names every device and shows its address in muted text', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ConnectedDeviceList devices={() => [laptop, phone]} />, host);
    try {
      expect(host.textContent).toContain('Laptop');
      expect(host.textContent).toContain('10.0.0.2');
      expect(host.textContent).toContain('Phone');
      expect(host.textContent).toContain('10.0.0.3');
    } finally {
      dispose();
      host.remove();
    }
  });
});
