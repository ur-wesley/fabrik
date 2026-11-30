import { describe, expect, test } from 'bun:test';
import {
  DIFF_FILE_HEADER_PX,
  buildSingleHunkPatch,
  estimateFileDiffHeight,
  filterDiffDocuments,
  findDiffSearchMatches,
  parseDiffDocuments,
} from './diff-model';

const SAMPLE_PATCH = [
  'diff --git a/src/alpha.ts b/src/alpha.ts',
  'index 1111111..2222222 100644',
  '--- a/src/alpha.ts',
  '+++ b/src/alpha.ts',
  '@@ -1,3 +1,4 @@',
  ' const a = 1;',
  '-const b = 2;',
  '+const b = 3;',
  '+const c = 4;',
  ' export { a, b };',
  'diff --git a/src/new_file.ts b/src/new_file.ts',
  'new file mode 100644',
  '--- /dev/null',
  '+++ b/src/new_file.ts',
  '@@ -0,0 +1,2 @@',
  '+export const hello = "world";',
  '+export const answer = 42;',
].join('\n');

describe('diff-model', () => {
  test('parseDiffDocuments extracts files, statuses, counts, and rawPatch', () => {
    const docs = parseDiffDocuments(SAMPLE_PATCH);
    expect(docs.length).toBe(2);

    expect(docs[0]?.path).toBe('src/alpha.ts');
    expect(docs[0]?.status).toBe('M');
    expect(docs[0]?.additions).toBe(2);
    expect(docs[0]?.deletions).toBe(1);
    expect(docs[0]?.hunkCount).toBe(1);
    expect(docs[0]?.dir).toBe('src');
    expect(docs[0]?.name).toBe('alpha.ts');

    expect(docs[1]?.path).toBe('src/new_file.ts');
    expect(docs[1]?.status).toBe('A');
    expect(docs[1]?.additions).toBe(2);
    expect(docs[1]?.deletions).toBe(0);
  });

  test('filterDiffDocuments filters by path or filename', () => {
    const docs = parseDiffDocuments(SAMPLE_PATCH);
    expect(filterDiffDocuments(docs, 'new_file').map((d) => d.path)).toEqual(['src/new_file.ts']);
    expect(filterDiffDocuments(docs, '  ').length).toBe(2);
  });

  test('findDiffSearchMatches locates matching lines across files', () => {
    const docs = parseDiffDocuments(SAMPLE_PATCH);
    const matches = findDiffSearchMatches(docs, 'hello');
    expect(matches.length).toBe(1);
    expect(matches[0]?.path).toBe('src/new_file.ts');
    expect(matches[0]?.side).toBe('additions');
    expect(matches[0]?.lineNumber).toBe(1);
  });

  test('buildSingleHunkPatch produces valid single-hunk unified patch', () => {
    const docs = parseDiffDocuments(SAMPLE_PATCH);
    const first = docs[0];
    expect(first).toBeDefined();
    if (first === undefined) {
      return;
    }
    const patch = buildSingleHunkPatch(first, 0);
    expect(patch).toContain('diff --git a/src/alpha.ts b/src/alpha.ts');
    expect(patch).toContain('@@ -1,3 +1,4 @@');
    expect(patch).toContain('+const b = 3;');
  });

  test('estimateFileDiffHeight reflects collapsed and expanded diff metrics', () => {
    const docs = parseDiffDocuments(SAMPLE_PATCH);
    const first = docs[0];
    expect(first).toBeDefined();
    if (first === undefined) {
      return;
    }
    expect(estimateFileDiffHeight(first, true)).toBe(DIFF_FILE_HEADER_PX);
    expect(estimateFileDiffHeight(first, false)).toBeGreaterThan(DIFF_FILE_HEADER_PX + 60);
  });
});
