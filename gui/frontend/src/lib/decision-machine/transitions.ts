import { err, fromThrowable, ok, type Result } from '@ur-wesley/ts-prelude/result';
import type { CooldownGate } from './resilience';
import type {
  EventTransitionMap,
  MachineDefinition,
  MachineEffect,
  MachineEvent,
  MachineFault,
  MachineSnapshot,
  StateNodeConfig,
  StepOutcome,
  TransitionEntry,
  TransitionMeta,
  TransitionReduction,
  TransitionRule,
} from './types';
import { errorMessageOf } from './types';

function readStateNode<TState extends string, TContext, TEvent extends MachineEvent>(
  states: Readonly<Record<TState, StateNodeConfig<TState, TContext, TEvent>>>,
  status: TState,
): StateNodeConfig<TState, TContext, TEvent> | undefined {
  const map: Readonly<Record<string, StateNodeConfig<TState, TContext, TEvent>>> = states;
  return map[status];
}

function isRuleArray<TState extends string, TContext, TEvent extends MachineEvent>(
  entry: TransitionEntry<TState, TContext, TEvent>,
): entry is readonly TransitionRule<TState, TContext, TEvent>[] {
  return Array.isArray(entry);
}

function rulesForEvent<TState extends string, TContext, TEvent extends MachineEvent>(
  map: EventTransitionMap<TState, TContext, TEvent> | undefined,
  eventType: TEvent['type'],
): readonly TransitionRule<TState, TContext, TEvent>[] {
  if (map === undefined) {
    return [];
  }
  const lookup: Readonly<Record<string, TransitionEntry<TState, TContext, TEvent> | undefined>> =
    map;
  const entry = lookup[eventType];
  if (entry === undefined) {
    return [];
  }
  return isRuleArray(entry) ? entry : [entry];
}

function collectCandidateRules<TState extends string, TContext, TEvent extends MachineEvent>(
  definition: MachineDefinition<TState, TContext, TEvent>,
  status: TState,
  eventType: TEvent['type'],
): readonly TransitionRule<TState, TContext, TEvent>[] {
  const stateConfig = readStateNode(definition.states, status);
  const localRules = rulesForEvent(stateConfig?.on, eventType);
  const anyRules = rulesForEvent(definition.onAny, eventType);
  if (anyRules.length === 0) {
    return localRules;
  }
  if (localRules.length === 0) {
    return anyRules;
  }
  return [...localRules, ...anyRules];
}

function splitEffects<TContext, TEvent extends MachineEvent>(
  effects: readonly MachineEffect<TContext, TEvent>[],
): {
  readonly runtimeEffects: readonly MachineEffect<TContext, TEvent>[];
  readonly emittedEvents: readonly TEvent[];
} {
  const runtimeEffects: MachineEffect<TContext, TEvent>[] = [];
  const emittedEvents: TEvent[] = [];
  for (const effect of effects) {
    if (effect.kind === 'emit') {
      emittedEvents.push(effect.event);
    } else {
      runtimeEffects.push(effect);
    }
  }
  return { runtimeEffects, emittedEvents };
}

function failStep<TState extends string, TContext, TEvent extends MachineEvent>(
  snapshot: MachineSnapshot<TState, TContext>,
  reason: 'unhandled' | 'guarded' | 'cooldown' | 'fault',
  fault?: MachineFault,
): StepOutcome<TState, TContext, TEvent> {
  return {
    accepted: false,
    reason,
    snapshot,
    stateChanged: false,
    exitedState: null,
    enteredState: null,
    effects: [],
    emittedEvents: [],
    fault,
  };
}

export interface StepConfig {
  readonly meta: TransitionMeta;
  readonly cooldownGate?: CooldownGate;
  readonly dryRun?: boolean;
}

function selectMatchingRule<TState extends string, TContext, TEvent extends MachineEvent>(
  rules: readonly TransitionRule<TState, TContext, TEvent>[],
  snapshot: MachineSnapshot<TState, TContext>,
  event: TEvent,
  meta: TransitionMeta,
): Result<
  TransitionRule<TState, TContext, TEvent>,
  { readonly reason: 'guarded'; readonly fault?: MachineFault }
