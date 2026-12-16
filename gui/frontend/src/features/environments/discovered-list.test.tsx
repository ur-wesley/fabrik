import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { CancellablePromise } from '@wailsio/runtime';
import { render } from 'solid-js/web';
import type { DiscoveredServer } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteclient/models';
import { EnvironmentService } from '../../lib/api/services.gen';
import { DiscoveredList } from './discovered-list';
import { EnvironmentsPane } from './environments-settings';
import { resetEnvironmentsStoreForTest } from './use-environments';
import {
  envView,
  localEnvView,
  rejectedCall,
  resetEnvRuntimeForTest,
  resolvedCall,
} from './env-test-support';

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

const NEVER = <T,>(): CancellablePromise<T> => CancellablePromise.withResolvers<T>().promise;

function server(
  overrides: Partial<DiscoveredServer> & Pick<DiscoveredServer, 'server_id'>,
): DiscoveredServer {
  return {
    name: overrides.server_id,
    address: '192.168.1.20:7420',
    fingerprint: 'sha256:0123456789abcdef',
    app_version: '3.0.0',
    via: 'lan',
    approval: true,
    paired: false,
    reachable: true,
    last_seen: new Date('2026-12-02T10:00:00Z'),
    ...overrides,
  } as DiscoveredServer;
}

