import { describe, expect, test } from 'bun:test';
import { previewCacheKey } from './entity-cache';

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
