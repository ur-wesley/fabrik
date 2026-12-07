import { describe, expect, it } from 'bun:test';
import { render } from 'solid-js/web';
import type { UsageAndErrorAnalytics } from '../../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { UsageErrorsTab } from './usage-errors-tab';

const ANALYTICS: UsageAndErrorAnalytics = {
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
  by_agent: [{ agent_id: 'builder', tokens_in: 800, tokens_out: 150, cost_usd: 0.08, events: 7 }],
  by_squad: [],
  errors: {
    daily_by_class: [
      { day: '2026-12-07', class: 'timeout', count: 1 },
      { day: '2026-12-07', class: 'provider', count: 2 },
    ],
    mix_by_class: [
      { key: 'timeout', count: 1 },
      { key: 'provider', count: 2 },
    ],
    mix_by_code: [{ key: 'agent_error.agent_timeout', count: 1 }],
    by_agent: [{ key: 'builder', count: 3 }],
    by_squad: [{ key: 'delivery-squad', count: 2 }],
  },
};

function renderTab(analytics: UsageAndErrorAnalytics | null) {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <UsageErrorsTab analytics={analytics} />, host);
  return { host, dispose };
}

describe('UsageErrorsTab', () => {
  it('renders KPI tiles, daily stacked errors, mix, and ranked breakdowns', () => {
    const { host, dispose } = renderTab(ANALYTICS);
    try {
      const root = host.querySelector('[data-testid="usage-errors"]');
      expect(root).not.toBeNull();
      expect(root?.textContent).toContain('Failed runs');
      expect(root?.textContent).toContain('Failure rate');
      expect(root?.textContent).toContain('Agents affected');
      expect(root?.textContent).toContain('Daily errors by class');
      expect(root?.textContent).toContain('Failure mix');
      expect(root?.textContent).toContain('Errors by agent');
      expect(root?.textContent).toContain('Errors by squad');
      expect(root?.textContent).toContain('delivery-squad');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('toggles between failure classes and raw codes', () => {
    const { host, dispose } = renderTab(ANALYTICS);
    try {
      const toggle = [...host.querySelectorAll('button')].find((button) =>
        button.textContent?.includes('Show raw codes'),
      );
      expect(toggle).not.toBeUndefined();
      toggle?.click();
      expect(host.textContent).toContain('agent_error.agent_timeout');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('shows an empty state without analytics', () => {
    const { host, dispose } = renderTab(null);
    try {
      expect(host.textContent).toContain('No error analytics yet');
    } finally {
      dispose();
      host.remove();
    }
  });
});
