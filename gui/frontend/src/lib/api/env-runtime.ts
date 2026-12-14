import { CancellablePromise, getTransport, setTransport } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import { EnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { isWailsRuntime } from './runtime';

const LOCAL_ENV = 'local';

// Each startup lookup gets this long to answer; a slow answer is retried, up to ACTIVE_ENV_ATTEMPTS
// times and never beyond ACTIVE_ENV_BUDGET_MS in total, so a backend that never answers cannot block the app.
export const ACTIVE_ENV_TIMEOUT_MS = 2500;
export const ACTIVE_ENV_ATTEMPTS = 3;
export const ACTIVE_ENV_BUDGET_MS = 10_000;

export interface ActiveEnvOptions {
  readonly attemptTimeoutMs?: number;
  readonly attempts?: number;
  readonly budgetMs?: number;
}

const TIMED_OUT = Symbol('timed-out');

let activeEnv = LOCAL_ENV;
let activeEnvUncertain = false;
// Bumped by every initActiveEnv call and by resetEnvRuntimeForTest. A lookup that resolves after
// a newer generation started is stale and must not write activeEnv or activeEnvUncertain.
let initGeneration = 0;
// The Wails transport in place when this module first loads (the production default is null,
// meaning the built-in HTTP transport). resetEnvRuntimeForTest reinstates it.
const defaultTransport = getTransport();

type ActiveLookup =
  | { readonly kind: 'settled'; readonly id: string }
  | { readonly kind: 'unknown' };

async function lookupActiveEnvOnce(timeoutMs: number): Promise<ActiveLookup> {
  const request = EnvironmentService.Active();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const timeout = new Promise<typeof TIMED_OUT>((resolve) => {
    timer = setTimeout(() => resolve(TIMED_OUT), timeoutMs);
  });
  try {
    const id = await Promise.race([request, timeout]);
    if (id === TIMED_OUT) {
      void request.cancel();
      return { kind: 'unknown' };
    }
    return { kind: 'settled', id: typeof id === 'string' && id !== '' ? id : LOCAL_ENV };
  } catch {
    return { kind: 'unknown' };
  } finally {
    clearTimeout(timer);
  }
}

// Resolves the environment the frontend should talk to. Runs once before mount.
// Outside the Wails runtime (browser dev, mock mode) there is no backend to ask, so stay local
// and certain. When no attempt answers within the budget, stay local but mark the choice uncertain.
export async function initActiveEnv(options: ActiveEnvOptions = {}): Promise<void> {
  const attemptTimeoutMs = options.attemptTimeoutMs ?? ACTIVE_ENV_TIMEOUT_MS;
  const attempts = options.attempts ?? ACTIVE_ENV_ATTEMPTS;
  const budgetMs = options.budgetMs ?? ACTIVE_ENV_BUDGET_MS;
  initGeneration += 1;
  const generation = initGeneration;
  const isStale = (): boolean => generation !== initGeneration;
  activeEnv = LOCAL_ENV;
  activeEnvUncertain = false;
  if (!isWailsRuntime()) {
    return;
  }
  const deadline = Date.now() + budgetMs;
  for (let attempt = 1; attempt <= attempts; attempt += 1) {
    const remaining = deadline - Date.now();
    if (remaining <= 0) {
      break;
    }
    const lookup = await lookupActiveEnvOnce(Math.min(attemptTimeoutMs, remaining));
    if (isStale()) {
      return;
    }
    if (lookup.kind === 'settled') {
      activeEnv = lookup.id;
      return;
    }
    // oxlint-disable-next-line no-console -- startup fallback must be visible in the console
    console.warn(
      `[env-runtime] EnvironmentService.Active did not answer (attempt ${attempt} of ${attempts})`,
    );
  }
  activeEnvUncertain = true;
}

/** True when the startup lookup never answered, so the app is showing This machine by default. */
export function isActiveEnvUncertain(): boolean {
  return activeEnvUncertain;
}

export function getActiveEnv(): string {
  return activeEnv;
}

export function isLocalEnv(): boolean {
  return activeEnv === LOCAL_ENV;
}

/** True when the active environment is a remote machine rather than this machine. */
export function isRemoteActive(): boolean {
  return !isLocalEnv();
}

// Persists the GUI state still queued in memory before the window reloads. Imported lazily: the
// module graph of gui-persistence reaches back into this file through services.gen.
async function flushGuiStateBeforeSwitch(): Promise<void> {
  const { flushGuiPersistence } = await import('../../core/gui-persistence');
  await flushGuiPersistence();
}

let flushBeforeSwitch: () => Promise<void> = flushGuiStateBeforeSwitch;

/**
 * Switches the environment and reloads. Unsaved GUI state is flushed first, and the hash is reset
 * to the root so query parameters describing this machine (repo, boardId, sessionId, nodeId,
 * branchId, wikiPage) never leak onto the environment that is switched to.
 */
export async function setActiveEnv(id: string): Promise<void> {
  await EnvironmentService.SetActive(id);
  try {
    await flushBeforeSwitch();
  } catch {
    // A failed flush must not block the switch: the reload runs with the last saved state.
  }
  window.location.hash = '#/';
  window.location.reload();
}

// Test seam: counts the flush awaited by setActiveEnv without touching real persistence.
export function setEnvSwitchFlushForTest(flush: (() => Promise<void>) | null): void {
  flushBeforeSwitch = flush ?? flushGuiStateBeforeSwitch;
}

const PERMISSION_DENIED_PREFIX = 'permission_denied:';
const DENIAL_TOAST_WINDOW_MS = 3000;
const DEFAULT_MACHINE_NAME = 'the remote machine';

let machineNameProvider: () => string = () => DEFAULT_MACHINE_NAME;
// The last time each denial message was toasted, so a burst of identical denials shows one toast.
const lastDenialToastAt = new Map<string, number>();

function errorText(error: unknown): string {
  if (error instanceof Error) return error.message;
  if (typeof error === 'string') return error;
  if (typeof error === 'object' && error !== null && 'message' in error) {
    const message: unknown = error.message;
    if (typeof message === 'string') return message;
  }
  return String(error);
}

/** True when a remote call was refused by the server's permission check. */
export function isPermissionDenied(error: unknown): boolean {
  return errorText(error).trimStart().startsWith(PERMISSION_DENIED_PREFIX);
}

/** Supplies the name of the machine a denial came from, for the toast. */
export function setMachineNameProvider(provider: () => string): void {
  machineNameProvider = provider;
}

// Central toast for a refused remote call: "Not permitted on <machine>" with the server's detail.
function notifyPermissionDenied(error: unknown): void {
  if (!isPermissionDenied(error)) return;
  const message = errorText(error).trimStart();
  const now = Date.now();
  const last = lastDenialToastAt.get(message);
  if (last !== undefined && now - last < DENIAL_TOAST_WINDOW_MS) return;
  lastDenialToastAt.set(message, now);
  const detail = message.slice(PERMISSION_DENIED_PREFIX.length).trim();
  toast.error(`Not permitted on ${machineNameProvider()}`, { description: detail });
}

function encodeArgs(args: unknown[]): string {
  return JSON.stringify(args.map((arg) => (arg === undefined ? null : arg)));
}

function decodeResult(raw: unknown): unknown {
  // The JSON payload is untyped; T is the caller-declared result type of the bound method.
  if (typeof raw !== 'string' || raw === '' || raw === 'null') return null;
  return JSON.parse(raw);
}

// Remote call with the same contract as a Wails binding call: cancel() rejects the promise with
// a CancelError, cancels the underlying Invoke so Wails drops it, and ignores any late result.
export function invokeRemote<T>(method: string, args: unknown[]): CancellablePromise<T> {
  return invokeRemoteWith<T>(method, args, true);
}

/** invokeRemote without the denial toast, for background refreshes the user did not ask for. */
export function invokeRemoteQuietly<T>(method: string, args: unknown[]): CancellablePromise<T> {
  return invokeRemoteWith<T>(method, args, false);
}

function invokeRemoteWith<T>(
  method: string,
  args: unknown[],
  notify: boolean,
): CancellablePromise<T> {
  const result = CancellablePromise.withResolvers<T>();
  const request = EnvironmentService.Invoke(getActiveEnv(), method, encodeArgs(args));
  void request.then(
    (raw) => {
      try {
        // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- caller-declared result type
        result.resolve(decodeResult(raw) as T);
      } catch (error) {
        result.reject(error);
      }
    },
    (error: unknown) => {
      if (notify) {
        notifyPermissionDenied(error);
      }
      result.reject(error);
    },
  );
  result.oncancelled = () => request.cancel();
  return result.promise;
}

// Wraps one binding function. Local calls reach the Wails binding unchanged; remote calls go
// through EnvironmentService.Invoke. The wrapper keeps the binding's parameter and return types.
export function routed<F extends (...args: never[]) => unknown>(
  method: string,
  binding: () => F,
): F {
  const route = (...args: unknown[]): unknown =>
    isLocalEnv() ? Reflect.apply(binding(), undefined, args) : invokeRemote(method, args);
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- runtime routing only; types come from F
  return route as unknown as F;
}

// Test seam: pins the active environment without the Wails startup lookup.
export function setActiveEnvForTest(id: string): void {
  activeEnv = id;
}

// Test seam: back to the startup state. Local and certain, any in-flight initActiveEnv is
// abandoned (its late result is ignored), and the transport in place at module load is restored.
export function resetEnvRuntimeForTest(): void {
  initGeneration += 1;
  activeEnv = LOCAL_ENV;
  activeEnvUncertain = false;
  lastDenialToastAt.clear();
  setTransport(defaultTransport);
  flushBeforeSwitch = flushGuiStateBeforeSwitch;
}
