import { afterEach, beforeAll, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { CancelError, getTransport, setTransport } from '@wailsio/runtime';
import type * as EnvRuntimeModule from './env-runtime';
import type * as ServicesModule from './services.gen';

// Wails binding method IDs (see bindings/.../schedulerservice.ts and environmentservice.ts).
const ENV_ACTIVE_ID = 2306538518;
const ENV_SET_ACTIVE_ID = 1793240078;
const ENV_INVOKE_ID = 1130754884;

type WailsCall = { methodID: number; args: unknown[] };

// Records every binding call that reaches the Wails transport. Replies come from `replies`;
// `never` methods never settle and `held` methods settle only when a test releases them.
const state = {
  calls: [] as WailsCall[],
  issued: [] as { methodID: number; callId: string }[],
  cancels: [] as string[],
  replies: new Map<number, unknown>(),
  never: new Set<number>(),
  held: new Map<number, (value: unknown) => void>(),
  holdIds: new Set<number>(),
  // Per method: how many of the next calls stay silent (never settle) before replies resume.
  silentCalls: new Map<number, number>(),
};

let envRuntime: typeof EnvRuntimeModule;
let services: typeof ServicesModule;
let previousTransport: ReturnType<typeof getTransport>;

function installRecordingTransport(): void {
  setTransport({
    call: (_object: unknown, _method: unknown, _window: unknown, options: unknown) => {
      const call = options as { methodID?: number; args?: unknown[]; 'call-id': string };
      if (call.methodID === undefined) {
        // Wails cancel request for an earlier call.
        state.cancels.push(call['call-id']);
        return Promise.resolve(undefined);
      }
      state.calls.push({ methodID: call.methodID, args: call.args ?? [] });
      state.issued.push({ methodID: call.methodID, callId: call['call-id'] });
      const silent = state.silentCalls.get(call.methodID) ?? 0;
      if (silent > 0) {
        state.silentCalls.set(call.methodID, silent - 1);
        return new Promise<unknown>(() => undefined);
      }
      if (state.never.has(call.methodID)) {
        return new Promise<unknown>(() => undefined);
      }
      const methodID = call.methodID;
      if (state.holdIds.has(methodID)) {
        return new Promise<unknown>((resolve) => state.held.set(methodID, resolve));
      }
      return Promise.resolve(state.replies.get(call.methodID));
    },
  });
}

function enableWailsRuntime(): void {
  Reflect.set(window, '_wails', { environment: 'desktop' });
}

function disableWailsRuntime(): void {
  Reflect.deleteProperty(window, '_wails');
}

function flush(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

beforeAll(async () => {
  previousTransport = getTransport();
  envRuntime = await import('./env-runtime');
  services = await import('./services.gen');
});

beforeEach(() => {
  state.calls.length = 0;
  state.issued.length = 0;
  state.cancels.length = 0;
  state.replies.clear();
  state.never.clear();
  state.held.clear();
  state.holdIds.clear();
  state.silentCalls.clear();
  state.replies.set(ENV_ACTIVE_ID, 'env-1');
  state.replies.set(ENV_SET_ACTIVE_ID, undefined);
  installRecordingTransport();
});

afterEach(() => {
  disableWailsRuntime();
  setTransport(previousTransport);
});

async function activateEnv(id: string | null): Promise<void> {
  enableWailsRuntime();
  state.replies.set(ENV_ACTIVE_ID, id);
  await envRuntime.initActiveEnv();
}

describe('env-runtime active environment', () => {
  it('stays local and never asks the backend outside the Wails runtime', async () => {
    disableWailsRuntime();
    await envRuntime.initActiveEnv();
    expect(envRuntime.getActiveEnv()).toBe('local');
    expect(envRuntime.isLocalEnv()).toBe(true);
    expect(state.calls.length).toBe(0);
  });

  it('adopts the backend active environment inside the Wails runtime', async () => {
    await activateEnv('env-1');
    expect(envRuntime.getActiveEnv()).toBe('env-1');
    expect(envRuntime.isLocalEnv()).toBe(false);
    expect(state.calls.map((c) => c.methodID)).toEqual([ENV_ACTIVE_ID]);
  });

  it('falls back to local when the backend lookup answers with no environment', async () => {
    enableWailsRuntime();
    state.replies.set(ENV_ACTIVE_ID, null);
    await envRuntime.initActiveEnv();
    expect(envRuntime.getActiveEnv()).toBe('local');
    // A settled answer, even an empty one, is a confident answer: not uncertain.
    expect(envRuntime.isActiveEnvUncertain()).toBe(false);
  });

  it('falls back to local and marks the choice uncertain when Active never settles', async () => {
    enableWailsRuntime();
    state.never.add(ENV_ACTIVE_ID);
    const warn = spyOn(console, 'warn').mockImplementation(() => undefined);
    try {
      await envRuntime.initActiveEnv({ attemptTimeoutMs: 5, budgetMs: 5_000 });
    } finally {
      warn.mockRestore();
    }
    expect(envRuntime.getActiveEnv()).toBe('local');
    expect(envRuntime.isActiveEnvUncertain()).toBe(true);
    expect(state.calls.filter((c) => c.methodID === ENV_ACTIVE_ID).length).toBe(3);
  });

  it('retries a slow Active lookup and adopts the answer of a later attempt', async () => {
    enableWailsRuntime();
    state.silentCalls.set(ENV_ACTIVE_ID, 1);
    state.replies.set(ENV_ACTIVE_ID, 'office');
    const warn = spyOn(console, 'warn').mockImplementation(() => undefined);
    try {
      await envRuntime.initActiveEnv({ attemptTimeoutMs: 20, budgetMs: 5_000 });
    } finally {
      warn.mockRestore();
    }
    expect(envRuntime.getActiveEnv()).toBe('office');
    expect(envRuntime.isLocalEnv()).toBe(false);
    expect(envRuntime.isActiveEnvUncertain()).toBe(false);
    expect(state.calls.filter((c) => c.methodID === ENV_ACTIVE_ID).length).toBe(2);
  });

  it('stops retrying once the total budget is spent and stays uncertain', async () => {
    enableWailsRuntime();
    state.never.add(ENV_ACTIVE_ID);
    const warn = spyOn(console, 'warn').mockImplementation(() => undefined);
    try {
      await envRuntime.initActiveEnv({ attemptTimeoutMs: 5, budgetMs: 0 });
    } finally {
      warn.mockRestore();
    }
    expect(state.calls.filter((c) => c.methodID === ENV_ACTIVE_ID).length).toBe(0);
    expect(envRuntime.getActiveEnv()).toBe('local');
    expect(envRuntime.isActiveEnvUncertain()).toBe(true);
  });

  it('is certain outside the Wails runtime', async () => {
    disableWailsRuntime();
    await envRuntime.initActiveEnv();
    expect(envRuntime.isActiveEnvUncertain()).toBe(false);
  });

  it('uses a 2500ms per-attempt timeout, 3 attempts and a 10s total budget by default', () => {
    expect(envRuntime.ACTIVE_ENV_TIMEOUT_MS).toBe(2500);
    expect(envRuntime.ACTIVE_ENV_ATTEMPTS).toBe(3);
    expect(envRuntime.ACTIVE_ENV_BUDGET_MS).toBe(10_000);
  });
});

describe('services proxy routing', () => {
  it('local: calls the binding function with the given args', async () => {
    await activateEnv('local');
    state.calls.length = 0;
    // Stub binding: resolved at call time, like the generated services do. Using a stub keeps
    // this test independent of module mocks that other test files install on index.js.
    const bindingArgs: unknown[][] = [];
    const binding = (jobID: string): Promise<void> => {
      bindingArgs.push([jobID]);
      return Promise.resolve();
    };

    await envRuntime.routed('SchedulerService.CancelJob', () => binding)('job-1');
    expect(bindingArgs).toEqual([['job-1']]);
    expect(state.calls).toEqual([]);
  });

  it('remote: routes through EnvironmentService.Invoke and returns the parsed result', async () => {
    await activateEnv('env-1');
    state.calls.length = 0;
    state.replies.set(ENV_INVOKE_ID, '{"id":"job-1","state":"cancelled"}');

    const result: unknown = await services.SchedulerService.CancelJob('job-1');
    expect(state.calls).toEqual([
      { methodID: ENV_INVOKE_ID, args: ['env-1', 'SchedulerService.CancelJob', '["job-1"]'] },
    ]);
    expect(result).toEqual({ id: 'job-1', state: 'cancelled' });
  });

  it('remote: undefined args are sent as null', async () => {
    await activateEnv('env-1');
    state.calls.length = 0;
    state.replies.set(ENV_INVOKE_ID, 'null');

    await envRuntime.invokeRemote('SchedulerService.CancelJob', ['a', undefined]);
    expect(state.calls).toEqual([
      { methodID: ENV_INVOKE_ID, args: ['env-1', 'SchedulerService.CancelJob', '["a",null]'] },
    ]);
  });

  it('remote: a "null" result is returned as null', async () => {
    await activateEnv('env-1');
    state.replies.set(ENV_INVOKE_ID, 'null');

    const result = await envRuntime.invokeRemote('SchedulerService.CancelJob', ['job-1']);
    expect(result).toBeNull();
  });

  it('remote: an empty result is returned as null', async () => {
    await activateEnv('env-1');
    state.replies.set(ENV_INVOKE_ID, '');

    const result = await envRuntime.invokeRemote('SchedulerService.CancelJob', ['job-1']);
    expect(result).toBeNull();
  });

  it('remote: cancel before resolution rejects with CancelError and drops the late result', async () => {
    await activateEnv('env-1');
    state.issued.length = 0;
    state.holdIds.add(ENV_INVOKE_ID);

    const pending = services.SchedulerService.CancelJob('job-1');
    let outcome = 'pending';
    let reason: unknown = null;
    pending.then(
      () => {
        outcome = 'resolved';
      },
      (error: unknown) => {
        outcome = 'rejected';
        reason = error;
      },
    );
    await flush();
    expect(outcome).toBe('pending');

    await pending.cancel();
    await flush();
    expect(outcome).toBe('rejected');
    expect(reason).toBeInstanceOf(CancelError);
    expect(reason instanceof Error ? reason.name : '').toBe('CancelError');

    // The Wails call behind the promise is cancelled too, so Wails drops its result.
    const invokeCallId = state.issued.find((c) => c.methodID === ENV_INVOKE_ID)?.callId;
    expect(invokeCallId).toBeDefined();
    expect(state.cancels).toEqual([invokeCallId ?? '']);

    // A late result from the backend is ignored.
    state.held.get(ENV_INVOKE_ID)?.('{"late":true}');
    await flush();
    expect(outcome).toBe('rejected');
  });
});

interface ReloadRecorder {
  readonly order: string[];
  readonly hashAtReload: string[];
  restore: () => void;
}

// Replaces window.location.reload so a test can see it without navigating the happy-dom document.
function recordReload(order: string[]): ReloadRecorder {
  const hashAtReload: string[] = [];
  const original = Object.getOwnPropertyDescriptor(window.location, 'reload');
  Object.defineProperty(window.location, 'reload', {
    configurable: true,
    writable: true,
    value: () => {
      order.push('reload');
      hashAtReload.push(window.location.hash);
    },
  });
  return {
    order,
    hashAtReload,
    restore: () => {
      if (original === undefined) {
        Reflect.deleteProperty(window.location, 'reload');
        return;
      }
      Object.defineProperty(window.location, 'reload', original);
    },
  };
}

describe('setActiveEnv', () => {
  afterEach(() => {
    window.location.hash = '';
    envRuntime.setEnvSwitchFlushForTest(null);
  });

  it('flushes pending GUI state and resets the hash before reloading', async () => {
    const order: string[] = [];
    const recorder = recordReload(order);
    window.location.hash = '#/board?repo=C%3A%5Crepo&sessionId=s-1&branchId=b-1';
    envRuntime.setEnvSwitchFlushForTest(async () => {
      order.push('flush');
    });
    try {
      await envRuntime.setActiveEnv('office');

      expect(state.calls.map((call) => call.methodID)).toEqual([ENV_SET_ACTIVE_ID]);
      expect(order).toEqual(['flush', 'reload']);
      // No stale repo/session/branch query params survive the switch.
      expect(recorder.hashAtReload).toEqual(['#/']);
    } finally {
      recorder.restore();
    }
  });

  it('reloads even when the flush fails', async () => {
    const order: string[] = [];
    const recorder = recordReload(order);
    window.location.hash = '#/overview?wikiPage=intro';
    envRuntime.setEnvSwitchFlushForTest(() => {
      order.push('flush');
      return Promise.reject(new Error('persistence unavailable'));
    });
    try {
      await envRuntime.setActiveEnv('local');

      expect(order).toEqual(['flush', 'reload']);
      expect(recorder.hashAtReload).toEqual(['#/']);
    } finally {
      recorder.restore();
    }
  });
});
