import { describe, expect, test } from 'bun:test';
import { z } from 'zod';
import {
  canTransition,
  clearPersistedStorage,
  computeRetryDelayMs,
  CooldownGate,
  createOptimisticCheckpoint,
  decodeSearchState,
  emitEffect,
  encodeSearchState,
  parsePersistedSnapshot,
  persistToStorage,
  rehydrateFromStorage,
  rollbackOptimisticData,
  runDispatchBatch,
  shouldRetryAttempt,
  stepMachine,
  type MachineDefinition,
  type MachineSnapshot,
} from './index';

type DemoState = 'idle' | 'active' | 'done';

type DemoEvent =
  | { readonly type: 'START'; readonly label: string }
  | { readonly type: 'PING' }
  | { readonly type: 'FINISH' }
  | { readonly type: 'LOOP' }
  | { readonly type: 'UNKNOWN_FOR_IDLE' };

interface DemoContext {
  readonly label: string;
  readonly count: number;
  readonly log: readonly string[];
}

function makeDemoDefinition(
  overrides: Partial<MachineDefinition<DemoState, DemoContext, DemoEvent>> = {},
): MachineDefinition<DemoState, DemoContext, DemoEvent> {
  return {
    id: 'demo',
    initial: 'idle',
    initialContext: () => ({ label: '', count: 0, log: [] }),
    invariant: (ctx) => ctx.count >= 0,
    states: {
      idle: {
        onExit: (snap) => {
          void snap;
        },
        on: {
          START: [
            {
              guard: (_snap, ev) => ev.label === 'throw-guard',
              reduce: () => {
                throw new Error('should not reach');
              },
            },
            {
              guard: (_snap, ev) => ev.label.trim() !== '',
              target: 'active',
              cooldownMs: 500,
              reduce: (snap, ev) => ({
                context: {
                  ...snap.context,
                  label: ev.label,
                  count: snap.context.count + 1,
                },
              }),
            },
          ],
          LOOP: {
            target: 'active',
            effects: [emitEffect({ type: 'LOOP' })],
          },
        },
      },
      active: {
        onEnter: () => undefined,
        on: {
          START: {
            reenter: true,
            reduce: (snap, ev) => ({
              context: { ...snap.context, label: ev.label, count: snap.context.count + 1 },
            }),
          },
          PING: {
            reduce: (snap) => ({
              context: { ...snap.context, count: snap.context.count - 5 },
            }),
          },
          FINISH: {
            target: 'done',
          },
          LOOP: {
            target: 'idle',
            effects: [emitEffect({ type: 'LOOP' })],
          },
        },
      },
      done: {
        on: {},
      },
    },
    onAny: {
      UNKNOWN_FOR_IDLE: {
        guard: (snap) => snap.status === 'active',
        target: 'idle',
      },
    },
    ...overrides,
  };
}

