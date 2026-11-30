/**
 * Drop scratchpad domain types (Loop Factory `canvas_drop_items`).
 * `readonly` everywhere, zero `any`.
 */

import type {
  CanvasDropItem as BindingDropItem,
  CanvasDropItemInput as BindingDropItemInput,
  CanvasTriageSuggestion as BindingTriageSuggestion,
} from '../../bindings/github.com/ur-wesley/fabrik/gui/models';

export type DropStatus = 'unsorted' | 'triaged' | 'archived';

export type CanvasTriageSuggestion = BindingTriageSuggestion;

export type DropKind = 'note' | 'task' | 'constraint' | 'context' | 'root' | 'discuss';

export const DROP_STATUSES: readonly DropStatus[] = ['unsorted', 'triaged', 'archived'] as const;

export const DROP_KINDS: readonly DropKind[] = [
  'note',
  'task',
  'constraint',
  'context',
  'root',
  'discuss',
] as const;

export interface DropItem {
  readonly id: string;
  readonly project_id: string;
  readonly board_id: string | null;
  readonly body: string;
  readonly kind: string;
  readonly source: string;
  readonly tags_json: string;
  readonly status: string;
  readonly target_thought_id: string | null;
  readonly created_at: string;
  readonly updated_at: string;
}

export interface DropItemInput {
  readonly BoardID: string;
  readonly Body: string;
  readonly Kind: string;
  readonly Source: string;
  readonly TagsJSON: string;
  readonly Status: string;
  readonly TargetThoughtID: string;
  readonly ProjectID?: string;
  readonly ClearProject?: boolean;
}

export function emptyDropInput(): DropItemInput {
  return {
    ProjectID: '',
    ClearProject: false,
    BoardID: '',
    Body: '',
    Kind: 'note',
    Source: 'hotkey',
    TagsJSON: '[]',
    Status: 'unsorted',
    TargetThoughtID: '',
  };
}

export function isDropStatus(value: string): value is DropStatus {
  return value === 'unsorted' || value === 'triaged' || value === 'archived';
}

export function dropTags(item: Pick<DropItem, 'tags_json'>): readonly string[] {
  const raw = item.tags_json.trim();
  if (raw === '' || raw === 'null' || raw === '[]') {
    return [];
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) {
      return [];
    }
    return parsed.filter((v): v is string => typeof v === 'string' && v.trim() !== '');
  } catch {
    return [];
  }
}

export function isUnsorted(item: Pick<DropItem, 'status'>): boolean {
  return item.status === 'unsorted';
}

export function asBinding(item: DropItem): BindingDropItem {
  return {
    id: item.id,
    project_id: item.project_id,
    board_id: item.board_id,
    body: item.body,
    kind: item.kind,
    source: item.source,
    tags_json: item.tags_json,
    status: item.status,
    target_thought_id: item.target_thought_id,
    created_at: item.created_at,
    updated_at: item.updated_at,
  };
}

export function toInput(
  item: Pick<DropItem, 'body' | 'kind' | 'source' | 'tags_json' | 'status'>,
): DropItemInput {
  return {
    ProjectID: '',
    ClearProject: false,
    BoardID: '',
    Body: item.body,
    Kind: item.kind,
    Source: item.source,
    TagsJSON: item.tags_json,
    Status: item.status,
    TargetThoughtID: '',
  };
}

export function toBindingInput(input: DropItemInput): BindingDropItemInput {
  return {
    ProjectID: input.ProjectID ?? '',
    ClearProject: input.ClearProject ?? false,
    BoardID: input.BoardID,
    Body: input.Body,
    Kind: input.Kind,
    Source: input.Source,
    TagsJSON: input.TagsJSON,
    Status: input.Status,
    TargetThoughtID: input.TargetThoughtID,
  };
}
