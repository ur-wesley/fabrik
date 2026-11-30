import type {
  CanvasImproveInput,
  CanvasImproveItem,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';

export type ImproveFilter = 'all' | 'tests' | 'security' | 'tech-debt' | 'performance';
export type ImproveStatusFilter = 'open' | 'dismissed' | 'imported' | 'all';
export type ImproveSort = 'priority' | 'newest' | 'file';

export const IMPROVE_FILTERS: readonly { readonly id: ImproveFilter; readonly label: string }[] = [
  { id: 'all', label: 'All categories' },
  { id: 'security', label: 'Security' },
  { id: 'performance', label: 'Performance' },
  { id: 'tech-debt', label: 'Tech-Debt' },
  { id: 'tests', label: 'Tests' },
];

export const IMPROVE_STATUS_FILTERS: readonly {
  readonly id: ImproveStatusFilter;
  readonly label: string;
}[] = [
  { id: 'open', label: 'Open' },
  { id: 'imported', label: 'Imported' },
  { id: 'dismissed', label: 'Dismissed' },
  { id: 'all', label: 'All' },
];

export const IMPROVE_SORT_OPTIONS: readonly {
  readonly value: ImproveSort;
  readonly label: string;
}[] = [
  { value: 'priority', label: 'Priority' },
  { value: 'newest', label: 'Newest' },
  { value: 'file', label: 'File' },
];

const CATEGORY_LABELS: Readonly<Record<string, string>> = {
  security: 'Security',
  performance: 'Performance',
  'tech-debt': 'Tech-Debt',
  tests: 'Tests',
};

const CATEGORY_RANK: Readonly<Record<string, number>> = {
  security: 0,
  performance: 1,
  'tech-debt': 2,
  tests: 3,
};

export interface SnippetLine {
  readonly lineNumber: number;
  readonly text: string;
}

export function improveCategoryLabel(category: string): string {
  return CATEGORY_LABELS[category.toLowerCase()] ?? category;
}

export function isImproveFilter(value: string): value is ImproveFilter {
  return IMPROVE_FILTERS.some((entry) => entry.id === value);
}

export function isImproveStatusFilter(value: string): value is ImproveStatusFilter {
  return IMPROVE_STATUS_FILTERS.some((entry) => entry.id === value);
}

export function isImproveSort(value: string): value is ImproveSort {
  return IMPROVE_SORT_OPTIONS.some((entry) => entry.value === value);
}

export function rangeLabel(
  item: Pick<CanvasImproveItem, 'file_path' | 'line_start' | 'line_end'>,
): string {
  const file = item.file_path.trim();
  if (file === '') {
    return '—';
  }
  if (item.line_start <= 0 || item.line_end <= 0) {
    return file;
  }
  if (item.line_start === item.line_end) {
    return `${file}:${item.line_start}`;
  }
  return `${file}:${item.line_start}-${item.line_end}`;
}

export function sortImproveItems(
  items: readonly CanvasImproveItem[],
  sortBy: ImproveSort,
): readonly CanvasImproveItem[] {
  const copy = [...items];
  copy.sort((a, b) => {
    if (sortBy === 'file') {
      const aEmpty = a.file_path.trim() === '';
      const bEmpty = b.file_path.trim() === '';
      if (aEmpty !== bEmpty) return aEmpty ? 1 : -1;
      const fp = a.file_path.localeCompare(b.file_path);
      if (fp !== 0) return fp;
      if (a.line_start !== b.line_start) return a.line_start - b.line_start;
      return a.title.localeCompare(b.title);
    }
    if (sortBy === 'newest') {
      const dt = b.created_at.localeCompare(a.created_at);
      if (dt !== 0) return dt;
    }
    const ra = CATEGORY_RANK[a.category.toLowerCase()] ?? 9;
    const rb = CATEGORY_RANK[b.category.toLowerCase()] ?? 9;
    if (ra !== rb) return ra - rb;
    const dt = b.created_at.localeCompare(a.created_at);
    if (dt !== 0) return dt;
    return a.title.localeCompare(b.title);
  });
  return copy;
}

export function nextSelectedIdAfterRemoval(
  list: readonly Pick<CanvasImproveItem, 'id'>[],
  removedId: string,
): string | null {
  const idx = list.findIndex((item) => item.id === removedId);
  if (idx < 0) {
    return list[0]?.id ?? null;
  }
  const next = list[idx + 1];
  if (next !== undefined) {
    return next.id;
  }
  const prev = list[idx - 1];
  return prev !== undefined ? prev.id : null;
}

export function formatSnippetLines(snippet: string, lineStart: number): readonly SnippetLine[] {
  if (snippet.trim() === '') {
    return [];
  }
  const base = lineStart > 0 ? lineStart : 1;
  return snippet
    .replace(/\r\n/g, '\n')
    .split('\n')
    .map((text, index) => ({
      lineNumber: base + index,
      text,
    }));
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
