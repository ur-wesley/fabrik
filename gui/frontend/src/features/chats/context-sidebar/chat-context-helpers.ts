import type { CanvasACPSession, CanvasChatMessage, CanvasThought } from '../../../types/canvas';
import { isPlainRecord } from '../../../lib/record-utils';
import { parseFileRefs, parseScopeIds } from '../chats-types';

export interface UnifiedContextFile {
  readonly path: string;
  readonly source: 'thought' | 'mention' | 'attachment';
}

const FILE_MENTION_RE = /(?:^|\s)@([a-zA-Z0-9_./\\-]+\.[a-zA-Z0-9]{1,12})(?=\s|$|[.,;:])/gu;

export function resolveScopedThoughts(
  session: CanvasACPSession | null,
  fallbackThoughtId: string | null,
  thoughts: readonly CanvasThought[],
): readonly CanvasThought[] {
  const byId = new Map(thoughts.map((t) => [t.id, t]));
  const ids = new Set<string>(parseScopeIds(session?.scope_json));
  if (ids.size === 0 && fallbackThoughtId !== null && fallbackThoughtId !== '') {
    ids.add(fallbackThoughtId);
  }
  const out: CanvasThought[] = [];
  for (const id of ids) {
    const found = byId.get(id);
    if (found !== undefined) {
      out.push(found);
    }
  }
  return out;
}

export function resolveBranchConstraints(
  scoped: readonly CanvasThought[],
  thoughts: readonly CanvasThought[],
): readonly CanvasThought[] {
  const branchIds = new Set<string>();
  for (const t of scoped) {
    if (t.branch_id !== undefined && t.branch_id !== null && t.branch_id !== '') {
      branchIds.add(t.branch_id);
    }
  }
  return thoughts.filter(
    (entry) =>
      entry.kind === 'constraint' &&
      (branchIds.size === 0 || (entry.branch_id != null && branchIds.has(entry.branch_id))),
  );
}

export function extractMentionedFilesFromMessages(
  messages: readonly CanvasChatMessage[],
): readonly string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const msg of messages) {
    FILE_MENTION_RE.lastIndex = 0;
    let match = FILE_MENTION_RE.exec(msg.body);
    while (match !== null) {
      const candidate = (match[1] ?? '').trim();
      if (candidate !== '' && !seen.has(candidate)) {
        seen.add(candidate);
        out.push(candidate);
      }
      match = FILE_MENTION_RE.exec(msg.body);
    }
  }
  return out;
}

function readAttachmentEntryName(entry: unknown): string {
  if (entry === null || typeof entry !== 'object' || !('name' in entry)) {
    return '';
  }
  return typeof entry.name === 'string' ? entry.name.trim() : '';
}

export function extractAttachmentNamesFromMessages(
  messages: readonly CanvasChatMessage[],
): readonly string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const msg of messages) {
    const raw = (msg.attachments_json ?? '').trim();
    if (raw === '') {
      continue;
    }
    try {
      const parsed = JSON.parse(raw) as unknown;
      if (!Array.isArray(parsed)) {
        continue;
      }
      for (const entry of parsed) {
        const name = readAttachmentEntryName(entry);
        if (name !== '' && !seen.has(name)) {
          seen.add(name);
          out.push(name);
        }
      }
    } catch {
      // Ignore malformed attachment metadata.
    }
  }
  return out;
}

export function collectUnifiedContextFiles(
  scoped: readonly CanvasThought[],
  messages: readonly CanvasChatMessage[],
): readonly UnifiedContextFile[] {
  const seen = new Set<string>();
  const out: UnifiedContextFile[] = [];
  const push = (path: string, source: UnifiedContextFile['source']): void => {
    const clean = path.trim();
    if (clean === '' || seen.has(clean)) {
      return;
    }
    seen.add(clean);
    out.push({ path: clean, source });
  };
  for (const t of scoped) {
    for (const ref of parseFileRefs(t.file_refs_json)) {
      push(ref, 'thought');
    }
  }
  for (const m of extractMentionedFilesFromMessages(messages)) {
    push(m, 'mention');
  }
  for (const a of extractAttachmentNamesFromMessages(messages)) {
    push(a, 'attachment');
  }
  return out;
}

export function estimateMessagesTokens(messages: readonly CanvasChatMessage[]): number {
  let chars = 0;
  for (const msg of messages) {
    chars += msg.body.length;
  }
  return chars === 0 ? 0 : Math.ceil(chars / 4);
}

export interface ChatLiveUsageSnapshot {
  readonly contextTokens: number;
  readonly inputTokens: number;
  readonly outputTokens: number;
  readonly reasoningTokens: number;
  readonly cacheReadTokens: number;
  readonly cacheWriteTokens: number;
  readonly costUSD: number;
}

export interface ContextModelMeta {
  readonly id: string;
  readonly contextWindow?: number;
  readonly maxOutput?: number;
}

