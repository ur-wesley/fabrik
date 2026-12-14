import { describe, expect, test } from 'bun:test';
import type { CanvasACPDiscovery, CanvasACPSession, CanvasConfigPublic } from '../../types/canvas';
import {
  CLAUDE_RESUME_COMPACTION_FALLBACK_MS,
  COMPACT_COMMAND_PATTERN,
  COMPACTION_SUGGESTION_MIN_TOKENS,
  baseProvider,
  compactBeforeSendTokens,
  formatAutoCompactHint,
  providerSupportsNativeCompaction,
  resolveIdleCompactionMode,
  shouldOfferResumeCompaction,
} from './compaction-logic';

function makeSession(overrides: Partial<CanvasACPSession> = {}): CanvasACPSession {
  return {
    id: 'cas-1',
    board_id: 'cb-1',
    provider: 'claude',
    model: 'sonnet',
    scope_json: '{}',
    provider_session_id: '',
    tools_config_json: '{}',
    last_message_at: '2026-01-01T00:00:00Z',
    created_at: '2026-01-01T00:00:00Z',
    cache_read_tokens: 0,
    cost_usd: 0,
    last_context_tokens: 0,
    last_input_tokens: 0,
    last_output_tokens: 0,
    last_reasoning_tokens: 0,
    last_cache_read_tokens: 0,
    last_cache_write_tokens: 0,
    cache_write_tokens: 0,
    reasoning_tokens: 0,
    tokens_out: 0,
    tokens_in: 0,
    message_count: 0,
    auto_continue_count: 0,
    queue_paused: false,
    replay_pending: false,
    auto_continue: true,
    ...overrides,
  };
}

type AcpProviders = NonNullable<NonNullable<CanvasConfigPublic['acp']>['providers']>;
type ProviderConfig = AcpProviders[string];

function providerConfig(idleCompaction: string): ProviderConfig {
  return {
    enabled: true,
    binary_path: '',
    default_model: '',
    thinking_level: 'auto',
    title_model: '',
    extra_args: [],
    enabled_models: [],
    disabled_models: [],
    env: {},
    thinking_enabled: true,
    title_enabled: true,
    idle_compaction: idleCompaction,
  };
}

function makeConfig(
  overrides: {
    readonly global?: string;
    readonly providerIdle?: string;
    readonly providerModes?: Readonly<Record<string, string>>;
  } = {},
): CanvasConfigPublic {
  const providers: AcpProviders = {};
  if (overrides.providerIdle !== undefined) {
    providers.claude = providerConfig(overrides.providerIdle);
  }
  for (const [provider, mode] of Object.entries(overrides.providerModes ?? {})) {
    providers[provider] = providerConfig(mode);
  }
  return {
    acp: {
      default_provider: 'opencode',
      timeout_seconds: 600,
      failover_chain: [],
      auto_failover: true,
      max_auto_continue: 3,
      background_compaction: true,
      ...(overrides.global !== undefined ? { idle_compaction: overrides.global } : {}),
      providers,
    },
    build: {
      default_orchestrator: 'orchestrator',
      default_subagents: [],
      fast_subagent_model: '',
      subagent_models: {},
      subagent_pool: [],
      prefer_cross_provider: true,
      max_retries: 2,
    },
    decision: {
      default_model: 'local',
      auto_fallback_to_local: true,
      models: {},
    },
    classifier: {
      fast_path_confidence_threshold: 70,
      require_working_backwards_for_type1: true,
      graph_communities_threshold: 3,
      graph_impacted_threshold: 25,
      type1_keywords: [],
      type2_keywords: [],
      migration_path_patterns: [],
    },
    rubric: {
      default_criteria: [],
      score_scale_min: 1,
      score_scale_max: 5,
      auto_score_options_with_model: true,
    },
    compression: {
      in_enabled: false,
      in_mode: 'smart_max',
      out_enabled: false,
      out_mode: 'full',
    },
    rtk: {
      enabled: true,
      auto_rewrite_workflows: true,
      ultra_compact: false,
      binary_path: '',
    },
  };
}

function discoveryFor(provider: string, compact: boolean): CanvasACPDiscovery[] {
  return [
    {
      provider,
      binary: provider,
      enabled: true,
      is_default: false,
      default_model: '',
      thinking_enabled: true,
      thinking_level: 'auto',
      model_access: 'all',
      total_models_count: 0,
      available_models: [],
      installed: true,
      version: '1.0',
      models_count: 0,
      fallback: false,
      capabilities: {
        queued_messages: true,
        active_steering: true,
        interrupt_turn: true,
        interactive_ask: true,
        interactive_questions: true,
        native_fork: false,
        compact,
        non_code_tool_boundary: true,
        strong_terminal_status: false,
        resume_session: true,
      },
    },
  ];
}

