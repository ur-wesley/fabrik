import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { api } from '../../../lib/api';
import { BUILD_SUBAGENTS, BUILD_SUBAGENT_PHASES } from '../../../lib/build-orchestration';
import { queryClient } from '../../../lib/query-client';
import type {
  CanvasACPDiscovery,
  CanvasACPSession,
  CanvasChatSessionToolsState,
  CanvasConfigPublic,
} from '../../../types/canvas';
import { createDefaultCanvasConfig } from '../../settings/settings-config-schema';
import { ChatContextTools } from './chat-context-tools';

async function flushTicks(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((r) => setTimeout(r, 0));
}

async function waitFor<T>(find: () => T | null, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the element');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function discoveryEntry(
  provider: string,
  models: readonly { readonly id: string; readonly label: string }[],
): CanvasACPDiscovery {
  return {
    provider,
    binary: provider,
    installed: true,
    version: '1.0',
    models_count: models.length,
    total_models_count: models.length,
    fallback: false,
    enabled: true,
    is_default: provider === 'opencode',
    default_model: models[0]?.id ?? '',
    thinking_enabled: true,
    thinking_level: 'auto',
    model_access: 'all',
    capabilities: {
      queued_messages: true,
      active_steering: true,
      interrupt_turn: true,
      interactive_ask: true,
      interactive_questions: true,
      native_fork: false,
      compact: true,
      non_code_tool_boundary: true,
      strong_terminal_status: false,
      resume_session: true,
    },
    available_models: models.map((model) => ({ id: model.id, label: model.label })),
  };
}

function subagentGlobalConfig(): CanvasConfigPublic {
  const base = createDefaultCanvasConfig();
  return {
    ...base,
    build: { ...base.build, fast_subagent_model: '', subagent_models: {} },
  };
}

function singleMCPState(sessionId: string): CanvasChatSessionToolsState {
  return {
    session_id: sessionId,
    has_overrides: false,
    skills: [],
    mcp: [
      {
        name: 'fabrik',
        transport: 'stdio',
        source: 'fabrik',
        available: true,
        default_enabled: true,
        enabled: true,
        overridden: false,
      },
    ],
  };
}

