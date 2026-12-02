import { Events } from '@wailsio/runtime';
import { createSignal } from 'solid-js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import {
  getActiveEnv,
  invokeRemoteQuietly,
  isLocalEnv,
  isPermissionDenied,
  setMachineNameProvider,
} from '../../lib/api/env-runtime';
import { isTerminalEnvStatus } from './env-status';
import { useEnvironmentsStore } from './use-environments';

export { isPermissionDenied };

const PERMISSIONS_METHOD = '$server.Permissions';
const REFRESH_INTERVAL_MS = 30_000;
const DEFAULT_MACHINE_NAME = 'the remote machine';

/** The answer to $server.Permissions (PermissionsView on the server). */
export interface RemotePermissionsView {
  readonly preset: string;
  readonly all_projects: boolean;
  readonly projects?: readonly string[] | null;
  readonly caps: readonly Capability[] | null;
  readonly roots?: readonly string[] | null;
  readonly terminal: boolean;
  readonly device_id: string;
  readonly device_name: string;
}

export interface RemotePermissions {
  /** True when this window may use the capability on the active machine. View is always allowed. */
  can(cap: Capability): boolean;
  /** False while a remote machine's permissions are still unknown. Local is always loaded. */
  readonly loaded: boolean;
  /** The name of the active machine, for "Not permitted on <machine>". */
  machineName(): string;
  /** "Not permitted on <machine>" when the capability is missing, otherwise undefined (a title). */
  deniedTitle(cap: Capability): string | undefined;
}

interface LoadedPermissions {
  readonly envId: string;
  readonly view: RemotePermissionsView;
}

interface InFlightRefresh {
  readonly envId: string;
  readonly promise: Promise<void>;
}

const [loaded, setLoaded] = createSignal<LoadedPermissions | null>(null);

// The refresh in progress, keyed by the env it asks. A request for another env never joins it.
let inFlight: InFlightRefresh | null = null;
// The env whose first load was already requested, so renders do not re-request after a failure.
let requestedEnv: string | null = null;
let refreshTimer: ReturnType<typeof setInterval> | undefined;
let cancelResyncListener: (() => void) | undefined;

function currentView(): RemotePermissionsView | null {
  const entry = loaded();
  return entry !== null && entry.envId === getActiveEnv() ? entry.view : null;
}

function remoteMachineName(): string {
  return useEnvironmentsStore().activeEnvironment()?.name ?? DEFAULT_MACHINE_NAME;
}

setMachineNameProvider(remoteMachineName);

/**
 * Fetches the active machine's permissions. The request is silent: a refused or failed fetch
 * never toasts, and the last answer for the same machine is kept.
 */
export function refreshRemotePermissions(): Promise<void> {
  if (isLocalEnv()) {
    return Promise.resolve();
  }
  const envId = getActiveEnv();
  if (inFlight !== null && inFlight.envId === envId) {
    return inFlight.promise;
  }
  // Declared before run() so the finally block can always read it.
  let request: InFlightRefresh | null = null;
  const run = async (): Promise<void> => {
    try {
      // Deferred one microtask: a synchronous throw from the call then still reaches the finally
      // only after `request` is set, so inFlight is always cleared.
      // An env switch in that gap means this request is no longer wanted: skip it.
      const view = await Promise.resolve().then(() =>
        getActiveEnv() === envId
          ? invokeRemoteQuietly<RemotePermissionsView | null>(PERMISSIONS_METHOD, [])
          : null,
      );
      if (view !== null && getActiveEnv() === envId) {
        setLoaded({ envId, view });
      }
    } catch {
      // The next refresh (env:resync or the timer) retries; write actions stay disabled.
    } finally {
      if (inFlight === request) {
        inFlight = null;
      }
    }
  };
  const started: InFlightRefresh = { envId, promise: run() };
  request = started;
  inFlight = started;
  return started.promise;
}

// Polling runs only while a remote machine is active and not in a terminal status (revoked,
// version or pin mismatch), where the user must act before the permissions can change again.
function shouldWatch(): boolean {
  if (isLocalEnv()) {
    return false;
  }
  const status = useEnvironmentsStore().activeEnvironment()?.status;
  return status === undefined || !isTerminalEnvStatus(status);
}

function stopWatching(): void {
  if (refreshTimer !== undefined) {
    clearInterval(refreshTimer);
    refreshTimer = undefined;
  }
  cancelResyncListener?.();
  cancelResyncListener = undefined;
}

function tick(): void {
  syncWatching();
  if (refreshTimer !== undefined) {
    void refreshRemotePermissions();
  }
}

// Starts the timer and the resync listener when a remote is watchable; stops them otherwise.
function syncWatching(): void {
  if (!shouldWatch()) {
    stopWatching();
    return;
  }
  if (refreshTimer !== undefined) {
    return;
  }
  try {
    cancelResyncListener = Events.On('env:resync', () => {
      if (shouldWatch()) {
        void refreshRemotePermissions();
      }
    });
  } catch {
    /* browser / unit test runtime */
  }
  refreshTimer = setInterval(tick, REFRESH_INTERVAL_MS);
}

// Whether this window may use a capability on the active machine. View is always allowed.
function canUse(cap: Capability): boolean {
  if (isLocalEnv() || cap === Capability.CapView) {
    return true;
  }
  const view = currentView();
  if (view === null) {
    return false;
  }
  if (cap === Capability.CapTerminal && !view.terminal) {
    return false;
  }
  return (view.caps ?? []).includes(cap);
}

/**
 * What this window may do on the active machine. Local is unrestricted. A remote machine is
 * restricted to its permissions; until they load, only view is allowed, so write buttons never
 * flash enabled.
 */
export function useRemotePermissions(): RemotePermissions {
  if (isLocalEnv()) {
    stopWatching();
  } else {
    syncWatching();
    const envId = getActiveEnv();
    if (currentView() === null && requestedEnv !== envId) {
      requestedEnv = envId;
      void refreshRemotePermissions();
    }
  }
  return {
    can: canUse,
    deniedTitle: (cap) => (canUse(cap) ? undefined : `Not permitted on ${remoteMachineName()}`),
    get loaded() {
      return isLocalEnv() || currentView() !== null;
    },
    machineName: remoteMachineName,
  };
}

/** Test seam: whether the refresh timer is running. */
export function isRemotePermissionsWatchingForTest(): boolean {
  return refreshTimer !== undefined;
}

/** Test seam: forgets the loaded permissions and stops the refresh timer and listener. */
export function resetRemotePermissionsForTest(): void {
  setLoaded(null);
  inFlight = null;
  requestedEnv = null;
  stopWatching();
}
