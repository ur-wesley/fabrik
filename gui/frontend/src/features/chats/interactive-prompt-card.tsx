import { For, Show, createEffect, createMemo, untrack, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { cn } from '../../lib/utils';
import { TruncateTip } from '../../components/ui/action-tooltip';
import { RowButton } from '../../components/ui/row-button';
import {
  buildQuestionSubmissionPayload,
  createQuestionWizardMachine,
  isQuestionAnswerProvided,
  visibleQuestionFields,
} from './question-wizard-machine';
import type {
  CanvasFieldRecommendation,
  CanvasPermissionRequest,
  CanvasQuestionField,
  CanvasQuestionRecommendation,
  CanvasQuestionRequest,
} from '../../types/canvas';

export interface InteractiveQuestionCardProps {
  readonly question: CanvasQuestionRequest;
  readonly busy?: boolean;
  readonly recommendation?: CanvasQuestionRecommendation | null;
  readonly recommending?: boolean;
  readonly onSubmit: (formID: string, answers: Record<string, unknown>) => void;
  readonly onReject: (formID: string) => void;
}

export interface InteractivePermissionCardProps {
  readonly permission: CanvasPermissionRequest;
  readonly busy?: boolean;
  readonly onReply: (requestID: string, decision: 'once' | 'always' | 'reject') => void;
}

function optionRowClass(selected: boolean, recommended: boolean): string {
  if (selected) {
    return 'border-accent bg-accent/12 text-fg';
  }
  if (recommended) {
    return 'border-accent/45 bg-field text-fg hover:border-accent';
  }
  return 'border-line bg-field text-fg hover:border-accent/40';
}

function stringInputValue(
  hasOptions: boolean,
  customDraft: string | undefined,
  currentVal: unknown,
): string {
  if (hasOptions) {
    return customDraft ?? '';
  }
  return typeof currentVal === 'string' ? currentVal : '';
}

export function InteractiveQuestionCard(props: InteractiveQuestionCardProps): JSX.Element {
  const wizard = createQuestionWizardMachine(untrack(() => props.question));

  createEffect(() => {
    const q = props.question;
    if (wizard.context().question !== q) {
      wizard.send({ type: 'SYNC_QUESTION', question: q });
    }
  });

  const answers = () => wizard.context().answers;
  const customDrafts = () => wizard.context().customDrafts;

  const visibleFields = createMemo(() => visibleQuestionFields(props.question, answers()));

  const clampedStep = createMemo(() => {
    const total = visibleFields().length;
    if (total <= 0) {
      return 0;
    }
    const idx = wizard.context().stepIndex;
    return idx >= total ? total - 1 : Math.max(0, idx);
  });

  const activeField = createMemo<CanvasQuestionField | undefined>(
    () => visibleFields()[clampedStep()],
  );

  const isLastStep = createMemo(() => clampedStep() >= visibleFields().length - 1);

  const canAdvanceCurrent = createMemo(() => {
    if (props.busy) {
      return false;
    }
    const field = activeField();
    if (field === undefined) {
      return false;
    }
    if (field.required && !isQuestionAnswerProvided(field, answers()[field.key])) {
      return false;
    }
    return true;
  });

  const canSubmit = createMemo(() => {
    if (props.busy) {
      return false;
    }
    const current = answers();
    for (const field of visibleFields()) {
      if (field.required && !isQuestionAnswerProvided(field, current[field.key])) {
        return false;
      }
    }
    return true;
  });

  const setFieldValue = (key: string, value: unknown): void => {
    wizard.send({ type: 'SET_VALUE', key, value });
  };

  const toggleMultiOption = (key: string, optionValue: string): void => {
    wizard.send({ type: 'TOGGLE_MULTI', key, optionValue });
  };

  const handleSubmit = (event: SubmitEvent): void => {
    event.preventDefault();
    if (!isLastStep()) {
      if (canAdvanceCurrent()) {
        wizard.send({ type: 'NEXT' });
      }
      return;
    }
    if (!canSubmit()) {
      return;
    }
    props.onSubmit(props.question.id, buildQuestionSubmissionPayload(props.question, answers()));
  };

  return (
    <form
      onSubmit={handleSubmit}
      class="surface-floating pointer-events-auto mx-auto mb-2 w-full max-w-3xl rounded-floating p-3"
    >
      <div class="flex items-start justify-between gap-2">
        <div class="flex min-w-0 items-center gap-2">
          <p class="text-title text-fg">{props.question.title}</p>
          <Show when={visibleFields().length > 1}>
            <span class="shrink-0 rounded-pill border border-line bg-field px-2 py-0.5 text-code text-muted">
              {clampedStep() + 1} / {visibleFields().length}
            </span>
          </Show>
          <Show when={props.recommending}>
            <span class="shrink-0 rounded-pill border border-line bg-field px-2 py-0.5 text-meta">
              Asking Jev…
            </span>
          </Show>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={props.busy}
          onClick={() => props.onReject(props.question.id)}
        >
          Dismiss
        </Button>
      </div>

      <Show when={activeField()} keyed>
        {(field) => {
          const options = () => field.options ?? [];
          const currentVal = () => answers()[field.key];
          const fieldRec = (): CanvasFieldRecommendation | undefined =>
            props.recommendation?.fields?.[field.key];
          const recConfidenceLabel = (optVal?: string): string => {
            const rec = fieldRec();
            if (rec === undefined) {
              return '';
            }
            const prob =
              optVal !== undefined
                ? (rec.probabilities?.[optVal] ?? rec.confidence)
                : rec.confidence;
            if (typeof prob === 'number' && prob > 0) {
              return `Jev · ${Math.round(prob * 100)}%`;
            }
            return 'Jev';
          };
          const isOptionRecommended = (optVal: string): boolean => {
            const rec = fieldRec();
            if (rec === undefined) {
              return false;
            }
            if (rec.recommended_value === optVal) {
              return true;
            }
            return (rec.recommended_values ?? []).includes(optVal);
          };
          const isOptionSelected = (val: string): boolean => {
            const cur = currentVal();
            if (field.type === 'multiselect') {
              return Array.isArray(cur) && cur.includes(val);
            }
            return cur === val;
          };

          return (
            <div class="mt-2.5 flex flex-col gap-1.5">
              <div class="flex items-baseline justify-between gap-2">
                <span class="text-meta font-medium text-fg">
                  {field.title ?? field.key}
                  <Show when={field.required}>
                    <span class="ml-0.5 text-danger">*</span>
                  </Show>
                </span>
              </div>
              <Show when={field.description}>
                <p class="text-meta">{field.description}</p>
              </Show>

              <Show when={field.type === 'boolean'}>
                <div class="flex items-center gap-1.5">
                  <Button
                    type="button"
                    size="sm"
                    variant={currentVal() === true ? 'primary' : 'outline'}
                    disabled={props.busy}
                    onClick={() => setFieldValue(field.key, true)}
                  >
                    Yes
                    <Show when={isOptionRecommended('true')}>
                      <span class="ml-1.5 text-code opacity-80">{recConfidenceLabel()}</span>
                    </Show>
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant={currentVal() === false ? 'primary' : 'outline'}
                    disabled={props.busy}
                    onClick={() => setFieldValue(field.key, false)}
                  >
                    No
                    <Show when={isOptionRecommended('false')}>
                      <span class="ml-1.5 text-code opacity-80">{recConfidenceLabel()}</span>
                    </Show>
                  </Button>
                </div>
              </Show>

              <Show
                when={
                  (field.type === 'string' || field.type === 'multiselect') && options().length > 0
                }
              >
                <div class="flex flex-col gap-1.5">
                  <For each={options()}>
                    {(opt) => {
                      const recommended = () => isOptionRecommended(opt.value);
                      return (
                        <RowButton
                          disabled={props.busy}
                          onClick={() => {
                            if (field.type === 'multiselect') {
                              toggleMultiOption(field.key, opt.value);
                            } else {
                              setFieldValue(field.key, opt.value);
                            }
                          }}
                          class={cn(
                            'w-full cursor-pointer rounded-control border px-2.5 py-1.5 text-left text-meta transition-colors',
                            optionRowClass(isOptionSelected(opt.value), recommended()),
                          )}
                        >
                          <div class="flex items-center justify-between gap-2">
                            <span class="font-medium">{opt.label}</span>
                            <Show when={recommended()}>
                              <span class="shrink-0 rounded-pill border border-accent/40 bg-accent/10 px-1.5 py-0.5 text-code text-accent-text">
                                {recConfidenceLabel(opt.value)}
                              </span>
                            </Show>
                          </div>
                          <Show when={opt.description}>
                            <div class="mt-0.5 text-meta">{opt.description}</div>
                          </Show>
                        </RowButton>
                      );
                    }}
                  </For>
                </div>
              </Show>

              <Show when={field.type === 'string' && (options().length === 0 || field.custom)}>
                <Input
                  type="text"
                  disabled={props.busy}
                  placeholder={
                    field.placeholder ??
                    (options().length > 0 ? 'Or type a custom answer…' : 'Type your answer…')
                  }
                  value={stringInputValue(
                    options().length > 0,
                    customDrafts()[field.key],
                    currentVal(),
                  )}
                  onInput={(e) => {
                    const val = e.currentTarget.value;
                    if (options().length > 0) {
                      wizard.send({ type: 'SET_CUSTOM_DRAFT', key: field.key, value: val });
                      return;
                    }
                    setFieldValue(field.key, val);
                  }}
                />
              </Show>

              <Show when={field.type === 'number' || field.type === 'integer'}>
                <Input
                  type="number"
                  step={field.type === 'integer' ? '1' : 'any'}
                  disabled={props.busy}
                  placeholder={field.placeholder ?? 'Enter a number…'}
                  value={typeof currentVal() === 'number' ? String(currentVal()) : ''}
                  onInput={(e) => {
                    const raw = e.currentTarget.value.trim();
                    if (raw === '') {
                      setFieldValue(field.key, '');
                      return;
                    }
                    const parsed =
                      field.type === 'integer' ? Number.parseInt(raw, 10) : Number(raw);
                    setFieldValue(field.key, Number.isNaN(parsed) ? '' : parsed);
                  }}
                />
              </Show>
            </div>
          );
        }}
      </Show>

      <div class="mt-3 flex items-center justify-between gap-2">
        <div>
          <Show when={clampedStep() > 0}>
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={props.busy}
              onClick={() => wizard.send({ type: 'BACK' })}
            >
              Back
            </Button>
          </Show>
        </div>
        <div class="flex items-center gap-2">
          <Show
            when={isLastStep()}
            fallback={
              <Button
                type="button"
                size="sm"
                variant="primary"
                disabled={!canAdvanceCurrent()}
                onClick={() => wizard.send({ type: 'NEXT' })}
              >
                Next
              </Button>
            }
          >
            <Button type="submit" size="sm" variant="primary" disabled={!canSubmit()}>
              Submit answer
            </Button>
          </Show>
        </div>
      </div>
    </form>
  );
}

export function InteractivePermissionCard(props: InteractivePermissionCardProps): JSX.Element {
  const resources = () => props.permission.resources ?? [];
  return (
    <div class="surface-floating pointer-events-auto mx-auto mb-2 w-full max-w-3xl rounded-floating p-3">
      <div class="flex items-start justify-between gap-2">
        <div class="min-w-0">
          <p class="text-title text-fg">Permission required · {props.permission.action}</p>
          <Show when={props.permission.message}>
            <p class="mt-0.5 text-meta">{props.permission.message}</p>
          </Show>
        </div>
      </div>

      <Show when={resources().length > 0}>
        <ul class="mt-2 flex flex-col gap-1 rounded-control border border-line bg-field px-2.5 py-1.5 text-code text-fg">
          <For each={resources()}>
            {(res) => (
              <li class="min-w-0">
                <TruncateTip title={res} triggerClass="block truncate">
                  {res}
                </TruncateTip>
              </li>
            )}
          </For>
        </ul>
      </Show>

      <div class="mt-3 flex items-center justify-end gap-2">
        <Button
          type="button"
          size="sm"
          variant="ghost"
          disabled={props.busy}
          onClick={() => props.onReply(props.permission.id, 'reject')}
        >
          Reject
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={props.busy}
          onClick={() => props.onReply(props.permission.id, 'always')}
        >
          Always allow
        </Button>
        <Button
          type="button"
          size="sm"
          variant="primary"
          disabled={props.busy}
          onClick={() => props.onReply(props.permission.id, 'once')}
        >
          Allow once
        </Button>
      </div>
    </div>
  );
}
