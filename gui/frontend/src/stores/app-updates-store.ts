import { createRoot, createSignal } from 'solid-js';
import { providerConfigOf } from '../features/settings/provider-config-helpers';
import { useProviderVersionsStore } from '../features/settings/provider-versions-store';
import { PROVIDERS, useSettingsConfigStore } from '../features/settings/settings-config-store';
import { api } from '../lib/api';
import { createAsyncDecisionPreset } from '../lib/decision-machine';
import type { CanvasProviderVersion } from '../types/canvas';
import { onAppUpdateProgress } from '../lib/api/app-update-api';
import type {
  AppUpdatePhase,
  AppUpdateProgress,
  AppUpdateStatus,
  CLIStatus,
} from '../types/workspace';
import { useCliStatusStore } from './cli-status-store';

export type UpdateSeverity = 'ok' | 'warning' | 'danger';

export interface AppUpdateSummary {
  readonly status: AppUpdateStatus | null;
  readonly currentVersion: string;
  readonly latestVersion: string | null;
  readonly updateAvailable: boolean;
  readonly releaseUrl: string | null;
  readonly downloadUrl: string | null;
  readonly assetName: string | null;
  readonly checkedAt: string | null;
  readonly error: string | null;
}

export interface CliUpdateSummary {
  readonly status: CLIStatus | null;
  readonly cliVersion: string | null;
  readonly guiVersion: string;
  readonly latestVersion: string | null;
  readonly needsLocalAction: boolean;
  readonly isCritical: boolean;
  readonly upstreamUpdateAvailable: boolean;
  readonly countable: boolean;
}

export interface ProviderUpdatesSummary {
  readonly outdatedEnabled: readonly CanvasProviderVersion[];
  readonly outdatedDisabled: readonly CanvasProviderVersion[];
  readonly all: readonly CanvasProviderVersion[];
  readonly installedCount: number;
}

export interface UpdatesSummary {
  readonly app: AppUpdateSummary;
  readonly cli: CliUpdateSummary;
  readonly providers: ProviderUpdatesSummary;
  readonly totalCount: number;
  readonly hasUpdates: boolean;
  readonly severity: UpdateSeverity;
}

const SEMVER_PATTERN = /^[vV]?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$/;

interface ParsedSemver {
  readonly major: number;
  readonly minor: number;
  readonly patch: number;
  readonly pre: string | null;
}

function parseSemver(value: string): ParsedSemver | null {
  const trimmed = value.trim();
  if (trimmed === '' || trimmed.toLowerCase() === 'dev') {
    return null;
  }
  const match = SEMVER_PATTERN.exec(trimmed);
  if (match === null) {
    return null;
  }
  const major = Number(match[1]);
  const minor = Number(match[2]);
  const patch = Number(match[3]);
  if (
    !Number.isSafeInteger(major) ||
    !Number.isSafeInteger(minor) ||
    !Number.isSafeInteger(patch)
  ) {
    return null;
  }
  return { major, minor, patch, pre: match[4] ?? null };
}

export function isSemverNewer(current: string, latest: string): boolean {
  const currentParsed = parseSemver(current);
  const latestParsed = parseSemver(latest);
  if (currentParsed === null || latestParsed === null) {
    return false;
  }
  if (latestParsed.major !== currentParsed.major) {
    return latestParsed.major > currentParsed.major;
  }
  if (latestParsed.minor !== currentParsed.minor) {
    return latestParsed.minor > currentParsed.minor;
  }
  if (latestParsed.patch !== currentParsed.patch) {
    return latestParsed.patch > currentParsed.patch;
  }
  if (currentParsed.pre === latestParsed.pre) {
    return false;
  }
  if (currentParsed.pre !== null && latestParsed.pre === null) {
    return true;
  }
  if (currentParsed.pre === null && latestParsed.pre !== null) {
    return false;
  }
  return (latestParsed.pre ?? '') > (currentParsed.pre ?? '');
}

function isBusyStatus(status: string): boolean {
  return status === 'loading' || status === 'revalidating';
}

export const APP_UPDATE_DISMISSED_VERSION_KEY = 'fabrik.app-update.dismissed-version.v1';
export const APP_UPDATE_AUTO_CHECK_KEY = 'fabrik.app-update.auto-check.v1';
export const APP_UPDATE_FIRST_CHECK_DELAY_MS = 10_000;
export const APP_UPDATE_CHECK_INTERVAL_MS = 6 * 60 * 60 * 1000;

