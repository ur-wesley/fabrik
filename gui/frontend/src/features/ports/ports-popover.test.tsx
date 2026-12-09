import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { Events } from '@wailsio/runtime';
import { render } from 'solid-js/web';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type { ForwardedPort } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteclient/models';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import type { RemoteListeningPort } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { PortForwardService } from '../../lib/api/services.gen';
import { PortsPill } from './ports-pill';
import { PortsPopover } from './ports-popover';
import { toast } from 'solid-sonner';
import {
  makeRemoteActive,
  rejectedCall,
  resetEnvRuntimeForTest,
  resolvedCall,
} from '../environments/env-test-support';
import { resetEnvironmentsStoreForTest } from '../environments/use-environments';
import {
  refreshRemotePermissions,
  resetRemotePermissionsForTest,
} from '../environments/use-remote-permissions';
import { resetPortsStoreForTest, setPortsForTest, usePortsStore } from '../../stores/ports-store';
import { PopoverRoot } from '../../components/ui/popover';

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

async function waitFor<T>(find: () => T | null, timeoutMs = 2000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the ports UI');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function listeningPort(port: number, process = ''): RemoteListeningPort {
  return { port, bind: '127.0.0.1', process };
}

function forward(remotePort: number, localPort = remotePort): ForwardedPort {
  return {
    env_id: 'office',
    remote_port: remotePort,
    remote_host: '127.0.0.1',
    local_port: localPort,
    local_url: `http://127.0.0.1:${localPort}`,
    active_conns: 0,
    created_at: '2026-12-04T00:00:00Z',
  };
}

async function grantRemote(caps: Capability[]): Promise<void> {
  await makeRemoteActive('office');
  const view = JSON.stringify({
    preset: 'custom',
    all_projects: true,
    projects: [],
    caps: [Capability.CapView, ...caps],
    roots: [],
    terminal: false,
    device_id: 'dev-1',
    device_name: 'Laptop',
  });
  spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
    (_env: string, method: string) =>
      resolvedCall(method === '$server.Permissions' ? view : 'null') as never,
  );
  await refreshRemotePermissions();
}

function mountPopover(): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <PopoverRoot open>
        <PortsPopover />
      </PopoverRoot>
    ),
    host,
  );
  return { host, dispose };
}

function mountPill(): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <PortsPill />, host);
  return { host, dispose };
}

beforeEach(() => {
  resetPortsStoreForTest();
  resetRemotePermissionsForTest();
  resetEnvironmentsStoreForTest();
});

afterEach(async () => {
  resetPortsStoreForTest();
  resetRemotePermissionsForTest();
  resetEnvironmentsStoreForTest();
  await resetEnvRuntimeForTest();
  for (const portal of Array.from(document.body.querySelectorAll('[role="dialog"]'))) {
    portal.remove();
  }
});

