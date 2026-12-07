import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import { api } from '../../lib/api';
import { queryClient } from '../../lib/query-client';
import { useProviderUsageStore } from '../../stores/provider-usage-store';
import type {
  CanvasProviderUsageReport,
  CanvasQuotaSnapshot,
  CanvasUsageInsights,
} from '../../types/canvas';
import { SettingsSearchProvider } from './settings-highlight';
import { UsagePane } from './usage-pane';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function failedResult(message: string) {
  return fromPromise(Promise.reject(new Error(message)), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

async function waitFor<T>(read: () => T | null | undefined, timeoutMs = 1500): Promise<T | null> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    const value = read();
    if (value !== null && value !== undefined) {
      return value;
    }
    await new Promise((resolve) => setTimeout(resolve, 15));
  }
  return null;
}

const today = new Date().toISOString().slice(0, 10);

const insights: CanvasUsageInsights = {
  daily: [
    {
      day: today,
      provider: 'claude',
      tokens_in: 1200,
      tokens_out: 300,
      cache_read: 600,
      cache_write: 0,
      cost_usd: 4.2,
    },
  ],
  models: [
    {
      provider: 'claude',
      model: 'sonnet',
      tokens_in: 1200,
      tokens_out: 300,
      cache_read: 600,
      cache_write: 0,
      cost_usd: 4.2,
      events: 3,
    },
  ],
  sources: [
    {
      provider: 'claude',
      source: 'chat',
      tokens_in: 1200,
      tokens_out: 300,
      cost_usd: 4.2,
      events: 3,
    },
    { provider: 'claude', source: 'queue', tokens_in: 0, tokens_out: 0, cost_usd: 0, events: 1 },
  ],
  totals: {
    tokens_in: 1200,
    tokens_out: 300,
    cache_read: 600,
    cache_write: 0,
    cost_usd: 4.2,
    cache_hit_rate: 0.5,
  },
};

