import { describe, expect, test } from 'bun:test';
import { createTooltipCoordinator, type TooltipTimerApi } from './tooltip-timing';

interface ScheduledTask {
  readonly id: number;
  readonly runAt: number;
  readonly fn: () => void;
  cancelled: boolean;
}

class FakeClock {
  now = 0;
  private nextId = 1;
  private readonly tasks: ScheduledTask[] = [];

  readonly timer: TooltipTimerApi = {
    setTimeout: (fn, ms) => {
      const id = this.nextId++;
      this.tasks.push({ id, runAt: this.now + ms, fn, cancelled: false });
      return id as unknown as ReturnType<typeof setTimeout>;
    },
    clearTimeout: (handle) => {
      const targetId = handle as unknown as number;
      const task = this.tasks.find((item) => item.id === targetId);
      if (task !== undefined) {
        task.cancelled = true;
      }
    },
  };

  advance(ms: number): void {
    const target = this.now + ms;
    for (;;) {
      const next = this.tasks
        .filter((item) => !item.cancelled && item.runAt <= target)
        .toSorted((a, b) => a.runAt - b.runAt || a.id - b.id)[0];
      if (next === undefined) {
        break;
      }
      next.cancelled = true;
      this.now = next.runAt;
      next.fn();
    }
    this.now = target;
  }
}

describe('createTooltipCoordinator (Linear-style warm-up & cool-down)', () => {
  test('first cold hover waits openDelayMs; leaving early cancels and stays cold', () => {
    const clock = new FakeClock();
    const coordinator = createTooltipCoordinator({
      openDelayMs: 400,
      cooldownMs: 500,
      timer: clock.timer,
    });
    const events: string[] = [];

    coordinator.hoverEnter('a', {
      onOpen: () => {
        events.push('open:a');
        return true;
      },
      onClose: () => events.push('close:a'),
    });

    clock.advance(250);
    expect(events).toEqual([]);
    expect(coordinator.state()).toBe('cold');

    coordinator.cancelPending('a');
    clock.advance(500);
    expect(events).toEqual([]);
    expect(coordinator.state()).toBe('cold');

    coordinator.hoverEnter('a', {
      onOpen: () => {
        events.push('open:a');
        return true;
      },
      onClose: () => events.push('close:a'),
    });
    clock.advance(399);
    expect(events).toEqual([]);
    clock.advance(1);
    expect(events).toEqual(['open:a']);
    expect(coordinator.state()).toBe('active');
    expect(coordinator.activeId()).toBe('a');
  });

  test('hovering a second tooltip while active or within cooldown opens instantly (0ms)', () => {
    const clock = new FakeClock();
    const coordinator = createTooltipCoordinator({
      openDelayMs: 400,
      cooldownMs: 500,
      timer: clock.timer,
    });
    const events: string[] = [];

    const entry = (id: string) => ({
      onOpen: () => {
        events.push(`open:${id}`);
        return true;
      },
      onClose: () => events.push(`close:${id}`),
    });

    // Cold hover on A -> opens at 400ms.
    coordinator.hoverEnter('a', entry('a'));
    clock.advance(400);
    expect(events).toEqual(['open:a']);

    // Direct sweep from A to B while A is active -> instant switch at 0ms.
    coordinator.hoverEnter('b', entry('b'));
    expect(events).toEqual(['open:a', 'close:a', 'open:b']);
    expect(coordinator.activeId()).toBe('b');

    // Leave B -> closes immediately and enters warm cooldown.
    coordinator.hide('b');
    expect(events).toEqual(['open:a', 'close:a', 'open:b', 'close:b']);
    expect(coordinator.state()).toBe('warm');

    // Hover C within 500ms cooldown (at 350ms) -> opens at 0ms.
    clock.advance(350);
    coordinator.hoverEnter('c', entry('c'));
    expect(events).toEqual(['open:a', 'close:a', 'open:b', 'close:b', 'open:c']);
    expect(coordinator.state()).toBe('active');
    expect(coordinator.activeId()).toBe('c');
  });

  test('cooldown resets to cold after cooldownMs so the initial delay returns', () => {
    const clock = new FakeClock();
    const coordinator = createTooltipCoordinator({
      openDelayMs: 400,
      cooldownMs: 500,
      timer: clock.timer,
    });
    const events: string[] = [];

    const entry = (id: string) => ({
      onOpen: () => {
        events.push(`open:${id}`);
        return true;
      },
      onClose: () => events.push(`close:${id}`),
    });

    coordinator.hoverEnter('a', entry('a'));
    clock.advance(400);
    coordinator.hide('a');
    expect(coordinator.state()).toBe('warm');

    // Wait past 500ms cooldown -> resets to cold.
    clock.advance(500);
    expect(coordinator.state()).toBe('cold');

    // Next hover waits the full 400ms again.
    coordinator.hoverEnter('b', entry('b'));
    clock.advance(399);
    expect(events).toEqual(['open:a', 'close:a']);
    clock.advance(1);
    expect(events).toEqual(['open:a', 'close:a', 'open:b']);
  });

  test('rapid A -> B -> C sweep clears prior cooldown timers and ignores declined gated tooltips', () => {
    const clock = new FakeClock();
    const coordinator = createTooltipCoordinator({
      openDelayMs: 400,
      cooldownMs: 500,
      timer: clock.timer,
    });
    const events: string[] = [];

    const openable = (id: string) => ({
      onOpen: () => {
        events.push(`open:${id}`);
        return true;
      },
      onClose: () => events.push(`close:${id}`),
    });

    coordinator.hoverEnter('a', openable('a'));
    clock.advance(400);
    coordinator.hide('a');

    // At +300ms, enter and leave B quickly (within A's 500ms window).
    clock.advance(300);
    coordinator.hoverEnter('b', openable('b'));
    expect(events).toEqual(['open:a', 'close:a', 'open:b']);
    coordinator.hide('b');

    // At +300ms after B closed (600ms since A closed), cooldown from B must still be warm.
    clock.advance(300);
    expect(coordinator.state()).toBe('warm');

    // Brushing over a declined/untruncated tooltip must not break warm state.
    coordinator.hoverEnter('gated', {
      onOpen: () => false,
      onClose: () => events.push('close:gated'),
    });
    coordinator.cancelPending('gated');
    expect(coordinator.state()).toBe('warm');

    coordinator.hoverEnter('c', openable('c'));
    expect(events).toEqual(['open:a', 'close:a', 'open:b', 'close:b', 'open:c']);
  });

  test('focusOpen opens immediately even when cold and unregister cleans active state', () => {
    const clock = new FakeClock();
    const coordinator = createTooltipCoordinator({
      openDelayMs: 400,
      cooldownMs: 500,
      timer: clock.timer,
    });
    const events: string[] = [];

    coordinator.focusOpen('a', {
      onOpen: () => {
        events.push('open:a');
        return true;
      },
      onClose: () => events.push('close:a'),
    });
    expect(events).toEqual(['open:a']);
    expect(coordinator.state()).toBe('active');

    coordinator.unregister('a');
    expect(coordinator.activeId()).toBeUndefined();
    expect(coordinator.state()).toBe('warm');

    clock.advance(500);
    expect(coordinator.state()).toBe('cold');
  });
});
