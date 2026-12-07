import { Events } from '@wailsio/runtime';
import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type { AppUpdatePhase, AppUpdateProgress } from '../../types/workspace';
import { APP_UPDATE_MOCK_HANDLERS, subscribeMockAppUpdateProgress } from './mock/mock-app-update';
import { callResult } from './runtime';
import { DesktopService } from './services.gen';

export const APP_UPDATE_PROGRESS_EVENT = 'app-update:progress';

const NOOP_UNSUBSCRIBE = (): void => {};

const APP_UPDATE_PHASES: readonly AppUpdatePhase[] = [
  'idle',
  'checking',
  'available',
  'downloading',
  'verifying',
  'ready',
  'applying',
  'error',
  'unsupported',
];

function readString(rec: object, key: string): string | undefined {
  const value: unknown = Reflect.get(rec, key);
  return typeof value === 'string' ? value : undefined;
}

function readNumber(rec: object, key: string): number {
  const value: unknown = Reflect.get(rec, key);
  return typeof value === 'number' && Number.isFinite(value) ? value : 0;
}

/** Normalizes a raw binding or event payload; unknown phases fall back to "idle". */
function toAppUpdateProgress(raw: unknown): AppUpdateProgress {
  const rec: object = typeof raw === 'object' && raw !== null ? raw : {};
  const phase = readString(rec, 'phase');
  return {
    phase: APP_UPDATE_PHASES.find((candidate) => candidate === phase) ?? 'idle',
    version: readString(rec, 'version'),
    percent: readNumber(rec, 'percent'),
    bytes_done: readNumber(rec, 'bytes_done'),
    bytes_total: readNumber(rec, 'bytes_total'),
    error: readString(rec, 'error'),
    unsupported_reason: readString(rec, 'unsupported_reason'),
    cli_notice: readString(rec, 'cli_notice'),
  };
}

/**
 * Subscribes to "app-update:progress". Wails events come from the backend; the mock channel
 * carries the simulated download when the app runs with mock data. Returns an unsubscribe.
 */
export function onAppUpdateProgress(listener: (state: AppUpdateProgress) => void): () => void {
  const offMock = subscribeMockAppUpdateProgress(listener);
  let offWails = NOOP_UNSUBSCRIBE;
  try {
    offWails = Events.On(APP_UPDATE_PROGRESS_EVENT, (ev: { data?: unknown }) => {
      listener(toAppUpdateProgress(ev?.data));
    });
  } catch {
    /* browser / unit test runtime: no Wails event bus */
  }
  return () => {
    offMock();
    offWails();
  };
}

/** Normalized wrappers over the DesktopService app-update RPCs. */
export const appUpdateApi = {
  downloadAppUpdate(): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.DownloadAppUpdate(),
      'DownloadAppUpdate',
      APP_UPDATE_MOCK_HANDLERS.DownloadAppUpdate,
    );
  },

  getAppUpdateState(): ResultAsync<AppUpdateProgress, Error> {
    return callResult<AppUpdateProgress>(
      async () => toAppUpdateProgress(await DesktopService.GetAppUpdateState()),
      'GetAppUpdateState',
      APP_UPDATE_MOCK_HANDLERS.GetAppUpdateState,
    );
  },

  installAppUpdate(): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.InstallAppUpdate(),
      'InstallAppUpdate',
      APP_UPDATE_MOCK_HANDLERS.InstallAppUpdate,
    );
  },

  canRestorePreviousAppVersion(): ResultAsync<boolean, Error> {
    return callResult<boolean>(
      async () => await DesktopService.CanRestorePreviousAppVersion(),
      'CanRestorePreviousAppVersion',
      APP_UPDATE_MOCK_HANDLERS.CanRestorePreviousAppVersion,
    );
  },

  restorePreviousAppVersion(): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.RestorePreviousAppVersion(),
      'RestorePreviousAppVersion',
      APP_UPDATE_MOCK_HANDLERS.RestorePreviousAppVersion,
    );
  },
};
