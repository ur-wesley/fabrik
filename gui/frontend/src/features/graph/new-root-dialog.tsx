import { createEffect, Show, type JSX } from 'solid-js';
import { createForm } from '@tanstack/solid-form';
import {
  DockedPanel,
  DockedPanelDescription,
  DockedPanelFooter,
  DockedPanelHeader,
  DockedPanelTitle,
} from '../../components/layout/docked-panel';
import { Button } from '../../components/ui/button';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { Kbd } from '../../components/ui/kbd';
import { SelectField, type SelectFieldOption } from '../../components/ui/select';
import { Textarea } from '../../components/ui/textarea';
import { DEFAULT_SPLIT_WIDTHS, SPLIT_MIN_WIDTH, splitPaneKey } from '../../core/constants';
import { zodFormValidator } from '../../lib/form-zod';
import { newRootSchema, thoughtKindSchema, type NewRootForm } from '../../schemas/forms';

export interface NewRootPanelProps {
  readonly open: boolean;
  readonly defaultKind?: NewRootForm['kind'];
  readonly onCancel: () => void;
  readonly onCreate: (title: string, body: string, kind: NewRootForm['kind']) => void;
}

export type NewRootDialogProps = NewRootPanelProps;

export const NEW_NODE_KIND_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'idea', label: 'Idea' },
  { value: 'root', label: 'Root' },
  { value: 'note', label: 'Note' },
  { value: 'feature', label: 'Feature' },
  { value: 'spec', label: 'Spec' },
  { value: 'task', label: 'Task' },
  { value: 'discuss', label: 'Discuss' },
  { value: 'decision', label: 'Decision' },
  { value: 'context', label: 'Context' },
  { value: 'constraint', label: 'Constraint' },
  { value: 'thread', label: 'Thread' },
  { value: 'build', label: 'Build' },
  { value: 'verify', label: 'Verify' },
  { value: 'todo-draft', label: 'Todo Draft' },
];

const EMPTY_NODE: NewRootForm = {
  title: '',
  kind: 'idea',
  body: '',
};

function deriveNodeTitle(rawTitle: string, rawBody: string, kind: NewRootForm['kind']): string {
  const trimmed = rawTitle.trim();
  if (trimmed !== '') {
    return trimmed;
  }
  const firstLine =
    rawBody
      .split(/\r?\n/)
      .map((line) => line.trim())
      .find((line) => line !== '') ?? '';
  if (firstLine === '') {
    return `Untitled ${kind}`;
  }
  return firstLine.length > 60 ? `${firstLine.slice(0, 60)}…` : firstLine;
}

function readSubmitError(raw: unknown): string | null {
  if (typeof raw === 'string' && raw.trim() !== '') {
    return raw;
  }
  return null;
}

