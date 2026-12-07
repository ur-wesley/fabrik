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

  test('bare leading slash command is a slash token', () => {
    expect(tokenizeMentions('/plan')).toEqual([{ text: '/plan', kind: 'slash' }]);
  });

  test('leading slash plus mentions are all highlighted', () => {
    expect(tokenizeMentions('/plan dark mode @src/app.ts')).toEqual([
      { text: '/plan', kind: 'slash' },
      { text: ' dark mode ', kind: null },
      { text: '@src/app.ts', kind: 'file' },
    ]);
  });

  test('slash with agent and file mentions highlights each span', () => {
    expect(tokenizeMentions('/plan @canvas-planner @src/app.ts')).toEqual([
      { text: '/plan', kind: 'slash' },
      { text: ' ', kind: null },
      { text: '@canvas-planner', kind: 'agent' },
      { text: ' ', kind: null },
      { text: '@src/app.ts', kind: 'file' },
    ]);
  });

  test('leading whitespace before a slash stays plain', () => {
    expect(tokenizeMentions('  /build')).toEqual([
      { text: '  ', kind: null },
      { text: '/build', kind: 'slash' },
    ]);
  });

  test('unknown leading slash stays plain', () => {
    expect(tokenizeMentions('/unknown foo')).toEqual([{ text: '/unknown foo', kind: null }]);
  });

  test('mid-sentence slash stays plain', () => {
    expect(tokenizeMentions('run /plan')).toEqual([{ text: 'run /plan', kind: null }]);
  });

  test('concatenating slash plus mention samples reproduces the input', () => {
    const samples = [
      '/plan',
      '/plan dark mode @src/app.ts',
      '/plan @canvas-planner @src/app.ts',
      '  /build',
      '  /build @src/app.ts',
      '/unknown foo',
      'run /plan',
      '/plan, @mcp:github and @src/a.ts.',
    ];
    for (const sample of samples) {
      expect(join(tokenizeMentions(sample))).toBe(sample);
    }
  });
});
