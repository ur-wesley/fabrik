import { describe, expect, it } from 'bun:test';
import {
  AGENT_MENTIONS,
  activeMentionQuery,
  extractMentionedAgents,
  extractMentionedFiles,
  extractMentionedMCPServers,
  filterMentionOptions,
} from './chats-types';

describe('ChatComposer Canvas subagents and project file mentions', () => {
  it('exposes only dedicated non-code Canvas subagents in AGENT_MENTIONS', () => {
    expect(AGENT_MENTIONS.map((entry) => entry.id)).toEqual([
      'canvas-planner',
      'canvas-tasks',
      'canvas-writer',
      'canvas-context',
      'canvas-queue',
      'visualize',
    ]);
  });

  it('extracts active @mention query for subagents, MCP servers, and file paths', () => {
    expect(activeMentionQuery('Hello world')).toBeNull();
    expect(activeMentionQuery('@')).toBe('');
    expect(activeMentionQuery('Ask @canvas-plan')).toBe('canvas-plan');
    expect(activeMentionQuery('Inspect @mcp:dokploy')).toBe('mcp:dokploy');
    expect(activeMentionQuery('Inspect @docs/CANVAS.md')).toBe('docs/canvas.md');
    expect(activeMentionQuery('Inspect @docs/CANVAS.md ')).toBeNull();
  });

  it('separates mentioned Canvas subagents, MCP servers, and project files', () => {
    const draft =
      '@canvas-planner @visualize @mcp:dokploy-mcp Plan tasks for @docs/CANVAS.md and @cli/canvasapi/files.go with @canvas-tasks';
    expect(extractMentionedAgents(draft).map((a) => a.handle)).toEqual([
      '@canvas-planner',
      '@canvas-tasks',
      '@visualize',
    ]);
    expect(extractMentionedMCPServers(draft)).toEqual(['dokploy-mcp']);
    expect(extractMentionedFiles(draft)).toEqual(['docs/CANVAS.md', 'cli/canvasapi/files.go']);
  });

  it('recognizes extensionless project files when present in knownPaths', () => {
    const known = new Set(['Makefile']);
    expect(extractMentionedFiles('Check @Makefile and @canvas-queue', known)).toEqual(['Makefile']);
  });

  it('combines matching Canvas subagents, MCP servers, and project files in filterMentionOptions', () => {
    const files = [
      { path: 'docs/CANVAS.md', dir: 'docs', name: 'CANVAS.md' },
      { path: 'cli/canvasapi/files.go', dir: 'cli/canvasapi', name: 'files.go' },
    ];
    const mcps = [
      { name: 'dokploy-mcp', source: 'antigravity', transport: 'http', enabled: true },
      { name: 'disabled-mcp', source: 'cursor', transport: 'stdio', enabled: false },
    ];
    const all = filterMentionOptions('', files, mcps);
    expect(all.filter((item) => item.kind === 'agent').length).toBe(6);
    expect(all.filter((item) => item.kind === 'mcp').length).toBe(1);
    expect(all.filter((item) => item.kind === 'file').length).toBe(2);

    const canvasMatches = filterMentionOptions('canvas.md', files, mcps);
    expect(canvasMatches).toEqual([
      {
        kind: 'file',
        file: { path: 'docs/CANVAS.md', dir: 'docs', name: 'CANVAS.md' },
        handle: '@docs/CANVAS.md',
      },
    ]);

    const plannerMatches = filterMentionOptions('planner', files, mcps);
    expect(plannerMatches.length).toBe(1);
    expect(plannerMatches[0]?.kind).toBe('agent');

    const mcpMatches = filterMentionOptions('dokploy', files, mcps);
    expect(mcpMatches).toEqual([
      {
        kind: 'mcp',
        server: { name: 'dokploy-mcp', source: 'antigravity', transport: 'http', enabled: true },
        handle: '@mcp:dokploy-mcp',
      },
    ]);
  });
});
