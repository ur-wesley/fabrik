import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { Events } from '@wailsio/runtime';
import { EnvironmentService as BindingEnvironmentService } from '../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type { ForwardedPort } from '../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteclient/models';
import { Capability } from '../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import type { RemoteListeningPort } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { PortForwardService } from '../lib/api/services.gen';
import {
  makeRemoteActive,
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
