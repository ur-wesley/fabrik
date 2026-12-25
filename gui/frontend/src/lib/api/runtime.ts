import { fromPromise, type ResultAsync } from '@ur-wesley/ts-prelude/result';
import { isEmbedded } from '../embed';

function asRecord(value: unknown): object | null {
  return typeof value === 'object' && value !== null ? value : null;
}

function hasFunctionProp(obj: unknown, key: string): boolean {
  const rec = asRecord(obj);
  return rec !== null && typeof Reflect.get(rec, key) === 'function';
}

function hasNativeWebviewBridge(): boolean {
  if (typeof window === 'undefined') {
    return false;
  }
  const win = asRecord(window);
  if (win === null) {
    return false;
  }
  const chrome = asRecord(Reflect.get(win, 'chrome'));
  if (chrome !== null && hasFunctionProp(Reflect.get(chrome, 'webview'), 'postMessage')) {
    return true;
  }
  const webkit = asRecord(Reflect.get(win, 'webkit'));
  const handlers = webkit !== null ? asRecord(Reflect.get(webkit, 'messageHandlers')) : null;
  if (handlers !== null && hasFunctionProp(Reflect.get(handlers, 'external'), 'postMessage')) {
    return true;
  }
  return hasFunctionProp(Reflect.get(win, 'wails'), 'invoke');
}

export const WAILS_RUNTIME_CONFIG_READY_EVENT = 'wails:runtime-config-ready';

function hasNativeWailsRuntime(): boolean {
  if (typeof window === 'undefined' || typeof navigator === 'undefined') {
    return false;
  }
  const win = asRecord(window);
  const wailsObj = win !== null ? asRecord(Reflect.get(win, '_wails')) : null;
  if (wailsObj !== null && Reflect.get(wailsObj, 'environment') !== undefined) {
    return true;
  }
  if (hasNativeWebviewBridge()) {
    return true;
  }
  return /wails/i.test(navigator.userAgent);
}

/**
 * True when a live Fabrik backend is reachable: the desktop app or an embedded host
 * (T3 Code) that serves the UI over Wails server mode.
 */
export function isWailsRuntime(): boolean {
  if (isEmbedded()) {
    return true;
  }
  return hasNativeWailsRuntime();
}

/**
 * True only for the real desktop app, where a native Wails window exists (window
 * controls, native clipboard, OS notifications, native file drop). Embedded mode has
 * a live backend but no native window, so those features use browser fallbacks.
 */
export function hasNativeWindow(): boolean {
  if (isEmbedded()) {
    return false;
  }
  return hasNativeWailsRuntime();
}

export function onWailsRuntimeReady(listener: () => void): () => void {
  if (typeof window === 'undefined') {
    return () => {};
  }
  window.addEventListener(WAILS_RUNTIME_CONFIG_READY_EVENT, listener);
  return () => {
    window.removeEventListener(WAILS_RUNTIME_CONFIG_READY_EVENT, listener);
  };
}

let isMock = false;
type MockListener = (mock: boolean) => void;
const mockListeners = new Set<MockListener>();

function setMock(next: boolean): void {
  if (isMock === next) {
    return;
  }
  isMock = next;
  for (const fn of mockListeners) {
    fn(next);
  }
}

export function onMockChange(listener: MockListener): () => void {
  mockListeners.add(listener);
  return () => {
    mockListeners.delete(listener);
  };
}

export function isMockData(): boolean {
  return isMock;
}

const NO_MOCK_METHODS: ReadonlySet<string> = new Set([
  'GetGraphStatus',
  'BuildGraph',
  'GraphBuildCheck',
  'RepairFTS',
  'GraphSmart',
  'GraphContext360',
  'GraphImpact',
  'GraphTrace',
  'GraphDetectChanges',
  'GraphGodNodes',
  'GraphRouteMap',
  'GraphRename',
  'GraphCypher',
  'GraphSnapshot',
]);

function isExplicitMockAllowed(): boolean {
  try {
    return import.meta.env.VITE_FABRIK_MOCK === '1';
  } catch {
    return false;
  }
}

function isProdBuild(): boolean {
  try {
    return import.meta.env.PROD;
  } catch {
    return false;
  }
}

export function toApiError(error: unknown): Error {
  return error instanceof Error ? error : new Error(String(error));
}

function describeBackendError(error: unknown): string {
  if (error instanceof Error && error.message !== '') {
    return error.message;
  }
  return String(error);
}

function isBindingServiceFailure(error: unknown): boolean {
  if (error instanceof Error && error.name === 'RuntimeError') {
    return true;
  }
  const msg = describeBackendError(error);
  return (
    /failed \(/i.test(msg) ||
    /unknown flag/i.test(msg) ||
    /unknown command/i.test(msg) ||
    /returned empty response/i.test(msg)
  );
}

function backendUnreachable(method: string, bindingError: unknown): Error {
  const reason =
    bindingError !== null ? `binding: ${describeBackendError(bindingError)}` : 'no backend';
  return new Error(`Backend unreachable - ${reason} (attempted: Wails v3 binding ${method})`);
}

export const voidMock = (): void => undefined;

export function requireNonNull<T>(value: T | null | undefined, method: string): T {
  if (value === null || value === undefined) {
    throw new Error(`${method} returned empty response`);
  }
  return value;
}

export async function callBackend<T>(
  fn: () => PromiseLike<T> | T,
  method: string,
  mockFallback?: () => T,
): Promise<T> {
  let bindingError: unknown = null;
  try {
    const value = await fn();
    setMock(false);
    return value;
  } catch (error) {
    bindingError = error;
  }

  if (bindingError !== null && isBindingServiceFailure(bindingError)) {
    setMock(false);
    throw bindingError instanceof Error
      ? bindingError
      : new Error(describeBackendError(bindingError));
  }

  const strictNoMock =
    mockFallback === undefined ||
    NO_MOCK_METHODS.has(method) ||
    ((isWailsRuntime() || isProdBuild()) && !isExplicitMockAllowed());
  if (strictNoMock) {
    setMock(false);
    throw backendUnreachable(method, bindingError);
  }

  setMock(true);
  return mockFallback();
}

export function callResult<T>(
  fn: () => PromiseLike<T> | T,
  method: string,
  mockFallback?: () => T,
): ResultAsync<T, Error> {
  return fromPromise(callBackend<T>(fn, method, mockFallback), toApiError);
}