> {
  for (const rule of rules) {
    if (rule.guard === undefined) {
      return ok(rule);
    }
    const guardResult = fromThrowable(
      () => rule.guard?.(snapshot, event, meta) ?? false,
      (error): { readonly reason: 'guarded'; readonly fault: MachineFault } => ({
        reason: 'guarded',
        fault: {
          kind: 'guard_throw',
          eventType: event.type,
          message: errorMessageOf(error),
        },
      }),
    )();
    if (guardResult.isErr()) {
      return err(guardResult.error);
    }
    if (guardResult.value) {
      return ok(rule);
    }
  }
  return err({ reason: 'guarded' });
}

function evaluateLifecycleHooks<
  TState extends string,
  TContext,
  TEvent extends MachineEvent,
>(params: {
  readonly definition: MachineDefinition<TState, TContext, TEvent>;
  readonly prevSnapshot: MachineSnapshot<TState, TContext>;
  readonly nextSnapshot: MachineSnapshot<TState, TContext>;
  readonly meta: TransitionMeta;
  readonly stateChanged: boolean;
}): Result<readonly MachineEffect<TContext, TEvent>[], MachineFault> {
  if (!params.stateChanged) {
    return ok([]);
  }
  const prevNode = readStateNode(params.definition.states, params.prevSnapshot.status);
  const nextNode = readStateNode(params.definition.states, params.nextSnapshot.status);
  return fromThrowable(
    (): readonly MachineEffect<TContext, TEvent>[] => {
      const collected: MachineEffect<TContext, TEvent>[] = [];
      const exitEffects = prevNode?.onExit?.(params.prevSnapshot, params.meta);
      if (exitEffects !== undefined) {
        collected.push(...exitEffects);
      }
      const enterEffects = nextNode?.onEnter?.(params.nextSnapshot, params.meta);
      if (enterEffects !== undefined) {
        collected.push(...enterEffects);
      }
      return collected;
    },
    (error): MachineFault => ({
      kind: 'hook_throw',
      eventType: `${params.prevSnapshot.status}->${params.nextSnapshot.status}`,
      message: errorMessageOf(error),
    }),
  )();
}

export function stepMachine<TState extends string, TContext, TEvent extends MachineEvent>(
  definition: MachineDefinition<TState, TContext, TEvent>,
  snapshot: MachineSnapshot<TState, TContext>,
  event: TEvent,
  config: StepConfig,
): StepOutcome<TState, TContext, TEvent> {
  const { meta, cooldownGate, dryRun } = config;
  const rules = collectCandidateRules(definition, snapshot.status, event.type);
  if (rules.length === 0) {
    const fault: MachineFault | undefined =
      definition.onUnhandled === 'fault'
        ? { kind: 'unhandled_event', status: snapshot.status, eventType: event.type }
        : undefined;
    return failStep(snapshot, 'unhandled', fault);
  }

  const matched = selectMatchingRule(rules, snapshot, event, meta);
  if (matched.isErr()) {
    return failStep(snapshot, matched.error.reason, matched.error.fault);
  }

  const rule = matched.value;
  const cooldownMs = rule.cooldownMs ?? 0;
  const cooldownKey = rule.cooldownKey ?? `${snapshot.status}:${event.type}`;
  if (cooldownMs > 0 && cooldownGate !== undefined) {
    const allowed = dryRun
      ? cooldownGate.canTrigger(cooldownKey, cooldownMs, meta.now)
      : cooldownGate.tryTrigger(cooldownKey, cooldownMs, meta.now);
    if (!allowed) {
      return failStep(snapshot, 'cooldown');
    }
  }

  let reduction: TransitionReduction<TState, TContext, TEvent> = {};
  if (rule.reduce !== undefined) {
    const reduceResult = fromThrowable(
      () => rule.reduce?.(snapshot, event, meta) ?? {},
      (error): MachineFault => ({
        kind: 'reducer_throw',
        eventType: event.type,
        message: errorMessageOf(error),
      }),
    )();
    if (reduceResult.isErr()) {
      return failStep(snapshot, 'fault', reduceResult.error);
    }
    reduction = reduceResult.value;
  }

  const nextStatus = reduction.target ?? rule.target ?? snapshot.status;
  const nextContext = reduction.context ?? snapshot.context;
  const reenter = reduction.reenter ?? rule.reenter ?? false;
  const stateChanged = nextStatus !== snapshot.status || reenter;

  if (definition.invariant !== undefined && !definition.invariant(nextContext, nextStatus)) {
    return failStep(snapshot, 'fault', {
      kind: 'invariant_violation',
      status: nextStatus,
      eventType: event.type,
    });
  }

  const nextSnapshot: MachineSnapshot<TState, TContext> = {
    status: nextStatus,
    context: nextContext,
    generation: stateChanged ? snapshot.generation + 1 : snapshot.generation,
    updatedAt: meta.now,
  };

  const lifecycle = evaluateLifecycleHooks({
    definition,
    prevSnapshot: snapshot,
    nextSnapshot,
    meta,
    stateChanged,
  });
  if (lifecycle.isErr()) {
    return failStep(snapshot, 'fault', lifecycle.error);
  }

  const combinedEffects: MachineEffect<TContext, TEvent>[] = [
    ...lifecycle.value,
    ...(rule.effects ?? []),
    ...(reduction.effects ?? []),
  ];
  const { runtimeEffects, emittedEvents } = splitEffects(combinedEffects);

  return {
    accepted: true,
    snapshot: nextSnapshot,
    stateChanged,
    exitedState: stateChanged ? snapshot.status : null,
    enteredState: stateChanged ? nextStatus : null,
    effects: runtimeEffects,
    emittedEvents,
  };
}

