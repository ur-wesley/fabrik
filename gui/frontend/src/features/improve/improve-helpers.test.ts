import { describe, expect, test } from 'bun:test';
import type { CanvasImproveItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  formatSnippetLines,
  improveCategoryLabel,
  nextSelectedIdAfterRemoval,
  rangeLabel,
  sortImproveItems,
} from './improve-helpers';

function makeItem(overrides: Partial<CanvasImproveItem> = {}): CanvasImproveItem {
  return {
    id: 'ci-1',
    board_id: 'cb-1',
    repo_path: '/repo',
    category: 'tech-debt',
    title: 'Sample item',
    rationale: 'Because',
    file_path: 'src/a.ts',
    line_start: 10,
    line_end: 12,
    code_snippet: 'const a = 1;\nconst b = 2;',
    status: 'open',
    root_thought_id: null,
    issue_id: null,
    created_at: '2026-11-30T10:00:00Z',
    updated_at: '2026-11-30T10:00:00Z',
    ...overrides,
  };
}

describe('improve-helpers', () => {
  test('rangeLabel formats file and range or falls back cleanly', () => {
    expect(rangeLabel(makeItem({ file_path: '', line_start: 0, line_end: 0 }))).toBe('—');
    expect(rangeLabel(makeItem({ file_path: 'a.go', line_start: 0, line_end: 0 }))).toBe('a.go');
    expect(rangeLabel(makeItem({ file_path: 'a.go', line_start: 4, line_end: 4 }))).toBe('a.go:4');
    expect(rangeLabel(makeItem({ file_path: 'a.go', line_start: 4, line_end: 9 }))).toBe(
      'a.go:4-9',
    );
  });

  test('sortImproveItems orders by priority (security > performance > tech-debt > tests)', () => {
    const items = [
      makeItem({ id: 't', category: 'tests' }),
      makeItem({ id: 'd', category: 'tech-debt' }),
      makeItem({ id: 's', category: 'security' }),
      makeItem({ id: 'p', category: 'performance' }),
    ];
    expect(sortImproveItems(items, 'priority').map((i) => i.id)).toEqual(['s', 'p', 'd', 't']);
    expect(sortImproveItems(items, 'file').map((i) => i.id).length).toBe(4);
  });

  test('nextSelectedIdAfterRemoval picks next neighbor or previous when removing tail', () => {
    const list = [{ id: '1' }, { id: '2' }, { id: '3' }];
    expect(nextSelectedIdAfterRemoval(list, '1')).toBe('2');
    expect(nextSelectedIdAfterRemoval(list, '2')).toBe('3');
    expect(nextSelectedIdAfterRemoval(list, '3')).toBe('2');
    expect(nextSelectedIdAfterRemoval([{ id: '1' }], '1')).toBeNull();
  });

  test('formatSnippetLines numbers lines starting at line_start', () => {
    expect(formatSnippetLines('  ', 5)).toEqual([]);
    expect(formatSnippetLines('line a\nline b', 12)).toEqual([
      { lineNumber: 12, text: 'line a' },
      { lineNumber: 13, text: 'line b' },
    ]);
  });

  test('improveCategoryLabel returns human readable titles', () => {
    expect(improveCategoryLabel('security')).toBe('Security');
    expect(improveCategoryLabel('tech-debt')).toBe('Tech-Debt');
  });
});
