import { describe, expect, it } from 'bun:test';
import type { AgentStreamEvent } from '../components/agent-stream/agent-stream-console';
import {
  extractCreatedEntities,
  extractCreatedEntitiesFromText,
  findEntityRefsInText,
  parseEntityId,
  parseFabrikUri,
  parseFileRef,
  matchEntityIdsInPlainText,
  screenForEntityKind,
} from './entity-links';

describe('parseEntityId', () => {
  it('parses issue and observation ids', () => {
    expect(parseEntityId('f-deadbeef')).toEqual({ kind: 'issue', id: 'f-deadbeef' });
    expect(parseEntityId('o-1a2b3c4d')).toEqual({ kind: 'observation', id: 'o-1a2b3c4d' });
  });

  it('parses sym ids', () => {
    expect(parseEntityId('sym:handler/main')).toEqual({
      kind: 'symbol',
      id: 'sym:handler/main',
    });
  });

  it('parses canvas edge ids', () => {
    expect(parseEntityId('ce-0ce2603c')).toEqual({ kind: 'edge', id: 'ce-0ce2603c' });
  });

  it('rejects invalid tokens', () => {
    expect(parseEntityId('')).toBeNull();
    expect(parseEntityId('not-an-id')).toBeNull();
  });
});

describe('parseFabrikUri', () => {
  it('parses fabrik scheme', () => {
    expect(parseFabrikUri('fabrik://issue/f-cafebabe')).toEqual({
      kind: 'issue',
      id: 'f-cafebabe',
    });
    expect(parseFabrikUri('fabrik://thought/ct-abcdef01')).toEqual({
      kind: 'thought',
      id: 'ct-abcdef01',
    });
  });
});

describe('findEntityRefsInText', () => {
  it('finds multiple ids in prose', () => {
    const refs = findEntityRefsInText('Created f-11111111 and linked to ct-22222222.');
    expect(refs).toHaveLength(2);
    expect(refs.map((r) => r.id).toSorted()).toEqual(['ct-22222222', 'f-11111111']);
  });
});

describe('screenForEntityKind', () => {
  it('routes to correct screens', () => {
    expect(screenForEntityKind('issue')).toBe('tasks');
    expect(screenForEntityKind('observation')).toBe('memory');
    expect(screenForEntityKind('queue')).toBe('tracker');
  });
});

describe('extractCreatedEntitiesFromText', () => {
  it('pulls id from issue_create JSON', () => {
    const refs = extractCreatedEntitiesFromText(
      'issue_create',
      JSON.stringify({ id: 'f-abcdef01', title: 'Ship feature' }),
    );
    expect(refs).toEqual([{ kind: 'issue', id: 'f-abcdef01' }]);
  });

  it('returns empty for unrelated tools', () => {
    expect(extractCreatedEntitiesFromText('read_file', '{"path":"x"}')).toEqual([]);
  });
});

describe('parseFileRef', () => {
  it('parses repo paths with line numbers', () => {
    expect(parseFileRef('gui/frontend/src/lib/api.ts:42')).toEqual({
      kind: 'file',
      id: 'gui/frontend/src/lib/api.ts:42',
    });
    expect(parseFileRef('@README.md:5')).toEqual({
      kind: 'file',
      id: 'README.md:5',
    });
  });

  it('rejects urls and bare words', () => {
    expect(parseFileRef('https://example.com/x')).toBeNull();
    expect(parseFileRef('hello')).toBeNull();
  });

  it('rejects slash prose and mime types', () => {
    expect(parseFileRef('visual/LLM')).toBeNull();
    expect(parseFileRef('boards/cards')).toBeNull();
    expect(parseFileRef('Done/Next')).toBeNull();
    expect(parseFileRef('read/write')).toBeNull();
    expect(parseFileRef('application/json')).toBeNull();
    expect(parseFileRef('https://foo.com/bar.ts')).toBeNull();
  });

  it('accepts repo paths and at-prefix', () => {
    expect(parseFileRef('gui/service.go:42')).toEqual({
      kind: 'file',
      id: 'gui/service.go:42',
    });
    expect(parseFileRef('@src/App.tsx')).toEqual({
      kind: 'file',
      id: 'src/App.tsx',
    });
    expect(parseFileRef('README.md')).toEqual({
      kind: 'file',
      id: 'README.md',
    });
    expect(parseFileRef('@assets/diagram.png')).toEqual({
      kind: 'file',
      id: 'assets/diagram.png',
    });
    expect(parseFileRef('docs/spec.pdf')).toEqual({
      kind: 'file',
      id: 'docs/spec.pdf',
    });
    expect(parseFileRef('data/metrics.tsv')).toEqual({
      kind: 'file',
      id: 'data/metrics.tsv',
    });
    expect(parseFileRef('data/events.ndjson')).toEqual({
      kind: 'file',
      id: 'data/events.ndjson',
    });
  });
});

