import {
  cancelEffect,
  createAsyncDecisionPreset,
  createDecisionMachine,
  debounceEffect,
  errorMessageOf,
  invokeTask,
} from '../../lib/decision-machine';
import { api } from '../../lib/api';
import {
  fetchGraphSnapshot,
  fetchGraphStatus,
  invalidateCodegraphQueries,
} from '../../lib/queries';
import type { GraphStatus, SmartResult, SnapshotResult } from '../../types/graph';

const SMART_DEBOUNCE_MS = 300;

export interface SmartSearchParams {
  readonly repo: string;
  readonly query: string;
  readonly budget: number;
  readonly nodes: number;
  readonly snip: boolean;
}

type SmartState = 'idle' | 'debouncing' | 'loading' | 'ready' | 'error';

interface SmartContext {
  readonly params: SmartSearchParams | null;
  readonly data: SmartResult | null;
  readonly error: string | null;
}

type SmartEvent =
  | { readonly type: 'SEARCH'; readonly params: SmartSearchParams }
  | { readonly type: 'RUN_NOW'; readonly params: SmartSearchParams }
  | { readonly type: 'CLEAR' }
  | { readonly type: '$DEBOUNCE_FIRE'; readonly params: SmartSearchParams }
  | { readonly type: '$OK'; readonly data: SmartResult }
  | { readonly type: '$ERR'; readonly error: string };

const SMART_DEBOUNCE_ID = 'lookup:smart-debounce';
const SMART_INVOKE_ID = 'lookup:smart-invoke';

function createSmartMachine() {
  const invokeSmart = (params: SmartSearchParams) =>
    invokeTask<SmartContext, SmartEvent, SmartResult>({
      id: SMART_INVOKE_ID,
      cancelPrevious: true,
      run: async () => {
        const res = await api.graphSmart(params.repo, params.query, {
          budget: params.budget,
          nodes: params.nodes,
          snip: params.snip,
        });
        if (!res.isOk()) {
          throw new Error(res.error.message);
        }
        return res.value;
      },
      onOk: (data) => ({ type: '$OK', data }),
      onErr: (err) => ({ type: '$ERR', error: errorMessageOf(err) }),
    });

  return createDecisionMachine<SmartState, SmartContext, SmartEvent>({
    id: 'lookup:smart-search',
    initial: 'idle',
    initialContext: () => ({ params: null, data: null, error: null }),
    states: {
      idle: { on: {} },
      debouncing: {
        on: {
          $DEBOUNCE_FIRE: {
            target: 'loading',
            reduce: (snap, ev) => ({
              context: { params: ev.params, data: snap.context.data, error: null },
              effects: [invokeSmart(ev.params)],
            }),
          },
        },
      },
      loading: {
        on: {
          $OK: {
            target: 'ready',
            reduce: (snap, ev) => ({
              context: { ...snap.context, data: ev.data, error: null },
            }),
          },
          $ERR: {
            target: 'error',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: ev.error },
            }),
          },
        },
      },
      ready: { on: {} },
      error: { on: {} },
    },
    onAny: {
      SEARCH: {
        target: 'debouncing',
        reenter: true,
        reduce: (snap, ev) => ({
          context: { ...snap.context, params: ev.params, error: null },
          effects: [
            cancelEffect(SMART_INVOKE_ID),
            debounceEffect<SmartEvent>({
              id: SMART_DEBOUNCE_ID,
              ms: SMART_DEBOUNCE_MS,
              event: { type: '$DEBOUNCE_FIRE', params: ev.params },
            }),
          ],
        }),
      },
      RUN_NOW: {
        target: 'loading',
        reenter: true,
        reduce: (snap, ev) => ({
          context: { ...snap.context, params: ev.params, error: null },
          effects: [cancelEffect(SMART_DEBOUNCE_ID), invokeSmart(ev.params)],
        }),
      },
      CLEAR: {
        target: 'idle',
        reenter: true,
        reduce: () => ({
          context: { params: null, data: null, error: null },
          effects: [cancelEffect(SMART_DEBOUNCE_ID), cancelEffect(SMART_INVOKE_ID)],
        }),
      },
    },
  });
}

export function createLookupMachines(options: {
  readonly onSnapshotError: (message: string) => void;
}) {
  const smartMachine = createSmartMachine();

  const snapshotMachine = createAsyncDecisionPreset<
    { readonly repoPath: string; readonly fresh?: boolean },
    SnapshotResult
  >({
    id: 'lookup:snapshot',
    run: ({ repoPath, fresh }) => fetchGraphSnapshot(repoPath, false, { fresh }),
    onTransition: (entry, snap) => {
      if (entry.eventType === '$ERR' && snap.context.error !== null) {
        options.onSnapshotError(snap.context.error);
      }
    },
  });

  const statusMachine = createAsyncDecisionPreset<
    { readonly repoPath: string; readonly fresh?: boolean },
    GraphStatus
  >({
    id: 'lookup:status',
    run: ({ repoPath, fresh }) => {
      if (fresh === true) {
        invalidateCodegraphQueries(repoPath);
      }
      return fetchGraphStatus(repoPath, { fresh });
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null && snap.context.input !== null) {
        if (snap.context.data.indexed) {
          snapshotMachine.send({
            type: 'LOAD',
            input: { repoPath: snap.context.input.repoPath, fresh: snap.context.input.fresh },
          });
        } else {
          snapshotMachine.send({ type: 'RESET' });
        }
      } else if (entry.eventType === '$ERR') {
        snapshotMachine.send({ type: 'RESET' });
      }
    },
  });

  const inspectMachine = createAsyncDecisionPreset<(signal: AbortSignal) => Promise<void>, boolean>(
    {
      id: 'lookup:inspect',
      run: async (task, signal) => {
        await task(signal);
        return true;
      },
    },
  );

  const buildMachine = createAsyncDecisionPreset<(signal: AbortSignal) => Promise<void>, boolean>({
    id: 'lookup:build-ops',
    run: async (task, signal) => {
      await task(signal);
      return true;
    },
  });

  const resetAll = (): void => {
    smartMachine.send({ type: 'CLEAR' });
    statusMachine.send({ type: 'RESET' });
    snapshotMachine.send({ type: 'RESET' });
    inspectMachine.send({ type: 'RESET' });
    buildMachine.send({ type: 'RESET' });
  };

  return {
    smartMachine,
    statusMachine,
    snapshotMachine,
    inspectMachine,
    buildMachine,
    resetAll,
  };
}
