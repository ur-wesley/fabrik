/* oxlint-disable eslint/max-lines -- Settings search catalog owns the index rows for every settings section in one cohesive module. */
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
import { buildAboutSearchEntries } from './about-credits';
import {
  DECISION_MODEL_OPTIONS,
  HOSTED_MODELS,
  type HostedDecisionModelKey,
} from './decision-models-meta';
import { buildCliSearchRows, type SettingsEntryRow } from './settings-search-cli';
import { buildProjectSearchRows } from './settings-search-project';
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

type EntryRow = SettingsEntryRow;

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
      'workspace:theme',
      'Appearance',
      'Theme',
      'System follows the OS light or dark setting',
      ['appearance', 'color', 'colour', 'dark', 'light', 'system', 'night', 'day', 'mode'],
    ],
    [
      'workspace:accent',
      'Appearance',
      'Accent color',
      'Highlight color for buttons, focus rings, active tabs, and graph selection',
      [
        'appearance',
        'color',
        'colour',
        'hue',
        'swatch',
        'cobalt',
        'indigo',
        'emerald',
        'amber',
        'rose',
        'graphite',
        'monochrome',
      ],
    ],
    [
      'workspace:dither',
      'Appearance',
      'UI dither',
      'Apply a subtle full-viewport dither or grain texture across the interface',
      [
        'appearance',
        'bayer',
        'grain',
        'noise',
        'halftone',
        'texture',
        'retro',
        'stipple',
        'overlay',
      ],
    ],
    [
      'workspace:dither-strength',
      'Appearance',
      'Dither intensity',
      'Opacity strength of the active dither pattern',
      ['appearance', 'dither', 'strength', 'opacity', 'grain', 'bayer', 'halftone'],
    ],
    [
      'workspace:density',
      'Appearance',
      'UI density',
      'Adjust row heights, control sizing, and base text scale',
      ['appearance', 'scale', 'compact', 'default', 'comfortable', 'spacing', 'size'],
    ],
    [
      'workspace:reduce-transparency',
      'Appearance',
      'Reduce transparency',
      'Use solid opaque surfaces instead of frosted glass blur',
      ['appearance', 'opaque', 'solid', 'glass', 'blur', 'flat', 'performance'],
    ],
    [
      'workspace:reduce-motion',
      'Appearance',
      'Reduce motion',
      'Disable transitions, pop animations, and smooth scrolling',
      ['appearance', 'animation', 'transitions', 'accessibility', 'smooth scroll'],
    ],
    [
      'workspace:ligatures',
      'Appearance',
      'Font ligatures',
      'Combine punctuation pairs such as ->, =>, and != into ligatures',
      ['appearance', 'typography', 'code', 'symbols', 'arrows', 'calt'],
    ],
    [
      'workspace:composer-follow-up',
      'Composer',
      'Follow-up while running',
      'Queue waits for the active turn to finish; Steer injects into the live turn when supported. Hold the modifier key + Enter to invert for one message.',
      ['composer', 'queue', 'steer', 'follow-up', 'running', 'turn'],
    ],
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

function buildProjectEntries(): SettingsSearchEntry[] {
  return mapRows('project', buildProjectSearchRows());
}

function buildCliEntries(cliStatus: CLIStatus | null): SettingsSearchEntry[] {
  return mapRows('cli', buildCliSearchRows(cliStatus));
}