describe('matchEntityIdsInPlainText canvas agents and dot paths', () => {
  it('matches canvas agents without @', () => {
    const text = '**canvas-context** then canvas-planner runs.';
    const matches = matchEntityIdsInPlainText(text);
    const agents = matches.filter((m) => m.ref.kind === 'agent');
    expect(agents.map((m) => m.ref.id).toSorted()).toEqual(['canvas-context', 'canvas-planner']);
  });

  it('matches dot-dir db paths', () => {
    const matches = matchEntityIdsInPlainText(
      'Store in `.fabrik/graph.db` and `.fabrik/issues.db`.',
    );
    const files = matches.filter((m) => m.ref.kind === 'file');
    expect(files.some((m) => m.ref.id.includes('.fabrik/graph.db'))).toBe(true);
    expect(files.some((m) => m.ref.id.includes('.fabrik/issues.db'))).toBe(true);
  });

  it('matches edge ids', () => {
    const matches = matchEntityIdsInPlainText('Edge `ce-0ce2603c` links cards.');
    expect(matches.some((m) => m.ref.kind === 'edge' && m.ref.id === 'ce-0ce2603c')).toBe(true);
  });
});

describe('matchEntityIdsInPlainText files', () => {
  it('finds file paths after entity ids', () => {
    const text = 'Task f-deadbeef cites src/main.go:10 for follow-up.';
    const matches = matchEntityIdsInPlainText(text);
    expect(matches.length).toBeGreaterThanOrEqual(2);
    expect(matches.some((m) => m.ref.kind === 'file')).toBe(true);
  });

  it('matches full extensions instead of shorter prefix extensions', () => {
    const text =
      'Version lives in package.json, gui/frontend/package.json:3, main.cpp, rules.mdc, tsconfig.jsonc, data.jsonl, and notes.markdown.';
    const matches = matchEntityIdsInPlainText(text).filter((m) => m.ref.kind === 'file');
    expect(matches.map((m) => m.ref.id)).toEqual([
      'package.json',
      'gui/frontend/package.json:3',
      'main.cpp',
      'rules.mdc',
      'tsconfig.jsonc',
      'data.jsonl',
      'notes.markdown',
    ]);
  });

  it('does not partially match longer unknown extensions or method calls', () => {
    const text = 'Skip package.json.bak, foo.js.map, foo.json5, Dockerfiles, and res.json().';
    const matches = matchEntityIdsInPlainText(text).filter((m) => m.ref.kind === 'file');
    expect(matches).toEqual([]);
  });

  it('matches directory paths and Windows paths without breaking two-word prose guards', () => {
    const text =
      'Check cli/internal/, gui/frontend/src/components/quick-reach, and C:\\Arbeit\\fabrik\\cli instead of visual/LLM.';
    const matches = matchEntityIdsInPlainText(text).filter((m) => m.ref.kind === 'file');
    expect(matches.map((m) => m.ref.id)).toEqual([
      'cli/internal/',
      'gui/frontend/src/components/quick-reach',
      'C:/Arbeit/fabrik/cli',
    ]);
  });
});

describe('extractCreatedEntities', () => {
  it('aggregates from tool_end events', () => {
    const events: AgentStreamEvent[] = [
      {
        id: '1',
        kind: 'tool_end',
        body: '{"id":"o-99999999"}',
        tool: 'mem_save',
      },
      {
        id: '2',
        kind: 'tool_end',
        body: 'no ids',
        tool: 'grep',
      },
    ];
    expect(extractCreatedEntities(events)).toEqual([{ kind: 'observation', id: 'o-99999999' }]);
  });
});