export function NewRootPanel(props: NewRootPanelProps): JSX.Element {
  let titleInputRef: HTMLInputElement | undefined;

  const form = createForm(() => ({
    defaultValues: EMPTY_NODE,
    validators: {
      onSubmit: zodFormValidator(newRootSchema),
    },
    onSubmit: ({ value }) => {
      const body = value.body.trim();
      const title = deriveNodeTitle(value.title, body, value.kind);
      props.onCreate(title, body, value.kind);
      form.reset();
      form.setFieldValue('kind', props.defaultKind ?? 'idea');
    },
  }));

  createEffect(() => {
    const kind = props.defaultKind ?? 'idea';
    if (!props.open) {
      form.reset();
      form.setFieldValue('kind', kind);
      return;
    }
    form.reset();
    form.setFieldValue('kind', kind);
    queueMicrotask(() => {
      titleInputRef?.focus();
    });
  });

  return (
    <DockedPanel
      open={props.open}
      onClose={props.onCancel}
      ariaLabel="New canvas node"
      defaultSize={DEFAULT_SPLIT_WIDTHS['new-root'] ?? 440}
      minSize={SPLIT_MIN_WIDTH}
      maxSize={640}
      storageKey={splitPaneKey('new-root')}
      data-testid="new-root-panel"
    >
      <form
        class="flex min-h-0 flex-1 flex-col overflow-hidden"
        onKeyDown={(e) => {
          if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key === 'Enter') {
            e.preventDefault();
            e.stopPropagation();
            void form.handleSubmit();
          }
        }}
        onSubmit={(e) => {
          e.preventDefault();
          e.stopPropagation();
          void form.handleSubmit();
        }}
      >
        <DockedPanelHeader onClose={props.onCancel} closeLabel="Close new node panel">
          <DockedPanelTitle>New Canvas Node</DockedPanelTitle>
          <DockedPanelDescription>
            Draft an idea, root, or card while keeping the spatial graph interactive.
          </DockedPanelDescription>
        </DockedPanelHeader>

        <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-4">
          <form.Field name="kind">
            {(field) => (
              <FormField
                label="Kind"
                for="new-root-kind"
                class="shrink-0"
                labelClass="text-body-strong text-fg"
              >
                {(f) => (
                  <SelectField
                    id={f.id}
                    aria-label="Node kind"
                    title="Node kind"
                    data-testid="new-root-kind"
                    value={field().state.value}
                    onChange={(next) => {
                      const parsed = thoughtKindSchema.safeParse(next);
                      if (parsed.success) {
                        field().handleChange(parsed.data);
                      }
                    }}
                    options={NEW_NODE_KIND_OPTIONS}
                  />
                )}
              </FormField>
            )}
          </form.Field>
          <form.Field name="title">
            {(field) => (
              <FormField
                label="Title"
                for="new-root-title"
                class="shrink-0"
                labelClass="text-body-strong text-fg"
                error={
                  field().state.meta.errors.length > 0 ? field().state.meta.errors.join(', ') : null
                }
              >
                {(f) => (
                  <Input
                    id={f.id}
                    ref={(el) => {
                      titleInputRef = el;
                    }}
                    aria-describedby={f.describedBy}
                    invalid={f.invalid}
                    type="text"
                    value={field().state.value}
                    onInput={(event) => field().handleChange(event.currentTarget.value)}
                    onBlur={field().handleBlur}
                    placeholder="Short title (optional if description is filled)"
                    aria-label="Node title"
                  />
                )}
              </FormField>
            )}
          </form.Field>
          <form.Field name="body">
            {(field) => (
              <FormField
                label="Description"
                for="new-root-body"
                class="flex min-h-0 flex-1 flex-col"
                labelClass="text-body-strong text-fg"
              >
                {(f) => (
                  <Textarea
                    id={f.id}
                    aria-describedby={f.describedBy}
                    invalid={f.invalid}
                    value={field().state.value}
                    onInput={(event) => field().handleChange(event.currentTarget.value)}
                    onBlur={field().handleBlur}
                    placeholder="Describe your idea, context, or specification…"
                    aria-label="Node description"
                    rows={12}
                    class="min-h-56 flex-1"
                  />
                )}
              </FormField>
            )}
          </form.Field>
          <form.Subscribe selector={(formState) => readSubmitError(formState.errorMap.onSubmit)}>
            {(submitErr) => (
              <Show when={submitErr() !== null}>
                <p role="alert" class="shrink-0 text-meta text-danger">
                  {submitErr() ?? ''}
                </p>
              </Show>
            )}
          </form.Subscribe>
        </div>

        <DockedPanelFooter class="justify-between">
          <span class="hidden text-meta text-muted sm:inline">
            <Kbd combo="Mod+Enter" /> to create
          </span>
          <div class="flex items-center gap-2">
            <Button
              variant="ghost"
              size="sm"
              type="button"
              onClick={() => props.onCancel()}
              class="h-8 px-3"
            >
              Cancel
            </Button>
            <Button variant="primary" size="sm" type="submit" class="h-8 px-3">
              Create
            </Button>
          </div>
        </DockedPanelFooter>
      </form>
    </DockedPanel>
  );
}

export const NewRootDialog = NewRootPanel;
