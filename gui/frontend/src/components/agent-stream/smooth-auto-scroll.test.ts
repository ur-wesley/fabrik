import { describe, expect, test } from 'bun:test';
import { createSmoothScrollController } from './smooth-auto-scroll';

interface FakeScrollBox {
  scrollTop: number;
  scrollHeight: number;
  clientHeight: number;
  clientWidth: number;
}

function makeScrollBox(initial: Partial<FakeScrollBox> = {}): FakeScrollBox {
  return {
    scrollTop: initial.scrollTop ?? 0,
    scrollHeight: initial.scrollHeight ?? 1000,
    clientHeight: initial.clientHeight ?? 400,
    clientWidth: initial.clientWidth ?? 600,
  };
}

function withRafQueue(run: (flushNextFrame: (timeMs: number) => void) => void): void {
  const origRaf = window.requestAnimationFrame;
  const origCancel = window.cancelAnimationFrame;
  let nextId = 1;
  const callbacks = new Map<number, FrameRequestCallback>();

  window.requestAnimationFrame = (cb: FrameRequestCallback): number => {
    const id = nextId;
    nextId += 1;
    callbacks.set(id, cb);
    return id;
  };
  window.cancelAnimationFrame = (id: number): void => {
    callbacks.delete(id);
  };

  try {
    run((timeMs: number) => {
      const pending = [...callbacks.entries()];
      callbacks.clear();
      for (const [, cb] of pending) {
        cb(timeMs);
      }
    });
  } finally {
    window.requestAnimationFrame = origRaf;
    window.cancelAnimationFrame = origCancel;
  }
}

describe('createSmoothScrollController', () => {
  test('glides smoothly toward bottom across multiple animation frames instead of instant teleport', () => {
    withRafQueue((flushFrame) => {
      const box = makeScrollBox({ scrollTop: 300, scrollHeight: 1000, clientHeight: 400 });
      const controller = createSmoothScrollController({
        getElement: () => box as unknown as HTMLElement,
      });

      controller.smoothFollowToBottom();
      // Should not teleport synchronously before rAF runs.
      expect(box.scrollTop).toBe(300);

      flushFrame(16);
      const afterFirst = box.scrollTop;
      expect(afterFirst).toBeGreaterThan(300);
      expect(afterFirst).toBeLessThan(600);

      // Subsequent frames continue easing toward maxScrollTop (600) and settle cleanly.
      for (let t = 32; t <= 800; t += 16) {
        flushFrame(t);
      }
      expect(box.scrollTop).toBe(600);
      controller.dispose();
    });
  });

  test('cancels active glide and unpins immediately on upward wheel without re-pinning near bottom', () => {
    withRafQueue((flushFrame) => {
      const box = makeScrollBox({ scrollTop: 580, scrollHeight: 1000, clientHeight: 400 });
      const pins: boolean[] = [];
      const controller = createSmoothScrollController({
        getElement: () => box as unknown as HTMLElement,
        onPinChange: (pinned) => pins.push(pinned),
      });

      controller.smoothFollowToBottom();
      flushFrame(16);
      expect(controller.isPinned()).toBe(true);

      // User scrolls up slightly while still within 48px of bottom.
      controller.handleWheel({ deltaY: -24 } as WheelEvent);
      expect(controller.isPinned()).toBe(false);
      expect(pins.at(-1)).toBe(false);

      const pausedScrollTop = box.scrollTop - 12;
      box.scrollTop = pausedScrollTop;
      controller.handleScroll();
      expect(controller.isPinned()).toBe(false);

      // New streaming content arrives; controller must not yank user back to bottom.
      box.scrollHeight = 1200;
      controller.smoothFollowToBottom();
      flushFrame(32);
      expect(box.scrollTop).toBe(pausedScrollTop);
      expect(controller.hasContentBelow()).toBe(true);

      controller.dispose();
    });
  });

  test('snaps immediately on snapToBottom and smoothly glides when Jump to bottom is clicked', () => {
    withRafQueue((flushFrame) => {
      const box = makeScrollBox({ scrollTop: 100, scrollHeight: 1000, clientHeight: 400 });
      const controller = createSmoothScrollController({
        getElement: () => box as unknown as HTMLElement,
      });

      controller.markUnpinned();
      expect(controller.isPinned()).toBe(false);

      controller.scrollToBottomSmooth();
      expect(controller.isPinned()).toBe(true);
      expect(box.scrollTop).toBe(100);
      flushFrame(16);
      expect(box.scrollTop).toBeGreaterThan(100);
      expect(box.scrollTop).toBeLessThan(600);

      controller.snapToBottom();
      expect(box.scrollTop).toBe(600);
      controller.dispose();
    });
  });

  test('re-pins only when user scrolls down back near bottom', () => {
    const box = makeScrollBox({ scrollTop: 500, scrollHeight: 1000, clientHeight: 400 });
    const controller = createSmoothScrollController({
      getElement: () => box as unknown as HTMLElement,
    });

    controller.markUnpinned();
    // Moving up inside the 48px band must stay unpinned.
    box.scrollTop = 570;
    controller.handleScroll();
    box.scrollTop = 560;
    controller.handleScroll();
    expect(controller.isPinned()).toBe(false);

    // Moving down into the 48px band re-pins.
    box.scrollTop = 585;
    controller.handleScroll();
    expect(controller.isPinned()).toBe(true);
    controller.dispose();
  });
});
