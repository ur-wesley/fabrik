import { boolArg, rawStrArg, strArg } from './helpers';
import { GATE_ORDER, type GateVerdict } from '../../../features/chats/build-flow/flow-gates';

function mockProviderDefaults() {
  const emptyStrings: string[] = [];
  return {
    thinking_enabled: true,
    thinking_level: 'auto',
    title_enabled: true,
    title_model: '',
    model_access: 'all',
    disabled_models: [...emptyStrings],
    enabled_models: [...emptyStrings],
    extra_args: [...emptyStrings],
    env: {},
  };
}

const MOCK_CONFIG = () => ({
  acp: {
    default_provider: 'opencode',
    timeout_seconds: 120,
    providers: {
      opencode: {
        enabled: true,
        binary_path: 'opencode',
        default_model: 'mock-default',
        ...mockProviderDefaults(),
      },
      cursor: {
        enabled: true,
        binary_path: 'cursor-agent',
        default_model: 'mock-default',
        ...mockProviderDefaults(),
      },
      claude: {
        enabled: true,
        binary_path: 'claude',
        default_model: 'sonnet',
        ...mockProviderDefaults(),
      },
    },
  },
  build: {
    default_orchestrator: 'orchestrator',
    default_subagents: ['explore', 'builder', 'tester', 'reviewer'],
    fast_subagent_model: '',
    subagent_models: {},
    max_retries: 2,
  },
  decision: {
    default_model: 'local',
    auto_fallback_to_local: true,
    models: {
      local: {
        enabled: true,
        model_id: '',
        endpoint: '',
        api_key_env: '',
        api_key_set: false,
        noul_type1_threshold: 0.65,
        confidence_floor: 0.7,
        timeout_ms: 15000,
      },
      jev: {
        enabled: true,
        model_id: 'jev-latest',
        endpoint: 'https://api.typesafe.ai/v1/systemone',
        api_key_env: 'TYPESAFE_API_KEY',
        api_key_set: false,
        noul_type1_threshold: 0.65,
        confidence_floor: 0.7,
        timeout_ms: 15000,
      },
      'gemini-decision-1': {
        enabled: true,
        model_id: 'gemini-decision-1',
        endpoint: 'https://generativelanguage.googleapis.com/v1beta/decisions',
        api_key_env: 'GEMINI_API_KEY',
        api_key_set: false,
        noul_type1_threshold: 0.65,
        confidence_floor: 0.7,
        timeout_ms: 20000,
      },
    },
  },
  classifier: {
    fast_path_confidence_threshold: 70,
    require_working_backwards_for_type1: true,
    graph_communities_threshold: 3,
    graph_impacted_threshold: 25,
    type1_keywords: ['schema', 'migrat'],
    type2_keywords: ['layout', 'ui'],
    migration_path_patterns: ['migrat', '.sql'],
  },
  rubric: {
    default_criteria: [
      { name: 'Simplicity / KISS', weight: 1 },
      { name: 'Blast Radius & Coupling', weight: 1 },
    ],
    score_scale_min: 1,
    score_scale_max: 5,
    auto_score_options_with_model: true,
  },
});

const MOCK_CODEX = {
  reasoning_mode: 'variant',
  family: 'mock-codex',
  family_label: 'Mock Codex',
};

const MOCK_MODELS = [
  { id: 'mock-default', label: 'Mock Default' },
  { id: 'mock-reasoner', label: 'Mock Reasoner' },
  // effort mode: levels come from a separate thinking setting
  {
    id: 'mock-opus',
    label: 'Mock Opus',
    reasoning_mode: 'effort',
    reasoning_levels: ['low', 'medium', 'high', 'max'],
  },
  {
    id: 'mock-sonnet',
    label: 'Mock Sonnet',
    reasoning_mode: 'effort',
    reasoning_levels: ['minimal', 'low', 'medium', 'high', 'xhigh', 'max'],
  },
  // variant mode: one family, one picker row with a level control
  { ...MOCK_CODEX, id: 'mock-codex-low', label: 'Mock Codex Low', reasoning: 'low' },
  { ...MOCK_CODEX, id: 'mock-codex', label: 'Mock Codex', reasoning: 'default' },
  { ...MOCK_CODEX, id: 'mock-codex-high', label: 'Mock Codex High', reasoning: 'high' },
  { ...MOCK_CODEX, id: 'mock-codex-xhigh', label: 'Mock Codex Xhigh', reasoning: 'xhigh' },
  // no reasoning control
  { id: 'mock-fast', label: 'Mock Fast', reasoning_mode: 'none' },
];

