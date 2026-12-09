import { describe, expect, test } from 'bun:test';
import type { AgentStreamEvent } from '../../../components/agent-stream/agent-stream-console';
import type { CanvasACPSession, CanvasChatMessage, CanvasThought } from '../../../types/canvas';
import {
  applySubagentModelOverride,
  applyToolsConfigOverride,
  collectSessionTouchedFiles,
  collectUnifiedContextFiles,
  computeSessionUsageSummary,
  estimateMessagesTokens,
  formatUsdCost,
  parseToolsConfigJSON,
  resolveBranchConstraints,
  resolveModelContextLimit,
  resolveScopedThoughts,
} from './chat-context-helpers';

const makeThought = (partial: Partial<CanvasThought> & { id: string }): CanvasThought => ({
  id: partial.id,
  board_id: partial.board_id ?? 'b1',
  branch_id: partial.branch_id ?? 'br1',
  kind: partial.kind ?? 'idea',
  title: partial.title ?? partial.id,
  body: partial.body ?? '',
  issue_id: partial.issue_id ?? '',
  issue_repo: partial.issue_repo ?? '',
  file_refs_json: partial.file_refs_json ?? '[]',
  meta_json: partial.meta_json ?? '{}',
  archived_at: '',
  created_at: '2026-11-24T00:00:00Z',
  updated_at: '2026-11-24T00:00:00Z',
});

