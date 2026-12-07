import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasQuotaSnapshot, CanvasQuotaWindow } from '../../types/canvas';
import { UsageQuotaBar } from './usage-quota-bar';

const MIN = 60_000;
const HOUR = 60 * MIN;
const FIVE_HOURS_S = 5 * 3600;

function iso(offsetMs: number): string {
  return new Date(Date.now() + offsetMs).toISOString();
}

function mount(props: Parameters<typeof UsageQuotaBar>[0]): {
  host: HTMLDivElement;
  text: () => string;
  dispose: () => void;
} {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <UsageQuotaBar {...props} />, host);
  return {
    host,
    text: () => host.textContent ?? '',
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

/** Tooltip text of the row. The row is the only element with a title attribute. */
function rowTitle(host: HTMLElement): string {
  return host.querySelector('[title]')?.getAttribute('title') ?? '';
}

function timeWindow(overrides: Partial<CanvasQuotaWindow> = {}): CanvasQuotaWindow {
  return {
    label: '5h',
    percent_left: 40,
    resets_at: iso(HOUR + 30_000),
    window_seconds: FIVE_HOURS_S,
    ...overrides,
  };
}

function snap(
  id: number,
  minutesFromNow: number,
  percentLeft: number,
  resetsAt: string,
): CanvasQuotaSnapshot {
  return {
    id,
    provider_id: 'anthropic',
    window_label: '5h',
    percent_left: percentLeft,
    resets_at: resetsAt,
    window_seconds: FIVE_HOURS_S,
    captured_at: iso(minutesFromNow * MIN),
  };
}

describe('UsageQuotaBar', () => {
  test('shows percent left and the live countdown on the meta line', () => {
    const { text, dispose } = mount({
      window: timeWindow({ percent_left: 40, resets_at: iso(HOUR + 30_000) }),
    });
    try {
      expect(text()).toContain('40% left');
      expect(text()).toContain('Resets in 1h');
    } finally {
      dispose();
    }
  });

  test('keeps the bar in step with the number: fill is the remaining percent', () => {
    const { host, dispose } = mount({ window: timeWindow({ percent_left: 40 }) });
    try {
      const bar = host.querySelector('[role="progressbar"]');
      expect(bar?.getAttribute('aria-valuenow')).toBe('40');
      expect(bar?.getAttribute('aria-valuetext')).toBe('40% left');
    } finally {
      dispose();
    }
  });

  test('shows no status note and no pace wording when on track or under pace', () => {
    // Resets in 3h 54m: about 22% elapsed, 20% used, so on track.
    const { host, text, dispose } = mount({
      window: timeWindow({ percent_left: 80, resets_at: iso(3 * HOUR + 54 * MIN + 30_000) }),
    });
    try {
      expect(text()).toContain('Resets in 3h 54m');
      expect(text()).not.toContain('Fast pace');
      expect(text()).not.toContain('Runs out');
      expect(text()).not.toContain('Last known');
      expect(rowTitle(host)).toContain('On track');
    } finally {
      dispose();
    }
  });

  test('shows "Fast pace" when usage runs ahead of the window, with the exact gap in the tooltip', () => {
    // Resets in 4h: 20% elapsed, 60% used, so 40 points ahead.
    const { host, text, dispose } = mount({
      window: timeWindow({ percent_left: 40, resets_at: iso(4 * HOUR + 30_000) }),
    });
    try {
      expect(text()).toContain('Fast pace');
      expect(rowTitle(host)).toContain('40% ahead of pace');
    } finally {
      dispose();
    }
  });

  test('renders the pace tick at the remaining share the window would have if on pace', () => {
    // 1h left of a 5h window: 80% elapsed, so the tick sits at 20% remaining.
    const { host, dispose } = mount({ window: timeWindow({ resets_at: iso(HOUR + 30_000) }) });
    try {
      const marker = host.querySelector('span[aria-hidden="true"][style]') as HTMLElement | null;
      expect(marker).not.toBeNull();
      expect(Number.parseFloat(marker?.style.left ?? '')).toBeCloseTo(20, 0);
    } finally {
      dispose();
    }
  });

  test('projects exhaustion before reset from the cycle burn rate as a relative duration', () => {
    const resetsAt = iso(4 * HOUR);
    // Used 50% at now, rising 10 points per 30 minutes: 20 per hour, 2.5h to exhaust.
    const history = [snap(1, -30, 60, resetsAt), snap(2, 0, 50, resetsAt)];
    const { host, text, dispose } = mount({
      window: timeWindow({ percent_left: 50, resets_at: resetsAt }),
      history,
    });
    try {
      expect(text()).toMatch(/Runs out in ~2h \d+m/);
      expect(text()).not.toContain('(before reset)');
      expect(rowTitle(host)).toContain('Runs out ~');
    } finally {
      dispose();
    }
  });

  test('skips pace and projection for stale windows and shows "Last known"', () => {
    const resetsAt = iso(4 * HOUR);
    const history = [snap(1, -30, 60, resetsAt), snap(2, 0, 50, resetsAt)];
    const { host, text, dispose } = mount({
      window: timeWindow({ percent_left: 50, resets_at: resetsAt }),
      history,
      stale: true,
    });
    try {
      expect(text()).toContain('Resets in');
      expect(text()).toContain('Last known');
      expect(text()).not.toContain('Fast pace');
      expect(text()).not.toContain('Runs out');
      expect(rowTitle(host)).not.toContain('ahead of pace');
      expect(rowTitle(host)).not.toContain('Runs out');
    } finally {
      dispose();
    }
  });

  test('skips pace and projection when the session expired and shows "Last known"', () => {
    const { text, dispose } = mount({
      window: timeWindow({ resets_at: iso(HOUR + 30_000) }),
      authExpired: true,
    });
    try {
      expect(text()).toContain('Resets in');
      expect(text()).toContain('Last known');
      expect(text()).not.toContain('under pace');
    } finally {
      dispose();
    }
  });

  test('puts last cycle usage in the row tooltip, not in the visible text', () => {
    const current = iso(HOUR + 30_000);
    const previous = iso(-2 * HOUR);
    const history = [snap(1, -180, 13, previous), snap(2, 0, 60, current)];
    const { host, text, dispose } = mount({
      window: timeWindow({ percent_left: 60, resets_at: current }),
      history,
    });
    try {
      expect(rowTitle(host)).toContain('Last cycle: 87% used');
      expect(text()).not.toContain('Last cycle');
    } finally {
      dispose();
    }
  });

  test('renders no sparkline in time-window rows', () => {
    const current = iso(HOUR + 30_000);
    const { host, dispose } = mount({
      window: timeWindow({ percent_left: 60, resets_at: current }),
      history: [snap(1, -20, 70, current), snap(2, 0, 60, current)],
    });
    try {
      expect(host.querySelector('svg')).toBeNull();
    } finally {
      dispose();
    }
  });

  test('windows without window_seconds keep the single-row layout with a % left number', () => {
    const { host, text, dispose } = mount({
      window: { label: 'Premium requests', percent_left: 72, resets_at: iso(2 * HOUR) },
      history: [],
    });
    try {
      expect(text()).toContain('Premium requests');
      expect(text()).toContain('72% left');
      expect(host.querySelector('[role="progressbar"]')?.getAttribute('aria-valuenow')).toBe('72');
      expect(host.querySelector('svg')).toBeNull();
    } finally {
      dispose();
    }
  });

  test('omits the meta countdown when resets_at is missing', () => {
    const { text, dispose } = mount({ window: timeWindow({ resets_at: undefined }) });
    try {
      expect(text()).toContain('40% left');
      expect(text()).not.toContain('Resets in');
    } finally {
      dispose();
    }
  });
});
