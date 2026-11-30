import { afterEach, describe, expect, test } from 'bun:test';
import {
  callBackend,
  isMockData,
  isWailsRuntime,
  onWailsRuntimeReady,
  WAILS_RUNTIME_CONFIG_READY_EVENT,
} from './api';

interface MutableGlobals {
  window?: unknown;
  navigator?: unknown;
}

const globals = globalThis as unknown as MutableGlobals;
const originalWindow = globals.window;
const originalNavigator = globals.navigator;

function installFakeGlobals(win: Record<string, unknown>, userAgent: string): void {
  globals.window = win;
  globals.navigator = { userAgent };
}

afterEach(() => {
  if (originalWindow === undefined) {
    delete globals.window;
  } else {
    globals.window = originalWindow;
  }
  if (originalNavigator === undefined) {
    delete globals.navigator;
  } else {
    globals.navigator = originalNavigator;
  }
});

describe('isWailsRuntime', () => {
  test('returns false in a plain browser without native bridge or environment', () => {
    installFakeGlobals({ _wails: {} }, 'Mozilla/5.0 Chrome/130.0.0.0 Safari/537.36');
    expect(isWailsRuntime()).toBe(false);
  });

  test('returns true in WebView2 before _wails.environment is injected', () => {
    installFakeGlobals(
      {
        _wails: {},
        chrome: { webview: { postMessage: () => {} } },
      },
      'Mozilla/5.0 Edg/130.0.0.0',
    );
    expect(isWailsRuntime()).toBe(true);
  });

  test('returns true when _wails.environment is present', () => {
    installFakeGlobals({ _wails: { environment: { OS: 'windows' } } }, 'Mozilla/5.0');
    expect(isWailsRuntime()).toBe(true);
  });

  test('returns true when userAgent contains wails', () => {
    installFakeGlobals({}, 'Mozilla/5.0 wails.io');
    expect(isWailsRuntime()).toBe(true);
  });
});

describe('onWailsRuntimeReady', () => {
  test('fires listener on runtime-config-ready and unsubscribes cleanly', () => {
    const target = new EventTarget();
    const fakeWindow = {
      addEventListener: target.addEventListener.bind(target),
      removeEventListener: target.removeEventListener.bind(target),
      dispatchEvent: target.dispatchEvent.bind(target),
    };
    installFakeGlobals(fakeWindow, 'Mozilla/5.0');

    let calls = 0;
    const unsubscribe = onWailsRuntimeReady(() => {
      calls += 1;
    });

    target.dispatchEvent(new Event(WAILS_RUNTIME_CONFIG_READY_EVENT));
    expect(calls).toBe(1);

    unsubscribe();
    target.dispatchEvent(new Event(WAILS_RUNTIME_CONFIG_READY_EVENT));
    expect(calls).toBe(1);
  });
});

describe('callBackend', () => {
  test('returns null cleanly for nullable Go pointer returns without throwing', async () => {
    const result = await callBackend<{ id: string } | null>(
      () => Promise.resolve(null),
      'CanvasGetDecision',
    );
    expect(result).toBeNull();
    expect(isMockData()).toBe(false);
  });

  test('returns undefined cleanly for void Go methods without throwing', async () => {
    const result = await callBackend<void>(() => Promise.resolve(undefined), 'ClaimIssue');
    expect(result).toBeUndefined();
    expect(isMockData()).toBe(false);
  });

  test('surfaces RuntimeError directly instead of hitting mock or dead routes', async () => {
    installFakeGlobals({ _wails: { environment: { OS: 'windows' } } }, 'Mozilla/5.0');
    const err = new Error('sqlite busy');
    err.name = 'RuntimeError';
    let caught: unknown;
    try {
      await callBackend(() => Promise.reject(err), 'ClaimIssue');
    } catch (thrown) {
      caught = thrown;
    }
    expect(caught).toBeInstanceOf(Error);
    expect((caught as Error).message).toContain('sqlite busy');
    expect(isMockData()).toBe(false);
  });
});