function mountList(props: { searchingMs?: number } = {}): {
  host: HTMLElement;
  dispose: () => void;
} {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <DiscoveredList {...props} />, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function buttonWithText(host: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(host.querySelectorAll('button')).find((b) => b.textContent?.trim() === text);
}

function stubSearch(list: DiscoveredServer[], tailscaleMissing = false): void {
  spyOn(EnvironmentService, 'StartDiscovery').mockImplementation(() => resolvedCall(undefined));
  spyOn(EnvironmentService, 'StopDiscovery').mockImplementation(() => resolvedCall(undefined));
  spyOn(EnvironmentService, 'Discovered').mockImplementation(() => resolvedCall(list));
  spyOn(EnvironmentService, 'DiscoveryTailscaleMissing').mockImplementation(() =>
    resolvedCall(tailscaleMissing),
  );
  spyOn(EnvironmentService, 'List').mockImplementation(() => resolvedCall([localEnvView()]));
}

describe('DiscoveredList', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
  });

  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('renders name, address, via badge, LAN only label, and Paired or Pair', async () => {
    stubSearch([
      server({ server_id: 'srv-a', name: 'Office', address: '192.168.1.20:7420', via: 'lan' }),
      server({
        server_id: 'srv-b',
        name: 'Laptop',
        address: '100.100.1.2:7420',
        via: 'tailscale',
        reachable: false,
        approval: false,
        paired: true,
      }),
    ]);
    const { host, dispose } = mountList();
    try {
      await flush();
      const text = host.textContent ?? '';
      expect(text).toContain('Found on your network');
      expect(text).toContain('Office');
      expect(text).toContain('192.168.1.20:7420');
      expect(text).toContain('via LAN');
      expect(text).toContain('Laptop');
      expect(text).toContain('via Tailscale');
      expect(text).toContain('LAN only');
      expect(text).toContain('Paired');
      expect(buttonWithText(host, 'Pair')).toBeDefined();
      expect(host.querySelectorAll('button').length).toBe(1);
    } finally {
      dispose();
    }
  });

  it('Pair with approval opens the approval flow and shows its code', async () => {
    stubSearch([server({ server_id: 'srv-a', name: 'Office', address: '192.168.1.20:7420' })]);
    const start = spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      resolvedCall({ request_id: 'req-1', code: '482913', fingerprint: 'sha256:aa' }),
    );
    spyOn(EnvironmentService, 'AwaitPairRequest').mockImplementation(() => NEVER());
    const { host, dispose } = mountList();
    try {
      await flush();
      buttonWithText(host, 'Pair')?.click();
      await flush();
      expect(start).toHaveBeenCalledWith('https://192.168.1.20:7420', 'Office');
      const text = host.textContent ?? '';
      expect(text).toContain('Waiting for approval on 192.168.1.20:7420');
      expect(host.querySelector('[data-testid="approval-code"]')?.textContent).toBe('482 913');
      expect(host.querySelector('input[aria-label="Pair code"]')).toBeNull();
    } finally {
      dispose();
    }
  });

  it('Pair on a discovered headless server enters code entry when the server logs a code', async () => {
    stubSearch([
      server({
        server_id: 'srv-vps',
        name: 'fabrik-vps',
        address: '100.64.0.7:7420',
        approval: false,
      }),
    ]);
    const startRequest = spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      resolvedCall({
        request_id: '',
        code: '',
        fingerprint: 'sha256:aa',
        code_logged: true,
      }),
    );
    const awaitRequest = spyOn(EnvironmentService, 'AwaitPairRequest');
    const add = spyOn(EnvironmentService, 'AddWithCode').mockImplementation(() =>
      resolvedCall(envView({ id: 'vps', name: 'fabrik-vps' })),
    );
    const { host, dispose } = mountList();
    try {
      await flush();
      buttonWithText(host, 'Pair')?.click();
      await flush();
      expect(startRequest).toHaveBeenCalledWith('https://100.64.0.7:7420', 'fabrik-vps');
      expect(awaitRequest).not.toHaveBeenCalled();
      expect(host.textContent).toContain(
        'A pair code was logged to the server console. Paste it below.',
      );
      const code = host.querySelector<HTMLInputElement>('input[aria-label="Pair code"]');
      if (code === null) {
        throw new Error('pair code input missing');
      }
      expect(code.placeholder).toBe('Pair code (fbk-… or 739-418)');
      expect(code.getAttribute('inputmode')).toBeNull();
      code.value = 'fbk-abcdefghijklmnopqrstuvwxyz';
      code.dispatchEvent(new Event('input', { bubbles: true }));
      buttonWithText(host, 'Add environment')?.click();
      await flush();
      expect(add).toHaveBeenCalledWith(
        '100.64.0.7:7420',
        'fbk-abcdefghijklmnopqrstuvwxyz',
        'fabrik-vps',
      );
    } finally {
      dispose();
    }
  });

  it('falls back to code entry with the fabrik-server pair message on approval_unavailable', async () => {
    stubSearch([server({ server_id: 'srv-a', name: 'Office', address: '192.168.1.20:7420' })]);
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      rejectedCall(new Error('approval_unavailable')),
    );
    const { host, dispose } = mountList();
    try {
      await flush();
      buttonWithText(host, 'Pair')?.click();
      await flush();
      expect(host.textContent).toContain(
        "This machine can't approve requests. Enter a pair code from fabrik-server pair.",
      );
      expect(host.querySelector('input[aria-label="Pair code"]')).not.toBeNull();
    } finally {
      dispose();
    }
  });

  it('starts discovery on mount and stops it on unmount', async () => {
    stubSearch([]);
    const { dispose } = mountList();
    await flush();
    expect(EnvironmentService.StartDiscovery).toHaveBeenCalledTimes(1);
    expect(EnvironmentService.StopDiscovery).not.toHaveBeenCalled();
    dispose();
    expect(EnvironmentService.StopDiscovery).toHaveBeenCalledTimes(1);
  });

  it('starts discovery only while Settings → Environments is shown', async () => {
    stubSearch([]);
    const { host, dispose } = (() => {
      const h = document.createElement('div');
      document.body.appendChild(h);
      const d = render(() => <EnvironmentsPane />, h);
      return {
        host: h,
        dispose: () => {
          d();
          h.remove();
        },
      };
    })();
    try {
      await flush();
      expect(EnvironmentService.StartDiscovery).toHaveBeenCalledTimes(1);
      expect(host.textContent).toContain('Found on your network');
    } finally {
      dispose();
    }
    expect(EnvironmentService.StopDiscovery).toHaveBeenCalledTimes(1);
  });

  it('shows Searching first and then the empty message', async () => {
    stubSearch([]);
    const { host, dispose } = mountList({ searchingMs: 30 });
    try {
      await flush();
      expect(host.textContent).toContain('Searching…');
      await new Promise((resolve) => setTimeout(resolve, 60));
      expect(host.textContent).toContain(
        'No Fabrik machines found. Make sure sharing is on and UDP 7421 is allowed.',
      );
    } finally {
      dispose();
    }
  });

  it('shows the Tailscale note when the tailscale command is missing', async () => {
    stubSearch([], true);
    const { host, dispose } = mountList();
    try {
      await flush();
      expect(host.textContent).toContain('Tailscale not found — showing LAN only');
    } finally {
      dispose();
    }
  });

  it('warns and disables Pair on a conflicted row', async () => {
    stubSearch([
      server({ server_id: 'srv-a', name: 'Office', address: '192.168.1.20:7420', conflict: true }),
    ]);
    const { host, dispose } = mountList();
    try {
      await flush();
      expect(host.textContent).toContain('Several machines claim this identity');
      const pairButton = buttonWithText(host, 'Pair');
      expect(pairButton).toBeDefined();
      expect(pairButton?.disabled).toBe(true);
    } finally {
      dispose();
    }
  });

  it('stops discovery when the page unmounts before Start resolves', async () => {
    stubSearch([]);
    const pending = CancellablePromise.withResolvers<void>();
    spyOn(EnvironmentService, 'StartDiscovery').mockImplementation(() => pending.promise);
    const { dispose } = mountList();
    await flush();
    dispose();
    expect(EnvironmentService.StopDiscovery).toHaveBeenCalledTimes(1);
    pending.resolve();
    await flush();
    expect(EnvironmentService.StopDiscovery).toHaveBeenCalledTimes(2);
  });

  it('does not start discovery when the list is not active', async () => {
    stubSearch([]);
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <DiscoveredList active={false} />, host);
    try {
      await flush();
      expect(EnvironmentService.StartDiscovery).not.toHaveBeenCalled();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows a failed pair start as a notice instead of an unhandled rejection', async () => {
    stubSearch([server({ server_id: 'srv-a', name: 'Office', address: '192.168.1.20:7420' })]);
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      rejectedCall(new Error('boom')),
    );
    const { host, dispose } = mountList();
    try {
      await flush();
      buttonWithText(host, 'Pair')?.click();
      await flush();
      expect(host.querySelector('[role="alert"]')?.textContent).toContain('boom');
    } finally {
      dispose();
    }
  });

  it('strips control and bidi characters from a server name', async () => {
    stubSearch([server({ server_id: 'srv-a', name: 'Off‮ce\u0007', address: '192.168.1.20:7420' })]);
    const { host, dispose } = mountList();
    try {
      await flush();
      expect(host.textContent).toContain('Offce');
      expect(host.textContent).not.toContain('‮');
    } finally {
      dispose();
    }
  });
});