describe('pure transition engine', () => {
  test('enforces ordered guards, re-entry generation bumps, and invariants', () => {
    const def = makeDemoDefinition();
    const initial: MachineSnapshot<DemoState, DemoContext> = {
      status: 'idle',
      context: def.initialContext(),
      generation: 1,
      updatedAt: 0,
    };

    const rejectedBlank = stepMachine(
      def,
      initial,
      { type: 'START', label: '   ' },
      {
        meta: { now: 10, online: true },
      },
    );
    expect(rejectedBlank.accepted).toBe(false);
    expect(rejectedBlank.reason).toBe('guarded');
    expect(rejectedBlank.snapshot).toEqual(initial);

    const started = stepMachine(
      def,
      initial,
      { type: 'START', label: 'build' },
      {
        meta: { now: 20, online: true },
      },
    );
    expect(started.accepted).toBe(true);
    expect(started.snapshot.status).toBe('active');
    expect(started.snapshot.generation).toBe(2);
    expect(started.stateChanged).toBe(true);
    expect(started.exitedState).toBe('idle');
    expect(started.enteredState).toBe('active');

    const reentered = stepMachine(
      def,
      started.snapshot,
      { type: 'START', label: 're-build' },
      {
        meta: { now: 30, online: true },
      },
    );
    expect(reentered.accepted).toBe(true);
    expect(reentered.stateChanged).toBe(true);
    expect(reentered.snapshot.generation).toBe(3);
    expect(reentered.snapshot.context.label).toBe('re-build');

    const invariantBroken = stepMachine(
      def,
      reentered.snapshot,
      { type: 'PING' },
      {
        meta: { now: 40, online: true },
      },
    );
    expect(invariantBroken.accepted).toBe(false);
    expect(invariantBroken.reason).toBe('fault');
    expect(invariantBroken.fault?.kind).toBe('invariant_violation');
    expect(invariantBroken.snapshot).toEqual(reentered.snapshot);
  });

  test('isolates throwing guards, reducers, hooks, and unhandled event policy', () => {
    const def = makeDemoDefinition({
      onUnhandled: 'fault',
      states: {
        ...makeDemoDefinition().states,
        idle: {
          on: {
            START: {
              guard: () => {
                throw new Error('guard exploded');
              },
              target: 'active',
            },
            PING: {
              reduce: () => {
                throw new Error('reducer exploded');
              },
            },
          },
        },
        active: {
          onEnter: () => {
            throw new Error('hook exploded');
          },
          on: {},
        },
      },
    });
    const initial: MachineSnapshot<DemoState, DemoContext> = {
      status: 'idle',
      context: def.initialContext(),
      generation: 1,
      updatedAt: 0,
    };

    const guardFail = stepMachine(
      def,
      initial,
      { type: 'START', label: 'x' },
      {
        meta: { now: 1, online: true },
      },
    );
    expect(guardFail.accepted).toBe(false);
    expect(guardFail.fault).toEqual({
      kind: 'guard_throw',
      eventType: 'START',
      message: 'guard exploded',
    });

    const reducerFail = stepMachine(
      def,
      initial,
      { type: 'PING' },
      {
        meta: { now: 2, online: true },
      },
    );
    expect(reducerFail.accepted).toBe(false);
    expect(reducerFail.fault).toEqual({
      kind: 'reducer_throw',
      eventType: 'PING',
      message: 'reducer exploded',
    });

    const unhandled = stepMachine(
      def,
      initial,
      { type: 'FINISH' },
      {
        meta: { now: 3, online: true },
      },
    );
    expect(unhandled.accepted).toBe(false);
    expect(unhandled.reason).toBe('unhandled');
    expect(unhandled.fault?.kind).toBe('unhandled_event');

    const hookDef = makeDemoDefinition({
      states: {
        ...makeDemoDefinition().states,
        active: {
          onEnter: () => {
            throw new Error('enter failed');
          },
          on: {},
        },
      },
    });
    const hookFail = stepMachine(
      hookDef,
      initial,
      { type: 'START', label: 'ok' },
      {
        meta: { now: 4, online: true },
      },
    );
    expect(hookFail.accepted).toBe(false);
    expect(hookFail.fault?.kind).toBe('hook_throw');
  });

  test('canTransition dry-run does not consume cooldown tokens', () => {
    const def = makeDemoDefinition();
    const gate = new CooldownGate();
    const initial: MachineSnapshot<DemoState, DemoContext> = {
      status: 'idle',
      context: def.initialContext(),
      generation: 1,
      updatedAt: 0,
    };

    expect(
      canTransition(
        def,
        initial,
        { type: 'START', label: 'a' },
        {
          meta: { now: 100, online: true },
          cooldownGate: gate,
        },
      ),
    ).toBe(true);

    const firstReal = stepMachine(
      def,
      initial,
      { type: 'START', label: 'a' },
      {
        meta: { now: 100, online: true },
        cooldownGate: gate,
      },
    );
    expect(firstReal.accepted).toBe(true);

    const blockedCooldown = stepMachine(
      def,
      initial,
      { type: 'START', label: 'b' },
      {
        meta: { now: 250, online: true },
        cooldownGate: gate,
      },
    );
    expect(blockedCooldown.accepted).toBe(false);
    expect(blockedCooldown.reason).toBe('cooldown');
    expect(gate.remainingMs('idle:START', 500, 250)).toBe(350);

    const afterCooldown = stepMachine(
      def,
      initial,
      { type: 'START', label: 'c' },
      {
        meta: { now: 600, online: true },
        cooldownGate: gate,
      },
    );
    expect(afterCooldown.accepted).toBe(true);
  });

  test('runDispatchBatch trips maxStepsPerDispatch on cyclic synchronous emit loops', () => {
    const def = makeDemoDefinition({ maxStepsPerDispatch: 5 });
    const initial: MachineSnapshot<DemoState, DemoContext> = {
      status: 'idle',
      context: def.initialContext(),
      generation: 1,
      updatedAt: 0,
    };

    const batchRes = runDispatchBatch(
      def,
      initial,
      { type: 'LOOP' },
      {
        meta: { now: 10, online: true },
      },
    );
    expect(batchRes.steps).toBe(5);
    expect(batchRes.reason).toBe('loop_limit');
    expect(batchRes.faults.some((f) => f.kind === 'loop_limit_exceeded')).toBe(true);
  });
});

