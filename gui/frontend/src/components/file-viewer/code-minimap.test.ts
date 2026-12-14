import { describe, expect, test } from 'bun:test';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

/**
 * Regression guard for the File Viewer runtime crash `TypeError: m is not a function`.
 *
 * `code-minimap.tsx` used to import `createResolvedDark` from
 * `../diff-inspector/diff-worker-pool`, a 1-line wrapper around `isDarkTheme` from
 * `lib/theme`. That single import dragged `@pierre/diffs` (and its CommonJS
 * `lru_map` dependency) into the File Viewer bundle, which hit a circular chunk
 * evaluation order and crashed the viewer on open.
 */
const FILE_VIEWER_DIR = import.meta.dir;

const FORBIDDEN_MODULES: readonly string[] = ['diff-worker-pool', '@pierre/diffs', '@pierre/'];

function fileViewerSources(): readonly string[] {
  return readdirSync(FILE_VIEWER_DIR).filter(
    (file) =>
      (file.endsWith('.ts') || file.endsWith('.tsx')) &&
      !file.endsWith('.test.ts') &&
      !file.endsWith('.test.tsx'),
  );
}

describe('file-viewer module graph', () => {
  test('never imports the diff bundle or the diff worker pool', () => {
    // Assert per file so a failure names the offending module instead of a bare boolean.
    for (const file of fileViewerSources()) {
      const source = readFileSync(join(FILE_VIEWER_DIR, file), 'utf8');
      for (const forbidden of FORBIDDEN_MODULES) {
        expect(`${file} imports ${forbidden}: ${source.includes(forbidden)}`).toBe(
          `${file} imports ${forbidden}: false`,
        );
      }
    }
  });

  test('code-minimap reads the colour theme from lib/theme', () => {
    const source = readFileSync(join(FILE_VIEWER_DIR, 'code-minimap.tsx'), 'utf8');
    const valueImports = (source.match(/^import (?!type\b)[^;]*;$/gm) ?? []).join('\n');
    expect(valueImports).toContain("'../../lib/theme'");
    expect(valueImports).toContain('isDarkTheme');
    expect(source).not.toContain('createResolvedDark');
  });
});
