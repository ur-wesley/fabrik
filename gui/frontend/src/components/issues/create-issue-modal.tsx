import { type JSX, Show } from 'solid-js';
import {
  DockedPanel,
  DockedPanelDescription,
  DockedPanelFooter,
  DockedPanelHeader,
  DockedPanelTitle,
} from '../../components/layout/docked-panel';
import { DEFAULT_SPLIT_WIDTHS, SPLIT_MIN_WIDTH, splitPaneKey } from '../../core/constants';
import { Button } from '../../components/ui/button';
import { FastTip } from '../../components/ui/action-tooltip';
import { ComboboxField } from '../../components/ui/combobox';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { SelectField, type SelectFieldOption } from '../../components/ui/select';
import type { CreateIssueInput, Issue } from '../../types/issue';
import {
  ISSUE_KIND_OPTIONS,
  ISSUE_PRIORITY_OPTIONS,
  parseIssueKind,
  parseIssuePriority,
  parseIssueStatus,
} from './issue-form-model';
import { TicketEditorTabs } from './ticket-editor-tabs';
import { TicketLabelsInput } from './ticket-labels-input';
import { TicketTemplateStrip } from './ticket-template-strip';
import {
  addDraftOptionalSection,
  removeDraftAcceptanceItem,
  removeDraftSection,
  removeDraftStep,
  updateDraftAcceptanceItem,
  updateDraftSectionText,
  updateDraftStepText,
  type TicketSectionSpec,
} from './ticket-templates';
import { useCreateIssueController } from './use-create-issue-controller';
import { AssigneePicker } from './assignee-picker';
import { Kbd } from '../../components/ui/kbd';
import { Spinner } from '../../components/ui/spinner';

export interface CreateIssueModalProps {
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly onSubmit: (input: CreateIssueInput) => Promise<void>;
  readonly issues?: readonly Issue[];
}

/** egui can_submit_create parity: not busy and a non-blank title. */
export function canSubmitCreate(title: string, busy: boolean, hasRepo: boolean): boolean {
  return !busy && hasRepo && title.trim().length > 0;
}

const CREATE_STATUS_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'backlog', label: 'Backlog (Triage)' },
  { value: 'open', label: 'Open (Agent Ready)' },
];

