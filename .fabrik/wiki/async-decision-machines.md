---
wiki_schema: 2
slug: async-decision-machines
title: Async Decision Machines
kind: topic
generated_at: "2026-11-27T17:51:48Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - gui/frontend/src/lib/decision-machine/create-decision-machine.ts
    - gui/frontend/src/lib/decision-machine/effects.ts
    - gui/frontend/src/lib/decision-machine/index.ts
    - gui/frontend/src/lib/decision-machine/machine-runtime-helpers.ts
    - gui/frontend/src/lib/decision-machine/persistence.ts
    - gui/frontend/src/lib/decision-machine/preset-async.ts
    - gui/frontend/src/lib/decision-machine/preset-confirm-gate.ts
    - gui/frontend/src/lib/decision-machine/preset-confirm-undo.ts
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T17:51:48Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Async Decision Machines

This page explains how declarative state machines model async tasks, confirm gates, and undo windows in the frontend. It covers the core runtime, the effect system, the three decision presets, and Zod-validated persistence. For overall layering, see [System Architecture](architecture.md); for persistent UI stores built on similar primitives, see [Frontend State Stores](frontend-state-stores.md). For server-side execution, see [Build Scheduling Engine](build-scheduling-engine.md).

## Overview

`Async Decision Machines` are a frontend-only primitive for replacing ad-hoc `createSignal` plus `setTimeout` plus `AbortController` logic with an explicit statechart. A component declares states, context, events, and effects once, then drives everything through `machine.send(event)` and reads `machine.status()`, `machine.context()`, `machine.isPending()`, `machine.online()`, `machine.lastFault()`, and `machine.trace()`. There is no CLI surface and no MCP tool surface here: users meet the pattern indirectly as loading spinners with retry, degraded offline banners, double-click-to-confirm destructive buttons, and apply-then-undo toasts.

The library exposes one generic constructor and three opinionated presets:

| Entry point | Location | User-visible responsibility |
|---|---|---|
| `createDecisionMachine(definition, options)` | `create-decision-machine.ts` | Generic declarative machine with queued `send`, generation-scoped cancellation, `waitFor`, and optional persistence |
| `createAsyncDecisionPreset({ id, run, retry, timeoutMs, cooldownMs, offlineFallback })` | `preset-async.ts` | Fetch-and-display flow with `idle / loading / ready / revalidating / degraded / error` |
| `createConfirmGatePreset({ id, timeoutMs, onConfirm })` | `preset-confirm-gate.ts` | Two-step destructive action: first `TRIGGER` arms, second matching `TRIGGER` confirms |
| `createConfirmUndoPreset({ id, commit, buildOptimistic, undoWindowMs, requireConfirm })` | `preset-confirm-undo.ts` | Optimistic apply with `confirming / undo_window / committing / committed / rolled_back / failed` |

A typical async usage looks like:

```ts
const loader = createAsyncDecisionPreset<string, RepoList>({
  id: "repo-list",
  run: (input, signal, attempt) => fetchRepos(input, signal),
  timeoutMs: 8000,
  cooldownMs: 500,
  autoRetryOnOnline: true,
});

loader.send({ type: "LOAD", input: "fabrik" });
loader.status();  // 'loading' | 'ready' | 'degraded' | 'error' | ...
loader.context(); // { input, data, error, offline, lastLoadedAt }
```

The key user guarantees are stale-response suppression, explicit offline handling, bounded retries with timeout, disarmable confirm windows, and restorable optimistic updates. All of those are encoded as transitions and effects rather than component-local branches.

