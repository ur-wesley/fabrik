import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { buildPaletteActions } from '../../components/command-palette/palette-actions';
import { api } from '../../lib/api';
import { formatNavLabel } from '../../lib/nav-history';
import {
  resetAppUpdatesStoreForTest,
  setAppUpdateStatusForTest,
} from '../../stores/app-updates-store';
import { resetCliStatusStoreForTest, setCliStatusForTest } from '../../stores/cli-status-store';
import { ABOUT_USAGE_GROUPS, FABRIK_APP_META } from './about-credits';
import { AboutPane } from './about-pane';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

describe('AboutPane', () => {
  beforeEach(() => {
    resetCliStatusStoreForTest();
    resetAppUpdatesStoreForTest();
    setCliStatusForTest({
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
    });
  });

  afterEach(() => {
    resetCliStatusStoreForTest();
    resetAppUpdatesStoreForTest();
  });

  it('renders app metadata, Caveman (trim2), and opens external URLs via Desktop RPC', async () => {
    const sOpen = spyOn(api, 'openExternalURL').mockImplementation(() => okResult(true));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <AboutPane />, host);

    try {
      expect(host.querySelector('[data-testid="settings-about"]')).not.toBeNull();
      expect(host.querySelector('[data-testid="about-gui-version-badge"]')?.textContent).toContain(
        'v2.1.0',
      );
      expect(host.querySelector('[data-testid="about-usage-caveman-trim2"]')).not.toBeNull();
      expect(host.textContent).toContain('Caveman (trim2)');
      expect(host.textContent).toContain('JuliusBrussee/caveman');
      expect(host.textContent).toContain('ghostty-web');
      expect(host.textContent).toContain('Ligaturizer');
      expect(host.textContent).not.toContain('Calplan');
      expect(host.textContent).not.toContain('Fabrik Ligatures');
      expect(host.textContent).not.toContain('Design & Workflow Heritage');

      const allUsageEntries = ABOUT_USAGE_GROUPS.flatMap((group) => group.entries);
      expect(allUsageEntries.some((entry) => entry.url === FABRIK_APP_META.repoUrl)).toBe(false);

      const openCaveman = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Open Caveman (trim2)"]',
      );
      expect(openCaveman).not.toBeNull();
      openCaveman?.click();
      await Promise.resolve();

      expect(sOpen).toHaveBeenCalledWith('https://github.com/JuliusBrussee/caveman');
    } finally {
      dispose();
      host.remove();
      sOpen.mockRestore();
    }
  });

  it('copies diagnostics and usage summary to clipboard', async () => {
    let copied = '';
    const originalClipboard = navigator.clipboard;
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: {
        writeText: (text: string) => {
          copied = text;
          return Promise.resolve();
        },
      },
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <AboutPane />, host);

    try {
      const copyBtn = host.querySelector<HTMLButtonElement>(
        '[data-testid="about-copy-diagnostics"]',
      );
      expect(copyBtn).not.toBeNull();
      copyBtn?.click();
      await Promise.resolve();

      expect(copied).toContain('Fabrik GUI: v2.1.0');
      expect(copied).toContain('Fabrik CLI: v2.1.0');
      expect(copied).toContain('Caveman (trim2) (JuliusBrussee/caveman)');
    } finally {
      dispose();
      host.remove();
      Object.defineProperty(navigator, 'clipboard', {
        configurable: true,
        value: originalClipboard,
      });
    }
  });

  it('registers About Fabrik in command palette actions and navigation labels', () => {
    let opened = false;
    let committed = '';
    const actions = buildPaletteActions({
      onOpenAbout: () => {
        opened = true;
      },
      openSubPage: () => undefined,
      commitPick: (key) => {
        committed = key;
      },
    });
    const aboutAction = actions.find((entry) => entry.id === 'open-about');
    expect(aboutAction).toBeDefined();
    expect(aboutAction?.keywords).toContain('caveman');
    expect(aboutAction?.keywords).toContain('trim2');
    aboutAction?.run();
    expect(opened).toBe(true);
    expect(committed).toBe('action:open-about');
    expect(formatNavLabel('settings', { settingsSection: 'about' })).toBe('Settings · About');
  });

  it('shows latest release, download action, and manual update check', async () => {
    setAppUpdateStatusForTest({
      status: 'update_available',
      current_version: '3.1.0',
      latest_version: '3.2.0',
      update_available: true,
      release_url: 'https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0',
      download_url: 'https://github.com/ur-wesley/fabrik/releases/download/v3.2.0/asset',
      asset_name: 'asset',
      checked_at: '2026-12-05T00:00:00.000Z',
    });
    const sOpen = spyOn(api, 'openExternalURL').mockImplementation(() => okResult(true));
    const sCheck = spyOn(api, 'checkAppUpdate').mockImplementation(() =>
      okResult({
        status: 'update_available',
        current_version: '3.1.0',
        latest_version: '3.2.0',
        update_available: true,
        release_url: 'https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0',
        download_url: 'https://github.com/ur-wesley/fabrik/releases/download/v3.2.0/asset',
        asset_name: 'asset',
        checked_at: '2026-12-05T00:00:00.000Z',
      }),
    );
    const sCli = spyOn(api, 'checkCLI').mockImplementation(() =>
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
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <AboutPane />, host);

    try {
      expect(host.textContent).toContain('Latest release');
      expect(host.querySelector('[data-testid="about-gui-update-badge"]')?.textContent).toContain(
        'Update v3.2.0',
      );
      expect(
        host.querySelector('[data-testid="about-latest-status-badge"]')?.textContent,
      ).toContain('Update available');

      const downloadBtn = host.querySelector<HTMLButtonElement>(
        '[data-testid="about-download-update"]',
      );
      expect(downloadBtn).not.toBeNull();
      downloadBtn?.click();
      await Promise.resolve();
      expect(sOpen).toHaveBeenCalledWith(
        'https://github.com/ur-wesley/fabrik/releases/download/v3.2.0/asset',
      );

      const checkBtn = host.querySelector<HTMLButtonElement>('[data-testid="about-check-updates"]');
      expect(checkBtn).not.toBeNull();
      checkBtn?.click();
      await new Promise((resolve) => setTimeout(resolve, 25));
      expect(sCheck).toHaveBeenCalledWith(true);
    } finally {
      dispose();
      host.remove();
      sOpen.mockRestore();
      sCheck.mockRestore();
      sCli.mockRestore();
      sVer.mockRestore();
    }
  });

  it('registers check-updates action in the command palette', () => {
    let checked = false;
    let committed = '';
    const actions = buildPaletteActions({
      onCheckUpdates: () => {
        checked = true;
      },
      openSubPage: () => undefined,
      commitPick: (key) => {
        committed = key;
      },
    });
    const checkAction = actions.find((entry) => entry.id === 'check-updates');
    expect(checkAction).toBeDefined();
    expect(checkAction?.label).toBe('Check for updates');
    expect(checkAction?.keywords).toContain('update');
    checkAction?.run();
    expect(checked).toBe(true);
    expect(committed).toBe('action:check-updates');
  });
});
