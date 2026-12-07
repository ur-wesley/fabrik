import { For, type JSX, Show } from 'solid-js';
import { Button } from '../../components/ui/button';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { Textarea } from '../../components/ui/textarea';
import type { DepNode } from '../../types/issue';
import { DepCard, SectionTitle } from './detail-sections';

export interface DetailEditFormProps {
  readonly body: string;
  readonly acceptance: string;
  readonly parentId: string;
  readonly busy: boolean;
  readonly onBodyChange: (value: string) => void;
  readonly onAcceptanceChange: (value: string) => void;
  readonly onParentChange: (value: string) => void;
  readonly onCancel: () => void;
  readonly onSave: () => void;
}

export function DetailEditForm(props: DetailEditFormProps): JSX.Element {
  return (
    <div class="space-y-3">
      <FormField label="Description (Markdown)" for="detail-edit-body">
        <Textarea
          id="detail-edit-body"
          rows={6}
          value={props.body}
          onInput={(e) => props.onBodyChange(e.currentTarget.value)}
        />
      </FormField>
      <FormField label="Acceptance Criteria" for="detail-edit-acceptance">
        <Textarea
          id="detail-edit-acceptance"
          rows={3}
          value={props.acceptance}
          onInput={(e) => props.onAcceptanceChange(e.currentTarget.value)}
        />
      </FormField>
      <FormField label="Parent Ticket ID (leave blank to clear)" for="detail-edit-parent">
        <Input
          id="detail-edit-parent"
          placeholder="f-xxxxxxxx"
          value={props.parentId}
          onInput={(e) => props.onParentChange(e.currentTarget.value)}
          class="text-code"
        />
      </FormField>
      <div class="flex justify-end gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => props.onCancel()}
          disabled={props.busy}
        >
          Cancel
        </Button>
        <Button
          type="button"
          variant="primary"
          size="sm"
          onClick={() => props.onSave()}
          disabled={props.busy}
        >
          Save changes
        </Button>
      </div>
    </div>
  );
}

export interface DetailSubtasksProps {
  readonly children: readonly DepNode[];
  readonly draftTitle: string;
  readonly busy: boolean;
  readonly onDraftChange: (value: string) => void;
  readonly onAdd: () => void;
  readonly onOpen: (id: string) => void;
}

export function DetailSubtasks(props: DetailSubtasksProps): JSX.Element {
  return (
    <div>
      <SectionTitle
        quiet
        icon="i-mdi-file-tree-outline"
        label="Subtasks"
        count={props.children.length}
      />
      <Show when={props.children.length > 0}>
        <div class="mb-2 flex flex-col gap-1.5">
          <For each={props.children}>
            {(child) => <DepCard dep={child} onOpen={props.onOpen} />}
          </For>
        </div>
      </Show>
      <form
        class="flex gap-1.5"
        onSubmit={(e) => {
          e.preventDefault();
          props.onAdd();
        }}
      >
        <Input
          aria-label="Add subtask"
          placeholder="Add agent subtask (Enter)…"
          value={props.draftTitle}
          disabled={props.busy}
          onInput={(e) => props.onDraftChange(e.currentTarget.value)}
          class="h-7 flex-1 text-body"
        />
        <Button
          type="submit"
          size="sm"
          variant="secondary"
          disabled={props.busy || props.draftTitle.trim() === ''}
          class="h-7 text-body"
        >
          + Subtask
        </Button>
      </form>
    </div>
  );
}

export interface StageBarrierChipProps {
  readonly assigneeLabel: string;
  readonly assigneeType: string;
  readonly subtaskCount: number;
}

/**
 * Subtle System stage-barrier chip: shown when an issue has subtasks and an
 * Agent/Squad assignee, noting the system wakes the owner as stages finish.
 */
export function StageBarrierChip(props: StageBarrierChipProps): JSX.Element {
  return (
    <Show
      when={
        props.subtaskCount > 0 &&
        (props.assigneeType === 'agent' || props.assigneeType === 'squad') &&
        props.assigneeLabel.trim() !== ''
      }
    >
      <p
        data-testid="stage-barrier-chip"
        class="flex items-center gap-1.5 rounded-control border border-line-subtle bg-raised px-2 py-1 text-meta text-muted"
      >
        <span
          class="i-mdi-shield-check-outline size-3.5 shrink-0 text-accent-text"
          aria-hidden="true"
        />
        <span class="min-w-0 flex-1 truncate">
          System wakes {props.assigneeLabel} when a stage finishes
        </span>
      </p>
    </Show>
  );
}
