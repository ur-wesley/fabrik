import { describe, expect, it } from 'bun:test';
import {
  activeTimeForSession,
  AUTO_TITLE_POLL_DELAYS_MS,
  buildStatusLabel,
  chatPinsKey,
  chatSessionTitle,
  compareChatThreadsDesc,
  deriveChatTitle,
  formatDiffStat,
  formatRelativeChatTime,
  isBuildThread,
  isSubagentThread,
  parsePins,
  providerBadgeVariant,
  serializePins,
  sessionParentId,
  shortBranchName,
  shortModelLabel,
  sanitizeAutoTitle,
  shouldFlipHoverCard,
  shouldRaiseHoverCard,
  togglePin,
  togglePinned,
  type ChatThreadItem,
} from './chats-types';

function makeThread(
  overrides: Partial<ChatThreadItem['session']> = {},
  thoughtTitle = '',
): ChatThreadItem {
  return {
    session: {
      id: 'cas-1',
      board_id: 'cb-1',
      provider: 'opencode',
      model: 'anthropic/claude-sonnet-4',
      scope_json: '[]',
      provider_session_id: '',
      title: '',
      created_at: '2026-11-22T14:00:00Z',
      last_message_at: '',
      message_count: 0,
      queue_paused: false,
      replay_pending: false,
      auto_continue: true,
      auto_continue_count: 0,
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
      tools_config_json: '{}',
      ...overrides,
    },
    boardId: 'cb-1',
    boardTitle: 'main',
    projectId: 'cp-1',
    projectTitle: 'fabrik',
    thoughtId: null,
    thoughtTitle,
    thoughtKind: 'thread',
    isHome: false,
  };
}

describe('deriveChatTitle', () => {
  it('returns empty string for whitespace', () => {
    expect(deriveChatTitle('  \n\t ')).toBe('');
  });

  it('strips markdown prefixes and collapses newlines', () => {
    expect(deriveChatTitle('# Fix login bug\n\n- Check cookie expiry')).toBe(
      'Fix login bug Check cookie expiry',
    );
  });

  it('strips leading @mention when prompt follows', () => {
    expect(deriveChatTitle('@planner Break down the chat relayout')).toBe(
      'Break down the chat relayout',
    );
  });

  it('keeps standalone @mention', () => {
    expect(deriveChatTitle('@planner')).toBe('@planner');
  });

  it('truncates long prompts at word boundary', () => {
    const out = deriveChatTitle(
      'Refactor the entire authentication middleware to support OAuth2 PKCE and refresh token rotation',
    );
    expect(out).toBe('Refactor the entire authentication middleware to…');
    expect(out.length).toBeLessThanOrEqual(53);
  });
});

describe('sanitizeAutoTitle', () => {
  it('returns empty string for whitespace', () => {
    expect(sanitizeAutoTitle('  \n ')).toBe('');
  });

  it('trims quotes and trailing period', () => {
    expect(sanitizeAutoTitle('"Auth Token Refresh Flow."')).toBe('Auth Token Refresh Flow');
    expect(sanitizeAutoTitle("'Fix Login Bug'")).toBe('Fix Login Bug');
  });

  it('keeps only the first line and collapses whitespace', () => {
    expect(sanitizeAutoTitle('Fix Login Bug\nSecond line')).toBe('Fix Login Bug');
    expect(sanitizeAutoTitle('  Fix   Login    Bug  ')).toBe('Fix Login Bug');
  });

  it('caps long titles at 52 runes', () => {
    const out = sanitizeAutoTitle(
      'Refactor The Entire Authentication Middleware To Support OAuth2 PKCE And Refresh Token Rotation',
    );
    expect(out).toBe('Refactor The Entire Authentication Middleware To');
    expect(Array.from(out).length).toBeLessThanOrEqual(52);
  });
});

describe('AUTO_TITLE_POLL_DELAYS_MS', () => {
  it('polls at least four times to cover the 10-30s LLM title window', () => {
    expect(AUTO_TITLE_POLL_DELAYS_MS.length).toBeGreaterThanOrEqual(4);
    expect(AUTO_TITLE_POLL_DELAYS_MS.toSorted((a, b) => a - b)).toEqual([
      ...AUTO_TITLE_POLL_DELAYS_MS,
    ]);
  });
});