const IDLE_PROGRESS: AppUpdateProgress = {
  phase: 'idle',
  percent: 0,
  bytes_done: 0,
  bytes_total: 0,
};

/** Returns the error message, or null when the restore started. */
async function restorePrevious(): Promise<string | null> {
  const res = await api.restorePreviousAppVersion();
  return res.isErr() ? res.error.message : null;
}

function readStorage(key: string): string | null {
  if (typeof localStorage === 'undefined') {
    return null;
  }
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function removeStorage(key: string): void {
  if (typeof localStorage === 'undefined') {
    return;
  }
  try {
    localStorage.removeItem(key);
  } catch {
    /* storage disabled: nothing persisted to clear */
  }
}

function writeStorage(key: string, value: string): void {
  if (typeof localStorage === 'undefined') {
    return;
  }
  try {
    localStorage.setItem(key, value);
  } catch {
    /* storage full or disabled: the choice lasts for this session only */
  }
}

/**
 * Install is offered only when the release is newer, the install can self-update, and the
 * backend has not reported the install as unsupported (dev build, .deb, no signing key).
 */
export function canInstallAppUpdate(app: AppUpdateStatus | null, phase: AppUpdatePhase): boolean {
  return app?.update_available === true && app.can_self_update === true && phase !== 'unsupported';
}

/** The banner shows for a newer release unless the user dismissed exactly that version. */
export function shouldShowAppUpdateBanner(
  app: AppUpdateStatus | null,
  dismissedVersion: string | null,
): boolean {
  if (app?.update_available !== true || app.latest_version === undefined) {
    return false;
  }
  return app.latest_version !== dismissedVersion;
}

export interface AppUpdatesStore {
  readonly appUpdate: () => AppUpdateStatus | null;
  readonly appChecking: () => boolean;
  readonly appError: () => string | null;
  readonly checking: () => boolean;
  readonly summary: () => UpdatesSummary;
  readonly totalUpdateCount: () => number;
  readonly checkAppUpdate: (force?: boolean) => Promise<AppUpdateStatus | null>;
  readonly checkAll: (force?: boolean) => Promise<UpdatesSummary>;
  /** Backend self-update state, kept current by the "app-update:progress" event. */
  readonly appUpdateProgress: () => AppUpdateProgress;
  readonly dismissedVersion: () => string | null;
  readonly dismissBanner: (version: string) => void;
  readonly autoCheckEnabled: () => boolean;
  readonly setAutoCheckEnabled: (enabled: boolean) => void;
  /** Starts the 10 s delayed check and the 6 h cycle. Returns a stop function; safe to call twice. */
  readonly startAutoCheck: () => () => void;
  readonly startDownload: () => Promise<string | null>;
  readonly install: () => Promise<string | null>;
  readonly installDialogOpen: () => boolean;
  readonly openInstallDialog: () => void;
  readonly closeInstallDialog: () => void;
  readonly canRestorePrevious: () => boolean;
  readonly refreshRestorePrevious: () => Promise<void>;
  readonly restorePrevious: () => Promise<string | null>;
}

type AppUpdatesStoreInternal = AppUpdatesStore & {
  readonly resetForTest: () => void;
  readonly setForTest: (status: AppUpdateStatus | null) => void;
};

function createAppUpdatesStore(): AppUpdatesStoreInternal {
  const [statusOverride, setStatusOverride] = createSignal<AppUpdateStatus | null>(null);

  const checkMachine = createAsyncDecisionPreset<boolean, AppUpdateStatus>({
    id: 'app-updates:check',
    run: async (force) => {
      const res = await api.checkAppUpdate(force);
      if (res.isErr()) {
        throw res.error;
      }
      return res.value;
    },
  });

  function currentStatus(): AppUpdateStatus | null {
    return statusOverride() ?? checkMachine.context().data;
  }

  function isAppChecking(): boolean {
    return isBusyStatus(checkMachine.status());
  }

  function buildSummary(): UpdatesSummary {
    const appStatus = currentStatus();
    const cliStore = useCliStatusStore();
    const providerVersionsStore = useProviderVersionsStore();
    const settingsConfigStore = useSettingsConfigStore();
    const cliStatus = cliStore.status();
    const config = settingsConfigStore.config();

    const appUpdateAvailable = appStatus?.update_available === true;
    const app: AppUpdateSummary = {
      status: appStatus,
      currentVersion: appStatus?.current_version ?? '',
      latestVersion: appStatus?.latest_version ?? null,
      updateAvailable: appUpdateAvailable,
      releaseUrl: appStatus?.release_url ?? null,
      downloadUrl: appStatus?.download_url ?? null,
      assetName: appStatus?.asset_name ?? null,
      checkedAt: appStatus?.checked_at ?? null,
      error: appStatus?.error ?? checkMachine.context().error ?? null,
    };

    const rawCliVersion = cliStatus?.cli_version ?? '';
    const cliVersion = rawCliVersion !== '' ? rawCliVersion : null;
    const latestVersion = appStatus?.latest_version ?? null;
    const needsLocalAction = cliStatus !== null && cliStatus.status !== 'ok';
    const upstreamUpdateAvailable =
      cliVersion !== null && latestVersion !== null && isSemverNewer(cliVersion, latestVersion);
    const countable = needsLocalAction || (upstreamUpdateAvailable && !appUpdateAvailable);
    const isCritical = cliStatus?.status === 'missing' || cliStatus?.status === 'broken';
    const cli: CliUpdateSummary = {
      status: cliStatus,
      cliVersion,
      guiVersion: cliStore.appVersion(),
      latestVersion,
      needsLocalAction,
      isCritical,
      upstreamUpdateAvailable,
      countable,
    };

    const outdatedEnabled: CanvasProviderVersion[] = [];
    const outdatedDisabled: CanvasProviderVersion[] = [];
    let installedCount = 0;
    for (const entry of PROVIDERS) {
      const version = providerVersionsStore.versionFor(entry.id);
      if (version?.installed === true) {
        installedCount += 1;
      }
      if (version === null || !version.installed || !version.update_available) {
        continue;
      }
      // Enabled defaults to true before config finishes loading.
      const storedEnabled = config.acp?.providers?.[entry.id]?.enabled ?? true;
      const enabled = storedEnabled && providerConfigOf(config, entry.id).enabled;
      if (enabled) {
        outdatedEnabled.push(version);
      } else {
        outdatedDisabled.push(version);
      }
    }
    const providers: ProviderUpdatesSummary = {
      outdatedEnabled,
      outdatedDisabled,
      all: [...outdatedEnabled, ...outdatedDisabled],
      installedCount,
    };

    const totalCount = (appUpdateAvailable ? 1 : 0) + (countable ? 1 : 0) + outdatedEnabled.length;
    let severity: UpdateSeverity = 'ok';
    if (isCritical) {
      severity = 'danger';
    } else if (totalCount > 0) {
      severity = 'warning';
    }
    return {
      app,
      cli,
      providers,
      totalCount,
      hasUpdates: totalCount > 0,
      severity,
    };
  }

  const checkAppUpdate = async (force = false): Promise<AppUpdateStatus | null> => {
    setStatusOverride(null);
    checkMachine.send({ type: 'LOAD', input: force });
    await checkMachine.tryWaitFor((snap) => !isBusyStatus(snap.status));
    return checkMachine.context().data;
  };

  const [progress, setProgress] = createSignal<AppUpdateProgress>(IDLE_PROGRESS);
  const [dismissedVersion, setDismissedVersionSignal] = createSignal<string | null>(
    readStorage(APP_UPDATE_DISMISSED_VERSION_KEY),
  );
  const [autoCheckEnabled, setAutoCheckSignal] = createSignal<boolean>(
    readStorage(APP_UPDATE_AUTO_CHECK_KEY) !== '0',
  );
  const [installDialogOpen, setInstallDialogOpen] = createSignal(false);
  const [canRestorePrevious, setCanRestorePrevious] = createSignal(false);
  // Subscribed once for the lifetime of the singleton store.
  onAppUpdateProgress((next) => {
    setProgress(next);
  });

  const refreshAppUpdateState = async (): Promise<void> => {
    const res = await api.getAppUpdateState();
    if (res.isOk()) {
      setProgress(res.value);
    }
  };

  const startDownload = async (): Promise<string | null> => {
    const res = await api.downloadAppUpdate();
    if (res.isErr()) {
      setProgress((prev) => ({ ...prev, phase: 'error', error: res.error.message }));
      return res.error.message;
    }
    return null;
  };

  const install = async (): Promise<string | null> => {
    const res = await api.installAppUpdate();
    if (res.isErr()) {
      setProgress((prev) => ({ ...prev, phase: 'error', error: res.error.message }));
      return res.error.message;
    }
    return null;
  };

  const openInstallDialog = (): void => {
    setInstallDialogOpen(true);
    void refreshAppUpdateState().then(() => {
      const phase = progress().phase;
      if (phase === 'idle' || phase === 'available') {
        void startDownload();
      }
    });
  };

  const refreshRestorePrevious = async (): Promise<void> => {
    const res = await api.canRestorePreviousAppVersion();
    setCanRestorePrevious(res.isOk() && res.value);
  };

  const dismissBanner = (version: string): void => {
    setDismissedVersionSignal(version);
    writeStorage(APP_UPDATE_DISMISSED_VERSION_KEY, version);
  };

  const setAutoCheckEnabled = (enabled: boolean): void => {
    setAutoCheckSignal(enabled);
    writeStorage(APP_UPDATE_AUTO_CHECK_KEY, enabled ? '1' : '0');
  };

  let autoCheckTimeout: ReturnType<typeof setTimeout> | undefined;
  let autoCheckInterval: ReturnType<typeof setInterval> | undefined;
  let autoCheckRunning = false;

  const stopAutoCheck = (): void => {
    clearTimeout(autoCheckTimeout);
    clearInterval(autoCheckInterval);
    autoCheckTimeout = undefined;
    autoCheckInterval = undefined;
    autoCheckRunning = false;
  };

  const runAutoCheck = (): void => {
    // One coordinated pass: app check respects autoCheckEnabled(), while CLI and
    // provider versions always refresh on the schedule.
    void checkAll(false);
  };

  const checkAll = async (force = false): Promise<UpdatesSummary> => {
    const cliStore = useCliStatusStore();
    const providerVersionsStore = useProviderVersionsStore();
    const settingsConfigStore = useSettingsConfigStore();
    settingsConfigStore.ensureLoaded();
    const checks: Promise<unknown>[] = [
      cliStore.check(),
      providerVersionsStore.checkVersions(force),
    ];
    if (force || autoCheckEnabled()) {
      checks.unshift(checkAppUpdate(force));
    }
    await Promise.allSettled(checks);
    return buildSummary();
  };

  const startAutoCheck = (): (() => void) => {
    if (!autoCheckRunning) {
      autoCheckRunning = true;
      void refreshAppUpdateState();
      autoCheckTimeout = setTimeout(() => {
        autoCheckTimeout = undefined;
        if (!autoCheckRunning) {
          return;
        }
        runAutoCheck();
        autoCheckInterval = setInterval(runAutoCheck, APP_UPDATE_CHECK_INTERVAL_MS);
      }, APP_UPDATE_FIRST_CHECK_DELAY_MS);
    }
    return stopAutoCheck;
  };

  return {
    appUpdate: currentStatus,
    appChecking: isAppChecking,
    appError: () => checkMachine.context().error,
    checking: () =>
      isAppChecking() || useCliStatusStore().checking() || useProviderVersionsStore().checking(),
    summary: buildSummary,
    totalUpdateCount: () => buildSummary().totalCount,
    checkAppUpdate,
    checkAll,
    appUpdateProgress: progress,
    dismissedVersion,
    dismissBanner,
    autoCheckEnabled,
    setAutoCheckEnabled,
    startAutoCheck,
    startDownload,
    install,
    installDialogOpen,
    openInstallDialog,
    closeInstallDialog: () => {
      setInstallDialogOpen(false);
    },
    canRestorePrevious,
    refreshRestorePrevious,
    restorePrevious,
    resetForTest: () => {
      stopAutoCheck();
      checkMachine.send({ type: 'RESET' });
      setStatusOverride(null);
      setProgress(IDLE_PROGRESS);
      setDismissedVersionSignal(null);
      removeStorage(APP_UPDATE_DISMISSED_VERSION_KEY);
      setAutoCheckSignal(true);
      removeStorage(APP_UPDATE_AUTO_CHECK_KEY);
      setInstallDialogOpen(false);
      setCanRestorePrevious(false);
    },
    setForTest: (status) => {
      setStatusOverride(status);
    },
  };
}

let singleton: AppUpdatesStoreInternal | null = null;

function ensureStore(): AppUpdatesStoreInternal {
  if (singleton === null) {
    singleton = createRoot(() => createAppUpdatesStore());
  }
  return singleton;
}

export function useAppUpdatesStore(): AppUpdatesStore {
  return ensureStore();
}

export function resetAppUpdatesStoreForTest(): void {
  if (singleton !== null) {
    singleton.resetForTest();
  }
}

export function setAppUpdateStatusForTest(status: AppUpdateStatus | null): void {
  ensureStore().setForTest(status);
}
