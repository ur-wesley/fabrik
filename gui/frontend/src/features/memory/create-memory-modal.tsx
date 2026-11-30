import { type JSX, createEffect, createSignal, Show } from 'solid-js';
import { createForm } from '@tanstack/solid-form';
import { FastTip } from '../../components/ui/action-tooltip';
import {
  DockedPanel,
  DockedPanelDescription,
  DockedPanelFooter,
  DockedPanelHeader,
  DockedPanelTitle,
} from '../../components/layout/docked-panel';
import { DEFAULT_SPLIT_WIDTHS, SPLIT_MIN_WIDTH, splitPaneKey } from '../../core/constants';
import { Button } from '../../components/ui/button';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { Textarea } from '../../components/ui/textarea';
import { SelectField, type SelectFieldOption } from '../../components/ui/select';
import type { CreateMemoryInput, ObservationKind, UpdateMemoryInput } from '../../types/memory';
import { createMemorySchema, type CreateMemoryForm } from '../../schemas/forms';
import { zodFormValidator } from '../../lib/form-zod';

export interface MemoryEditing {
  readonly id: string;
  readonly title: string;
  readonly body: string;
  readonly kind: string;
  readonly topic_key?: string;
  readonly symbol_id?: string;
}

export interface CreateMemoryModalProps {
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly onSubmit: (input: CreateMemoryInput) => Promise<void>;
  readonly onUpdate?: (id: string, input: UpdateMemoryInput) => Promise<void>;
  readonly editing?: MemoryEditing | null;
  readonly repoReady?: boolean;
}

const MEMORY_KIND_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'decision', label: 'Decision' },
  { value: 'bugfix', label: 'Bugfix' },
  { value: 'pattern', label: 'Pattern' },
  { value: 'discovery', label: 'Discovery' },
  { value: 'handoff', label: 'Handoff' },
];

const EMPTY_MEMORY: CreateMemoryForm = {
  title: '',
  body: '',
  kind: 'decision',
  topic_key: '',
  symbol_id: '',
};

function parseMemoryKind(kind: string): ObservationKind {
  if (
    kind === 'decision' ||
    kind === 'bugfix' ||
    kind === 'pattern' ||
    kind === 'discovery' ||
    kind === 'handoff'
  ) {
    return kind;
  }
  return 'decision';
}

