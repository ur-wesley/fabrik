import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { Events } from '@wailsio/runtime';
import { EnvironmentService as BindingEnvironmentService } from '../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type { ForwardedPort } from '../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteclient/models';
import { Capability } from '../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import type { RemoteListeningPort } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { PortForwardService } from '../lib/api/services.gen';
import {
  makeRemoteActive,
  rejectedCall,
  resetEnvRuntimeForTest,
  resolvedCall,
} from '../features/environments/env-test-support';
import { resetEnvironmentsStoreForTest } from '../features/environments/use-environments';
import {
  refreshRemotePermissions,
  resetRemotePermissionsForTest,
} from '../features/environments/use-remote-permissions';
import { usePortsStore } from './ports-store';
import { resetPortsStoreForTest, setPortsForTest } from './ports-store';
import { toast } from 'solid-sonner';

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

const AUTO_FORWARD_KEY = 'fabrik.ports.auto-forward.v1';

type Handler = (payload: { readonly data?: unknown }) => void;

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

function captureEvents(): Map<string, Handler> {
  const handlers = new Map<string, Handler>();
  spyOn(Events, 'On').mockImplementation((name: string, cb: (...args: never[]) => unknown) => {
    handlers.set(name, cb as Handler);
    return () => undefined;
  });
  return handlers;
}

beforeEach(() => {
  resetPortsStoreForTest();
  resetRemotePermissionsForTest();
  resetEnvironmentsStoreForTest();
  localStorage.removeItem(AUTO_FORWARD_KEY);
});

afterEach(async () => {
  resetPortsStoreForTest();
  resetRemotePermissionsForTest();
  resetEnvironmentsStoreForTest();
  localStorage.removeItem(AUTO_FORWARD_KEY);
  await resetEnvRuntimeForTest();
});

describe('ports store auto-forward', () => {
  it('forwards a newly detected port when auto-forward is on', async () => {
    await grantRemote([Capability.CapPortForward]);
    const handlers = captureEvents();
    const forwardCall = spyOn(PortForwardService, 'Forward').mockImplementation(() =>
      resolvedCall(forward(3000)),
    );
    const store = usePortsStore();
    store.setAutoForward(true);
    handlers.get('remote-ports-changed')?.({ data: [listeningPort(3000, 'node')] });
    await flush();
    expect(forwardCall).toHaveBeenCalledWith('office', 3000, 0, 'node');
  });

  it('does not auto-forward a port the user stopped this session', async () => {
    await grantRemote([Capability.CapPortForward]);
    const handlers = captureEvents();
    spyOn(PortForwardService, 'Stop').mockImplementation(() => resolvedCall(undefined));
    const forwardCall = spyOn(PortForwardService, 'Forward').mockImplementation(() =>
      resolvedCall(forward(3000)),
    );
    setPortsForTest({ forwards: [forward(3000)] });
    const store = usePortsStore();
    store.setAutoForward(true);
    await store.stop(3000);
    handlers.get('remote-ports-changed')?.({ data: [listeningPort(3000, 'node')] });
    await flush();
    expect(forwardCall).not.toHaveBeenCalled();
  });
});

describe('ports store live events', () => {
  it('reloads on env:resync', async () => {
    await grantRemote([Capability.CapPortForward]);
    const handlers = captureEvents();
    const remote = spyOn(PortForwardService, 'ListRemote').mockImplementation(() =>
      resolvedCall([]),
    );
    const store = usePortsStore();
    await store.refresh();
    const callsAfterMount = remote.mock.calls.length;
    handlers.get('env:resync')?.({ data: { id: 'office' } });
    await flush();
    expect(remote.mock.calls.length).toBeGreaterThan(callsAfterMount);
  });

  it('ignores forwards for another environment', async () => {
    await grantRemote([Capability.CapPortForward]);
    const handlers = captureEvents();
    const store = usePortsStore();
    handlers.get('ports:forwards-changed')?.({
      data: { env_id: 'elsewhere', forwards: [forward(9999)] },
    });
    expect(store.forwards()).toEqual([]);
    handlers.get('ports:forwards-changed')?.({
      data: { env_id: 'office', forwards: [forward(3000)] },
    });
    expect(store.forwards().map((item) => item.remote_port)).toEqual([3000]);
  });
});

function installClipboard(): { readonly written: string[] } {
  const written: string[] = [];
  const clipboard = {
    writeText: (text: string): Promise<void> => {
      written.push(text);
      return Promise.resolve();
    },
  };
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: clipboard });
  return { written };
}

function remoteForward(
  remotePort: number,
  localPort: number,
  localUrl: string,
  label = '',
): ForwardedPort {
  return { ...forward(remotePort, localPort), local_url: localUrl, label };
}