describe('chatSessionTitle', () => {
  it('prefers custom session title over thoughtTitle', () => {
    expect(chatSessionTitle(makeThread({ title: 'Auth refactor' }, 'Thought A'))).toBe(
      'Auth refactor',
    );
  });

  it('falls back to thoughtTitle when session title is empty', () => {
    expect(chatSessionTitle(makeThread({ title: '' }, 'Thought A'))).toBe('Thought A');
  });

  it('falls back to Untitled thread instead of provider/model', () => {
    expect(chatSessionTitle(makeThread({ title: '' }, ''))).toBe('Untitled thread');
  });
});

describe('formatRelativeChatTime', () => {
  const now = Date.parse('2026-11-22T14:45:00Z');

  it('formats seconds as now', () => {
    expect(formatRelativeChatTime('2026-11-22T14:44:35Z', now)).toBe('now');
  });

  it('formats minutes and hours concisely', () => {
    expect(formatRelativeChatTime('2026-11-22T14:40:00Z', now)).toBe('5m');
    expect(formatRelativeChatTime('2026-11-22T11:45:00Z', now)).toBe('3h');
  });

  it('formats days concisely', () => {
    expect(formatRelativeChatTime('2026-11-21T14:45:00Z', now)).toBe('1d');
  });
});

describe('shortModelLabel', () => {
  it('strips vendor prefix when present', () => {
    expect(shortModelLabel('anthropic/claude-sonnet-4')).toBe('claude-sonnet-4');
  });

  it('returns plain model id unchanged', () => {
    expect(shortModelLabel('gpt-5')).toBe('gpt-5');
  });
});

describe('shouldFlipHoverCard', () => {
  it('keeps the card on the right when it fits', () => {
    expect(shouldFlipHoverCard(100, 1280)).toBe(false);
  });

  it('flips to the left when the card would overflow', () => {
    expect(shouldFlipHoverCard(1200, 1280)).toBe(true);
  });

  it('respects custom card width and gap', () => {
    expect(shouldFlipHoverCard(1000, 1280, 200, 8)).toBe(false);
    expect(shouldFlipHoverCard(1100, 1280, 200, 8)).toBe(true);
  });
});

describe('shouldRaiseHoverCard', () => {
  it('keeps the card below the row when it fits', () => {
    expect(shouldRaiseHoverCard(100, 800)).toBe(false);
  });

  it('raises the card when it would overflow the viewport bottom', () => {
    expect(shouldRaiseHoverCard(700, 800)).toBe(true);
  });

  it('respects custom height and gap', () => {
    expect(shouldRaiseHoverCard(500, 800, 200, 8)).toBe(false);
    expect(shouldRaiseHoverCard(650, 800, 200, 8)).toBe(true);
  });
});

describe('chatPinsKey', () => {
  it('scopes the key by project id', () => {
    expect(chatPinsKey('cp-1')).toBe('fabrik.chat-pins.cp-1');
  });

  it('falls back to default for blank project id', () => {
    expect(chatPinsKey('  ')).toBe('fabrik.chat-pins.default');
  });
});

describe('parsePins / serializePins / togglePin', () => {
  it('returns empty list for blank or invalid payloads', () => {
    expect(parsePins(null)).toEqual([]);
    expect(parsePins('')).toEqual([]);
    expect(parsePins('not-json')).toEqual([]);
    expect(parsePins('{"a":1}')).toEqual([]);
  });

  it('drops blanks and duplicates', () => {
    expect(parsePins('["a","","a","b"]')).toEqual(['a', 'b']);
  });

  it('round-trips through serializePins', () => {
    expect(parsePins(serializePins(['a', 'b']))).toEqual(['a', 'b']);
  });

  it('toggles membership', () => {
    expect(togglePin([], 'a')).toEqual(['a']);
    expect(togglePin(['a', 'b'], 'a')).toEqual(['b']);
    expect(togglePin(['a'], 'b')).toEqual(['a', 'b']);
  });
});

function ensureTestStorage(): void {
  const scope = globalThis as unknown as Record<string, unknown>;
  if (!('localStorage' in scope)) {
    const store = new Map<string, string>();
    scope['localStorage'] = {
      getItem: (key: string): string | null => (store.has(key) ? (store.get(key) as string) : null),
      setItem: (key: string, value: string): void => {
        store.set(key, value);
      },
      removeItem: (key: string): void => {
        store.delete(key);
      },
    };
  }
}

