import {
  BUILD_ORCHESTRATION_PRESETS,
  BUILD_ORCHESTRATORS,
  BUILD_SUBAGENTS,
  SUBAGENT_MODEL_TIER_PRESETS,
} from '../../lib/build-orchestration';
import { CALM_SOUND_PRESETS } from '../../lib/calm-sounds';
import { HOTKEY_DEFINITIONS, formatHotkeyLabel } from '../../lib/hotkey-format';
import { BUILTIN_SHORTCUT_GROUPS } from '../../lib/shortcuts';
import { ALERT_EVENT_META } from '../../stores/notification-prefs';
import {
  ACP_THINKING_OPTIONS,
  CANVAS_ACCESS_MODES,
  CANVAS_ACP_PROVIDERS,
  CANVAS_CHAT_AGENTS,
  acpProviderLabel,
  type CanvasACPDiscovery,
  type CanvasACPProvider,
  type CanvasConfigPublic,
} from '../../types/canvas';
import type { CLIStatus, RecentRepo } from '../../types/workspace';
import {
  DECISION_MODEL_OPTIONS,
  HOSTED_MODELS,
  type HostedDecisionModelKey,
} from './decision-models-meta';
import type { SectionId } from './settings-ui';

export interface SettingsSearchEntry {
  readonly id: string;
  readonly section: SectionId;
  readonly group: string;
  readonly label: string;
  readonly hint?: string;
  readonly keywords?: readonly string[];
  readonly providerTab?: CanvasACPProvider;
  readonly decisionTab?: HostedDecisionModelKey;
  readonly cliSection?: boolean;
}

export interface BuildSettingsCatalogInput {
  readonly config: CanvasConfigPublic;
  readonly discovery: readonly CanvasACPDiscovery[] | null;
  readonly cliStatus: CLIStatus | null;
  readonly openTabs: readonly string[];
  readonly recentRepos: readonly RecentRepo[];
  readonly hotkeyFormat?: (id: (typeof HOTKEY_DEFINITIONS)[number]['id']) => string;
}

type EntryRow = readonly [
  id: string,
  group: string,
  label: string,
  hint?: string,
  keywords?: readonly string[],
];

function mapRows(
  section: SectionId,
  rows: readonly EntryRow[],
  extra?: Partial<Pick<SettingsSearchEntry, 'providerTab' | 'decisionTab' | 'cliSection'>>,
): SettingsSearchEntry[] {
  return rows.map(([id, group, label, hint, keywords]) => ({
    section,
    id,
    group,
    label,
    hint,
    keywords,
    ...extra,
  }));
}

function buildWorkspaceEntries(input: BuildSettingsCatalogInput): SettingsSearchEntry[] {
  const staticRows: readonly EntryRow[] = [
    [
      'workspace:default-editor',
      'Default editor',
      'Open file links in',
      'Used when clicking file paths in chat and workbench views',
      ['auto', 'cursor', 'vscode', 'zed', 'windsurf', 'system', 'custom', 'external'],
    ],
    [
      'workspace:custom-command',
      'Default editor',
      'Custom command',
      '{path} {line} {col}',
      ['editor', 'goto'],
    ],
    [
      'workspace:path-display',
      'Path display',
      'Path separator style',
      'Viewing format across headers, pickers, and tabs; backend commands keep OS paths',
      ['unix', 'forward slash', 'native', 'windows', 'backslash'],
    ],
  ];
  const tabRows: EntryRow[] = input.openTabs.map((tab) => [
    `workspace:tab:${tab}`,
    'Open tabs',
    tab,
    undefined,
    ['open tab', 'repository'],
  ]);
  const recentRows: EntryRow[] = input.recentRepos.map((recent) => [
    `workspace:recent:${recent.path}`,
    'Recent repositories',
    recent.name,
    recent.path,
    ['recent', 'repo'],
  ]);
  return mapRows('workspace', [...staticRows, ...tabRows, ...recentRows]);
}

function buildCliEntries(cliStatus: CLIStatus | null): SettingsSearchEntry[] {
  const rows: EntryRow[] = [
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
      [cliStatus?.managed_install_path ?? '~/.fabrik/bin/fabrik'],
    ],
    [
      'cli:custom-override',
      'Binary Resolution',
      'Custom binary override',
      'Persisted in ~/.fabrik/gui-cli.json',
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
      'MCP stdio config',
      'For Cursor / Claude / Antigravity / OpenCode',
      ['mcpServers', 'fabrik'],
    ],
  ];
  for (const candidate of cliStatus?.attempted_paths ?? []) {
    rows.push([`cli:probe:${candidate}`, 'Attempted Probe Paths', candidate]);
  }
  return mapRows('cli', rows);
}

