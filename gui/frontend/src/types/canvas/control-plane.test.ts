import { describe, expect, it } from 'bun:test';
import type { CanvasACPSession } from './bindings';
import {
  sessionAutoContinue,
  sessionAutoContinueCount,
  sessionBaseBranch,
  sessionIsIsolated,
  sessionWorktreeBranch,
  sessionWorktreePath,
} from './control-plane';

function makeSession(overrides: Partial<CanvasACPSession> = {}): CanvasACPSession {
  return {
    id: 'cas-1',
    board_id: 'cb-1',
    provider: 'opencode',
    model: 'mock-default',
    scope_json: '{}',
    provider_session_id: '',
    tools_config_json: '{}',
    last_message_at: '',
    created_at: '',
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

describe('chat session control-plane helpers', () => {
  it('reads worktree fields with empty defaults', () => {
    const plain = makeSession();
    expect(sessionWorktreePath(plain)).toBe('');
    expect(sessionWorktreeBranch(plain)).toBe('');
    expect(sessionBaseBranch(plain)).toBe('');
    expect(sessionIsIsolated(plain)).toBe(false);

    const isolated = makeSession({
      worktree_path: '/repo/.fabrik/worktrees/chat-abc',
      worktree_branch: 'fabrik/chat-abc',
      base_branch: 'main',
    });
    expect(sessionWorktreePath(isolated)).toBe('/repo/.fabrik/worktrees/chat-abc');
    expect(sessionWorktreeBranch(isolated)).toBe('fabrik/chat-abc');
    expect(sessionBaseBranch(isolated)).toBe('main');
    expect(sessionIsIsolated(isolated)).toBe(true);
  });

  it('falls back to safe defaults for missing sessions', () => {
    expect(sessionWorktreePath(null)).toBe('');
    expect(sessionWorktreePath(undefined)).toBe('');
    expect(sessionWorktreeBranch(null)).toBe('');
    expect(sessionBaseBranch(undefined)).toBe('');
    expect(sessionAutoContinue(null)).toBe(true);
    expect(sessionAutoContinueCount(undefined)).toBe(0);
    expect(sessionIsIsolated(null)).toBe(false);
  });

  it('reads auto-continue state defaulting to on with zero turns', () => {
    expect(sessionAutoContinue(makeSession())).toBe(true);
    expect(sessionAutoContinueCount(makeSession())).toBe(0);
    const paused = makeSession({ auto_continue: false, auto_continue_count: 2 });
    expect(sessionAutoContinue(paused)).toBe(false);
    expect(sessionAutoContinueCount(paused)).toBe(2);
  });
});