export interface SessionUsageSummary {
  readonly contextUsed: number;
  readonly contextLimit: number;
  readonly maxOutput: number;
  readonly fillPct: number;
  readonly isEstimated: boolean;
  readonly lastInput: number;
  readonly lastCacheRead: number;
  readonly lastCacheWrite: number;
  readonly lastOutput: number;
  readonly lastReasoning: number;
  readonly totalIn: number;
  readonly totalOut: number;
  readonly totalReasoning: number;
  readonly totalCacheRead: number;
  readonly totalCacheWrite: number;
  readonly totalTokens: number;
  readonly cacheHitPct: number | null;
  readonly costUSD: number;
  readonly userMessages: number;
  readonly assistantMessages: number;
  readonly toolEventsCount: number;
  readonly scopedContextEstTokens: number;
  readonly messagesEstTokens: number;
}

export function resolveModelContextLimit(
  modelID: string,
  provider: string,
  models: readonly ContextModelMeta[] = [],
): { readonly contextWindow: number; readonly maxOutput: number } {
  const match = models.find((m) => m.id === modelID);
  if (match !== undefined && (match.contextWindow ?? 0) > 0) {
    return {
      contextWindow: match.contextWindow ?? 128_000,
      maxOutput: (match.maxOutput ?? 0) > 0 ? (match.maxOutput ?? 16_384) : 16_384,
    };
  }
  const clean = modelID.trim().toLowerCase();
  const base = clean.includes('/') ? clean.slice(clean.indexOf('/') + 1) : clean;
  const bare = base.includes('#') ? base.slice(0, base.indexOf('#')) : base;
  if (bare.includes('[1m]') || bare.includes('-1m') || bare.includes('gemini-')) {
    return { contextWindow: 1_000_000, maxOutput: 65_536 };
  }
  if (bare.includes('gpt-5') || bare.includes('codex')) {
    return { contextWindow: 400_000, maxOutput: 128_000 };
  }
  if (
    bare.includes('claude-') ||
    bare === 'opus' ||
    bare === 'sonnet' ||
    bare === 'haiku' ||
    bare === 'auto' ||
    bare.includes('composer') ||
    bare.startsWith('o3') ||
    bare.startsWith('o4') ||
    bare.startsWith('gpt-4.1')
  ) {
    return { contextWindow: 200_000, maxOutput: 64_000 };
  }
  if (provider.trim().toLowerCase() === 'claude') {
    return { contextWindow: 200_000, maxOutput: 64_000 };
  }
  if (provider.trim().toLowerCase() === 'antigravity') {
    return { contextWindow: 1_000_000, maxOutput: 65_536 };
  }
  return { contextWindow: 128_000, maxOutput: 16_384 };
}

export function estimateThoughtsTokens(
  scoped: readonly CanvasThought[],
  constraints: readonly CanvasThought[],
): number {
  let chars = 0;
  for (const item of scoped) {
    chars += item.title.length + item.body.length;
  }
  for (const item of constraints) {
    chars += item.title.length + item.body.length;
  }
  return chars === 0 ? 0 : Math.ceil(chars / 4);
}

function resolveContextUsed(input: {
  readonly live: ChatLiveUsageSnapshot | null;
  readonly lastCtxPersisted: number;
  readonly persistedTotalIn: number;
  readonly fallbackEstimated: number;
}): number {
  if (input.live !== null && input.live.contextTokens > 0) {
    return input.live.contextTokens;
  }
  if (input.lastCtxPersisted > 0) {
    return input.lastCtxPersisted;
  }
  if (input.persistedTotalIn > 0) {
    return input.persistedTotalIn;
  }
  return input.fallbackEstimated;
}

