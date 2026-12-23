import { Events } from '@wailsio/runtime';
import { createEffect, createSignal, onCleanup } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { invalidateCanvasACPQueries } from '../../lib/queries';
import type { CanvasT3InstallResult, CanvasT3MCPWiringStatus } from '../../types/canvas';
import { useSettingsConfigStore } from './settings-config-store';
import type {
  T3EngineBusyAction,
  T3EngineRuntimeState,
  T3EngineStatusView,
} from './t3-engine-card';

export const T3_ENGINE_STATUS_EVENT = 't3-engine-status';

export interface T3EngineStatusController {
  readonly status: () => T3EngineStatusView | null;
  readonly loading: () => boolean;
  readonly busyAction: () => T3EngineBusyAction | null;
  readonly refresh: () => Promise<void>;
  readonly restart: () => Promise<void>;
  readonly installOrUpdate: () => Promise<void>;
  readonly updateConfig: (baseDir: string, binaryPath: string) => Promise<void>;
  readonly wireMCP: () => Promise<void>;
}

type T3EngineAction =
  | { readonly kind: 'restart' }
  | { readonly kind: 'install' }
  | { readonly kind: 'config'; readonly baseDir: string; readonly binaryPath: string }
  | { readonly kind: 'mcp'; readonly repoPath: string };

