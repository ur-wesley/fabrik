/* oxlint-disable eslint/max-lines -- Canvas chat mocks cover discovery, sessions, turns, queue, artifacts and control-plane fixtures in one module. */
import { boolArg, rawStrArg, strArg } from './helpers';
import { buildMockRepoBinaryContent, buildMockRepoFileContent } from './mock-workspace-files';
import { CANVAS_CHAT_QUEUE_MOCK_HANDLERS } from './mock-canvas-chat-queue';
import { CANVAS_CHAT_TURNS_MOCK_HANDLERS } from './mock-canvas-chat-turns';
import {
  MOCK_PROVIDER_AUTH_STATE,
  MOCK_PROVIDER_VERSIONS_STATE,
  mockSessionToolsResponse,
  runMockProviderAction,
} from './mock-canvas-chat-tools';
import { GATE_ORDER, type GateVerdict } from '../../../features/chats/build-flow/flow-gates';
import type {
  CanvasDelegatedTask,
  CanvasStartDelegatedTaskInput,
  CanvasT3InstallResult,
  CanvasT3MCPWiringStatus,
  MCPConfigStatus,
  T3EngineStatusInfo,
  T3MCPReport,
  T3ServerSettings,
  T3ServerSettingsPatch,
} from '../../../types/canvas';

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
    idle_compaction: 'default',
    auto_compact_window: 0,
  };
}

