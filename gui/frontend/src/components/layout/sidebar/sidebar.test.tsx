import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { Sidebar } from './sidebar';
import { SidebarRail } from './sidebar-rail';

describe('Sidebar unified component', () => {
  test('docked mode animates width, keeps fixed inner body width, and swaps rail cleanly', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [open, setOpen] = createSignal(false);

    const dispose = render(
      () => (
        <Sidebar
          side="left"
          mode="docked"
          open={open()}
          defaultSize={300}
          railWidth={44}
          data-testid="docked-sidebar"
          rail={
            <SidebarRail
              side="left"
              expandLabel="Expand"
              collapseLabel="Collapse"
              railIcon="i-mdi-menu"
            />
          }
        >
          <p>Expanded body</p>
        </Sidebar>
      ),
      host,
    );

    try {
      const aside = host.querySelector<HTMLElement>('[data-testid="docked-sidebar"]');
      expect(aside).not.toBeNull();
      expect(aside?.style.width).toBe('44px');
      expect(aside?.className).toContain('transition-[width]');
      expect(aside?.className).toContain('motion-reduce:transition-none');
      expect(host.textContent).not.toContain('Expanded body');
      expect(host.querySelector('button[aria-label="Expand"]')).not.toBeNull();

      setOpen(true);
      expect(aside?.style.width).toBe('300px');
      expect(host.textContent).toContain('Expanded body');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('docked mode without rail collapses to 0px and hides edge border', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [open, setOpen] = createSignal(false);

    const dispose = render(
      () => (
        <Sidebar
          side="right"
          mode="docked"
          open={open()}
          defaultSize={380}
          resizable
          data-testid="right-inspector"
        >
          <p>Inspector</p>
        </Sidebar>
      ),
      host,
    );

    try {
      const aside = host.querySelector<HTMLElement>('[data-testid="right-inspector"]');
      expect(aside?.style.width).toBe('0px');
      expect(aside?.className).toContain('border-0');

      setOpen(true);
      expect(aside?.style.width).toBe('380px');
      expect(aside?.className).toContain('border-l');
      expect(aside?.querySelector('[role="separator"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('overlay mode renders portal sheet with slide classes and closes on Escape', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [open, setOpen] = createSignal(true);
    let closedCount = 0;

    const dispose = render(
      () => (
        <Sidebar
          side="right"
          mode="overlay"
          open={open()}
          onOpenChange={(next) => {
            if (!next) {
              closedCount += 1;
            }
            setOpen(next);
          }}
          modal
          defaultSize={420}
          data-testid="overlay-sidebar"
        >
          <p>Overlay content</p>
        </Sidebar>
      ),
      host,
    );

    try {
      await Promise.resolve();
      const sheet = document.body.querySelector<HTMLElement>('[data-testid="overlay-sidebar"]');
      const backdrop = document.body.querySelector<HTMLElement>(
        '[data-testid="overlay-sidebar-backdrop"]',
      );
      expect(sheet).not.toBeNull();
      expect(backdrop).not.toBeNull();
      expect(sheet?.className).toContain('surface-floating');
      expect(sheet?.className).toContain('transition-[transform,opacity]');
      expect(sheet?.className).toContain('translate-x-0');

      window.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await Promise.resolve();
      expect(closedCount).toBe(1);
      expect(document.body.querySelector('[data-testid="overlay-sidebar"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