describe('chat-context-helpers', () => {
  test('resolves multi-thought scope_json and branch constraints', () => {
    const t1 = makeThought({ id: 't1', branch_id: 'br1', file_refs_json: '["src/a.ts"]' });
    const t2 = makeThought({ id: 't2', branch_id: 'br1', file_refs_json: '["src/b.ts"]' });
    const c1 = makeThought({ id: 'c1', kind: 'constraint', branch_id: 'br1', title: 'No deps' });
    const c2 = makeThought({
      id: 'c2',
      kind: 'constraint',
      branch_id: 'br2',
      title: 'Other branch',
    });

    const sess = {
      id: 'cas-1',
      board_id: 'b1',
      provider: 'opencode',
      model: 'claude-sonnet-4',
      scope_json: '["t1","t2"]',
    } as CanvasACPSession;

    const scoped = resolveScopedThoughts(sess, null, [t1, t2, c1, c2]);
    expect(scoped.map((t) => t.id)).toEqual(['t1', 't2']);

    const constraints = resolveBranchConstraints(scoped, [t1, t2, c1, c2]);
    expect(constraints.map((t) => t.id)).toEqual(['c1']);
  });

  test('collects and deduplicates thought refs, @mentions, and attachments', () => {
    const t1 = makeThought({ id: 't1', file_refs_json: '["src/a.ts","src/shared.ts"]' });
    const messages = [
      {
        id: 'm1',
        session_id: 'cas-1',
        role: 'user',
        body: 'Check @src/shared.ts and @src/new.go please',
        attachments_json: JSON.stringify([{ name: 'trace.log' }]),
        created_at: '2026-11-24T00:00:00Z',
      },
    ] as CanvasChatMessage[];

    const files = collectUnifiedContextFiles([t1], messages);
    expect(files).toEqual([
      { path: 'src/a.ts', source: 'thought' },
      { path: 'src/shared.ts', source: 'thought' },
      { path: 'src/new.go', source: 'mention' },
      { path: 'trace.log', source: 'attachment' },
    ]);

    expect(estimateMessagesTokens(messages)).toBe(Math.ceil((messages[0]?.body ?? '').length / 4));
  });

  test('resolves model context limits from metadata and model families', () => {
    expect(
      resolveModelContextLimit('custom/foo', 'opencode', [
        { id: 'custom/foo', contextWindow: 512_000, maxOutput: 32_000 },
      ]),
    ).toEqual({ contextWindow: 512_000, maxOutput: 32_000 });
    expect(resolveModelContextLimit('anthropic/claude-sonnet-4#high', 'opencode')).toEqual({
      contextWindow: 200_000,
      maxOutput: 64_000,
    });
    expect(resolveModelContextLimit('gemini-4-hydrogen-high', 'antigravity')).toEqual({
      contextWindow: 1_000_000,
      maxOutput: 65_536,
    });
  });

  test('computes last-turn context fill separately from cumulative session totals', () => {
    const sess = {
      id: 'cas-1',
      board_id: 'b1',
      provider: 'opencode',
      model: 'anthropic/claude-sonnet-4',
      scope_json: '[]',
      provider_session_id: 'oc-1',
      tokens_in: 120_000,
      tokens_out: 4_500,
      reasoning_tokens: 900,
      cache_read_tokens: 60_000,
      cache_write_tokens: 5_000,
      cost_usd: 0.145,
      last_context_tokens: 40_000,
      last_input_tokens: 10_000,
      last_output_tokens: 800,
      last_reasoning_tokens: 200,
      last_cache_read_tokens: 28_000,
      last_cache_write_tokens: 2_000,
      tools_config_json: '{}',
      created_at: '',
      last_message_at: '',
      message_count: 4,
    } as CanvasACPSession;

    const summary = computeSessionUsageSummary({
      session: sess,
      messages: [
        { id: 'm1', session_id: 'cas-1', role: 'user', body: 'hi', created_at: '' },
        { id: 'm2', session_id: 'cas-1', role: 'assistant', body: 'hello', created_at: '' },
      ] as CanvasChatMessage[],
      scopedThoughts: [],
      constraints: [],
      contextLimit: 200_000,
      maxOutput: 64_000,
      toolEventsCount: 3,
    });

    expect(summary.contextUsed).toBe(40_000);
    expect(summary.fillPct).toBe(20);
    expect(summary.isEstimated).toBe(false);
    expect(summary.totalIn).toBe(120_000);
    expect(summary.totalOut).toBe(4_500);
    expect(summary.totalReasoning).toBe(900);
    expect(summary.cacheHitPct).toBe(50);
    expect(formatUsdCost(summary.costUSD)).toBe('$0.14');
    expect(summary.userMessages).toBe(1);
    expect(summary.assistantMessages).toBe(1);
    expect(summary.toolEventsCount).toBe(3);
  });

  test('applies and clears minimal tools_config_json overrides', () => {
    const step1 = applyToolsConfigOverride({
      raw: '{}',
      kind: 'skills',
      key: 'tdd',
      nextEnabled: true,
      defaultEnabled: false,
    });
    expect(step1).toBe('{"skills":{"tdd":true}}');
    const step2 = applyToolsConfigOverride({
      raw: step1,
      kind: 'mcp',
      key: 'fabrik',
      nextEnabled: false,
      defaultEnabled: true,
    });
    expect(step2).toBe('{"skills":{"tdd":true},"mcp":{"fabrik":false}}');
    const cleared = applyToolsConfigOverride({
      raw: applyToolsConfigOverride({
        raw: step2,
        kind: 'skills',
        key: 'tdd',
        nextEnabled: false,
        defaultEnabled: false,
      }),
      kind: 'mcp',
      key: 'fabrik',
      nextEnabled: true,
      defaultEnabled: true,
    });
    expect(cleared).toBe('{}');
  });

  test('parses subagent_models alongside skills and MCP overrides', () => {
    const parsed = parseToolsConfigJSON(
      '{"skills":{"tdd":true},"mcp":{"fabrik":false},"subagent_models":{"builder":"opencode:opencode-go/glm-5","explore":"fast","unknown-agent":"x"}}',
    );
    expect(parsed.skills).toEqual({ tdd: true });
    expect(parsed.mcp).toEqual({ fabrik: false });
    expect(parsed.subagentModels).toEqual({
      builder: 'opencode:opencode-go/glm-5',
      explore: 'fast',
    });
  });

  test('sets and clears per-thread subagent model overrides', () => {
    const base = '{"skills":{"tdd":true},"mcp":{"fabrik":false}}';
    const set = applySubagentModelOverride({
      raw: base,
      agent: 'Builder',
      nextModel: 'opencode:opencode-go/glm-5',
    });
    expect(set).toBe(
      '{"skills":{"tdd":true},"mcp":{"fabrik":false},"subagent_models":{"builder":"opencode:opencode-go/glm-5"}}',
    );
    expect(applySubagentModelOverride({ raw: set, agent: 'builder', nextModel: '' })).toBe(base);
    expect(
      applySubagentModelOverride({
        raw: set,
        agent: 'builder',
        nextModel: 'cursor:gpt-5',
        globalDefault: 'cursor:gpt-5',
      }),
    ).toBe(base);
  });

  test('preserves subagent_models when toggling skills and MCP servers', () => {
    const raw = applySubagentModelOverride({
      raw: '{}',
      agent: 'builder',
      nextModel: 'opencode:opencode-go/glm-5',
    });
    expect(raw).toBe('{"subagent_models":{"builder":"opencode:opencode-go/glm-5"}}');
    const withSkill = applyToolsConfigOverride({
      raw,
      kind: 'skills',
      key: 'tdd',
      nextEnabled: true,
      defaultEnabled: false,
    });
    expect(withSkill).toBe(
      '{"skills":{"tdd":true},"subagent_models":{"builder":"opencode:opencode-go/glm-5"}}',
    );
    const withMcp = applyToolsConfigOverride({
      raw: withSkill,
      kind: 'mcp',
      key: 'fabrik',
      nextEnabled: false,
      defaultEnabled: true,
    });
    expect(withMcp).toBe(
      '{"skills":{"tdd":true},"mcp":{"fabrik":false},"subagent_models":{"builder":"opencode:opencode-go/glm-5"}}',
    );
  });

  test('collects session-touched files from edits, artifacts, and locations', () => {
    const events = [
      {
        id: 'e1',
        kind: 'tool_end',
        body: '',
        edit: { path: 'src/a.ts', operation: 'create', adds: 10, dels: 0, start_line: 3 },
      },
      {
        id: 'e2',
        kind: 'tool_end',
        body: '',
        edit: { path: 'src/a.ts', operation: 'update', adds: 2, dels: 1 },
      },
      {
        id: 'e3',
        kind: 'tool_end',
        body: '',
        artifact: { path: 'docs/plan.md', operation: 'update' },
      },
      {
        id: 'e4',
        kind: 'tool_end',
        body: '',
        locations: [{ path: 'src/b.ts', start_line: 42 }],
      },
      {
        id: 'e5',
        kind: 'tool_end',
        body: '',
        edit: { path: 'src/c.ts', operation: 'update', adds: 1, dels: 1 },
        locations: [{ path: 'src/c.ts', start_line: 7 }],
      },
    ] as unknown as readonly AgentStreamEvent[];

    const touched = collectSessionTouchedFiles(events);
    expect(touched).toEqual([
      { path: 'src/a.ts', source: 'edited', adds: 12, dels: 1, lastLine: 3 },
      { path: 'docs/plan.md', source: 'edited' },
      { path: 'src/b.ts', source: 'read', lastLine: 42 },
      { path: 'src/c.ts', source: 'edited', adds: 1, dels: 1 },
    ]);
  });

  test('merges touched files ahead of thought/mention/attachment without duplicates', () => {
    const t1 = makeThought({ id: 't1', file_refs_json: '["src/a.ts","src/shared.ts"]' });
    const messages = [
      {
        id: 'm1',
        session_id: 'cas-1',
        role: 'user',
        body: 'Check @src/shared.ts and @src/new.go please',
        attachments_json: JSON.stringify([{ name: 'trace.log' }]),
        created_at: '2026-11-24T00:00:00Z',
      },
    ] as CanvasChatMessage[];
    const events = [
      {
        id: 'e1',
        kind: 'tool_end',
        body: '',
        edit: { path: 'src/shared.ts', operation: 'update', adds: 4, dels: 2 },
      },
    ] as unknown as readonly AgentStreamEvent[];

    const files = collectUnifiedContextFiles([t1], messages, events);
    expect(files).toEqual([
      { path: 'src/shared.ts', source: 'edited', adds: 4, dels: 2 },
      { path: 'src/a.ts', source: 'thought' },
      { path: 'src/new.go', source: 'mention' },
      { path: 'trace.log', source: 'attachment' },
    ]);
  });
});
