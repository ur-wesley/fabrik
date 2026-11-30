import { describe, expect, test } from 'bun:test';
import { parseJsonDocument } from './json-parse';

describe('json-parse', () => {
  test('parses JSON array of objects into a table projection', () => {
    const raw = JSON.stringify([
      { id: 1, name: 'Alpha', meta: { ok: true } },
      { id: 2, name: 'Beta', extra: 'yes' },
    ]);
    const parsed = parseJsonDocument(raw, 'json');
    expect(parsed.error).toBeNull();
    expect(parsed.table?.columns).toEqual(['id', 'name', 'meta', 'extra']);
    expect(parsed.table?.rows).toEqual([
      ['1', 'Alpha', '{ok}', ''],
      ['2', 'Beta', '', 'yes'],
    ]);
  });

  test('parses JSONL records and skips invalid lines gracefully', () => {
    const raw = ['{"id":"f-1","title":"One"}', '{bad json', '{"id":"f-2","title":"Two"}'].join(
      '\n',
    );
    const parsed = parseJsonDocument(raw, 'jsonl');
    expect(parsed.error).toBeNull();
    expect(parsed.errorCount).toBe(1);
    expect(parsed.table?.columns).toEqual(['id', 'title']);
    expect(parsed.table?.rows).toEqual([
      ['f-1', 'One'],
      ['f-2', 'Two'],
    ]);
  });

  test('returns error for malformed JSON', () => {
    const parsed = parseJsonDocument('{broken', 'json');
    expect(parsed.error).not.toBeNull();
  });
});
