import { describe, expect, test } from 'bun:test';
import { tokenizeDraft } from './composer-draft-tokens';

const join = (spans: ReadonlyArray<{ readonly text: string }>): string =>
  spans.map((span) => span.text).join('');

/** Returns the sorted kinds of the first span whose text equals `text`. */
const kindsOf = (draft: string, text: string): string[] | undefined => {
  const span = tokenizeDraft(draft).find((candidate) => candidate.text === text);
  return span === undefined ? undefined : [...span.md].toSorted();
};

/** Compact `[text, sorted kinds, mention]` view for exact assertions. */
const view = (draft: string): unknown[] =>
  tokenizeDraft(draft).map((span) => [span.text, [...span.md].toSorted().join(' '), span.mention]);

const SAMPLES = [
  '',
  'plain text',
  '**bold** and `code` and *it* and ~~gone~~',
  '# Title\r\n> quote\r\n- item\r\n1. ordered\r\n',
  '```ts\r\nconst a = "@src/a.ts";\r\n```\r\nafter @src/b.ts',
  'unclosed ```\nstill @src/code.ts',
  '**unclosed and *also',
  'héllo 🙂 **wörld** 🚀 [link](https://x.y/ä)',
  '- [ ] task @src/a.ts',
  '/plan **x** @canvas-planner',
  'snake_case_name and a_b_c',
  '\n\n',
  'a\rb',
  '``',
  '``a`',
  '[broken](no-close',
  '> **nested** quote',
];

describe('tokenizeDraft', () => {
  test('concatenating span texts reproduces the draft for every sample (markdown on)', () => {
    for (const sample of SAMPLES) {
      expect(join(tokenizeDraft(sample))).toBe(sample);
    }
  });

  test('concatenating span texts reproduces the draft for every sample (markdown off)', () => {
    for (const sample of SAMPLES) {
      expect(join(tokenizeDraft(sample, undefined, { markdown: false }))).toBe(sample);
    }
  });

  test('empty draft yields no spans and plain text yields one plain span', () => {
    expect(tokenizeDraft('')).toEqual([]);
    expect(view('plain text')).toEqual([['plain text', '', null]]);
  });

  test('CRLF line endings are preserved as plain text around styled spans', () => {
    const draft = '**a**\r\n> b\r\n';
    expect(join(tokenizeDraft(draft))).toBe(draft);
    expect(kindsOf(draft, 'a')).toEqual(['bold']);
    expect(kindsOf(draft, '\r\n')).toEqual([]);
  });

  test('unicode content keeps its styling and round-trips', () => {
    const draft = 'héllo 🙂 **wörld** 🚀';
    expect(kindsOf(draft, 'wörld')).toEqual(['bold']);
    expect(join(tokenizeDraft(draft))).toBe(draft);
  });
});

describe('inline markdown kinds', () => {
  test('bold with ** and __ wraps its content with bold and marks delimiters', () => {
    expect(view('**b**')).toEqual([
      ['**', 'bold marker', null],
      ['b', 'bold', null],
      ['**', 'bold marker', null],
    ]);
    expect(kindsOf('__b__', 'b')).toEqual(['bold']);
  });

  test('italic with * and _ is recognised', () => {
    expect(kindsOf('*i*', 'i')).toEqual(['italic']);
    expect(kindsOf('_i_', 'i')).toEqual(['italic']);
  });

  test('strikethrough with ~~', () => {
    expect(view('~~s~~')).toEqual([
      ['~~', 'marker strike', null],
      ['s', 'strike', null],
      ['~~', 'marker strike', null],
    ]);
  });

  test('inline code marks backticks and leaves content unparsed', () => {
    expect(view('`x`')).toEqual([
      ['`', 'code marker', null],
      ['x', 'code', null],
      ['`', 'code marker', null],
    ]);
    expect(kindsOf('`**x**`', '**x**')).toEqual(['code']);
  });

  test('a link colours its label and dims the brackets and url', () => {
    const draft = '[go](https://a.b)';
    expect(kindsOf(draft, 'go')).toEqual(['link']);
    expect(kindsOf(draft, '[')).toEqual(['marker']);
    expect(kindsOf(draft, ']')).toEqual(['marker']);
    expect(kindsOf(draft, '(https://a.b)')).toEqual(['linkUrl', 'marker']);
  });

  test('heading marks the hashes and styles the whole line', () => {
    expect(view('## Title')).toEqual([
      ['## ', 'heading marker', null],
      ['Title', 'heading', null],
    ]);
  });

  test('a hash without a following space is not a heading', () => {
    expect(view('#nope')).toEqual([['#nope', '', null]]);
  });

  test('blockquote marks the > and styles the line as quote', () => {
    expect(view('> hi')).toEqual([
      ['>', 'marker quote', null],
      [' hi', 'quote', null],
    ]);
  });

  test('list marker is listMarker and the item text stays plain', () => {
    expect(kindsOf('- item', '-')).toEqual(['listMarker']);
    expect(kindsOf('1. item', '1.')).toEqual(['listMarker']);
    expect(kindsOf('- item', ' item')).toEqual([]);
  });

  test('task box is styled as a list marker', () => {
    expect(kindsOf('- [ ] done', '[ ] ')).toEqual(['listMarker']);
    expect(kindsOf('- [x] done', '[x] ')).toEqual(['listMarker']);
  });

  test('a list marker needs whitespace after it', () => {
    expect(kindsOf('-x', '-x')).toEqual([]);
    expect(tokenizeDraft('---').every((span) => span.md.size === 0)).toBe(true);
  });

  test('fenced code block styles every line including fences and parses nothing inside', () => {
    const draft = '```\n**x** @src/a.ts\n```';
    const spans = tokenizeDraft(draft);
    expect(spans).toEqual([{ text: draft, md: new Set(['codeFence']), mention: null }]);
  });

  test('unclosed fence runs to the end of the draft', () => {
    const spans = tokenizeDraft('```\n**x**\n');
    expect(spans.every((span) => span.md.has('codeFence'))).toBe(true);
  });

  test('text after a closed fence is parsed normally again', () => {
    expect(kindsOf('```\nx\n```\n**after**', 'after')).toEqual(['bold']);
  });
});