function mockSessionFields(overrides: {
  readonly id: string;
  readonly provider?: string;
  readonly model?: string;
  readonly scope_json?: string;
  readonly title?: string;
  readonly thinking_level?: string;
  readonly agent?: string;
  readonly access_mode?: string;
  readonly archived_at?: string;
}) {
  const now = new Date().toISOString();
  return {
    id: overrides.id,
    board_id: 'cb-mock',
    provider: overrides.provider ?? 'opencode',
    model: overrides.model ?? 'mock-default',
    scope_json: overrides.scope_json ?? '{}',
    provider_session_id: '',
    thinking_level: overrides.thinking_level,
    agent: overrides.agent ?? 'canvas',
    access_mode: overrides.access_mode ?? 'full',
    archived_at: overrides.archived_at ?? '',
    title: overrides.title ?? '',
    tokens_in: 0,
    tokens_out: 0,
    created_at: now,
    last_message_at: now,
    message_count: 0,
  };
}

const mockChatSend = (args: readonly unknown[]) => {
  const sessionID = strArg(args, 0, 'cas-mock');
  const message = rawStrArg(args, 1);
  return {
    session: mockSessionFields({ id: sessionID }),
    events: [{ reply: `mock reply to: ${message}` }],
    replies: [`mock reply to: ${message}`],
  };
};