function buildUsageEntries(): SettingsSearchEntry[] {
  return mapRows('usage', [
    [
      'usage:range',
      'Time range',
      'Usage range',
      'Switch the usage insights window between 24 hours, 7, 30, and 90 days',
      ['24h', '7d', '30d', '90d', 'period'],
    ],
    [
      'usage:tokens',
      'Totals',
      'Tokens in and out',
      'Tokens in include cache reads; cache hit rate is cache reads over tokens in',
      ['cache', 'input', 'output', 'tokens'],
    ],
    [
      'usage:cost',
      'Totals',
      'Estimated cost',
      'Estimated at API rates, not the subscription bill',
      ['price', 'spend', 'usd', 'api rates'],
    ],
    [
      'usage:daily',
      'Daily tokens',
      'Daily tokens by provider',
      'Stacked per UTC day; history starts when this build first ran',
      ['chart', 'bars', 'table view'],
    ],
    [
      'usage:quota-history',
      'Quota history',
      'Quota history',
      'Percent used per quota window over the selected range',
      ['quota', 'window', 'limit', 'reset'],
    ],
    [
      'usage:quota-alerts',
      'Quota alerts',
      'Quota alerts',
      'Notify when a quota window drops to 20% or 5% left, and when a provider session expires',
      ['quota', 'warning', 'critical', 'expired', 'notification'],
    ],
    [
      'usage:models',
      'Models',
      'Models',
      'Tokens, cache hit rate, estimated cost, and events per provider and model',
      ['model', 'table'],
    ],
    [
      'usage:fabrik-share',
      'Fabrik share',
      'Chat and queue split',
      'Per provider share of tokens from chat threads and queued jobs',
      ['queue jobs', 'chat', 'share'],
    ],
  ]);
}

