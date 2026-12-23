import type { CLIStatus } from '../../types/workspace';

export type SettingsEntryRow = readonly [
  id: string,
  group: string,
  label: string,
  hint?: string,
  keywords?: readonly string[],
];

export function buildCliSearchRows(cliStatus: CLIStatus | null): SettingsEntryRow[] {
  const rows: SettingsEntryRow[] = [
    [
      'cli:status',
      'Status',
      'CLI status',
      cliStatus?.error || 'Probed against GUI version',
      ['re-check', 'install', 'update'],
    ],
    [
      'cli:gui-version',
      'Status',
      'GUI version',
      'Embedded desktop release version',
      [cliStatus?.gui_version ?? ''],
    ],
    [
      'cli:cli-version',
      'Status',
      'CLI version',
      'Output from `fabrik version`',
      [cliStatus?.cli_version ?? ''],
    ],
    ['cli:mcp', 'Status', 'MCP server (`fabrik mcp`)', 'Stdio MCP router for coding agents'],
    ['cli:snapshot', 'Status', 'Code graph snapshot', 'Required for GUI graph exploration'],
    [
      'cli:resolved-binary',
      'Binary Resolution',
      'Resolved binary',
      cliStatus?.resolved_path || 'not found',
      ['path', cliStatus?.source ?? ''],
    ],
    [
      'cli:managed-target',
      'Binary Resolution',
      'Managed install target',
      'Used by one-click GUI installer/updater',
      [cliStatus?.managed_install_path ?? 'AppData/io.w4y.fabrik/bin/fabrik'],
    ],
    [
      'cli:custom-override',
      'Binary Resolution',
      'Custom binary override',
      'Persisted in AppData/io.w4y.fabrik/gui-cli.json',
      ['locate binary', cliStatus?.custom_path ?? ''],
    ],
    [
      'cli:install-npm',
      'Standalone CLI + MCP Install',
      'npm (CLI + MCP)',
      'Global prebuilt binary via npm',
      ['npm i -g @ur-wesley/fabrik'],
    ],
    [
      'cli:install-bun',
      'Standalone CLI + MCP Install',
      'Bun (CLI + MCP)',
      'Global prebuilt binary via bun',
      ['bun add -g @ur-wesley/fabrik'],
    ],
    [
      'cli:install-go',
      'Standalone CLI + MCP Install',
      'Go install',
      'Compile pure-Go CLI from source',
      ['go install github.com/ur-wesley/fabrik/cli/cmd/fabrik@latest'],
    ],
    [
      'cli:install-mcp-config',
      'Standalone CLI + MCP Install',
      'MCP stdio config (mcpServers)',
      'For Grok Build (Cursor) / Claude / Antigravity / Gemini / Pi',
      ['mcpServers', 'fabrik'],
    ],
    [
      'cli:install-mcp-opencode',
      'Standalone CLI + MCP Install',
      'MCP config (OpenCode)',
      'For opencode.json',
      ['mcp', 'opencode', 'local', 'fabrik'],
    ],
    [
      'cli:t3-mcp-wiring',
      'T3 Code & Fabrik MCP Wiring',
      'T3 MCP wiring',
      'Inspect and wire Fabrik MCP into .mcp.json, opencode.json, .cursor/mcp.json, and user configs',
      [
        't3',
        't3code',
        't3 mcp',
        't3 mcp wiring',
        'wire repo mcp',
        '.mcp.json',
        'opencode.json',
        '.cursor/mcp.json',
        'claude.json',
      ],
    ],
    [
      'cli:t3-mcp-live',
      'T3 Code & Fabrik MCP Wiring',
      'Live T3 Engine MCP Servers',
      'Live agent MCP servers, MCP gateway, and startup failures reported by T3 Code',
      ['t3', 'mcp gateway', 'gateway', 'startup failures', 'live in t3', 'agent servers'],
    ],
    [
      'cli:mcp-servers',
      'Discovered MCP Servers',
      'Discovered MCP Servers',
      'Configured stdio & HTTP connectors across hosts and repo configs',
      ['mcp', 'tools', 'recheck', 'repo-local', 'probe', 'warnings'],
    ],
    [
      'cli:mcp-hosts',
      'IDE & Harness MCP Registration',
      'IDE & Harness MCP Registration',
      'Register fabrik mcp in Grok Build (Cursor), OpenCode, Pi, Antigravity, Gemini & DeepSeek',
      ['cursor', 'opencode', 'pi', 'antigravity', 'gemini', 'deepseek', 'register'],
    ],
    [
      'cli:rtk-status',
      'RTK (Token Compression)',
      'RTK binary status',
      'Bundled/managed Rust Token Killer CLI proxy',
      ['rtk', 'token', 'compression', 'install', 'update'],
    ],
    [
      'cli:rtk-enabled',
      'RTK (Token Compression)',
      'Enable RTK for terminals & ACP agents',
      'Inject bundled or managed rtk into PATH for spawned shells and agents',
      ['rtk', 'path', 'terminal', 'acp'],
    ],
    [
      'cli:rtk-rewrite',
      'RTK (Token Compression)',
      'Auto-rewrite workflow shell & gate commands',
      'Compress workflow gate and CLI outputs via rtk rewrite',
      ['rtk', 'rewrite', 'workflow', 'gate'],
    ],
    [
      'cli:rtk-gain',
      'RTK (Token Compression)',
      'Token savings (`rtk gain`)',
      'Measured command output compression savings',
      ['rtk', 'gain', 'savings', 'tokens'],
    ],
  ];
  for (const candidate of cliStatus?.attempted_paths ?? []) {
    rows.push([`cli:probe:${candidate}`, 'Attempted Probe Paths', candidate]);
  }
  return rows;
}
