import { describe, expect, test } from 'bun:test';
import { createEffect, createRoot, createSignal } from 'solid-js';
import { isNone, isSome } from '@ur-wesley/ts-prelude/option';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { z } from 'zod';
import {
  cancelEffect,
  createAsyncDecisionPreset,
  createConfirmGatePreset,
  createConfirmUndoPreset,
  createDebouncedSearchPreset,
  createDecisionMachine,
  createWizardDecisionPreset,
  debounceEffect,
  invokeTask,
  isMachineDisposedError,
  MachineDisposedError,
  persistToStorage,
  visibleWizardSteps,
  type Clock,
  type ConfirmGateHandle,
  type MachineDefinition,
  type Scheduler,
} from './index';

interface FakeTimer {
  readonly id: number;
  readonly runAt: number;
  readonly fn: () => void;
}

class FakeClockAndScheduler implements Clock, Scheduler {
  private currentTime = 1000;
  private nextId = 1;
  private readonly timers = new Map<number, FakeTimer>();

  now(): number {
    return this.currentTime;
  }

  setTimeout(fn: () => void, ms: number): ReturnType<typeof setTimeout> {
    const id = this.nextId;
    this.nextId += 1;
    this.timers.set(id, { id, runAt: this.currentTime + Math.max(0, ms), fn });
    return id as unknown as ReturnType<typeof setTimeout>;
  }

  clearTimeout(handle: ReturnType<typeof setTimeout>): void {
    this.timers.delete(handle as unknown as number);
  }

  advanceBy(ms: number): void {
    const target = this.currentTime + Math.max(0, ms);
    while (true) {
      let earliest: FakeTimer | undefined;
      for (const timer of this.timers.values()) {
        if (timer.runAt <= target && (earliest === undefined || timer.runAt < earliest.runAt)) {
          earliest = timer;
        }
      }
      if (earliest === undefined) {
        break;
      }
      this.timers.delete(earliest.id);
      this.currentTime = earliest.runAt;
      earliest.fn();
    }
    this.currentTime = target;
  }

  activeTimerCount(): number {
    return this.timers.size;
  }
}

function flushMicrotasks(): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, 0);
  });
}

const isAsyncSettled = (snap: { readonly status: string }): boolean =>
  snap.status !== 'loading' && snap.status !== 'revalidating';

