import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { CancellablePromise } from '@wailsio/runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import { EnvBlockingPanel } from './env-status-banner';
import { EnvironmentsPane } from './environments-settings';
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

/** A call that stays pending until the test ends, to observe the in-flight state. */
function pendingCall<T>(): CancellablePromise<T> {
  return CancellablePromise.withResolvers<T>().promise;
}

function buttonByText(text: string): HTMLButtonElement | undefined {
  return Array.from(document.body.querySelectorAll('button'))
    .filter((b) => b.textContent?.trim() === text)
    .at(-1);
}

describe('in-flight forget actions', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
  });

  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('disables Forget & re-pair while the forget call is in flight', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([
        localEnvView(),
        envView({ id: 'office', name: 'Office box', status: 'revoked' }),
      ]),
    );
    await makeRemoteActive('office');
    await import('./use-environments').then((m) => m.useEnvironmentsStore().refresh());
    const forget = spyOn(EnvironmentService, 'Forget').mockImplementation(() => pendingCall());
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvBlockingPanel />, host);
    try {
      await flush();
      const button = buttonByText('Forget & re-pair');
      button?.click();
      await flush();
      expect(forget).toHaveBeenCalledTimes(1);
      expect(buttonByText('Forget & re-pair')?.disabled).toBe(true);
      // A second click while in flight must not submit again.
      buttonByText('Forget & re-pair')?.click();
      await flush();
      expect(forget).toHaveBeenCalledTimes(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  it('gives the blocking panel initial focus on the primary action', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([
        localEnvView(),
        envView({ id: 'office', name: 'Office box', status: 'revoked' }),
      ]),
    );
    await makeRemoteActive('office');
    await import('./use-environments').then((m) => m.useEnvironmentsStore().refresh());
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvBlockingPanel />, host);
    try {
      await flush();
      expect(document.activeElement === buttonByText('Forget & re-pair')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  it('disables the Forget confirmation while the pane forget call is in flight', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView(), envView({ id: 'office', name: 'Office box' })]),
    );
    const forget = spyOn(EnvironmentService, 'Forget').mockImplementation(() => pendingCall());
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvironmentsPane />, host);
    try {
      await flush();
      const rowForget = Array.from(host.querySelectorAll('button')).find(
        (b) => b.textContent?.trim() === 'Forget',
      );
      rowForget?.click();
      await flush();
      buttonByText('Forget')?.click();
      await flush();
      expect(forget).toHaveBeenCalledTimes(1);
      expect(buttonByText('Forget')?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });
});