Sources: [gui/frontend/src/lib/decision-machine/create-decision-machine.ts:L51-L90](gui/frontend/src/lib/decision-machine/create-decision-machine.ts#L51-L90), [gui/frontend/src/lib/decision-machine/preset-async.ts:L15-L58](gui/frontend/src/lib/decision-machine/preset-async.ts#L15-L58), [gui/frontend/src/lib/decision-machine/preset-confirm-gate.ts:L8-L40](gui/frontend/src/lib/decision-machine/preset-confirm-gate.ts#L8-L40), [gui/frontend/src/lib/decision-machine/preset-confirm-undo.ts:L14-L62](gui/frontend/src/lib/decision-machine/preset-confirm-undo.ts#L14-L62)

## How it works

The runtime separates pure transition reduction from side-effect execution and persistence. `createDecisionMachine` owns Solid signals and a re-entrant `send` queue; `runDispatchBatch` computes the next snapshot; `createEffectRunner` runs `invoke / delay / debounce / cancel / persist / notify / emit` effects with generation checks; `persistence.ts` handles rehydrate and cross-tab sync.

```mermaid
graph TD
  createDecisionMachine["createDecisionMachine<br/>create-decision-machine.ts"]
  DecisionMachineInstance["DecisionMachineInstance<br/>machine-runtime-helpers.ts"]
  send["send / processEvent / runDispatchBatch"]
  createEffectRunner["createEffectRunner<br/>effects.ts"]
  invokeTask["invokeTask<br/>types.ts"]
  delayEffect["delayEffect"]
  cancelEffect["cancelEffect"]
  notifyEffect["notifyEffect"]
  persistToStorage["persistToStorage<br/>persistence.ts"]
  rehydrateFromStorage["rehydrateFromStorage<br/>persistence.ts"]

  createDecisionMachine --> DecisionMachineInstance
  createDecisionMachine --> rehydrateFromStorage
  DecisionMachineInstance --> send
  send --> createEffectRunner
  send --> persistToStorage
  createEffectRunner --> invokeTask
  createEffectRunner --> delayEffect
  createEffectRunner --> cancelEffect
  createEffectRunner --> notifyEffect
```

A machine is defined by `MachineDefinition<TState, TContext, TEvent>` with `id`, `initial`, `initialContext()`, per-state `on` handlers, and optional `onAny` handlers plus `persistOnTransition`. The live value is `MachineSnapshot<TState, TContext>`: `{ status, context, generation, updatedAt }`. Initial generation is `1` with `clock.now()` as timestamp; every `reset()` bumps generation to invalidate state-scoped work.

`send(event)` is re-entrancy safe. It sets a `draining` flag, runs `processEvent` for the first event, then drains `externalQueue` so effects that synchronously `dispatch` another event cannot interleave corrupting updates. `processEvent` calls `runDispatchBatch(definition, prev, event, { meta: { now, online }, cooldownGate })`, records any `result.faults` via `recordFault`, appends a `TransitionTraceEntry { from, to, eventType, generation, timestamp, changed }` bounded by `traceLimit` (default `50`), notifies `onTransition`, cancels state-scoped effects on generation change, optionally persists, then hands `result.effects` to `runner.run`. `canSend(event)` previews the same guard and cooldown logic without mutating state, and `matches(...states)` is a status helper for conditional rendering.

The effect runner tracks three maps: `activeInvokes: Map<string, ActiveInvoke>`, `activeDelays`, and `activeDebounces`. Each `ActiveInvoke { id, generation, scope, controller, timeoutTimer, retryTimer, cancelledExplicitly }` owns a parent `AbortController`; each attempt creates a child `attemptController` linked to the parent so `stopInvoke` aborts in-flight `fetch`. `EffectScope` is `'state'` by default for `invoke / delay / debounce` and `'machine'` otherwise. On every transition where `nextSnap.generation !== prev.generation`, the runtime calls `cancelStateScoped(nextSnap.generation)`, which aborts any state-scoped entry whose generation no longer matches `getGeneration()`. This is the stale-response guard: a slow `$OK` arriving after `LOAD` with a new input, or after `RESET`, finds `isStillValid(scope, generation) === false` and is dropped instead of overwriting newer context.

`invokeTask` is the bridge between promises and events. It takes `{ id, run(ctx, signal, attempt), onOk, onErr, onTimeout, retry, timeoutMs, cancelPrevious }`. `startInvoke` aborts any prior entry with the same `id` when `cancelPrevious !== false`, then calls `runInvokeAttempt(..., attempt: 1)`. Timeouts are implemented with `scheduler.setTimeout` that aborts the attempt and either schedules a retry via `computeRetryDelayMs(retry, attempt, random())` or dispatches `onTimeout(ctx)`. Errors go through `shouldRetryAttempt(retry, error, attempt)` before dispatching `onErr`. Success dispatches `onOk(data)`. Only `cancelledExplicitly === true` plus an `aborted` outcome with a non-null event still dispatches, which lets explicit `CANCEL` map to a deterministic state. `delayEffect(id, ms, event)` fires once; `debounceEffect` supports trailing (default, restart timer) and `leading: true` (fire immediately then suppress); `cancelEffect(id)` clears invoke and timer entries; `notifyEffect(run, id)` runs a synchronous callback and reports throws as `MachineFault { kind: 'effect_throw' }`; `emit(event)` dispatches immediately; `persistEffect` calls `onPersist`.

System integration is handled through `CreateDecisionMachineOptions { clock, scheduler, random, initialOnline, persistence, traceLimit, onFault, onTransition, buildSystemEvent }`. `attachBrowserListeners` subscribes to `window` `online / offline / storage` and translates them via `buildSystemEvent(SYSTEM_EVENT_ONLINE | SYSTEM_EVENT_OFFLINE | SYSTEM_EVENT_REHYDRATED)`. Presets use this to map browser online status to domain events like `{ type: 'ONLINE' }` without components wiring listeners themselves. `waitFor(predicate, timeoutMs)`, `waitForResult`, and `tryWaitFor` let tests and workflows await a snapshot instead of polling `status()`; predicate throws become `{ kind: 'predicate_error' }`, timeouts become `{ kind: 'timeout' }`, and disposal settles all waiters with `{ kind: 'disposed' }`.

Sources: [gui/frontend/src/lib/decision-machine/create-decision-machine.ts:L150-L228](gui/frontend/src/lib/decision-machine/create-decision-machine.ts#L150-L228), [gui/frontend/src/lib/decision-machine/effects.ts:L58-L120](gui/frontend/src/lib/decision-machine/effects.ts#L58-L120), [gui/frontend/src/lib/decision-machine/effects.ts:L120-L236](gui/frontend/src/lib/decision-machine/effects.ts#L120-L236), [gui/frontend/src/lib/decision-machine/machine-runtime-helpers.ts:L19-L73](gui/frontend/src/lib/decision-machine/machine-runtime-helpers.ts#L19-L73)

## Modeling an async operation with presets

`createAsyncDecisionPreset` answers the question of how to model an async operation without writing the statechart by hand. It fixes the state set to `AsyncDecisionState = 'idle' | 'loading' | 'revalidating' | 'ready' | 'degraded' | 'error'`, the context to `AsyncDecisionContext<TInput, TData> = { input, data, error, offline, lastLoadedAt }`, and the event union to `LOAD / RETRY / CANCEL / RESET / ONLINE / OFFLINE / $OK / $ERR / $TIMEOUT`. `$`-prefixed events are reserved for effect completions and should not be sent by UI code.

Configuration is explicit:

| Option | Meaning |
|---|---|
| `id: string` | Machine id; invoke id becomes `${id}:async` |
| `run(input, signal, attempt)` | User fetch returning `AsyncTaskReturn<TData>`; receives current `ctx.input` and abort signal |
| `retry?: RetryPolicy` | Passed to `invokeTask`; evaluated by `shouldRetryAttempt` and `computeRetryDelayMs` |
| `timeoutMs?: number` | Per-attempt abort timeout; maps to `$TIMEOUT` via `onTimeout` |
| `cooldownMs?: number` | Throttle on `LOAD` enforced by `CooldownGate` |
| `autoRetryOnOnline?: boolean` | When not `false`, `ONLINE` in `degraded / error` re-runs last input |
| `offlineFallback(input, prevData)` | Computes degraded data when offline; `null` means hard error |
| `initialData?: TData \| null` | Seed for `ready`-like first paint |

`startLoad(prev, input, online)` decides the target. If `!online`, it tries `offlineFallback`; a non-null fallback yields `target: 'degraded'` with `error: 'Offline: showing fallback data'` and `offline: true`, while a null fallback yields `target: 'error'` with `error: 'Offline: network unavailable'`. If online, it picks `target: prev.data !== null ? 'revalidating' : 'loading'` and emits `[makeLoadEffect()]`, which is `invokeTask` bound to `ctx.input` with `onOk: data => ({ type: '$OK', data })`. The distinction matters for UI: `loading` means no data to show, `revalidating` means keep showing stale `data` with a refresh indicator.

Success and failure reductions preserve that distinction. `$OK` always goes to `ready` and sets `{ data, error: null, offline: false, lastLoadedAt: meta.now }`. `$ERR` and `$TIMEOUT` go to `degraded` when `prev.data !== null` and to `error` otherwise, preserving stale data in the degraded case. `CANCEL` sends `cancelEffect(invokeId)` and returns to `ready` if data exists else `idle`. `RETRY` is guarded by `snap.context.input !== null` and reuses `retryFromContext`, so a retry button can be disabled via `canSend({ type: 'RETRY' })`. `RESET` in `onAny` clears to `idle` with `initialData` and cancels the invoke. `OFFLINE` only flips `offline: true` in context; the actual fallback decision happens on the next `LOAD / RETRY / ONLINE`.

The per-state table is intentionally asymmetric: `idle` only handles `LOAD`; `loading / revalidating` share `activeHandlers { LOAD, CANCEL, $OK, $ERR, $TIMEOUT }`; `ready` adds `LOAD / RETRY`; `degraded / error` add `LOAD / RETRY / ONLINE`. This prevents, for example, `RETRY` with no input in `idle`, and makes auto-retry on reconnect only fire where there is something to retry.

Sources: [gui/frontend/src/lib/decision-machine/preset-async.ts:L60-L117](gui/frontend/src/lib/decision-machine/preset-async.ts#L60-L117), [gui/frontend/src/lib/decision-machine/preset-async.ts:L119-L173](gui/frontend/src/lib/decision-machine/preset-async.ts#L119-L173), [gui/frontend/src/lib/decision-machine/preset-async.ts:L175-L254](gui/frontend/src/lib/decision-machine/preset-async.ts#L175-L254)

## Confirm-gate versus confirm-undo

The two confirm presets solve different risks. Use the gate when the action is immediate and irreversible on confirm; use undo when the action can be applied optimistically and reverted within a grace window or on commit failure.

| Dimension | `createConfirmGatePreset` | `createConfirmUndoPreset` |
|---|---|---|
| States | `idle \| armed` | `idle \| confirming \| undo_window \| committing \| committed \| rolled_back \| failed` |
| Context | `{ armedKey }` | `{ payload, optimisticData, checkpoint, result, error }` |
| Confirm trigger | Second matching `TRIGGER` with same `key` | `CONFIRM` after `REQUEST`, or immediate if `requireConfirm: false` |
| Timer | `delayEffect(timerId, timeoutMs, $EXPIRED)`, default `3000`, `0` disables | `confirmTimeoutMs` for `confirming`, `undoWindowMs` for `undo_window` grace |
| Side effect | `notifyEffect(() => onConfirm(key))` synchronous callback | `invokeTask(commit)` async commit with `retry` |
| Undo | `DISARM` or expiry; no rollback | `UNDO` or `$COMMIT_ERR` calls `rollbackOptimisticData` + `onRollback` |
| Handle | Returns `ConfirmGateHandle { machine, armedKey(), isArmed(key?), arm(key), trigger(key), disarm() }` | Returns `DecisionMachineInstance` directly; UI sends `REQUEST / CONFIRM / UNDO / COMMIT_NOW / RETRY / RESET` |

The gate keeps one nullable key. `armReduction(key)` always targets `armed` with `reenter: true`, sets `{ armedKey: key }`, and schedules `$EXPIRED` when `timeoutMs > 0`. From `idle`, `TRIGGER` arms; this models a button whose first click arms it and changes its label to “Click again to confirm.” From `armed`, two `TRIGGER` rules are tried in order: if `snap.context.armedKey === ev.key`, transition to `idle`, cancel the timer, and fire `notifyEffect`; otherwise re-arm with the new key. `ARM` in `onAny` forces arming from any state, `DISARM` cancels and clears, and `$EXPIRED` clears without firing. `isArmed(key?)` checks `status() === 'armed'` plus key equality, so a list of delete buttons can each pass its row id as `TKey` and only the armed row shows the confirm affordance. A different `TRIGGER` key switches arming instead of confirming, which prevents one row’s second click from confirming another row’s action.

Undo adds an optimistic layer. `enterUndoOrCommit(prev, payload, now)` snapshots `baseline = getBaseline?.() ?? null`, computes `optimistic = buildOptimistic?.(payload, baseline) ?? null`, creates `checkpoint = createOptimisticCheckpoint(baseline, optimistic, now)`, calls `onApplyOptimistic(optimistic)` when non-null, then branches: if `undoWindowMs > 0` it enters `undo_window` with a `delayEffect(graceTimerId, undoWindowMs, $GRACE_EXPIRED)`; otherwise it enters `committing` with `commitInvokeEffect()`. From `idle`, `REQUEST` either calls that helper immediately (`requireConfirm: false`) or enters `confirming` with an optional `confirmTimeoutMs` timer. From `confirming`, `CONFIRM` requires `payload !== null` and calls the helper, `ABORT_CONFIRM` cancels back to `idle`, and `$CONFIRM_EXPIRED` silently clears. From `undo_window`, the user can `UNDO` (rollback to `rolled_back`), `COMMIT_NOW` (cancel grace timer and start commit), or let `$GRACE_EXPIRED` auto-commit. From `committing`, `$COMMIT_OK` stores `result` and clears the checkpoint, while `$COMMIT_ERR` calls `performRollback(prev, 'failed', error)`, which computes `restored = rollbackOptimisticData(checkpoint, null)`, invokes `onRollback(restored, payload)`, and cancels grace and confirm timers. From `failed`, `RETRY` rebuilds the optimistic value and checkpoint before re-invoking commit; from `committed / rolled_back`, a new `REQUEST` starts a fresh cycle.

The practical difference is timing of the real work: gate work happens synchronously inside `onConfirm` only after two matching triggers; undo work is applied to the UI immediately via `onApplyOptimistic`, held reversible for `undoWindowMs`, then committed asynchronously with automatic rollback on failure.

Sources: [gui/frontend/src/lib/decision-machine/preset-confirm-gate.ts:L42-L114](gui/frontend/src/lib/decision-machine/preset-confirm-gate.ts#L42-L114), [gui/frontend/src/lib/decision-machine/preset-confirm-undo.ts:L94-L157](gui/frontend/src/lib/decision-machine/preset-confirm-undo.ts#L94-L157), [gui/frontend/src/lib/decision-machine/preset-confirm-undo.ts:L174-L248](gui/frontend/src/lib/decision-machine/preset-confirm-undo.ts#L174-L248), [gui/frontend/src/lib/decision-machine/preset-confirm-undo.ts:L249-L352](gui/frontend/src/lib/decision-machine/preset-confirm-undo.ts#L249-L352)

## Persistence, configuration and edge cases

Machine state is persisted as a versioned JSON envelope in string storage, validated with `zod` on read. `PersistenceConfig<TState, TContext> { storageKey, version, statusSchema, contextSchema, migrations?, maxAgeMs?, syncCrossTab? }` is the single configuration point. `createDecisionMachine` calls `rehydrateFromStorage(persistence, clock.now())` before creating signals: a valid snapshot becomes the initial snapshot, while `corrupt` also sets `initialFault { kind: 'rehydrate_corrupt', reason }` and calls `onFault`. `persistToStorage(persistence, snap, now)` writes `{ version, status, context, savedAt: now }` either on every transition when `definition.persistOnTransition` is set or when a `persist` effect runs. `clearPersisted()` removes the key and sets `rehydrateOutcome` to `missing`.

Rehydration has five explicit outcomes in `RehydrateOutcome = 'hydrated' | 'migrated' | 'missing' | 'expired' | 'corrupt'`, exposed as `machine.rehydrateOutcome()` for UI banners and tests:

| Outcome | When | UI implication |
|---|---|---|
| `missing` | No value or blank string | Use `initialContext()` |
| `expired` | `now - savedAt > maxAgeMs` | Discard; treat as fresh |
| `migrated` | `envelope.version < config.version` and all `migrations[v]` succeed plus schemas pass | Use migrated snapshot |
| `hydrated` | Same version and both `statusSchema` and `contextSchema` pass | Use stored snapshot with `generation: 1` |
| `corrupt` | Invalid JSON, bad envelope, future version, missing migration, throw in migration, or schema failure | Fall back to initial and surface `rehydrate_corrupt` |

`parsePersistedSnapshot(rawJson, config, now)` enforces that order: envelope shape first via `PersistedEnvelopeSchema`, then `maxAgeMs`, then future-version rejection, then sequential `applyMigrations(startVersion, targetVersion)` where each `PersistedMigration(rawContext, rawStatus) => { context, status? }` can reshape both fields. Status and context are then validated independently; either failure is `corrupt` with `reason` `invalid status value` or `invalid context schema`. `decodeSearchState` and `encodeSearchState` reuse the same migration and schema logic for URL-encoded `{ v, s, c }` payloads, returning `null` on any mismatch instead of faulting. `loadZodPersistedOrLegacy` and `saveZodPersisted` adapt the same envelope for simple `ready`-state values with a legacy-JSON fallback.

Cross-tab sync is opt-in via `syncCrossTab: true`. When enabled, `createDecisionMachine` registers a `storage` listener that ignores events for other keys or after `dispose`, parses `ev.newValue` with the same config and clock, cancels state-scoped effects with `snapshot().generation + 1`, installs the synced snapshot with a bumped generation, sets the rehydrate outcome, and emits `SYSTEM_EVENT_REHYDRATED` through `buildSystemEvent` so presets can react. Tests use injectable `clock`, `scheduler`, and `random` plus `initialOnline` to deterministically control `savedAt`, `updatedAt`, retry delays, and offline branches without browser APIs. Fault visibility comes from `lastFault()` and the bounded `trace()` list: look for `loop_limit` when a reducer emits events cyclically, `predicate_error` when a `waitFor` predicate throws, `effect_throw` when `notifyEffect` throws, and `disposed` when sending after `dispose()`.

Sources: [gui/frontend/src/lib/decision-machine/persistence.ts:L27-L43](gui/frontend/src/lib/decision-machine/persistence.ts#L27-L43), [gui/frontend/src/lib/decision-machine/persistence.ts:L70-L134](gui/frontend/src/lib/decision-machine/persistence.ts#L70-L134), [gui/frontend/src/lib/decision-machine/create-decision-machine.ts:L366-L406](gui/frontend/src/lib/decision-machine/create-decision-machine.ts#L366-L406), [gui/frontend/src/lib/decision-machine/effects.ts:L286-L348](gui/frontend/src/lib/decision-machine/effects.ts#L286-L348)
