import { describe, expect, it } from 'bun:test';
import {
  buildPreviewMarkdown,
  clipPreviewText,
  previewFocusIndex,
  previewHeaderLabel,
  previewHighlightLanguage,
  previewTruncatedNote,
  resolveFilePreviewLanguage,
  splitPreviewLines,
  stripLineNumberPrefix,
} from './entity-preview-format';

describe('stripLineNumberPrefix', () => {
  it('removes the backend "%4d | " gutter', () => {
    expect(stripLineNumberPrefix(' 520 | \tfmt.Println(x)')).toBe('\tfmt.Println(x)');
    expect(stripLineNumberPrefix('   1 | package main')).toBe('package main');
  });

  it('leaves lines without a numeric gutter untouched', () => {
    expect(stripLineNumberPrefix('a | b')).toBe('a | b');
    expect(stripLineNumberPrefix('plain code')).toBe('plain code');
  });
});

describe('splitPreviewLines', () => {
  it('assigns line numbers from startLine and strips gutters', () => {
    const lines = splitPreviewLines(' 519 | a\n 520 | b\n 521 | c', 519);
    expect(lines).toEqual([
      { lineNo: 519, code: 'a' },
      { lineNo: 520, code: 'b' },
      { lineNo: 521, code: 'c' },
    ]);
  });
});

describe('previewHeaderLabel', () => {
  it('formats the Lstart-end/total range', () => {
    expect(previewHeaderLabel(512, 529, 1200)).toBe('L512-529/1200');
  });

  it('omits the total when unknown', () => {
    expect(previewHeaderLabel(512, 529, 0)).toBe('L512-529');
  });
});

describe('previewTruncatedNote', () => {
  it('marks previews cut by the backend size cap', () => {
    expect(previewTruncatedNote(true)).toBe('truncated');
  });

  it('returns null for complete previews', () => {
    expect(previewTruncatedNote(false)).toBeNull();
  });
});

describe('previewFocusIndex', () => {
  it('returns the offset of the focus line inside the window', () => {
    expect(previewFocusIndex(512, 529, 520)).toBe(8);
  });

  it('returns null when the focus line is outside the window', () => {
    expect(previewFocusIndex(512, 529, 0)).toBeNull();
    expect(previewFocusIndex(512, 529, 500)).toBeNull();
    expect(previewFocusIndex(512, 529, 530)).toBeNull();
  });
});

describe('previewHighlightLanguage', () => {
  it('normalizes backend language names to shiki ids', () => {
    expect(previewHighlightLanguage('Go', false)).toBe('go');
    expect(previewHighlightLanguage('TypeScript', false)).toBe('typescript');
  });

  it('falls back to plain rendering for text or binary previews', () => {
    expect(previewHighlightLanguage('text', false)).toBeNull();
    expect(previewHighlightLanguage('', false)).toBeNull();
    expect(previewHighlightLanguage('Go', true)).toBeNull();
  });
});

describe('resolveFilePreviewLanguage', () => {
  it('prefers path grammar for tsx/jsx and special filenames', () => {
    expect(resolveFilePreviewLanguage('src/graph-view.tsx', 'TypeScript', false)).toBe('tsx');
    expect(resolveFilePreviewLanguage('src/widget.jsx', 'JavaScript', false)).toBe('jsx');
    expect(resolveFilePreviewLanguage('Dockerfile', 'text', false)).toBe('dockerfile');
  });

  it('falls back to backend language when path has no known grammar', () => {
    expect(resolveFilePreviewLanguage('README.custom', 'Go', false)).toBe('go');
    expect(resolveFilePreviewLanguage('src/app.tsx', 'TypeScript', true)).toBeNull();
  });
});

describe('clipPreviewText', () => {
  it('collapses whitespace and trims', () => {
    expect(clipPreviewText('  a   b\nc  ', 220)).toBe('a b c');
  });

  it('truncates with an ellipsis', () => {
    expect(clipPreviewText('abcdefghij', 5)).toBe('abcde…');
  });

  it('returns short text untouched', () => {
    expect(clipPreviewText('hello', 220)).toBe('hello');
  });
});

