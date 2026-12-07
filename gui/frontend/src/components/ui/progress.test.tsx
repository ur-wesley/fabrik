import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { Progress } from './progress';

describe('themed progress primitive', () => {
  test('determinate progress exposes value bounds and themed bar', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <Progress value={25} max={100} tone="success" size="sm" aria-label="Upload" />,
      host,
    );
    try {
      const bar = host.querySelector('[role="progressbar"]');
      expect(bar?.getAttribute('aria-valuenow')).toBe('25');
      expect(bar?.getAttribute('aria-valuemax')).toBe('100');
      for (const token of ['rounded-pill', 'bg-panel']) {
        expect(bar?.className.split(/\s+/)).toContain(token);
      }
      const fill = bar?.firstElementChild;
      expect(fill?.className.split(/\s+/)).toContain('bg-success');
      expect(fill?.className.split(/\s+/)).toContain('transition-[width]');
      expect((fill as HTMLElement | null)?.style.width).toBe('25%');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('indeterminate progress pulses and clamps out-of-range values', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <Progress value={240} max={100} indeterminate tone="accent" size="xs" />,
      host,
    );
    try {
      const bar = host.querySelector('[role="progressbar"]');
      expect(bar?.hasAttribute('aria-valuenow')).toBe(false);
      const fill = bar?.firstElementChild;
      expect(fill?.className.split(/\s+/)).toContain('animate-pulse');
      expect(fill?.className.split(/\s+/)).toContain('motion-reduce:animate-none');
      expect(fill?.className.split(/\s+/)).toContain('bg-accent');
    } finally {
      dispose();
      host.remove();
    }
  });
});
