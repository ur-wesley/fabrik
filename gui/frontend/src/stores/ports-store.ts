import { Events } from '@wailsio/runtime';
import { createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import type { RemoteListeningPort } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { ForwardedPort } from '../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteclient/models';
import { Capability } from '../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { getActiveEnv, isLocalEnv } from '../lib/api/env-runtime';
import { PortForwardService } from '../lib/api/services.gen';
import { messageOf } from '../lib/error-message';
import { useRemotePermissions } from '../features/environments/use-remote-permissions';

const AUTO_FORWARD_STORAGE_KEY = 'fabrik.ports.auto-forward.v1';
const REMOTE_PORTS_EVENT = 'remote-ports-changed';
const FORWARDS_EVENT = 'ports:forwards-changed';
const ENV_RESYNC_EVENT = 'env:resync';
const ENV_STATUS_EVENT = 'env:status';

const [remotePorts, setRemotePorts] = createSignal<readonly RemoteListeningPort[]>([]);
const [forwards, setForwards] = createSignal<readonly ForwardedPort[]>([]);
const [autoForward, setAutoForwardSignal] = createSignal(false);
const [loading, setLoading] = createSignal(false);
const [error, setError] = createSignal<string | null>(null);

let gate: () => boolean = () => false;
let started = false;
let cancelers: Array<() => void> = [];
// Ports the user explicitly stopped this session, per environment. Auto-forward skips them.
const stoppedByEnv = new Map<string, Set<number>>();
// Remote ports an automatic forward is already in flight for, so a burst of events cannot duplicate it.
const autoForwardInFlight = new Set<number>();

function active(): boolean {
  return !isLocalEnv() && gate();
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function readAutoForwardMap(): Record<string, boolean> {
  try {
    const raw = localStorage.getItem(AUTO_FORWARD_STORAGE_KEY);
    if (raw === null) {
      return {};
    }
    const parsed: unknown = JSON.parse(raw);
    if (!isRecord(parsed)) {
      return {};
    }
    const out: Record<string, boolean> = {};
    for (const [envId, value] of Object.entries(parsed)) {
      if (typeof value === 'boolean') {
        out[envId] = value;
      }
    }
    return out;
  } catch {
    return {};
  }
}

function writeAutoForward(envId: string, value: boolean): void {
  try {
    const map = readAutoForwardMap();
    map[envId] = value;
    localStorage.setItem(AUTO_FORWARD_STORAGE_KEY, JSON.stringify(map));
  } catch {
    // Storage unavailable: the in-memory setting still applies for this session.
  }
}

function loadAutoForward(envId: string): void {
  setAutoForwardSignal(readAutoForwardMap()[envId] === true);
}

function sortForwards(list: readonly ForwardedPort[]): readonly ForwardedPort[] {
  return [...list].toSorted((a, b) => a.remote_port - b.remote_port);
}

function parseListeningPorts(raw: unknown): readonly RemoteListeningPort[] | null {
  if (!Array.isArray(raw)) {
    return null;
  }
  const out: RemoteListeningPort[] = [];
  for (const item of raw) {
    if (!isRecord(item) || typeof item.port !== 'number' || !Number.isInteger(item.port)) {
      continue;
    }
    out.push({
      port: item.port,
      bind: typeof item.bind === 'string' ? item.bind : '',
      process: typeof item.process === 'string' ? item.process : '',
      pid: typeof item.pid === 'number' ? item.pid : undefined,
      scheme: typeof item.scheme === 'string' ? item.scheme : undefined,
    });
  }
  return out;
}

function parseForwards(raw: unknown): readonly ForwardedPort[] | null {
  if (!Array.isArray(raw)) {
    return null;
  }
  const out: ForwardedPort[] = [];
  for (const item of raw) {
    if (
      !isRecord(item) ||
      typeof item.env_id !== 'string' ||
      typeof item.remote_port !== 'number' ||
      typeof item.local_port !== 'number'
    ) {
      continue;
    }
    out.push({
      env_id: item.env_id,
      remote_port: item.remote_port,
      remote_host: typeof item.remote_host === 'string' ? item.remote_host : '127.0.0.1',
      local_port: item.local_port,
      local_url: typeof item.local_url === 'string' ? item.local_url : '',
      label: typeof item.label === 'string' ? item.label : undefined,
      auto: typeof item.auto === 'boolean' ? item.auto : undefined,
      active_conns: typeof item.active_conns === 'number' ? item.active_conns : 0,
      last_error: typeof item.last_error === 'string' ? item.last_error : undefined,
      created_at: typeof item.created_at === 'string' ? item.created_at : '',
    });
  }
  return out;
}

function upsertForward(next: ForwardedPort): void {
  setForwards((prev) => {
    const rest = prev.filter((item) => item.remote_port !== next.remote_port);
    return sortForwards([...rest, next]);
  });
}

function removeForward(remotePort: number): void {
  setForwards((prev) => prev.filter((item) => item.remote_port !== remotePort));
}

async function autoForwardPort(envId: string, port: RemoteListeningPort): Promise<void> {
  autoForwardInFlight.add(port.port);
  try {
    // A zero local port asks the backend to reuse the remote port number, then fall back.
    const result = await PortForwardService.Forward(envId, port.port, 0, port.process);
    if (getActiveEnv() === envId) {
      upsertForward(result);
    }
  } catch {
    // A failed auto-forward stays in the detected list; the user can retry it manually.
  } finally {
    autoForwardInFlight.delete(port.port);
  }
}

function maybeAutoForward(envId: string): void {
  if (!autoForward() || !active()) {
    return;
  }
  const forwarded = new Set(forwards().map((item) => item.remote_port));
  const stopped = stoppedByEnv.get(envId) ?? new Set<number>();
  for (const port of remotePorts()) {
    if (port.port <= 0 || forwarded.has(port.port) || stopped.has(port.port)) {
      continue;
    }
    if (autoForwardInFlight.has(port.port)) {
      continue;
    }
    void autoForwardPort(envId, port);
  }
}

async function refresh(): Promise<void> {
  if (!active()) {
    setRemotePorts([]);
    setForwards([]);
    return;
  }
  const envId = getActiveEnv();
  loadAutoForward(envId);
  setLoading(true);
  setError(null);
  try {
    const [remote, current] = await Promise.all([
      PortForwardService.ListRemote(envId),
      PortForwardService.List(envId),
    ]);
    if (getActiveEnv() !== envId) {
      return;
    }
    setRemotePorts(remote ?? []);
    setForwards(sortForwards(current ?? []));
    maybeAutoForward(envId);
  } catch (failure) {
    if (getActiveEnv() === envId) {
      setError(messageOf(failure));
    }
  } finally {
    setLoading(false);
  }
}

async function forward(remotePort: number, localPort = 0, label = ''): Promise<void> {
  const envId = getActiveEnv();
  try {
    const result = await PortForwardService.Forward(envId, remotePort, localPort, label);
    if (getActiveEnv() === envId) {
      upsertForward(result);
    }
  } catch (failure) {
    toast.error(`Could not forward port ${remotePort}: ${messageOf(failure)}`);
  }
}

async function stop(remotePort: number): Promise<void> {
  const envId = getActiveEnv();
  const stopped = stoppedByEnv.get(envId) ?? new Set<number>();
  stopped.add(remotePort);
  stoppedByEnv.set(envId, stopped);
  try {
    await PortForwardService.Stop(envId, remotePort);
    if (getActiveEnv() === envId) {
      removeForward(remotePort);
    }
  } catch (failure) {
    toast.error(`Could not stop port ${remotePort}: ${messageOf(failure)}`);
  }
}

async function openInBrowser(remotePort: number): Promise<void> {
  try {
    await PortForwardService.OpenInBrowser(getActiveEnv(), remotePort);
  } catch (failure) {
    toast.error(`Could not open port ${remotePort}: ${messageOf(failure)}`);
  }
}

async function copyUrl(remotePort: number): Promise<void> {
  const item = forwards().find((entry) => entry.remote_port === remotePort);
  const localPort = item?.local_port ?? remotePort;
  const url = `http://127.0.0.1:${localPort}`;
  try {
    await navigator.clipboard.writeText(url);
    toast.success('URL copied');
  } catch {
    toast.error('Copy failed');
  }
}

function setAutoForward(enabled: boolean): void {
  const envId = getActiveEnv();
  setAutoForwardSignal(enabled);
  writeAutoForward(envId, enabled);
  if (enabled) {
    maybeAutoForward(envId);
  }
}

function onRemotePorts(raw: unknown): void {
  if (!active()) {
    return;
  }
  const ports = parseListeningPorts(raw);
  if (ports === null) {
    return;
  }
  setRemotePorts(ports);
  maybeAutoForward(getActiveEnv());
}

function onForwards(raw: unknown): void {
  if (!active() || !isRecord(raw)) {
    return;
  }
  const envId = typeof raw.env_id === 'string' ? raw.env_id : '';
  if (envId !== '' && envId !== getActiveEnv()) {
    return;
  }
  const list = parseForwards(raw.forwards);
  if (list === null) {
    return;
  }
  setForwards(sortForwards(list));
  maybeAutoForward(getActiveEnv());
}

function onEnvStatus(raw: unknown): void {
  if (!active() || !isRecord(raw)) {
    return;
  }
  if (raw.id !== getActiveEnv() || raw.status !== 'connected') {
    return;
  }
  void refresh();
}

function subscribe(
  eventName: string,
  handler: (payload: { readonly data?: unknown }) => void,
): () => void {
  try {
    return Events.On(eventName, handler);
  } catch {
    return () => undefined;
  }
}

function ensureStarted(): void {
  if (started) {
    return;
  }
  started = true;
  cancelers = [
    // oxlint-disable-next-line solid/reactivity -- event callbacks run outside a tracking scope
    subscribe(REMOTE_PORTS_EVENT, (event) => onRemotePorts(event.data)),
    // oxlint-disable-next-line solid/reactivity -- event callbacks run outside a tracking scope
    subscribe(FORWARDS_EVENT, (event) => onForwards(event.data)),
    // oxlint-disable-next-line solid/reactivity -- event callbacks run outside a tracking scope
    subscribe(ENV_RESYNC_EVENT, () => {
      if (active()) {
        void refresh();
      }
    }),
    // oxlint-disable-next-line solid/reactivity -- event callbacks run outside a tracking scope
    subscribe(ENV_STATUS_EVENT, (event) => onEnvStatus(event.data)),
  ];
}

export interface PortsStore {
  readonly remotePorts: () => readonly RemoteListeningPort[];
  readonly forwards: () => readonly ForwardedPort[];
  readonly autoForward: () => boolean;
  readonly loading: () => boolean;
  readonly error: () => string | null;
  readonly refresh: () => Promise<void>;
  readonly forward: (remotePort: number, localPort?: number, label?: string) => Promise<void>;
  readonly stop: (remotePort: number) => Promise<void>;
  readonly openInBrowser: (remotePort: number) => Promise<void>;
  readonly copyUrl: (remotePort: number) => Promise<void>;
  readonly setAutoForward: (enabled: boolean) => void;
}

/**
 * Ports state for the active remote. The store is inert on This machine and without
 * CapPortForward; it reloads when the environment becomes connected and follows the
 * live `remote-ports-changed` / `ports:forwards-changed` events.
 */
export function usePortsStore(): PortsStore {
  const perms = useRemotePermissions();
  gate = () => perms.can(Capability.CapPortForward);
  ensureStarted();
  return {
    remotePorts,
    forwards,
    autoForward,
    loading,
    error,
    refresh,
    forward,
    stop,
    openInBrowser,
    copyUrl,
    setAutoForward,
  };
}

/** Test seam: seeds the store without a backend. */
export function setPortsForTest(state: {
  readonly remotePorts?: readonly RemoteListeningPort[];
  readonly forwards?: readonly ForwardedPort[];
  readonly autoForward?: boolean;
}): void {
  if (state.remotePorts !== undefined) {
    setRemotePorts(state.remotePorts);
  }
  if (state.forwards !== undefined) {
    setForwards(sortForwards(state.forwards));
  }
  if (state.autoForward !== undefined) {
    setAutoForwardSignal(state.autoForward);
  }
}

/** Test seam: unsubscribes and clears every signal. */
export function resetPortsStoreForTest(): void {
  for (const cancel of cancelers) {
    cancel();
  }
  cancelers = [];
  started = false;
  gate = () => false;
  stoppedByEnv.clear();
  autoForwardInFlight.clear();
  setRemotePorts([]);
  setForwards([]);
  setAutoForwardSignal(false);
  setLoading(false);
  setError(null);
}
