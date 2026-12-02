import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { CancellablePromise } from '@wailsio/runtime';
import type { EnvironmentView } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { render } from 'solid-js/web';
import { EnvironmentService } from '../../lib/api/services.gen';
import { EnvSwitcher } from './env-switcher';
import { resetEnvironmentsStoreForTest, useEnvironmentsStore } from './use-environments';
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

async function waitForMenuItem(text: string): Promise<HTMLElement> {
  const started = Date.now();
  for (;;) {
    const item = Array.from(document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')).find(
      (el) => el.textContent?.includes(text),
    );
    if (item !== undefined) {
      return item;
    }
    if (Date.now() - started > 2000) {
      throw new Error(`Timed out waiting for menu item "${text}"`);
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

/** Kobalte menu items select on a mouse pointer-up. */
function selectMenuItem(item: HTMLElement): void {
  item.dispatchEvent(
    new PointerEvent('pointerup', {
      bubbles: true,
      cancelable: true,
      button: 0,
      pointerType: 'mouse',
    }),
  );
}

function openSwitcher(host: HTMLElement): void {
  const trigger = host.querySelector('button');
  if (trigger === null) {
    throw new Error('switcher trigger missing');
  }
  trigger.dispatchEvent(
    new PointerEvent('pointerdown', {
      bubbles: true,
      cancelable: true,
      button: 0,
      pointerType: 'mouse',
    }),
  );
}

describe('EnvSwitcher', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
  });

  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('lists every environment with its status and always offers Manage', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([
        localEnvView(),
        envView({ id: 'office', name: 'Office box', status: 'offline' }),
      ]),
    );
    await useEnvironmentsStore().refresh();

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvSwitcher onManage={() => {}} />, host);
    try {
      await flush();
      expect(host.textContent).toContain('This machine');
      openSwitcher(host);
      const office = await waitForMenuItem('Office box');
      expect(office.textContent).toContain('Offline');
      const manage = await waitForMenuItem('Manage environments');
      expect(manage).toBeDefined();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows Manage even when only the local engine exists', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() => resolvedCall([localEnvView()]));
    await useEnvironmentsStore().refresh();

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvSwitcher onManage={() => {}} />, host);
    try {
      await flush();
      openSwitcher(host);
      await waitForMenuItem('Manage environments');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('switches to a different environment and opens the environments pane from Manage', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView({ active: true }), envView({ id: 'office', name: 'Office box' })]),
    );
    const setActive = spyOn(EnvironmentService, 'SetActive').mockImplementation(() =>
      resolvedCall(undefined),
    );
    await useEnvironmentsStore().refresh();

    let manageCalls = 0;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <EnvSwitcher
          onManage={() => {
            manageCalls += 1;
          }}
        />
      ),
      host,
    );
    try {
      await flush();
      openSwitcher(host);
      selectMenuItem(await waitForMenuItem('Office box'));
      await flush();
      expect(setActive).toHaveBeenCalledWith('office');

      openSwitcher(host);
      selectMenuItem(await waitForMenuItem('Manage environments'));
      await flush();
      expect(manageCalls).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  it('does nothing when the active environment is selected again', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView({ active: true })]),
    );
    const setActive = spyOn(EnvironmentService, 'SetActive').mockImplementation(() =>
      resolvedCall(undefined),
    );
    await useEnvironmentsStore().refresh();

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvSwitcher onManage={() => {}} />, host);
    try {
      await flush();
      openSwitcher(host);
      selectMenuItem(await waitForMenuItem('This machine'));
      await flush();
      expect(setActive).not.toHaveBeenCalled();
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('EnvSwitcher in the footer', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
  });

  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('opens its menu upward from the footer', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView({ active: true }), envView({ id: 'office', name: 'Office box' })]),
    );
    await useEnvironmentsStore().refresh();

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvSwitcher onManage={() => {}} />, host);
    try {
      await flush();
      openSwitcher(host);
      await waitForMenuItem('Office box');
    } finally {
      dispose();
      host.remove();
      for (const menu of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
        menu.remove();
      }
    }
  });

  it('truncates a long machine name and keeps the full name as the tooltip', async () => {
    const longName = 'Studio workstation under the desk';
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView({ active: true, name: longName })]),
    );
    await useEnvironmentsStore().refresh();

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvSwitcher onManage={() => {}} />, host);
    try {
      await flush();
      const trigger = host.querySelector<HTMLElement>('[data-testid="env-switcher"]');
      expect(trigger?.getAttribute('title')).toBe(longName);
      const label = trigger?.querySelector('span.truncate');
      expect(label?.textContent).toBe(longName);
      expect(label?.className).toContain('max-w-[16ch]');
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('EnvSwitcher while a remote is active', () => {
  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('shows a neutral Remote placeholder until the list loads instead of This machine', async () => {
    resetEnvironmentsStoreForTest();
    await makeRemoteActive('office');
    spyOn(EnvironmentService, 'List').mockImplementation(
      () => CancellablePromise.withResolvers<EnvironmentView[] | null>().promise,
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvSwitcher onManage={() => {}} />, host);
    try {
      await flush();
      const trigger = host.querySelector('button');
      expect(trigger?.getAttribute('aria-label')).toBe('Environment: Remote…');
      expect(host.textContent).not.toContain('This machine');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows the backend status detail as a tooltip on the environment row', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([
        localEnvView(),
        envView({
          id: 'office',
          name: 'Office box',
          status: 'offline',
          status_detail: 'dial tcp 10.0.0.5:7443: i/o timeout',
        }),
      ]),
    );
    await useEnvironmentsStore().refresh();
    await makeRemoteActive('office');

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvSwitcher onManage={() => {}} />, host);
    try {
      await flush();
      openSwitcher(host);
      const office = await waitForMenuItem('Office box');
      expect(office.querySelector('[title]')?.getAttribute('title')).toBe(
        'dial tcp 10.0.0.5:7443: i/o timeout',
      );
    } finally {
      dispose();
      host.remove();
    }
  });
});
