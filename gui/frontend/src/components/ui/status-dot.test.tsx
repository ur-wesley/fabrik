import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { StatusDot } from './status-dot';

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof StatusDot>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function dot(host: HTMLElement): HTMLElement {
  const el = host.firstElementChild;
  if (!(el instanceof HTMLElement)) {
    throw new Error('status dot not rendered');
  }
  return el;
}

describe('StatusDot primitive', () => {
  test('a decorative dot is hidden from assistive tech and has no role', () => {
    const { host, dispose } = mount(() => <StatusDot tone="success" />);
    try {
      const el = dot(host);
      expect(el.getAttribute('aria-hidden')).toBe('true');
      expect(el.hasAttribute('role')).toBe(false);
      expect(el.hasAttribute('aria-label')).toBe(false);
      expect(el.classList.contains('size-2')).toBe(true);
      expect(el.classList.contains('rounded-pill')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('a labelled dot is exposed as an img with the accessible name', () => {
    const { host, dispose } = mount(() => <StatusDot tone="danger" label="Offline" />);
    try {
      const el = dot(host);
      expect(el.getAttribute('role')).toBe('img');
      expect(el.getAttribute('aria-label')).toBe('Offline');
      expect(el.hasAttribute('aria-hidden')).toBe(false);
    } finally {
      dispose();
    }
  });

  test.each([
    ['success', 'bg-success'],
    ['warning', 'bg-warning'],
    ['danger', 'bg-danger'],
    ['neutral', 'bg-muted'],
    ['accent', 'bg-accent'],
  ] as const)('tone %s maps to %s', (tone, cls) => {
    const { host, dispose } = mount(() => <StatusDot tone={tone} />);
    try {
      expect(dot(host).classList.contains(cls)).toBe(true);
    } finally {
      dispose();
    }
  });

  test('pulse adds the animation with a reduced-motion opt-out', () => {
    const { host, dispose } = mount(() => <StatusDot tone="info" pulse />);
    try {
      const el = dot(host);
      expect(el.classList.contains('animate-pulse')).toBe(true);
      expect(el.classList.contains('motion-reduce:animate-none')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('no animation class without pulse', () => {
    const { host, dispose } = mount(() => <StatusDot tone="info" />);
    try {
      expect(dot(host).classList.contains('animate-pulse')).toBe(false);
    } finally {
      dispose();
    }
  });

  test('forwards data-testid and merges a caller class', () => {
    const { host, dispose } = mount(() => (
      <StatusDot tone="purple" data-testid="run-dot" class="ml-2" />
    ));
    try {
      const el = dot(host);
      expect(el.getAttribute('data-testid')).toBe('run-dot');
      expect(el.classList.contains('ml-2')).toBe(true);
      expect(el.classList.contains('bg-purple')).toBe(true);
    } finally {
      dispose();
    }
  });
});
