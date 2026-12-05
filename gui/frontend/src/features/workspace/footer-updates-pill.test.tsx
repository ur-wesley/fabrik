import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import type { JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { api } from '../../lib/api';
import { emptyNavTarget } from '../../lib/nav-history';
import {
  createDefaultCanvasConfig,
  resetSettingsConfigStoreForTest,
} from '../settings/settings-config-store';
import {
  resetProviderVersionsStoreForTest,
  useProviderVersionsStore,
} from '../settings/provider-versions-store';
import {
  resetAppUpdatesStoreForTest,
  setAppUpdateStatusForTest,
} from '../../stores/app-updates-store';
import { resetCliStatusStoreForTest, setCliStatusForTest } from '../../stores/cli-status-store';
import {
  emptyCanvasLink,
  type CanvasProviderActionResult,
  type CanvasProviderVersion,
} from '../../types/canvas';
import type { AppUpdateStatus, CLIStatus } from '../../types/workspace';
import { FooterUpdatesPill } from './footer-updates-pill';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function createMockAppState(): AppState {
  return {
    currentRepo: null,
    recentRepos: [],
    openTabs: [],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    memFilterProject: false,
    screen: 'overview',
    settingsSection: 'workspace',
    canvas: emptyCanvasLink(),
    searchQuery: '',
    activeLaneFilter: 'all',
    isLoading: false,
    error: null,
    dropDrawerOpen: false,
    commandPaletteOpen: false,
    fileViewerRef: null,
    artifactViewerTarget: null,
    newRootTrigger: 0,
    navTarget: emptyNavTarget(),
    canGoBack: false,
    canGoForward: false,
    backLabel: '',
    forwardLabel: '',
  };
}

function createMockAppActions(): AppActions {
  return {
    setScreen: noop,
    setScreenState: noop,
    setSettingsSectionState: noop,
    openSettings: noop,
    navigateCanvas: noop,
    setCanvasState: noop,
    resetCanvas: noop,
    setCurrentRepo: noop,
    closeTab: noop,
    stepTab: noop,
    selectTabSlot: noop,
    reopenTab: noop,
    setPicker: noop,
    setPickerQuery: noop,
    movePicker: noop,
    setSearchQuery: noop,
    setActiveLaneFilter: noop,
    setMemFilterProject: noop,
    toggleMemFilterProject: noop,
    removeRecentRepo: noop,
    clearRecentRepos: noop,
    refreshRepos: noopAsync,
    initProject: noopAsync,
    toggleDropDrawer: noop,
    setDropDrawerOpen: noop,
    setDropDrawerOpenState: noop,
    setCommandPaletteOpen: noop,
    toggleCommandPalette: noop,
    requestNewRoot: noop,
    consumeNewRoot: () => false,
    openEntity: noopAsync,
    openFileViewer: noop,
    closeFileViewer: noop,
    openArtifactViewer: noop,
    closeArtifactViewer: noop,
    openFileInExternalEditor: noopAsync,
    revealFileInExplorer: noopAsync,
    goBack: noop,
    goForward: noop,
  };
}

function PillTestRoot(props: { readonly children: JSX.Element }): JSX.Element {
  return (
    <AppContext.Provider value={[createMockAppState(), createMockAppActions()]}>
      {props.children}
    </AppContext.Provider>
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

function makeActionResult(
  provider: string,
  overrides?: Partial<CanvasProviderActionResult>,
): CanvasProviderActionResult {
  return {
    provider,
    action: 'update',
    success: true,
    previous_version: '1.0.0',
    current_version: '1.1.0',
    output: `upgraded to 1.1.0`,
    status: makeProviderVersion(provider, { update_available: false, status: 'up_to_date' }),
    ...overrides,
  };
}

const flush = async (): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve, 60));
};

function mountPill(): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <PillTestRoot>
        <FooterUpdatesPill />
      </PillTestRoot>
    ),
    host,
  );
  return { host, dispose };
}

function openPopover(host: HTMLDivElement): void {
  const trigger = host.querySelector<HTMLButtonElement>('[data-testid="footer-updates-trigger"]');
  expect(trigger).not.toBeNull();
  trigger?.click();
}

