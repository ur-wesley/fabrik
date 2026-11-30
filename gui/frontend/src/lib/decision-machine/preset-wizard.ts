import type { ZodType } from 'zod';
import {
  createDecisionMachine,
  type CreateDecisionMachineOptions,
  type DecisionMachineInstance,
} from './create-decision-machine';
import type { AsyncTaskReturn, MachineDefinition } from './types';
import { cancelEffect, errorMessageOf, invokeTask } from './types';

export type WizardDecisionState = 'editing' | 'submitting' | 'submitted' | 'error';

export interface WizardStepSpec<TAnswers extends Record<string, unknown>> {
  readonly id: string;
  readonly when?: (answers: TAnswers) => boolean;
  readonly fields?: readonly (keyof TAnswers)[];
  readonly schema?: ZodType;
}

export interface WizardDecisionContext<TAnswers extends Record<string, unknown>, TResult> {
  readonly answers: TAnswers;
  readonly stepIndex: number;
  readonly dirty: boolean;
  readonly fieldErrors: Readonly<Record<string, string>>;
  readonly submitError: string | null;
  readonly result: TResult | null;
}

export type WizardDecisionEvent<TAnswers extends Record<string, unknown>, TResult> =
  | {
      readonly type: 'SET_FIELD';
      readonly key: keyof TAnswers;
      readonly value: TAnswers[keyof TAnswers];
    }
  | { readonly type: 'PATCH'; readonly patch: Partial<TAnswers> }
  | { readonly type: 'NEXT' }
  | { readonly type: 'BACK' }
  | { readonly type: 'GOTO'; readonly stepIndex: number }
  | { readonly type: 'SUBMIT' }
  | { readonly type: 'RESET' }
  | { readonly type: '$SUBMIT_OK'; readonly result: TResult }
  | { readonly type: '$SUBMIT_ERR'; readonly error: string };

export interface WizardDecisionPresetOptions<
  TAnswers extends Record<string, unknown>,
  TResult,
> extends Omit<
  CreateDecisionMachineOptions<
    WizardDecisionState,
    WizardDecisionContext<TAnswers, TResult>,
    WizardDecisionEvent<TAnswers, TResult>
  >,
  'buildSystemEvent'
> {
  readonly id: string;
  readonly initialAnswers: TAnswers;
  readonly steps: readonly WizardStepSpec<TAnswers>[];
  readonly submit: (answers: TAnswers, signal: AbortSignal) => AsyncTaskReturn<TResult>;
}

export function visibleWizardSteps<TAnswers extends Record<string, unknown>>(
  steps: readonly WizardStepSpec<TAnswers>[],
  answers: TAnswers,
): readonly WizardStepSpec<TAnswers>[] {
  return steps.filter((step) => (step.when === undefined ? true : step.when(answers)));
}

function pruneHiddenAnswers<TAnswers extends Record<string, unknown>>(
  steps: readonly WizardStepSpec<TAnswers>[],
  initialAnswers: TAnswers,
  candidate: TAnswers,
): TAnswers {
  let next: TAnswers = candidate;
  for (const step of steps) {
    const visible = step.when === undefined ? true : step.when(next);
    if (!visible && step.fields !== undefined) {
      let updated = next;
      for (const field of step.fields) {
        updated = { ...updated, [field]: initialAnswers[field] };
      }
      next = updated;
    }
  }
  return next;
}

function clampStepIndex(index: number, visibleCount: number): number {
  if (visibleCount <= 0) {
    return 0;
  }
  return Math.max(0, Math.min(index, visibleCount - 1));
}

function validateStep<TAnswers extends Record<string, unknown>>(
  step: WizardStepSpec<TAnswers> | undefined,
  answers: TAnswers,
): Readonly<Record<string, string>> {
  if (step === undefined || step.schema === undefined) {
    return {};
  }
  const parsed = step.schema.safeParse(answers);
  if (parsed.success) {
    return {};
  }
  const errors: Record<string, string> = {};
  for (const issue of parsed.error.issues) {
    const pathKey = issue.path.length > 0 ? issue.path.join('.') : step.id;
    if (errors[pathKey] === undefined) {
      errors[pathKey] = issue.message;
    }
  }
  return errors;
}

export function createWizardDecisionPreset<TAnswers extends Record<string, unknown>, TResult>(
  options: WizardDecisionPresetOptions<TAnswers, TResult>,
): DecisionMachineInstance<
  WizardDecisionState,
  WizardDecisionContext<TAnswers, TResult>,
  WizardDecisionEvent<TAnswers, TResult>