describe('UsagePane', () => {
  const spies: { mockRestore: () => void }[] = [];

  afterEach(() => {
    for (const spy of spies.splice(0)) {
      spy.mockRestore();
    }
    queryClient.clear();
  });

  it('renders KPI tiles, one bar per day in the range, and a table view twin', async () => {
    spies.push(
      spyOn(api, 'canvasUsageInsights').mockImplementation(() => okResult(insights)),
      spyOn(api, 'canvasACPUsage').mockImplementation(() =>
        okResult({ checked_at: '', providers: [] }),
      ),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <SettingsSearchProvider>
            <UsagePane />
          </SettingsSearchProvider>
        </AppProvider>
      ),
      host,
    );

    try {
      const cost = await waitFor(() => host.querySelector('[data-testid="usage-kpi-cost"]'));
      expect(cost?.textContent).toContain('$4.20');
      expect(cost?.textContent).toContain('est. at API rates');

      // Default range is 7 days, so there are 8 UTC day keys including today.
      expect(host.querySelectorAll('[data-testid="usage-daily-bar"]')).toHaveLength(8);
      expect(host.querySelector('[data-testid="usage-model-row"]')?.textContent).toContain(
        'sonnet',
      );

      const toggle = host.querySelector<HTMLButtonElement>(
        '[data-testid="usage-daily-table-toggle"]',
      );
      toggle?.click();
      expect(await waitFor(() => host.querySelector('table caption'))).not.toBeNull();
      expect(host.querySelector('table')?.textContent).toContain('Claude Code');
    } finally {
      dispose();
      host.remove();
    }
  }, 10_000);

  it('switches to the Errors tab with analytics, leaderboard, and filters', async () => {
    const analytics = {
      totals: {
        tokens_in: 1000,
        tokens_out: 200,
        cache_read: 500,
        cache_write: 10,
        cost_usd: 0.1,
        cache_hit_rate: 0.5,
        duration_ms: 1000,
        finished_runs: 10,
        failed_runs: 3,
        failure_rate: 0.3,
      },
      daily: [],
      by_agent: [
        { agent_id: 'builder', tokens_in: 800, tokens_out: 150, cost_usd: 0.08, events: 7 },
      ],
      by_squad: [],
      errors: {
        daily_by_class: [],
        mix_by_class: [{ key: 'timeout', count: 3 }],
        mix_by_code: [],
        by_agent: [{ key: 'builder', count: 3 }],
        by_squad: [],
      },
    };
    spies.push(
      spyOn(api, 'canvasUsageInsights').mockImplementation(() => okResult(insights)),
      spyOn(api, 'canvasACPUsage').mockImplementation(() =>
        okResult({ checked_at: '', providers: [] }),
      ),
      spyOn(api, 'usageAndErrorAnalytics').mockImplementation(() => okResult(analytics as never)),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <SettingsSearchProvider>
            <UsagePane />
          </SettingsSearchProvider>
        </AppProvider>
      ),
      host,
    );

    try {
      const cost = await waitFor(() => host.querySelector('[data-testid="usage-kpi-cost"]'));
      expect(cost).not.toBeNull();
      const errorsTab = [...host.querySelectorAll('[role="tab"]')].find((tab) =>
        tab.textContent?.includes('Errors'),
      );
      expect(errorsTab).not.toBeUndefined();
      (errorsTab as HTMLElement | undefined)?.click();
      const errors = await waitFor(() => host.querySelector('[data-testid="usage-errors"]'));
      expect(errors).not.toBeNull();
      expect(host.querySelector('[data-testid="usage-scope"]')).not.toBeNull();
      expect(host.querySelector('[data-testid="usage-leaderboard"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  }, 10_000);

  it('shows a retryable error when the engine call fails', async () => {
    spies.push(
      spyOn(api, 'canvasUsageInsights').mockImplementation(() => failedResult('engine offline')),
      spyOn(api, 'canvasACPUsage').mockImplementation(() =>
        okResult({ checked_at: '', providers: [] }),
      ),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <SettingsSearchProvider>
            <UsagePane />
          </SettingsSearchProvider>
        </AppProvider>
      ),
      host,
    );

    try {
      const message = await waitFor(() =>
        host.textContent?.includes('engine offline') ? host : null,
      );
      expect(message).not.toBeNull();
      expect(host.querySelector('[data-testid="usage-daily-bar"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  }, 10_000);

  it('charts quota windows per provider and marks the reset boundary', async () => {
    const now = Date.now();
    const resetEarly = new Date(now + 3 * 3_600_000).toISOString();
    const resetLate = new Date(now + 8 * 3_600_000).toISOString();
    const snapshot = (
      id: number,
      percentLeft: number,
      resetsAt: string,
      hoursAgo: number,
    ): CanvasQuotaSnapshot => ({
      id,
      provider_id: 'claude',
      window_label: '5h',
      percent_left: percentLeft,
      resets_at: resetsAt,
      window_seconds: 18_000,
      captured_at: new Date(now - hoursAgo * 3_600_000).toISOString(),
    });
    const report = {
      checked_at: '',
      providers: [],
      quota_providers: [
        {
          id: 'claude',
          name: 'Claude Code',
          supported: true,
          stale: false,
          windows: [
            { label: '5h', percent_left: 95, resets_at: resetLate, window_seconds: 18_000 },
          ],
        },
      ],
    } as CanvasProviderUsageReport;

    spies.push(
      spyOn(api, 'canvasUsageInsights').mockImplementation(() => okResult(insights)),
      spyOn(api, 'canvasACPUsage').mockImplementation(() => okResult(report)),
      spyOn(api, 'canvasQuotaHistory').mockImplementation(() =>
        okResult([
          snapshot(1, 80, resetEarly, 2),
          snapshot(2, 30, resetEarly, 1),
          snapshot(3, 95, resetLate, 0.5),
        ]),
      ),
    );
    await useProviderUsageStore().refresh(true, true);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <SettingsSearchProvider>
            <UsagePane />
          </SettingsSearchProvider>
        </AppProvider>
      ),
      host,
    );

    try {
      const card = await waitFor(() => host.querySelector('[data-testid="usage-quota-claude"]'));
      expect(card?.textContent).toContain('Claude Code');
      expect(card?.textContent).toContain('5h');
      // The provider's resets_at changed between snapshots, so one reset marker is drawn.
      const reset = await waitFor(() => host.querySelector('[data-testid="usage-quota-reset"]'));
      expect(reset).not.toBeNull();
      expect(host.querySelectorAll('[data-testid="usage-quota-reset"]')).toHaveLength(1);
    } finally {
      dispose();
      host.remove();
    }
  }, 10_000);
});
