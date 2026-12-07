import type { AppUpdateProgress } from '../../../types/workspace';

/** Simulated network download length; progress ticks every DOWNLOAD_TICK_MS. */
const DOWNLOAD_MS = 2000;
const DOWNLOAD_TICK_MS = 100;
const VERIFY_MS = 400;
const MOCK_BYTES_TOTAL = 48 * 1024 * 1024;

export const MOCK_APP_UPDATE_VERSION = '2.2.0';

type ProgressListener = (state: AppUpdateProgress) => void;

const listeners = new Set<ProgressListener>();
let state: AppUpdateProgress = initialState();
let timer: ReturnType<typeof setTimeout> | null = null;

function initialState(): AppUpdateProgress {
  return {
    phase: 'available',
    version: MOCK_APP_UPDATE_VERSION,
    percent: 0,
    bytes_done: 0,
    bytes_total: MOCK_BYTES_TOTAL,
  };
}

function clearTimer(): void {
  if (timer !== null) {
    clearTimeout(timer);
    timer = null;
  }
}

function emit(next: AppUpdateProgress): void {
  state = next;
  for (const listener of listeners) {
    listener(next);
  }
}

/** Subscribes to mock progress; the same channel the "app-update:progress" event uses in Wails. */
export function subscribeMockAppUpdateProgress(listener: ProgressListener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** Pushes a progress payload to subscribers, for tests and manual mock scenarios. */
export function emitMockAppUpdateProgress(next: AppUpdateProgress): void {
  emit(next);
}

export function mockGetAppUpdateState(): AppUpdateProgress {
  return state;
}

function runMockDownload(step = 1): void {
  const steps = DOWNLOAD_MS / DOWNLOAD_TICK_MS;
  if (step < steps) {
    emit({
      ...state,
      phase: 'downloading',
      percent: Math.round((step / steps) * 100),
      bytes_done: Math.round((MOCK_BYTES_TOTAL * step) / steps),
    });
    timer = setTimeout(() => {
      runMockDownload(step + 1);
    }, DOWNLOAD_TICK_MS);
    return;
  }
  emit({ ...state, phase: 'verifying', percent: 100, bytes_done: MOCK_BYTES_TOTAL });
  timer = setTimeout(() => {
    timer = null;
    emit({ ...state, phase: 'ready', percent: 100, bytes_done: MOCK_BYTES_TOTAL });
  }, VERIFY_MS);
}

/** Mirrors DesktopService.DownloadAppUpdate: throws when the state does not allow a download. */
export function mockDownloadAppUpdate(): void {
  if (state.phase !== 'available' && state.phase !== 'idle' && state.phase !== 'error') {
    throw new Error(`Cannot download an update while ${state.phase}`);
  }
  clearTimer();
  emit({
    ...state,
    phase: 'downloading',
    percent: 0,
    bytes_done: 0,
    bytes_total: MOCK_BYTES_TOTAL,
    error: undefined,
  });
  runMockDownload();
}

/** Mirrors DesktopService.InstallAppUpdate. The mock cannot quit or relaunch, so it stops at "applying". */
export function mockInstallAppUpdate(): void {
  if (state.phase !== 'ready') {
    throw new Error(`Cannot install an update while ${state.phase}`);
  }
  emit({ ...state, phase: 'applying' });
}

export function resetMockAppUpdateForTest(): void {
  clearTimer();
  state = initialState();
}

export const APP_UPDATE_MOCK_HANDLERS = {
  DownloadAppUpdate: mockDownloadAppUpdate,
  GetAppUpdateState: mockGetAppUpdateState,
  InstallAppUpdate: mockInstallAppUpdate,
  CanRestorePreviousAppVersion: (): boolean => true,
  RestorePreviousAppVersion: (): void => undefined,
};