function buildProviderEntries(
  config: CanvasConfigPublic,
  discovery: readonly CanvasACPDiscovery[] | null,
): SettingsSearchEntry[] {
  const entries = mapRows('provider', [
    [
      'provider:default-provider',
      'Global defaults',
      'Default provider',
      'Provider used for new sessions',
      CANVAS_ACP_PROVIDERS.map((id) => acpProviderLabel(id)),
    ],
    [
      'provider:default-agent',
      'Global defaults',
      'Default agent',
      'Initial agent selected when starting a new thread',
      CANVAS_CHAT_AGENTS.flatMap((a) => [a.label, a.desc]),
    ],
    [
      'provider:default-access',
      'Global defaults',
      'Default directory access',
      'Filesystem and shell permission preset for new chat threads',
      CANVAS_ACCESS_MODES.map((m) => m.label),
    ],
    ['provider:timeout', 'Global defaults', 'Agent timeout', 'Per-session ACP timeout in seconds'],
  ]);

  for (const provider of CANVAS_ACP_PROVIDERS) {
    const title = acpProviderLabel(provider);
    const disc = discovery?.find((d) => d.provider === provider) ?? null;
    const provCfg = config.acp?.providers?.[provider];
    const modelTerms = [
      ...(disc?.available_models ?? []).flatMap((m) => [m.id, m.label]),
      ...(provCfg?.enabled_models ?? []),
      ...(provCfg?.disabled_models ?? []),
      provCfg?.default_model ?? '',
    ].filter((s) => s !== '');

    entries.push(
      ...mapRows(
        'provider',
        [
          [
            `provider:${provider}:version`,
            `${title} Version & Installation`,
            'Version & Installation',
            'Installed version, Latest release, Install CLI, Update CLI',
            [title, provider, 'version', 'update', 'upgrade', 'install', 'latest', 'check updates'],
          ],
          [
            `provider:${provider}:enabled`,
            title,
            'Provider enabled',
            'Turn this ACP backend on or off',
            [title, provider],
          ],
          [
            `provider:${provider}:default-model`,
            title,
            'Default model',
            'Model used when none is picked',
            [title, provider],
          ],
          [
            `provider:${provider}:auto-titles`,
            title,
            'Auto-titles',
            'Current session model heuristic LLM title',
            [title, provider, 'title'],
          ],
          [
            `provider:${provider}:thinking`,
            title,
            'Thinking level',
            'Reasoning depth for new sessions',
            [title, provider, ...ACP_THINKING_OPTIONS.map((o) => o.label)],
          ],
          [
            `provider:${provider}:models`,
            `${title} Models`,
            `${title} models`,
            'Filter models, Enabled only, Enable all, Disable all',
            [title, provider, ...modelTerms],
          ],
        ],
        { providerTab: provider },
      ),
      ...mapRows(
        'provider',
        [
          [
            `provider:${provider}:cli`,
            `${title} CLI & Environment`,
            'CLI & Environment',
            'Binary path, Extra CLI args, Environment variables (KEY=VALUE)',
            [title, provider, provCfg?.binary_path ?? ''],
          ],
        ],
        { providerTab: provider, cliSection: true },
      ),
    );
  }
  return entries;
}