const MOCK_CONFIG = () => ({
  acp: {
    default_provider: 'opencode',
    timeout_seconds: 600,
    failover_chain: [],
    auto_failover: true,
    max_auto_continue: 3,
    idle_compaction: 'on_return',
    background_compaction: true,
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
    subagent_pool: [],
    prefer_cross_provider: true,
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
      'gemini-decision-2': {
        enabled: true,
        model_id: 'gemini-decision-2',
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
  compression: { in_enabled: false, in_mode: 'smart_max', out_enabled: false, out_mode: 'full' },
  rtk: { enabled: true, auto_rewrite_workflows: true, ultra_compact: false, binary_path: '' },
});

const MOCK_T3_ENGINE_STATUS: T3EngineStatusInfo = {
  state: 'running',
  binary_path: 'C:\\Users\\dev\\.fabrik\\bin\\t3code.exe',
  version: '0.1.16',
  pinned_version: '0.1.16',
  protocol_version: 2,
  base_dir: 'C:\\Users\\dev\\.fabrik\\t3',
  port: 43110,
  origin: 'http://127.0.0.1:43110',
  attached: false,
  config_base_dir: '',
  config_binary_path: '',
  last_error: '',
  crash_count: 0,
  mcp_wired: true,
};

const MOCK_T3_WIRED_KINDS = new Set<string>(['project_mcp_json']);

let mockT3ServerSettings: T3ServerSettings = {
  idleCompaction: 'on_return',
  autoResumeLimitedThreads: true,
};

function buildMockT3MCPConfigs(repoPath: string): MCPConfigStatus[] {
  const configs: MCPConfigStatus[] = [];
  if (repoPath !== '') {
    configs.push(
      {
        kind: 'project_mcp_json',
        scope: 'project',
        path: `${repoPath}\\.mcp.json`,
        exists: MOCK_T3_WIRED_KINDS.has('project_mcp_json'),
        wired: MOCK_T3_WIRED_KINDS.has('project_mcp_json'),
      },
      {
        kind: 'project_opencode_json',
        scope: 'project',
        path: `${repoPath}\\opencode.json`,
        exists: MOCK_T3_WIRED_KINDS.has('project_opencode_json'),
        wired: MOCK_T3_WIRED_KINDS.has('project_opencode_json'),
      },
      {
        kind: 'project_cursor_mcp_json',
        scope: 'project',
        path: `${repoPath}\\.cursor\\mcp.json`,
        exists: MOCK_T3_WIRED_KINDS.has('project_cursor_mcp_json'),
        wired: MOCK_T3_WIRED_KINDS.has('project_cursor_mcp_json'),
      },
    );
  }
  configs.push(
    {
      kind: 'claude_user',
      scope: 'user',
      path: 'C:\\Users\\dev\\.claude.json',
      exists: MOCK_T3_WIRED_KINDS.has('claude_user'),
      wired: MOCK_T3_WIRED_KINDS.has('claude_user'),
    },
    {
      kind: 'cursor_user',
      scope: 'user',
      path: 'C:\\Users\\dev\\.cursor\\mcp.json',
      exists: MOCK_T3_WIRED_KINDS.has('cursor_user'),
      wired: MOCK_T3_WIRED_KINDS.has('cursor_user'),
    },
    {
      kind: 'opencode_user',
      scope: 'user',
      path: 'C:\\Users\\dev\\.config\\opencode\\opencode.json',
      exists: MOCK_T3_WIRED_KINDS.has('opencode_user'),
      wired: MOCK_T3_WIRED_KINDS.has('opencode_user'),
    },
  );
  return configs;
}

function buildMockT3MCPReport(repoPath: string): T3MCPReport {
  const configs = buildMockT3MCPConfigs(repoPath);
  const projectWired = configs.some((c) => c.scope === 'project' && c.wired);
  const userWired = configs.some((c) => c.scope === 'user' && c.wired);
  const wired = projectWired || userWired;
  return {
    repo_path: repoPath,
    binary_found: true,
    binary_path: MOCK_T3_ENGINE_STATUS.binary_path,
    binary_command: 'fabrik',
    binary_source: 'mock',
    project_wired: projectWired,
    user_wired: userWired,
    wired,
    ready: wired,
    configs,
    warnings: [],
    engine_reachable: MOCK_T3_ENGINE_STATUS.state === 'running',
    fabrik_detected_by_t3: wired,
    agent_servers: wired
      ? [
          {
            name: 'fabrik',
            transport: { type: 'stdio', command: 'fabrik', args: ['mcp'] },
            sources: [{ agent: 'claude', driver: 'mcp', file: `${repoPath || 'user'}\\.mcp.json` }],
          },
        ]
      : [],
    gateway_enabled: false,
    gateway_servers: [],
    startup_failures: [],
  };
}

const MOCK_T3_INSTALL_RESULT: CanvasT3InstallResult = {
  installed: true,
  updated: false,
  binaryPath: MOCK_T3_ENGINE_STATUS.binary_path,
  version: MOCK_T3_ENGINE_STATUS.version,
  output: 'Mock T3 engine ready',
};

const MOCK_CODEX = {
  reasoning_mode: 'variant',
  family: 'mock-codex',
  family_label: 'Mock Codex',
};

const MOCK_PROVIDER_CAPABILITIES = {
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
  readonly tools_config_json?: string;
  readonly worktree_path?: string;
  readonly worktree_branch?: string;
  readonly base_branch?: string;
  readonly auto_continue?: boolean;
  readonly auto_continue_count?: number;
  readonly thread_kind?: string;
  readonly parent_session_id?: string;
  readonly build_status?: string;
  readonly compaction_dismissed?: boolean;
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
    reasoning_tokens: 0,
    cache_read_tokens: 0,
    cache_write_tokens: 0,
    cost_usd: 0,
    last_context_tokens: 0,
    last_input_tokens: 0,
    last_output_tokens: 0,
    last_reasoning_tokens: 0,
    last_cache_read_tokens: 0,
    last_cache_write_tokens: 0,
    tools_config_json: overrides.tools_config_json ?? '{}',
    created_at: now,
    last_message_at: now,
    message_count: 0,
    queue_paused: false,
    replay_pending: false,
    worktree_path: overrides.worktree_path ?? '',
    worktree_branch: overrides.worktree_branch ?? '',
    base_branch: overrides.base_branch ?? '',
    auto_continue: overrides.auto_continue ?? true,
    auto_continue_count: overrides.auto_continue_count ?? 0,
    last_compacted_at: '',
    thread_kind: overrides.thread_kind ?? 'chat',
    parent_session_id: overrides.parent_session_id ?? '',
    build_status: overrides.build_status ?? '',
    prompt_cache_expires_at: '',
    prompt_cache_ttl_ms: 0,
    auto_compact_threshold: 0,
    compaction_dismissed: overrides.compaction_dismissed ?? false,
  };
}

let mockDelegateSeq = 0;
const MOCK_DELEGATES = new Map<string, CanvasDelegatedTask>();

function mockDelegatedTask(
  input: Partial<CanvasStartDelegatedTaskInput>,
  id?: string,
): CanvasDelegatedTask {
  mockDelegateSeq += 1;
  const now = new Date().toISOString();
  return {
    id: id ?? `cdt-mock-${mockDelegateSeq}`,
    parent_session_id: input.parent_session_id ?? 'cas-mock',
    parent_turn_id: input.parent_turn_id ?? '',
    child_session_id: `cas-mock-child-${mockDelegateSeq}`,
    board_id: input.board_id ?? 'cb-mock',
    agent: input.agent ?? 'general',
    provider: input.provider ?? 'opencode',
    model: input.model ?? 'mock-default',
    isolation: input.isolation ?? 'shared',
    worktree_path: '',
    worktree_branch: '',
    status: 'running',
    summary: input.task ?? '',
    error_text: '',
    delivered_generation: 0,
    created_at: now,
    updated_at: now,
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

export const CANVAS_CHAT_MOCK_HANDLERS = {
  ...CANVAS_CHAT_QUEUE_MOCK_HANDLERS,
  ...CANVAS_CHAT_TURNS_MOCK_HANDLERS,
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
  CanvasChatCompactWithInstructions: (args: readonly unknown[]) =>
    mockSessionFields({ id: strArg(args, 0, 'cas-mock') }),
  CanvasChatDismissCompactionPrompt: (args: readonly unknown[]) =>
    mockSessionFields({
      id: strArg(args, 0, 'cas-mock'),
      compaction_dismissed: boolArg(args, 1),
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
  CanvasQuotaHistory: () => [],
  CanvasUsageInsights: () => ({
    daily: [],
    models: [],
    sources: [],
    totals: {
      tokens_in: 0,
      tokens_out: 0,
      cache_read: 0,
      cache_write: 0,
      cost_usd: 0,
      cache_hit_rate: 0,
    },
  }),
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
    MOCK_PROVIDER_VERSIONS_STATE.map((item) => ({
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
      capabilities: { ...MOCK_PROVIDER_CAPABILITIES },
      available_models: [...MOCK_MODELS],
    })),
  CanvasCheckProviderVersions: (_args: readonly unknown[]) =>
    MOCK_PROVIDER_VERSIONS_STATE.map((item) => ({ ...item, checked_at: new Date().toISOString() })),
  CanvasCheckProviderAuth: (_args: readonly unknown[]) => [...MOCK_PROVIDER_AUTH_STATE],
  CanvasLogoutProvider: (args: readonly unknown[]) => {
    const provider = strArg(args, 0, 'opencode');
    const target = rawStrArg(args, 1);
    const prev = MOCK_PROVIDER_AUTH_STATE.find((item) => item.provider === provider);
    if (prev === undefined) {
      return {
        provider,
        action: 'logout',
        success: false,
        error: `Unknown provider ${provider}`,
        status: {
          provider,
          binary: provider,
          installed: false,
          enabled: false,
          authenticated: false,
          can_login: false,
          can_logout: false,
          login_interactive: false,
          logout_interactive: false,
          checked_at: new Date().toISOString(),
        },
      };
    }
    const next = {
      ...prev,
      authenticated: false,
      account_label: undefined,
      display_name: undefined,
      auth_method: undefined,
      plan_tier: undefined,
      auth_providers: [],
      checked_at: new Date().toISOString(),
    };
    const idx = MOCK_PROVIDER_AUTH_STATE.findIndex((item) => item.provider === provider);
    if (idx >= 0) {
      MOCK_PROVIDER_AUTH_STATE[idx] = next;
    }
    return {
      provider,
      action: 'logout',
      success: true,
      output: target !== '' ? `Logged out ${target}` : `Logged out ${provider}`,
      status: next,
    };
  },
  CanvasStartProviderAuthSession: (args: readonly unknown[]) => ({
    id: `pauth-mock-${Math.floor(Math.random() * 1000)}`,
    provider: strArg(args, 0, 'opencode'),
    mode: strArg(args, 1, 'login'),
    status: 'running',
    cols: Number(args[2] ?? 80),
    rows: Number(args[3] ?? 24),
    created_at: new Date().toISOString(),
  }),
  CanvasWriteProviderAuthSession: (_args: readonly unknown[]) => true,
  CanvasResizeProviderAuthSession: (_args: readonly unknown[]) => true,
  CanvasCloseProviderAuthSession: (_args: readonly unknown[]) => true,
  CanvasInstallOrUpdateProvider: (args: readonly unknown[]) =>
    runMockProviderAction(strArg(args, 0, 'opencode')),
  CanvasUpdateAllProviders: () =>
    MOCK_PROVIDER_VERSIONS_STATE.filter((item) => item.installed && item.update_available).map(
      (item) => runMockProviderAction(item.provider),
    ),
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
      tools_config_json: strArg(args, 7, '{}'),
    }),
  CanvasChatGetSessionTools: (args: readonly unknown[]) =>
    mockSessionToolsResponse(rawStrArg(args, 0)),
  CanvasChatRecheckSessionMCP: (args: readonly unknown[]) =>
    mockSessionToolsResponse(rawStrArg(args, 0)),
  CanvasChatSetSessionTools: (args: readonly unknown[]) =>
    mockSessionFields({
      id: strArg(args, 0, 'cas-mock'),
      tools_config_json: strArg(args, 2, '{}'),
    }),
  CanvasChatWarmup: () => undefined,
  CanvasSetAutoContinue: (args: readonly unknown[]) =>
    mockSessionFields({
      id: strArg(args, 1, 'cas-mock'),
      auto_continue: boolArg(args, 2),
    }),
  CanvasCreateWorktree: (args: readonly unknown[]) => ({
    path: `/mock-worktree/${strArg(args, 2, 'thread')}`,
    branch: `fabrik/chat-${strArg(args, 2, 'thread')}-mock`,
    base_branch: 'main',
  }),
  CanvasGetWorktreeStatus: (_args: readonly unknown[]) => ({
    path: '',
    branch: '',
    base_branch: 'main',
    ahead_count: 0,
    behind_count: 0,
    changed_files: 0,
    dirty: false,
  }),
  CanvasRemoveWorktree: (_args: readonly unknown[]) => undefined,
  CanvasShipCapabilities: (_args: readonly unknown[]) => ({
    has_repo: true,
    has_worktree: false,
    gh_available: false,
    dirty: false,
    branch: 'main',
    base_branch: 'main',
    ahead_count: 0,
  }),
  CanvasShipCommit: (args: readonly unknown[]) => ({
    commit_sha: 'mock-sha',
    subject: rawStrArg(args, 2, 'mock commit'),
    branch: 'main',
  }),
  CanvasShipPush: (_args: readonly unknown[]) => ({ pushed_branch: 'main' }),
  CanvasShipCreatePR: (_args: readonly unknown[]) => ({ url: 'https://example.test/pr/1' }),
  CanvasShipMergeWorktree: (_args: readonly unknown[]) => ({
    merged: true,
    commit_sha: 'mock-sha',
  }),
  CanvasStartDelegate: (args: readonly unknown[]) => {
    const input = (args[0] ?? {}) as Partial<CanvasStartDelegatedTaskInput>;
    const task = mockDelegatedTask(input);
    MOCK_DELEGATES.set(task.id, task);
    return { ...task };
  },
  CanvasListDelegates: (args: readonly unknown[]) => {
    const boardID = strArg(args, 0, 'cb-mock');
    const parentSessionID = strArg(args, 1, 'cas-mock');
    return [...MOCK_DELEGATES.values()]
      .filter((task) => task.board_id === boardID && task.parent_session_id === parentSessionID)
      .map((task) => ({ ...task }));
  },
  CanvasListBoardDelegates: (args: readonly unknown[]) => {
    const boardID = strArg(args, 0, 'cb-mock');
    return [...MOCK_DELEGATES.values()]
      .filter((task) => task.board_id === boardID)
      .map((task) => ({ ...task }));
  },
  CanvasGetDelegate: (args: readonly unknown[]) => {
    const now = new Date().toISOString();
    return {
      id: strArg(args, 1, 'cdt-mock-1'),
      parent_session_id: 'cas-mock',
      parent_turn_id: '',
      child_session_id: 'cas-mock-child',
      board_id: strArg(args, 0, 'cb-mock'),
      agent: 'general',
      provider: 'opencode',
      model: 'mock-default',
      isolation: 'shared',
      worktree_path: '',
      worktree_branch: '',
      status: 'running',
      summary: '',
      error_text: '',
      delivered_generation: 0,
      created_at: now,
      updated_at: now,
    };
  },
  CanvasCancelDelegate: (_args: readonly unknown[]) => undefined,
  CanvasReadDelegateTranscript: (_args: readonly unknown[]) => ({ messages: [], summary: '' }),
  CanvasListForwardedPrompts: (_args: readonly unknown[]) => [],
  CanvasReplyForwardedQuestion: (_args: readonly unknown[]) => undefined,
  CanvasReplyForwardedPermission: (_args: readonly unknown[]) => undefined,
  CanvasSpawnBuildChat: (args: readonly unknown[]) => {
    const rawInput: unknown = args[0] ?? {};
    const boardID =
      typeof rawInput === 'object' &&
      rawInput !== null &&
      'board_id' in rawInput &&
      typeof rawInput.board_id === 'string'
        ? rawInput.board_id
        : 'cb-mock';
    const threadKind =
      typeof rawInput === 'object' &&
      rawInput !== null &&
      'thread_kind' in rawInput &&
      typeof rawInput.thread_kind === 'string'
        ? rawInput.thread_kind
        : 'build';
    const title =
      typeof rawInput === 'object' &&
      rawInput !== null &&
      'title' in rawInput &&
      typeof rawInput.title === 'string'
        ? rawInput.title
        : 'Build: mock';
    return {
      session: mockSessionFields({
        id: `cas-mock${Math.floor(Math.random() * 1000)}`,
        thread_kind: threadKind,
        title,
      }),
      worktree_created: false,
      initial_prompt: `Build Brief for ${boardID}`,
    };
  },
  CanvasSessionDiffStats: (_args: readonly unknown[]) => [],
  CanvasChatListArtifacts: () => [],
  CanvasChatReadArtifact: (args: readonly unknown[]) =>
    buildMockRepoFileContent(rawStrArg(args, 1, 'artifact.md')),
  CanvasChatReadArtifactBinary: (args: readonly unknown[]) =>
    buildMockRepoBinaryContent(rawStrArg(args, 1, 'artifact.png')),
  ChatReadHtmlRender: (args: readonly unknown[]) => ({
    id: rawStrArg(args, 1, 'hr_000000000000'),
    session_id: rawStrArg(args, 0, 'cas-mock'),
    turn_id: '',
    title: 'Mock render',
    html: '<p>mock render</p>',
    created_at: '2026-01-01T00:00:00Z',
    height: 220,
  }),
  CanvasChatSend: mockChatSend,
  CanvasChatSendStream: mockChatSend,
  CanvasChatActiveTurn: () => ({
    active: false,
    last_index: -1,
    turn_id: '',
    started_at: '',
    events: [],
  }),
  CanvasChatHistory: () => [],
  CanvasListACPSessions: () => [],
  MoveSessionToProject: (args: readonly unknown[]) => {
    const sessionID = rawStrArg(args, 0, 'cas-mock');
    const repoPath = rawStrArg(args, 1);
    const targetBoardID = 'cb-mock';
    return {
      ok: true,
      session: { ...mockSessionFields({ id: sessionID }), board_id: targetBoardID },
      project_id: 'cp-mock',
      project_title: repoPath,
      board_id: targetBoardID,
      repo_path: repoPath,
    };
  },
  CanvasFlowEvaluateGate: (args: readonly unknown[]): GateVerdict => ({
    gate: GATE_ORDER.find((g) => g === args[0]) ?? 'shape',
    checks: [],
    verdict: 'ask',
    reversibility: '',
    confidence: 0,
    reasons: ['mock'],
    model: 'local',
  }),
  CanvasT3EngineStatus: (_args: readonly unknown[]): T3EngineStatusInfo => ({
    ...MOCK_T3_ENGINE_STATUS,
  }),
  CanvasUpdateT3EngineConfig: (args: readonly unknown[]): T3EngineStatusInfo => {
    const baseDir = rawStrArg(args, 0);
    const binaryPath = rawStrArg(args, 1);
    MOCK_T3_ENGINE_STATUS.config_base_dir = baseDir;
    MOCK_T3_ENGINE_STATUS.config_binary_path = binaryPath;
    MOCK_T3_ENGINE_STATUS.base_dir = baseDir !== '' ? baseDir : 'C:\\Users\\dev\\.fabrik\\t3';
    MOCK_T3_ENGINE_STATUS.binary_path =
      binaryPath !== '' ? binaryPath : 'C:\\Users\\dev\\.fabrik\\bin\\t3code.exe';
    return { ...MOCK_T3_ENGINE_STATUS };
  },
  CanvasRestartT3Engine: (): T3EngineStatusInfo => {
    MOCK_T3_ENGINE_STATUS.state = 'running';
    MOCK_T3_ENGINE_STATUS.last_error = '';
    MOCK_T3_ENGINE_STATUS.crash_count = 0;
    return { ...MOCK_T3_ENGINE_STATUS };
  },
  CanvasInstallOrUpdateT3Engine: (): CanvasT3InstallResult => {
    MOCK_T3_ENGINE_STATUS.state = 'running';
    MOCK_T3_ENGINE_STATUS.version = MOCK_T3_ENGINE_STATUS.pinned_version;
    MOCK_T3_ENGINE_STATUS.last_error = '';
    return { ...MOCK_T3_INSTALL_RESULT };
  },
  CanvasEnsureT3MCPWiring: (args: readonly unknown[]): CanvasT3MCPWiringStatus => {
    MOCK_T3_ENGINE_STATUS.mcp_wired = true;
    MOCK_T3_WIRED_KINDS.add('project_mcp_json');
    const repoPath = rawStrArg(args, 0);
    return {
      repo_path: repoPath,
      binary_found: true,
      binary_path: MOCK_T3_ENGINE_STATUS.binary_path,
      binary_command: 'fabrik',
      binary_source: 'mock',
      project_wired: repoPath !== '',
      user_wired: true,
      wired: true,
      ready: true,
      configs: buildMockT3MCPConfigs(repoPath),
    };
  },
  CanvasInspectT3MCPWiring: (args: readonly unknown[]): T3MCPReport => {
    const repoPath = rawStrArg(args, 0);
    return buildMockT3MCPReport(repoPath);
  },
  CanvasEnsureT3MCPWiringTargets: (args: readonly unknown[]): T3MCPReport => {
    const repoPath = rawStrArg(args, 0);
    const rawTargets = Array.isArray(args[1]) ? args[1] : [];
    const targets = rawTargets.filter((item): item is string => typeof item === 'string');
    if (targets.length === 0) {
      if (repoPath !== '') {
        MOCK_T3_WIRED_KINDS.add('project_mcp_json');
      }
    } else {
      for (const kind of targets) {
        MOCK_T3_WIRED_KINDS.add(kind);
      }
    }
    MOCK_T3_ENGINE_STATUS.mcp_wired = true;
    return buildMockT3MCPReport(repoPath);
  },
  CanvasRefreshT3Providers: () => CANVAS_CHAT_MOCK_HANDLERS.CanvasACPDiscovery(),
  CanvasGetT3ServerSettings: (): T3ServerSettings => ({ ...mockT3ServerSettings }),
  CanvasUpdateT3ServerSettings: (args: readonly unknown[]): T3ServerSettings => {
    const patch = (args[0] ?? {}) as T3ServerSettingsPatch;
    mockT3ServerSettings = {
      ...mockT3ServerSettings,
      ...patch,
    };
    return { ...mockT3ServerSettings };
  },
  CanvasSetPinned: (args: readonly unknown[]) =>
    mockSessionFields({
      id: strArg(args, 0, 'cas-mock'),
    }),
};
