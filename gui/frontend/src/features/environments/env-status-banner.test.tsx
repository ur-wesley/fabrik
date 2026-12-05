import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import pkg from '../../../package.json';
import { EnvironmentService } from '../../lib/api/services.gen';
import { ActiveEnvUncertainBanner, EnvBlockingPanel, EnvStatusBanner } from './env-status-banner';
import { ENVIRONMENTS_PANE_FLAG_KEY } from './env-pending-pane';
import { resetEnvironmentsStoreForTest, useEnvironmentsStore } from './use-environments';
import {
  envView,
  localEnvView,
  makeActiveUncertain,
  makeRemoteActive,
  resetEnvRuntimeForTest,
  resolvedCall,
} from './env-test-support';

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

function findButton(root: ParentNode, text: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll('button')).find((b) => b.textContent?.includes(text));
}

async function loadRemoteActive(
  remoteStatus: string,
  serverVersion = '',
  statusDetail = '',
): Promise<void> {
  spyOn(EnvironmentService, 'List').mockImplementation(() =>
    resolvedCall([
      localEnvView(),
      envView({
        id: 'office',
        name: 'Office box',
        status: remoteStatus,
        server_version: serverVersion,
        status_detail: statusDetail,
      }),
    ]),
  );
  await useEnvironmentsStore().refresh();
  await makeRemoteActive('office');
}

describe('EnvStatusBanner', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
  });

  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('is visible for an offline active remote and names the environment', async () => {
    await loadRemoteActive('offline');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvStatusBanner />, host);
    try {
      await flush();
      const banner = host.querySelector('[role="status"]');
      expect(banner?.textContent).toContain('Office box is offline');
      expect(banner?.textContent).toContain('reconnecting automatically');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('puts the backend status detail in a tooltip and reveals it through Details', async () => {
    await loadRemoteActive('offline', '', 'dial tcp 10.0.0.5:7443: connection refused');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvStatusBanner />, host);
    try {
      await flush();
      const banner = host.querySelector('[role="status"]');
      expect(banner?.getAttribute('title')).toBe('dial tcp 10.0.0.5:7443: connection refused');
      expect(host.textContent).not.toContain('connection refused');
      findButton(host, 'Details')?.click();
      await flush();
      expect(host.textContent).toContain('dial tcp 10.0.0.5:7443: connection refused');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('says Reconnecting while the remote is reconnecting', async () => {
    await loadRemoteActive('reconnecting');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvStatusBanner />, host);
    try {
      await flush();
      expect(host.textContent).toContain('Reconnecting to Office box…');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('stays hidden while the local engine is active', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() => resolvedCall([localEnvView()]));
    await useEnvironmentsStore().refresh();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvStatusBanner />, host);
    try {
      await flush();
      expect(host.querySelector('[role="status"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('EnvBlockingPanel', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
  });

  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  const cases: readonly { status: string; text: string }[] = [
    {
      status: 'version-mismatch',
      text: `Server is v2.1.0, this app is v${pkg.version}. Update the server (fabrik-server) or this app.`,
    },
    {
      status: 'pin-mismatch',
      text: "The server's certificate changed. If you rotated it, forget and re-pair. Otherwise someone may be intercepting the connection.",
    },
    {
      status: 'revoked',
      text: 'This device was revoked on the server. Re-pair to continue.',
    },
  ];

  for (const item of cases) {
    it(`blocks the main content for ${item.status} with both recovery actions`, async () => {
      await loadRemoteActive(item.status, '2.1.0');
      const host = document.createElement('div');
      document.body.appendChild(host);
      const dispose = render(() => <EnvBlockingPanel />, host);
      try {
        await flush();
        expect(host.textContent).toContain(item.text);
        expect(findButton(host, 'Switch to This machine')).toBeDefined();
        expect(findButton(host, 'Forget & re-pair')).toBeDefined();
      } finally {
        dispose();
        host.remove();
      }
    });
  }

  it('blocks with clean fallback copy for version-mismatch without a server version', async () => {
    await loadRemoteActive('version-mismatch', '');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvBlockingPanel />, host);
    try {
      await flush();
      expect(host.textContent).toContain(
        `Server version is incompatible with this app (v${pkg.version}). Update the server (fabrik-server) or this app.`,
      );
      expect(host.textContent).not.toContain('Server is v,');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows the backend status detail as a monospace Details line under the explanation', async () => {
    await loadRemoteActive('revoked', '', 'device token rejected by server');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvBlockingPanel />, host);
    try {
      await flush();
      const detail = host.querySelector('[data-testid="env-status-detail"]');
      expect(detail?.textContent).toContain('device token rejected by server');
      expect(detail?.className).toContain('font-mono');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('switches to This machine from the blocking panel', async () => {
    await loadRemoteActive('revoked');
    const setActive = spyOn(EnvironmentService, 'SetActive').mockImplementation(() =>
      resolvedCall(undefined),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvBlockingPanel />, host);
    try {
      await flush();
      findButton(host, 'Switch to This machine')?.click();
      await flush();
      expect(setActive).toHaveBeenCalledWith('local');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('forgets the environment and opens the environments pane from Forget & re-pair', async () => {
    await loadRemoteActive('revoked');
    const forget = spyOn(EnvironmentService, 'Forget').mockImplementation(() =>
      resolvedCall(undefined),
    );
    sessionStorage.clear();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <EnvBlockingPanel />, host);
    try {
      await flush();
      findButton(host, 'Forget & re-pair')?.click();
      await flush();
      expect(forget).toHaveBeenCalledWith('office');
      // The request survives the reload as a one-shot flag that the app consumes on start.
      expect(sessionStorage.getItem(ENVIRONMENTS_PANE_FLAG_KEY)).toBe('environments');
    } finally {
      dispose();
      host.remove();
      sessionStorage.clear();
    }
  });
});

describe('ActiveEnvUncertainBanner', () => {
  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('is hidden when the active environment is known', async () => {
    await resetEnvRuntimeForTest();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ActiveEnvUncertainBanner />, host);
    try {
      await flush();
      expect(host.querySelector('[data-testid="active-env-uncertain-banner"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('says the app shows This machine because the active environment is unconfirmed, with Retry', async () => {
    await makeActiveUncertain();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ActiveEnvUncertainBanner />, host);
    try {
      await flush();
      const banner = host.querySelector('[data-testid="active-env-uncertain-banner"]');
      expect(banner?.textContent).toContain(
        "Couldn't confirm which environment is active — showing This machine",
      );
      expect(findButton(host, 'Retry')).toBeDefined();
    } finally {
      dispose();
      host.remove();
    }
  });
});
