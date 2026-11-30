import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { AppProvider } from '../../context/app-context';
import { api } from '../../lib/api';
import { resetRtkStatusStoreForTest } from '../../stores/rtk-status-store';
import { RtkSettingsCard } from './rtk-settings-card';
import {
  createDefaultCanvasConfig,
  resetSettingsConfigStoreForTest,
} from './settings-config-store';
import { SettingsSearchProvider } from './settings-highlight';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

async function waitForCondition(check: () => boolean, timeoutMs = 4000): Promise<void> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (check()) {
      return;
    }
    await new Promise((r) => setTimeout(r, 20));
  }
}

describe('RtkSettingsCard', () => {
  let host: HTMLDivElement;
  let dispose: (() => void) | undefined;
  let spies: Array<{ mockRestore: () => void }> = [];

  beforeEach(() => {
    resetRtkStatusStoreForTest();
    resetSettingsConfigStoreForTest();
    host = document.createElement('div');
    document.body.appendChild(host);
  });

  afterEach(() => {
    dispose?.();
    dispose = undefined;
    host.remove();
    for (const s of spies) {
      s.mockRestore();
    }
    spies = [];
  });

  it('renders RTK binary status and `rtk gain` savings summary', async () => {
    spies.push(
      spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(createDefaultCanvasConfig())),
      spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([])),
      spyOn(api, 'checkRTK').mockImplementation(() =>
        okResult({
          installed: true,
          version: '0.48.0',
          resolved_path: '/home/user/.fabrik/bin/rtk',
          source: 'managed',
          managed_install_path: '/home/user/.fabrik/bin/rtk',
          enabled: true,
          auto_rewrite_workflows: true,
          ultra_compact: false,
        }),
      ),
      spyOn(api, 'getRTKGain').mockImplementation(() =>
        okResult({
          available: true,
          total_commands: 95,
          total_input: 100000,
          total_output: 20000,
          total_saved: 80000,
          avg_savings_pct: 80.0,
          total_time_ms: 1200,
          avg_time_ms: 12,
          project_only: false,
        }),
      ),
    );

    dispose = render(
      () => (
        <AppProvider>
          <SettingsSearchProvider>
            <RtkSettingsCard />
          </SettingsSearchProvider>
        </AppProvider>
      ),
      host,
    );

    await waitForCondition(() => {
      const badge = host.querySelector('[data-testid="rtk-status-badge"]');
      const gainBadge = host.querySelector('[data-testid="rtk-gain-badge"]');
      return (
        badge?.textContent?.trim() === 'ready' && gainBadge?.textContent?.trim() === '80.0% saved'
      );
    });

    const badge = host.querySelector('[data-testid="rtk-status-badge"]');
    const gainBadge = host.querySelector('[data-testid="rtk-gain-badge"]');
    expect(badge?.textContent?.trim()).toBe('ready');
    expect(gainBadge?.textContent?.trim()).toBe('80.0% saved');
    expect(host.textContent).toContain('/home/user/.fabrik/bin/rtk');
    expect(host.textContent).toContain('95 commands');
    expect(host.textContent).toContain('80.0k tokens saved');
  }, 15_000);
});