export function computeSessionUsageSummary(input: {
  readonly session: CanvasACPSession | null;
  readonly messages: readonly CanvasChatMessage[];
  readonly scopedThoughts: readonly CanvasThought[];
  readonly constraints: readonly CanvasThought[];
  readonly liveUsage?: ChatLiveUsageSnapshot | null;
  readonly contextLimit: number;
  readonly maxOutput: number;
  readonly toolEventsCount?: number;
}): SessionUsageSummary {
  const s = input.session;
  const live = input.liveUsage ?? null;
  const messagesEstTokens = estimateMessagesTokens(input.messages);
  const scopedContextEstTokens = estimateThoughtsTokens(input.scopedThoughts, input.constraints);

  let userMessages = 0;
  let assistantMessages = 0;
  for (const msg of input.messages) {
    const role = msg.role.trim().toLowerCase();
    if (role === 'user') {
      userMessages += 1;
    } else if (role === 'assistant') {
      assistantMessages += 1;
    }
  }

  const persistedTotalIn = s?.tokens_in ?? 0;
  const persistedTotalOut = s?.tokens_out ?? 0;
  const persistedReasoning = s?.reasoning_tokens ?? 0;
  const persistedCR = s?.cache_read_tokens ?? 0;
  const persistedCW = s?.cache_write_tokens ?? 0;
  const persistedCost = s?.cost_usd ?? 0;

  const totalIn = persistedTotalIn + (live?.inputTokens ?? 0);
  const totalOut = persistedTotalOut + (live?.outputTokens ?? 0);
  const totalReasoning = persistedReasoning + (live?.reasoningTokens ?? 0);
  const totalCacheRead = persistedCR + (live?.cacheReadTokens ?? 0);
  const totalCacheWrite = persistedCW + (live?.cacheWriteTokens ?? 0);
  const costUSD = persistedCost + (live?.costUSD ?? 0);

  const hasLiveCtx = live !== null && live.contextTokens > 0;
  const lastCtxPersisted = s?.last_context_tokens ?? 0;
  const hasTelemetryCtx = hasLiveCtx || lastCtxPersisted > 0 || persistedTotalIn > 0;

  const contextUsed = resolveContextUsed({
    live,
    lastCtxPersisted,
    persistedTotalIn,
    fallbackEstimated: messagesEstTokens + scopedContextEstTokens,
  });

  const lastCacheRead = hasLiveCtx ? live.cacheReadTokens : (s?.last_cache_read_tokens ?? 0);
  const lastCacheWrite = hasLiveCtx ? live.cacheWriteTokens : (s?.last_cache_write_tokens ?? 0);
  const lastReasoning = hasLiveCtx ? live.reasoningTokens : (s?.last_reasoning_tokens ?? 0);
  const lastOutput = hasLiveCtx ? live.outputTokens : (s?.last_output_tokens ?? 0);
  const lastInput = hasLiveCtx
    ? Math.max(0, live.contextTokens - live.cacheReadTokens - live.cacheWriteTokens)
    : (s?.last_input_tokens ?? Math.max(0, contextUsed - lastCacheRead - lastCacheWrite));

  const limit = Math.max(1, input.contextLimit);
  const fillPct = Math.min(100, Math.round((contextUsed / limit) * 100));
  const cacheDenominator = totalIn;
  const cacheHitPct =
    totalCacheRead > 0 && cacheDenominator > 0
      ? Math.min(100, Math.round((totalCacheRead / cacheDenominator) * 100))
      : null;

  return {
    contextUsed,
    contextLimit: limit,
    maxOutput: input.maxOutput,
    fillPct,
    isEstimated: !hasTelemetryCtx,
    lastInput,
    lastCacheRead,
    lastCacheWrite,
    lastOutput,
    lastReasoning,
    totalIn,
    totalOut,
    totalReasoning,
    totalCacheRead,
    totalCacheWrite,
    totalTokens: totalIn + totalOut,
    cacheHitPct,
    costUSD,
    userMessages,
    assistantMessages,
    toolEventsCount: input.toolEventsCount ?? 0,
    scopedContextEstTokens,
    messagesEstTokens,
  };
}

export function formatUsdCost(cost: number): string {
  if (!Number.isFinite(cost) || cost <= 0) {
    return '—';
  }
  if (cost < 0.01) {
    return `$${cost.toFixed(4)}`;
  }
  return `$${cost.toFixed(2)}`;
}

export interface ParsedToolsConfig {
  readonly skills: Record<string, boolean>;
  readonly mcp: Record<string, boolean>;
}

function extractBoolMap(raw: unknown): Record<string, boolean> {
  const out: Record<string, boolean> = {};
  if (!isPlainRecord(raw)) {
    return out;
  }
  for (const [k, v] of Object.entries(raw)) {
    if (typeof v === 'boolean' && k.trim() !== '') {
      out[k.trim()] = v;
    }
  }
  return out;
}

export function parseToolsConfigJSON(raw: string | null | undefined): ParsedToolsConfig {
  const clean = (raw ?? '').trim();
  if (clean === '' || clean === '{}') {
    return { skills: {}, mcp: {} };
  }
  try {
    const parsed: unknown = JSON.parse(clean);
    if (!isPlainRecord(parsed)) {
      return { skills: {}, mcp: {} };
    }
    return {
      skills: extractBoolMap(parsed['skills']),
      mcp: extractBoolMap(parsed['mcp']),
    };
  } catch {
    return { skills: {}, mcp: {} };
  }
}

export interface ApplyToolsOverrideInput {
  readonly raw: string | null | undefined;
  readonly kind: 'skills' | 'mcp';
  readonly key: string;
  readonly nextEnabled: boolean;
  readonly defaultEnabled: boolean;
}

export function applyToolsConfigOverride(input: ApplyToolsOverrideInput): string {
  const parsed = parseToolsConfigJSON(input.raw);
  const nextSkills = { ...parsed.skills };
  const nextMcp = { ...parsed.mcp };
  const bucket = input.kind === 'skills' ? nextSkills : nextMcp;
  const cleanKey = input.key.trim();
  if (cleanKey !== '') {
    if (input.nextEnabled === input.defaultEnabled) {
      delete bucket[cleanKey];
    } else {
      bucket[cleanKey] = input.nextEnabled;
    }
  }
  const out: { skills?: Record<string, boolean>; mcp?: Record<string, boolean> } = {};
  if (Object.keys(nextSkills).length > 0) {
    out.skills = nextSkills;
  }
  if (Object.keys(nextMcp).length > 0) {
    out.mcp = nextMcp;
  }
  return JSON.stringify(out);
}
