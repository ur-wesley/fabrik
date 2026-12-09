import { afterEach, describe, expect, test } from 'bun:test';
import { STORAGE_PALETTE_RECENTS_KEY } from '../../core/constants';
import { readString, removeKey } from '../../core/storage';
import { setActiveEnvForTest } from '../../lib/api/env-runtime';
import { loadPaletteRecents, rankPaletteItems, recordPaletteRecent } from './palette-ranking';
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

describe('palette recents per environment', () => {
  const remoteKey = `${STORAGE_PALETTE_RECENTS_KEY}@env:remote-1`;

  afterEach(() => {
    setActiveEnvForTest('local');
    removeKey(STORAGE_PALETTE_RECENTS_KEY);
    removeKey(remoteKey);
  });

  test('a remote environment keeps its own MRU list and never touches the local key', () => {
    setActiveEnvForTest('local');
    recordPaletteRecent('cmd:local');
    const localRaw = readString(STORAGE_PALETTE_RECENTS_KEY, null);
    expect(localRaw).not.toBeNull();

    setActiveEnvForTest('remote-1');
    expect(loadPaletteRecents()).toEqual([]);
    expect(recordPaletteRecent('cmd:remote')).toEqual(['cmd:remote']);
    expect(readString(remoteKey, null)).not.toBeNull();
    expect(readString(STORAGE_PALETTE_RECENTS_KEY, null)).toBe(localRaw);

    setActiveEnvForTest('local');
    expect(loadPaletteRecents()).toEqual(['cmd:local']);
  });

  test('the local environment keeps the existing un-suffixed key', () => {
    setActiveEnvForTest('local');
    recordPaletteRecent('cmd:a');
    expect(readString(STORAGE_PALETTE_RECENTS_KEY, null)).not.toBeNull();
    expect(readString(remoteKey, null)).toBeNull();
  });
});
