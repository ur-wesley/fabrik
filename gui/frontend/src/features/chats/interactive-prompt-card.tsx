import { For, Show, createEffect, createMemo, untrack, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { GlassSurface } from '../../components/ui/glass-surface';
import { Input } from '../../components/ui/input';
import { cn } from '../../lib/utils';
import { TruncateTip } from '../../components/ui/action-tooltip';
import { CompactDiffPreview } from '../../components/agent-stream/inline-edit-step';
import { Kbd } from '../../components/ui/kbd';
import { RowButton } from '../../components/ui/row-button';
import {
  buildQuestionSubmissionPayload,
  createQuestionWizardMachine,
  isQuestionAnswerProvided,
  normalizeQuestionFieldType,
  questionOptionLabel,
  questionOptionValue,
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

  const selectAndAdvance = (key: string, value: unknown): void => {
    wizard.send({ type: 'SELECT_AND_ADVANCE', key, value });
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
    <GlassSurface
      tag="form"
      onSubmit={handleSubmit}
      class="pointer-events-auto mx-auto mb-2 flex w-full max-w-3xl flex-col gap-2 p-4"
    >
      <div class="flex items-start justify-between gap-2">
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <p class="text-title text-fg select-text">{props.question.title}</p>
          <Show when={visibleFields().length > 1}>
            <Badge variant="neutral" class="shrink-0">
              {clampedStep() + 1} / {visibleFields().length}
            </Badge>
          </Show>
          <Show when={props.recommending}>
            <Badge variant="neutral" class="shrink-0">
              Recommending…
            </Badge>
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
          const fieldKind = () => normalizeQuestionFieldType(field.type);
          const isMulti = () => fieldKind() === 'multiselect';
          const options = () => field.options ?? [];
          const currentVal = () => answers()[field.key];
          const fieldRec = (): CanvasFieldRecommendation | undefined =>
            props.recommendation?.fields?.[field.key];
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
            if (isMulti()) {
              return Array.isArray(cur) && cur.includes(val);
            }
            return cur === val;
          };

          return (
            <div class="flex flex-col gap-2">
              <div class="flex flex-col gap-1">
                <p class="text-body-strong text-fg select-text">
                  {field.title ?? field.key}
                  <Show when={field.required}>
                    <span class="ml-0.5 text-danger">*</span>
                  </Show>
                </p>
                <Show when={field.description}>
                  <p class="text-meta select-text">{field.description}</p>
                </Show>
              </div>

              <Show when={fieldKind() === 'boolean'}>
                <div class="flex flex-wrap items-center gap-2">
                  <Button
                    type="button"
                    size="sm"
                    variant={currentVal() === true ? 'primary' : 'outline'}
                    disabled={props.busy}
                    onClick={() => selectAndAdvance(field.key, true)}
                  >
                    Yes
                    <Show when={isOptionRecommended('true')}>
                      <Badge variant="info">Recommended</Badge>
                    </Show>
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant={currentVal() === false ? 'primary' : 'outline'}
                    disabled={props.busy}
                    onClick={() => selectAndAdvance(field.key, false)}
                  >
                    No
                    <Show when={isOptionRecommended('false')}>
                      <Badge variant="info">Recommended</Badge>
                    </Show>
                  </Button>
                </div>
              </Show>

              <Show when={(fieldKind() === 'string' || isMulti()) && options().length > 0}>
                <div class="flex flex-col gap-2">
                  <For each={options()}>
                    {(opt) => {
                      const optVal = () => questionOptionValue(opt);
                      const optLabel = () => questionOptionLabel(opt);
                      const recommended = () => isOptionRecommended(optVal());
                      return (
                        <RowButton
                          disabled={props.busy}
                          aria-pressed={isOptionSelected(optVal())}
                          onClick={() => {
                            if (isMulti()) {
                              toggleMultiOption(field.key, optVal());
                              return;
                            }
                            selectAndAdvance(field.key, optVal());
                          }}
                          class={cn(
                            'flex-col items-stretch gap-1 px-3 py-2',
                            'w-full cursor-pointer rounded-control border text-left transition-colors',
                            optionRowClass(isOptionSelected(optVal()), recommended()),
                          )}
                        >
                          <div class="flex w-full items-center justify-between gap-2 text-body-strong text-fg">
                            <span class="min-w-0">{optLabel()}</span>
                            <Show when={recommended()}>
                              <Badge variant="info" class="shrink-0">
                                Recommended
                              </Badge>
                            </Show>
                          </div>
                          <Show when={opt.description}>
                            <div class="text-meta text-muted leading-snug select-text">
                              {opt.description}
                            </div>
                          </Show>
                        </RowButton>
                      );
                    }}
                  </For>
                </div>
              </Show>

              <Show
                when={
                  (fieldKind() === 'string' || isMulti()) &&
                  (options().length === 0 || field.custom)
                }
              >
                <Input
                  type="text"
                  disabled={props.busy}
                  placeholder={
                    field.placeholder ??
                    (options().length > 0 ? 'Or type a custom answer…' : 'Type your answer…')
                  }
                  value={stringInputValue(
                    options().length > 0 || isMulti(),
                    customDrafts()[field.key],
                    currentVal(),
                  )}
                  onInput={(e) => {
                    const val = e.currentTarget.value;
                    if (options().length > 0 || isMulti()) {
                      wizard.send({ type: 'SET_CUSTOM_DRAFT', key: field.key, value: val });
                      return;
                    }
                    setFieldValue(field.key, val);
                  }}
                />
              </Show>

              <Show when={fieldKind() === 'number' || fieldKind() === 'integer'}>
                <Input
                  type="number"
                  step={fieldKind() === 'integer' ? '1' : 'any'}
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
                      fieldKind() === 'integer' ? Number.parseInt(raw, 10) : Number(raw);
                    setFieldValue(field.key, Number.isNaN(parsed) ? '' : parsed);
                  }}
                />
              </Show>
            </div>
          );
        }}
      </Show>

      <div class="flex items-center justify-between gap-2">
        <div class="flex items-center gap-2">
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
    </GlassSurface>
  );
}

