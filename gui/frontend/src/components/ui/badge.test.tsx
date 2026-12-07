import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { Badge, type BadgeVariant } from './badge';

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof Badge>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function badge(host: HTMLElement): HTMLElement {
  const el = host.firstElementChild;
  if (!(el instanceof HTMLElement)) {
    throw new Error('badge not rendered');
  }
  return el;
}

describe('Badge primitive', () => {
  test('renders children as an inline span with the default variant', () => {
    const { host, dispose } = mount(() => <Badge>Beta</Badge>);
    try {
      const el = badge(host);
      expect(el.tagName).toBe('SPAN');
      expect(el.textContent).toBe('Beta');
      expect(el.classList.contains('inline-flex')).toBe(true);
      expect(el.classList.contains('text-fg')).toBe(true);
      expect(el.classList.contains('bg-fg/[0.06]')).toBe(true);
    } finally {
      dispose();
    }
  });

  test.each([
    ['neutral', 'text-muted', 'ring-fg/10'],
    ['success', 'text-success', 'ring-success/20'],
    ['warning', 'text-warning', 'ring-warning/20'],
    ['danger', 'text-danger', 'ring-danger/20'],
    ['info', 'text-accent-text', 'ring-accent/20'],
    ['purple', 'text-purple', 'ring-purple/20'],
  ] as const)('%s variant applies its tone text and ring classes', (variant, text, ring) => {
    const { host, dispose } = mount(() => <Badge variant={variant as BadgeVariant}>x</Badge>);
    try {
      const el = badge(host);
      expect(el.classList.contains(text)).toBe(true);
      expect(el.classList.contains(ring)).toBe(true);
    } finally {
      dispose();
    }
  });

  test('dot renders a decorative leading dot in the text colour', () => {
    const { host, dispose } = mount(() => (
      <Badge variant="success" dot>
        Live
      </Badge>
    ));
    try {
      const dot = badge(host).firstElementChild as HTMLElement | null;
      expect(dot).not.toBeNull();
      expect(dot?.getAttribute('aria-hidden')).toBe('true');
      expect(dot?.classList.contains('bg-current')).toBe(true);
      expect(dot?.classList.contains('size-1.5')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('omits the dot when dot is not set', () => {
    const { host, dispose } = mount(() => <Badge>Plain</Badge>);
    try {
      expect(badge(host).querySelector('[aria-hidden="true"]')).toBeNull();
    } finally {
      dispose();
    }
  });

  test('merges a caller class and forwards arbitrary attributes', () => {
    const { host, dispose } = mount(() => (
      <Badge class="ml-2 text-xs" role="status" data-testid="count-badge" title="3 unread">
        3
      </Badge>
    ));
    try {
      const el = badge(host);
      expect(el.classList.contains('ml-2')).toBe(true);
      expect(el.classList.contains('inline-flex')).toBe(true);
      expect(el.getAttribute('role')).toBe('status');
      expect(el.getAttribute('data-testid')).toBe('count-badge');
      expect(el.getAttribute('title')).toBe('3 unread');
    } finally {
      dispose();
    }
  });
});
