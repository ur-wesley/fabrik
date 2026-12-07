import type { CanvasProviderAuthStatus } from '../../../types/canvas';

export const MOCK_PROVIDER_VERSIONS_STATE = [
  {
    provider: 'opencode',
    binary: 'opencode',
    resolved_path: 'opencode',
    installed: true,
    installed_version: '2.4.1',
    installed_raw: 'opencode v2.4.1',
    latest_version: '2.4.2',
    update_available: true,
    status: 'update_available',
    install_source: 'Bun',
    install_method: 'Bun (opencode upgrade --method bun)',
    manual_command: 'opencode upgrade --method bun',
    can_install: false,
    can_update: true,
    checked_at: new Date().toISOString(),
  },
  {
    provider: 'cursor',
    binary: 'cursor-agent',
    resolved_path: 'cursor-agent',
    installed: true,
    installed_version: '2026.11.22-e9042b2',
    installed_raw: '2026.11.22-e9042b2',
    latest_version: '2026.11.22-e9042b2',
    update_available: false,
    status: 'up_to_date',
    install_source: 'Official CLI',
    install_method: 'cursor-agent update',
    manual_command: 'cursor-agent update',
    can_install: false,
    can_update: true,
    checked_at: new Date().toISOString(),
  },
  {
    provider: 'antigravity',
    binary: 'agy',
    resolved_path: '',
    installed: false,
    installed_version: '',
    installed_raw: '',
    latest_version: '1.5.18',
    update_available: false,
    status: 'not_installed',
    install_source: 'Official installer',
    install_method: 'Official install script',
    manual_command: 'curl -fsSL https://antigravity.google/cli/install.sh | bash',
    can_install: true,
    can_update: false,
    checked_at: new Date().toISOString(),
  },
  {
    provider: 'claude',
    binary: 'claude',
    resolved_path: 'claude',
    installed: true,
    installed_version: '2.1.63',
    installed_raw: '2.1.63 (Claude Code)',
    latest_version: '2.1.332',
    update_available: true,
    status: 'update_available',
    install_source: 'WinGet',
    install_method: 'WinGet (Anthropic.ClaudeCode)',
    manual_command:
      'winget upgrade --id Anthropic.ClaudeCode -e --accept-source-agreements --accept-package-agreements',
    can_install: false,
    can_update: true,
    checked_at: new Date().toISOString(),
  },
];

export const MOCK_PROVIDER_AUTH_STATE: CanvasProviderAuthStatus[] = [
  {
    provider: 'opencode',
    binary: 'opencode',
    installed: true,
    enabled: true,
    authenticated: true,
    account_label: 'OpenCode, GitHub Copilot',
    auth_method: 'oauth',
    auth_providers: ['OpenCode', 'GitHub Copilot'],
    can_login: true,
    can_logout: true,
    login_interactive: true,
    logout_interactive: true,
    checked_at: new Date().toISOString(),
  },
  {
    provider: 'cursor',
    binary: 'cursor-agent',
    installed: true,
    enabled: true,
    authenticated: true,
    account_label: 'dev@example.com',
    display_name: 'Dev',
    plan_tier: 'Pro',
    auth_method: 'token',
    can_login: true,
    can_logout: true,
    login_interactive: true,
    logout_interactive: false,
    checked_at: new Date().toISOString(),
  },
  {
    provider: 'antigravity',
    binary: 'agy',
    installed: false,
    enabled: true,
    authenticated: false,
    can_login: false,
    can_logout: false,
    login_interactive: false,
    logout_interactive: false,
    note: 'Not installed',
    checked_at: new Date().toISOString(),
  },
  {
    provider: 'claude',
    binary: 'claude',
    installed: true,
    enabled: true,
    authenticated: false,
    can_login: true,
    can_logout: true,
    login_interactive: true,
    logout_interactive: false,
    checked_at: new Date().toISOString(),
  },
  {
    provider: 'acp',
    binary: '',
    installed: false,
    enabled: false,
    authenticated: false,
    can_login: false,
    can_logout: false,
    login_interactive: false,
    logout_interactive: false,
    note: 'Generic ACP agents manage their own credentials via environment variables.',
    checked_at: new Date().toISOString(),
  },
];

