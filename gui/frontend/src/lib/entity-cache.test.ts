import { describe, expect, test } from 'bun:test';
import {
  entityCacheSize,
  invalidateEntityCache,
  loadEntityPreview,
  previewCacheKey,
} from './entity-cache';

describe('previewCacheKey', () => {
  test('scopes cache entries by repo path', () => {
    const ref = { kind: 'issue' as const, id: 'fab-1' };
    const a = previewCacheKey(ref, 'C:/repos/a');
    const b = previewCacheKey(ref, 'C:/repos/b');
    expect(a).not.toBe(b);
    expect(a).toContain('fab-1');
    expect(b).toContain('fab-1');
  });

  test('uses empty repo segment when repo is missing', () => {
    const ref = { kind: 'file' as const, id: 'src/main.ts' };
    expect(previewCacheKey(ref, null)).toBe(`\0file:${ref.id}`);
  });
});

describe('entityCache LRU bounds', () => {
  test('caps cached entity previews at 250 entries and clears on invalidation', async () => {
    invalidateEntityCache();
    expect(entityCacheSize()).toBe(0);

    for (let i = 0; i < 260; i += 1) {
      await loadEntityPreview({ kind: 'file', id: `doc-${i}.ts` }, null);
    }
    expect(entityCacheSize()).toBe(250);

    invalidateEntityCache();
    expect(entityCacheSize()).toBe(0);
  });
});