describe('buildPreviewMarkdown', () => {
  it('wraps stripped code in a fenced block for the rehypeShiki path', () => {
    const md = buildPreviewMarkdown('package main', 'go');
    expect(md).toBe('```go\npackage main\n```');
  });

  it('lengthens the fence when the code contains backtick runs', () => {
    const md = buildPreviewMarkdown('```\ninner\n```', 'go');
    expect(md).toBe('````go\n```\ninner\n```\n````');
  });

  it('tolerates missing code and language without throwing', () => {
    const payload = JSON.parse('{}') as { code?: string; language?: string };
    expect(buildPreviewMarkdown(payload.code, payload.language)).toBe('```\n\n```');
    expect(buildPreviewMarkdown(payload.code, 'go')).toBe('```go\n\n```');
  });
});

describe('missing-field preview helpers (hover crash regression)', () => {
  // Backend payloads may omit keys (missing/binary/empty files); JSON.parse
  // yields undefined for absent keys without spelling the literal.
  const partial = JSON.parse('{"binary":false}') as {
    snippet?: string;
    language?: string;
    startLine?: number;
    endLine?: number;
    totalLines?: number;
    focusLine?: number;
  };

  it('handles a missing snippet and language for missing files', () => {
    expect(() => splitPreviewLines(partial.snippet, 1)).not.toThrow();
    expect(splitPreviewLines(partial.snippet, 1)).toEqual([{ lineNo: 1, code: '' }]);
    expect(previewHighlightLanguage(partial.language, false)).toBeNull();
    expect(clipPreviewText(partial.snippet, 220)).toBe('');
  });

  it('renders binary previews as plain text without a language', () => {
    expect(previewHighlightLanguage(partial.language, true)).toBeNull();
    expect(previewHighlightLanguage('Go', true)).toBeNull();
    expect(splitPreviewLines(partial.snippet, 1)).toEqual([{ lineNo: 1, code: '' }]);
  });

  it('handles empty/whitespace language and missing line numbers', () => {
    expect(previewHighlightLanguage('   ', false)).toBeNull();
    expect(previewHighlightLanguage(partial.language, false)).toBeNull();
    expect(previewHeaderLabel(partial.startLine, partial.endLine, partial.totalLines)).toBe('L0-0');
    expect(previewFocusIndex(partial.startLine, partial.endLine, partial.focusLine)).toBeNull();
    expect(stripLineNumberPrefix(partial.snippet)).toBe('');
  });
});

describe('non-string payload coercion (hover trim crash regression)', () => {
  // Loose backend payloads may carry numbers/nulls where strings are typed;
  // every helper must coerce instead of throwing on `.trim`/`.replace`.
  it('coerces a numeric language instead of throwing', () => {
    expect(() => previewHighlightLanguage(123 as unknown as string, false)).not.toThrow();
    expect(previewHighlightLanguage(123 as unknown as string, false)).toBe('123');
    expect(previewHighlightLanguage(null, false)).toBeNull();
    expect(previewHighlightLanguage(undefined, false)).toBeNull();
  });

  it('coerces a numeric snippet in text helpers instead of throwing', () => {
    expect(() => clipPreviewText(123 as unknown as string, 220)).not.toThrow();
    expect(clipPreviewText(123 as unknown as string, 220)).toBe('123');
    expect(clipPreviewText(undefined, 220)).toBe('');
    expect(() => stripLineNumberPrefix(123 as unknown as string)).not.toThrow();
    expect(stripLineNumberPrefix(123 as unknown as string)).toBe('123');
    expect(stripLineNumberPrefix(undefined)).toBe('');
    expect(() => splitPreviewLines(123 as unknown as string, 1)).not.toThrow();
    expect(splitPreviewLines(123 as unknown as string, 1)).toEqual([{ lineNo: 1, code: '123' }]);
  });

  it('coerces non-string code/language in fenced markdown instead of throwing', () => {
    expect(() =>
      buildPreviewMarkdown(123 as unknown as string, 456 as unknown as string),
    ).not.toThrow();
    expect(buildPreviewMarkdown(123 as unknown as string, 456 as unknown as string)).toBe(
      '```456\n123\n```',
    );
    expect(buildPreviewMarkdown(undefined, undefined)).toBe('```\n\n```');
  });
});