export function runMockProviderAction(provider: string) {
  const idx = MOCK_PROVIDER_VERSIONS_STATE.findIndex((item) => item.provider === provider);
  const current = idx >= 0 ? MOCK_PROVIDER_VERSIONS_STATE[idx] : undefined;
  if (current === undefined) {
    return {
      provider,
      action: 'install',
      success: false,
      error: `unknown provider ${provider}`,
      status: {
        provider,
        binary: provider,
        installed: false,
        update_available: false,
        status: 'unknown',
        can_install: false,
        can_update: false,
        checked_at: new Date().toISOString(),
      },
    };
  }
  const action = current.installed ? 'update' : 'install';
  const prev = current.installed_version;
  const next = {
    ...current,
    resolved_path: current.resolved_path || current.binary,
    installed: true,
    installed_version: current.latest_version || current.installed_version || '1.0.0',
    installed_raw: current.latest_version || current.installed_raw || '1.0.0',
    update_available: false,
    status: 'up_to_date',
    can_install: false,
    can_update: true,
    checked_at: new Date().toISOString(),
  };
  MOCK_PROVIDER_VERSIONS_STATE[idx] = next;
  return {
    provider,
    action,
    success: true,
    previous_version: prev,
    current_version: next.installed_version,
    output: `Mock ${action} ${provider} -> ${next.installed_version}`,
    status: next,
  };
}

export function mockSessionToolsResponse(sessionID: string) {
  return {
    session_id: sessionID,
    skills: [
      {
        id: 'tdd',
        title: 'TDD',
        description: 'Test-driven implementation guardrail.',
        source: 'embedded',
        scope: 'fabrik',
        default_enabled: false,
        enabled: false,
        overridden: false,
      },
      {
        id: 'solidjs-ui',
        title: 'SolidJS UI',
        description: 'Workspace UI standards.',
        source: '.agents/skills/solidjs-ui',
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
    ],
    has_overrides: false,
  };
}

export const mcpMockHandlers = {
  CanvasDiscoverMCPConnectors() {
    return [
      {
        name: 'fabrik',
        transport: 'stdio',
        source: 'fabrik',
        command: ['fabrik', 'mcp'],
        enabled: true,
      },
      {
        name: 'dokploy-mcp',
        transport: 'http',
        source: 'antigravity',
        url: 'https://dokploy.example/mcp',
        enabled: true,
      },
    ];
  },
  CanvasListMCPTools(_repoPath: string, serverName: string) {
    if (serverName === 'dokploy-mcp') {
      return [
        {
          name: 'application-readLogs',
          title: 'Read Application Logs',
          description: 'Fetch recent runtime logs for an application',
          input_schema: { type: 'object', properties: { applicationId: { type: 'string' } } },
          resource_uri: 'ui://dokploy/logs.html',
          read_only: true,
          destructive: false,
        },
        {
          name: 'application-redeploy',
          title: 'Redeploy Application',
          description: 'Trigger a production deployment',
          input_schema: { type: 'object', properties: { applicationId: { type: 'string' } } },
          read_only: false,
          destructive: true,
        },
      ];
    }
    return [
      {
        name: 'issue_ready',
        title: 'Ready Issues',
        description: 'List unblocked issues in the repo store',
        input_schema: { type: 'object', properties: {} },
        read_only: true,
        destructive: false,
      },
    ];
  },
  CanvasCallMCPTool(_repoPath: string, serverName: string, toolName: string) {
    return {
      is_error: false,
      content: [{ type: 'text', text: `Mock result for ${serverName}/${toolName}` }],
      structured_content: { ok: true, server: serverName, tool: toolName },
    };
  },
  CanvasReadMCPResource(_repoPath: string, _serverName: string, uri: string) {
    return {
      uri,
      mime_type: 'text/html;profile=mcp-app',
      text: '<div>Mock MCP App resource preview</div>',
    };
  },
};
