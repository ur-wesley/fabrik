import { okAsync } from '@ur-wesley/ts-prelude/result';
import { describe, expect, it, spyOn } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import type { CanvasChatMCPStatus } from '../../types/canvas';
import {
  AGENT_MENTIONS,
  activeMentionQuery,
  extractMentionedAgents,
  extractMentionedFiles,
  extractMentionedMCPServers,
  filterMentionOptions,
  replaceActiveMention,
} from './chats-types';
import { useComposerController } from './use-composer-controller';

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

  it('resolves caret-aware mention queries mid-draft', () => {
    expect(activeMentionQuery('Hi @src/a and more', 9)).toBe('src/a');
    expect(activeMentionQuery('Hi @src/a and more', 16)).toBeNull();
    expect(activeMentionQuery('Hi @src/a and more', 2)).toBeNull();
    expect(activeMentionQuery('@src/a', 6)).toBe('src/a');
  });

  it('replaces only the active mention preserving text after the caret', () => {
    const mid = replaceActiveMention('Review @src/old plus suffix', '@src/new.ts', 15);
    expect(mid.nextDraft).toBe('Review @src/new.ts plus suffix');
    expect(mid.nextCaret).toBe('Review @src/new.ts '.length);
    const end = replaceActiveMention('Fix @src/a', '@src/b.ts', 10);
    expect(end.nextDraft).toBe('Fix @src/b.ts ');
    expect(end.nextCaret).toBe('Fix @src/b.ts '.length);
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

  it('keeps disabled or unavailable session MCP statuses visible with metadata', () => {
    const sessionMcps = [
      {
        name: 'fabrik',
        source: 'builtin',
        transport: 'builtin',
        enabled: false,
        available: true,
      },
      {
        name: 'local-tool',
        source: 'repo-local',
        transport: 'stdio',
        enabled: false,
        available: false,
        repoLocal: true,
        probeState: 'untrusted',
      },
    ];
    const matches = filterMentionOptions('mcp:', [], sessionMcps);
    expect(matches.map((m) => (m.kind === 'mcp' ? m.server.name : ''))).toEqual([
      'fabrik',
      'local-tool',
    ]);
  });

  it('loads session MCP tools including builtin fabrik when popup opens without parent servers', async () => {
    const getSessionToolsSpy = spyOn(api, 'canvasChatGetSessionTools').mockReturnValue(
      okAsync({
        session_id: 's-1',
        tools_config_json: '{}',
        has_overrides: false,
        skills: [],
        mcp: [
          {
            name: 'fabrik',
            source: 'builtin',
            transport: 'builtin',
            enabled: true,
            default_enabled: true,
            overridden: false,
            available: true,
          },
          {
            name: 'repo-db',
            source: 'repo-local',
            transport: 'stdio',
            enabled: false,
            default_enabled: false,
            overridden: false,
            available: false,
            repo_local: true,
            probe_state: 'untrusted',
          },
        ],
      }),
    );

    try {
      let ctrl!: ReturnType<typeof useComposerController>;
      const dispose = createRoot((d) => {
        const [draft, setDraft] = createSignal('@mcp:');
        ctrl = useComposerController({
          boardId: () => 'b-1',
          repoPath: () => 'C:\\repo',
          sessionId: () => 's-1',
          projectFiles: () => [],
          draft,
          onDraftChange: setDraft,
          agent: () => 'canvas',
          onAgentChange: () => {},
          sending: () => false,
          canSend: () => true,
          onSend: () => {},
          onCancel: () => {},
          onSpinDiscuss: () => {},
          onCopyTranscript: () => {},
          onCommitRename: () => {},
          onAddAttachments: () => {},
          focusInput: () => {},
        });
        return d;
      });

      await Promise.resolve();
      await Promise.resolve();

      expect(getSessionToolsSpy).toHaveBeenCalledWith('s-1', 'C:\\repo');
      const names = ctrl
        .filteredMentions()
        .filter((opt) => opt.kind === 'mcp')
        .map((opt) => opt.server.name);
      expect(names).toEqual(['fabrik', 'repo-db']);
      dispose();
    } finally {
      getSessionToolsSpy.mockRestore();
    }
  });

  it('warns via toast with Enable action when submitting a draft with a disabled or untrusted @mcp mention', () => {
    const warnSpy = spyOn(toast, 'warning').mockImplementation(() => '');
    const enabledCalls: string[] = [];
    let sentCount = 0;
    const mcpServers: readonly CanvasChatMCPStatus[] = [
      {
        name: 'dokploy',
        source: 'cursor',
        transport: 'http',
        enabled: false,
        default_enabled: true,
        overridden: false,
        available: true,
      },
      {
        name: 'local-srv',
        source: 'repo-local',
        transport: 'stdio',
        enabled: false,
        default_enabled: false,
        overridden: false,
        available: false,
        repo_local: true,
        probe_state: 'untrusted',
      },
    ];

    try {
      let ctrl!: ReturnType<typeof useComposerController>;
      const dispose = createRoot((d) => {
        const [draft, setDraft] = createSignal('Check @mcp:dokploy and @mcp:local-srv');
        ctrl = useComposerController({
          boardId: () => 'b-1',
          repoPath: () => 'C:\\repo',
          sessionId: () => 's-1',
          mcpServers: () => mcpServers,
          onEnableMCPServer: (name) => {
            enabledCalls.push(name);
          },
          projectFiles: () => [],
          draft,
          onDraftChange: setDraft,
          agent: () => 'canvas',
          onAgentChange: () => {},
          sending: () => false,
          canSend: () => true,
          onSend: () => {
            sentCount += 1;
          },
          onCancel: () => {},
          onSpinDiscuss: () => {},
          onCopyTranscript: () => {},
          onCommitRename: () => {},
          onAddAttachments: () => {},
          focusInput: () => {},
        });
        return d;
      });

      ctrl.submitDraft();
      expect(sentCount).toBe(1);
      expect(warnSpy).toHaveBeenCalledTimes(2);
      const firstCall = warnSpy.mock.calls[0];
      expect(firstCall?.[0]).toContain('@mcp:dokploy is disabled');
      const action = (firstCall?.[1] as { action?: { label?: string; onClick?: () => void } })
        ?.action;
      expect(action?.label).toBe('Enable');
      action?.onClick?.();
      expect(enabledCalls).toEqual(['dokploy']);

      expect(warnSpy.mock.calls[1]?.[0]).toContain('repo-local and untrusted');
      dispose();
    } finally {
      warnSpy.mockRestore();
    }
  });
});
