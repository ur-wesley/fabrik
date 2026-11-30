import { For, Show, createEffect, splitProps, type JSX } from 'solid-js';
import { createForm } from '@tanstack/solid-form';
import { DEFAULT_SPLIT_WIDTHS, SPLIT_MIN_WIDTH, splitPaneKey } from '../../core/constants';
import { zodFormValidator } from '../../lib/form-zod';
import { rollupOutcomeSchema } from '../../schemas/forms';
import {
  DockedPanel,
  DockedPanelDescription,
  DockedPanelFooter,
  DockedPanelHeader,
  DockedPanelTitle,
} from '../layout/docked-panel';
import { FastTip } from '../ui/action-tooltip';
import { Badge } from '../ui/badge';
import { FormField } from '../ui/form-field';
import { Button } from '../ui/button';
import { Checkbox } from '../ui/checkbox';
import { Textarea } from '../ui/textarea';
import { Spinner } from '../ui/spinner';

export interface RollupTranscriptEntry {
  readonly role: string;
  readonly body: string;
}

export interface RollupPreviewPanelProps {
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly transcript: readonly RollupTranscriptEntry[];
  readonly outcome: string;
  readonly onOutcomeChange: (value: string) => void;
  readonly saveToMemory: boolean;
  readonly onSaveToMemoryChange: (value: boolean) => void;
  readonly isRollingUp?: boolean;
  readonly onRollup: () => void;
}

export type RollupPreviewModalProps = RollupPreviewPanelProps;

type RollupFormValues = { readonly summary: string; readonly saveToMemory: boolean };

const EMPTY_ROLLUP: RollupFormValues = {
  summary: '',
  saveToMemory: true,
};

/**
 * Shared inline rollup form body so it can render either inside its own
 * `DockedPanel` (`RollupPreviewPanel`) or inline inside `NodeInspectorBody`.
 */