export function InteractivePermissionCard(props: InteractivePermissionCardProps): JSX.Element {
  const resources = () => props.permission.resources ?? [];
  const saveScopes = () => props.permission.save ?? [];
  const edit = () => props.permission.edit ?? null;
  const command = () => (props.permission.command ?? '').trim();
  const handleKey = (event: KeyboardEvent): void => {
    if (props.busy) {
      return;
    }
    const target = event.target;
    if (target instanceof HTMLElement) {
      const tag = target.tagName.toLowerCase();
      if (tag === 'input' || tag === 'textarea' || target.isContentEditable) {
        return;
      }
    }
    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      props.onReply(props.permission.id, 'once');
    } else if (event.key === 'Escape') {
      event.preventDefault();
      props.onReply(props.permission.id, 'reject');
    }
  };
  return (
    <GlassSurface
      class="pointer-events-auto mx-auto mb-2 flex w-full max-w-3xl flex-col gap-2 p-4"
      // guard-allow raw-button: permission card keyboard shortcuts need a focusable region without stealing composer typing
      tabIndex={0}
      onKeyDown={handleKey}
    >
      <div class="flex items-start justify-between gap-2">
        <div class="flex min-w-0 flex-col gap-1">
          <p class="text-title text-fg select-text">
            Permission required · {props.permission.action}
          </p>
          <Show when={props.permission.message}>
            <p class="text-meta select-text">{props.permission.message}</p>
          </Show>
        </div>
        <Show when={saveScopes().length > 0}>
          <div class="flex shrink-0 flex-wrap items-center gap-1">
            <For each={saveScopes()}>
              {(scope) => (
                <Badge variant="neutral" class="shrink-0" title={`Saves rule: ${scope}`}>
                  Saves rule: {scope}
                </Badge>
              )}
            </For>
          </div>
        </Show>
      </div>

      <Show when={edit()}>
        {(editVal) => (
          <div class="flex select-text flex-col gap-1.5 rounded-control border border-line bg-field px-2.5 py-1.5">
            <div class="flex items-center gap-2 text-code">
              <span
                class="i-mdi-file-edit-outline size-3.5 shrink-0 text-muted"
                aria-hidden="true"
              />
              <TruncateTip
                title={editVal().path}
                triggerClass="min-w-0 flex-1 truncate font-mono text-fg"
              >
                {editVal().path}
              </TruncateTip>
              <Show when={(editVal().adds ?? 0) > 0}>
                <span class="shrink-0 tabular-nums text-success">+{editVal().adds ?? 0}</span>
              </Show>
              <Show when={(editVal().dels ?? 0) > 0}>
                <span class="shrink-0 tabular-nums text-danger">−{editVal().dels ?? 0}</span>
              </Show>
            </div>
            <CompactDiffPreview diff={editVal().diff ?? ''} newText={editVal().new_text ?? ''} />
          </div>
        )}
      </Show>

      <Show when={edit() === null && command() !== ''}>
        <pre class="select-text overflow-x-auto rounded-control border border-line bg-field px-2.5 py-1.5 font-mono text-code leading-relaxed text-fg">
          <span class="text-muted">$ </span>
          {command()}
        </pre>
      </Show>

      <Show when={resources().length > 0}>
        <ul class="flex select-text flex-col gap-1 rounded-control border border-line bg-field px-2.5 py-1.5 text-code text-fg">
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

      <div class="flex items-center justify-end gap-2">
        <Button
          type="button"
          size="sm"
          variant="ghost"
          disabled={props.busy}
          onClick={() => props.onReply(props.permission.id, 'reject')}
          title="Reject (Esc)"
        >
          Reject <Kbd combo="Esc" />
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={props.busy}
          onClick={() => props.onReply(props.permission.id, 'always')}
          title={
            saveScopes().length > 0
              ? `Always allow and save rule: ${saveScopes().join(', ')}`
              : 'Always allow'
          }
        >
          Always allow
        </Button>
        <Button
          type="button"
          size="sm"
          variant="primary"
          disabled={props.busy}
          onClick={() => props.onReply(props.permission.id, 'once')}
          title="Allow once (Mod+Enter)"
        >
          Allow once <Kbd combo="Mod+Enter" />
        </Button>
      </div>
    </GlassSurface>
  );
}