describe('runtime effects, cancellation, SolidJS lifecycle, and edge cases', () => {
  test('aborts and drops stale out-of-order async responses via generation + AbortSignal', async () => {
    const clock = new FakeClockAndScheduler();
    const signals: AbortSignal[] = [];
    const resolvers: ((val: string) => void)[] = [];

    type S = 'idle' | 'loading' | 'ready' | 'error';
    type E =
      | { readonly type: 'FETCH'; readonly query: string }
      | { readonly type: '$OK'; readonly value: string }
      | { readonly type: '$ERR'; readonly message: string };

    const def: MachineDefinition<S, { readonly query: string; readonly value: string | null }, E> =
      {
        id: 'stale-race',
        initial: 'idle',
        initialContext: () => ({ query: '', value: null }),
        states: {
          idle: {
            on: {
              FETCH: {
                target: 'loading',
                reduce: (snap, ev) => ({ context: { ...snap.context, query: ev.query } }),
                effects: [
                  invokeTask({
                    id: 'search',
                    run: (ctx, signal) => {
                      signals.push(signal);
                      return new Promise<string>((resolve) => {
                        resolvers.push(resolve);
                        void ctx;
                      });
                    },
                    onOk: (value) => ({ type: '$OK', value }),
                    onErr: (err) => ({ type: '$ERR', message: String(err) }),
                  }),
                ],
              },
            },
          },
          loading: {
            on: {
              FETCH: {
                target: 'loading',
                reenter: true,
                reduce: (snap, ev) => ({ context: { ...snap.context, query: ev.query } }),
                effects: [
                  invokeTask({
                    id: 'search',
                    run: (_ctx, signal) => {
                      signals.push(signal);
                      return new Promise<string>((resolve) => {
                        resolvers.push(resolve);
                      });
                    },
                    onOk: (value) => ({ type: '$OK', value }),
                  }),
                ],
              },
              $OK: {
                target: 'ready',
                reduce: (snap, ev) => ({ context: { ...snap.context, value: ev.value } }),
              },
              $ERR: { target: 'error' },
            },
          },
          ready: { on: {} },
          error: { on: {} },
        },
      };

    const machine = createDecisionMachine(def, { clock, scheduler: clock });
    machine.send({ type: 'FETCH', query: 'first' });
    expect(machine.isPending()).toBe(true);
    expect(signals[0]?.aborted).toBe(false);

    machine.send({ type: 'FETCH', query: 'second' });
    expect(signals[0]?.aborted).toBe(true);
    expect(signals[1]?.aborted).toBe(false);

    resolvers[1]?.('result-second');
    await flushMicrotasks();
    expect(machine.status()).toBe('ready');
    expect(machine.context().value).toBe('result-second');
    expect(machine.isPending()).toBe(false);

    resolvers[0]?.('stale-first');
    await flushMicrotasks();
    expect(machine.context().value).toBe('result-second');
    machine.dispose();
  });

  test('supports ResultAsync, timeout + retry, and cancels backoff sleep on state exit', async () => {
    const clock = new FakeClockAndScheduler();
    let attempts = 0;

    type S = 'idle' | 'working' | 'done' | 'failed';
    type E =
      | { readonly type: 'RUN' }
      | { readonly type: 'ABORT' }
      | { readonly type: '$OK'; readonly val: number }
      | { readonly type: '$ERR'; readonly msg: string }
      | { readonly type: '$TIMEOUT' };

    const def: MachineDefinition<
      S,
      { readonly val: number | null; readonly msg: string | null },
      E
    > = {
      id: 'result-retry',
      initial: 'idle',
      initialContext: () => ({ val: null, msg: null }),
      states: {
        idle: {
          on: {
            RUN: {
              target: 'working',
              effects: [
                invokeTask({
                  id: 'job',
                  timeoutMs: 200,
                  retry: { maxAttempts: 3, baseDelayMs: 100, backoffFactor: 2 },
                  run: (_ctx, _signal, attempt) => {
                    attempts = attempt;
                    if (attempt < 2) {
                      return errAsync('transient');
                    }
                    return okAsync(42);
                  },
                  onOk: (val) => ({ type: '$OK', val }),
                  onErr: (err) => ({ type: '$ERR', msg: String(err) }),
                  onTimeout: () => ({ type: '$TIMEOUT' }),
                }),
              ],
            },
          },
        },
        working: {
          on: {
            ABORT: {
              target: 'idle',
              effects: [cancelEffect('job')],
            },
            $OK: {
              target: 'done',
              reduce: (snap, ev) => ({ context: { ...snap.context, val: ev.val } }),
            },
            $ERR: {
              target: 'failed',
              reduce: (snap, ev) => ({ context: { ...snap.context, msg: ev.msg } }),
            },
            $TIMEOUT: {
              target: 'failed',
              reduce: (snap) => ({ context: { ...snap.context, msg: 'timeout' } }),
            },
          },
        },
        done: { on: {} },
        failed: { on: {} },
      },
    };

    const machine = createDecisionMachine(def, { clock, scheduler: clock, random: () => 0.5 });
    machine.send({ type: 'RUN' });
    await flushMicrotasks();
    expect(attempts).toBe(1);
    expect(machine.status()).toBe('working');

    clock.advanceBy(100);
    await flushMicrotasks();
    expect(attempts).toBe(2);
    expect(machine.status()).toBe('done');
    expect(machine.context().val).toBe(42);

    machine.reset();
    attempts = 0;
    const neverSettlesDef: MachineDefinition<
      S,
      { readonly val: number | null; readonly msg: string | null },
      E
    > = {
      ...def,
      states: {
        ...def.states,
        idle: {
          on: {
            RUN: {
              target: 'working',
              effects: [
                invokeTask({
                  id: 'job',
                  timeoutMs: 150,
                  run: (_ctx, signal) =>
                    new Promise<number>((_resolve, reject) => {
                      signal.addEventListener('abort', () => reject(new Error('aborted')));
                    }),
                  onOk: (val) => ({ type: '$OK', val }),
                  onTimeout: () => ({ type: '$TIMEOUT' }),
                }),
              ],
            },
          },
        },
      },
    };
    const timeoutMachine = createDecisionMachine(neverSettlesDef, { clock, scheduler: clock });
    timeoutMachine.send({ type: 'RUN' });
    clock.advanceBy(150);
    await flushMicrotasks();
    expect(timeoutMachine.status()).toBe('failed');
    expect(timeoutMachine.context().msg).toBe('timeout');
    timeoutMachine.dispose();
    machine.dispose();
  });

  test('handles debounce, SolidJS createRoot auto-cleanup, and post-dispose safety', async () => {
    const clock = new FakeClockAndScheduler();
    let seen = 0;

    type S = 'ready';
    type E =
      | { readonly type: 'INPUT'; readonly v: string }
      | { readonly type: '$APPLY'; readonly v: string };

    const def: MachineDefinition<S, { readonly last: string }, E> = {
      id: 'debounce-root',
      initial: 'ready',
      initialContext: () => ({ last: '' }),
      states: {
        ready: {
          on: {
            INPUT: {
              reduce: (_snap, ev) => ({
                effects: [
                  debounceEffect({
                    id: 'typeahead',
                    ms: 120,
                    event: { type: '$APPLY', v: ev.v },
                  }),
                ],
              }),
            },
            $APPLY: {
              reduce: (_snap, ev) => {
                seen += 1;
                return { context: { last: ev.v } };
              },
            },
          },
        },
      },
    };

    let machineRef!: ReturnType<typeof createDecisionMachine<S, { readonly last: string }, E>>;
    const stopRoot = createRoot((dispose) => {
      machineRef = createDecisionMachine(def, { clock, scheduler: clock });
      return dispose;
    });

    machineRef.send({ type: 'INPUT', v: 'a' });
    clock.advanceBy(80);
    machineRef.send({ type: 'INPUT', v: 'ab' });
    clock.advanceBy(80);
    expect(seen).toBe(0);

    clock.advanceBy(40);
    expect(seen).toBe(1);
    expect(machineRef.context().last).toBe('ab');

    const pendingWait = machineRef.waitFor((s) => s.context.last === 'never', 5000);
    stopRoot();

    let caught = '';
    try {
      await pendingWait;
    } catch (err: unknown) {
      caught = err instanceof Error ? err.message : String(err);
    }
    expect(caught).toContain('disposed');
    expect(clock.activeTimerCount()).toBe(0);
    expect(machineRef.send({ type: 'INPUT', v: 'after' })).toEqual({
      accepted: false,
      reason: 'disposed',
    });
  });

  test('syncs cross-tab storage events cleanly without corrupting state', () => {
    const clock = new FakeClockAndScheduler();
    const key = 'fabrik.test.crosstab.v1';
    const schema = z.object({ count: z.number().int() });
    const def: MachineDefinition<
      'idle' | 'active',
      { readonly count: number },
      { readonly type: 'SYNCED' }
    > = {
      id: 'crosstab',
      initial: 'idle',
      initialContext: () => ({ count: 0 }),
      states: {
        idle: { on: { SYNCED: { target: 'active' } } },
        active: { on: {} },
      },
    };

    const machine = createDecisionMachine(def, {
      clock,
      scheduler: clock,
      persistence: {
        storageKey: key,
        version: 1,
        statusSchema: z.enum(['idle', 'active']),
        contextSchema: schema,
        syncCrossTab: true,
      },
      buildSystemEvent: (kind) => (kind === '$machine/rehydrated' ? { type: 'SYNCED' } : null),
    });

    persistToStorage(
      {
        storageKey: key,
        version: 1,
        statusSchema: z.enum(['idle', 'active']),
        contextSchema: schema,
      },
      {
        status: 'idle',
        context: { count: 9 },
        generation: 1,
        updatedAt: 1000,
      },
      1000,
    );

    const validStorageEvent = new window.StorageEvent('storage', {
      key,
      newValue: JSON.stringify({
        version: 1,
        status: 'idle',
        context: { count: 9 },
        savedAt: 1000,
      }),
    });
    window.dispatchEvent(validStorageEvent);
    expect(machine.context().count).toBe(9);
    expect(machine.status()).toBe('active');

    const badStorageEvent = new window.StorageEvent('storage', {
      key,
      newValue: '{corrupt',
    });
    window.dispatchEvent(badStorageEvent);
    expect(machine.context().count).toBe(9);
    machine.clearPersisted();
    machine.dispose();
  });
});

