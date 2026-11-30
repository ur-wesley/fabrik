import { describe, expect, test } from 'bun:test';
import { filterPaletteProjects, paletteProjectRecentKey } from './palette-filters';
import { parsePaletteInput, type CommandPaletteProject } from './palette-types';

const projects: readonly CommandPaletteProject[] = [
  { path: 'C:/work/alpha', name: 'alpha', parent: 'C:/work', open: false },
  { path: 'C:/work/fabrik', name: 'fabrik', parent: 'C:/work', open: true },
  { path: 'C:/work/beta', name: 'beta', parent: 'C:/work', open: true },
];

const opts = (mode: 'all' | 'projects' | 'threads', search = '', recents: string[] = []) => ({
  capture: null,
  mode,
  search,
  recents,
});

describe('palette projects', () => {
  test('~ prefix selects projects mode', () => {
    expect(parsePaletteInput('~fab')).toEqual({
      mode: 'projects',
      search: 'fab',
      captureBody: null,
    });
    expect(parsePaletteInput('~ fab', 'projects').search).toBe('fab');
  });

  test('all mode hides the active project and lists open tabs first', () => {
    const out = filterPaletteProjects(projects, 'c:/work/fabrik', opts('all'));
    expect(out.map((p) => p.name)).toEqual(['beta', 'alpha']);
  });

  test('projects mode keeps the active project and fuzzy-matches', () => {
    expect(filterPaletteProjects(projects, 'C:/work/fabrik', opts('projects'))).toHaveLength(3);
    const hits = filterPaletteProjects(projects, null, opts('projects', 'alp'));
    expect(hits.map((p) => p.name)).toEqual(['alpha']);
  });

  test('MRU picks rank first on empty query', () => {
    const out = filterPaletteProjects(
      projects,
      null,
      opts('projects', '', [paletteProjectRecentKey('C:/work/alpha')]),
    );
    expect(out[0]?.name).toBe('alpha');
  });

  test('other modes and quick capture hide projects', () => {
    expect(filterPaletteProjects(projects, null, opts('threads'))).toHaveLength(0);
    expect(filterPaletteProjects(projects, null, { ...opts('all'), capture: 'note' })).toHaveLength(
      0,
    );
  });
});