describe('ports store forward results and duplicates', () => {
  it('returns true when the backend accepts the forward', async () => {
    await grantRemote([Capability.CapPortForward]);
    spyOn(PortForwardService, 'Forward').mockImplementation(() => resolvedCall(forward(3000)));
    const store = usePortsStore();

    expect(await store.forward(3000)).toBe(true);
    expect(store.forwards().map((item) => item.remote_port)).toEqual([3000]);
  });

  it('returns false and toasts when the forward fails', async () => {
    await grantRemote([Capability.CapPortForward]);
    spyOn(PortForwardService, 'Forward').mockImplementation(() =>
      rejectedCall(new Error('tunnel refused')),
    );
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    const store = usePortsStore();

    expect(await store.forward(3000)).toBe(false);
    expect(store.forwards()).toEqual([]);
    expect(toastError).toHaveBeenCalledTimes(1);
    toastError.mockRestore();
  });

  it('sends one RPC when the same port is forwarded twice at once', async () => {
    await grantRemote([Capability.CapPortForward]);
    const forwardCall = spyOn(PortForwardService, 'Forward').mockImplementation(() =>
      resolvedCall(forward(3000)),
    );
    const store = usePortsStore();

    const [first, second] = await Promise.all([store.forward(3000), store.forward(3000)]);
    expect([first, second]).toEqual([true, false]);
    expect(forwardCall).toHaveBeenCalledTimes(1);
  });
});

describe('ports store copy URL', () => {
  it('copies the forward local_url so a custom scheme survives', async () => {
    await grantRemote([Capability.CapPortForward]);
    const clipboard = installClipboard();
    setPortsForTest({ forwards: [remoteForward(3000, 4000, 'https://127.0.0.1:4000/app')] });
    const store = usePortsStore();

    await store.copyUrl(3000);
    expect(clipboard.written).toEqual(['https://127.0.0.1:4000/app']);
  });

  it('falls back to the loopback address when local_url is empty', async () => {
    await grantRemote([Capability.CapPortForward]);
    const clipboard = installClipboard();
    setPortsForTest({ forwards: [remoteForward(3000, 4000, '')] });
    const store = usePortsStore();

    await store.copyUrl(3000);
    expect(clipboard.written).toEqual(['http://127.0.0.1:4000']);
  });

  it('appends the viewer path for a noVNC forward', async () => {
    await grantRemote([Capability.CapPortForward]);
    const clipboard = installClipboard();
    setPortsForTest({
      forwards: [remoteForward(6080, 6081, 'http://127.0.0.1:6081'), forward(3100)],
    });
    const store = usePortsStore();

    await store.copyUrl(6080);
    await store.copyUrl(3100);
    expect(clipboard.written).toEqual(['http://127.0.0.1:6081/vnc.html', 'http://127.0.0.1:3100']);
  });
});

describe('ports store failed auto-forwards', () => {
  it('does not retry a failing port on every ports event', async () => {
    await grantRemote([Capability.CapPortForward]);
    const handlers = captureEvents();
    const forwardCall = spyOn(PortForwardService, 'Forward').mockImplementation(() =>
      rejectedCall(new Error('tunnel refused')),
    );
    const store = usePortsStore();
    store.setAutoForward(true);

    handlers.get('remote-ports-changed')?.({ data: [listeningPort(3000, 'node')] });
    await flush();
    handlers.get('remote-ports-changed')?.({ data: [listeningPort(3000, 'node')] });
    await flush();

    expect(forwardCall).toHaveBeenCalledTimes(1);
  });

  it('lets a manual forward retry a port that automatic forwarding gave up on', async () => {
    await grantRemote([Capability.CapPortForward]);
    const handlers = captureEvents();
    const forwardCall = spyOn(PortForwardService, 'Forward').mockImplementationOnce(() =>
      rejectedCall(new Error('tunnel refused')),
    );
    const store = usePortsStore();
    store.setAutoForward(true);
    handlers.get('remote-ports-changed')?.({ data: [listeningPort(3000, 'node')] });
    await flush();
    expect(forwardCall).toHaveBeenCalledTimes(1);

    forwardCall.mockImplementation(() => resolvedCall(forward(3000)));
    expect(await store.forward(3000, 0, 'node')).toBe(true);
    expect(store.forwards().map((item) => item.remote_port)).toEqual([3000]);
  });
});

describe('ports store connection state', () => {
  it('clears detected ports and reports offline when the environment drops', async () => {
    await grantRemote([Capability.CapPortForward]);
    const handlers = captureEvents();
    setPortsForTest({ remotePorts: [listeningPort(3000, 'node')] });
    const store = usePortsStore();
    expect(store.connected()).toBe(true);

    handlers.get('env:status')?.({ data: { id: 'office', status: 'offline', detail: '' } });

    expect(store.connected()).toBe(false);
    expect(store.remotePorts()).toEqual([]);
  });

  it('ignores the status of another environment and reconnects in place', async () => {
    await grantRemote([Capability.CapPortForward]);
    const handlers = captureEvents();
    const remote = spyOn(PortForwardService, 'ListRemote').mockImplementation(() =>
      resolvedCall([listeningPort(3000, 'node')]),
    );
    spyOn(PortForwardService, 'List').mockImplementation(() => resolvedCall([]));
    const store = usePortsStore();

    handlers.get('env:status')?.({ data: { id: 'elsewhere', status: 'offline' } });
    expect(store.connected()).toBe(true);

    handlers.get('env:status')?.({ data: { id: 'office', status: 'connected' } });
    await flush();

    expect(store.connected()).toBe(true);
    expect(remote).toHaveBeenCalled();
    expect(store.remotePorts()).toEqual([listeningPort(3000, 'node')]);
  });
});