describe('nesting', () => {
  test('bold inside a blockquote keeps the quote kind', () => {
    expect(kindsOf('> **b**', 'b')).toEqual(['bold', 'quote']);
  });

  test('bold inside a list item', () => {
    expect(kindsOf('- **b**', 'b')).toEqual(['bold']);
    expect(kindsOf('- **b**', '-')).toEqual(['listMarker']);
  });

  test('bold inside a heading keeps the heading kind', () => {
    expect(kindsOf('# **x**', 'x')).toEqual(['bold', 'heading']);
  });

  test('italic nested inside bold', () => {
    expect(kindsOf('**a *b* c**', 'b')).toEqual(['bold', 'italic']);
  });

  test('link text may carry bold', () => {
    expect(kindsOf('[**go**](https://a.b)', 'go')).toEqual(['bold', 'link']);
  });
});

describe('unclosed and invalid delimiters stay plain', () => {
  test('unclosed bold is plain', () => {
    const spans = tokenizeDraft('**abc');
    expect(spans.map((span) => span.text)).toEqual(['**abc']);
    expect(spans[0]?.md.size).toBe(0);
  });

  test('unclosed italic, code, link and strike are plain', () => {
    for (const draft of ['*abc', '`abc', '[x](y', '~~abc']) {
      expect(tokenizeDraft(draft).every((span) => span.md.size === 0)).toBe(true);
    }
  });

  test('empty inline code is plain', () => {
    expect(tokenizeDraft('``').every((span) => span.md.size === 0)).toBe(true);
  });

  test('a lone backtick run is not re-scanned as a shorter code span', () => {
    expect(tokenizeDraft('``a`').every((span) => span.md.size === 0)).toBe(true);
  });

  test('inline spans do not cross line breaks', () => {
    expect(tokenizeDraft('**a\nb**').every((span) => !span.md.has('bold'))).toBe(true);
  });

  test('snake_case identifiers are not italic', () => {
    expect(tokenizeDraft('snake_case_name').every((span) => span.md.size === 0)).toBe(true);
    expect(tokenizeDraft('a_b_c').every((span) => span.md.size === 0)).toBe(true);
  });

  test('an asterisk followed by whitespace is not an opener', () => {
    expect(tokenizeDraft('2 * 3 * 4').every((span) => span.md.size === 0)).toBe(true);
  });
});

describe('mentions', () => {
  test('file mentions are still detected next to markdown', () => {
    expect(view('see @src/app.ts now')).toEqual([
      ['see ', '', null],
      ['@src/app.ts', '', 'file'],
      [' now', '', null],
    ]);
  });

  test('agent mentions are detected after bold text', () => {
    const spans = tokenizeDraft('**x** @canvas-planner');
    expect(spans.find((span) => span.mention !== null)).toEqual({
      text: '@canvas-planner',
      md: new Set(),
      mention: 'agent',
    });
  });

  test('a leading slash command is a slash mention', () => {
    expect(tokenizeDraft('/plan **x**')[0]).toMatchObject({ text: '/plan', mention: 'slash' });
  });

  test('mentions inside inline code are not detected', () => {
    const spans = tokenizeDraft('`a @src/app.ts`');
    expect(spans.every((span) => span.mention === null)).toBe(true);
  });

  test('mentions inside fenced code are not detected', () => {
    const spans = tokenizeDraft('```\n@src/app.ts\n```');
    expect(spans.every((span) => span.mention === null)).toBe(true);
  });

  test('a mention after a fenced block is still detected', () => {
    const spans = tokenizeDraft('```\nx\n```\n@src/app.ts');
    expect(spans.find((span) => span.mention === 'file')?.text).toBe('@src/app.ts');
  });

  test('known paths are recognised as file mentions', () => {
    const spans = tokenizeDraft('open @README', new Set(['README']));
    expect(spans.find((span) => span.mention !== null)).toMatchObject({
      text: '@README',
      mention: 'file',
    });
  });
});

describe('markdown: false', () => {
  test('emits only mention information with empty markdown sets', () => {
    expect(
      tokenizeDraft('**x** @src/app.ts', undefined, { markdown: false }).map((span) => [
        span.text,
        span.md.size,
        span.mention,
      ]),
    ).toEqual([
      ['**x** ', 0, null],
      ['@src/app.ts', 0, 'file'],
    ]);
  });

  test('does not treat code as special', () => {
    const spans = tokenizeDraft('`a @src/app.ts`', undefined, { markdown: false });
    expect(spans.find((span) => span.mention !== null)?.text).toBe('@src/app.ts');
    expect(spans.every((span) => span.md.size === 0)).toBe(true);
  });

  test('matches the mention-only tokenizer on a slash command', () => {
    expect(tokenizeDraft('/plan @src/a.ts', undefined, { markdown: false })).toEqual([
      { text: '/plan', md: new Set(), mention: 'slash' },
      { text: ' ', md: new Set(), mention: null },
      { text: '@src/a.ts', md: new Set(), mention: 'file' },
    ]);
  });
});
