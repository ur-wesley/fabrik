import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import { api } from '../../lib/api';
import { resetCliStatusStoreForTest, setCliStatusForTest } from '../../stores/cli-status-store';
import { CliStatusBanner } from './cli-status-banner';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

describe('CliStatusBanner', () => {
  beforeEach(() => {
    resetCliStatusStoreForTest();
  });

  afterEach(() => {
    resetCliStatusStoreForTest();
  });

  it('renders missing CLI alert, installs on click, and hides once ok', async () => {
    const sInstall = spyOn(api, 'installOrUpdateCLI').mockImplementation(() =>
      okResult({
        status: 'ok',
        gui_version: '2.1.0',
        cli_version: '2.1.0',
        resolved_path: '~/.fabrik/bin/fabrik',
        source: 'managed',
        supports_mcp: true,
        supports_snapshot: true,
        managed_install_path: '~/.fabrik/bin/fabrik',
        custom_path: '',
        attempted_paths: [],
      }),
    );

    setCliStatusForTest({
      status: 'missing',
      gui_version: '2.1.0',
      cli_version: '',
      resolved_path: '',
      source: 'missing',
      supports_mcp: false,
      supports_snapshot: false,
      managed_install_path: '~/.fabrik/bin/fabrik',
      custom_path: '',
      attempted_paths: ['FABRIK_BIN=(unset)'],
      error: 'Fabrik CLI binary not found',
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <CliStatusBanner />
        </AppProvider>
      ),
      host,
    );

    try {
      const banner = host.querySelector('[data-testid="cli-status-banner"]');
      expect(banner).not.toBeNull();
      expect(banner?.textContent).toContain('Fabrik CLI not found');

      const installBtn = host.querySelector(
        '[data-testid="cli-banner-install"]',
      ) as HTMLButtonElement | null;
      expect(installBtn).not.toBeNull();
      installBtn?.click();

      await new Promise((r) => setTimeout(r, 30));
      expect(sInstall).toHaveBeenCalledTimes(1);
      expect(host.querySelector('[data-testid="cli-status-banner"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
      sInstall.mockRestore();
    }
  });

  it('allows dismissing outdated CLI warning for the session', () => {
    setCliStatusForTest({
      status: 'outdated',
      gui_version: '2.1.0',
      cli_version: '2.0.0',
      resolved_path: '/usr/local/bin/fabrik',
      source: 'path',
      supports_mcp: true,
      supports_snapshot: true,
      managed_install_path: '~/.fabrik/bin/fabrik',
      custom_path: '',
      attempted_paths: [],
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <CliStatusBanner />
        </AppProvider>
      ),
      host,
    );

    try {
      expect(host.textContent).toContain('older than GUI v2.1.0');
      const dismissBtn = host.querySelector(
        '[data-testid="cli-banner-dismiss"]',
      ) as HTMLButtonElement | null;
      dismissBtn?.click();
      expect(host.querySelector('[data-testid="cli-status-banner"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