describe('togglePinned storage', () => {
  const projectId = 'test-pins-project';

  it('persists pins under the project key', () => {
    ensureTestStorage();
    localStorage.removeItem(chatPinsKey(projectId));
    expect(togglePinned(projectId, 'cas-1')).toEqual(['cas-1']);
    expect(togglePinned(projectId, 'cas-2')).toEqual(['cas-1', 'cas-2']);
    expect(togglePinned(projectId, 'cas-1')).toEqual(['cas-2']);
    localStorage.removeItem(chatPinsKey(projectId));
  });
});

describe('activeTimeForSession', () => {
  it('prefers last_message_at when set', () => {
    expect(
      activeTimeForSession({
        created_at: '2026-11-22T14:00:00Z',
        last_message_at: '2026-11-22T15:30:00Z',
      }),
    ).toBe('2026-11-22T15:30:00Z');
  });

  it('falls back to created_at when last_message_at is blank', () => {
    expect(
      activeTimeForSession({ created_at: '2026-11-22T14:00:00Z', last_message_at: '  ' }),
    ).toBe('2026-11-22T14:00:00Z');
    expect(activeTimeForSession({ created_at: '2026-11-22T14:00:00Z' })).toBe(
      '2026-11-22T14:00:00Z',
    );
  });
});

describe('compareChatThreadsDesc', () => {
  it('maps provider badge variants including antigravity and claude', () => {
    expect(providerBadgeVariant('opencode')).toBe('info');
    expect(providerBadgeVariant('cursor')).toBe('purple');
    expect(providerBadgeVariant('antigravity')).toBe('success');
    expect(providerBadgeVariant('claude')).toBe('warning');
  });

  it('sorts by last_message_at fallback created_at descending', () => {
    const older = makeThread({ id: 'cas-old', last_message_at: '2026-11-22T13:00:00Z' });
    const newer = makeThread({ id: 'cas-new', last_message_at: '2026-11-22T15:00:00Z' });
    expect([older, newer].toSorted(compareChatThreadsDesc).map((t) => t.session.id)).toEqual([
      'cas-new',
      'cas-old',
    ]);
  });
});

describe('isBuildThread', () => {
  it('matches build and verify thread kinds', () => {
    expect(isBuildThread({ thread_kind: 'build' })).toBe(true);
    expect(isBuildThread({ thread_kind: 'verify' })).toBe(true);
    expect(isBuildThread({ thread_kind: 'discuss' })).toBe(false);
  });

  it('matches the build agent fallback', () => {
    expect(isBuildThread({ agent: 'build' })).toBe(true);
    expect(isBuildThread({ agent: 'discuss' })).toBe(false);
  });
});

describe('buildStatusLabel', () => {
  it('labels review, verified, shipped, failed and needs-input states', () => {
    expect(buildStatusLabel('review')).toBe('Review');
    expect(buildStatusLabel('verified')).toBe('Verified');
    expect(buildStatusLabel('shipped')).toBe('Shipped');
    expect(buildStatusLabel('failed')).toBe('Failed');
    expect(buildStatusLabel('needs_input')).toBe('Needs input');
  });

  it('returns null for blank or unknown statuses', () => {
    expect(buildStatusLabel('')).toBeNull();
    expect(buildStatusLabel('unknown-state')).toBeNull();
  });
});

describe('isSubagentThread', () => {
  it('matches only the subagent thread kind', () => {
    expect(isSubagentThread({ thread_kind: 'subagent' })).toBe(true);
    expect(isSubagentThread({ thread_kind: '  SubAgent  ' })).toBe(true);
    expect(isSubagentThread({ thread_kind: 'discuss', parent_session_id: 'cas-parent' })).toBe(
      false,
    );
    expect(isSubagentThread({ thread_kind: 'build' })).toBe(false);
    expect(isSubagentThread({})).toBe(false);
  });
});

describe('sessionParentId / formatDiffStat / shortBranchName', () => {
  it('trims the parent session id', () => {
    expect(sessionParentId({ parent_session_id: '  cas-parent ' })).toBe('cas-parent');
    expect(sessionParentId({})).toBe('');
  });

  it('formats diff stats with explicit signs', () => {
    expect(formatDiffStat(84, 12)).toBe('+84 -12');
  });

  it('shortens worktree branches', () => {
    expect(shortBranchName('fabrik/chat-my-change-a1b2')).toBe('my-change');
  });
});
