import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { transformSync } from '@babel/core';
import { afterEach } from 'bun:test';
import { Window } from 'happy-dom';

const win = new Window({ url: 'http://localhost/', width: 1280, height: 800 });
win.document.write('<!DOCTYPE html><html><head></head><body></body></html>');

const DOM_GLOBALS: readonly string[] = [
  'window',
  'document',
  'Document',
  'navigator',
  'location',
  'history',
  'customElements',
  'ShadowRoot',
  'CSSStyleSheet',
  'DOMRect',
  'Range',
  'Selection',
  'HTMLElement',
  'HTMLDivElement',
  'HTMLButtonElement',
  'HTMLInputElement',
  'HTMLTextAreaElement',
  'HTMLSelectElement',
  'HTMLSpanElement',
  'HTMLPreElement',
  'HTMLHeadElement',
  'HTMLStyleElement',
  'HTMLLinkElement',
  'HTMLAnchorElement',
  'HTMLImageElement',
  'HTMLTemplateElement',
  'Element',
  'Node',
  'Text',
  'DocumentFragment',
  'Comment',
  'SVGElement',
  'IntersectionObserver',
  'MutationObserver',
  'NodeFilter',
  'DOMParser',
  'getComputedStyle',
  'matchMedia',
  'localStorage',
  'sessionStorage',
];

// EventTarget and the event constructors must all come from the same realm.
// happy-dom's EventTarget validates `event instanceof Event` against its own
// Event class, and @wailsio/runtime probes `new EventTarget()` with a global
// `CustomEvent` at import time. Bun's native constructors would fail both checks,
// so the happy-dom classes replace them for the whole test run (no per-file swaps).
const EVENT_GLOBALS: readonly string[] = [
  'EventTarget',
  'Event',
  'CustomEvent',
  'UIEvent',
  'ErrorEvent',
  'KeyboardEvent',
  'MouseEvent',
  'PointerEvent',
  'FocusEvent',
  'InputEvent',
  'WheelEvent',
];

function matchMediaFallback(query: string) {
  return {
    matches: false,
    media: query,
    onchange: null,
    addListener(): void {},
    removeListener(): void {},
    addEventListener(): void {},
    removeEventListener(): void {},
    dispatchEvent(): boolean {
      return false;
    },
  };
}

function requestUrl(input: RequestInfo | URL): string {
  if (typeof input === 'string') {
    return input;
  }
  if (input instanceof URL) {
    return input.href;
  }
  return input.url;
}

Reflect.set(globalThis, 'window', win);
for (const key of DOM_GLOBALS) {
  const val: unknown = Reflect.get(win, key);
  if (key !== 'window' && val !== undefined && Reflect.get(globalThis, key) === undefined) {
    Reflect.set(globalThis, key, val);
  }
}
for (const key of EVENT_GLOBALS) {
  const val: unknown = Reflect.get(win, key);
  if (val !== undefined) {
    Reflect.set(globalThis, key, val);
  }
}

if (typeof Reflect.get(globalThis, 'ResizeObserver') === 'undefined') {
  Reflect.set(
    globalThis,
    'ResizeObserver',
    class ResizeObserver {
      observe(): void {}
      unobserve(): void {}
      disconnect(): void {}
    },
  );
}

if (typeof Reflect.get(globalThis, 'WebGL2RenderingContext') === 'undefined') {
  const glConstants = {
    POINTS: 0x0000,
    LINES: 0x0001,
    TRIANGLES: 0x0004,
    BYTE: 0x1400,
    UNSIGNED_BYTE: 0x1401,
    SHORT: 0x1402,
    UNSIGNED_SHORT: 0x1403,
    INT: 0x1404,
    UNSIGNED_INT: 0x1405,
    FLOAT: 0x1406,
    ARRAY_BUFFER: 0x8892,
  };
  Reflect.set(globalThis, 'WebGLRenderingContext', glConstants);
  Reflect.set(globalThis, 'WebGL2RenderingContext', glConstants);
}

if (typeof Reflect.get(globalThis, 'requestAnimationFrame') === 'undefined') {
  Reflect.set(globalThis, 'requestAnimationFrame', (cb: FrameRequestCallback): number =>
    Number(setTimeout(() => cb(performance.now()), 0)),
  );
}

if (typeof Reflect.get(globalThis, 'cancelAnimationFrame') === 'undefined') {
  Reflect.set(globalThis, 'cancelAnimationFrame', (id: number): void => {
    clearTimeout(id);
  });
}

if (typeof Reflect.get(win, 'matchMedia') !== 'function') {
  Reflect.set(win, 'matchMedia', matchMediaFallback);
  Reflect.set(globalThis, 'matchMedia', matchMediaFallback);
}

// Run-wide Wails transport for unit tests. Without a backend, every binding call used to open a
// real loopback connection to /wails/runtime that was refused after a variable delay. Mock
// fallbacks then raced each test's fixed flush window, so results depended on machine load.
// Failing at once keeps the fallback on the microtask queue, deterministically.
const { getTransport, setTransport } = await import('@wailsio/runtime');
if (getTransport() === null) {
  setTransport({
    call: () => Promise.reject(new Error('No Wails backend in unit tests')),
  });
}

// Guard against leaking real external network calls in unit tests.
const originalFetch = globalThis.fetch;
const guardedFetch = (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
  const url = requestUrl(input);
  if (/^https?:\/\//i.test(url) && !/^https?:\/\/(localhost|127\.0\.0\.1)(:|\/|$)/i.test(url)) {
    return Promise.reject(new Error(`Blocked unexpected external fetch in test: ${url}`));
  }
  return originalFetch(input, init);
};
globalThis.fetch = Object.assign(guardedFetch, originalFetch);

const SOLID_SERVER_RE =
  /node_modules[\\/]solid-js[\\/](?:(?:web|store)[\\/])?dist[\\/](?:server|solid)\.js$/;

Bun.plugin({
  name: 'solid-tsx-preload',
  setup(build) {
    // Swap Solid SSR/prod entrypoints for diagnostic dev.js builds while keeping
    // module identity shared across all imports.
    build.onLoad({ filter: SOLID_SERVER_RE }, (args) => {
      const devPath = join(dirname(args.path), 'dev.js');
      const contents = readFileSync(devPath, 'utf8');
      return {
        contents,
        loader: 'js',
      };
    });

    // Compile Solid JSX/TSX modules for DOM rendering under happy-dom.
    build.onLoad({ filter: /\.tsx$/ }, (args) => {
      const source = readFileSync(args.path, 'utf8');
      const result = transformSync(source, {
        filename: args.path,
        plugins: [['@babel/plugin-syntax-jsx', {}]],
        presets: [
          '@babel/preset-typescript',
          ['babel-preset-solid', { generate: 'dom', hydratable: false }],
        ],
        sourceMaps: 'inline',
      });
      return {
        contents: result?.code ?? source,
        loader: 'js',
      };
    });
  },
});

// Environment state must never carry from one test into the next: every test starts local and
// certain, with no pending environments-pane request and no Wails runtime flag. Imported here,
// after the globals and the transport above are in place.
const envRuntime = await import('../src/lib/api/env-runtime');
const envPendingPane = await import('../src/features/environments/env-pending-pane');

afterEach(() => {
  envRuntime.resetEnvRuntimeForTest();
  Reflect.deleteProperty(window, '_wails');
  try {
    window.sessionStorage.removeItem(envPendingPane.ENVIRONMENTS_PANE_FLAG_KEY);
  } catch {
    // Storage unavailable: nothing was stored, so there is nothing to clear.
  }
});