> {
  const submitInvokeId = `${options.id}:submit`;

  const applyAnswerUpdate = (
    prev: WizardDecisionContext<TAnswers, TResult>,
    candidate: TAnswers,
  ): WizardDecisionContext<TAnswers, TResult> => {
    const pruned = pruneHiddenAnswers(options.steps, options.initialAnswers, candidate);
    const visible = visibleWizardSteps(options.steps, pruned);
    return {
      ...prev,
      answers: pruned,
      stepIndex: clampStepIndex(prev.stepIndex, visible.length),
      dirty: true,
      fieldErrors: {},
      submitError: null,
    };
  };

  const submitInvoke = () =>
    invokeTask<
      WizardDecisionContext<TAnswers, TResult>,
      WizardDecisionEvent<TAnswers, TResult>,
      TResult
    >({
      id: submitInvokeId,
      cancelPrevious: true,
      run: (ctx, signal) => options.submit(ctx.answers, signal),
      onOk: (result) => ({ type: '$SUBMIT_OK', result }),
      onErr: (err) => ({ type: '$SUBMIT_ERR', error: errorMessageOf(err) }),
    });

  const editingHandlers = {
    SET_FIELD: {
      reduce: (
        snap: { readonly context: WizardDecisionContext<TAnswers, TResult> },
        ev: Extract<WizardDecisionEvent<TAnswers, TResult>, { readonly type: 'SET_FIELD' }>,
      ) => ({
        context: applyAnswerUpdate(snap.context, {
          ...snap.context.answers,
          [ev.key]: ev.value,
        }),
      }),
    },
    PATCH: {
      reduce: (
        snap: { readonly context: WizardDecisionContext<TAnswers, TResult> },
        ev: Extract<WizardDecisionEvent<TAnswers, TResult>, { readonly type: 'PATCH' }>,
      ) => ({
        context: applyAnswerUpdate(snap.context, {
          ...snap.context.answers,
          ...ev.patch,
        }),
      }),
    },
    NEXT: {
      reduce: (snap: { readonly context: WizardDecisionContext<TAnswers, TResult> }) => {
        const visible = visibleWizardSteps(options.steps, snap.context.answers);
        const current = visible[snap.context.stepIndex];
        const errors = validateStep(current, snap.context.answers);
        if (Object.keys(errors).length > 0) {
          return {
            context: { ...snap.context, fieldErrors: errors },
          };
        }
        return {
          context: {
            ...snap.context,
            stepIndex: clampStepIndex(snap.context.stepIndex + 1, visible.length),
            fieldErrors: {},
          },
        };
      },
    },
    BACK: {
      reduce: (snap: { readonly context: WizardDecisionContext<TAnswers, TResult> }) => {
        const visible = visibleWizardSteps(options.steps, snap.context.answers);
        return {
          context: {
            ...snap.context,
            stepIndex: clampStepIndex(snap.context.stepIndex - 1, visible.length),
            fieldErrors: {},
          },
        };
      },
    },
    GOTO: {
      reduce: (
        snap: { readonly context: WizardDecisionContext<TAnswers, TResult> },
        ev: Extract<WizardDecisionEvent<TAnswers, TResult>, { readonly type: 'GOTO' }>,
      ) => {
        const visible = visibleWizardSteps(options.steps, snap.context.answers);
        return {
          context: {
            ...snap.context,
            stepIndex: clampStepIndex(ev.stepIndex, visible.length),
            fieldErrors: {},
          },
        };
      },
    },
    SUBMIT: {
      reduce: (snap: { readonly context: WizardDecisionContext<TAnswers, TResult> }) => {
        const visible = visibleWizardSteps(options.steps, snap.context.answers);
        let mergedErrors: Record<string, string> = {};
        let firstBadIdx = -1;
        for (let i = 0; i < visible.length; i += 1) {
          const stepErrors = validateStep(visible[i], snap.context.answers);
          if (Object.keys(stepErrors).length > 0) {
            if (firstBadIdx < 0) {
              firstBadIdx = i;
            }
            mergedErrors = { ...mergedErrors, ...stepErrors };
          }
        }
        if (firstBadIdx >= 0) {
          return {
            target: 'editing' as const,
            context: {
              ...snap.context,
              stepIndex: firstBadIdx,
              fieldErrors: mergedErrors,
            },
          };
        }
        return {
          target: 'submitting' as const,
          context: {
            ...snap.context,
            fieldErrors: {},
            submitError: null,
          },
          effects: [submitInvoke()],
        };
      },
    },
  };

  const definition: MachineDefinition<
    WizardDecisionState,
    WizardDecisionContext<TAnswers, TResult>,
    WizardDecisionEvent<TAnswers, TResult>
  > = {
    id: options.id,
    initial: 'editing',
    initialContext: () => ({
      answers: { ...options.initialAnswers },
      stepIndex: 0,
      dirty: false,
      fieldErrors: {},
      submitError: null,
      result: null,
    }),
    states: {
      editing: { on: editingHandlers },
      submitting: {
        on: {
          $SUBMIT_OK: {
            target: 'submitted',
            reduce: (snap, ev) => ({
              context: {
                ...snap.context,
                dirty: false,
                result: ev.result,
                submitError: null,
              },
            }),
          },
          $SUBMIT_ERR: {
            target: 'error',
            reduce: (snap, ev) => ({
              context: {
                ...snap.context,
                submitError: ev.error,
              },
            }),
          },
        },
      },
      submitted: {
        on: {
          SET_FIELD: {
            target: 'editing',
            reduce: editingHandlers.SET_FIELD.reduce,
          },
        },
      },
      error: { on: editingHandlers },
    },
    onAny: {
      RESET: {
        target: 'editing',
        reenter: true,
        reduce: () => ({
          context: {
            answers: { ...options.initialAnswers },
            stepIndex: 0,
            dirty: false,
            fieldErrors: {},
            submitError: null,
            result: null,
          },
          effects: [cancelEffect(submitInvokeId)],
        }),
      },
    },
  };

  return createDecisionMachine(definition, options);
}
