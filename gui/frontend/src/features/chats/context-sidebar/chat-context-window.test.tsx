import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasACPSession, CanvasChatMessage } from '../../../types/canvas';
import { ChatContextWindow } from './chat-context-window';

function makeSession(overrides: Partial<CanvasACPSession> = {}): CanvasACPSession {
  return {
    id: 'cas-1',
    board_id: 'b1',
    provider: 'opencode',
    model: 'anthropic/claude-sonnet-4',
    scope_json: '[]',
    provider_session_id: 'oc-sess-99',
    thinking_level: 'high',
    agent: 'canvas',
    access_mode: 'full',
    archived_at: '',
    title: 'Test thread',
    tokens_in: 80_000,
    tokens_out: 3_200,
    reasoning_tokens: 600,
    cache_read_tokens: 40_000,
    cache_write_tokens: 4_000,
    cost_usd: 0.082,
    last_context_tokens: 50_000,
    last_input_tokens: 15_000,
    last_output_tokens: 900,
    last_reasoning_tokens: 150,
    last_cache_read_tokens: 30_000,
    last_cache_write_tokens: 5_000,
    tools_config_json: '{}',
    created_at: '2026-11-30T10:00:00Z',
    last_message_at: '2026-11-30T10:05:00Z',
    message_count: 2,
    queue_paused: false,
    replay_pending: false,
    auto_continue: true,
    auto_continue_count: 0,
    ...overrides,
  };
}

describe('ChatContextWindow component', () => {
  test('renders OpenChamber-style context fill, cache hit, reasoning, and cost', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const messages = [
      { id: 'm1', session_id: 'cas-1', role: 'user', body: 'inspect context', created_at: '' },
      { id: 'm2', session_id: 'cas-1', role: 'assistant', body: 'done', created_at: '' },
    ] as CanvasChatMessage[];

    const dispose = render(
      () => (
        <ChatContextWindow
          session={makeSession()}
          messages={messages}
          models={[{ id: 'anthropic/claude-sonnet-4', contextWindow: 200_000, maxOutput: 64_000 }]}
          filesCount={2}
          toolEventsCount={4}
          activeSkillsCount={3}
          activeMCPCount={2}
          estimatedPromptTokens={10}
          messageCount={2}
        />
      ),
      host,
    );
    try {
      const text = host.textContent ?? '';
      expect(text).toContain('Context window');
      expect(text).toContain('50.0k / 200k (25%)');
      expect(text).toContain('50%'); // cache hit: 40k / 80k
      expect(text).toContain('$0.08');
      expect(text).toContain('600'); // reasoning
      expect(text).toContain('3 skills · 2 MCP');
      expect(text).toContain('4 tool calls');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows draft summary when session is null', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatContextWindow
          session={null}
          activeSkillsCount={2}
          activeMCPCount={1}
          estimatedPromptTokens={0}
          messageCount={0}
        />
      ),
      host,
    );
    try {
      const text = host.textContent ?? '';
      expect(text).toContain('Draft thread');
      expect(text).toContain('2 skills');
      expect(text).toContain('1 MCP');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders Compact context button and calls onCompact', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let compactCalls = 0;
    const dispose = render(
      () => (
        <ChatContextWindow
          session={makeSession({ last_context_tokens: 140_000 })}
          messages={[]}
          models={[{ id: 'anthropic/claude-sonnet-4', contextWindow: 200_000, maxOutput: 64_000 }]}
          estimatedPromptTokens={0}
          messageCount={5}
          onCompact={() => {
            compactCalls += 1;
          }}
        />
      ),
      host,
    );
    try {
      const buttons = Array.from(host.querySelectorAll('button'));
      const compact = buttons.find((b) => (b.textContent ?? '').includes('Compact context'));
      expect(compact).toBeDefined();
      (compact as HTMLButtonElement).click();
      expect(compactCalls).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows the auto-compact hint instead of a near-limit warning and labels native compact', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatContextWindow
          session={makeSession({ last_context_tokens: 170_000, auto_compact_threshold: 150_000 })}
          messages={[]}
          models={[{ id: 'anthropic/claude-sonnet-4', contextWindow: 200_000, maxOutput: 64_000 }]}
          estimatedPromptTokens={0}
          messageCount={5}
          supportsNativeCompact={true}
          onCompact={() => {}}
        />
      ),
      host,
    );
    try {
      const text = host.textContent ?? '';
      expect(text).toContain('Compacts automatically at about 150,000 tokens.');
      expect(text).not.toContain('Near context limit');
      const buttons = Array.from(host.querySelectorAll('button'));
      expect(buttons.some((b) => (b.textContent ?? '').includes('Compact context'))).toBe(true);
      expect(buttons.some((b) => (b.textContent ?? '').includes('Reset & replay context'))).toBe(
        false,
      );
    } finally {
      dispose();
      host.remove();
    }
  });

  test('labels the fallback compact action as Reset & replay context when native compact is unsupported', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let compactCalls = 0;
    const dispose = render(
      () => (
        <ChatContextWindow
          session={makeSession({ last_context_tokens: 140_000 })}
          messages={[]}
          models={[{ id: 'anthropic/claude-sonnet-4', contextWindow: 200_000, maxOutput: 64_000 }]}
          estimatedPromptTokens={0}
          messageCount={5}
          supportsNativeCompact={false}
          onCompact={() => {
            compactCalls += 1;
          }}
        />
      ),
      host,
    );
    try {
      const buttons = Array.from(host.querySelectorAll('button'));
      const compact = buttons.find((b) => (b.textContent ?? '').includes('Reset & replay context'));
      expect(compact).toBeDefined();
      expect(buttons.some((b) => (b.textContent ?? '').includes('Compact context'))).toBe(false);
      (compact as HTMLButtonElement).click();
      expect(compactCalls).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows Compacting state while compacting', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatContextWindow
          session={makeSession({ last_context_tokens: 140_000 })}
          messages={[]}
          models={[{ id: 'anthropic/claude-sonnet-4', contextWindow: 200_000, maxOutput: 64_000 }]}
          estimatedPromptTokens={0}
          messageCount={5}
          onCompact={() => {}}
          compacting
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Compacting…');
      const buttons = Array.from(host.querySelectorAll('button'));
      const compact = buttons.find((b) => (b.textContent ?? '').includes('Compacting'));
      expect((compact as HTMLButtonElement | undefined)?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });
});