export function RollupPreviewContent(props: RollupPreviewPanelProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'onOpenChange',
    'transcript',
    'outcome',
    'onOutcomeChange',
    'saveToMemory',
    'onSaveToMemoryChange',
    'isRollingUp',
    'onRollup',
  ]);

  const form = createForm(() => ({
    defaultValues: EMPTY_ROLLUP,
    validators: {
      onSubmit: zodFormValidator(rollupOutcomeSchema),
    },
    onSubmit: () => {
      local.onRollup();
    },
  }));

  createEffect(() => {
    if (!local.open) {
      return;
    }
    form.setFieldValue('summary', local.outcome);
    form.setFieldValue('saveToMemory', local.saveToMemory);
  });

  return (
    <form
      class="flex min-h-0 flex-1 flex-col overflow-hidden bg-base text-fg"
      onSubmit={(e) => {
        e.preventDefault();
        e.stopPropagation();
        void form.handleSubmit();
      }}
    >
      <DockedPanelHeader
        onClose={() => local.onOpenChange(false)}
        closeLabel="Close rollup preview"
      >
        <DockedPanelTitle>Roll up Discuss outcome</DockedPanelTitle>
        <DockedPanelDescription>
          Prüfe die Diskussion und editiere das komprimierte Outcome vor dem Inject.
        </DockedPanelDescription>
      </DockedPanelHeader>

      <div class="@container min-h-0 flex-1 overflow-y-auto p-4">
        <div class="grid gap-3 @[640px]:grid-cols-2">
          <section aria-label="Discuss transcript" class="min-h-0">
            <div class="mb-1 flex items-center gap-2">
              <span class="i-mdi-forum-outline size-4 shrink-0 text-muted" aria-hidden="true" />
              <p class="flex-1 text-label">Transcript</p>
              <Badge variant="neutral">{local.transcript.length}</Badge>
            </div>
            <ul class="flex max-h-80 min-h-0 flex-col gap-1 overflow-y-auto">
              <Show
                when={local.transcript.length > 0}
                fallback={
                  <li class="rounded-card border border-card-line bg-card px-2.5 py-2 text-body text-muted">
                    Keine Nachrichten.
                  </li>
                }
              >
                <For each={local.transcript}>
                  {(entry) => (
                    <li class="rounded-card border border-card-line bg-card px-2.5 py-2 text-card-fg">
                      <p class="mb-0.5 text-code text-muted">{entry.role}</p>
                      <p class="whitespace-pre-wrap break-words text-body">{entry.body}</p>
                    </li>
                  )}
                </For>
              </Show>
            </ul>
          </section>
          <section aria-label="Outcome summary" class="flex min-h-0 flex-col">
            <div class="mb-1 flex items-center gap-2">
              <span class="i-mdi-call-merge size-4 shrink-0 text-muted" aria-hidden="true" />
              <p class="flex-1 text-label">Outcome</p>
            </div>
            <form.Field name="summary">
              {(field) => (
                <FormField
                  label=""
                  class="flex min-h-0 flex-1 flex-col"
                  error={
                    field().state.meta.errors.length > 0
                      ? field().state.meta.errors.join(', ')
                      : null
                  }
                >
                  {(f) => (
                    <Textarea
                      id={f.id}
                      aria-describedby={f.describedBy}
                      value={field().state.value}
                      onInput={(event) => {
                        const next = event.currentTarget.value;
                        field().handleChange(next);
                        local.onOutcomeChange(next);
                      }}
                      onBlur={field().handleBlur}
                      aria-label="Editable outcome summary"
                      rows={10}
                      class="min-h-40 flex-1"
                      placeholder="Komprimierte Zusammenfassung…"
                    />
                  )}
                </FormField>
              )}
            </form.Field>
            <form.Field name="saveToMemory">
              {(field) => (
                <Checkbox
                  checked={field().state.value}
                  onChange={(next) => {
                    field().handleChange(next);
                    local.onSaveToMemoryChange(next);
                  }}
                  aria-label="Also save decision to memory"
                  class="mt-2 text-body text-fg"
                  label={
                    <span class="flex items-center gap-1.5 text-body text-fg">
                      <span
                        class="i-mdi-database-outline size-4 shrink-0 text-muted"
                        aria-hidden="true"
                      />
                      Also save decision to memory.db
                    </span>
                  }
                />
              )}
            </form.Field>
          </section>
        </div>
      </div>

      <form.Subscribe selector={(state) => state.values.summary}>
        {(summary) => (
          <DockedPanelFooter>
            <Button variant="outline" type="button" onClick={() => local.onOpenChange(false)}>
              Cancel
            </Button>
            <FastTip
              label="Roll up & Inject"
              disabled={summary().trim() === '' || local.isRollingUp === true}
            >
              <Button
                variant="primary"
                type="submit"
                disabled={summary().trim() === '' || local.isRollingUp === true}
              >
                <Show
                  when={local.isRollingUp === true}
                  fallback={<span class="size-4 i-mdi-call-merge" aria-hidden="true" />}
                >
                  <Spinner size="md" />
                </Show>
                Roll up & Inject
              </Button>
            </FastTip>
          </DockedPanelFooter>
        )}
      </form.Subscribe>
    </form>
  );
}

/**
 * Docked inline outcome roll-up review panel. Shows the Discuss transcript
 * alongside the editable Outcome summary with memory opt-in and
 * `Roll up & Inject` primary action without blocking the canvas.
 */
export function RollupPreviewPanel(props: RollupPreviewPanelProps): JSX.Element {
  return (
    <DockedPanel
      open={props.open}
      onClose={() => props.onOpenChange(false)}
      ariaLabel="Roll up Discuss outcome"
      defaultSize={DEFAULT_SPLIT_WIDTHS['rollup-preview'] ?? 560}
      minSize={SPLIT_MIN_WIDTH}
      maxSize={920}
      storageKey={splitPaneKey('rollup-preview')}
      data-testid="rollup-preview-panel"
    >
      <RollupPreviewContent {...props} />
    </DockedPanel>
  );
}

export const RollupPreviewModal = RollupPreviewPanel;