export function MemoryEditorPanel(props: CreateMemoryModalProps): JSX.Element {
  const [submitError, setSubmitError] = createSignal<string | null>(null);
  const isEdit = (): boolean => props.editing != null;
  const repoReady = (): boolean => props.repoReady ?? true;

  const form = createForm(() => ({
    defaultValues: EMPTY_MEMORY,
    validators: {
      onSubmit: zodFormValidator(createMemorySchema),
    },
    onSubmit: async ({ value }) => {
      if (!repoReady()) {
        setSubmitError('No repo selected — saving is disabled.');
        return;
      }
      setSubmitError(null);
      const trimmedTopic = (value.topic_key ?? '').trim();
      const trimmedSymbol = (value.symbol_id ?? '').trim();
      const editing = props.editing;
      try {
        if (editing && props.onUpdate) {
          await props.onUpdate(editing.id, {
            title: value.title,
            body: value.body,
            kind: value.kind,
            topic_key: trimmedTopic || undefined,
            symbol_id: trimmedSymbol || undefined,
          });
        } else {
          await props.onSubmit({
            title: value.title,
            body: value.body,
            kind: value.kind,
            topic_key: trimmedTopic || undefined,
            symbol_id: trimmedSymbol || undefined,
          });
        }
        props.onOpenChange(false);
        form.reset();
      } catch (err) {
        setSubmitError(err instanceof Error ? err.message : String(err));
      }
    },
  }));

  createEffect(() => {
    if (!props.open) {
      return;
    }
    const e = props.editing;
    if (e) {
      form.setFieldValue('title', e.title);
      form.setFieldValue('body', e.body);
      form.setFieldValue('kind', parseMemoryKind(e.kind));
      form.setFieldValue('topic_key', e.topic_key ?? '');
      form.setFieldValue('symbol_id', e.symbol_id ?? '');
    } else {
      form.reset();
    }
    setSubmitError(null);
  });

  const submitLabel = (busy: boolean): string => {
    if (busy) {
      return 'Saving...';
    }
    if (isEdit()) {
      return 'Update';
    }
    return 'Save Memory';
  };

  return (
    <DockedPanel
      open={props.open}
      onClose={() => props.onOpenChange(false)}
      ariaLabel={isEdit() ? 'Edit Observation' : 'Save Observation to Memory'}
      defaultSize={DEFAULT_SPLIT_WIDTHS['memory-editor'] ?? 460}
      minSize={SPLIT_MIN_WIDTH}
      maxSize={720}
      storageKey={splitPaneKey('memory-editor')}
      data-testid="memory-editor-panel"
    >
      <form
        class="flex min-h-0 flex-1 flex-col overflow-hidden"
        onSubmit={(e) => {
          e.preventDefault();
          e.stopPropagation();
          void form.handleSubmit();
        }}
      >
        <DockedPanelHeader
          onClose={() => props.onOpenChange(false)}
          closeLabel="Close memory editor"
        >
          <DockedPanelTitle>
            {isEdit() ? 'Edit Observation' : 'Save Observation to Memory'}
          </DockedPanelTitle>
          <DockedPanelDescription>
            {isEdit()
              ? `Updating ${props.editing?.id ?? ''}`
              : 'Persist architectural decision, bugfix, or pattern'}
          </DockedPanelDescription>
        </DockedPanelHeader>

        <div class="min-h-0 flex-1 space-y-3.5 overflow-y-auto px-4 py-4">
          <form.Field name="title">
            {(field) => (
              <FormField
                label="Title"
                for="create-mem-title"
                labelClass="text-body-strong text-fg"
                error={
                  field().state.meta.errors.length > 0 ? field().state.meta.errors.join(', ') : null
                }
              >
                {(f) => (
                  <Input
                    id={f.id}
                    aria-describedby={f.describedBy}
                    placeholder="Brief summary..."
                    invalid={f.invalid}
                    value={field().state.value}
                    onInput={(e) => field().handleChange(e.currentTarget.value)}
                    onBlur={field().handleBlur}
                  />
                )}
              </FormField>
            )}
          </form.Field>

          <div class="grid grid-cols-2 gap-3">
            <form.Field name="kind">
              {(field) => (
                <FormField label="Kind" for="create-mem-kind" labelClass="text-body-strong text-fg">
                  {(f) => (
                    <SelectField
                      id={f.id}
                      title="Memory kind"
                      value={field().state.value}
                      onChange={(v) => field().handleChange(parseMemoryKind(v))}
                      options={MEMORY_KIND_OPTIONS}
                    />
                  )}
                </FormField>
              )}
            </form.Field>

            <form.Field name="topic_key">
              {(field) => (
                <FormField
                  label="Topic Key (optional)"
                  for="create-mem-topic"
                  labelClass="text-body-strong text-fg"
                >
                  {(f) => (
                    <Input
                      id={f.id}
                      aria-describedby={f.describedBy}
                      placeholder="e.g. arch.gui"
                      value={field().state.value ?? ''}
                      onInput={(e) => field().handleChange(e.currentTarget.value)}
                      onBlur={field().handleBlur}
                    />
                  )}
                </FormField>
              )}
            </form.Field>
          </div>

          <form.Field name="symbol_id">
            {(field) => (
              <FormField
                label="Symbol ID (optional)"
                for="create-mem-symbol"
                labelClass="text-body-strong text-fg"
              >
                {(f) => (
                  <Input
                    id={f.id}
                    aria-describedby={f.describedBy}
                    placeholder="e.g. sym:crate/module::Item"
                    value={field().state.value ?? ''}
                    onInput={(e) => field().handleChange(e.currentTarget.value)}
                    onBlur={field().handleBlur}
                  />
                )}
              </FormField>
            )}
          </form.Field>

          <form.Field name="body">
            {(field) => (
              <FormField
                label="Content"
                for="create-mem-body"
                labelClass="text-body-strong text-fg"
                error={
                  field().state.meta.errors.length > 0 ? field().state.meta.errors.join(', ') : null
                }
              >
                {(f) => (
                  <Textarea
                    id={f.id}
                    aria-describedby={f.describedBy}
                    placeholder="Full context, reasons, and observations..."
                    invalid={f.invalid}
                    value={field().state.value}
                    onInput={(e) => field().handleChange(e.currentTarget.value)}
                    onBlur={field().handleBlur}
                    class="min-h-[100px]"
                  />
                )}
              </FormField>
            )}
          </form.Field>

          <Show when={submitError()}>
            <p class="text-body text-danger">{submitError()}</p>
          </Show>
          <Show when={!repoReady()}>
            <p class="text-meta italic">No repo selected — saving is disabled.</p>
          </Show>
        </div>

        <form.Subscribe
          selector={(state) => ({
            canSubmit: state.canSubmit,
            isSubmitting: state.isSubmitting,
          })}
        >
          {(state) => (
            <DockedPanelFooter>
              <FastTip label="Cancel" disabled={state().isSubmitting}>
                <Button
                  variant="outline"
                  size="sm"
                  type="button"
                  disabled={state().isSubmitting}
                  onClick={() => props.onOpenChange(false)}
                >
                  Cancel
                </Button>
              </FastTip>
              <FastTip
                label={submitLabel(state().isSubmitting)}
                disabled={!state().canSubmit || !repoReady() || state().isSubmitting}
              >
                <Button
                  variant="primary"
                  size="sm"
                  type="submit"
                  disabled={!state().canSubmit || !repoReady() || state().isSubmitting}
                >
                  {submitLabel(state().isSubmitting)}
                </Button>
              </FastTip>
            </DockedPanelFooter>
          )}
        </form.Subscribe>
      </form>
    </DockedPanel>
  );
}

export const CreateMemoryModal = MemoryEditorPanel;
