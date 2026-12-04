import { describe, expect, test } from 'bun:test';
import { resolveShikiLanguage } from './markdown-shiki';

describe('resolveShikiLanguage tree-sitter aliases', () => {
  test('maps tree-sitter display names to Shiki ids', () => {
    const cases: ReadonlyArray<readonly [string, string]> = [
      ['Objective-C++', 'cpp'],
      ['Protocol Buffer', 'proto'],
      ['Batchfile', 'bat'],
      ['Visual Basic .NET', 'vb'],
      ['Common Lisp', 'lisp'],
      ['Emacs Lisp', 'emacs-lisp'],
      ['Java Properties', 'properties'],
      ['reStructuredText', 'rst'],
      ['Git Commit', 'git-commit'],
      ['Git Rebase', 'git-rebase'],
      ['WebAssembly', 'wasm'],
      ['Wolfram Language', 'wolfram'],
      ['Cuda', 'cpp'],
    ];
    for (const [input, want] of cases) {
      expect(resolveShikiLanguage(input)).toBe(want);
    }
  });
});
