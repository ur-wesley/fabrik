import { createDecisionMachine, type DecisionMachineInstance } from '../../lib/decision-machine';
import type {
  CanvasQuestionField,
  CanvasQuestionRequest,
  CanvasQuestionWhen,
} from '../../types/canvas';

export type NormalizedQuestionFieldType =
  | 'boolean'
  | 'multiselect'
  | 'number'
  | 'integer'
  | 'string';

export function normalizeQuestionFieldType(
  rawType: string | undefined | null,
): NormalizedQuestionFieldType {
  const norm = (rawType ?? '').trim().toLowerCase();
  if (
    norm === 'boolean' ||
    norm === 'bool' ||
    norm === 'confirm' ||
    norm === 'yesno' ||
    norm === 'yes_no'
  ) {
    return 'boolean';
  }
  if (
    norm === 'multiselect' ||
    norm === 'multi_select' ||
    norm === 'multi-select' ||
    norm === 'multi' ||
    norm === 'checkbox' ||
    norm === 'checkboxes' ||
    norm === 'array'
  ) {
    return 'multiselect';
  }
  if (norm === 'integer' || norm === 'int') {
    return 'integer';
  }
  if (norm === 'number' || norm === 'float' || norm === 'decimal') {
    return 'number';
  }
  // 'string', 'text', 'textarea', 'select', 'single', 'single_select',
  // 'single-select', 'radio', 'choice', 'enum', 'dropdown', '', or unknown
  return 'string';
}

export function questionOptionValue(opt: {
  readonly value?: string;
  readonly label?: string;
}): string {
  const v = (opt.value ?? '').trim();
  return v !== '' ? (opt.value ?? '') : (opt.label ?? '');
}

export function questionOptionLabel(opt: {
  readonly value?: string;
  readonly label?: string;
}): string {
  const l = (opt.label ?? '').trim();
  return l !== '' ? (opt.label ?? '') : (opt.value ?? '');
}

export function isQuestionFieldVisible(
  field: CanvasQuestionField,
  answers: Readonly<Record<string, unknown>>,
): boolean {
  if (field.hidden) {
    return false;
  }
  const rules: readonly CanvasQuestionWhen[] = field.when ?? [];
  for (const rule of rules) {
    const actual = answers[rule.key];
    if (rule.op === 'eq' && actual !== rule.value) {
      return false;
    }
    if (rule.op === 'neq' && actual === rule.value) {
      return false;
    }
  }
  return true;
}

export function initialAnswersForQuestion(
  question: CanvasQuestionRequest,
): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const field of question.fields ?? []) {
    if (field.default !== undefined && field.default !== null) {
      out[field.key] = field.default;
      continue;
    }
    const kind = normalizeQuestionFieldType(field.type);
    if (kind === 'multiselect') {
      out[field.key] = [];
    } else if (kind === 'boolean') {
      out[field.key] = false;
    } else {
      out[field.key] = '';
    }
  }
  return out;
}

export function isQuestionAnswerProvided(field: CanvasQuestionField, value: unknown): boolean {
  const kind = normalizeQuestionFieldType(field.type);
  if (kind === 'boolean') {
    return typeof value === 'boolean';
  }
  if (kind === 'multiselect') {
    return Array.isArray(value) && value.length > 0;
  }
  if (kind === 'number' || kind === 'integer') {
    return typeof value === 'number' && !Number.isNaN(value);
  }
  return typeof value === 'string' && value.trim() !== '';
}

export function visibleQuestionFields(
  question: CanvasQuestionRequest,
  answers: Readonly<Record<string, unknown>>,
): readonly CanvasQuestionField[] {
  return (question.fields ?? []).filter((field) => isQuestionFieldVisible(field, answers));
}

function clampQuestionStep(index: number, totalVisible: number): number {
  if (totalVisible <= 0) {
    return 0;
  }
  return Math.max(0, Math.min(index, totalVisible - 1));
}

function pruneHiddenQuestionFields(
  question: CanvasQuestionRequest,
  candidateAnswers: Readonly<Record<string, unknown>>,
  candidateDrafts: Readonly<Record<string, string>>,
): {
  readonly answers: Record<string, unknown>;
  readonly customDrafts: Record<string, string>;
} {
  const defaults = initialAnswersForQuestion(question);
  let nextAnswers: Record<string, unknown> = { ...candidateAnswers };
  let nextDrafts: Record<string, string> = { ...candidateDrafts };

  for (const field of question.fields ?? []) {
    if (!isQuestionFieldVisible(field, nextAnswers)) {
      nextAnswers = { ...nextAnswers, [field.key]: defaults[field.key] };
      if (nextDrafts[field.key] !== undefined) {
        const { [field.key]: _removed, ...rest } = nextDrafts;
        nextDrafts = rest;
      }
    }
  }
  return { answers: nextAnswers, customDrafts: nextDrafts };
}

export type QuestionWizardState = 'editing';

export interface QuestionWizardContext {
  readonly question: CanvasQuestionRequest;
  readonly answers: Record<string, unknown>;
  readonly customDrafts: Record<string, string>;
  readonly stepIndex: number;
}

export type QuestionWizardEvent =
  | { readonly type: 'SYNC_QUESTION'; readonly question: CanvasQuestionRequest }
  | { readonly type: 'SET_VALUE'; readonly key: string; readonly value: unknown }
  | {
      readonly type: 'SELECT_AND_ADVANCE';
      readonly key: string;
      readonly value: unknown;
    }
  | { readonly type: 'SET_CUSTOM_DRAFT'; readonly key: string; readonly value: string }
  | { readonly type: 'TOGGLE_MULTI'; readonly key: string; readonly optionValue: string }
  | { readonly type: 'NEXT' }
  | { readonly type: 'BACK' };

