import { okAsync } from '@ur-wesley/ts-prelude/result';
import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import { queryClient } from '../../lib/query-client';
import { McpServersCard } from './mcp-servers-card';

async function flushTicks(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((r) => setTimeout(r, 0));
}

describe('McpServersCard', () => {
  let container: HTMLElement;
  const spies: { mockRestore: () => void }[] = [];

  beforeEach(() => {
    queryClient.clear();
    document.body.innerHTML = '';
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    for (const s of spies) {
      s.mockRestore();
    }
    spies.length = 0;
  });

  test('renders discovered servers, warnings, Recheck All, and lazy tool expansion', async () => {
    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockReturnValue(
        okAsync({
          session_id: '',
          tools_config_json: '{}',
          has_overrides: false,
          skills: [],
          discovery_warnings: ['malformed repo .mcp.json skipped'],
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
              name: 'local-db',
              source: 'repo-local',
              transport: 'stdio',
              config_path: 'C:\\repo\\.mcp.json',
              enabled: false,
              default_enabled: false,
              overridden: false,
              available: false,
              repo_local: true,
              probe_state: 'untrusted',
            },
          ],
        }),
      ),
    );
    const recheckSpy = spyOn(api, 'canvasChatRecheckSessionMCP').mockReturnValue(
      okAsync({
        session_id: '',
        tools_config_json: '{}',
        has_overrides: false,
        skills: [],
        discovery_warnings: [],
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
        ],
      }),
    );
    spies.push(recheckSpy);
    const listToolsSpy = spyOn(api, 'canvasListMCPTools').mockReturnValue(
      okAsync([
        {
          name: 'issue_ready',
          description: 'List unblocked issues',
          read_only: true,
          resource_uri: 'ui://fabrik/ready',
          input_schema: {},
        },
      ]),
    );
    spies.push(listToolsSpy);
    spies.push(spyOn(api, 'getMCPHostStatus').mockReturnValue(okAsync([])));

    const dispose = render(() => <McpServersCard repoPath={'C:\\repo'} />, container);
    await flushTicks();

    expect(container.textContent).toContain('malformed repo .mcp.json skipped');
    expect(container.textContent).toContain('fabrik');
    expect(container.textContent).toContain('connected');
    expect(container.textContent).toContain('local-db');
    expect(container.textContent).toContain('repo-local');
    expect(container.textContent).toContain('untrusted');

    const inspectBtn = container.querySelector(
      'button[aria-label="Inspect tools for fabrik"]',
    ) as HTMLButtonElement | null;
    expect(inspectBtn).not.toBeNull();
    inspectBtn?.click();
    await flushTicks();

    expect(listToolsSpy).toHaveBeenCalledWith('C:\\repo', 'fabrik');
    expect(container.textContent).toContain('issue_ready');
    expect(container.textContent).toContain('UI');
    expect(container.textContent).toContain('read');

    const recheckBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Recheck all'),
    );
    expect(recheckBtn).toBeDefined();
    recheckBtn?.click();
    await flushTicks();

    expect(recheckSpy).toHaveBeenCalledWith('', 'C:\\repo', '');
    expect(container.textContent).not.toContain('malformed repo .mcp.json skipped');

    dispose();
  });

  test('renders IDE host registration statuses and registers selected hosts', async () => {
    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockReturnValue(
        okAsync({
          session_id: '',
          tools_config_json: '{}',
          has_overrides: false,
          skills: [],
          mcp: [],
        }),
      ),
    );
    spies.push(
      spyOn(api, 'getMCPHostStatus').mockReturnValue(
        okAsync([
          {
            app: 'cursor',
            label: 'Cursor',
            config_path: 'C:\\Users\\demo\\.cursor\\mcp.json',
            registered: true,
            command: 'fabrik',
            scope: 'global + repo',
          },
          {
            app: 'opencode',
            label: 'OpenCode',
            config_path: 'C:\\repo\\opencode.json',
            registered: false,
            scope: 'repo',
          },
        ]),
      ),
    );
    const regSpy = spyOn(api, 'registerFabrikMCP').mockReturnValue(
      okAsync([
        {
          app: 'cursor',
          label: 'Cursor',
          config_path: 'C:\\Users\\demo\\.cursor\\mcp.json',
          registered: true,
          command: 'fabrik',
          scope: 'global + repo',
        },
        {
          app: 'opencode',
          label: 'OpenCode',
          config_path: 'C:\\repo\\opencode.json',
          registered: true,
          command: 'fabrik mcp',
          scope: 'repo',
        },
      ]),
    );
    spies.push(regSpy);

    const dispose = render(() => <McpServersCard repoPath={'C:\\repo'} />, container);
    await flushTicks();

    expect(container.textContent).toContain('Cursor');
    expect(container.textContent).toContain('OpenCode');
    expect(container.textContent).toContain('Not registered');

    const regBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Register fabrik MCP'),
    );
    expect(regBtn).toBeDefined();
    regBtn?.click();
    await flushTicks();

    expect(regSpy).toHaveBeenCalledWith(['opencode'], 'C:\\repo');
    expect(container.textContent).not.toContain('Not registered');

    dispose();
  });

  test('treats t3code as repo-scoped alongside opencode when no repoPath is active', async () => {
    spies.push(
      spyOn(api, 'canvasChatGetSessionTools').mockReturnValue(
        okAsync({
          session_id: '',
          tools_config_json: '{}',
          has_overrides: false,
          skills: [],
          mcp: [],
        }),
      ),
    );
    spies.push(
      spyOn(api, 'getMCPHostStatus').mockReturnValue(
        okAsync([
          {
            app: 'cursor',
            label: 'Cursor',
            config_path: 'C:\\Users\\demo\\.cursor\\mcp.json',
            registered: false,
            scope: 'user',
          },
          {
            app: 't3code',
            label: 'T3 Code',
            config_path: '.mcp.json',
            registered: false,
            scope: 'repo',
          },
          {
            app: 'opencode',
            label: 'OpenCode',
            config_path: 'opencode.json',
            registered: false,
            scope: 'repo',
          },
        ]),
      ),
    );

    const dispose = render(() => <McpServersCard repoPath="" />, container);
    await flushTicks();

    const checkboxes = [...container.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')];
    expect(checkboxes).toHaveLength(3);
    // Cursor (user) is preselected and enabled; T3 Code and OpenCode (repo) are disabled without repoPath.
    expect(checkboxes[0]?.checked).toBe(true);
    expect(checkboxes[0]?.disabled).toBe(false);
    expect(checkboxes[1]?.checked).toBe(false);
    expect(checkboxes[1]?.disabled).toBe(true);
    expect(checkboxes[2]?.checked).toBe(false);
    expect(checkboxes[2]?.disabled).toBe(true);

    dispose();
  });
});