describe('FooterUpdatesPill', () => {
  let spies: { mockRestore: () => void }[];
  let versionList: CanvasProviderVersion[];

  beforeEach(() => {
    resetAppUpdatesStoreForTest();
    resetCliStatusStoreForTest();
    resetProviderVersionsStoreForTest();
    resetSettingsConfigStoreForTest();
    spies = [];
    versionList = [];
    spies.push(
      spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(createDefaultCanvasConfig())),
      spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([])),
      spyOn(api, 'canvasACPUsage').mockImplementation(() =>
        okResult({ checked_at: '', providers: [] }),
      ),
      spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult(versionList)),
    );
  });

  afterEach(() => {
    for (const spy of spies) {
      spy.mockRestore();
    }
    // Kobalte renders popover panels into document.body; clear them between tests.
    document.body.innerHTML = '';
    resetAppUpdatesStoreForTest();
    resetCliStatusStoreForTest();
    resetProviderVersionsStoreForTest();
    resetSettingsConfigStoreForTest();
  });

  test('renders nothing when there are no updates and CLI is healthy', () => {
    setAppUpdateStatusForTest(makeAppStatus());
    setCliStatusForTest(makeCliStatus());
    const { host, dispose } = mountPill();
    try {
      expect(host.querySelector('[data-testid="footer-updates-trigger"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows an App update and Download opens the download URL', async () => {
    setAppUpdateStatusForTest(
      makeAppStatus({
        status: 'update_available',
        latest_version: '3.2.0',
        update_available: true,
        release_url: 'https://example.com/releases/3.2.0',
        download_url: 'https://example.com/download/3.2.0',
      }),
    );
    setCliStatusForTest(makeCliStatus());
    const sOpen = spyOn(api, 'openExternalURL').mockImplementation(() => okResult(true));
    spies.push(sOpen);

    const { host, dispose } = mountPill();
    try {
      const trigger = host.querySelector('[data-testid="footer-updates-trigger"]');
      expect(trigger?.textContent).toContain('1 update');
      openPopover(host);

      const popover = document.body.querySelector('[data-testid="footer-updates-popover"]');
      expect(popover?.textContent).toContain('Update v3.2.0');
      expect(popover?.textContent).toContain('v3.1.0');
      expect(popover?.textContent).toContain('v3.2.0');

      const download = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="footer-updates-app-download"]',
      );
      expect(download).not.toBeNull();
      download?.click();
      await flush();
      expect(sOpen.mock.calls.length).toBe(1);
      expect(sOpen.mock.calls[0]?.[0]).toBe('https://example.com/download/3.2.0');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows provider updates with working single Update and Update all', async () => {
    setAppUpdateStatusForTest(makeAppStatus());
    setCliStatusForTest(makeCliStatus());
    versionList = [makeProviderVersion('opencode'), makeProviderVersion('cursor')];
    await useProviderVersionsStore().checkVersions(true);

    const sAct = spyOn(api, 'canvasInstallOrUpdateProvider').mockImplementation((provider) => {
      versionList = versionList.map((entry) =>
        entry.provider === provider
          ? { ...entry, update_available: false, status: 'up_to_date' }
          : entry,
      );
      return okResult(makeActionResult(provider));
    });
    const sAll = spyOn(api, 'canvasUpdateAllProviders').mockImplementation(() => {
      const results = versionList.map((entry) => makeActionResult(entry.provider));
      versionList = versionList.map((entry) => ({
        ...entry,
        update_available: false,
        status: 'up_to_date',
      }));
      return okResult(results);
    });
    spies.push(sAct, sAll);

    const { host, dispose } = mountPill();
    try {
      expect(host.querySelector('[data-testid="footer-updates-trigger"]')?.textContent).toContain(
        '2 updates',
      );
      openPopover(host);

      expect(
        document.body.querySelector('[data-testid="footer-updates-provider-opencode"]')
          ?.textContent,
      ).toContain('OpenCode');
      expect(
        document.body.querySelector('[data-testid="footer-updates-all"]')?.textContent,
      ).toContain('Update all (2)');

      document.body
        .querySelector<HTMLButtonElement>('[data-testid="footer-updates-provider-update-opencode"]')
        ?.click();
      await flush();
      expect(sAct.mock.calls.length).toBe(1);
      expect(sAct.mock.calls[0]?.[0]).toBe('opencode');

      document.body.querySelector<HTMLButtonElement>('[data-testid="footer-updates-all"]')?.click();
      await flush();
      expect(sAll.mock.calls.length).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows a missing CLI as a danger CLI issue with an Install action', async () => {
    setAppUpdateStatusForTest(makeAppStatus());
    setCliStatusForTest(
      makeCliStatus({ status: 'missing', cli_version: '', resolved_path: '', error: 'not found' }),
    );
    const sInstall = spyOn(api, 'installOrUpdateCLI').mockImplementation(() =>
      okResult(makeCliStatus()),
    );
    spies.push(sInstall);

    const { host, dispose } = mountPill();
    try {
      expect(host.querySelector('[data-testid="footer-updates-trigger"]')?.textContent).toContain(
        'CLI issue',
      );
      openPopover(host);

      const popover = document.body.querySelector('[data-testid="footer-updates-popover"]');
      expect(popover?.textContent).toContain('missing');
      expect(popover?.textContent).toContain('Not detected');
      const action = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="footer-updates-cli-action"]',
      );
      expect(action?.textContent).toContain('Install CLI');
      action?.click();
      await flush();
      expect(sInstall.mock.calls.length).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('combines app, CLI, and provider updates into one count', async () => {
    setAppUpdateStatusForTest(
      makeAppStatus({
        status: 'update_available',
        latest_version: '3.2.0',
        update_available: true,
      }),
    );
    setCliStatusForTest(makeCliStatus({ status: 'mismatch', cli_version: '3.0.0' }));
    versionList = [makeProviderVersion('opencode'), makeProviderVersion('cursor')];
    await useProviderVersionsStore().checkVersions(true);

    const { host, dispose } = mountPill();
    try {
      expect(host.querySelector('[data-testid="footer-updates-trigger"]')?.textContent).toContain(
        '4 updates',
      );
      openPopover(host);
      const popover = document.body.querySelector('[data-testid="footer-updates-popover"]');
      expect(popover?.textContent).toContain('Update v3.2.0');
      expect(popover?.textContent).toContain('mismatch');
      expect(popover?.textContent).toContain('OpenCode');
    } finally {
      dispose();
      host.remove();
    }
  });
});
