import { createEffect, type JSX } from 'solid-js';
import { createForm } from '@tanstack/solid-form';
import { Button } from '../../components/ui/button';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { Textarea } from '../../components/ui/textarea';
import { thoughtEditorSchema, type ThoughtEditorForm } from '../../schemas/forms';
import { zodFormValidator } from '../../lib/form-zod';

export interface ThoughtEditorFormProps {
  readonly initial: ThoughtEditorForm;
  readonly onCancel: () => void;
  readonly onSave: (title: string, body: string) => void;
}

export function ThoughtEditorFormPanel(props: ThoughtEditorFormProps): JSX.Element {
  const form = createForm(() => ({
    defaultValues: props.initial,
    validators: {
      onSubmit: zodFormValidator(thoughtEditorSchema),
    },
    onSubmit: ({ value }) => {
      props.onSave(value.title, value.body);
    },
  }));

  createEffect(() => {
    form.setFieldValue('title', props.initial.title);
    form.setFieldValue('kind', props.initial.kind);
    form.setFieldValue('body', props.initial.body);
  });

  return (
    <div class="mb-3 rounded-card border border-card-line bg-card p-2.5">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          e.stopPropagation();
          void form.handleSubmit();
        }}
      >
        <form.Field name="title">
          {(field) => (
            <FormField
              label="Title"
              for="inspector-edit-title"
              error={
                field().state.meta.errors.length > 0 ? field().state.meta.errors.join(', ') : null
              }
            >
              {(f) => (
                <Input
                  id={f.id}
                  aria-describedby={f.describedBy}
                  type="text"
                  value={field().state.value}
                  onInput={(event) => field().handleChange(event.currentTarget.value)}
                  onBlur={field().handleBlur}
                  aria-label="Node title"
                  class="h-8 text-body"
                />
              )}
            </FormField>
          )}
        </form.Field>
        <form.Field name="body">
          {(field) => (
            <FormField
              label="Body / Acceptance"
              for="inspector-edit-body"
              labelClass="mt-2"
              error={
                field().state.meta.errors.length > 0 ? field().state.meta.errors.join(', ') : null
              }
            >
              {(f) => (
                <Textarea
                  id={f.id}
                  aria-describedby={f.describedBy}
                  value={field().state.value}
                  onInput={(event) => field().handleChange(event.currentTarget.value)}
                  onBlur={field().handleBlur}
                  aria-label="Node body"
                  rows={4}
                  class="text-body"
                />
              )}
            </FormField>
          )}
        </form.Field>
        <form.Field name="kind">
          {(field) => <Input type="hidden" value={field().state.value} />}
        </form.Field>
        <div class="mt-2 flex justify-end gap-2">
          <Button type="button" variant="ghost" size="sm" onClick={() => props.onCancel()}>
            Cancel
          </Button>
          <form.Subscribe selector={(state) => state.canSubmit}>
            {(canSubmit) => (
              <Button type="submit" variant="primary" size="sm" disabled={!canSubmit()}>
                Save
              </Button>
            )}
          </form.Subscribe>
        </div>
      </form>
    </div>
  );
}
