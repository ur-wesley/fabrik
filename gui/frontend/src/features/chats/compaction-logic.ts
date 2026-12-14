import type {
  CanvasACPDiscovery,
  CanvasACPSession,
  CanvasConfigPublic,
  IdleCompactionMode,
} from '../../types/canvas';

export const COMPACTION_SUGGESTION_MIN_TOKENS = 200_000;
export const CLAUDE_RESUME_COMPACTION_FALLBACK_MS = 70 * 60_000;
export const COMPACT_COMMAND_PATTERN = /^\/compact(?:\s|$)/iu;

const FALLBACK_NATIVE_COMPACTION_PROVIDERS: ReadonlySet<string> = new Set([
  'opencode',
  'claude',
  'cursor',
]);

function parseDateMs(value: string | undefined): number | null {
  if (typeof value !== 'string' || value.trim() === '') {
    return null;
  }
  const ms = Date.parse(value);
  return Number.isFinite(ms) ? ms : null;
}

function normalizeIdleCompactionMode(value: string | null | undefined): IdleCompactionMode | null {
  const clean = (value ?? '').trim().toLowerCase();
  if (clean === 'off' || clean === 'on_return' || clean === 'before_cache_expires') {
    return clean;
  }
  return null;
}

/** Lowercased provider family before any `:instance` suffix (e.g. `claude:work` → `claude`). */
export function baseProvider(provider: string): string {
  const key = provider.trim().toLowerCase();
  const colon = key.indexOf(':');
  return colon === -1 ? key : key.slice(0, colon).trim();
}

export function providerSupportsNativeCompaction(
  provider: string,
  discovery: readonly CanvasACPDiscovery[] | null,
): boolean {
  const key = provider.trim().toLowerCase();
  if (discovery !== null) {
    const entry = discovery.find((item) => item.provider.trim().toLowerCase() === key);
    if (entry !== undefined) {
      const caps = entry.capabilities;
      if (caps !== null && caps !== undefined) {
        return caps.compact;
      }
    }
  }
  return FALLBACK_NATIVE_COMPACTION_PROVIDERS.has(key);
}

export function resolveIdleCompactionMode(
  config: CanvasConfigPublic | null | undefined,
  provider: string,
): IdleCompactionMode {
  const key = provider.trim().toLowerCase();
  const providers = config?.acp?.providers;
  const exact = normalizeIdleCompactionMode(providers?.[key]?.idle_compaction);
  if (exact !== null) {
    return exact;
  }
  const base = normalizeIdleCompactionMode(providers?.[baseProvider(provider)]?.idle_compaction);
  if (base !== null) {
    return base;
  }
  return normalizeIdleCompactionMode(config?.acp?.idle_compaction) ?? 'on_return';
}

function resolvePromptCacheExpiresAtMs(
  promptCacheExpiresAt: string | undefined,
  lastTurnMs: number | null,
  promptCacheTtlMs: number | undefined,
): number | null {
  const direct = parseDateMs(promptCacheExpiresAt);
  if (direct !== null) {
    return direct;
  }
  if (lastTurnMs === null) {
    return null;
  }
  const ttl =
    typeof promptCacheTtlMs === 'number' &&
    Number.isFinite(promptCacheTtlMs) &&
    promptCacheTtlMs > 0
      ? promptCacheTtlMs
      : CLAUDE_RESUME_COMPACTION_FALLBACK_MS;
  return lastTurnMs + ttl;
}

export function shouldOfferResumeCompaction(input: {
  readonly provider: string;
  readonly usedTokens: number;
  readonly promptCacheExpiresAt?: string;
  readonly promptCacheTtlMs?: number;
  readonly lastTurnAt?: string;
  readonly lastCompactedAt?: string;
  readonly compactionDismissed?: boolean;
  readonly nowMs?: number;
}): boolean {
  if (baseProvider(input.provider) !== 'claude') {
    return false;
  }
  if (input.compactionDismissed) {
    return false;
  }
  if (input.usedTokens < COMPACTION_SUGGESTION_MIN_TOKENS) {
    return false;
  }
  const lastTurnMs = parseDateMs(input.lastTurnAt);
  const lastCompactedMs = parseDateMs(input.lastCompactedAt);
  if (lastTurnMs !== null && lastCompactedMs !== null && lastCompactedMs >= lastTurnMs) {
    return false;
  }
  const expiresAtMs = resolvePromptCacheExpiresAtMs(
    input.promptCacheExpiresAt,
    lastTurnMs,
    input.promptCacheTtlMs,
  );
  if (expiresAtMs === null) {
    return false;
  }
  return (input.nowMs ?? Date.now()) >= expiresAtMs;
}

export function compactBeforeSendTokens(input: {
  readonly session: CanvasACPSession | null;
  readonly usedTokens: number;
  readonly discovery: readonly CanvasACPDiscovery[] | null;
  readonly config: CanvasConfigPublic | null | undefined;
  readonly draft: string;
  readonly threadIdle: boolean;
  readonly hasPendingPrompt?: boolean;
  readonly nowMs?: number;
}): number | null {
  const session = input.session;
  if (session === null) {
    return null;
  }
  if (!input.threadIdle || input.hasPendingPrompt) {
    return null;
  }
  if (COMPACT_COMMAND_PATTERN.test(input.draft.trim())) {
    return null;
  }
  if (resolveIdleCompactionMode(input.config, session.provider) === 'off') {
    return null;
  }
  if (!providerSupportsNativeCompaction(session.provider, input.discovery)) {
    return null;
  }
  const offer = shouldOfferResumeCompaction({
    provider: session.provider,
    usedTokens: input.usedTokens,
    promptCacheExpiresAt: session.prompt_cache_expires_at,
    promptCacheTtlMs: session.prompt_cache_ttl_ms,
    lastTurnAt: session.last_turn_at,
    lastCompactedAt: session.last_compacted_at,
    compactionDismissed: session.compaction_dismissed,
    nowMs: input.nowMs,
  });
  return offer ? input.usedTokens : null;
}

export function formatAutoCompactHint(autoCompactThreshold?: number | null): string {
  if (typeof autoCompactThreshold === 'number' && autoCompactThreshold > 0) {
    return `Compacts automatically at about ${autoCompactThreshold.toLocaleString('en-US')} tokens.`;
  }
  return 'Context compacts automatically when needed.';
}
