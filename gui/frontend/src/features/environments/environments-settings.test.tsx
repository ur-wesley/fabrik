import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { EnvironmentService } from '../../lib/api/services.gen';
import { EnvironmentsPane } from './environments-settings';
import { resetEnvironmentsStoreForTest } from './use-environments';
import {
  envView,
  localEnvView,
  makeRemoteActive,
  rejectedCall,
  resetEnvRuntimeForTest,
  resolvedCall,
} from './env-test-support';

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

describe('EnvironmentsPane', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
    // Discovery is not under test here; keep the pane offline.
    spyOn(EnvironmentService, 'StartDiscovery').mockImplementation(() => resolvedCall(undefined));
    spyOn(EnvironmentService, 'StopDiscovery').mockImplementation(() => resolvedCall(undefined));
    spyOn(EnvironmentService, 'Discovered').mockImplementation(() => resolvedCall([]));
    spyOn(EnvironmentService, 'DiscoveryTailscaleMissing').mockImplementation(() =>
      resolvedCall(false),
    );
  });

  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('lists the local engine first with status, version and an Active marker', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([
        localEnvView({ active: true, server_version: '3.0.0' }),
        envView({
          id: 'office',
          name: 'Office box',
          url: 'https://10.0.0.5:7443',
          fingerprint: 'sha256:0123456789abcdef0123456789abcdef',
          status: 'offline',
          server_version: '2.9.1',
        }),
      ]),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvironmentsPane />, host);
    try {
      await flush();
      const text = host.textContent ?? '';
      expect(text.indexOf('This machine')).toBeLessThan(text.indexOf('Office box'));
      expect(text).toContain('Active');
      expect(text).toContain('Offline');
      expect(text).toContain('2.9.1');
      expect(text).toContain('https://10.0.0.5:7443');
      expect(text).toContain('sha256:0123…abcdef');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows a Sandbox badge for an active sandbox server', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView(), envView({ id: 'office', name: 'Office box' })]),
    );
    await makeRemoteActive('office');
    spyOn(EnvironmentService, 'Invoke').mockImplementation(
      (_env: string, method: string) =>
        resolvedCall(
          method === 'ServerInfoService.Info'
            ? JSON.stringify({
                hostname: 'box',
                os: 'linux',
                arch: 'amd64',
                app_version: '3.0.0',
                roots: [],
                terminal: true,
                sandbox: true,
                sandbox_profile: 'dind',
                tools: ['go', 'node'],
              })
            : 'null',
        ) as never,
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvironmentsPane />, host);
    try {
      await flush();
      expect(host.textContent).toContain('Sandbox');
      expect(host.querySelector('[title="Sandbox profile: dind"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows the backend error inline when the pair link is rejected', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() => resolvedCall([localEnvView()]));
    spyOn(EnvironmentService, 'Add').mockImplementation(() =>
      rejectedCall(new Error('invalid pair link: missing code')),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvironmentsPane />, host);
    try {
      await flush();
      const link = host.querySelector<HTMLInputElement>('input[aria-label="Pair link"]');
      if (link === null) {
        throw new Error('pair link input missing');
      }
      link.value = 'fabrik://pair?bad';
      link.dispatchEvent(new Event('input', { bubbles: true }));
      const add = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Add environment'),
      );
      add?.click();
      await flush();
      const alert = host.querySelector('[role="alert"]');
      expect(alert?.textContent).toContain('invalid pair link: missing code');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('adds an environment with the optional name and refreshes the list on success', async () => {
    const list = spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView()]),
    );
    const add = spyOn(EnvironmentService, 'Add').mockImplementation(() =>
      resolvedCall(envView({ id: 'office', name: 'Office box' })),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvironmentsPane />, host);
    try {
      await flush();
      const link = host.querySelector<HTMLInputElement>('input[aria-label="Pair link"]');
      const name = host.querySelector<HTMLInputElement>('input[aria-label="Environment name"]');
      if (link === null || name === null) {
        throw new Error('add inputs missing');
      }
      link.value = 'fabrik://pair?ok';
      link.dispatchEvent(new Event('input', { bubbles: true }));
      name.value = 'Office box';
      name.dispatchEvent(new Event('input', { bubbles: true }));
      const button = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Add environment'),
      );
      button?.click();
      await flush();
      expect(add).toHaveBeenCalledWith('fabrik://pair?ok', 'Office box');
      expect(list.mock.calls.length).toBeGreaterThanOrEqual(2);
      expect(host.querySelector('[role="alert"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
