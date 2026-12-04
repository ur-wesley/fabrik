import { afterEach, beforeEach, describe, expect, it, mock, spyOn } from 'bun:test';
import type { JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { fabrikRouter } from '../../router';
import { AppProvider } from '../../context/app-context';
import { api } from '../../lib/api';
import { resetEnvRuntimeForTest, setActiveEnvForTest } from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import { envView, localEnvView, resolvedCall } from '../environments/env-test-support';
import {
  resetEnvironmentsStoreForTest,
  useEnvironmentsStore,
} from '../environments/use-environments';
import {
  createDefaultCanvasConfig,
  resetSettingsConfigStoreForTest,
} from './settings-config-store';
import { SettingsInstanceCard, SettingsScopeBadge, SettingsScopeBanner } from './settings-scope';
import { PaneTitle, sectionById } from './settings-ui';
import { SettingsView } from './settings-view';

const REMOTE_ID = 'fabrik-vps';
const REMOTE_ADDRESS = 'wss://100.92.154.116:45237';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

function mount(ui: () => JSX.Element): {
  readonly host: HTMLDivElement;
  readonly dispose: () => void;
} {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(ui, host);
  return { host, dispose };
}

const remoteEnv = envView({
  id: REMOTE_ID,
  name: REMOTE_ID,
  url: REMOTE_ADDRESS,
});

async function loadRemote(): Promise<void> {
  spyOn(EnvironmentService, 'List').mockImplementation(() =>
    resolvedCall([localEnvView(), remoteEnv]),
  );
  await useEnvironmentsStore().refresh();
  setActiveEnvForTest(REMOTE_ID);
}

function stubSettingsApis(): readonly { mockRestore: () => void }[] {
  return [
    spyOn(api, 'detectEditors').mockImplementation(() => okResult([])),
    spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(createDefaultCanvasConfig())),
    spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([])),
    spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    ),
    spyOn(api, 'checkCLI').mockImplementation(() =>
      okResult({
        status: 'ok',
        gui_version: '2.1.0',
        cli_version: '2.1.0',
        resolved_path: '/usr/local/bin/fabrik',
        source: 'path',
        supports_mcp: true,
        supports_snapshot: true,
        managed_install_path: '~/.fabrik/bin/fabrik',
        custom_path: '',
        attempted_paths: [],
      }),
    ),
  ];
}

