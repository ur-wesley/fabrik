import { describe, expect, test } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import { createSidebarPresence } from './use-sidebar-presence';

const noop = (): void => undefined;

describe('createSidebarPresence', () => {
  test('starts open or closed without entrance animation on mount', () => {
    createRoot((dispose) => {
      const [open] = createSignal(true);
      const res = createSidebarPresence({ open, element: () => undefined });
      expect(res.phase()).toBe('open');
      expect(res.mounted()).toBe(true);
      expect(res.expandedVisual()).toBe(true);
      dispose();
    });

    createRoot((dispose) => {
      const [open] = createSignal(false);
      const res = createSidebarPresence({ open, element: () => undefined });
      expect(res.phase()).toBe('closed');
      expect(res.mounted()).toBe(false);
      expect(res.expandedVisual()).toBe(false);
      dispose();
    });
  });

  test('transitions through entering -> open and closing -> transitionend -> closed when CSS duration is active', async () => {
    const el = document.createElement('div');
    el.style.transitionDuration = '200ms';
    document.body.appendChild(el);

    let disposeFn: () => void = noop;
    try {
      const result = createRoot((dispose) => {
        disposeFn = dispose;
        const [open, setOpen] = createSignal(false);
        const presence = createSidebarPresence({ open, element: () => el, durationMs: 200 });
        return { setOpen, presence };
      });

      expect(result.presence.phase()).toBe('closed');

      result.setOpen(true);
      expect(result.presence.phase()).toBe('entering');
      expect(result.presence.mounted()).toBe(true);
      expect(result.presence.expandedVisual()).toBe(false);

      await new Promise((resolve) => setTimeout(resolve, 25));
      expect(result.presence.phase()).toBe('open');
      expect(result.presence.expandedVisual()).toBe(true);

      result.setOpen(false);
      expect(result.presence.phase()).toBe('closing');
      expect(result.presence.mounted()).toBe(true);
      expect(result.presence.expandedVisual()).toBe(false);

      el.dispatchEvent(new window.Event('transitionend', { bubbles: false }));
      expect(result.presence.phase()).toBe('closed');
      expect(result.presence.mounted()).toBe(false);
    } finally {
      disposeFn();
      el.remove();
    }
  });

  test('settles immediately when transition duration is 0s or animate is false', () => {
    const el = document.createElement('div');
    document.body.appendChild(el);

    let disposeFn: () => void = noop;
    try {
      const result = createRoot((dispose) => {
        disposeFn = dispose;
        const [open, setOpen] = createSignal(true);
        const presence = createSidebarPresence({
          open,
          element: () => el,
          animate: () => false,
        });
        return { setOpen, presence };
      });

      expect(result.presence.phase()).toBe('open');
      result.setOpen(false);
      expect(result.presence.phase()).toBe('closed');
      expect(result.presence.mounted()).toBe(false);

      result.setOpen(true);
      expect(result.presence.phase()).toBe('open');
      expect(result.presence.mounted()).toBe(true);
    } finally {
      disposeFn();
      el.remove();
    }
  });
});
