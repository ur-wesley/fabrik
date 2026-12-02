import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { CancellablePromise } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { invokeRemote } from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import {
  envView,
  makeRemoteActive,
  rejectedCall,
  resetEnvRuntimeForTest,
  resolvedCall,
} from './env-test-support';
import { resetEnvironmentsStoreForTest, useEnvironmentsStore } from './use-environments';
import {
  isPermissionDenied,
  isRemotePermissionsWatchingForTest,
  refreshRemotePermissions,
  resetRemotePermissionsForTest,
  useRemotePermissions,
} from './use-remote-permissions';
import { setActiveEnvForTest } from '../../lib/api/env-runtime';

// Resolves with the error a call rejects with, or undefined if it resolves.
async function rejectionOf(call: PromiseLike<unknown>): Promise<unknown> {
  try {
    await call;
  } catch (error) {
    return error;
  }
  return undefined;
}

// Lets the deferred refresh call reach the binding before the test checks it.
const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

const ALL_CAPS: Capability[] = [
  Capability.CapView,
  Capability.CapChat,
  Capability.CapRun,
  Capability.CapEdit,
  Capability.CapGitWrite,
  Capability.CapTerminal,
  Capability.CapAddProjects,
  Capability.CapMachineSetup,
];

function permissionsView(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    preset: 'view',
    all_projects: true,
    projects: [],
    caps: [Capability.CapView],
    roots: ['C:/shared'],
    terminal: false,
    device_id: 'dev-1',
    device_name: 'Laptop',
    ...overrides,
  };
}

function stubPermissions(view: unknown): InvokeSpy {
  return spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
    () => resolvedCall(JSON.stringify(view)) as never,
  );
}

function stubInvokeNeverAnswers(): InvokeSpy {
  return spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
    () => CancellablePromise.withResolvers<string>().promise as never,
  );
}

type InvokeSpy = ReturnType<typeof spyOn<typeof BindingEnvironmentService, 'Invoke'>>;

let toastError: ReturnType<typeof spyOn<typeof toast, 'error'>>;

beforeEach(async () => {
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
  resetEnvironmentsStoreForTest();
  toastError = spyOn(toast, 'error').mockImplementation(() => '');
});

afterEach(async () => {
  toastError.mockRestore();
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
  resetEnvironmentsStoreForTest();
});

describe('useRemotePermissions locally', () => {
  it('allows every capability and repo on This machine without asking the server', () => {
    const invoke = spyOn(BindingEnvironmentService, 'Invoke');
    const perms = useRemotePermissions();
    for (const cap of ALL_CAPS) {
      expect(perms.can(cap)).toBe(true);
    }
    expect(perms.loaded).toBe(true);
    expect(invoke).not.toHaveBeenCalled();
    invoke.mockRestore();
  });
});

describe('useRemotePermissions on a remote machine', () => {
  it('allows view and denies write actions until the permissions have loaded', async () => {
    await makeRemoteActive('office');
    const invoke = stubInvokeNeverAnswers();
    const perms = useRemotePermissions();
    expect(perms.loaded).toBe(false);
    expect(perms.can(Capability.CapView)).toBe(true);
    expect(perms.can(Capability.CapChat)).toBe(false);
    expect(perms.can(Capability.CapEdit)).toBe(false);
    await flush();
    expect(invoke).toHaveBeenCalled();
    invoke.mockRestore();
  });

  it('denies chat for a view-only device', async () => {
    await makeRemoteActive('office');
    const invoke = stubPermissions(permissionsView());
    await refreshRemotePermissions();
    const perms = useRemotePermissions();
    expect(perms.loaded).toBe(true);
    expect(perms.can(Capability.CapView)).toBe(true);
    expect(perms.can(Capability.CapChat)).toBe(false);
    expect(perms.can(Capability.CapRun)).toBe(false);
    invoke.mockRestore();
  });

  it.each([
    Capability.CapChat,
    Capability.CapRun,
    Capability.CapEdit,
    Capability.CapGitWrite,
    Capability.CapAddProjects,
    Capability.CapMachineSetup,
  ])('grants %s when the device holds it and denies the others', async (cap) => {
    await makeRemoteActive('office');
    const invoke = stubPermissions(permissionsView({ caps: [Capability.CapView, cap] }));
    await refreshRemotePermissions();
    const perms = useRemotePermissions();
    expect(perms.can(cap)).toBe(true);
    for (const other of ALL_CAPS.filter((c) => c !== cap && c !== Capability.CapView)) {
      expect(perms.can(other)).toBe(false);
    }
    invoke.mockRestore();
  });

  it('keeps terminal behind the server ceiling even when the device holds the capability', async () => {
    await makeRemoteActive('office');
    const invoke = stubPermissions(
      permissionsView({ caps: [Capability.CapView, Capability.CapTerminal], terminal: false }),
    );
    await refreshRemotePermissions();
    expect(useRemotePermissions().can(Capability.CapTerminal)).toBe(false);
    invoke.mockRestore();
  });

  it('grants terminal when the server ceiling and the device both allow it', async () => {
    await makeRemoteActive('office');
    const invoke = stubPermissions(
      permissionsView({ caps: [Capability.CapView, Capability.CapTerminal], terminal: true }),
    );
    await refreshRemotePermissions();
    expect(useRemotePermissions().can(Capability.CapTerminal)).toBe(true);
    invoke.mockRestore();
  });
});