describe('compaction constants', () => {
  test('exposes thresholds and fallback values', () => {
    expect(COMPACTION_SUGGESTION_MIN_TOKENS).toBe(200_000);
    expect(CLAUDE_RESUME_COMPACTION_FALLBACK_MS).toBe(70 * 60_000);
    expect(COMPACT_COMMAND_PATTERN.test('/compact')).toBe(true);
    expect(COMPACT_COMMAND_PATTERN.test('  /compact focus on auth')).toBe(false);
    expect(COMPACT_COMMAND_PATTERN.test('/COMPACT')).toBe(true);
    expect(COMPACT_COMMAND_PATTERN.test('/compactly')).toBe(false);
  });
});

describe('baseProvider', () => {
  test('lowercases and strips the named instance suffix', () => {
    expect(baseProvider('claude:work')).toBe('claude');
    expect(baseProvider(' Claude:Work ')).toBe('claude');
    expect(baseProvider('opencode')).toBe('opencode');
    expect(baseProvider('')).toBe('');
  });
});

describe('providerSupportsNativeCompaction', () => {
  test('uses discovery capability when provider is listed', () => {
    expect(providerSupportsNativeCompaction('opencode', discoveryFor('opencode', false))).toBe(
      false,
    );
    expect(providerSupportsNativeCompaction('antigravity', discoveryFor('antigravity', true))).toBe(
      true,
    );
  });

  test('falls back to known providers when discovery is missing', () => {
    expect(providerSupportsNativeCompaction('opencode', null)).toBe(true);
    expect(providerSupportsNativeCompaction('claude', null)).toBe(true);
    expect(providerSupportsNativeCompaction('cursor', null)).toBe(true);
    expect(providerSupportsNativeCompaction('antigravity', null)).toBe(false);
    expect(providerSupportsNativeCompaction('acp', null)).toBe(false);
    expect(providerSupportsNativeCompaction('CLAUDE', [])).toBe(true);
  });
});

describe('resolveIdleCompactionMode', () => {
  test('returns provider override before global policy', () => {
    expect(
      resolveIdleCompactionMode(
        makeConfig({ global: 'before_cache_expires', providerIdle: 'off' }),
        'claude',
      ),
    ).toBe('off');
    expect(
      resolveIdleCompactionMode(makeConfig({ global: 'off', providerIdle: 'on_return' }), 'claude'),
    ).toBe('on_return');
  });

  test('ignores default or invalid overrides and uses global or on_return', () => {
    expect(
      resolveIdleCompactionMode(
        makeConfig({ global: 'before_cache_expires', providerIdle: 'default' }),
        'claude',
      ),
    ).toBe('before_cache_expires');
    expect(
      resolveIdleCompactionMode(makeConfig({ global: 'bogus', providerIdle: '' }), 'claude'),
    ).toBe('on_return');
    expect(resolveIdleCompactionMode(null, 'claude')).toBe('on_return');
    expect(resolveIdleCompactionMode(undefined, 'claude')).toBe('on_return');
  });

  test('prefers an exact named instance override, then falls back to the base provider', () => {
    expect(
      resolveIdleCompactionMode(
        makeConfig({ global: 'before_cache_expires', providerIdle: 'off' }),
        'claude:work',
      ),
    ).toBe('off');
    expect(
      resolveIdleCompactionMode(
        makeConfig({
          global: 'on_return',
          providerIdle: 'off',
          providerModes: { 'claude:work': 'before_cache_expires' },
        }),
        'claude:work',
      ),
    ).toBe('before_cache_expires');
    expect(
      resolveIdleCompactionMode(
        makeConfig({ global: 'before_cache_expires', providerModes: { 'claude:work': 'off' } }),
        'Claude:Work',
      ),
    ).toBe('off');
  });
});