const mockProviderVersionsState = [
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

function runMockProviderAction(provider: string) {
  const idx = mockProviderVersionsState.findIndex((item) => item.provider === provider);
  const current = idx >= 0 ? mockProviderVersionsState[idx] : undefined;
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
  mockProviderVersionsState[idx] = next;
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

export const CANVAS_CHAT_MOCK_HANDLERS = {
  CanvasChatSetThinking: (args: readonly unknown[]) => {
    const level = rawStrArg(args, 1);
    return mockSessionFields({
      id: strArg(args, 0, 'cas-mock'),
      thinking_level: level === '' ? undefined : level,
    });
  },
  CanvasChatSetAgent: (args: readonly unknown[]) =>
    mockSessionFields({
      id: strArg(args, 0, 'cas-mock'),
      agent: strArg(args, 1, 'canvas'),
    }),
  CanvasChatSetAccessMode: (args: readonly unknown[]) =>
    mockSessionFields({
      id: strArg(args, 0, 'cas-mock'),
      access_mode: strArg(args, 1, 'full'),
    }),
  CanvasChatArchive: (args: readonly unknown[]) =>
    mockSessionFields({
      id: strArg(args, 0, 'cas-mock'),
      archived_at: boolArg(args, 1) ? new Date().toISOString() : '',
    }),
  CanvasChatRename: (args: readonly unknown[]) =>
    mockSessionFields({
      id: strArg(args, 0, 'cas-mock'),
      title: rawStrArg(args, 1),
    }),
  CanvasChatGenerateTitle: () => '',
  CanvasChatSetScope: (args: readonly unknown[]) =>
    mockSessionFields({
      id: rawStrArg(args, 0),
      scope_json: strArg(args, 1, '{}'),
      title: 'Mock Thread',
    }),
  CanvasChatGetFlow: () => '{}',
  CanvasChatSetFlow: (args: readonly unknown[]) => strArg(args, 1, '{}'),
  CanvasACPUsage: () => ({
    checked_at: new Date().toISOString(),
    providers: [
      {
        provider: 'opencode',
        enabled: true,
        is_default: true,
        installed: true,
        authenticated: true,
        account_label: 'OpenCode, GitHub Copilot',
        auth_providers: ['OpenCode', 'GitHub Copilot'],
        today_tokens_in: 12400,
        today_tokens_out: 3100,
        today_cost_usd: 0.18,
        week_tokens_in: 84200,
        week_tokens_out: 21500,
        week_cost_usd: 1.24,
        sessions_today: 4,
        sessions_week: 19,
        top_models: [
          {
            model: 'anthropic/claude-sonnet-4',
            tokens_in: 62000,
            tokens_out: 16500,
            cost_usd: 0.94,
            sessions: 14,
          },
        ],
        fabrik_chat_sessions: 3,
        fabrik_chat_tokens_in: 6200,
        fabrik_chat_tokens_out: 1800,
        fabrik_queue_jobs: 2,
        fabrik_queue_tokens_in: 4100,
        fabrik_queue_tokens_out: 950,
      },
      {
        provider: 'cursor',
        enabled: true,
        is_default: false,
        installed: true,
        authenticated: true,
        account_label: 'dev@example.com',
        plan_tier: 'Pro',
        active_model: 'Composer 2.5',
        today_tokens_in: 0,
        today_tokens_out: 0,
        today_cost_usd: 0,
        week_tokens_in: 0,
        week_tokens_out: 0,
        week_cost_usd: 0,
        sessions_today: 0,
        sessions_week: 0,
        fabrik_chat_sessions: 1,
        fabrik_chat_tokens_in: 1800,
        fabrik_chat_tokens_out: 450,
        fabrik_queue_jobs: 0,
        fabrik_queue_tokens_in: 0,
        fabrik_queue_tokens_out: 0,
        plan_included_limit_cents: 40000,
        plan_included_used_cents: 6180,
        plan_included_remaining_cents: 33820,
        plan_total_percent_used: 15.45,
        plan_auto_percent_used: 8,
        plan_api_percent_used: 7.45,
        on_demand_limit_cents: 10000,
        on_demand_remaining_cents: 10000,
        billing_cycle_end: new Date(Date.now() + 7 * 24 * 60 * 60 * 1000).toISOString(),
        plan_display_message: "You've used 15% of your included usage",
      },
      {
        provider: 'claude',
        enabled: true,
        is_default: false,
        installed: true,
        authenticated: true,
        account_label: 'Claude Code (oauth)',
        plan_tier: 'Max',
        active_model: 'sonnet',
        today_tokens_in: 0,
        today_tokens_out: 0,
        today_cost_usd: 0,
        week_tokens_in: 0,
        week_tokens_out: 0,
        week_cost_usd: 0,
        sessions_today: 0,
        sessions_week: 0,
        fabrik_chat_sessions: 1,
        fabrik_chat_tokens_in: 2400,
        fabrik_chat_tokens_out: 620,
        fabrik_queue_jobs: 0,
        fabrik_queue_tokens_in: 0,
        fabrik_queue_tokens_out: 0,
      },
    ],
    quota_providers: [
      {
        id: 'copilot',
        name: 'GitHub Copilot',
        supported: true,
        windows: [{ label: 'Premium requests', percent_left: 72 }],
      },
      {
        id: 'cursor',
        name: 'Cursor',
        supported: true,
        windows: [{ label: 'Included usage', percent_left: 85 }],
      },
    ],
  }),
  CanvasACPDiscovery: () =>
    mockProviderVersionsState.map((item) => ({
      provider: item.provider,
      binary: item.binary,
      installed: item.installed,
      version: item.installed_raw || item.installed_version,
      models_count: 2,
      total_models_count: 2,
      fallback: !item.installed,
      enabled: true,
      is_default: item.provider === 'opencode',
      default_model: item.provider === 'claude' ? 'sonnet' : 'mock-default',
      thinking_enabled: true,
      thinking_level: 'auto',
      model_access: 'all',
      available_models: [...MOCK_MODELS],
    })),
  CanvasCheckProviderVersions: (_args: readonly unknown[]) =>
    mockProviderVersionsState.map((item) => ({ ...item, checked_at: new Date().toISOString() })),
  CanvasInstallOrUpdateProvider: (args: readonly unknown[]) =>
    runMockProviderAction(strArg(args, 0, 'opencode')),
  CanvasUpdateAllProviders: () =>
    mockProviderVersionsState
      .filter((item) => item.installed && item.update_available)
      .map((item) => runMockProviderAction(item.provider)),
  CanvasGetConfig: MOCK_CONFIG,
  CanvasResetConfig: MOCK_CONFIG,
  CanvasSaveConfig: () => MOCK_CONFIG(),
  CanvasTestDecisionModel: (args: readonly unknown[]) => ({
    model_key: strArg(args, 0, 'local'),
    ok: true,
    latency_ms: 12,
    message: 'mock ok',
  }),
  CanvasListModels: () => [...MOCK_MODELS],
  CanvasChatStart: (args: readonly unknown[]) =>
    mockSessionFields({
      id: `cas-mock${Math.floor(Math.random() * 1000)}`,
      provider: strArg(args, 1, 'opencode'),
      model: strArg(args, 2, 'mock-default'),
      scope_json: strArg(args, 3, '{}'),
    }),
  CanvasChatStartWithOptions: (args: readonly unknown[]) =>
    mockSessionFields({
      id: `cas-mock${Math.floor(Math.random() * 1000)}`,
      provider: strArg(args, 1, 'opencode'),
      model: strArg(args, 2, 'mock-default'),
      scope_json: strArg(args, 3, '{}'),
      agent: strArg(args, 4, 'canvas'),
      thinking_level: rawStrArg(args, 5) || undefined,
      access_mode: strArg(args, 6, 'full'),
    }),
  CanvasChatWarmup: () => undefined,
  CanvasChatSend: mockChatSend,
  CanvasChatSendStream: mockChatSend,
  CanvasChatHistory: () => [],
  CanvasListACPSessions: () => [],
  CanvasFlowEvaluateGate: (args: readonly unknown[]): GateVerdict => ({
    gate: GATE_ORDER.find((g) => g === args[0]) ?? 'shape',
    checks: [],
    verdict: 'ask',
    reversibility: '',
    confidence: 0,
    reasons: ['mock'],
    model: 'local',
  }),
};
