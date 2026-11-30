import { describe, expect, test } from 'bun:test';
import { filterDropItemsForProject } from './drop-project-scope';

describe('filterDropItemsForProject', () => {
  test('returns only items scoped to active canvas project', () => {
    const items = [
      { id: '1', project_id: 'cp-a' },
      { id: '2', project_id: 'cp-b' },
      { id: '3', project_id: null },
    ];
    expect(filterDropItemsForProject(items, 'cp-a').map((row) => row.id)).toEqual(['1']);
  });

  test('without active project shows unscoped drops only', () => {
    const items = [
      { id: '1', project_id: 'cp-a' },
      { id: '2', project_id: '' },
    ];
    expect(filterDropItemsForProject(items, null).map((row) => row.id)).toEqual(['2']);
  });
});
