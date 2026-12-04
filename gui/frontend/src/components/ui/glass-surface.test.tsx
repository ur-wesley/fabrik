import { Popover as PopoverPrimitive } from '@kobalte/core/popover';
import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { GlassSurface, glassSurfaceClass } from './glass-surface';

describe('GlassSurface base component', () => {
  test('renders div with surface-floating and rounded-floating by default', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <GlassSurface data-testid="glass">Hello</GlassSurface>, host);

    try {
      const el = host.querySelector<HTMLElement>('[data-testid="glass"]');
      expect(el).not.toBeNull();
      expect(el?.tagName).toBe('DIV');
      const tokens = (el?.className ?? '').split(/\s+/);
      expect(tokens).toContain('surface-floating');
      expect(tokens).toContain('rounded-floating');
      expect(el?.textContent).toBe('Hello');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('applies dialog variant, custom tag, custom radius, ref, and ARIA attributes', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let captured: HTMLElement | undefined;

    const dispose = render(
      () => (
        <GlassSurface
          tag="aside"
          variant="dialog"
          radius="pill"
          aria-label="Floating sheet"
          data-custom="yes"
          class="p-4"
          ref={(el) => {
            captured = el;
          }}
        >
          Body
        </GlassSurface>
      ),
      host,
    );

    try {
      expect(captured).toBeDefined();
      expect(captured?.tagName).toBe('ASIDE');
      expect(captured?.getAttribute('aria-label')).toBe('Floating sheet');
      expect(captured?.getAttribute('data-custom')).toBe('yes');
      const tokens = (captured?.className ?? '').split(/\s+/);
      expect(tokens).toContain('surface-dialog');
      expect(tokens).toContain('rounded-pill');
      expect(tokens).toContain('p-4');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('composes cleanly with Kobalte Polymorphic as={GlassSurface}', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <PopoverPrimitive open>
          <PopoverPrimitive.Trigger>Open</PopoverPrimitive.Trigger>
          <PopoverPrimitive.Portal>
            <PopoverPrimitive.Content as={GlassSurface} data-testid="kb-glass" class="p-3">
              Popover body
            </PopoverPrimitive.Content>
          </PopoverPrimitive.Portal>
        </PopoverPrimitive>
      ),
      host,
    );

    try {
      const panel = document.body.querySelector<HTMLElement>('[data-testid="kb-glass"]');
      expect(panel).not.toBeNull();
      expect(panel?.getAttribute('role')).toBe('dialog');
      const tokens = (panel?.className ?? '').split(/\s+/);
      expect(tokens).toContain('surface-floating');
      expect(tokens).toContain('rounded-floating');
      expect(tokens).toContain('p-3');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('glassSurfaceClass builds variant and radius classes consistently', () => {
    expect(glassSurfaceClass().split(/\s+/)).toEqual(['surface-floating', 'rounded-floating']);
    expect(glassSurfaceClass({ variant: 'dialog' }).split(/\s+/)).toEqual([
      'surface-dialog',
      'rounded-dialog',
    ]);
    expect(glassSurfaceClass({ radius: 'card', class: 'p-2' }).split(/\s+/)).toEqual([
      'surface-floating',
      'rounded-card',
      'p-2',
    ]);
  });
});