export function createQuestionWizardMachine(
  initialQuestion: CanvasQuestionRequest,
): DecisionMachineInstance<QuestionWizardState, QuestionWizardContext, QuestionWizardEvent> {
  const applyAnswers = (
    ctx: QuestionWizardContext,
    rawAnswers: Record<string, unknown>,
    rawDrafts: Record<string, string>,
  ): QuestionWizardContext => {
    const pruned = pruneHiddenQuestionFields(ctx.question, rawAnswers, rawDrafts);
    const visible = visibleQuestionFields(ctx.question, pruned.answers);
    return {
      ...ctx,
      answers: pruned.answers,
      customDrafts: pruned.customDrafts,
      stepIndex: clampQuestionStep(ctx.stepIndex, visible.length),
    };
  };

  return createDecisionMachine<QuestionWizardState, QuestionWizardContext, QuestionWizardEvent>({
    id: `question-wizard:${initialQuestion.id}`,
    initial: 'editing',
    initialContext: () => ({
      question: initialQuestion,
      answers: initialAnswersForQuestion(initialQuestion),
      customDrafts: {},
      stepIndex: 0,
    }),
    states: {
      editing: {
        on: {
          SYNC_QUESTION: {
            reenter: true,
            reduce: (_snap, ev) => ({
              context: {
                question: ev.question,
                answers: initialAnswersForQuestion(ev.question),
                customDrafts: {},
                stepIndex: 0,
              },
            }),
          },
          SET_VALUE: {
            reduce: (snap, ev) => ({
              context: applyAnswers(
                snap.context,
                { ...snap.context.answers, [ev.key]: ev.value },
                snap.context.customDrafts,
              ),
            }),
          },
          SELECT_AND_ADVANCE: {
            reduce: (snap, ev) => {
              const next = applyAnswers(
                snap.context,
                { ...snap.context.answers, [ev.key]: ev.value },
                snap.context.customDrafts,
              );
              const visible = visibleQuestionFields(next.question, next.answers);
              const clampedStep = clampQuestionStep(snap.context.stepIndex, visible.length);
              const canAdvance = snap.context.stepIndex < visible.length - 1;
              return {
                context: {
                  ...next,
                  stepIndex: canAdvance
                    ? clampQuestionStep(clampedStep + 1, visible.length)
                    : clampedStep,
                },
              };
            },
          },
          SET_CUSTOM_DRAFT: {
            reduce: (snap, ev) => {
              const field = (snap.context.question.fields ?? []).find((f) => f.key === ev.key);
              if (field !== undefined && normalizeQuestionFieldType(field.type) === 'multiselect') {
                const cur = snap.context.answers[ev.key];
                const existing = Array.isArray(cur)
                  ? cur.filter((item): item is string => typeof item === 'string')
                  : [];
                const prevDraft = (snap.context.customDrafts[ev.key] ?? '').trim();
                const optionValues = new Set(
                  (field.options ?? []).map((opt) => questionOptionValue(opt)),
                );
                const base =
                  prevDraft !== '' && !optionValues.has(prevDraft)
                    ? existing.filter((entry) => entry !== prevDraft)
                    : existing;
                const nextDraft = ev.value.trim();
                const nextArray =
                  nextDraft !== '' && !base.includes(nextDraft) ? [...base, nextDraft] : base;
                return {
                  context: applyAnswers(
                    snap.context,
                    { ...snap.context.answers, [ev.key]: nextArray },
                    { ...snap.context.customDrafts, [ev.key]: ev.value },
                  ),
                };
              }
              return {
                context: applyAnswers(
                  snap.context,
                  { ...snap.context.answers, [ev.key]: ev.value },
                  { ...snap.context.customDrafts, [ev.key]: ev.value },
                ),
              };
            },
          },
          TOGGLE_MULTI: {
            reduce: (snap, ev) => {
              const cur = snap.context.answers[ev.key];
              const existing = Array.isArray(cur)
                ? cur.filter((item): item is string => typeof item === 'string')
                : [];
              const next = existing.includes(ev.optionValue)
                ? existing.filter((entry) => entry !== ev.optionValue)
                : [...existing, ev.optionValue];
              return {
                context: applyAnswers(
                  snap.context,
                  { ...snap.context.answers, [ev.key]: next },
                  snap.context.customDrafts,
                ),
              };
            },
          },
          NEXT: {
            reduce: (snap) => {
              const visible = visibleQuestionFields(snap.context.question, snap.context.answers);
              const idx = clampQuestionStep(snap.context.stepIndex, visible.length);
              const active = visible[idx];
              if (
                active === undefined ||
                (active.required &&
                  !isQuestionAnswerProvided(active, snap.context.answers[active.key]))
              ) {
                return {};
              }
              return {
                context: {
                  ...snap.context,
                  stepIndex: clampQuestionStep(idx + 1, visible.length),
                },
              };
            },
          },
          BACK: {
            reduce: (snap) => {
              const visible = visibleQuestionFields(snap.context.question, snap.context.answers);
              return {
                context: {
                  ...snap.context,
                  stepIndex: clampQuestionStep(snap.context.stepIndex - 1, visible.length),
                },
              };
            },
          },
        },
      },
    },
  });
}

export function buildQuestionSubmissionPayload(
  question: CanvasQuestionRequest,
  answers: Readonly<Record<string, unknown>>,
): Record<string, unknown> {
  const payload: Record<string, unknown> = {};
  for (const field of visibleQuestionFields(question, answers)) {
    const val = answers[field.key];
    if (field.required || isQuestionAnswerProvided(field, val)) {
      payload[field.key] = val;
    }
  }
  return payload;
}
