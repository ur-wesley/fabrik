import { describe, expect, it } from 'bun:test';
import {
  canvasPatchFromSearch,
  dropDrawerFromSearch,
  parseCanvasSearch,
  parseRootSearch,
  parseScreenSearch,
  screenFromPathParam,
} from './canvas-route-search';

describe('canvas-route-search', () => {
  it('parses root search', () => {
    expect(parseRootSearch({ repo: '/x', boardId: 'b1', drop: 'open' })).toEqual({
      repo: '/x',
      boardId: 'b1',
      drop: 'open',
    });
    expect(parseRootSearch({ drop: 'bogus' })).toEqual({});
  });

  it('parses screen search loosely', () => {
    expect(
      parseScreenSearch({
        nodeId: 'n1',
        sessionId: 's1',
        issueId: 'i9',
        view: 'board',
        extra: 'ignored',
      }),
    ).toEqual({
      nodeId: 'n1',
      sessionId: 's1',
      issueId: 'i9',
      view: 'board',
    });
  });

  it('merges canvas search', () => {
    expect(parseCanvasSearch({ repo: '/r', nodeId: 't2', drop: 'closed' })).toMatchObject({
      repo: '/r',
      drop: 'closed',
      nodeId: 't2',
    });
  });

  it('maps search to canvas patch', () => {
    expect(
      canvasPatchFromSearch(parseCanvasSearch({ boardId: 'b', nodeId: 'n', sessionId: 's' })),
    ).toEqual({
      boardId: 'b',
      thoughtId: 'n',
      sessionId: 's',
    });
    expect(
      canvasPatchFromSearch(parseCanvasSearch({ boardId: 'b', nodeId: 'n', view: 'gantt' })),
    ).toEqual({
      boardId: 'b',
      thoughtId: 'n',
      sub: 'gantt',
    });
  });

  it('drop drawer mapping', () => {
    expect(dropDrawerFromSearch('open')).toBe(true);
    expect(dropDrawerFromSearch('closed')).toBe(false);
    expect(dropDrawerFromSearch(undefined)).toBe(null);
  });

  it('screen path param', () => {
    expect(screenFromPathParam('graph', 'next')).toBe('graph');
    expect(screenFromPathParam('bogus', 'tasks')).toBe('tasks');
  });
});