function buildOrchestrationAndDecisionEntries(): SettingsSearchEntry[] {
  const orch = mapRows('orchestration', [
    [
      'orchestration:default-orchestrator',
      'Build Orchestration',
      'Default build orchestrator',
      'Coordinator used for new Tracker, Graph subtree, and Tasks build jobs',
      BUILD_ORCHESTRATORS.flatMap((o) => [o.label, o.scope, o.desc]),
    ],
    [
      'orchestration:subagents',
      'Build Orchestration',
      'Default usable subagents',
      'Allowed subagents and presets',
      [
        ...BUILD_ORCHESTRATION_PRESETS.flatMap((p) => [p.label, p.desc]),
        ...BUILD_SUBAGENTS.flatMap((s) => [s.label, s.capability, s.desc]),
      ],
    ],
    [
      'orchestration:fast-model',
      'Build Orchestration',
      'Fast subagent model',
      'Optional model override for fast-tier scouts (explore, researcher, planner)',
    ],
    [
      'orchestration:per-subagent',
      'Build Orchestration',
      'Per-subagent model defaults',
      'Route heavy orchestration/coding to flagship models and scouting to lighter models',
      [
        ...SUBAGENT_MODEL_TIER_PRESETS.flatMap((p) => [p.label, p.desc]),
        ...BUILD_SUBAGENTS.map((s) => s.label),
      ],
    ],
    [
      'orchestration:max-retries',
      'Build Orchestration',
      'Max wave retries',
      'Maximum builder retry hops when tester reports failures (default 2)',
      ['fail fast', 'retry'],
    ],
  ]);

  const dec = mapRows('decision', [
    [
      'decision:default-model',
      'Decision Models & Rubric',
      'Default decision model',
      'Used for D01 Type-1/Type-2 classification and trade-off scoring',
      DECISION_MODEL_OPTIONS.map((o) => o.label),
    ],
    [
      'decision:auto-fallback',
      'Decision Models & Rubric',
      'Auto-fallback to local',
      'Use local graph/heuristic classifier when hosted model is unkeyed or fails',
    ],
    [
      'decision:auto-score',
      'Decision Models & Rubric',
      'Auto-score matrix options',
      'Suggest 1..5 trade-off scores for candidate branches using hosted decision model',
      ['rubric'],
    ],
  ]);

  for (const meta of HOSTED_MODELS) {
    dec.push(
      ...mapRows(
        'decision',
        [
          [
            `decision:${meta.key}:enabled`,
            meta.title,
            `${meta.title} enabled`,
            'Allow classification, matrix scoring, and chat question recommendations',
            [meta.key, meta.title],
          ],
          [
            `decision:${meta.key}:api-key`,
            meta.title,
            'API key',
            `Env fallback ${meta.defaultEnv}`,
            [meta.key, meta.title, meta.defaultEnv],
          ],
          [
            `decision:${meta.key}:model-id`,
            meta.title,
            'Model ID',
            'Remote model identifier',
            [meta.key, meta.title, meta.defaultModelId],
          ],
          [
            `decision:${meta.key}:endpoint`,
            meta.title,
            'Endpoint',
            'Decision API base URL',
            [meta.key, meta.title, meta.defaultEndpoint],
          ],
          [
            `decision:${meta.key}:env`,
            meta.title,
            'Env variable fallback',
            'Environment variable checked if no stored key',
            [meta.key, meta.title, meta.defaultEnv],
          ],
          [
            `decision:${meta.key}:thresholds`,
            meta.title,
            'Thresholds & timeout',
            'Noul Type-1 threshold (0..1), confidence floor (0..1), timeout (ms)',
            [meta.key, meta.title],
          ],
        ],
        { decisionTab: meta.key },
      ),
    );
  }
  return [...orch, ...dec];
}

function buildNotificationAndShortcutEntries(
  hotkeyFormat?: (id: (typeof HOTKEY_DEFINITIONS)[number]['id']) => string,
): SettingsSearchEntry[] {
  const presetKeywords = CALM_SOUND_PRESETS.map((p) => p.label);
  const notifRows: EntryRow[] = [
    [
      'notifications:calm-sounds',
      'Channels',
      'Calm sounds',
      'Gentle Web Audio chimes with soft attack and decay — no harsh beeps',
    ],
    ['notifications:volume', 'Channels', 'Volume', 'Applies to all calm sound presets'],
    [
      'notifications:unfocused-sounds',
      'Channels',
      'Only play sounds when unfocused',
      'Skip audio cues while Fabrik is the active foreground window',
    ],
    [
      'notifications:desktop',
      'Channels',
      'Desktop notifications',
      'Native OS banners when Fabrik needs input or finishes background work',
    ],
    [
      'notifications:unfocused-os',
      'Channels',
      'Only notify when unfocused',
      'Recommended: avoid redundant OS banners while actively viewing Fabrik',
    ],
    ...ALERT_EVENT_META.map((meta): EntryRow => [
      `notifications:event:${meta.kind}`,
      'Events & Calm Sounds',
      meta.label,
      meta.hint,
      ['sound', 'os', ...presetKeywords],
    ]),
  ];

  const shortcutRows: EntryRow[] = [
    ...HOTKEY_DEFINITIONS.map((def): EntryRow => {
      const formatted = hotkeyFormat ? hotkeyFormat(def.id) : formatHotkeyLabel(def.defaultBinding);
      return [
        `shortcuts:custom:${def.id}`,
        def.group,
        def.label,
        formatted,
        [def.id, def.defaultBinding],
      ];
    }),
    ...BUILTIN_SHORTCUT_GROUPS.flatMap((group) =>
      group.entries.map((entry): EntryRow => [
        `shortcuts:builtin:${group.title}:${entry.action}`,
        `Built-in Reference · ${group.title}`,
        entry.action,
        entry.keys,
      ]),
    ),
  ];

  return [...mapRows('notifications', notifRows), ...mapRows('shortcuts', shortcutRows)];
}

export function buildSettingsSearchCatalog(
  input: BuildSettingsCatalogInput,
): readonly SettingsSearchEntry[] {
  return [
    ...buildWorkspaceEntries(input),
    ...buildCliEntries(input.cliStatus),
    ...buildProviderEntries(input.config, input.discovery),
    ...buildOrchestrationAndDecisionEntries(),
    ...buildNotificationAndShortcutEntries(input.hotkeyFormat),
  ];
}