export function CreateIssuePanel(props: CreateIssueModalProps): JSX.Element {
  const ctrl = useCreateIssueController({
    open: () => props.open,
    onOpenChange: (open) => props.onOpenChange(open),
    onSubmit: (input) => props.onSubmit(input),
    issues: () => props.issues ?? [],
  });
  const form = ctrl.form;

  const closePanel = (): void => {
    ctrl.setSubmitError(null);
    props.onOpenChange(false);
  };

  return (
    <DockedPanel
      open={props.open}
      onClose={closePanel}
      ariaLabel="New ticket"
      defaultSize={DEFAULT_SPLIT_WIDTHS['create-issue'] ?? 520}
      minSize={SPLIT_MIN_WIDTH}
      maxSize={860}
      storageKey={splitPaneKey('create-issue')}
      data-testid="create-issue-panel"
    >
      <form
        class="flex min-h-0 flex-1 flex-col overflow-hidden"
        onSubmit={(e) => {
          e.preventDefault();
          e.stopPropagation();
          void form.handleSubmit();
        }}
        onKeyDown={(e) => {
          if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
            const title = form.getFieldValue('title');
            if (canSubmitCreate(title, form.state.isSubmitting, ctrl.hasRepo())) {
              e.preventDefault();
              void form.handleSubmit();
            }
          }
        }}
      >
        <DockedPanelHeader
          onClose={closePanel}
          closeLabel="Close new ticket panel"
          class="px-5 py-3"
        >
          <DockedPanelTitle>New ticket</DockedPanelTitle>
          <DockedPanelDescription>
            {ctrl.activeTemplate().label} — {ctrl.activeTemplate().shortDescription}
          </DockedPanelDescription>
        </DockedPanelHeader>

        <div class="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">
          <TicketTemplateStrip activeId={ctrl.draft().templateId} onSelect={ctrl.applyTemplate} />

          <form.Field name="title">
            {(field) => (
              <FormField
                label="Title"
                for="create-issue-title"
                labelClass="text-fg"
                error={
                  field().state.meta.errors.length > 0 ? field().state.meta.errors.join(', ') : null
                }
              >
                {(f) => (
                  <Input
                    id={f.id}
                    aria-describedby={f.describedBy}
                    placeholder="Short, clear summary of the work or bug (required)"
                    invalid={f.invalid}
                    value={field().state.value}
                    onInput={(e) => field().handleChange(e.currentTarget.value)}
                    onBlur={field().handleBlur}
                  />
                )}
              </FormField>
            )}
          </form.Field>

          <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
            <form.Field name="kind">
              {(field) => (
                <FormField label="Kind" for="create-issue-kind" labelClass="text-fg">
                  {(f) => (
                    <SelectField
                      id={f.id}
                      title="Ticket kind"
                      value={field().state.value}
                      onChange={(v) => field().handleChange(parseIssueKind(v))}
                      options={ISSUE_KIND_OPTIONS}
                    />
                  )}
                </FormField>
              )}
            </form.Field>

            <form.Field name="status">
              {(field) => (
                <FormField label="Initial Status" for="create-issue-status" labelClass="text-fg">
                  {(f) => (
                    <SelectField
                      id={f.id}
                      title="Initial status"
                      value={field().state.value}
                      onChange={(v) => field().handleChange(parseIssueStatus(v))}
                      options={CREATE_STATUS_OPTIONS}
                    />
                  )}
                </FormField>
              )}
            </form.Field>

            <form.Field name="priority">
              {(field) => (
                <FormField label="Priority" for="create-issue-priority" labelClass="text-fg">
                  {(f) => (
                    <SelectField
                      id={f.id}
                      title="Issue priority"
                      value={String(field().state.value)}
                      onChange={(v) => field().handleChange(parseIssuePriority(v))}
                      options={ISSUE_PRIORITY_OPTIONS}
                    />
                  )}
                </FormField>
              )}
            </form.Field>
          </div>

          <div class="flex flex-col gap-1">
            <p class="text-label" id="create-issue-assignee-label">
              Assignee
            </p>
            <AssigneePicker
              value={ctrl.assignee()}
              agents={ctrl.dirAgents().map((a) => ({ id: a.id, slug: a.slug, name: a.name }))}
              squads={ctrl.dirSquads().map((s) => ({
                id: s.id,
                slug: s.slug,
                name: s.name,
                leaderName: ctrl.dirAgents().find((a) => a.id === s.leader_id)?.name ?? s.leader_id,
              }))}
              workloads={[...ctrl.dirWorkloads()]}
              onSelect={ctrl.setAssignee}
            />
            <form.Subscribe selector={(formState) => formState.values.status}>
              {(status) => (
                <Show
                  when={
                    status() === 'backlog' &&
                    (ctrl.assignee().type === 'agent' || ctrl.assignee().type === 'squad')
                  }
                >
                  <p class="text-meta italic text-muted">
                    Backlog — {ctrl.assignee().label} starts when the issue moves to Open.
                  </p>
                </Show>
              )}
            </form.Subscribe>
          </div>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <form.Field name="parent_id">
              {(field) => (
                <FormField label="Parent Ticket" for="create-issue-parent" labelClass="text-fg">
                  {(f) => (
                    <div class="flex items-center gap-1.5">
                      <div class="min-w-0 flex-1">
                        <Show
                          when={ctrl.parentOptions().length > 0}
                          fallback={
                            <Input
                              id={f.id}
                              placeholder="Optional (e.g. f-1a2b3c4d)"
                              value={field().state.value}
                              onInput={(e) => field().handleChange(e.currentTarget.value)}
                              onBlur={field().handleBlur}
                              class="text-code"
                            />
                          }
                        >
                          <ComboboxField
                            id={f.id}
                            title="Parent ticket"
                            placeholder="Optional — search by ID or title…"
                            value={field().state.value}
                            onChange={(v) => field().handleChange(v)}
                            options={ctrl.parentOptions()}
                            class="text-body"
                          />
                        </Show>
                      </div>
                      <Show when={field().state.value !== ''}>
                        <Button
                          variant="ghost"
                          size="sm"
                          type="button"
                          onClick={() => field().handleChange('')}
                          class="h-auto shrink-0 px-1 py-0 text-meta text-muted hover:text-fg"
                        >
                          Clear
                        </Button>
                      </Show>
                    </div>
                  )}
                </FormField>
              )}
            </form.Field>

            <FormField label="Labels" for="create-issue-labels" labelClass="text-fg">
              <TicketLabelsInput
                id="create-issue-labels"
                labels={ctrl.labels()}
                suggestions={ctrl.labelSuggestions()}
                onChange={ctrl.setLabels}
              />
            </FormField>
          </div>

          <TicketEditorTabs
            tab={ctrl.editorTab()}
            onTabChange={ctrl.handleTabChange}
            sections={ctrl.draft().sections}
            acceptance={ctrl.draft().acceptance}
            rawBody={ctrl.rawBody()}
            rawAcceptance={ctrl.rawAcceptance()}
            previewBody={ctrl.previewBody()}
            previewAcceptance={ctrl.previewAcceptance()}
            onRawBodyChange={ctrl.setRawBody}
            onRawAcceptanceChange={ctrl.setRawAcceptance}
            onChangeSectionText={(key, value) =>
              ctrl.setDraft((prev) => updateDraftSectionText(prev, key, value))
            }
            onChangeStepText={(sectionKey, itemId, text) =>
              ctrl.setDraft((prev) => updateDraftStepText(prev, sectionKey, itemId, text))
            }
            onAddStep={ctrl.addStep}
            onRemoveStep={(sectionKey, itemId) =>
              ctrl.setDraft((prev) => removeDraftStep(prev, sectionKey, itemId))
            }
            onAddOptionalSection={(spec: TicketSectionSpec) =>
              ctrl.setDraft((prev) => addDraftOptionalSection(prev, spec))
            }
            onRemoveSection={(key) => ctrl.setDraft((prev) => removeDraftSection(prev, key))}
            onChangeAcceptanceItem={(id, text) =>
              ctrl.setDraft((prev) => updateDraftAcceptanceItem(prev, id, text))
            }
            onAddAcceptanceItem={ctrl.addAcceptanceItem}
            onRemoveAcceptanceItem={(id) =>
              ctrl.setDraft((prev) => removeDraftAcceptanceItem(prev, id))
            }
          />

          <Show when={ctrl.submitError() !== null}>
            <p role="alert" class="text-meta text-danger">
              {ctrl.submitError() ?? ''}
            </p>
          </Show>
        </div>

        <form.Subscribe
          selector={(formState) => ({
            title: formState.values.title,
            canSubmit: formState.canSubmit,
            isSubmitting: formState.isSubmitting,
          })}
        >
          {(formSlice) => (
            <DockedPanelFooter class="justify-between px-5 py-3">
              <span class="hidden text-meta text-muted sm:inline">
                <Kbd combo="Mod+Enter" /> to create
              </span>
              <div class="flex items-center gap-2">
                <Show
                  when={formSlice().isSubmitting}
                  fallback={
                    <>
                      <FastTip label="Cancel" disabled={formSlice().isSubmitting}>
                        <Button
                          variant="outline"
                          size="sm"
                          type="button"
                          onClick={closePanel}
                          disabled={formSlice().isSubmitting}
                        >
                          Cancel
                        </Button>
                      </FastTip>
                      <FastTip
                        label={
                          ctrl.currentRepo() === null
                            ? 'Pick a Fabrik repo first'
                            : 'Create ticket in Fabrik store'
                        }
                        disabled={
                          !canSubmitCreate(
                            formSlice().title,
                            formSlice().isSubmitting,
                            ctrl.hasRepo(),
                          )
                        }
                      >
                        <Button
                          variant="primary"
                          size="sm"
                          type="submit"
                          disabled={
                            !canSubmitCreate(
                              formSlice().title,
                              formSlice().isSubmitting,
                              ctrl.hasRepo(),
                            )
                          }
                        >
                          Create ticket
                        </Button>
                      </FastTip>
                    </>
                  }
                >
                  <Spinner size="md" />
                  <span class="text-meta italic text-muted">Creating…</span>
                </Show>
              </div>
            </DockedPanelFooter>
          )}
        </form.Subscribe>
      </form>
    </DockedPanel>
  );
}

export const CreateIssueModal = CreateIssuePanel;
