import { afterEach, beforeEach, describe, expect, it, jest, spyOn } from 'bun:test';
import QRCode from 'qrcode';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { ShareService } from '../../lib/api/services.gen';
import { PairDeviceDialog } from './pair-device-dialog';
import { resetEnvRuntimeForTest, resolvedCall } from './env-test-support';

// Fake timers are on in this file, so flush with microtasks only.
const flush = async (): Promise<void> => {
  for (let i = 0; i < 10; i += 1) {
    await Promise.resolve();
  }
};

const LINK = 'fabrik://pair?host=192.168.1.20%3A7443&code=ABCD-1234';

describe('PairDeviceDialog', () => {
  beforeEach(() => {
    jest.useFakeTimers();
  });

  afterEach(async () => {
    jest.useRealTimers();
    await resetEnvRuntimeForTest();
  });

  it('shows the pair link, the code and a ten minute countdown', async () => {
    const expiresAt = new Date(Date.now() + 10 * 60_000).toISOString();
    spyOn(ShareService, 'CreatePairCode').mockImplementation(() =>
      resolvedCall({ link: LINK, code: 'ABCD-1234', expires_at: expiresAt }),
    );
    spyOn(QRCode, 'toCanvas').mockImplementation((() => undefined) as never);
    const [open] = createSignal(true);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <PairDeviceDialog open={open()} onOpenChange={() => {}} />, host);
    try {
      await flush();
      const text = document.body.textContent ?? '';
      expect(text).toContain(LINK);
      expect(text).toContain('ABCD-1234');
      expect(text).toContain('10:00');
      expect(document.body.querySelector('canvas')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('draws the QR once per code, not on every countdown tick', async () => {
    const expiresAt = new Date(Date.now() + 10 * 60_000).toISOString();
    spyOn(ShareService, 'CreatePairCode').mockImplementation(() =>
      resolvedCall({ link: LINK, code: 'ABCD-1234', expires_at: expiresAt }),
    );
    const draw = spyOn(QRCode, 'toCanvas').mockImplementation((() => undefined) as never);
    const [open] = createSignal(true);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <PairDeviceDialog open={open()} onOpenChange={() => {}} />, host);
    try {
      await flush();
      expect(draw).toHaveBeenCalledTimes(1);
      jest.advanceTimersByTime(3_000);
      await flush();
      expect(document.body.textContent).toContain('09:57');
      expect(draw).toHaveBeenCalledTimes(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows expired, removes the QR canvas and offers a new code once the countdown reaches zero', async () => {
    const expiresAt = new Date(Date.now() + 5_000).toISOString();
    const create = spyOn(ShareService, 'CreatePairCode').mockImplementation(() =>
      resolvedCall({ link: LINK, code: 'ABCD-1234', expires_at: expiresAt }),
    );
    spyOn(QRCode, 'toCanvas').mockImplementation((() => undefined) as never);
    const [open] = createSignal(true);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <PairDeviceDialog open={open()} onOpenChange={() => {}} />, host);
    try {
      await flush();
      expect(document.body.textContent).toContain('00:05');
      jest.advanceTimersByTime(6_000);
      await flush();
      expect(document.body.textContent).toContain('expired');
      expect(document.body.querySelector('canvas')).toBeNull();
      const again = Array.from(document.body.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Create new code'),
      );
      expect(again).toBeDefined();
      again?.click();
      await flush();
      expect(create.mock.calls.length).toBe(2);
    } finally {
      dispose();
      host.remove();
    }
  });
});
