import { describe, expect, it } from 'bun:test';
import {
  canvasPatchFromSearch,
  dropDrawerFromSearch,
  parseCanvasSearch,
  parseRootSearch,
  parseScreenSearch,
  rootSearchSchema,
  screenFromLocation,
  screenSearchSchema,
  screenFromPathParam,
  type FabrikRootSearch,
  type FabrikScreenSearch,
} from './canvas-route-search';

/**
 * Key-presence-preserving view of a parsed search object, so `{ repo: undefined }` is not
 * mistaken for `{}` when comparing against the Zod reference implementation.
 */
function normalized(value: Readonly<Record<string, unknown>>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const key of Object.keys(value).toSorted()) {
    out[key] = value[key] === undefined ? '<omitted>' : value[key];
  }
  return out;
}

function zodRoot(input: unknown): FabrikRootSearch {
  const parsed = rootSearchSchema.safeParse(input ?? {});
  return parsed.success ? parsed.data : {};
}

function zodScreen(input: unknown): FabrikScreenSearch {
  const parsed = screenSearchSchema.safeParse(input ?? {});
  return parsed.success ? parsed.data : {};
}

const ROOT_PARITY_CASES: readonly unknown[] = [
  {},
  undefined,
  null,
  { repo: '/x', boardId: 'b1', drop: 'open' },
  { repo: '/x', drop: 'closed' },
  { repo: '', boardId: '' },
  { repo: '   ' },
  { repo: '\t\n ' },
  { repo: '  spaced  ' },
  { repo: 42 },
  { repo: 0 },
  { repo: -0 },
  { repo: 1.5 },
  { repo: Number.NaN },
  { repo: Number.POSITIVE_INFINITY },
  { repo: Number.NEGATIVE_INFINITY },
  { repo: true },
  { repo: false },
  { repo: null },
  { repo: undefined },
  { drop: '' },
  { drop: null },
  { drop: undefined },
  { drop: 'open' },
  { drop: 'closed' },
  { drop: 'OPEN' },
  { drop: 'bogus' },
  { drop: 1 },
  { drop: {} },
  { repo: '/x', drop: 'bogus' },
  { repo: { nested: true } },
  { repo: ['a'] },
  { repo: () => 'x' },
  { repo: Symbol('s') },
  { repo: 10n },
  { extra: 'ignored' },
  { repo: '/x', extra: { nested: true } },
  'a string',
  42,
  true,
  [],
  [{ repo: '/x' }],
  () => ({}),
  new Map<string, string>(),
];

const SCREEN_PARITY_CASES: readonly unknown[] = [
  {},
  undefined,
  null,
  { nodeId: 'n1', branchId: 'b1', chatTab: 'chat', view: 'gantt' },
  { nodeId: '' },
  { nodeId: '   ' },
  { nodeId: '\t' },
  { nodeId: '  padded  ' },
  { nodeId: 3 },
  { nodeId: 0 },
  { nodeId: Number.NaN },
  { nodeId: Number.POSITIVE_INFINITY },
  { nodeId: true },
  { nodeId: false },
  { nodeId: null },
  { nodeId: undefined },
  { sessionId: 's1', filter: 'open', jobId: 'j1', category: 'c', obsId: 'o' },
  { kind: 'k', symbolId: 'sym', pane: 'p', graph: 'g', wikiPage: 'wiki/home' },
  { status: 'done', q: 'search terms', issueId: 'f-1', outcomeId: 'out', itemId: 'item' },
  { nodeId: 'n', view: { nested: true } },
  { nodeId: 'n', extra: 'ignored' },
  { wikiPage: '  ' },
  { unknownOnly: 'x' },
  'a string',
  42,
  [],
  [{ nodeId: 'n' }],
  new Map<string, string>(),
];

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

  it('coerces legacy tracker screen to chats', () => {
    expect(screenFromPathParam('tracker', 'overview')).toBe('chats');
    expect(screenFromLocation('/tracker', undefined, 'overview')).toBe('chats');
    expect(screenFromLocation('/tracker', 'tracker', 'overview')).toBe('chats');
  });
});

describe('parseRootSearch matches rootSearchSchema.safeParse', () => {
  for (const [index, input] of ROOT_PARITY_CASES.entries()) {
    it(`case #${index}`, () => {
      const expected = zodRoot(input);
      const actual = parseRootSearch(input);
      expect(normalized(actual)).toEqual(normalized(expected));
    });
  }

  it('omits blank and unknown keys exactly like Zod', () => {
    expect(parseRootSearch({ repo: '', boardId: 'b', extra: 'x' })).toEqual({ boardId: 'b' });
    expect(parseRootSearch({ repo: '   ' })).toEqual({ repo: '' });
    expect(parseRootSearch({ repo: '  x  ' })).toEqual({ repo: 'x' });
    expect(parseRootSearch({ repo: 7, boardId: false })).toEqual({
      repo: '7',
      boardId: 'false',
    });
    expect(parseRootSearch({ drop: 'nope', repo: '/x' })).toEqual({});
    expect(parseRootSearch(null)).toEqual({});
    expect(parseRootSearch([])).toEqual({});
  });
});

describe('parseScreenSearch matches screenSearchSchema.safeParse', () => {
  for (const [index, input] of SCREEN_PARITY_CASES.entries()) {
    it(`case #${index}`, () => {
      const expected = zodScreen(input);
      const actual = parseScreenSearch(input);
      expect(normalized(actual)).toEqual(normalized(expected));
    });
  }

  it('trims, coerces and strips exactly like Zod', () => {
    expect(parseScreenSearch({ nodeId: '   ', branchId: ' b ' })).toEqual({
      nodeId: '',
      branchId: 'b',
    });
    expect(parseScreenSearch({ nodeId: 0, branchId: true })).toEqual({
      nodeId: '0',
      branchId: 'true',
    });
    expect(parseScreenSearch({ nodeId: 'n', nested: { a: 1 } })).toEqual({ nodeId: 'n' });
    expect(parseScreenSearch({ nodeId: 'n', view: { a: 1 } })).toEqual({});
  });
});

describe('parseCanvasSearch parity', () => {
  const cases: readonly unknown[] = [
    {},
    { repo: '/r', nodeId: 't2', drop: 'closed' },
    { drop: 'bogus', nodeId: 'n' },
    { repo: '/r', drop: 'bogus', nodeId: 'n' },
    { repo: '/r', nodeId: 'n', view: { bad: true } },
    { repo: '   ', nodeId: '   ', drop: '' },
    'not-an-object',
    null,
  ];

  for (const [index, input] of cases.entries()) {
    it(`case #${index}`, () => {
      const source = input ?? {};
      const root = rootSearchSchema.safeParse(source);
      const screen = screenSearchSchema.safeParse(source);
      const expected = {
        ...(root.success ? root.data : {}),
        ...(screen.success ? screen.data : {}),
      };
      expect(normalized(parseCanvasSearch(input))).toEqual(normalized(expected));
    });
  }
});
