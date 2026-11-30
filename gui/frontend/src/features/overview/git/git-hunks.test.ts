import { describe, expect, it } from 'bun:test';
import { buildHunkPatch, findDiffFile, parseUnifiedDiff } from './git-hunks';

const RAW = [
  'diff --git a/src/a.ts b/src/a.ts',
  'index 1111111..2222222 100644',
  '--- a/src/a.ts',
  '+++ b/src/a.ts',
  '@@ -1,3 +1,3 @@',
  ' one',
  '-two',
  '+TWO',
  ' three',
  '@@ -10,2 +10,3 @@ function x() {',
  ' ten',
  '+ten and a half',
  ' eleven',
  '\\ No newline at end of file',
  'diff --git a/old.txt b/old.txt',
  'deleted file mode 100644',
  'index 3333333..0000000',
  '--- a/old.txt',
  '+++ /dev/null',
  '@@ -1 +0,0 @@',
  '-gone',
  'diff --git a/img.png b/img.png',
  'index 4444444..5555555 100644',
  'Binary files a/img.png and b/img.png differ',
  'diff --git a/from.txt b/to.txt',
  'similarity index 100%',
  'rename from from.txt',
  'rename to to.txt',
  '',
].join('\n');

describe('parseUnifiedDiff', () => {
  it('splits files and hunks', () => {
    const files = parseUnifiedDiff(RAW);
    expect(files.map((f) => f.path)).toEqual(['src/a.ts', 'old.txt', 'img.png', 'to.txt']);

    const a = files[0];
    expect(a?.hunks).toHaveLength(2);
    expect(a?.hunks[0]?.additions).toBe(1);
    expect(a?.hunks[0]?.deletions).toBe(1);
    expect(a?.hunks[1]?.header).toBe('@@ -10,2 +10,3 @@ function x() {');
    expect(a?.hunks[1]?.lines.at(-1)).toBe('\\ No newline at end of file');

    expect(files[1]?.hunks[0]?.deletions).toBe(1);
    expect(files[2]?.binary).toBe(true);
    expect(files[2]?.hunks).toHaveLength(0);
    expect(files[3]?.hunks).toHaveLength(0);
  });

  it('returns no files for empty input', () => {
    expect(parseUnifiedDiff('')).toEqual([]);
    expect(parseUnifiedDiff('\n')).toEqual([]);
  });

  it('keeps CR characters of CRLF files inside lines', () => {
    const files = parseUnifiedDiff(
      [
        'diff --git a/w.txt b/w.txt',
        '--- a/w.txt',
        '+++ b/w.txt',
        '@@ -1 +1 @@',
        '-a\r',
        '+b\r',
        '',
      ].join('\n'),
    );
    expect(files[0]?.hunks[0]?.lines).toEqual(['-a\r', '+b\r']);
  });
});

describe('buildHunkPatch', () => {
  it('emits the file header plus one hunk', () => {
    const files = parseUnifiedDiff(RAW);
    const a = findDiffFile(files, 'src/a.ts');
    expect(a).toBeDefined();
    if (a === undefined || a.hunks[1] === undefined) {
      return;
    }
    const patch = buildHunkPatch(a, a.hunks[1]);
    expect(patch).toBe(
      [
        'diff --git a/src/a.ts b/src/a.ts',
        'index 1111111..2222222 100644',
        '--- a/src/a.ts',
        '+++ b/src/a.ts',
        '@@ -10,2 +10,3 @@ function x() {',
        ' ten',
        '+ten and a half',
        ' eleven',
        '\\ No newline at end of file',
        '',
      ].join('\n'),
    );
  });
});
