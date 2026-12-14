import { fromPromise, okAsync } from '@ur-wesley/ts-prelude/result';
import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { createComponent, createRoot, createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { toast } from 'solid-sonner';
import type { CanvasChatQueueItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { AppProvider } from '../../context/app-context';
import { api } from '../../lib/api';
import { resetComposerPrefsStoreForTest } from '../../stores/composer-prefs';
import type { CanvasChatMCPStatus, CanvasConfigPublic } from '../../types/canvas';
import { resetRemotePermissionsForTest } from '../environments/use-remote-permissions';
import {
  createDefaultCanvasConfig,
  resetSettingsConfigStoreForTest,
} from '../settings/settings-config-store';
import { ChatComposer, type ChatComposerProps } from './chat-composer';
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
      '@canvas-planner @mcp:dokploy-mcp Plan tasks for @docs/CANVAS.md and @cli/canvasapi/files.go with @canvas-tasks';
    expect(extractMentionedAgents(draft).map((a) => a.handle)).toEqual([
      '@canvas-planner',
      '@canvas-tasks',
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
    expect(all.filter((item) => item.kind === 'agent').length).toBe(5);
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

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function queuedItem(overrides: Partial<CanvasChatQueueItem> = {}): CanvasChatQueueItem {
  return {
    id: 'q-1',
    session_id: 's-1',
    body: 'queued message',
    attachments_json: '',
    source: 'user',
    position: 1,
    created_at: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

function buttonByText(root: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll('button')).find(
    (entry) => entry.textContent?.trim() === text,
  );
}

function baseComposerProps(overrides: Partial<ChatComposerProps> = {}): ChatComposerProps {
  return {
    draft: 'hello there',
    onDraftChange: () => undefined,
    agent: 'general',
    onAgentChange: () => undefined,
    accessMode: 'full',
    onAccessModeChange: () => undefined,
    provider: 'anthropic',
    onProviderChange: () => undefined,
    providerOptions: [],
    providerLocked: false,
    model: 'model-a',
    onModelChange: () => undefined,
    modelOptions: [],
    thinkingLevel: '',
    onThinkingChange: () => undefined,
    thinkingOptions: [],
    sending: false,
    canSend: true,
    allProvidersDisabled: false,
    noModels: false,
    turnCount: 0,
    threadTokensEst: 0,
    discussDisabled: false,
    onSend: () => undefined,
    onCancel: () => undefined,
    onSpinDiscuss: () => undefined,
    onCopyTranscript: () => undefined,
    onCommitRename: () => undefined,
    attachments: [],
    onAddAttachments: () => undefined,
    onRemoveAttachment: () => undefined,
    ...overrides,
  };
}

describe('ChatComposer queue and steer primary action', () => {
  let container: HTMLDivElement | undefined;
  let dispose: (() => void) | undefined;

  beforeEach(() => {
    resetSettingsConfigStoreForTest();
    resetComposerPrefsStoreForTest();
    resetRemotePermissionsForTest();
    const saved: CanvasConfigPublic = createDefaultCanvasConfig();
    spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(saved));
    spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([]));
  });

  afterEach(() => {
    dispose?.();
    dispose = undefined;
    container?.remove();
    container = undefined;
    resetSettingsConfigStoreForTest();
    resetComposerPrefsStoreForTest();
    resetRemotePermissionsForTest();
  });

  function mount(overrides: Partial<ChatComposerProps> = {}): HTMLDivElement {
    container = document.createElement('div');
    document.body.appendChild(container);
    const props = baseComposerProps(overrides);
    dispose = render(
      () =>
        createComponent(AppProvider, {
          get children() {
            return createComponent(ChatComposer, props);
          },
        }),
      container,
    );
    return container;
  }

  it('shows the editing banner and saves or cancels from its buttons', () => {
    const saves: boolean[] = [];
    let cancels = 0;
    const root = mount({
      sending: true,
      editingQueued: queuedItem(),
      onSaveQueuedEdit: (steerAfter) => saves.push(steerAfter),
      onCancelQueuedEdit: () => {
        cancels += 1;
      },
    });

    expect(root.textContent).toContain('Editing queued message');
    expect(root.querySelector('button[aria-label="Save queued edit"]')).not.toBeNull();
    expect(root.querySelector('button[aria-label="Cancel streaming"]')).not.toBeNull();

    buttonByText(root, 'Cancel')?.click();
    expect(cancels).toBe(1);

    const save = buttonByText(root, 'Save');
    save?.click();
    expect(saves).toEqual([false]);

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Control', ctrlKey: true }));
    save?.click();
    expect(saves).toEqual([false, true]);
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'Control', ctrlKey: false }));
  });

  it('disables saving a queued edit while the save request is in flight', () => {
    const root = mount({
      sending: true,
      editingQueued: queuedItem(),
      editingQueuedSaving: true,
    });

    expect(buttonByText(root, 'Save')?.disabled).toBe(true);
    expect(
      root.querySelector<HTMLButtonElement>('button[aria-label="Save queued edit"]')?.disabled,
    ).toBe(true);
  });

  it('disables both Save buttons when the queued edit is empty and has no attachments', () => {
    const root = mount({
      sending: true,
      draft: '   ',
      editingQueued: queuedItem(),
    });

    expect(buttonByText(root, 'Save')?.disabled).toBe(true);
    expect(
      root.querySelector<HTMLButtonElement>('button[aria-label="Save queued edit"]')?.disabled,
    ).toBe(true);
  });

  it('keeps Save enabled for an empty draft when the queued item has attachments', () => {
    const root = mount({
      sending: true,
      draft: '   ',
      editingQueued: queuedItem({ attachments_json: '[{"id":"a"}]' }),
    });

    expect(buttonByText(root, 'Save')?.disabled).toBe(false);
    expect(
      root.querySelector<HTMLButtonElement>('button[aria-label="Save queued edit"]')?.disabled,
    ).toBe(false);
  });

  it('flips the sending primary action between queue and steer as Mod is held', () => {
    const root = mount({
      draft: 'follow up',
      sending: true,
      followUpBehavior: 'queue',
      canSteer: true,
    });

    expect(root.querySelector('button[aria-label="Queue message"]')).not.toBeNull();
    expect(root.querySelector('.i-mdi-playlist-plus')).not.toBeNull();
    expect(root.querySelector('button[aria-label="Steer current turn"]')).toBeNull();

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Control', ctrlKey: true }));
    expect(root.querySelector('button[aria-label="Steer current turn"]')).not.toBeNull();
    expect(root.querySelector('button[aria-label="Queue message"]')).toBeNull();
    expect(root.querySelector('.i-mdi-subdirectory-arrow-right')).not.toBeNull();

    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'Control', ctrlKey: false }));
    expect(root.querySelector('button[aria-label="Queue message"]')).not.toBeNull();
    expect(root.querySelector('button[aria-label="Steer current turn"]')).toBeNull();
  });

  it('shows the stale-thread compact banner and fires its actions', () => {
    let compactAndSend = 0;
    let sent = 0;
    let dismissed = 0;
    const root = mount({
      staleCompactTokens: 250_000,
      onCompactAndSend: () => {
        compactAndSend += 1;
      },
      onSend: () => {
        sent += 1;
      },
      onDismissCompactionPrompt: () => {
        dismissed += 1;
      },
    });

    expect(root.textContent).toContain(
      'Session cache expired (~250k tokens). Compact before sending to avoid a cold re-read.',
    );
    buttonByText(root, 'Compact & send')?.click();
    buttonByText(root, 'Send as-is')?.click();
    buttonByText(root, "Don't ask again")?.click();
    expect(compactAndSend).toBe(1);
    expect(sent).toBe(1);
    expect(dismissed).toBe(1);
  });

  it('hides the stale-thread compact banner when no stale tokens are reported', () => {
    const root = mount({ staleCompactTokens: null });
    expect(root.textContent).not.toContain('Session cache expired');
  });

  it('submits the resolved follow-up mode from the primary button while sending', () => {
    const modes: ('queue' | 'steer')[] = [];
    const root = mount({
      draft: 'follow up',
      sending: true,
      followUpBehavior: 'steer',
      canSteer: true,
      onSendWithMode: (mode) => modes.push(mode),
    });

    root.querySelector<HTMLButtonElement>('button[aria-label="Steer current turn"]')?.click();
    expect(modes).toEqual(['steer']);

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Control', ctrlKey: true }));
    root.querySelector<HTMLButtonElement>('button[aria-label="Queue message"]')?.click();
    expect(modes).toEqual(['steer', 'queue']);
    window.dispatchEvent(new KeyboardEvent('keyup', { key: 'Control', ctrlKey: false }));
  });
});