describe('PortsPill visibility', () => {
  it('hides on This machine', async () => {
    const { host, dispose } = mountPill();
    try {
      await flush();
      expect(host.querySelector('[data-testid="footer-ports-toggle"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('hides on a remote without port forwarding', async () => {
    await grantRemote([Capability.CapChat]);
    const { host, dispose } = mountPill();
    try {
      await flush();
      expect(host.querySelector('[data-testid="footer-ports-toggle"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows on a remote with port forwarding and counts active forwards', async () => {
    await grantRemote([Capability.CapPortForward]);
    setPortsForTest({
      remotePorts: [listeningPort(3000), listeningPort(5173, 'vite')],
      forwards: [forward(3000), forward(5173)],
    });
    const { host, dispose } = mountPill();
    try {
      await waitFor(() => host.querySelector('[data-testid="footer-ports-toggle"]'));
      expect(host.querySelector('[data-testid="footer-ports-toggle"]')?.textContent).toContain('2');
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('PortsPopover', () => {
  it('renders active forwards and detected ports', async () => {
    await grantRemote([Capability.CapPortForward]);
    setPortsForTest({
      remotePorts: [listeningPort(3000), listeningPort(5173, 'vite')],
      forwards: [forward(3000)],
    });
    const { dispose } = mountPopover();
    try {
      await waitFor(() => document.body.querySelector('[data-testid="forward-3000"]'));
      const active = document.body.querySelector('[data-testid="forward-3000"]');
      const detected = await waitFor(() =>
        document.body.querySelector('[data-testid="detected-port-5173"]'),
      );
      expect(active?.textContent).toContain(':3000');
      expect(active?.textContent).toContain('127.0.0.1:3000');
      expect(detected?.textContent).toContain(':5173');
      expect(detected?.textContent).toContain('vite');
    } finally {
      dispose();
    }
  });

  it('forwards a detected port through PortForwardService', async () => {
    await grantRemote([Capability.CapPortForward]);
    setPortsForTest({ remotePorts: [listeningPort(5173, 'vite')] });
    const forwardCall = spyOn(PortForwardService, 'Forward').mockImplementation(() =>
      resolvedCall(forward(5173)),
    );
    const { dispose } = mountPopover();
    try {
      const row = await waitFor(() =>
        document.body.querySelector('[data-testid="detected-port-5173"]'),
      );
      row.querySelector('button')?.click();
      await flush();
      expect(forwardCall).toHaveBeenCalledWith('office', 5173, 0, 'vite');
    } finally {
      dispose();
    }
  });

  it('stops, opens and copies an active forward', async () => {
    await grantRemote([Capability.CapPortForward]);
    setPortsForTest({ forwards: [forward(3000, 4000)] });
    const stop = spyOn(PortForwardService, 'Stop').mockImplementation(() =>
      resolvedCall(undefined),
    );
    const open = spyOn(PortForwardService, 'OpenInBrowser').mockImplementation(() =>
      resolvedCall(undefined),
    );
    if (navigator.clipboard === undefined) {
      Object.defineProperty(navigator, 'clipboard', {
        configurable: true,
        value: { writeText: (): Promise<void> => Promise.resolve() },
      });
    }
    const writeText = spyOn(navigator.clipboard, 'writeText').mockImplementation(() =>
      Promise.resolve(),
    );
    const { dispose } = mountPopover();
    try {
      await waitFor(() => document.body.querySelector('[data-testid="forward-3000"]'));
      document.body
        .querySelector<HTMLButtonElement>('button[aria-label="Open port 3000 in browser"]')
        ?.click();
      document.body
        .querySelector<HTMLButtonElement>('button[aria-label="Copy URL for port 3000"]')
        ?.click();
      document.body
        .querySelector<HTMLButtonElement>('button[aria-label="Stop forwarding port 3000"]')
        ?.click();
      await flush();
      expect(open).toHaveBeenCalledWith('office', 3000);
      expect(writeText).toHaveBeenCalledWith('http://127.0.0.1:4000');
      expect(stop).toHaveBeenCalledWith('office', 3000);
    } finally {
      dispose();
    }
  });

  it('rejects 0, 70000 and non-numeric manual ports', async () => {
    await grantRemote([Capability.CapPortForward]);
    const forwardCall = spyOn(PortForwardService, 'Forward').mockImplementation(() =>
      resolvedCall(forward(3000)),
    );
    const { dispose } = mountPopover();
    try {
      const input = await waitFor(() =>
        document.body.querySelector<HTMLInputElement>('input[aria-label="Remote port"]'),
      );
      const form = input.closest('form');
      for (const raw of ['0', '70000', 'abc']) {
        input.value = raw;
        input.dispatchEvent(new Event('input', { bubbles: true }));
        form?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
        await flush();
        expect(document.body.textContent).toContain('Enter a remote port between 1 and 65535');
      }
      expect(forwardCall).not.toHaveBeenCalled();
    } finally {
      dispose();
    }
  });

  it('triggers a manual forward with valid ports', async () => {
    await grantRemote([Capability.CapPortForward]);
    const forwardCall = spyOn(PortForwardService, 'Forward').mockImplementation(() =>
      resolvedCall(forward(3000)),
    );
    const { dispose } = mountPopover();
    try {
      const input = await waitFor(() =>
        document.body.querySelector<HTMLInputElement>('input[aria-label="Remote port"]'),
      );
      input.value = '3000';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      input
        .closest('form')
        ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
      await flush();
      expect(forwardCall).toHaveBeenCalledWith('office', 3000, 0, '');
    } finally {
      dispose();
    }
  });

  it('follows remote port and forwards events from the store', async () => {
    await grantRemote([Capability.CapPortForward]);
    const handlers = new Map<string, (payload: { data?: unknown }) => void>();
    spyOn(Events, 'On').mockImplementation((name: string, cb: (...args: never[]) => unknown) => {
      handlers.set(name, cb as (payload: { data?: unknown }) => void);
      return () => undefined;
    });
    const store = usePortsStore();
    await store.refresh();
    handlers.get('remote-ports-changed')?.({ data: [listeningPort(8080, 'node')] });
    handlers.get('ports:forwards-changed')?.({
      data: { env_id: 'office', forwards: [forward(8080, 8081)] },
    });
    await flush();
    expect(store.remotePorts()).toEqual([listeningPort(8080, 'node')]);
    expect(store.forwards()).toEqual([forward(8080, 8081)]);
  });
});

async function typeManual(remoteRaw: string, localRaw = ''): Promise<HTMLInputElement> {
  const remote = await waitFor(() =>
    document.body.querySelector<HTMLInputElement>('input[aria-label="Remote port"]'),
  );
  remote.value = remoteRaw;
  remote.dispatchEvent(new Event('input', { bubbles: true }));
  const local = document.body.querySelector<HTMLInputElement>(
    'input[aria-label="Local port (optional)"]',
  );
  if (local !== null) {
    local.value = localRaw;
    local.dispatchEvent(new Event('input', { bubbles: true }));
  }
  return remote;
}

describe('PortsPopover manual forward', () => {
  it('keeps the drafts when the forward fails', async () => {
    await grantRemote([Capability.CapPortForward]);
    spyOn(PortForwardService, 'Forward').mockImplementation(() =>
      rejectedCall(new Error('tunnel refused')),
    );
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    const { dispose } = mountPopover();
    try {
      const remote = await typeManual('3000');
      remote
        .closest('form')
        ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
      await flush();

      expect(remote.value).toBe('3000');
      expect(toastError).toHaveBeenCalledTimes(1);
    } finally {
      toastError.mockRestore();
      dispose();
    }
  });

  it('clears the drafts once the forward is accepted', async () => {
    await grantRemote([Capability.CapPortForward]);
    spyOn(PortForwardService, 'Forward').mockImplementation(() => resolvedCall(forward(3000)));
    const { dispose } = mountPopover();
    try {
      const remote = await typeManual('3000');
      remote
        .closest('form')
        ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
      await flush();

      expect(remote.value).toBe('');
    } finally {
      dispose();
    }
  });

  it('sends one RPC when the form is submitted twice in a row', async () => {
    await grantRemote([Capability.CapPortForward]);
    const forwardCall = spyOn(PortForwardService, 'Forward').mockImplementation(() =>
      resolvedCall(forward(3000)),
    );
    const { dispose } = mountPopover();
    try {
      const remote = await typeManual('3000');
      const form = remote.closest('form');
      form?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
      form?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
      await flush();

      expect(forwardCall).toHaveBeenCalledTimes(1);
    } finally {
      dispose();
    }
  });
});

describe('PortsPopover noVNC hint', () => {
  it('badges a :6080 forward and copies the viewer path', async () => {
    await grantRemote([Capability.CapPortForward]);
    setPortsForTest({ forwards: [forward(6080, 6081)] });
    if (navigator.clipboard === undefined) {
      Object.defineProperty(navigator, 'clipboard', {
        configurable: true,
        value: { writeText: (): Promise<void> => Promise.resolve() },
      });
    }
    const writeText = spyOn(navigator.clipboard, 'writeText').mockImplementation(() =>
      Promise.resolve(),
    );
    const { dispose } = mountPopover();
    try {
      const row = await waitFor(() => document.body.querySelector('[data-testid="forward-6080"]'));
      expect(row.textContent).toContain('/vnc.html');

      document.body
        .querySelector<HTMLButtonElement>('button[aria-label="Copy URL for port 6080"]')
        ?.click();
      await flush();
      expect(writeText).toHaveBeenCalledWith('http://127.0.0.1:6081/vnc.html');
    } finally {
      writeText.mockRestore();
      dispose();
    }
  });
});
