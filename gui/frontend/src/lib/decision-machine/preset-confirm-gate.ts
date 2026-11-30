import {
  createDecisionMachine,
  type CreateDecisionMachineOptions,
  type DecisionMachineInstance,
} from './create-decision-machine';
import { cancelEffect, delayEffect, notifyEffect } from './types';

export type ConfirmGateState = 'idle' | 'armed';

export interface ConfirmGateContext<TKey> {
  readonly armedKey: TKey | null;
}

export type ConfirmGateEvent<TKey> =
  | { readonly type: 'ARM'; readonly key: TKey }
  | { readonly type: 'TRIGGER'; readonly key: TKey }
  | { readonly type: 'DISARM' }
  | { readonly type: '$EXPIRED' };

export interface ConfirmGatePresetOptions<TKey> extends Omit<
  CreateDecisionMachineOptions<ConfirmGateState, ConfirmGateContext<TKey>, ConfirmGateEvent<TKey>>,
  'buildSystemEvent'
> {
  readonly id: string;
  readonly timeoutMs?: number;
  readonly onConfirm: (key: TKey) => void;
}

export interface ConfirmGateHandle<TKey> {
  readonly machine: DecisionMachineInstance<
    ConfirmGateState,
    ConfirmGateContext<TKey>,
    ConfirmGateEvent<TKey>
  >;
  readonly armedKey: () => TKey | null;
  readonly isArmed: (key?: TKey) => boolean;
  readonly arm: (key: TKey) => void;
  readonly trigger: (key: TKey) => void;
  readonly disarm: () => void;
}

export function createConfirmGatePreset<TKey = string>(
  options: ConfirmGatePresetOptions<TKey>,
): ConfirmGateHandle<TKey> {
  const timerId = `${options.id}:confirm-gate-timer`;
  const timeoutMs = options.timeoutMs ?? 3000;

  const armReduction = (key: TKey) => ({
    target: 'armed' as const,
    reenter: true,
    context: { armedKey: key },
    effects:
      timeoutMs > 0
        ? [delayEffect<ConfirmGateEvent<TKey>>(timerId, timeoutMs, { type: '$EXPIRED' })]
        : [],
  });

  const machine = createDecisionMachine<
    ConfirmGateState,
    ConfirmGateContext<TKey>,
    ConfirmGateEvent<TKey>
  >(
    {
      id: options.id,
      initial: 'idle',
      initialContext: () => ({ armedKey: null }),
      states: {
        idle: {
          on: {
            TRIGGER: {
              reduce: (_snap, ev) => armReduction(ev.key),
            },
          },
        },
        armed: {
          on: {
            TRIGGER: [
              {
                guard: (snap, ev) => snap.context.armedKey === ev.key,
                target: 'idle',
                reduce: (_snap, ev) => ({
                  context: { armedKey: null },
                  effects: [
                    cancelEffect(timerId),
                    notifyEffect(() => options.onConfirm(ev.key), `${options.id}:confirm`),
                  ],
                }),
              },
              {
                reduce: (_snap, ev) => armReduction(ev.key),
              },
            ],
            $EXPIRED: {
              target: 'idle',
              reduce: () => ({ context: { armedKey: null } }),
            },
          },
        },
      },
      onAny: {
        ARM: {
          reduce: (_snap, ev) => armReduction(ev.key),
        },
        DISARM: {
          target: 'idle',
          reduce: () => ({
            context: { armedKey: null },
            effects: [cancelEffect(timerId)],
          }),
        },
      },
    },
    options,
  );

  return {
    machine,
    armedKey: () => machine.context().armedKey,
    isArmed: (key?: TKey) => {
      if (machine.status() !== 'armed') {
        return false;
      }
      if (key === undefined) {
        return machine.context().armedKey !== null;
      }
      return machine.context().armedKey === key;
    },
    arm: (key: TKey) => {
      machine.send({ type: 'ARM', key });
    },
    trigger: (key: TKey) => {
      machine.send({ type: 'TRIGGER', key });
    },
    disarm: () => {
      machine.send({ type: 'DISARM' });
    },
  };
}
