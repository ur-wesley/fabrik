import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { api } from '../../../lib/api';
import type { CanvasACPSession, CanvasChatSessionToolsState } from '../../../types/canvas';
import { ChatContextTools } from './chat-context-tools';

async function flushTicks(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((r) => setTimeout(r, 0));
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
      expect(host.textContent).toContain('1/2 · 1/1');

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
});
