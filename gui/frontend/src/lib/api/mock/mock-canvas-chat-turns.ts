import type {
  CanvasACPSession,
  CanvasChangedFile,
  CanvasRewindPreview,
  CanvasRewindResult,
  CanvasTurnChanges,
} from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { boolArg, rawStrArg, strArg } from './helpers';

/** One mock turn checkpoint: the files it changed plus the diff those files produce. */
interface MockTurnState {
  files: CanvasChangedFile[];
  diff: string;
}

const MOCK_TURNS = new Map<string, MockTurnState>();
let mockForkCounter = 0;

function mockTurnKey(sessionID: string, userMessageID: string): string {
  return `${sessionID}:${userMessageID}`;
}

function demoTurnState(): MockTurnState {
  return {
    files: [
      { path: 'src/app.ts', status: 'M', adds: 2, dels: 1 },
      { path: 'src/util.ts', status: 'M', adds: 1, dels: 0 },
    ],
    diff: [
      'diff --git a/src/app.ts b/src/app.ts',
      '--- a/src/app.ts',
      '+++ b/src/app.ts',
      '@@ -1,3 +1,4 @@',
      ' export function main(): void {',
      '-  run();',
      '+  setup();',
      '+  run();',
      ' }',
      'diff --git a/src/util.ts b/src/util.ts',
      '--- a/src/util.ts',
      '+++ b/src/util.ts',
      '@@ -1 +1,2 @@',
      ' export const base = 1;',
      '+export const extra = 2;',
    ].join('\n'),
  };
}

/** The mock turn for a key, seeded once so the dev window shows a populated card. */
function mockTurn(sessionID: string, userMessageID: string): MockTurnState {
  const key = mockTurnKey(sessionID, userMessageID);
  const existing = MOCK_TURNS.get(key);
  if (existing !== undefined) {
    return existing;
  }
  const created = demoTurnState();
  MOCK_TURNS.set(key, created);
  return created;
}

/** Drops the undone paths from both the file list and the diff, the way the backend recomputes a turn. */
function dropTurnPaths(turn: MockTurnState, paths: ReadonlySet<string>): void {
  turn.files = turn.files.filter((file) => !paths.has(file.path));
  turn.diff = turn.diff
    .split('diff --git ')
    .filter((block) => block.trim() !== '')
    .filter((block) => {
      const path =
        block
          .slice(block.indexOf(' b/') + 3)
          .split('\n')[0]
          ?.trim() ?? '';
      return !paths.has(path);
    })
    .map((block) => `diff --git ${block}`)
    .join('');
}

function parsedPaths(raw: unknown): string[] {
  if (typeof raw !== 'string' || raw.trim() === '') {
    return [];
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    return Array.isArray(parsed)
      ? parsed.filter((item): item is string => typeof item === 'string')
      : [];
  } catch {
    return [];
  }
}

function mockSession(id: string, provider: string, model: string, title = ''): CanvasACPSession {
  const now = new Date().toISOString();
  return {
    id,
    board_id: 'cb-mock',
    provider,
    model,
    scope_json: '{}',
    provider_session_id: '',
    agent: 'canvas',
    access_mode: 'full',
    archived_at: '',
    title,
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
    created_at: now,
    last_message_at: now,
    message_count: 0,
    queue_paused: false,
    replay_pending: false,
    auto_continue: true,
    auto_continue_count: 0,
  };
}

export const CANVAS_CHAT_TURNS_MOCK_HANDLERS = {
  CanvasChatTurnChanges: (args: readonly unknown[]): CanvasTurnChanges => {
    const turn = mockTurn(strArg(args, 0, 'cas-mock'), rawStrArg(args, 1));
    return {
      available: turn.files.length > 0,
      files: turn.files.map((file) => ({ ...file })),
      diff: turn.diff,
      truncated: false,
      repo_root: '',
    };
  },
  CanvasChatUndoTurn: (args: readonly unknown[]): string[] => {
    const turn = mockTurn(strArg(args, 0, 'cas-mock'), rawStrArg(args, 1));
    const requested = parsedPaths(args[2]);
    const paths = new Set(requested.length === 0 ? turn.files.map((file) => file.path) : requested);
    const restored = turn.files.map((file) => file.path).filter((path) => paths.has(path));
    dropTurnPaths(turn, paths);
    return restored;
  },
  CanvasChatRewind: (args: readonly unknown[]): CanvasRewindResult => {
    const sessionID = strArg(args, 0, 'cas-mock');
    return {
      session: mockSession(sessionID, 'opencode', 'mock-default'),
      body: '',
      attachments_json: '',
      restored_paths: boolArg(args, 2)
        ? mockTurn(sessionID, rawStrArg(args, 1)).files.map((f) => f.path)
        : [],
      dropped_turns: 1,
    };
  },
  CanvasChatRewindPreview: (args: readonly unknown[]): CanvasRewindPreview => {
    const sessionID = strArg(args, 0, 'cas-mock');
    const turn = mockTurn(sessionID, rawStrArg(args, 1));
    return {
      has_checkpoint: turn.files.length > 0,
      dropped_turns: 1,
      files: turn.files.map((f) => ({ ...f })),
      repo_root: '',
    };
  },
  CanvasChatRestoreFilesFrom: (args: readonly unknown[]): string[] => {
    const sessionID = strArg(args, 0, 'cas-mock');
    return mockTurn(sessionID, rawStrArg(args, 1)).files.map((f) => f.path);
  },
  CanvasChatFork: (args: readonly unknown[]): CanvasACPSession => {
    mockForkCounter += 1;
    const parentID = strArg(args, 0, 'cas-mock');
    return mockSession(
      `cas-mock-fork-${mockForkCounter}`,
      'opencode',
      'mock-default',
      `${parentID} fork`,
    );
  },
  CanvasChatSetProvider: (args: readonly unknown[]): CanvasACPSession =>
    mockSession(
      strArg(args, 0, 'cas-mock'),
      strArg(args, 1, 'opencode'),
      strArg(args, 2, 'mock-default'),
    ),
  CanvasChatCompact: (args: readonly unknown[]): CanvasACPSession =>
    mockSession(strArg(args, 0, 'cas-mock'), 'opencode', 'mock-default'),
};
