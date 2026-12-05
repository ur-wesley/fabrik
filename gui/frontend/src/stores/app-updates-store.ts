import { createRoot, createSignal } from 'solid-js';
import { providerConfigOf } from '../features/settings/provider-config-helpers';
import { useProviderVersionsStore } from '../features/settings/provider-versions-store';
import { PROVIDERS, useSettingsConfigStore } from '../features/settings/settings-config-store';
import { api } from '../lib/api';
import { createAsyncDecisionPreset } from '../lib/decision-machine';
import type { CanvasProviderVersion } from '../types/canvas';
import type { AppUpdateStatus, CLIStatus } from '../types/workspace';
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

export interface AppUpdatesStore {
  readonly appUpdate: () => AppUpdateStatus | null;
  readonly appChecking: () => boolean;
  readonly appError: () => string | null;
  readonly checking: () => boolean;
  readonly summary: () => UpdatesSummary;
  readonly totalUpdateCount: () => number;
  readonly checkAppUpdate: (force?: boolean) => Promise<AppUpdateStatus | null>;
  readonly checkAll: (force?: boolean) => Promise<UpdatesSummary>;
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

  const checkAll = async (force = false): Promise<UpdatesSummary> => {
    const cliStore = useCliStatusStore();
    const providerVersionsStore = useProviderVersionsStore();
    const settingsConfigStore = useSettingsConfigStore();
    settingsConfigStore.ensureLoaded();
    await Promise.allSettled([
      checkAppUpdate(force),
      cliStore.check(),
      providerVersionsStore.checkVersions(force),
    ]);
    return buildSummary();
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
    resetForTest: () => {
      checkMachine.send({ type: 'RESET' });
      setStatusOverride(null);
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
