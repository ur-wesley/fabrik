import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import {
  resetProviderVersionsStoreForTest,
  useProviderVersionsStore,
} from '../features/settings/provider-versions-store';
import {
  createDefaultCanvasConfig,
  resetSettingsConfigStoreForTest,
  useSettingsConfigStore,
} from '../features/settings/settings-config-store';
import { api } from '../lib/api';
import type { CanvasConfigPublic, CanvasProviderVersion } from '../types/canvas';
import type { AppUpdateStatus, CLIStatus } from '../types/workspace';
import {
  isSemverNewer,
  resetAppUpdatesStoreForTest,
  setAppUpdateStatusForTest,
  useAppUpdatesStore,
} from './app-updates-store';
import { resetCliStatusStoreForTest, setCliStatusForTest } from './cli-status-store';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function makeAppStatus(overrides?: Partial<AppUpdateStatus>): AppUpdateStatus {
  return {
    status: 'up_to_date',
    current_version: '3.1.0',
    latest_version: '3.1.0',
    update_available: false,
    checked_at: '2026-12-05T00:00:00.000Z',
    ...overrides,
  };
}

function makeCliStatus(overrides?: Partial<CLIStatus>): CLIStatus {
  return {
    status: 'ok',
    gui_version: '3.1.0',
    cli_version: '3.1.0',
    resolved_path: 'mock/fabrik',
    source: 'path',
    supports_mcp: true,
    supports_snapshot: true,
    managed_install_path: '~/.fabrik/bin/fabrik',
    custom_path: '',
    attempted_paths: ['mock/fabrik'],
    ...overrides,
  };
}

function makeProviderVersion(
  provider: string,
  overrides?: Partial<CanvasProviderVersion>,
): CanvasProviderVersion {
  return {
    provider,
    binary: provider,
    resolved_path: `mock/${provider}`,
    installed: true,
    installed_version: '1.0.0',
    installed_raw: `${provider} v1.0.0`,
    latest_version: '1.1.0',
    update_available: true,
    status: 'update_available',
    install_method: `${provider} upgrade`,
    manual_command: `${provider} upgrade`,
    can_install: false,
    can_update: true,
    checked_at: '2026-12-05T00:00:00.000Z',
    ...overrides,
  };
}

async function seedProviderVersions(items: readonly CanvasProviderVersion[]): Promise<void> {
  const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult(items));
  try {
    await useProviderVersionsStore().checkVersions(true);
  } finally {
    sVer.mockRestore();
  }
}

async function seedConfig(
  mutate: (config: CanvasConfigPublic) => CanvasConfigPublic,
): Promise<void> {
  const next = mutate(createDefaultCanvasConfig());
  const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(next));
  try {
    await useSettingsConfigStore().refreshConfig();
  } finally {
    sGet.mockRestore();
  }
}

function disableProvider(config: CanvasConfigPublic, provider: 'cursor'): CanvasConfigPublic {
  const prev = config.acp.providers?.[provider];
  if (prev === undefined) {
    throw new Error('expected provider in default config');
  }
  return {
    ...config,
    acp: {
      ...config.acp,
      providers: {
        ...config.acp.providers,
        [provider]: { ...prev, enabled: false },
      },
    },
  };
}

describe('isSemverNewer', () => {
  it('detects patch, minor, and major bumps', () => {
    expect(isSemverNewer('1.2.3', '1.2.4')).toBe(true);
    expect(isSemverNewer('1.2.3', '1.3.0')).toBe(true);
    expect(isSemverNewer('1.2.3', '2.0.0')).toBe(true);
    expect(isSemverNewer('3.1.0', '3.2.0')).toBe(true);
  });

  it('handles the v prefix, equality, and older releases', () => {
    expect(isSemverNewer('v1.2.3', 'v1.2.4')).toBe(true);
    expect(isSemverNewer('1.2.3', 'v1.2.4')).toBe(true);
    expect(isSemverNewer('v3.1.0', '3.1.0')).toBe(false);
    expect(isSemverNewer('1.2.4', '1.2.4')).toBe(false);
    expect(isSemverNewer('1.2.4', '1.2.3')).toBe(false);
    expect(isSemverNewer('2.0.0', '1.9.9')).toBe(false);
  });

  it('orders prereleases below their stable release', () => {
    expect(isSemverNewer('1.0.0-alpha', '1.0.0')).toBe(true);
    expect(isSemverNewer('1.0.0', '1.0.0-beta')).toBe(false);
    expect(isSemverNewer('1.0.0-alpha', '1.0.0-alpha')).toBe(false);
    expect(isSemverNewer('1.0.0-alpha', '1.0.1-beta')).toBe(true);
  });

  it('rejects dev, empty, and non-semver input', () => {
    expect(isSemverNewer('dev', '1.0.0')).toBe(false);
    expect(isSemverNewer('1.0.0', 'dev')).toBe(false);
    expect(isSemverNewer('', '1.0.0')).toBe(false);
    expect(isSemverNewer('1.0.0', '')).toBe(false);
    expect(isSemverNewer('abc', '1.0.0')).toBe(false);
    expect(isSemverNewer('1.0.0', 'nope')).toBe(false);
    expect(isSemverNewer('1.2', '1.3.0')).toBe(false);
    expect(isSemverNewer('1.2.3', '1.2')).toBe(false);
    expect(isSemverNewer('unknown', 'unknown')).toBe(false);
  });
});