export function canTransition<TState extends string, TContext, TEvent extends MachineEvent>(
  definition: MachineDefinition<TState, TContext, TEvent>,
  snapshot: MachineSnapshot<TState, TContext>,
  event: TEvent,
  config: Omit<StepConfig, 'dryRun'>,
): boolean {
  return stepMachine(definition, snapshot, event, {
    ...config,
    dryRun: true,
  }).accepted;
}

export interface ScheduledEffectItem<TState extends string, TContext, TEvent extends MachineEvent> {
  readonly generation: number;
  readonly effect: MachineEffect<TContext, TEvent>;
  readonly snapshot: MachineSnapshot<TState, TContext>;
}

export interface DispatchBatchResult<TState extends string, TContext, TEvent extends MachineEvent> {
  readonly accepted: boolean;
  readonly reason?: 'unhandled' | 'guarded' | 'cooldown' | 'fault' | 'loop_limit';
  readonly steps: number;
  readonly snapshot: MachineSnapshot<TState, TContext>;
  readonly stateChanges: number;
  readonly effects: readonly ScheduledEffectItem<TState, TContext, TEvent>[];
  readonly faults: readonly MachineFault[];
}

export function runDispatchBatch<TState extends string, TContext, TEvent extends MachineEvent>(
  definition: MachineDefinition<TState, TContext, TEvent>,
  initialSnapshot: MachineSnapshot<TState, TContext>,
  initialEvent: TEvent,
  config: Omit<StepConfig, 'dryRun'>,
): DispatchBatchResult<TState, TContext, TEvent> {
  const maxSteps = Math.max(1, definition.maxStepsPerDispatch ?? 64);
  const queue: TEvent[] = [initialEvent];
  let current = initialSnapshot;
  let steps = 0;
  let stateChanges = 0;
  const collectedEffects: ScheduledEffectItem<TState, TContext, TEvent>[] = [];
  const faults: MachineFault[] = [];
  let firstAccepted = false;
  let firstRejectReason: 'unhandled' | 'guarded' | 'cooldown' | 'fault' | 'loop_limit' | undefined;

  while (queue.length > 0) {
    const nextEvent = queue.shift();
    if (nextEvent === undefined) {
      break;
    }
    if (steps >= maxSteps) {
      faults.push({
        kind: 'loop_limit_exceeded',
        maxSteps,
        lastEventType: nextEvent.type,
      });
      return {
        accepted: firstAccepted,
        reason: firstAccepted ? 'loop_limit' : (firstRejectReason ?? 'loop_limit'),
        steps,
        snapshot: current,
        stateChanges,
        effects: collectedEffects,
        faults,
      };
    }

    const outcome = stepMachine(definition, current, nextEvent, config);
    if (outcome.fault !== undefined) {
      faults.push(outcome.fault);
    }
    if (!outcome.accepted) {
      if (steps === 0) {
        firstRejectReason = outcome.reason;
      }
      continue;
    }

    if (steps === 0) {
      firstAccepted = true;
    }
    steps += 1;
    if (outcome.stateChanged) {
      stateChanges += 1;
    }
    current = outcome.snapshot;
    for (const effect of outcome.effects) {
      collectedEffects.push({
        generation: current.generation,
        effect,
        snapshot: current,
      });
    }
    if (outcome.emittedEvents.length > 0) {
      queue.push(...outcome.emittedEvents);
    }
  }

  return {
    accepted: firstAccepted,
    reason: firstRejectReason,
    steps,
    snapshot: current,
    stateChanges,
    effects: collectedEffects,
    faults,
  };
}
