import { expect, test } from 'bun:test';
import { matchingChangedFiles } from './workbench-files-model';

test('Changed counts full paths case-insensitively and restores all rows on clear', () => {
  const paths = [
    'src/Router.ts',
    'router/index.ts',
    ...Array.from({ length: 10 }, (_, i) => 'file' + i),
  ];
  const rows = matchingChangedFiles(paths, ' router ');
  expect(rows).toEqual([
    { path: 'router/index.ts', dir: 'router', name: 'index.ts' },
    { path: 'src/Router.ts', dir: 'src', name: 'Router.ts' },
  ]);
  expect(matchingChangedFiles(paths, '')).toHaveLength(12);
  expect(matchingChangedFiles(paths, 'missing')).toEqual([]);
  expect(matchingChangedFiles([], '')).toEqual([]);
});