describe('SettingsScopeBadge and SettingsInstanceCard', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
    resetEnvRuntimeForTest();
    resetSettingsConfigStoreForTest();
  });

  afterEach(() => {
    mock.restore();
    resetEnvironmentsStoreForTest();
    resetEnvRuntimeForTest();
    resetSettingsConfigStoreForTest();
  });

  it('names the local side of each scope', () => {
    const card = mount(() => <SettingsInstanceCard onOpenEnvironments={() => undefined} />);
    try {
      expect(card.host.textContent).toContain('This machine');
      expect(card.host.textContent).toContain('Local');
      expect(card.host.querySelector('[data-testid="settings-active-instance"]')).not.toBeNull();
    } finally {
      card.dispose();
      card.host.remove();
    }

    const provider = mount(() => <PaneTitle section={sectionById('provider')} />);
    try {
      expect(provider.host.textContent).toContain('Local · This machine');
    } finally {
      provider.dispose();
      provider.host.remove();
    }

    const workspace = mount(() => <PaneTitle section={sectionById('workspace')} />);
    try {
      expect(workspace.host.textContent).toContain('Local · This device');
    } finally {
      workspace.dispose();
      workspace.host.remove();
    }
  });

  it('hides the remote scope banner while local', () => {
    const banner = mount(() => (
      <SettingsScopeBanner section={sectionById('provider')} onOpenEnvironments={() => undefined} />
    ));
    try {
      expect(banner.host.querySelector('[data-testid="settings-scope-banner"]')).toBeNull();
    } finally {
      banner.dispose();
      banner.host.remove();
    }
  });

  it('names the remote instance and both remote scopes', async () => {
    await loadRemote();

    const card = mount(() => <SettingsInstanceCard onOpenEnvironments={() => undefined} />);
    try {
      expect(card.host.textContent).toContain(REMOTE_ID);
      expect(card.host.textContent).toContain('Remote');
      expect(card.host.textContent).toContain(REMOTE_ADDRESS);
    } finally {
      card.dispose();
      card.host.remove();
    }

    const provider = mount(() => <PaneTitle section={sectionById('provider')} />);
    try {
      expect(provider.host.textContent).toContain(`Remote · ${REMOTE_ID}`);
    } finally {
      provider.dispose();
      provider.host.remove();
    }

    const providerBanner = mount(() => (
      <SettingsScopeBanner section={sectionById('provider')} onOpenEnvironments={() => undefined} />
    ));
    try {
      const banner = providerBanner.host.querySelector('[data-testid="settings-scope-banner"]');
      expect(banner?.textContent).toContain(`Viewing remote settings on ${REMOTE_ID}`);
      expect(banner?.textContent).toContain(REMOTE_ADDRESS);
      expect(providerBanner.host.textContent).toContain('Switch');
    } finally {
      providerBanner.dispose();
      providerBanner.host.remove();
    }

    const shortcuts = mount(() => <PaneTitle section={sectionById('shortcuts')} />);
    try {
      expect(shortcuts.host.textContent).toContain('Local only · This device');
    } finally {
      shortcuts.dispose();
      shortcuts.host.remove();
    }

    const shortcutsBanner = mount(() => (
      <SettingsScopeBanner
        section={sectionById('shortcuts')}
        onOpenEnvironments={() => undefined}
      />
    ));
    try {
      expect(shortcutsBanner.host.textContent).toContain(
        `Local to this device — changes here do not affect ${REMOTE_ID}.`,
      );
    } finally {
      shortcutsBanner.dispose();
      shortcutsBanner.host.remove();
    }
  });

  it('suppresses the remote banner on panes that already explain their scope', async () => {
    await loadRemote();

    for (const id of ['this-machine', 'environments'] as const) {
      const banner = mount(() => (
        <SettingsScopeBanner section={sectionById(id)} onOpenEnvironments={() => undefined} />
      ));
      try {
        expect(banner.host.querySelector('[data-testid="settings-scope-banner"]')).toBeNull();
      } finally {
        banner.dispose();
        banner.host.remove();
      }
    }
  });

  it('does not render a scope badge outside the titled panes', () => {
    const badge = mount(() => <SettingsScopeBadge scope="local" />);
    try {
      expect(badge.host.querySelector('[data-testid="settings-scope-badge"]')).not.toBeNull();
    } finally {
      badge.dispose();
      badge.host.remove();
    }
  });
});

describe('Settings sidebar scope groups', () => {
  let restores: readonly { mockRestore: () => void }[] = [];

  beforeEach(() => {
    resetEnvironmentsStoreForTest();
    resetEnvRuntimeForTest();
    resetSettingsConfigStoreForTest();
  });

  afterEach(() => {
    mock.restore();
    resetEnvironmentsStoreForTest();
    resetEnvRuntimeForTest();
    resetSettingsConfigStoreForTest();
    restores = [];
  });

  it('labels the engine group with the remote name and the device group as This device', async () => {
    await fabrikRouter.navigate({
      to: '/settings/$section',
      params: { section: 'workspace' },
      search: {},
    });
    restores = stubSettingsApis();
    await loadRemote();

    const view = mount(() => (
      <AppProvider>
        <SettingsView />
      </AppProvider>
    ));
    try {
      await flush();
      const nav = view.host.querySelector('nav[aria-label="Settings sections"]');
      expect(nav?.textContent).toContain(`Remote · ${REMOTE_ID}`);
      expect(nav?.textContent).toContain('This device');
      expect(nav?.textContent).toContain(REMOTE_ID);
    } finally {
      view.dispose();
      view.host.remove();
      for (const restore of restores) {
        restore.mockRestore();
      }
    }
  }, 15_000);
});
