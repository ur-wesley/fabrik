import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { Sparkline } from './sparkline';

function mount(points: readonly number[]): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <Sparkline points={points} />, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('Sparkline', () => {
  test('renders nothing with fewer than two points', () => {
    const { host, dispose } = mount([42]);
    try {
      expect(host.querySelector('svg')).toBeNull();
    } finally {
      dispose();
    }
  });

  test('renders an accessible svg polyline scaled to the 0..100 range', () => {
    const { host, dispose } = mount([0, 50, 100]);
    try {
      const svg = host.querySelector('svg');
      expect(svg?.getAttribute('role')).toBe('img');
      expect(svg?.getAttribute('aria-label')).toBe('Usage trend');
      const polyline = host.querySelector('polyline');
      expect(polyline?.getAttribute('stroke')).toBe('currentColor');
      // Width 48 and height 16: x spaced evenly, y inverted so 100 sits at the top.
      expect(polyline?.getAttribute('points')).toBe('0.00,16.00 24.00,8.00 48.00,0.00');
    } finally {
      dispose();
    }
  });

  test('ignores non-finite values and clamps out-of-range ones', () => {
    const { host, dispose } = mount([Number.NaN, -20, 150]);
    try {
      expect(host.querySelector('polyline')?.getAttribute('points')).toBe('0.00,16.00 48.00,0.00');
    } finally {
      dispose();
    }
  });
});
