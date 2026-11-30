import { describe, expect, test } from 'bun:test';
import { rankPaletteItems } from './palette-ranking';
import { parsePaletteInput } from './palette-types';

describe('parsePaletteInput', () => {
  test('detects quick capture and prefix modes', () => {
    expect(parsePaletteInput('> drop: wire usage pill')).toEqual({
      mode: 'actions',
      search: 'wire usage pill',
      captureBody: 'wire usage pill',
    });
    expect(parsePaletteInput('> switch model')).toEqual({
      mode: 'actions',
      search: 'switch model',
      captureBody: null,
    });
    expect(parsePaletteInput('@refactor auth')).toEqual({
      mode: 'threads',
      search: 'refactor auth',
      captureBody: null,
    });
    expect(parsePaletteInput('#f-123')).toEqual({
      mode: 'issues',
      search: 'f-123',
      captureBody: null,
    });
    expect(parsePaletteInput('/service.go')).toEqual({
      mode: 'files',
      search: 'service.go',
      captureBody: null,
    });
    expect(parsePaletteInput('?decision canvas')).toEqual({
      mode: 'memory',
      search: 'decision canvas',
      captureBody: null,
    });
  });
});

describe('rankPaletteItems', () => {
  const sample = [
    { id: 'a', label: 'Settings' },
    { id: 'b', label: 'Session Context Sidebar' },
    { id: 'c', label: 'Switch Model' },
  ];

  test('boosts MRU items on empty query and fuzzy-matches queries', () => {
    const empty = rankPaletteItems(sample, '', {
      getText: (x) => x.label,
      getId: (x) => x.id,
      recents: ['c', 'a'],
      limit: 10,
    });
    expect(empty.map((x) => x.id)).toEqual(['c', 'a', 'b']);

    const fuzzy = rankPaletteItems(sample, 'swmod', {
      getText: (x) => x.label,
      getId: (x) => x.id,
      recents: [],
      limit: 10,
    });
    expect(fuzzy.map((x) => x.id)).toEqual(['c']);
  });
});
