import { Events } from '@wailsio/runtime';
import { createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import type {
  EnvironmentView,
  ShareState,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { getActiveEnv } from '../../lib/api/env-runtime';
import { EnvironmentService, ShareService } from '../../lib/api/services.gen';
import { LOCAL_ENV_ID } from './env-status';

export interface EnvStatusPayload {
  readonly id: string;
  readonly status: string;
  readonly detail: string;
}

/** Shown when the backend has not listed any environment yet, so the switcher always has a row. */
const LOCAL_FALLBACK: EnvironmentView = {
  id: LOCAL_ENV_ID,
  name: 'This machine',
  url: '',
  fingerprint: '',
  status: 'connected',
  status_detail: '',
  server_version: '',
  active: true,
  local: true,
};

const [environments, setEnvironments] = createSignal<readonly EnvironmentView[]>([]);
const [shareState, setShareState] = createSignal<ShareState | null>(null);

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

export function parseEnvStatusPayload(raw: unknown): EnvStatusPayload | null {
  if (!isRecord(raw)) {
    return null;
  }
  const { id, status, detail } = raw;
  if (typeof id !== 'string' || typeof status !== 'string') {
    return null;
  }
  return { id, status, detail: typeof detail === 'string' ? detail : '' };
}

function isShareStatePayload(raw: unknown): raw is ShareState {
  return isRecord(raw) && typeof raw.enabled === 'boolean' && typeof raw.running === 'boolean';
}

function applyEnvStatus(payload: EnvStatusPayload): void {
  setEnvironments((prev) =>
    prev.map((env) =>
      env.id === payload.id
        ? { ...env, status: payload.status, status_detail: payload.detail }
        : env,
    ),
  );
}

function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

// A failed refresh keeps the last good data on screen and tells the user once per attempt.
async function loadEnvironments(): Promise<void> {
  try {
    const list = await EnvironmentService.List();
    setEnvironments(Array.isArray(list) ? list : []);
  } catch (error) {
    toast.error(`Could not load environments: ${errorText(error)}`);
  }
}

// Concurrent refreshes share one request, so one failure produces one toast.
let environmentsInFlight: Promise<void> | null = null;

function refreshEnvironments(): Promise<void> {
  if (environmentsInFlight === null) {
    environmentsInFlight = loadEnvironments().finally(() => {
      environmentsInFlight = null;
    });
  }
  return environmentsInFlight;
}

async function refreshShareState(): Promise<void> {
  try {
    setShareState(await ShareService.GetShareState());
  } catch (error) {
    toast.error(`Could not load sharing details: ${errorText(error)}`);
  }
}

/** Forgets a paired environment, then reloads the list. The caller handles the active-env reload. */
export async function forgetEnvironment(id: string): Promise<void> {
  await EnvironmentService.Forget(id);
  await refreshEnvironments();
}

/**
 * A resync means the event stream may have missed changes while the window stayed mounted, so the
 * environment list is re-read in place. Nothing is reloaded: every `env:resync` subscriber
 * (ports, remote permissions, chats, chat activity, wiki build, terminal) re-hydrates itself, so
 * unsent chat drafts, open dialogs and terminal sessions survive a reconnect.
 */
export function applyEnvResync(raw: unknown): void {
  const id = isRecord(raw) ? raw.id : undefined;
  if (typeof id === 'string' && id === getActiveEnv()) {
    void refreshEnvironments();
  }
}

// Live updates from the backend. Outside Wails there is no event bus, so subscribing may throw.
try {
  Events.On('env:status', (ev: { data?: unknown }) => {
    const payload = parseEnvStatusPayload(ev?.data);
    if (payload !== null) {
      applyEnvStatus(payload);
    }
  });
  Events.On('env:resync', (ev: { data?: unknown }) => {
    applyEnvResync(ev?.data);
  });
  Events.On('share:state', (ev: { data?: unknown }) => {
    if (isShareStatePayload(ev?.data)) {
      setShareState(ev.data);
    }
  });
} catch {
  /* browser / unit test runtime */
}

export interface EnvironmentsStore {
  /** Local engine first, then every stored environment with live statuses. */
  readonly environments: () => readonly EnvironmentView[];
  /** The environment this window talks to, or undefined before the list has loaded. */
  readonly activeEnvironment: () => EnvironmentView | undefined;
  readonly shareState: () => ShareState | null;
  readonly refresh: () => Promise<void>;
  readonly refreshShare: () => Promise<void>;
  readonly setShareState: (next: ShareState) => void;
}

export function useEnvironmentsStore(): EnvironmentsStore {
  return {
    environments: () => {
      const list = environments();
      return list.length > 0 ? list : [LOCAL_FALLBACK];
    },
    activeEnvironment: () => {
      const activeId = getActiveEnv();
      return environments().find((env) => env.id === activeId);
    },
    shareState,
    refresh: refreshEnvironments,
    refreshShare: refreshShareState,
    setShareState,
  };
}

export function resetEnvironmentsStoreForTest(): void {
  environmentsInFlight = null;
  setEnvironments([]);
  setShareState(null);
}