function buildProviderEntries(
  config: CanvasConfigPublic,
  discovery: readonly CanvasACPDiscovery[] | null,
): SettingsSearchEntry[] {
  const entries = mapRows('provider', [
    [
      'provider:t3-engine',
      'T3 Engine',
      'Engine status',
      'T3 Code runtime, T3 Home, custom T3 binary, MCP wiring, restart/reconnect and install/update',
      [
        't3',
        't3code',
        't3 code',
        't3 home',
        't3 binary',
        'base_dir',
        'binary_path',
        'attached',
        'managed',
        'reconnect',
        'engine',
        'chat engine',
        'mcp wiring',
        'restart',
        'install',
        'update',
      ],
    ],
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
    [
      'provider:idle-compaction',
      'Global defaults',
      'Idle thread compaction',
      'Compact long-lived thread context when you return or before prompt cache expires',
      ['idle', 'compaction', 'cache', 'context', 'tokens'],
    ],
    ['provider:timeout', 'Global defaults', 'Agent timeout', 'Per-session ACP timeout in seconds'],
    [
      'provider:failover',
      'Provider failover',
      'Automatic failover',
      'Continue a failed background CLI job or workflow step on the next chain target',
      ['failover', 'fallback', 'retry', 'background cli', 'workflow'],
    ],
  ]);

  const providerIds: CanvasACPProvider[] = [...CANVAS_ACP_PROVIDERS];
  const seenProviders = new Set<string>(CANVAS_ACP_PROVIDERS);
  for (const item of discovery ?? []) {
    if (!seenProviders.has(item.provider)) {
      seenProviders.add(item.provider);
      providerIds.push(item.provider);
    }
  }

  for (const provider of providerIds) {
    const title = acpProviderLabel(provider);
    const disc = discovery?.find((d) => d.provider === provider) ?? null;
    const provCfg = config.acp?.providers?.[provider];
    const modelTerms = [
      ...(disc?.available_models ?? []).flatMap((m) => [m.id, m.label]),
      ...(provCfg?.enabled_models ?? []),
      ...(provCfg?.disabled_models ?? []),
      provCfg?.default_model ?? '',
    ].filter((s) => s !== '');

    const claudeCompactionRows: EntryRow[] =
      provider === 'claude'
        ? [
            [
              `provider:${provider}:idle-compaction`,
              title,
              'Idle compaction',
              'Override the global idle compaction policy for this provider',
              [title, provider, 'idle', 'compaction', 'cache', 'context'],
            ],
            [
              `provider:${provider}:auto-compact-window`,
              title,
              'Auto-compact window',
              'Context-window budget in tokens for auto compaction (0 = provider default)',
              [
                title,
                provider,
                'auto compact',
                'window',
                'tokens',
                'CLAUDE_CODE_AUTO_COMPACT_WINDOW',
              ],
            ],
          ]
        : [];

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
            `provider:${provider}:auth`,
            `${title} Account & Authentication`,
            'Account & Authentication',
            'Signed-in account, Start login, Log out',
            [title, provider, 'account', 'authentication', 'signed in', 'login', 'logout'],
          ],
          [
            `provider:${provider}:auth-account`,
            title,
            'Signed-in account',
            'Active session email or connected integrations',
            [title, provider, 'account', 'signed in', 'session'],
          ],
          [
            `provider:${provider}:auth-login`,
            title,
            'Start login',
            'Interactive terminal login, Add account, Re-authenticate',
            [title, provider, 'login', 'authenticate', 'add account'],
          ],
          [
            `provider:${provider}:auth-logout`,
            title,
            'Log out',
            'Sign out via CLI or interactive logout session',
            [title, provider, 'logout', 'log out', 'sign out'],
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
            `provider:${provider}:quota-guard`,
            title,
            'Pause queue below quota',
            'Queued jobs wait for quota reset when a window drops below this level',
            [title, provider, 'quota', 'guard', 'queue', 'pause', 'limit'],
          ],
          ...claudeCompactionRows,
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

function buildEnvironmentAndMachineEntries(): SettingsSearchEntry[] {
  const environmentRows: EntryRow[] = [
    [
      'environments:list',
      'Environments',
      'Paired environments',
      'Remote Fabrik servers and this machine, with status and fingerprint',
      ['remote', 'server', 'switch', 'active'],
    ],
    [
      'environments:add',
      'Environments',
      'Add environment',
      'Paste a pair link from fabrik-server pair',
      ['pair', 'link', 'connect', 'name'],
    ],
    [
      'environments:forget',
      'Environments',
      'Forget environment',
      'Remove a stored server and revoke this device on it when reachable',
      ['re-pair', 'revoke', 'remove'],
    ],
  ];
  const machineRows: EntryRow[] = [
    [
      'this-machine:share',
      'Sharing',
      'Share this machine',
      'Lets paired Fabrik clients connect to this engine',
      ['serve', 'server', 'pair', 'enable'],
    ],
    [
      'this-machine:address',
      'Sharing',
      'Share address',
      'Address other devices connect to',
      ['bind', 'ip', 'lan', 'interface', 'port'],
    ],
    [
      'this-machine:folders',
      'Shared folders',
      'Shared folders',
      'Folders paired devices can open',
      ['roots', 'directory', 'path'],
    ],
    [
      'this-machine:terminal',
      'Sharing',
      'Terminal access',
      'Allow paired devices to open terminals on this machine',
      ['shell', 'remote terminal'],
    ],
    [
      'this-machine:pair',
      'Paired devices',
      'Pair a device',
      'Create a single-use pair code, link and QR code',
      ['qr', 'code', 'link', 'countdown'],
    ],
    [
      'this-machine:devices',
      'Paired devices',
      'Paired devices',
      'Devices that can connect to this machine, with last seen and revoke',
      ['revoke', 'last seen', 'ip'],
    ],
  ];
  return [...mapRows('environments', environmentRows), ...mapRows('this-machine', machineRows)];
}

export function buildSettingsSearchCatalog(
  input: BuildSettingsCatalogInput,
): readonly SettingsSearchEntry[] {
  return [
    ...buildWorkspaceEntries(input),
    ...buildProjectEntries(),
    ...buildEnvironmentAndMachineEntries(),
    ...buildCliEntries(input.cliStatus),
    ...buildProviderEntries(input.config, input.discovery),
    ...buildUsageEntries(),
    ...buildOrchestrationAndDecisionEntries(),
    ...buildNotificationAndShortcutEntries(input.hotkeyFormat),
    ...buildAboutSearchEntries(input.cliStatus),
  ];
}