type T3EngineActionOutcome =
  | { readonly kind: 'restart'; readonly status: T3EngineStatusView }
  | { readonly kind: 'install'; readonly result: CanvasT3InstallResult }
  | { readonly kind: 'config'; readonly status: T3EngineStatusView }
  | { readonly kind: 'mcp'; readonly wiring: CanvasT3MCPWiringStatus };

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function stringField(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function numberField(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : 0;
}

function boolField(value: unknown, fallback: boolean): boolean {
  return typeof value === 'boolean' ? value : fallback;
}

function runtimeState(value: string): T3EngineRuntimeState {
  switch (value) {
    case 'running':
    case 'starting':
    case 'stopped':
    case 'not_installed':
    case 'error':
      return value;
    default:
      return 'stopped';
  }
}

function decodeEventData(value: unknown): unknown {
  if (typeof value !== 'string') {
    return value;
  }
  try {
    const parsed: unknown = JSON.parse(value);
    return parsed;
  } catch {
    return null;
  }
}

/**
 * Maps a Wails `T3EngineStatusInfo` snapshot (or an event payload shaped like
 * one) into the props-driven `T3EngineStatusView` the settings card renders.
 */
export function mapT3EngineStatus(
  raw: unknown,
  fallback?: T3EngineStatusView | null,
): T3EngineStatusView | null {
  if (!isRecord(raw)) {
    return null;
  }
  const state = stringField(raw['state']);
  if (state === '') {
    return null;
  }
  const protocol = numberField(raw['protocol_version'] ?? raw['protocolVersion']);
  const port = numberField(raw['port']);
  const mcpRaw = raw['mcp_wired'] ?? raw['mcpWired'];
  const configBaseDirRaw = raw['config_base_dir'] ?? raw['configBaseDir'];
  const configBinaryPathRaw = raw['config_binary_path'] ?? raw['configBinaryPath'];
  return {
    state: runtimeState(state),
    binaryPath: stringField(raw['binary_path'] ?? raw['binaryPath']),
    version: stringField(raw['version']),
    pinnedVersion: stringField(raw['pinned_version'] ?? raw['pinnedVersion']),
    protocolVersion: protocol > 0 ? String(Math.trunc(protocol)) : '',
    baseDir: stringField(raw['base_dir'] ?? raw['baseDir']),
    port: port > 0 ? Math.trunc(port) : 0,
    attached: boolField(raw['attached'], fallback?.attached ?? false),
    configBaseDir:
      typeof configBaseDirRaw === 'string' ? configBaseDirRaw : (fallback?.configBaseDir ?? ''),
    configBinaryPath:
      typeof configBinaryPathRaw === 'string'
        ? configBinaryPathRaw
        : (fallback?.configBinaryPath ?? ''),
    lastError: stringField(raw['last_error'] ?? raw['lastError']),
    mcpWired: boolField(mcpRaw, fallback?.mcpWired ?? false),
  };
}

/** Parses a `t3-engine-status` Wails event payload into the card's view model. */
export function parseT3EngineStatusEvent(
  payload: unknown,
  fallback?: T3EngineStatusView | null,
): T3EngineStatusView | null {
  if (!isRecord(payload)) {
    return null;
  }
  const raw = 'data' in payload ? decodeEventData(payload['data']) : payload;
  return mapT3EngineStatus(raw, fallback);
}

function isLoadingStatus(status: string): boolean {
  return status === 'loading' || status === 'revalidating';
}

function actionBusy(action: T3EngineAction): T3EngineBusyAction {
  return action.kind;
}

function actionLabel(action: T3EngineAction): string {
  switch (action.kind) {
    case 'restart':
      return 'restart';
    case 'install':
      return 'install/update';
    case 'config':
      return 'configuration update';
    case 'mcp':
      return 'MCP wiring';
    default:
      return 'action';
  }
}

function installMessage(result: CanvasT3InstallResult): string {
  const clean = (result.version ?? '').trim().replace(/^v/iu, '');
  const suffix = clean === '' ? '' : ` (v${clean})`;
  if (result.updated) {
    return `T3 engine updated${suffix}`;
  }
  if (result.installed) {
    return `T3 engine installed${suffix}`;
  }
  return `T3 engine is up to date${suffix}`;
}

/**
 * Settings T3 engine controller: loads the local engine status for the active
 * repo, follows `t3-engine-status` events, and runs restart/install/config/MCP
 * wiring actions while refreshing ACP discovery so the chat composer stays fresh.
 */
export function useT3EngineStatus(
  repoPath: string | (() => string) = '',
): T3EngineStatusController {
  const configStore = useSettingsConfigStore();
  const [status, setStatus] = createSignal<T3EngineStatusView | null>(null);
  const [busyAction, setBusyAction] = createSignal<T3EngineBusyAction | null>(null);
  let disposed = false;

  const resolveRepoPath = (): string => (typeof repoPath === 'function' ? repoPath() : repoPath);

  const statusMachine = createAsyncDecisionPreset<string, T3EngineStatusView>({
    id: 'settings-t3-engine:status',
    run: async (path) => {
      const res = await api.canvasT3EngineStatus(path);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      const view = mapT3EngineStatus(res.value);
      if (view === null) {
        throw new Error('T3 engine status returned no data');
      }
      return view;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setStatus(snap.context.data);
      }
    },
  });

  const actionMachine = createAsyncDecisionPreset<T3EngineAction, T3EngineActionOutcome>({
    id: 'settings-t3-engine:action',
    run: async (action) => {
      if (action.kind === 'config') {
        const res = await api.canvasUpdateT3EngineConfig(action.baseDir, action.binaryPath);
        if (res.isErr()) {
          throw new Error(res.error.message);
        }
        const view = mapT3EngineStatus(res.value);
        if (view === null) {
          throw new Error('T3 engine returned no status');
        }
        return { kind: 'config', status: view };
      }
      if (action.kind === 'mcp') {
        const res = await api.canvasEnsureT3MCPWiring(action.repoPath);
        if (res.isErr()) {
          throw new Error(res.error.message);
        }
        return { kind: 'mcp', wiring: res.value };
      }
      if (action.kind === 'restart') {
        const res = await api.canvasRestartT3Engine();
        if (res.isErr()) {
          throw new Error(res.error.message);
        }
        const view = mapT3EngineStatus(res.value);
        if (view === null) {
          throw new Error('T3 engine returned no status');
        }
        return { kind: 'restart', status: view };
      }
      const res = await api.canvasInstallOrUpdateT3Engine();
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return { kind: 'install', result: res.value };
    },
  });

  const refreshWithRepo = async (path: string): Promise<void> => {
    statusMachine.send({ type: 'LOAD', input: path });
    await statusMachine.tryWaitFor((snap) => !isLoadingStatus(snap.status));
  };

  const refresh = async (): Promise<void> => {
    await refreshWithRepo(resolveRepoPath());
  };

  const refreshProviders = async (): Promise<void> => {
    await configStore.refreshDiscovery();
    invalidateCanvasACPQueries();
  };

  const runAction = async (action: T3EngineAction): Promise<void> => {
    if (busyAction() !== null) {
      return;
    }
    setBusyAction(actionBusy(action));
    try {
      actionMachine.send({ type: 'LOAD', input: action });
      await actionMachine.tryWaitFor((snap) => !isLoadingStatus(snap.status));
      if (disposed) {
        return;
      }
      const snap = actionMachine.snapshot();
      if (snap.context.error !== null) {
        toast.error(`T3 engine ${actionLabel(action)} failed: ${snap.context.error}`);
        return;
      }
      const outcome = snap.context.data;
      if (outcome === null) {
        return;
      }
      if (outcome.kind === 'install') {
        toast.success(installMessage(outcome.result));
        await refresh();
      } else if (outcome.kind === 'mcp') {
        setStatus((prev) => (prev === null ? prev : { ...prev, mcpWired: outcome.wiring.wired }));
        if (outcome.wiring.wired) {
          toast.success('Fabrik MCP wired for T3 Code');
        } else {
          toast.warning('Fabrik MCP wiring did not complete; check CLI & MCP settings');
        }
        await refresh();
        return;
      } else if (outcome.kind === 'config') {
        setStatus(outcome.status);
        toast.success('T3 engine configuration saved');
      } else {
        setStatus(outcome.status);
        toast.success(outcome.status.attached ? 'Reconnected to T3 engine' : 'T3 engine restarted');
      }
      if (disposed) {
        return;
      }
      await refreshProviders();
    } finally {
      setBusyAction(null);
    }
  };

  let offStatusEvent: (() => void) | undefined;
  try {
    offStatusEvent = Events.On(T3_ENGINE_STATUS_EVENT, (payload: { data?: unknown }) => {
      setStatus((prev) => parseT3EngineStatusEvent(payload, prev) ?? prev);
    });
  } catch {
    /* browser / unit test runtime */
  }

  createEffect(() => {
    const path = resolveRepoPath();
    void refreshWithRepo(path);
  });

  onCleanup(() => {
    disposed = true;
    try {
      offStatusEvent?.();
    } catch {
      /* vite dev */
    }
  });

  return {
    status,
    loading: () => isLoadingStatus(statusMachine.status()),
    busyAction,
    refresh,
    restart: () => runAction({ kind: 'restart' }),
    installOrUpdate: () => runAction({ kind: 'install' }),
    updateConfig: (baseDir, binaryPath) => runAction({ kind: 'config', baseDir, binaryPath }),
    wireMCP: () => runAction({ kind: 'mcp', repoPath: resolveRepoPath() }),
  };
}