describe('app-updates-store', () => {
  beforeEach(() => {
    resetAppUpdatesStoreForTest();
    resetCliStatusStoreForTest();
    resetProviderVersionsStoreForTest();
    resetSettingsConfigStoreForTest();
  });

  afterEach(() => {
    resetAppUpdatesStoreForTest();
    resetCliStatusStoreForTest();
    resetProviderVersionsStoreForTest();
    resetSettingsConfigStoreForTest();
  });

  it('counts an app-only update once with warning severity', () => {
    setAppUpdateStatusForTest(
      makeAppStatus({
        status: 'update_available',
        latest_version: '3.2.0',
        update_available: true,
        release_url: 'https://example.com/releases/3.2.0',
      }),
    );
    setCliStatusForTest(makeCliStatus());

    const store = useAppUpdatesStore();
    const summary = store.summary();
    expect(summary.app.updateAvailable).toBe(true);
    expect(summary.app.latestVersion).toBe('3.2.0');
    expect(summary.app.releaseUrl).toBe('https://example.com/releases/3.2.0');
    expect(summary.totalCount).toBe(1);
    expect(summary.hasUpdates).toBe(true);
    expect(summary.severity).toBe('warning');
    expect(store.totalUpdateCount()).toBe(1);
  });

  it('deduplicates the shared upstream release between App and CLI rows', () => {
    setAppUpdateStatusForTest(
      makeAppStatus({
        status: 'update_available',
        latest_version: '3.2.0',
        update_available: true,
      }),
    );
    setCliStatusForTest(makeCliStatus());

    const summary = useAppUpdatesStore().summary();
    expect(summary.app.updateAvailable).toBe(true);
    expect(summary.app.latestVersion).toBe('3.2.0');
    expect(summary.cli.latestVersion).toBe('3.2.0');
    expect(summary.cli.upstreamUpdateAvailable).toBe(true);
    expect(summary.cli.needsLocalAction).toBe(false);
    expect(summary.cli.countable).toBe(false);
    expect(summary.totalCount).toBe(1);
    expect(summary.severity).toBe('warning');
  });

  it('marks missing and broken CLI binaries as critical and countable', () => {
    setAppUpdateStatusForTest(makeAppStatus());
    setCliStatusForTest(
      makeCliStatus({ status: 'missing', cli_version: '', resolved_path: '', error: 'not found' }),
    );

    const missing = useAppUpdatesStore().summary();
    expect(missing.cli.needsLocalAction).toBe(true);
    expect(missing.cli.isCritical).toBe(true);
    expect(missing.cli.countable).toBe(true);
    expect(missing.totalCount).toBe(1);
    expect(missing.severity).toBe('danger');

    setCliStatusForTest(makeCliStatus({ status: 'broken', error: 'exec failed' }));
    const broken = useAppUpdatesStore().summary();
    expect(broken.cli.isCritical).toBe(true);
    expect(broken.cli.countable).toBe(true);
    expect(broken.severity).toBe('danger');
  });

  it('counts an outdated CLI that lags behind the GUI', () => {
    setAppUpdateStatusForTest(makeAppStatus());
    setCliStatusForTest(makeCliStatus({ status: 'outdated', cli_version: '3.0.0' }));

    const summary = useAppUpdatesStore().summary();
    expect(summary.cli.needsLocalAction).toBe(true);
    expect(summary.cli.isCritical).toBe(false);
    expect(summary.cli.upstreamUpdateAvailable).toBe(true);
    expect(summary.cli.countable).toBe(true);
    expect(summary.totalCount).toBe(1);
    expect(summary.severity).toBe('warning');
  });

  it('counts only enabled outdated providers and still exposes disabled ones', async () => {
    setAppUpdateStatusForTest(makeAppStatus());
    setCliStatusForTest(makeCliStatus());
    await seedProviderVersions([
      makeProviderVersion('opencode'),
      makeProviderVersion('cursor'),
      makeProviderVersion('antigravity', { update_available: false, status: 'up_to_date' }),
      makeProviderVersion('claude', { installed: false, update_available: false }),
    ]);

    // Fresh default config enables every provider, so nothing is hidden before load.
    const beforeLoad = useAppUpdatesStore().summary();
    expect(beforeLoad.providers.outdatedEnabled.length).toBe(2);
    expect(beforeLoad.providers.outdatedDisabled.length).toBe(0);
    expect(beforeLoad.providers.installedCount).toBe(3);
    expect(beforeLoad.totalCount).toBe(2);

    await seedConfig((config) => disableProvider(config, 'cursor'));

    const summary = useAppUpdatesStore().summary();
    expect(summary.providers.outdatedEnabled.map((v) => v.provider)).toEqual(['opencode']);
    expect(summary.providers.outdatedDisabled.map((v) => v.provider)).toEqual(['cursor']);
    expect(summary.providers.all.length).toBe(2);
    expect(summary.providers.installedCount).toBe(3);
    expect(summary.totalCount).toBe(1);
    expect(summary.severity).toBe('warning');
  });

  it('combines app, cli, and multiple enabled providers into one total', async () => {
    setAppUpdateStatusForTest(
      makeAppStatus({
        status: 'update_available',
        latest_version: '3.2.0',
        update_available: true,
      }),
    );
    setCliStatusForTest(makeCliStatus({ status: 'mismatch', cli_version: '3.0.0' }));
    await seedProviderVersions([makeProviderVersion('opencode'), makeProviderVersion('cursor')]);

    const summary = useAppUpdatesStore().summary();
    expect(summary.app.updateAvailable).toBe(true);
    expect(summary.cli.countable).toBe(true);
    expect(summary.providers.outdatedEnabled.length).toBe(2);
    expect(summary.totalCount).toBe(4);
    expect(summary.hasUpdates).toBe(true);
    expect(summary.severity).toBe('warning');
  });

  it('reports no updates and ok severity when everything is current', async () => {
    setAppUpdateStatusForTest(makeAppStatus());
    setCliStatusForTest(makeCliStatus());
    await seedProviderVersions([
      makeProviderVersion('opencode', { update_available: false, status: 'up_to_date' }),
    ]);

    const summary = useAppUpdatesStore().summary();
    expect(summary.totalCount).toBe(0);
    expect(summary.hasUpdates).toBe(false);
    expect(summary.severity).toBe('ok');
  });

  it('checkAll fans out to app, cli, and provider checks in parallel', async () => {
    const sApp = spyOn(api, 'checkAppUpdate').mockImplementation(() =>
      okResult(
        makeAppStatus({
          status: 'update_available',
          latest_version: '3.2.0',
          update_available: true,
        }),
      ),
    );
    const sCli = spyOn(api, 'checkCLI').mockImplementation(() => okResult(makeCliStatus()));
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() =>
      okResult(createDefaultCanvasConfig()),
    );
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([]));
    try {
      const summary = await useAppUpdatesStore().checkAll(true);

      const appCall = sApp.mock.calls[0];
      const cliCall = sCli.mock.calls[0];
      const verCall = sVer.mock.calls[0];
      if (appCall === undefined || cliCall === undefined || verCall === undefined) {
        throw new Error('expected app, cli, and provider checks to run');
      }
      expect(appCall).toEqual([true]);
      expect(cliCall).toEqual([]);
      expect(verCall).toEqual([true]);
      expect(summary.app.updateAvailable).toBe(true);
      expect(summary.totalCount).toBe(1);
    } finally {
      sApp.mockRestore();
      sCli.mockRestore();
      sVer.mockRestore();
      sGet.mockRestore();
      sDisc.mockRestore();
    }
  });

  it('automatic checkAll skips the app check when autoCheck is disabled but still checks CLI and providers', async () => {
    const store = useAppUpdatesStore();
    store.setAutoCheckEnabled(false);
    const sApp = spyOn(api, 'checkAppUpdate').mockImplementation(() => okResult(makeAppStatus()));
    const sCli = spyOn(api, 'checkCLI').mockImplementation(() => okResult(makeCliStatus()));
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() =>
      okResult(createDefaultCanvasConfig()),
    );
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([]));
    try {
      await store.checkAll(false);

      expect(sApp).not.toHaveBeenCalled();
      expect(sCli).toHaveBeenCalledTimes(1);
      expect(sVer).toHaveBeenCalledTimes(1);

      await store.checkAll(true);
      expect(sApp).toHaveBeenCalledTimes(1);
      expect(sCli).toHaveBeenCalledTimes(2);
      expect(sVer).toHaveBeenCalledTimes(2);
    } finally {
      store.setAutoCheckEnabled(true);
      sApp.mockRestore();
      sCli.mockRestore();
      sVer.mockRestore();
      sGet.mockRestore();
      sDisc.mockRestore();
    }
  });

  it('resetForTest stops the scheduler and re-enables automatic checks', () => {
    const store = useAppUpdatesStore();
    store.setAutoCheckEnabled(false);
    expect(store.autoCheckEnabled()).toBe(false);

    resetAppUpdatesStoreForTest();
    expect(store.autoCheckEnabled()).toBe(true);
  });

  it('startAutoCheck runs one coordinated cycle and stops both timers', async () => {
    const originalSetTimeout = globalThis.setTimeout;
    const originalClearTimeout = globalThis.clearTimeout;
    const originalSetInterval = globalThis.setInterval;
    const originalClearInterval = globalThis.clearInterval;
    let timeoutFn: (() => void) | undefined;
    let intervalFn: (() => void) | undefined;
    let clearedTimeouts = 0;
    let clearedIntervals = 0;
    Reflect.set(globalThis, 'setTimeout', (fn: () => void) => {
      timeoutFn = fn;
      return 1;
    });
    Reflect.set(globalThis, 'clearTimeout', () => {
      clearedTimeouts += 1;
    });
    Reflect.set(globalThis, 'setInterval', (fn: () => void) => {
      intervalFn = fn;
      return 2;
    });
    Reflect.set(globalThis, 'clearInterval', () => {
      clearedIntervals += 1;
    });
    const sState = spyOn(api, 'getAppUpdateState').mockImplementation(() =>
      okResult({ phase: 'idle', percent: 0, bytes_done: 0, bytes_total: 0 }),
    );
    const sApp = spyOn(api, 'checkAppUpdate').mockImplementation(() => okResult(makeAppStatus()));
    const sCli = spyOn(api, 'checkCLI').mockImplementation(() => okResult(makeCliStatus()));
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() =>
      okResult(createDefaultCanvasConfig()),
    );
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([]));
    try {
      const store = useAppUpdatesStore();
      store.setAutoCheckEnabled(true);
      const stop = store.startAutoCheck();
      expect(timeoutFn).toBeDefined();

      timeoutFn?.();
      await new Promise((resolve) => originalSetTimeout(resolve, 0));
      expect(sApp).toHaveBeenCalledTimes(1);
      expect(sCli).toHaveBeenCalledTimes(1);
      expect(sVer).toHaveBeenCalledTimes(1);

      expect(intervalFn).toBeDefined();
      intervalFn?.();
      await new Promise((resolve) => originalSetTimeout(resolve, 0));
      expect(sApp).toHaveBeenCalledTimes(2);
      expect(sCli).toHaveBeenCalledTimes(2);
      expect(sVer).toHaveBeenCalledTimes(2);

      stop();
      expect(clearedTimeouts).toBe(1);
      expect(clearedIntervals).toBe(1);
    } finally {
      Reflect.set(globalThis, 'setTimeout', originalSetTimeout);
      Reflect.set(globalThis, 'clearTimeout', originalClearTimeout);
      Reflect.set(globalThis, 'setInterval', originalSetInterval);
      Reflect.set(globalThis, 'clearInterval', originalClearInterval);
      sState.mockRestore();
      sApp.mockRestore();
      sCli.mockRestore();
      sVer.mockRestore();
      sGet.mockRestore();
      sDisc.mockRestore();
    }
  });
});
