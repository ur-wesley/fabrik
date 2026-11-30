import { describe, expect, test } from 'bun:test';
import type { StreamWorkStep } from './stream-coalescer';
import { extractToolStepPath } from './stream-step-path';

function makeStep(partial: Partial<StreamWorkStep>): StreamWorkStep {
  return {
    id: 'step-1',
    stepKind: 'tool',
    label: 'read',
    inputSummary: '',
    outputBody: '',
    body: '',
    preview: '',
    status: 'done',
    children: [],
    ...partial,
  };
}

describe('extractToolStepPath', () => {
  test('extracts file path from JSON tool body', () => {
    const ref = extractToolStepPath(
      makeStep({
        tool: 'read',
        body: '{"filePath":"gui/frontend/src/App.tsx"}',
        inputSummary: 'gui/frontend/src/App.tsx',
      }),
    );
    expect(ref).toEqual({ path: 'gui/frontend/src/App.tsx', isDir: false });
  });

  test('extracts directory path from directory-oriented tool step', () => {
    const ref = extractToolStepPath(
      makeStep({
        tool: 'list',
        label: 'list',
        inputSummary: 'cli/internal/launcher',
      }),
    );
    expect(ref).toEqual({ path: 'cli/internal/launcher', isDir: true });
  });

  test('ignores shell commands and web fetches', () => {
    expect(
      extractToolStepPath(
        makeStep({
          tool: 'bash',
          label: 'bash',
          inputSummary: 'bun test src/foo.ts',
          body: '{"command":"bun test src/foo.ts"}',
        }),
      ),
    ).toBeNull();
    expect(
      extractToolStepPath(
        makeStep({
          tool: 'webfetch',
          label: 'webfetch',
          inputSummary: 'https://example.com/docs/api.md',
        }),
      ),
    ).toBeNull();
  });
});
