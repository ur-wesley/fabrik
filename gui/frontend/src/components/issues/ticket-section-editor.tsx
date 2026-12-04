import { For, type JSX, Show, createMemo, onCleanup, splitProps } from 'solid-js';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { FormField } from '../../components/ui/form-field';
import { Textarea } from '../../components/ui/textarea';
import { cn } from '../../lib/utils';
import {
  OPTIONAL_TICKET_SECTIONS,
  stringArraysEqual,
  type TicketSectionSpec,
  type TicketSectionState,
} from './ticket-templates';

export interface TicketSectionEditorProps {
  readonly sections: readonly TicketSectionState[];
  readonly onChangeSectionText: (key: string, value: string) => void;
  readonly onChangeStepText: (sectionKey: string, itemId: string, text: string) => void;
  readonly onAddStep: (sectionKey: string, afterItemId?: string) => string;
  readonly onRemoveStep: (sectionKey: string, itemId: string) => void;
  readonly onAddOptionalSection: (spec: TicketSectionSpec) => void;
  readonly onRemoveSection: (key: string) => void;
  readonly disabled?: boolean;
}

export function TicketSectionEditor(props: TicketSectionEditorProps): JSX.Element {
  const [local] = splitProps(props, [
    'sections',
    'onChangeSectionText',
    'onChangeStepText',
    'onAddStep',
    'onRemoveStep',
    'onAddOptionalSection',
    'onRemoveSection',
    'disabled',
  ]);

  const stepRefs = new Map<string, HTMLInputElement>();

  const sectionKeys = createMemo(() => local.sections.map((s) => s.spec.key), undefined, {
    equals: stringArraysEqual,
  });

  const availableOptionals = createMemo(() => {
    const activeKeys = new Set(sectionKeys());
    return OPTIONAL_TICKET_SECTIONS.filter((spec) => !activeKeys.has(spec.key));
  });

  const focusStepById = (stepId: string | undefined): void => {
    if (stepId === undefined) {
      return;
    }
    queueMicrotask(() => {
      stepRefs.get(stepId)?.focus();
    });
  };

  return (
    <div class="space-y-3">
      <For each={sectionKeys()}>
        {(sectionKey) => {
          const section = createMemo(() => local.sections.find((s) => s.spec.key === sectionKey));
          const stepIds = createMemo(() => (section()?.steps ?? []).map((s) => s.id), undefined, {
            equals: stringArraysEqual,
          });

          return (
            <div class="space-y-1.5 border-b border-line/60 pb-3 last:border-b-0 last:pb-0">
              <div class="flex items-center justify-between gap-2">
                <span class="flex min-w-0 items-center gap-1.5">
                  <span
                    class={cn(
                      section()?.spec.icon ?? 'i-mdi-text-box-outline',
                      'size-3.5 shrink-0 text-muted',
                    )}
                    aria-hidden="true"
                  />
                  <FormField
                    label={section()?.spec.label ?? sectionKey}
                    for={`ticket-sec-${sectionKey}`}
                    labelClass="mb-0 text-pop-fg"
                    class="min-w-0 contents"
                  >
                    {null}
                  </FormField>
                </span>
                <Show when={section()?.spec.removable === true}>
                  <IconButton
                    icon="i-mdi-close"
                    label={`Remove ${section()?.spec.label ?? sectionKey} section`}
                    variant="ghost"
                    size="sm"
                    disabled={local.disabled}
                    onClick={() => local.onRemoveSection(sectionKey)}
                    class="hover:text-danger"
                  />
                </Show>
              </div>

              <Show
                when={section()?.spec.inputKind === 'steps'}
                fallback={
                  <Textarea
                    id={`ticket-sec-${sectionKey}`}
                    rows={section()?.spec.rows ?? 2}
                    disabled={local.disabled}
                    placeholder={section()?.spec.placeholder ?? ''}
                    value={section()?.value ?? ''}
                    onInput={(e) => local.onChangeSectionText(sectionKey, e.currentTarget.value)}
                    class="min-h-0 text-body"
                  />
                }
              >
                <div class="space-y-1.5">
                  <For each={stepIds()}>
                    {(stepId, idx) => {
                      const step = createMemo(() => section()?.steps.find((s) => s.id === stepId));
                      onCleanup(() => {
                        stepRefs.delete(stepId);
                      });
                      return (
                        <div class="flex items-center gap-1.5">
                          <span class="w-5 shrink-0 text-right text-code text-muted">
                            {idx() + 1}.
                          </span>
                          <Input
                            ref={(el) => {
                              stepRefs.set(stepId, el);
                            }}
                            id={idx() === 0 ? `ticket-sec-${sectionKey}` : undefined}
                            aria-label={`${section()?.spec.label ?? sectionKey} ${idx() + 1}`}
                            disabled={local.disabled}
                            placeholder={section()?.spec.placeholder ?? ''}
                            value={step()?.text ?? ''}
                            onInput={(e) =>
                              local.onChangeStepText(sectionKey, stepId, e.currentTarget.value)
                            }
                            onKeyDown={(e) => {
                              const currentSteps = section()?.steps ?? [];
                              const currentText = step()?.text ?? '';
                              if (e.key === 'Enter' && !e.ctrlKey && !e.metaKey) {
                                e.preventDefault();
                                const newId = local.onAddStep(sectionKey, stepId);
                                focusStepById(newId);
                              } else if (
                                e.key === 'Backspace' &&
                                currentText === '' &&
                                currentSteps.length > 1
                              ) {
                                e.preventDefault();
                                const prevId = currentSteps[Math.max(0, idx() - 1)]?.id;
                                local.onRemoveStep(sectionKey, stepId);
                                focusStepById(prevId);
                              }
                            }}
                            class="h-8 flex-1 text-body"
                          />
                          <Show
                            when={
                              (section()?.steps.length ?? 0) > 1 ||
                              (step()?.text.trim() ?? '') !== ''
                            }
                          >
                            <IconButton
                              icon="i-mdi-close"
                              label={`Remove step ${idx() + 1}`}
                              variant="ghost"
                              size="md"
                              disabled={local.disabled}
                              onClick={() => local.onRemoveStep(sectionKey, stepId)}
                              class="shrink-0 hover:text-danger"
                            />
                          </Show>
                        </div>
                      );
                    }}
                  </For>
                  <div class="pl-6">
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={local.disabled}
                      onClick={() => {
                        const newId = local.onAddStep(sectionKey);
                        focusStepById(newId);
                      }}
                      class="h-6 px-2 text-meta text-muted hover:text-fg"
                    >
                      <span class="i-mdi-plus size-3.5" aria-hidden="true" />
                      <span>Add step</span>
                    </Button>
                  </div>
                </div>
              </Show>
            </div>
          );
        }}
      </For>

      <Show when={availableOptionals().length > 0}>
        <div class="flex flex-wrap items-center gap-1.5 pt-1">
          <span class="text-meta text-muted">Add section:</span>
          <For each={availableOptionals()}>
            {(spec) => (
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={local.disabled}
                onClick={() => local.onAddOptionalSection(spec)}
                class="h-6 px-2 text-meta text-muted hover:text-fg"
              >
                <span class="i-mdi-plus size-3" aria-hidden="true" />
                <span>{spec.label}</span>
              </Button>
            )}
          </For>
        </div>
      </Show>
    </div>
  );
}
