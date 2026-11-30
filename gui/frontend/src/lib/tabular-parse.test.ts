import { describe, expect, test } from 'bun:test';
import { detectTabularDelimiter, parseTabularData } from './tabular-parse';

describe('tabular-parse', () => {
  test('parses RFC 4180 quotes, doubled quotes, and embedded newlines', () => {
    const csv = [
      '\uFEFFid,name,notes',
      '1,"Ada, Lovelace","Line 1\nLine 2"',
      '2,"Bob ""The Builder""","Simple"',
    ].join('\r\n');

    const parsed = parseTabularData(csv, { path: 'people.csv' });
    expect(parsed.detectedDelimiter).toBe(',');
    expect(parsed.headers).toEqual(['id', 'name', 'notes']);
    expect(parsed.rows).toEqual([
      ['1', 'Ada, Lovelace', 'Line 1\nLine 2'],
      ['2', 'Bob "The Builder"', 'Simple'],
    ]);
  });

  test('auto-detects semicolon, tab, and pipe delimiters', () => {
    expect(detectTabularDelimiter('a;b;c\n1;2;3\n4;5;6\n')).toBe(';');
    expect(detectTabularDelimiter('a|b|c\n1|2|3\n')).toBe('|');
    expect(detectTabularDelimiter('a,b\n1,2\n', 'metrics.tsv')).toBe('\t');
  });

  test('supports no-header mode and drops incomplete trailing row when truncated', () => {
    const parsed = parseTabularData('1,alpha\n2,beta\n3,partial', {
      hasHeader: false,
      truncated: true,
    });
    expect(parsed.headers).toEqual(['Col 1', 'Col 2']);
    expect(parsed.droppedTrailingPartial).toBe(true);
    expect(parsed.rows).toEqual([
      ['1', 'alpha'],
      ['2', 'beta'],
    ]);
  });
});
