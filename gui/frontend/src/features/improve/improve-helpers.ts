import type {
  CanvasImproveInput,
  CanvasImproveItem,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';

export type ImproveFilter = 'all' | 'tests' | 'security' | 'tech-debt' | 'performance';
export type ImproveStatusFilter = 'open' | 'dismissed' | 'imported' | 'all';

export const IMPROVE_FILTERS: readonly { readonly id: ImproveFilter; readonly label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'tests', label: 'Tests' },
  { id: 'security', label: 'Security' },
  { id: 'tech-debt', label: 'Tech-Debt' },
  { id: 'performance', label: 'Performance' },
];

export const IMPROVE_STATUS_FILTERS: readonly {
  readonly id: ImproveStatusFilter;
  readonly label: string;
}[] = [
  { id: 'open', label: 'Open' },
  { id: 'dismissed', label: 'Dismissed' },
  { id: 'imported', label: 'Imported' },
  { id: 'all', label: 'All' },
];

export function rangeLabel(
  item: Pick<CanvasImproveItem, 'file_path' | 'line_start' | 'line_end'>,
): string {
  if (item.file_path.trim() === '') {
    return '—';
  }
  if (item.line_start <= 0 || item.line_end <= 0) {
    return item.file_path;
  }
  if (item.line_start === item.line_end) {
    return `${item.file_path}:${item.line_start}`;
  }
  return `${item.file_path}:${item.line_start}-${item.line_end}`;
}

export function dismissInput(item: CanvasImproveItem): CanvasImproveInput {
  return {
    RepoPath: item.repo_path,
    Category: item.category,
    Title: item.title,
    Rationale: item.rationale,
    FilePath: item.file_path,
    LineStart: item.line_start,
    LineEnd: item.line_end,
    CodeSnippet: item.code_snippet,
    Status: 'dismissed',
    RootThoughtID: item.root_thought_id ?? '',
    IssueID: item.issue_id ?? '',
  };
}

export function openInput(item: CanvasImproveItem): CanvasImproveInput {
  return { ...dismissInput(item), Status: 'open' };
}

export function restoreInput(item: CanvasImproveItem): CanvasImproveInput {
  return { ...dismissInput(item), Status: item.status };
}
