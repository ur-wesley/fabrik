import { describe, expect, it } from 'bun:test';
import type { IdeaParagraph } from '../../../types/ideas';
import { alignPrivacy, joinParagraphs, paragraphIndexAt, splitParagraphs } from './paragraphs';

function para(body: string, isPrivate = false): IdeaParagraph {
  return { body, private: isPrivate };
}

describe('splitParagraphs', () => {
  it('splits on a blank line and keeps a single newline inside one thought', () => {
    expect(splitParagraphs('first line\nstill first\n\nsecond')).toEqual([
      'first line\nstill first',
      'second',
    ]);
  });

  it('drops leading, trailing and repeated blank lines', () => {
    expect(splitParagraphs('\n\n  \n\nalpha\n\n\n\nbeta\n\n   \n')).toEqual(['alpha', 'beta']);
  });

  it('returns an empty list for empty or blank-only text', () => {
    expect(splitParagraphs('')).toEqual([]);
    expect(splitParagraphs('   \n\t\n  ')).toEqual([]);
  });

  it('handles Windows line endings like Unix ones', () => {
    expect(splitParagraphs('first\r\nline\r\n\r\nsecond')).toEqual(['first\nline', 'second']);
  });

  it('keeps indentation and spaces inside a thought untouched', () => {
    expect(splitParagraphs('  indented  \nnext')).toEqual(['  indented  \nnext']);
  });
});

describe('joinParagraphs', () => {
  it('round-trips with splitParagraphs', () => {
    const bodies = ['first\nline', 'second', 'third'];
    expect(splitParagraphs(joinParagraphs(bodies))).toEqual(bodies);
  });

  it('returns an empty string for no paragraphs', () => {
    expect(joinParagraphs([])).toBe('');
  });
});

describe('alignPrivacy', () => {
  it('keeps flags of an unchanged head and tail', () => {
    const prev = [para('a', true), para('old', false), para('c', true)];
    const next = ['a', 'new', 'c'];
    expect(alignPrivacy(prev, next)).toEqual([
      para('a', true),
      para('new', false),
      para('c', true),
    ]);
  });

  it('makes all replacements private when any replaced paragraph was private', () => {
    const prev = [para('a', false), para('b', true), para('c', false)];
    const next = ['a', 'x', 'y', 'c'];
    expect(alignPrivacy(prev, next)).toEqual([
      para('a', false),
      para('x', true),
      para('y', true),
      para('c', false),
    ]);
  });

  it('makes replacements public when no replaced paragraph was private', () => {
    const prev = [para('a', false), para('b', false)];
    const next = ['a', 'x', 'y'];
    expect(alignPrivacy(prev, next)).toEqual([
      para('a', false),
      para('x', false),
      para('y', false),
    ]);
  });

  it('lets a pure insertion inherit from the paragraph before it', () => {
    const prev = [para('a', true), para('b', false)];
    expect(alignPrivacy(prev, ['a', 'inserted', 'b'])).toEqual([
      para('a', true),
      para('inserted', true),
      para('b', false),
    ]);
  });

  it('appends private paragraphs after a private last paragraph', () => {
    const prev = [para('a', false), para('b', true)];
    expect(alignPrivacy(prev, ['a', 'b', 'c'])).toEqual([
      para('a', false),
      para('b', true),
      para('c', true),
    ]);
  });

  it('inserts public paragraphs at the start', () => {
    expect(alignPrivacy([para('a', true)], ['new', 'a'])).toEqual([
      para('new', false),
      para('a', true),
    ]);
  });

  it('keeps the suffix flag when a paragraph is deleted', () => {
    const prev = [para('a', false), para('b', true), para('c', true)];
    expect(alignPrivacy(prev, ['a', 'c'])).toEqual([para('a', false), para('c', true)]);
  });

  it('treats every paragraph of a new sheet as public', () => {
    expect(alignPrivacy([], ['a', 'b'])).toEqual([para('a', false), para('b', false)]);
  });

  it('clears everything when the text is emptied', () => {
    expect(alignPrivacy([para('a', true)], [])).toEqual([]);
  });
});

describe('paragraphIndexAt', () => {
  const text = 'first\n\nsecond\nline\n\nthird';

  it('finds the paragraph containing the caret', () => {
    expect(paragraphIndexAt(text, 0)).toBe(0);
    expect(paragraphIndexAt(text, 4)).toBe(0);
    expect(paragraphIndexAt(text, 7)).toBe(1);
    expect(paragraphIndexAt(text, 18)).toBe(1);
    expect(paragraphIndexAt(text, 20)).toBe(2);
  });

  it('keeps a caret on the separator in the paragraph before', () => {
    expect(paragraphIndexAt('a\n\nb', 1)).toBe(0);
    expect(paragraphIndexAt('a\n\nb', 2)).toBe(0);
    expect(paragraphIndexAt('a\n\nb', 3)).toBe(1);
  });

  it('returns zero for empty text and clamps out-of-range carets', () => {
    expect(paragraphIndexAt('', 5)).toBe(0);
    expect(paragraphIndexAt(text, -3)).toBe(0);
    expect(paragraphIndexAt(text, 999)).toBe(2);
  });
});