describe('resilience helpers', () => {
  test('computeRetryDelayMs applies exponential backoff, max cap, and bounded jitter', () => {
    const policy = {
      maxAttempts: 4,
      baseDelayMs: 100,
      backoffFactor: 2,
      maxDelayMs: 350,
      jitterRatio: 0.2,
    };
    expect(computeRetryDelayMs(policy, 1, 0.5)).toBe(100);
    expect(computeRetryDelayMs(policy, 2, 0.5)).toBe(200);
    expect(computeRetryDelayMs(policy, 3, 0.5)).toBe(350);
    expect(computeRetryDelayMs(policy, 2, 0)).toBe(160);
    expect(computeRetryDelayMs(policy, 2, 1)).toBe(240);

    expect(shouldRetryAttempt(policy, new Error('503'), 1)).toBe(true);
    expect(shouldRetryAttempt(policy, new Error('503'), 4)).toBe(false);
    expect(
      shouldRetryAttempt(
        {
          ...policy,
          retryIf: (err) => err instanceof Error && err.message !== '400',
        },
        new Error('400'),
        1,
      ),
    ).toBe(false);
  });

  test('optimistic checkpoint rolls back cleanly and supports merge', () => {
    const cp = createOptimisticCheckpoint(
      { items: ['a'], note: 'old' },
      { items: ['a', 'b'], note: 'old' },
      10,
    );
    expect(rollbackOptimisticData(cp, { items: [], note: '' })).toEqual({
      items: ['a'],
      note: 'old',
    });
    const merged = rollbackOptimisticData(
      cp,
      { items: [], note: '' },
      (baseline, current) => ({ ...baseline, note: current.note }),
      { items: ['a', 'b'], note: 'edited-in-flight' },
    );
    expect(merged).toEqual({ items: ['a'], note: 'edited-in-flight' });
  });
});

describe('Zod persistence and URL search codec', () => {
  const statusSchema = z.enum(['idle', 'editing', 'done']);
  const contextSchema = z.object({
    title: z.string(),
    priority: z.number().int().min(0),
  });

  const config = {
    storageKey: 'fabrik.test.decision-machine.v2',
    version: 2,
    statusSchema,
    contextSchema,
    maxAgeMs: 10_000,
    migrations: {
      1: (raw: unknown) => {
        const obj = (typeof raw === 'object' && raw !== null ? raw : {}) as {
          readonly name?: unknown;
        };
        return {
          context: {
            title: typeof obj.name === 'string' ? obj.name : 'migrated',
            priority: 1,
          },
          status: 'editing',
        };
      },
    },
  };

  test('handles missing, corrupt, expired, migrated, and valid snapshots safely', () => {
    clearPersistedStorage(config.storageKey);
    expect(rehydrateFromStorage(config, 1000).outcome).toBe('missing');

    expect(parsePersistedSnapshot('{not-json', config, 1000).outcome).toBe('corrupt');
    expect(
      parsePersistedSnapshot(
        JSON.stringify({ version: 99, status: 'idle', context: {}, savedAt: 1000 }),
        config,
        1000,
      ).outcome,
    ).toBe('corrupt');
    expect(
      parsePersistedSnapshot(
        JSON.stringify({
          version: 2,
          status: 'idle',
          context: { title: 'x', priority: -1 },
          savedAt: 1000,
        }),
        config,
        1000,
      ).outcome,
    ).toBe('corrupt');
    expect(
      parsePersistedSnapshot(
        JSON.stringify({
          version: 2,
          status: 'idle',
          context: { title: 'x', priority: 1 },
          savedAt: 1000,
        }),
        config,
        20_000,
      ).outcome,
    ).toBe('expired');

    const migrated = parsePersistedSnapshot(
      JSON.stringify({ version: 1, status: 'idle', context: { name: 'legacy' }, savedAt: 5000 }),
      config,
      6000,
    );
    expect(migrated.outcome).toBe('migrated');
    expect(migrated.snapshot?.status).toBe('editing');
    expect(migrated.snapshot?.context).toEqual({ title: 'legacy', priority: 1 });

    persistToStorage(
      config,
      { status: 'done', context: { title: 'saved', priority: 2 }, generation: 3, updatedAt: 7000 },
      7000,
    );
    const hydrated = rehydrateFromStorage(config, 8000);
    expect(hydrated.outcome).toBe('hydrated');
    expect(hydrated.snapshot?.status).toBe('done');
    expect(hydrated.snapshot?.context).toEqual({ title: 'saved', priority: 2 });
    clearPersistedStorage(config.storageKey);
  });

  test('encodes, migrates, and rejects tampered URL search snapshots', () => {
    const encodedV1 = encodeURIComponent(
      JSON.stringify({ v: 1, s: 'idle', c: { name: 'url-task' } }),
    );
    expect(decodeSearchState(encodedV1, config)).toEqual({
      status: 'editing',
      context: { title: 'url-task', priority: 1 },
    });

    const encodedV2 = encodeSearchState(
      { status: 'done', context: { title: 'ok', priority: 0 } },
      2,
    );
    expect(decodeSearchState(encodedV2, config)).toEqual({
      status: 'done',
      context: { title: 'ok', priority: 0 },
    });

    expect(decodeSearchState('%E0%A4%A', config)).toBeNull();
    expect(decodeSearchState('invalid-json', config)).toBeNull();
  });
});
