/**
 * Async Improve domain types (Loop Factory `canvas_improve_items`).
 * `readonly` everywhere, zero `any`.
 */

import type {
  CanvasImproveItem as BindingImproveItem,
  CanvasImproveInput as BindingImproveInput,
} from '../../bindings/github.com/ur-wesley/fabrik/gui/models';

export type ImproveCategory = 'tests' | 'security' | 'tech-debt' | 'performance';

export type ImproveStatus = 'open' | 'imported' | 'dismissed';

export const IMPROVE_CATEGORIES: readonly ImproveCategory[] = [
  'tests',
  'security',
  'tech-debt',
  'performance',
] as const;

export const IMPROVE_STATUSES: readonly ImproveStatus[] = [
  'open',
  'imported',
  'dismissed',
] as const;

export interface ImproveItem {
  readonly id: string;
  readonly board_id: string;
  readonly repo_path: string;
  readonly category: string;
  readonly title: string;
  readonly rationale: string;
  readonly file_path: string;
  readonly line_start: number;
  readonly line_end: number;
  readonly code_snippet: string;
  readonly status: string;
  readonly root_thought_id: string | null;
  readonly issue_id: string | null;
  readonly created_at: string;
  readonly updated_at: string;
}

export interface ImproveItemInput {
  readonly RepoPath: string;
  readonly Category: string;
  readonly Title: string;
  readonly Rationale: string;
  readonly FilePath: string;
  readonly LineStart: number;
  readonly LineEnd: number;
  readonly CodeSnippet: string;
  readonly Status: string;
  readonly RootThoughtID: string;
  readonly IssueID: string;
}

export function emptyImproveInput(): ImproveItemInput {
  return {
    RepoPath: '',
    Category: 'tech-debt',
    Title: '',
    Rationale: '',
    FilePath: '',
    LineStart: 0,
    LineEnd: 0,
    CodeSnippet: '',
    Status: 'open',
    RootThoughtID: '',
    IssueID: '',
  };
}

export function isImproveCategory(value: string): value is ImproveCategory {
  return (IMPROVE_CATEGORIES as readonly string[]).includes(value);
}

export function isImproveStatus(value: string): value is ImproveStatus {
  return value === 'open' || value === 'imported' || value === 'dismissed';
}

export function isOpenImprove(item: Pick<ImproveItem, 'status'>): boolean {
  return item.status === 'open';
}

export function improveRangeLabel(
  item: Pick<ImproveItem, 'file_path' | 'line_start' | 'line_end'>,
): string {
  if (item.file_path.trim() === '') {
    return '';
  }
  if (item.line_start <= 0 || item.line_end <= 0) {
    return item.file_path;
  }
  if (item.line_start === item.line_end) {
    return `${item.file_path}:${item.line_start}`;
  }
  return `${item.file_path}:${item.line_start}-${item.line_end}`;
}

export function asBinding(item: ImproveItem): BindingImproveItem {
  return {
    id: item.id,
    board_id: item.board_id,
    repo_path: item.repo_path,
    category: item.category,
    title: item.title,
    rationale: item.rationale,
    file_path: item.file_path,
    line_start: item.line_start,
    line_end: item.line_end,
    code_snippet: item.code_snippet,
    status: item.status,
    root_thought_id: item.root_thought_id,
    issue_id: item.issue_id,
    created_at: item.created_at,
    updated_at: item.updated_at,
  };
}

export function toBindingInput(input: ImproveItemInput): BindingImproveInput {
  return {
    RepoPath: input.RepoPath,
    Category: input.Category,
    Title: input.Title,
    Rationale: input.Rationale,
    FilePath: input.FilePath,
    LineStart: input.LineStart,
    LineEnd: input.LineEnd,
    CodeSnippet: input.CodeSnippet,
    Status: input.Status,
    RootThoughtID: input.RootThoughtID,
    IssueID: input.IssueID,
  };
}
