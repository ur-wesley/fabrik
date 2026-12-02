import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { EnvironmentService, ShareService } from '../../lib/api/services.gen';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { EngineLockNotice } from './engine-lock-notice';
import { resetEnvironmentsStoreForTest } from './use-environments';
import {
  envView,
  localEnvView,
  makeRemoteActive,
  resetEnvRuntimeForTest,
  resolvedCall,
} from './env-test-support';

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

const holder = {
  pid: 4242,
  host: 'DESKTOP-1',
  kind: 'gui',
  since: '2026-12-01T09:30:00Z',
};

function findButton(text: string): HTMLButtonElement | undefined {
  return Array.from(document.body.querySelectorAll('button')).find(
    (b) => b.textContent?.trim() === text,
  );
}

function mountNotice(onQuit: () => void = () => {}): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <EngineLockNotice onQuit={onQuit} />, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('EngineLockNotice', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([
        localEnvView(),
        envView({ id: 'office', name: 'Office box', status: 'connected' }),
      ]),
    );
  });

  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('blocks with a dialog naming the lock holder when the local engine is active', async () => {
    spyOn(ShareService, 'EngineLockConflict').mockImplementation(() => resolvedCall(holder));
    const { dispose } = mountNotice();
    try {
      await flush();
      const text = document.body.textContent ?? '';
      expect(text).toContain('Engine already running');
      expect(text).toContain('gui pid 4242');
      expect(text).toContain('Local work is disabled to protect your data.');
      expect(findButton('Use a remote environment')).toBeDefined();
      expect(findButton('Quit')).toBeDefined();
    } finally {
      dispose();
    }
  });

  it('keeps blocking after Use a remote environment while the local engine is active', async () => {
    spyOn(ShareService, 'EngineLockConflict').mockImplementation(() => resolvedCall(holder));
    const { dispose } = mountNotice();
    try {
      await flush();
      findButton('Use a remote environment')?.click();
      await flush();
      expect(isLocalEnv()).toBe(true);
      expect(document.body.textContent).toContain('Engine already running');
      expect(findButton('Quit')).toBeDefined();
      // The remote picker appears inside the blocking dialog, so nothing has to be reachable behind it.
      expect(document.body.textContent).toContain('Office box');
    } finally {
      dispose();
    }
  });

  it('connects to a remote from inside the blocking dialog', async () => {
    spyOn(ShareService, 'EngineLockConflict').mockImplementation(() => resolvedCall(holder));
    const setActive = spyOn(EnvironmentService, 'SetActive').mockImplementation(() =>
      resolvedCall(undefined),
    );
    const { dispose } = mountNotice();
    try {
      await flush();
      findButton('Use a remote environment')?.click();
      await flush();
      findButton('Connect')?.click();
      await flush();
      expect(setActive).toHaveBeenCalledWith('office');
    } finally {
      dispose();
    }
  });

  it('moves initial focus to Use a remote environment and keeps Tab inside the dialog', async () => {
    spyOn(ShareService, 'EngineLockConflict').mockImplementation(() => resolvedCall(holder));
    const { host, dispose } = mountNotice();
    try {
      await flush();
      const primary = findButton('Use a remote environment');
      expect(document.activeElement === primary).toBe(true);
      // Primary is the last control in the dialog, so Tab from it wraps to the first control.
      const tab = new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true });
      primary?.dispatchEvent(tab);
      expect(tab.defaultPrevented).toBe(true);
      expect(document.activeElement === findButton('Quit')).toBe(true);
      expect(host.textContent).toContain('gui pid 4242');
    } finally {
      dispose();
    }
  });

  it('shows only a small notice when a remote environment is active', async () => {
    await makeRemoteActive('office');
    spyOn(ShareService, 'EngineLockConflict').mockImplementation(() => resolvedCall(holder));
    const { host, dispose } = mountNotice();
    try {
      await flush();
      expect(document.body.textContent).not.toContain('Engine already running');
      expect(host.textContent).toContain('gui pid 4242');
    } finally {
      dispose();
    }
  });

  it('renders nothing when there is no lock conflict', async () => {
    spyOn(ShareService, 'EngineLockConflict').mockImplementation(() => resolvedCall(null));
    const { host, dispose } = mountNotice();
    try {
      await flush();
      expect(document.body.textContent).not.toContain('Engine already running');
      expect(host.textContent?.trim()).toBe('');
    } finally {
      dispose();
    }
  });

  it('routes Quit to the given handler', async () => {
    spyOn(ShareService, 'EngineLockConflict').mockImplementation(() => resolvedCall(holder));
    let quit = 0;
    const { dispose } = mountNotice(() => {
      quit += 1;
    });
    try {
      await flush();
      findButton('Quit')?.click();
      await flush();
      expect(quit).toBe(1);
    } finally {
      dispose();
    }
  });
});