describe('shouldOfferResumeCompaction', () => {
  const now = Date.parse('2026-01-01T12:00:00Z');
  const lastTurn = '2026-01-01T10:00:00Z';

  test('offers only for claude at or above threshold after cache expiry', () => {
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude',
        usedTokens: 200_000,
        promptCacheExpiresAt: '2026-01-01T11:00:00Z',
        nowMs: now,
      }),
    ).toBe(true);
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude:work',
        usedTokens: 200_000,
        promptCacheExpiresAt: '2026-01-01T11:00:00Z',
        nowMs: now,
      }),
    ).toBe(true);
    expect(
      shouldOfferResumeCompaction({
        provider: 'opencode',
        usedTokens: 200_000,
        promptCacheExpiresAt: '2026-01-01T11:00:00Z',
        nowMs: now,
      }),
    ).toBe(false);
    expect(
      shouldOfferResumeCompaction({
        provider: 'opencode:work',
        usedTokens: 200_000,
        promptCacheExpiresAt: '2026-01-01T11:00:00Z',
        nowMs: now,
      }),
    ).toBe(false);
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude',
        usedTokens: 199_999,
        promptCacheExpiresAt: '2026-01-01T11:00:00Z',
        nowMs: now,
      }),
    ).toBe(false);
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude',
        usedTokens: 200_000,
        promptCacheExpiresAt: '2026-01-01T13:00:00Z',
        nowMs: now,
      }),
    ).toBe(false);
  });

  test('respects dismissal and an existing compaction for the latest turn', () => {
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude',
        usedTokens: 200_000,
        promptCacheExpiresAt: '2026-01-01T11:00:00Z',
        compactionDismissed: true,
        nowMs: now,
      }),
    ).toBe(false);
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude',
        usedTokens: 200_000,
        promptCacheExpiresAt: '2026-01-01T11:00:00Z',
        lastTurnAt: lastTurn,
        lastCompactedAt: '2026-01-01T10:30:00Z',
        nowMs: now,
      }),
    ).toBe(false);
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude',
        usedTokens: 200_000,
        promptCacheExpiresAt: '2026-01-01T11:00:00Z',
        lastTurnAt: lastTurn,
        lastCompactedAt: '2026-01-01T09:30:00Z',
        nowMs: now,
      }),
    ).toBe(true);
  });

  test('falls back to TTL from last turn or the 70 minute default', () => {
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude',
        usedTokens: 200_000,
        lastTurnAt: '2026-01-01T11:00:00Z',
        promptCacheTtlMs: 30 * 60_000,
        nowMs: Date.parse('2026-01-01T11:20:00Z'),
      }),
    ).toBe(false);
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude',
        usedTokens: 200_000,
        lastTurnAt: '2026-01-01T11:00:00Z',
        promptCacheTtlMs: 30 * 60_000,
        nowMs: Date.parse('2026-01-01T11:31:00Z'),
      }),
    ).toBe(true);
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude',
        usedTokens: 200_000,
        lastTurnAt: '2026-01-01T10:00:00Z',
        nowMs: Date.parse('2026-01-01T11:09:00Z'),
      }),
    ).toBe(false);
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude',
        usedTokens: 200_000,
        lastTurnAt: '2026-01-01T10:00:00Z',
        nowMs: Date.parse('2026-01-01T11:10:00Z'),
      }),
    ).toBe(true);
  });

  test('falls back from an invalid expiry timestamp', () => {
    expect(
      shouldOfferResumeCompaction({
        provider: 'claude',
        usedTokens: 200_000,
        promptCacheExpiresAt: 'not-a-date',
        lastTurnAt: '2026-01-01T10:00:00Z',
        nowMs: now,
      }),
    ).toBe(true);
  });
});

describe('compactBeforeSendTokens', () => {
  const now = Date.parse('2026-01-01T12:00:00Z');
  const baseInput = {
    session: makeSession({
      provider: 'claude',
      prompt_cache_expires_at: '2026-01-01T11:00:00Z',
      prompt_cache_ttl_ms: 30 * 60_000,
    }),
    usedTokens: 250_000,
    discovery: null,
    config: makeConfig(),
    draft: 'hello',
    threadIdle: true,
    nowMs: now,
  };

  test('returns used tokens when all conditions hold', () => {
    expect(compactBeforeSendTokens(baseInput)).toBe(250_000);
  });

  test('returns null when any guard fails', () => {
    expect(compactBeforeSendTokens({ ...baseInput, session: null })).toBeNull();
    expect(compactBeforeSendTokens({ ...baseInput, threadIdle: false })).toBeNull();
    expect(compactBeforeSendTokens({ ...baseInput, hasPendingPrompt: true })).toBeNull();
    expect(compactBeforeSendTokens({ ...baseInput, draft: '/compact' })).toBeNull();
    expect(compactBeforeSendTokens({ ...baseInput, draft: '/compact auth focus' })).toBeNull();
    expect(
      compactBeforeSendTokens({
        ...baseInput,
        config: makeConfig({ providerIdle: 'off' }),
      }),
    ).toBeNull();
    expect(
      compactBeforeSendTokens({
        ...baseInput,
        discovery: discoveryFor('claude', false),
      }),
    ).toBeNull();
    expect(
      compactBeforeSendTokens({
        ...baseInput,
        session: makeSession({
          provider: 'opencode',
          prompt_cache_expires_at: '2026-01-01T11:00:00Z',
        }),
      }),
    ).toBeNull();
    expect(
      compactBeforeSendTokens({
        ...baseInput,
        session: makeSession({
          provider: 'claude',
          prompt_cache_expires_at: '2026-01-01T11:00:00Z',
          compaction_dismissed: true,
        }),
      }),
    ).toBeNull();
  });
});

describe('formatAutoCompactHint', () => {
  test('formats positive thresholds and falls back otherwise', () => {
    expect(formatAutoCompactHint(200_000)).toBe('Compacts automatically at about 200,000 tokens.');
    expect(formatAutoCompactHint(undefined)).toBe('Context compacts automatically when needed.');
    expect(formatAutoCompactHint(null)).toBe('Context compacts automatically when needed.');
    expect(formatAutoCompactHint(0)).toBe('Context compacts automatically when needed.');
    expect(formatAutoCompactHint(-10)).toBe('Context compacts automatically when needed.');
  });
});