describe('ChatContextTools component', () => {
  const spies: { mockRestore: () => void }[] = [];

  afterEach(() => {
    for (const s of spies) {
      s.mockRestore();
    }
    spies.length = 0;
  });

  test('loads skills and MCP servers and toggles active session overrides', async () => {
    const statePayload: CanvasChatSessionToolsState = {
      session_id: 'cas-1',
      has_overrides: false,
      skills: [
        {
          id: 'solidjs-ui',
          title: 'SolidJS UI',
          description: 'Frontend standards',
          source: '.agents/skills/solidjs-ui',
          scope: 'workspace',
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
        {
          id: 'tdd',
          title: 'TDD',
          description: 'Test-driven loop',
          source: 'embedded',
          scope: 'fabrik',
          default_enabled: false,
          enabled: false,
          overridden: false,
        },
      ],
      mcp: [
        {
          name: 'fabrik',
          transport: 'stdio',
          source: 'fabrik',
          available: true,
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
      ],
    };

    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockImplementation(() => okAsync(statePayload)),
    );
    const setSpy = spyOn(api, 'canvasChatSetSessionTools').mockImplementation((sid, _repo, cfg) =>
      okAsync({ id: sid, tools_config_json: cfg } as unknown as CanvasACPSession),
    );
    spies.push(setSpy);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const updatedSessions: CanvasACPSession[] = [];
    const dispose = render(
      () => (
        <ChatContextTools
          sessionId="cas-1"
          repoPath="/repo"
          toolsConfigJSON="{}"
          onSessionUpdated={(s) => updatedSessions.push(s)}
        />
      ),
      host,
    );

    try {
      await flushTicks();
      expect(host.textContent).toContain('SolidJS UI');
      expect(host.textContent).toContain('TDD');
      expect(host.textContent).toContain('fabrik');
      expect(host.textContent).toContain('1/1 MCP · 1/2 skills');

      const tddSwitch = host.querySelector(
        'input[aria-label="Toggle skill tdd"]',
      ) as HTMLInputElement | null;
      expect(tddSwitch).not.toBeNull();
      tddSwitch?.click();
      await flushTicks();

      expect(setSpy).toHaveBeenCalledWith('cas-1', '/repo', '{"skills":{"tdd":true}}');
      expect(updatedSessions[0]?.tools_config_json).toBe('{"skills":{"tdd":true}}');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('supports draft thread toggles via onDraftToolsConfigChange', async () => {
    const draftPayload: CanvasChatSessionToolsState = {
      session_id: '',
      has_overrides: false,
      skills: [
        {
          id: 'tdd',
          title: 'TDD',
          description: 'Test-driven loop',
          source: 'embedded',
          scope: 'fabrik',
          default_enabled: false,
          enabled: false,
          overridden: false,
        },
      ],
      mcp: [
        {
          name: 'fabrik',
          transport: 'stdio',
          source: 'fabrik',
          available: true,
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
      ],
    };

    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockImplementation(() => okAsync(draftPayload)),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const drafts: string[] = [];
    const dispose = render(
      () => (
        <ChatContextTools
          sessionId={null}
          repoPath="/repo"
          toolsConfigJSON="{}"
          onDraftToolsConfigChange={(next) => drafts.push(next)}
        />
      ),
      host,
    );

    try {
      await flushTicks();
      const mcpSwitch = host.querySelector(
        'input[aria-label="Toggle MCP server fabrik"]',
      ) as HTMLInputElement | null;
      expect(mcpSwitch).not.toBeNull();
      mcpSwitch?.click();
      await flushTicks();

      expect(drafts).toEqual(['{"mcp":{"fabrik":false}}']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('preserves MCP server order when toggling active session switches', async () => {
    const orderedPayload: CanvasChatSessionToolsState = {
      session_id: 'cas-order',
      has_overrides: false,
      skills: [],
      mcp: [
        {
          name: 'fabrik',
          transport: 'stdio',
          source: 'fabrik',
          available: true,
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
        {
          name: 'alpha-mcp',
          transport: 'http',
          source: 'cursor',
          available: true,
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
        {
          name: 'mu-mcp',
          transport: 'stdio',
          source: 'claude',
          available: true,
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
        {
          name: 'zeta-mcp',
          transport: 'http',
          source: 'opencode',
          available: true,
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
      ],
    };

    let currentConfig = '{}';
    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockImplementation(() => {
        const parsed = JSON.parse(currentConfig) as { mcp?: Record<string, boolean> };
        const overrides = parsed.mcp ?? {};
        return okAsync({
          ...orderedPayload,
          mcp: (orderedPayload.mcp ?? []).map((m) => {
            const ov = overrides[m.name];
            const enabled = ov !== undefined ? ov : m.default_enabled;
            return { ...m, enabled, overridden: enabled !== m.default_enabled };
          }),
        });
      }),
    );
    spies.push(
      spyOn(api, 'canvasChatSetSessionTools').mockImplementation((sid, _repo, cfg) => {
        currentConfig = cfg;
        return okAsync({ id: sid, tools_config_json: cfg } as unknown as CanvasACPSession);
      }),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatContextTools sessionId="cas-order" repoPath="/repo" toolsConfigJSON="{}" />,
      host,
    );

    const readOrder = (): string[] =>
      Array.from(
        host.querySelectorAll('ul[aria-label="Session MCP servers"] input[type="checkbox"]'),
      ).map((el) => el.getAttribute('aria-label') ?? '');

    try {
      await flushTicks();
      const expected = [
        'Toggle MCP server fabrik',
        'Toggle MCP server alpha-mcp',
        'Toggle MCP server mu-mcp',
        'Toggle MCP server zeta-mcp',
      ];
      expect(readOrder()).toEqual(expected);

      const muSwitch = host.querySelector(
        'input[aria-label="Toggle MCP server mu-mcp"]',
      ) as HTMLInputElement | null;
      expect(muSwitch).not.toBeNull();
      muSwitch?.click();
      await flushTicks();
      expect(readOrder()).toEqual(expected);
      expect(muSwitch?.checked).toBe(false);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('disables unavailable MCP servers and keeps them off', async () => {
    const statePayload: CanvasChatSessionToolsState = {
      session_id: 'cas-health',
      has_overrides: false,
      skills: [],
      mcp: [
        {
          name: 'fabrik',
          transport: 'stdio',
          source: 'fabrik',
          available: true,
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
        {
          name: 'broken-mcp',
          transport: 'stdio',
          source: 'cursor',
          available: false,
          error: 'command not found: broken-mcp',
          default_enabled: false,
          enabled: false,
          overridden: false,
        },
      ],
    };

    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockImplementation(() => okAsync(statePayload)),
    );
    const setSpy = spyOn(api, 'canvasChatSetSessionTools').mockImplementation((sid, _repo, cfg) =>
      okAsync({ id: sid, tools_config_json: cfg } as unknown as CanvasACPSession),
    );
    spies.push(setSpy);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatContextTools
          sessionId="cas-health"
          repoPath="/repo"
          toolsConfigJSON='{"mcp":{"broken-mcp":true}}'
        />
      ),
      host,
    );

    try {
      await flushTicks();
      const brokenSwitch = host.querySelector(
        'input[aria-label="Toggle MCP server broken-mcp"]',
      ) as HTMLInputElement | null;
      expect(brokenSwitch).not.toBeNull();
      expect(brokenSwitch?.disabled).toBe(true);
      expect(brokenSwitch?.checked).toBe(false);
      expect(host.textContent).toContain('unavailable');
      expect(host.textContent).toContain('command not found: broken-mcp');

      brokenSwitch?.click();
      await flushTicks();
      expect(setSpy).not.toHaveBeenCalled();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('retries an unavailable MCP server through the recheck API', async () => {
    const brokenState: CanvasChatSessionToolsState = {
      session_id: 'cas-retry',
      has_overrides: false,
      skills: [],
      mcp: [
        {
          name: 'broken-mcp',
          transport: 'stdio',
          source: 'cursor',
          available: false,
          error: 'command not found: broken-mcp',
          default_enabled: false,
          enabled: false,
          overridden: false,
        },
      ],
    };

    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockImplementation(() => okAsync(brokenState)),
    );
    const recheckSpy = spyOn(api, 'canvasChatRecheckSessionMCP').mockImplementation(() =>
      okAsync(brokenState),
    );
    spies.push(recheckSpy);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatContextTools sessionId="cas-retry" repoPath="/repo" toolsConfigJSON="{}" />,
      host,
    );

    try {
      await flushTicks();
      const retryButton = host.querySelector(
        'button[aria-label="Retry MCP server broken-mcp"]',
      ) as HTMLButtonElement | null;
      expect(retryButton).not.toBeNull();

      retryButton?.click();
      await flushTicks();

      expect(recheckSpy).toHaveBeenCalledWith('cas-retry', '/repo', 'broken-mcp');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('avoids double RPC on retry, supports Trust & Connect, Recheck All, warnings, and lazy tool preview', async () => {
    const initialState: CanvasChatSessionToolsState = {
      session_id: 'cas-t8',
      has_overrides: false,
      discovery_warnings: ['opencode.json: unexpected token'],
      skills: [],
      mcp: [
        {
          name: 'dokploy-mcp',
          transport: 'http',
          source: 'antigravity',
          probe_state: 'ready',
          available: true,
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
        {
          name: 'repo-mcp',
          transport: 'stdio',
          source: 'claude',
          repo_local: true,
          probe_state: 'untrusted',
          available: false,
          error: 'Repo-local MCP server — click Trust & Connect to verify',
          default_enabled: false,
          enabled: false,
          overridden: false,
        },
      ],
    };
    const firstMcp = initialState.mcp?.[0];
    const secondMcp = initialState.mcp?.[1];
    if (!firstMcp || !secondMcp) {
      throw new Error('expected initialState.mcp entries');
    }
    const trustedState: CanvasChatSessionToolsState = {
      ...initialState,
      mcp: [
        firstMcp,
        {
          ...secondMcp,
          probe_state: 'ready',
          available: true,
          error: '',
        },
      ],
    };

    const getSpy = spyOn(api, 'canvasChatGetSessionTools').mockImplementation(() =>
      okAsync(initialState),
    );
    const recheckSpy = spyOn(api, 'canvasChatRecheckSessionMCP').mockImplementation(() =>
      okAsync(trustedState),
    );
    const listToolsSpy = spyOn(api, 'canvasListMCPTools').mockImplementation(() =>
      okAsync([
        {
          name: 'application-readLogs',
          description: 'Read logs',
          input_schema: null,
          resource_uri: 'ui://dokploy/logs.html',
          read_only: true,
          destructive: false,
        },
      ]),
    );
    spies.push(getSpy, recheckSpy, listToolsSpy);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatContextTools sessionId="cas-t8" repoPath="/repo" toolsConfigJSON="{}" />,
      host,
    );

    try {
      await flushTicks();
      expect(getSpy).toHaveBeenCalledTimes(1);
      expect(host.textContent).toContain('opencode.json: unexpected token');
      expect(host.textContent).toContain('repo-local');

      // Trust & Connect triggers recheck once without a second GetSessionTools call.
      const trustBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Trust & Connect'),
      );
      expect(trustBtn).toBeDefined();
      trustBtn?.click();
      await flushTicks();
      expect(recheckSpy).toHaveBeenCalledWith('cas-t8', '/repo', 'repo-mcp');
      expect(getSpy).toHaveBeenCalledTimes(1);

      // Recheck all button evicts cache across all servers.
      const recheckAllBtn = host.querySelector(
        'button[aria-label="Recheck all MCP servers"]',
      ) as HTMLButtonElement | null;
      expect(recheckAllBtn).not.toBeNull();
      recheckAllBtn?.click();
      await flushTicks();
      expect(recheckSpy).toHaveBeenCalledWith('cas-t8', '/repo', '');

      // Lazy tool preview fetches tools only on click and renders UI badge.
      expect(listToolsSpy).toHaveBeenCalledTimes(0);
      const inspectBtn = host.querySelector(
        'button[aria-label="Inspect tools for dokploy-mcp"]',
      ) as HTMLButtonElement | null;
      expect(inspectBtn).not.toBeNull();
      inspectBtn?.click();
      await flushTicks();
      expect(listToolsSpy).toHaveBeenCalledWith('/repo', 'dokploy-mcp');
      expect(host.textContent).toContain('application-readLogs');
      expect(host.textContent).toContain('UI');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders per-thread subagent models and filters them by type', async () => {
    queryClient.clear();
    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockImplementation(() =>
        okAsync(singleMCPState('cas-sub')),
      ),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatContextTools sessionId="cas-sub" repoPath="/repo" toolsConfigJSON="{}" />,
      host,
    );

    const subagentSelects = (): NodeListOf<HTMLButtonElement> =>
      host.querySelectorAll<HTMLButtonElement>('button[aria-label^="Thread model for"]');

    try {
      await flushTicks();
      expect(host.textContent).toContain('Thread subagents');
      expect(subagentSelects().length).toBe(9);

      const agentsSegment = Array.from(
        host.querySelectorAll<HTMLElement>('div.rounded-control'),
      ).find((el) => el.textContent?.trim() === 'Agents (9)');
      expect(agentsSegment).toBeDefined();
      agentsSegment?.click();
      await flushTicks();

      expect(host.querySelector('ul[aria-label="Session MCP servers"]')).toBeNull();
      expect(host.querySelector('ul[aria-label="Session skills"]')).toBeNull();
      expect(subagentSelects().length).toBe(9);

      const filterInput = host.querySelector<HTMLInputElement>(
        'input[aria-label="Filter skills, MCP servers and subagents"]',
      );
      expect(filterInput).not.toBeNull();
      if (filterInput !== null) {
        filterInput.value = 'builder';
        filterInput.dispatchEvent(new Event('input', { bubbles: true }));
      }
      await flushTicks();

      expect(subagentSelects().length).toBe(1);
      expect(host.querySelector('button[aria-label="Thread model for Builder"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('persists a cross-provider thread model for a subagent', async () => {
    queryClient.clear();
    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockImplementation(() =>
        okAsync(singleMCPState('cas-sub-model')),
      ),
    );
    const setSpy = spyOn(api, 'canvasChatSetSessionTools').mockImplementation((sid, _repo, cfg) =>
      okAsync({ id: sid, tools_config_json: cfg } as unknown as CanvasACPSession),
    );
    spies.push(setSpy);
    spies.push(
      spyOn(api, 'canvasGetConfig').mockImplementation(() => okAsync(subagentGlobalConfig())),
    );
    spies.push(
      spyOn(api, 'canvasACPDiscovery').mockImplementation(() =>
        okAsync([
          discoveryEntry('opencode', [{ id: 'opencode-go/glm-5', label: 'GLM-5' }]),
          discoveryEntry('cursor', [{ id: 'gpt-5', label: 'GPT-5' }]),
        ]),
      ),
    );

    const [configJSON, setConfigJSON] = createSignal('{}');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatContextTools
          sessionId="cas-sub-model"
          repoPath="/repo"
          toolsConfigJSON={configJSON()}
          onSessionUpdated={(session) => setConfigJSON(session.tools_config_json ?? '{}')}
        />
      ),
      host,
    );

    try {
      await flushTicks();
      const trigger = await waitFor(() =>
        host.querySelector<HTMLButtonElement>('button[aria-label="Thread model for Builder"]'),
      );
      trigger.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, cancelable: true, button: 0 }),
      );
      trigger.click();
      const option = await waitFor(
        () =>
          Array.from(document.body.querySelectorAll<HTMLElement>('[role="option"]')).find(
            (entry) => entry.textContent?.trim() === 'OpenCode · GLM-5',
          ) ?? null,
      );
      option.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, cancelable: true, button: 0 }),
      );
      option.click();
      await flushTicks();

      expect(setSpy).toHaveBeenCalledWith(
        'cas-sub-model',
        '/repo',
        '{"subagent_models":{"builder":"opencode:opencode-go/glm-5"}}',
      );
      expect(
        host.querySelector('button[aria-label="Reset session tool and subagent overrides"]'),
      ).not.toBeNull();
      expect(host.textContent).toContain('1 overridden');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows Global (inherit) in every thread subagent select before any override', async () => {
    queryClient.clear();
    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockImplementation(() =>
        okAsync(singleMCPState('cas-inherit')),
      ),
    );
    spies.push(
      spyOn(api, 'canvasGetConfig').mockImplementation(() => okAsync(subagentGlobalConfig())),
    );
    spies.push(spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okAsync([])));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatContextTools sessionId="cas-inherit" repoPath="/repo" toolsConfigJSON="{}" />,
      host,
    );

    try {
      await flushTicks();
      const triggers = Array.from(
        host.querySelectorAll<HTMLButtonElement>('button[aria-label^="Thread model for"]'),
      );
      expect(triggers.length).toBe(BUILD_SUBAGENTS.length);
      for (const trigger of triggers) {
        // The trigger's first child is the Kobalte value element (the rest is the chevron).
        expect(trigger.firstElementChild?.textContent?.trim()).toBe('Global (inherit)');
      }
    } finally {
      dispose();
      host.remove();
    }
  });

  test('groups thread subagents under their build phases', async () => {
    queryClient.clear();
    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockImplementation(() =>
        okAsync(singleMCPState('cas-phases')),
      ),
    );
    spies.push(spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okAsync([])));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatContextTools sessionId="cas-phases" repoPath="/repo" toolsConfigJSON="{}" />,
      host,
    );

    try {
      await flushTicks();
      const lists = Array.from(
        host.querySelectorAll<HTMLUListElement>('ul[aria-label^="Thread subagent models"]'),
      );
      expect(lists.map((list) => list.getAttribute('aria-label'))).toEqual(
        BUILD_SUBAGENT_PHASES.map((phase) => `Thread subagent models — ${phase}`),
      );

      const headingTexts = Array.from(host.querySelectorAll<HTMLParagraphElement>('p'))
        .map((el) => el.textContent?.trim() ?? '')
        .filter((text) => (BUILD_SUBAGENT_PHASES as readonly string[]).includes(text));
      expect(headingTexts).toEqual([...BUILD_SUBAGENT_PHASES]);

      for (const [index, phase] of BUILD_SUBAGENT_PHASES.entries()) {
        const list = lists[index];
        expect(list).toBeDefined();
        expect(list?.querySelectorAll('li').length).toBe(
          BUILD_SUBAGENTS.filter((entry) => entry.phase === phase).length,
        );
      }
    } finally {
      dispose();
      host.remove();
    }
  });

  test('sorts skills by scope then title and keeps MCP server order on toggle', async () => {
    const sortPayload: CanvasChatSessionToolsState = {
      session_id: 'cas-sort',
      has_overrides: false,
      skills: [
        {
          id: 'zeta-user',
          title: 'Zeta',
          description: 'User skill',
          source: '~/.config/skills/zeta',
          scope: 'user',
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
        {
          id: 'tdd',
          title: 'TDD',
          description: 'Test-driven loop',
          source: 'embedded',
          scope: 'fabrik',
          default_enabled: false,
          enabled: false,
          overridden: false,
        },
        {
          id: 'beta-ws',
          title: 'Beta',
          description: 'Workspace skill B',
          source: '.agents/skills/beta',
          scope: 'workspace',
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
        {
          id: 'alpha-ws',
          title: 'Alpha',
          description: 'Workspace skill A',
          source: '.agents/skills/alpha',
          scope: 'workspace',
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
      ],
      mcp: [
        {
          name: 'fabrik',
          transport: 'stdio',
          source: 'fabrik',
          available: true,
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
        {
          name: 'alpha-mcp',
          transport: 'http',
          source: 'cursor',
          available: true,
          default_enabled: true,
          enabled: true,
          overridden: false,
        },
      ],
    };

    let currentConfig = '{}';
    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockImplementation(() => {
        const parsed = JSON.parse(currentConfig) as { mcp?: Record<string, boolean> };
        const overrides = parsed.mcp ?? {};
        return okAsync({
          ...sortPayload,
          mcp: (sortPayload.mcp ?? []).map((m) => {
            const ov = overrides[m.name];
            const enabled = ov !== undefined ? ov : m.default_enabled;
            return { ...m, enabled, overridden: enabled !== m.default_enabled };
          }),
        });
      }),
    );
    spies.push(
      spyOn(api, 'canvasChatSetSessionTools').mockImplementation((sid, _repo, cfg) => {
        currentConfig = cfg;
        return okAsync({ id: sid, tools_config_json: cfg } as unknown as CanvasACPSession);
      }),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatContextTools sessionId="cas-sort" repoPath="/repo" toolsConfigJSON="{}" />,
      host,
    );

    const labelOrder = (listLabel: string, inputPrefix: string): string[] =>
      Array.from(host.querySelectorAll(`ul[aria-label="${listLabel}"] input`))
        .map((el) => el.getAttribute('aria-label') ?? '')
        .filter((label) => label.startsWith(inputPrefix));

    try {
      await flushTicks();
      const skills = [
        'Toggle skill alpha-ws',
        'Toggle skill beta-ws',
        'Toggle skill zeta-user',
        'Toggle skill tdd',
      ];
      const mcp = ['Toggle MCP server fabrik', 'Toggle MCP server alpha-mcp'];
      expect(labelOrder('Session skills', 'Toggle skill ')).toEqual(skills);
      expect(labelOrder('Session MCP servers', 'Toggle MCP server ')).toEqual(mcp);

      const fabrikMCP = host.querySelector(
        'input[aria-label="Toggle MCP server fabrik"]',
      ) as HTMLInputElement | null;
      expect(fabrikMCP).not.toBeNull();
      fabrikMCP?.click();
      await flushTicks();

      expect(currentConfig).toBe('{"mcp":{"fabrik":false}}');
      expect(labelOrder('Session skills', 'Toggle skill ')).toEqual(skills);
      expect(labelOrder('Session MCP servers', 'Toggle MCP server ')).toEqual(mcp);
    } finally {
      dispose();
      host.remove();
    }
  });
});
