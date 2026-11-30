import { describe, expect, test } from 'bun:test';
import { tokenizeMentions } from './composer-mention-tokens';

const join = (tokens: ReadonlyArray<{ readonly text: string }>): string =>
  tokens.map((token) => token.text).join('');

describe('tokenizeMentions', () => {
  test('plain text is a single plain token', () => {
    expect(tokenizeMentions('hello world')).toEqual([{ text: 'hello world', kind: null }]);
  });

  test('empty string yields no tokens', () => {
    expect(tokenizeMentions('')).toEqual([]);
  });

  test('agent handles are classified case-insensitively', () => {
    expect(tokenizeMentions('ask @Canvas-Planner now')).toEqual([
      { text: 'ask ', kind: null },
      { text: '@Canvas-Planner', kind: 'agent' },
      { text: ' now', kind: null },
    ]);
  });

  test('mcp server mentions are classified', () => {
    expect(tokenizeMentions('use @mcp:github')).toEqual([
      { text: 'use ', kind: null },
      { text: '@mcp:github', kind: 'mcp' },
    ]);
  });

  test('bare @mcp: without a name stays plain', () => {
    expect(tokenizeMentions('@mcp:')).toEqual([{ text: '@mcp:', kind: null }]);
  });

  test('file mentions with a trailing period keep the period as plain text', () => {
    expect(tokenizeMentions('see @src/main.go.')).toEqual([
      { text: 'see ', kind: null },
      { text: '@src/main.go', kind: 'file' },
      { text: '.', kind: null },
    ]);
  });

  test('backslash paths are normalised and known paths are recognised', () => {
    const known = new Set(['README']);
    expect(tokenizeMentions('open @src\\app.ts', known)).toEqual([
      { text: 'open ', kind: null },
      { text: '@src\\app.ts', kind: 'file' },
    ]);
    expect(tokenizeMentions('open @README', known)).toEqual([
      { text: 'open ', kind: null },
      { text: '@README', kind: 'file' },
    ]);
  });

  test('unknown @word stays plain', () => {
    expect(tokenizeMentions('hi @nobody there')).toEqual([
      { text: 'hi @nobody there', kind: null },
    ]);
  });

  test('an @ not preceded by whitespace is not a mention', () => {
    expect(tokenizeMentions('mail me@x.com')).toEqual([{ text: 'mail me@x.com', kind: null }]);
  });

  test('concatenating token texts always reproduces the input', () => {
    const samples = [
      'plain',
      '@canvas-planner, look at @src/a.ts; then @mcp:fs. and @unknown!',
      '  @mcp:x\n@src/b.go:\t@',
      '@@a..b//c',
    ];
    for (const sample of samples) {
      expect(join(tokenizeMentions(sample))).toBe(sample);
    }
  });
});