describe('permission denied errors', () => {
  it('recognizes only errors that start with permission_denied:', () => {
    expect(isPermissionDenied(new Error('permission_denied: chat not granted'))).toBe(true);
    expect(isPermissionDenied(new Error('boom'))).toBe(false);
    expect(isPermissionDenied(new Error('not permission_denied: x'))).toBe(false);
  });

  it('shows the machine name in the toast with the denial detail as the description', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([envView({ id: 'office', name: 'Office box' })]),
    );
    await makeRemoteActive('office');
    await useEnvironmentsStore().refresh();
    const invoke = spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
      () => rejectedCall(new Error('permission_denied: chat not granted to Laptop')) as never,
    );

    const denied = await rejectionOf(invokeRemote('Chat.Send', []));
    expect(isPermissionDenied(denied)).toBe(true);
    expect(toastError).toHaveBeenCalledTimes(1);
    expect(toastError.mock.calls[0]?.[0]).toBe('Not permitted on Office box');
    expect(toastError.mock.calls[0]?.[1]).toEqual({
      description: 'chat not granted to Laptop',
    });
    invoke.mockRestore();
  });

  it('toasts an identical denial at most once within three seconds', async () => {
    await makeRemoteActive('office');
    const invoke = spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
      () => rejectedCall(new Error('permission_denied: run not granted')) as never,
    );
    expect(isPermissionDenied(await rejectionOf(invokeRemote('Run.Start', [])))).toBe(true);
    expect(isPermissionDenied(await rejectionOf(invokeRemote('Run.Start', [])))).toBe(true);
    expect(toastError).toHaveBeenCalledTimes(1);
    invoke.mockRestore();
  });

  it('does not toast ordinary errors', async () => {
    await makeRemoteActive('office');
    const invoke = spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
      () => rejectedCall(new Error('connection reset')) as never,
    );
    const other = await rejectionOf(invokeRemote('Run.Start', []));
    expect(other).toBeInstanceOf(Error);
    expect(isPermissionDenied(other)).toBe(false);
    expect(toastError).not.toHaveBeenCalled();
    invoke.mockRestore();
  });
});

describe('background refresh', () => {
  it('is silent: a refused refresh does not toast', async () => {
    await makeRemoteActive('office');
    const invoke = spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
      () => rejectedCall(new Error('permission_denied: not granted')) as never,
    );
    await refreshRemotePermissions();
    expect(invoke).toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
    invoke.mockRestore();
  });

  it('does not reuse an in-flight refresh that belongs to another environment', async () => {
    await makeRemoteActive('office');
    const invoke = stubInvokeNeverAnswers();
    void refreshRemotePermissions();
    await flush();
    setActiveEnvForTest('branch');
    void refreshRemotePermissions();
    await flush();
    expect(invoke).toHaveBeenCalledTimes(2);
    invoke.mockRestore();
  });

  it('reuses an in-flight refresh for the same environment', async () => {
    await makeRemoteActive('office');
    const invoke = stubInvokeNeverAnswers();
    void refreshRemotePermissions();
    void refreshRemotePermissions();
    await flush();
    expect(invoke).toHaveBeenCalledTimes(1);
    invoke.mockRestore();
  });

  it('polls while a remote is active and stops when the active environment is local', async () => {
    await makeRemoteActive('office');
    const invoke = stubPermissions(permissionsView());
    useRemotePermissions();
    expect(isRemotePermissionsWatchingForTest()).toBe(true);
    setActiveEnvForTest('local');
    useRemotePermissions();
    expect(isRemotePermissionsWatchingForTest()).toBe(false);
    invoke.mockRestore();
  });

  it('stops polling when the remote is in a terminal status such as revoked', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([envView({ id: 'office', name: 'Office box', status: 'revoked' })]),
    );
    await makeRemoteActive('office');
    await useEnvironmentsStore().refresh();
    const invoke = stubPermissions(permissionsView());
    useRemotePermissions();
    expect(isRemotePermissionsWatchingForTest()).toBe(false);
    invoke.mockRestore();
  });
});

describe('deniedTitle', () => {
  it('names the machine only when the capability is missing', async () => {
    await makeRemoteActive('office');
    const invoke = stubPermissions(
      permissionsView({ caps: [Capability.CapView, Capability.CapChat] }),
    );
    await refreshRemotePermissions();
    const perms = useRemotePermissions();
    expect(perms.deniedTitle(Capability.CapChat)).toBeUndefined();
    expect(perms.deniedTitle(Capability.CapRun)).toBe('Not permitted on the remote machine');
    invoke.mockRestore();
  });
});

describe('refresh failure', () => {
  it('clears the in-flight refresh when the call throws synchronously, so a retry fetches again', async () => {
    await makeRemoteActive('office');
    const invoke = spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(() => {
      throw new Error('bridge down');
    });
    await refreshRemotePermissions();
    expect(invoke).toHaveBeenCalledTimes(1);

    invoke.mockImplementation(
      () =>
        resolvedCall(
          JSON.stringify(permissionsView({ caps: [Capability.CapView, Capability.CapChat] })),
        ) as never,
    );
    await refreshRemotePermissions();
    expect(invoke).toHaveBeenCalledTimes(2);
    expect(useRemotePermissions().can(Capability.CapChat)).toBe(true);
    invoke.mockRestore();
  });
});
