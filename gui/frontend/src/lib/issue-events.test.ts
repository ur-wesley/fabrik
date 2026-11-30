import { afterEach, beforeEach, describe, expect, test } from 'bun:test';
import { FABRIK_ISSUES_CHANGED, notifyIssuesChanged } from './issue-events';

interface MutableGlobals {
  window?: unknown;
}

const globals = globalThis as unknown as MutableGlobals;
const originalWindow = globals.window;

beforeEach(() => {
  globals.window = {
    dispatchEvent(event: Event): boolean {
      const target = globals.window as {
        dispatchEvent: (event: Event) => boolean;
        listeners?: Map<string, Set<(event: Event) => void>>;
      };
      const map = target.listeners ?? new Map<string, Set<(event: Event) => void>>();
      target.listeners = map;
      for (const fn of map.get(event.type) ?? []) {
        fn(event);
      }
      return true;
    },
    addEventListener(type: string, fn: (event: Event) => void): void {
      const target = globals.window as {
        listeners?: Map<string, Set<(event: Event) => void>>;
      };
      const map = target.listeners ?? new Map<string, Set<(event: Event) => void>>();
      target.listeners = map;
      const set = map.get(type) ?? new Set<(event: Event) => void>();
      set.add(fn);
      map.set(type, set);
    },
    removeEventListener(type: string, fn: (event: Event) => void): void {
      const target = globals.window as {
        listeners?: Map<string, Set<(event: Event) => void>>;
      };
      target.listeners?.get(type)?.delete(fn);
    },
  };
});

afterEach(() => {
  if (originalWindow === undefined) {
    delete globals.window;
  } else {
    globals.window = originalWindow;
  }
});

describe('issue-events', () => {
  test('notifyIssuesChanged dispatches repo-scoped event', () => {
    let detail = '';
    const handler = (event: Event): void => {
      detail = (event as CustomEvent<string>).detail;
    };
    window.addEventListener(FABRIK_ISSUES_CHANGED, handler);
    notifyIssuesChanged('/repo/path');
    window.removeEventListener(FABRIK_ISSUES_CHANGED, handler);
    expect(detail).toBe('/repo/path');
  });

  test('notifyIssuesChanged skips empty repo', () => {
    let fired = false;
    const handler = (): void => {
      fired = true;
    };
    window.addEventListener(FABRIK_ISSUES_CHANGED, handler);
    notifyIssuesChanged('   ');
    window.removeEventListener(FABRIK_ISSUES_CHANGED, handler);
    expect(fired).toBe(false);
  });
});