describe('decision machine presets', () => {
  test('AsyncDecisionPreset handles SWR revalidation, offline fallback, and online recovery', async () => {
    const clock = new FakeClockAndScheduler();
    let fetchCount = 0;

    const machine = createAsyncDecisionPreset<string, string>({
      id: 'async-preset',
      clock,
      scheduler: clock,
      initialOnline: true,
      cooldownMs: 100,
      offlineFallback: (query, prev) => prev ?? `cached:${query}`,
      run: async (query) => {
        fetchCount += 1;
        return `live:${query}:${fetchCount}`;
      },
    });

    machine.send({ type: 'LOAD', input: 'graph' });
    expect(machine.status()).toBe('loading');
    await flushMicrotasks();
    expect(machine.status()).toBe('ready');
    expect(machine.context().data).toBe('live:graph:1');

    clock.advanceBy(150);
    window.dispatchEvent(new window.Event('offline'));
    expect(machine.online()).toBe(false);

    machine.send({ type: 'LOAD', input: 'next' });
    expect(machine.status()).toBe('degraded');
    expect(machine.context().data).toBe('live:graph:1');

    clock.advanceBy(150);
    window.dispatchEvent(new window.Event('online'));
    await flushMicrotasks();
    expect(machine.status()).toBe('ready');
    expect(machine.context().data).toBe('live:next:2');
    machine.dispose();
  });

  test('ConfirmUndoPreset handles confirm timeout, undo before grace expiry, and rollback on failure', async () => {
    const clock = new FakeClockAndScheduler();
    let storedItems = ['a', 'b'];
    let failCommit = false;

    const machine = createConfirmUndoPreset<string, readonly string[]>({
      id: 'delete-item',
      clock,
      scheduler: clock,
      confirmTimeoutMs: 500,
      undoWindowMs: 1000,
      getBaseline: () => storedItems,
      buildOptimistic: (id, base) => (base ?? []).filter((item) => item !== id),
      onApplyOptimistic: (next) => {
        if (next !== null) {
          storedItems = [...next];
        }
      },
      onRollback: (restored) => {
        if (restored !== null) {
          storedItems = [...restored];
        }
      },
      commit: async (id) => {
        if (failCommit) {
          throw new Error(`cannot delete ${id}`);
        }
        return storedItems;
      },
    });

    // Confirm timeout auto-resets
    machine.send({ type: 'REQUEST', payload: 'b' });
    expect(machine.status()).toBe('confirming');
    clock.advanceBy(500);
    expect(machine.status()).toBe('idle');

    // Confirm -> undo_window -> UNDO 1ms before expiry cancels commit
    machine.send({ type: 'REQUEST', payload: 'b' });
    machine.send({ type: 'CONFIRM' });
    expect(machine.status()).toBe('undo_window');
    expect(storedItems).toEqual(['a']);
    clock.advanceBy(999);
    machine.send({ type: 'UNDO' });
    expect(machine.status()).toBe('rolled_back');
    expect(storedItems).toEqual(['a', 'b']);
    clock.advanceBy(100);
    expect(machine.status()).toBe('rolled_back');

    // Commit failure rolls back, then RETRY succeeds
    failCommit = true;
    machine.send({ type: 'REQUEST', payload: 'b' });
    machine.send({ type: 'CONFIRM' });
    machine.send({ type: 'COMMIT_NOW' });
    await flushMicrotasks();
    expect(machine.status()).toBe('failed');
    expect(storedItems).toEqual(['a', 'b']);

    failCommit = false;
    machine.send({ type: 'RETRY' });
    await flushMicrotasks();
    expect(machine.status()).toBe('committed');
    expect(storedItems).toEqual(['a']);
    machine.dispose();
  });

  test('WizardDecisionPreset prunes hidden fields, clamps stepIndex, and validates with Zod', async () => {
    const clock = new FakeClockAndScheduler();
    interface Answers extends Record<string, unknown> {
      readonly mode: 'fast' | 'custom';
      readonly customNote: string;
      readonly confirmed: boolean;
    }

    const steps = [
      {
        id: 'mode',
        fields: ['mode'] as const,
        schema: z.object({ mode: z.enum(['fast', 'custom']) }),
      },
      {
        id: 'custom-details',
        when: (a: Answers) => a.mode === 'custom',
        fields: ['customNote'] as const,
        schema: z.object({ customNote: z.string().min(3, 'Note too short') }),
      },
      {
        id: 'confirm',
        fields: ['confirmed'] as const,
        schema: z.object({ confirmed: z.literal(true) }),
      },
    ];

    const wizard = createWizardDecisionPreset<Answers, string>({
      id: 'wiz',
      clock,
      scheduler: clock,
      initialAnswers: { mode: 'fast', customNote: '', confirmed: false },
      steps,
      submit: async (answers) => `${answers.mode}:${answers.customNote}`,
    });

    expect(visibleWizardSteps(steps, wizard.context().answers).map((s) => s.id)).toEqual([
      'mode',
      'confirm',
    ]);

    wizard.send({ type: 'SET_FIELD', key: 'mode', value: 'custom' });
    wizard.send({ type: 'NEXT' });
    expect(wizard.context().stepIndex).toBe(1);

    // Fails Zod validation on customNote
    wizard.send({ type: 'NEXT' });
    expect(wizard.context().stepIndex).toBe(1);
    expect(wizard.context().fieldErrors.customNote).toBe('Note too short');

    wizard.send({ type: 'SET_FIELD', key: 'customNote', value: 'valid-note' });
    wizard.send({ type: 'NEXT' });
    expect(wizard.context().stepIndex).toBe(2);

    // Hiding step 1 prunes customNote and clamps stepIndex from 2 -> 1
    wizard.send({ type: 'SET_FIELD', key: 'mode', value: 'fast' });
    expect(wizard.context().answers.customNote).toBe('');
    expect(wizard.context().stepIndex).toBe(1);

    // SUBMIT validates all visible steps and jumps to invalid confirm step
    wizard.send({ type: 'SUBMIT' });
    expect(wizard.status()).toBe('editing');
    expect(wizard.context().fieldErrors.confirmed).toBeDefined();

    wizard.send({ type: 'SET_FIELD', key: 'confirmed', value: true });
    wizard.send({ type: 'SUBMIT' });
    await flushMicrotasks();
    expect(wizard.status()).toBe('submitted');
    expect(wizard.context().dirty).toBe(false);
    expect(wizard.context().result).toBe('fast:');
    wizard.dispose();
  });

  test('ConfirmGatePreset handles key switching, timeout expiry, and unmount timer cleanup', () => {
    const clock = new FakeClockAndScheduler();
    const confirmed: string[] = [];

    let gate!: ConfirmGateHandle<string>;
    const stop = createRoot((dispose) => {
      gate = createConfirmGatePreset({
        id: 'confirm-gate',
        clock,
        scheduler: clock,
        timeoutMs: 3000,
        onConfirm: (key: string) => confirmed.push(key),
      });
      return dispose;
    });

    gate.trigger('b-1');
    expect(gate.isArmed('b-1')).toBe(true);
    clock.advanceBy(2000);

    // Switching target re-arms on b-2 without confirming b-1 and resets 3000ms timer
    gate.trigger('b-2');
    expect(gate.isArmed('b-1')).toBe(false);
    expect(gate.isArmed('b-2')).toBe(true);
    expect(confirmed).toEqual([]);

    // Confirming same key executes callback once and clears timer
    gate.trigger('b-2');
    expect(confirmed).toEqual(['b-2']);
    expect(gate.isArmed()).toBe(false);
    expect(clock.activeTimerCount()).toBe(0);

    // Explicit arm expires after timeoutMs, and dispose cleans up active timers
    gate.arm('b-3');
    expect(gate.isArmed('b-3')).toBe(true);
    clock.advanceBy(3000);
    expect(gate.isArmed('b-3')).toBe(false);

    gate.arm('b-4');
    expect(clock.activeTimerCount()).toBe(1);
    stop();
    expect(clock.activeTimerCount()).toBe(0);
  });

  test('DebouncedSearchPreset coalesces rapid queries and aborts superseded requests', async () => {
    const clock = new FakeClockAndScheduler();
    const calls: string[] = [];
    const signals: AbortSignal[] = [];
    const resolvers: ((val: string) => void)[] = [];

    const search = createDebouncedSearchPreset<string, string>({
      id: 'debounced-search',
      clock,
      scheduler: clock,
      debounceMs: 80,
      initialData: '',
      run: (q, signal) => {
        calls.push(q);
        signals.push(signal);
        return new Promise<string>((resolve) => {
          resolvers.push(resolve);
        });
      },
    });

    search.search('a');
    clock.advanceBy(50);
    search.search('ab');
    clock.advanceBy(50);
    expect(calls).toEqual([]);

    clock.advanceBy(30);
    expect(calls).toEqual(['ab']);

    // New search while 'ab' is in flight aborts 'ab' and drops its late result
    search.search('abc');
    clock.advanceBy(80);
    expect(calls).toEqual(['ab', 'abc']);
    expect(signals[0]?.aborted).toBe(true);

    resolvers[1]?.('hit:abc');
    await flushMicrotasks();
    expect(search.data()).toBe('hit:abc');

    resolvers[0]?.('stale:ab');
    await flushMicrotasks();
    expect(search.data()).toBe('hit:abc');
    search.machine.dispose();
  });

  test('waitFor does not subscribe enclosing createEffect to machine snapshot transitions', async () => {
    const clock = new FakeClockAndScheduler();
    let runCount = 0;

    const machine = createAsyncDecisionPreset<string, string>({
      id: 'waitfor-untrack',
      clock,
      scheduler: clock,
      initialOnline: true,
      run: async (input) => {
        runCount += 1;
        return `ok:${input}:${runCount}`;
      },
    });

    let effectRuns = 0;
    const trigger = async (input: string): Promise<void> => {
      machine.send({ type: 'LOAD', input, force: true });
      await machine.waitFor((snap) => snap.status !== 'loading' && snap.status !== 'revalidating');
    };
    const stop = createRoot((dispose) => {
      const [query] = createSignal('alpha');
      createEffect(() => {
        effectRuns += 1;
        void trigger(query());
      });
      return dispose;
    });

    await flushMicrotasks();
    await flushMicrotasks();

    expect(effectRuns).toBe(1);
    expect(runCount).toBe(1);
    expect(machine.status()).toBe('ready');
    expect(machine.context().data).toBe('ok:alpha:1');

    stop();
    machine.dispose();
  });

  test('tryWaitFor returns Option (none on disposal, some on settle) and waitForResult returns ResultAsync', async () => {
    const clock = new FakeClockAndScheduler();
    let resolveLoad!: (val: string) => void;
    const machine = createAsyncDecisionPreset<string, string>({
      id: 'try-wait-dispose',
      clock,
      scheduler: clock,
      initialOnline: true,
      run: () =>
        new Promise<string>((resolve) => {
          resolveLoad = resolve;
        }),
    });

    // Settle path returns Some(snapshot) via tryWaitFor and Ok(snapshot) via waitForResult.
    machine.send({ type: 'LOAD', input: 'ok-case', force: true });
    const settleTry = machine.tryWaitFor(isAsyncSettled);
    const settleRes = machine.waitForResult(isAsyncSettled);
    resolveLoad('done');
    const opt = await settleTry;
    const res = await settleRes;
    expect(isSome(opt)).toBe(true);
    expect(res.isOk()).toBe(true);
    if (res.isOk()) {
      expect(res.value.context.data).toBe('done');
    }

    // Non-disposed timeout returns Err(timeout) via waitForResult and rejects via tryWaitFor.
    machine.send({ type: 'LOAD', input: 'a', force: true });
    const timedWait = machine.tryWaitFor(isAsyncSettled, 200);
    const timedResult = machine.waitForResult(isAsyncSettled, 200);
    clock.advanceBy(200);
    let timeoutMsg = '';
    try {
      await timedWait;
    } catch (err: unknown) {
      timeoutMsg = err instanceof Error ? err.message : String(err);
    }
    expect(timeoutMsg).toBe('waitFor timed out after 200ms');
    const timedOutcome = await timedResult;
    expect(timedOutcome.isErr()).toBe(true);
    if (timedOutcome.isErr()) {
      expect(timedOutcome.error).toEqual({
        kind: 'timeout',
        machineId: 'try-wait-dispose',
        timeoutMs: 200,
      });
    }

    // Disposing while waiting returns None via tryWaitFor, Err(disposed) via waitForResult, and rejects waitFor.
    const pendingTry = machine.tryWaitFor(isAsyncSettled);
    const pendingResult = machine.waitForResult(isAsyncSettled);
    const pendingStrict = machine.waitFor(isAsyncSettled);
    machine.dispose();

    expect(isNone(await pendingTry)).toBe(true);
    const disposedOutcome = await pendingResult;
    expect(disposedOutcome.isErr()).toBe(true);
    if (disposedOutcome.isErr()) {
      expect(disposedOutcome.error).toEqual({
        kind: 'disposed',
        machineId: 'try-wait-dispose',
        alreadyDisposed: false,
      });
    }

    let strictErr: unknown;
    try {
      await pendingStrict;
    } catch (err: unknown) {
      strictErr = err;
    }
    expect(strictErr).toBeInstanceOf(MachineDisposedError);
    expect(isMachineDisposedError(strictErr)).toBe(true);

    // Calling after already disposed returns None / Err(alreadyDisposed: true).
    expect(isNone(await machine.tryWaitFor(isAsyncSettled))).toBe(true);
    const afterOutcome = await machine.waitForResult(isAsyncSettled);
    expect(afterOutcome.isErr()).toBe(true);
    if (afterOutcome.isErr()) {
      expect(afterOutcome.error).toEqual({
        kind: 'disposed',
        machineId: 'try-wait-dispose',
        alreadyDisposed: true,
      });
    }
    let alreadyErr: unknown;
    try {
      await machine.waitFor(isAsyncSettled);
    } catch (err: unknown) {
      alreadyErr = err;
    }
    expect(alreadyErr).toBeInstanceOf(MachineDisposedError);
    expect(alreadyErr instanceof Error ? alreadyErr.message : '').toContain('is already disposed');
  });
});
