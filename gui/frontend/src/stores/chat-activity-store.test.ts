import { Events } from '@wailsio/runtime';
import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { okAsync, type ResultAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../lib/api';
import { isSessionWorking } from './chat-activity';
import {
  hydrateActiveChatSessions,
  mountChatActivityCoordinator,
  useChatActivityStore,
} from './chat-activity-store';
import {
  CANVAS_EVENT_CHAT_DONE,
  CANVAS_EVENT_CHAT_ERROR,
  CANVAS_EVENT_CHAT_PATCH,
  type CanvasActiveChatSession,
} from '../types/canvas';

const REPO = 'C:\\Arbeit\\fabrik';

type Handler = (payload: { data?: unknown }) => void;

// A snapshot request that the test answers later, to interleave events with it.
function deferredResult(): {
  readonly pending: ResultAsync<CanvasActiveChatSession[], Error>;
  readonly resolve: (value: unknown) => void;
} {
  const { promise, resolve } = Promise.withResolvers<unknown>();
  return {
    pending: promise as unknown as ResultAsync<CanvasActiveChatSession[], Error>,
    resolve,
  };
}

let handlers: Map<string, Handler>;
let onSpy: { mockRestore(): void } | undefined;
let listSpy: ReturnType<typeof spyOn<typeof api, 'canvasChatListActiveSessions'>>;

function activeRow(sessionId: string): CanvasActiveChatSession {
  return {
    session_id: sessionId,
    board_id: 'board-1',
    repo_path: REPO,
    title: 'Remote chat',
    provider: 'opencode',
    started_at: '2026-12-02T10:00:00Z',
  } as CanvasActiveChatSession;
}

function emitPatch(sessionId: string, index = 0): void {
  const h = handlers.get(CANVAS_EVENT_CHAT_PATCH);
  if (h === undefined) throw new Error('patch handler not mounted');
  h({
    data: {
      session_id: sessionId,
      repo_path: REPO,
      index,
      event: { kind: 'text', reply: 'working' },
    },
  });
}

function emitDone(sessionId: string): void {
  handlers.get(CANVAS_EVENT_CHAT_DONE)?.({
    data: { session_id: sessionId, replies: [] },
  });
}

beforeEach(() => {
  handlers = new Map();
  onSpy = spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
    handlers.set(name, cb as Handler);
    return () => undefined;
  }) as unknown as { mockRestore(): void };
  // Default: the backend reports no active chats. Each test that needs more overrides it before mounting.
  listSpy = spyOn(api, 'canvasChatListActiveSessions').mockImplementation(() => okAsync([]));
  useChatActivityStore().resetForTests();
});

afterEach(() => {
  useChatActivityStore().resetForTests();
  listSpy.mockRestore();
  onSpy?.mockRestore();
  onSpy = undefined;
});

describe('chat activity store: chats started elsewhere', () => {
  it('a marker set locally during a snapshot request is not cleared by it', async () => {
    const deferred = deferredResult();
    listSpy.mockImplementation(() => deferred.pending);
    const run = hydrateActiveChatSessions();
    useChatActivityStore().markWorking('sess-local', true);
    deferred.resolve(okAsync([]));
    await run;
    expect(isSessionWorking(useChatActivityStore().activity(), 'sess-local')).toBe(true);
  });
  it('marks an unknown session active when its patch arrives', () => {
    const off = mountChatActivityCoordinator();
    try {
      emitPatch('sess-remote');
      expect(isSessionWorking(useChatActivityStore().activity(), 'sess-remote')).toBe(true);
    } finally {
      off();
    }
  });

  it('hydrates active sessions from the backend snapshot', async () => {
    listSpy.mockImplementation(() => okAsync([activeRow('sess-remote')]));
    await hydrateActiveChatSessions();
    const { activity, activeChatsByRepo } = useChatActivityStore();
    expect(isSessionWorking(activity(), 'sess-remote')).toBe(true);
    expect(Object.values(activeChatsByRepo()).reduce((a, b) => a + b, 0)).toBe(1);
  });

  it('clears a stale active marker that the snapshot no longer lists', async () => {
    const off = mountChatActivityCoordinator();
    try {
      emitPatch('sess-stale');
      await new Promise((resolve) => setTimeout(resolve, 0));
      listSpy.mockImplementation(() => okAsync([]));
      await hydrateActiveChatSessions();
      expect(isSessionWorking(useChatActivityStore().activity(), 'sess-stale')).toBe(false);
    } finally {
      off();
    }
  });

  it('keeps a session whose patch arrives while the snapshot request is in flight', async () => {
    const deferred = deferredResult();
    listSpy.mockImplementation(() => deferred.pending);
    const off = mountChatActivityCoordinator();
    try {
      const run = hydrateActiveChatSessions();
      emitPatch('sess-live');
      deferred.resolve(okAsync([]));
      await run;
      expect(isSessionWorking(useChatActivityStore().activity(), 'sess-live')).toBe(true);
    } finally {
      off();
    }
  });

  it('a done that lands during the request is not undone by the snapshot', async () => {
    const deferred = deferredResult();
    listSpy.mockImplementation(() => deferred.pending);
    const off = mountChatActivityCoordinator();
    try {
      emitPatch('sess-done');
      const run = hydrateActiveChatSessions();
      emitDone('sess-done');
      deferred.resolve(okAsync([activeRow('sess-done')]));
      await run;
      expect(isSessionWorking(useChatActivityStore().activity(), 'sess-done')).toBe(false);
    } finally {
      off();
    }
  });

  it('hydrates again on env:resync', async () => {
    listSpy.mockImplementation(() => okAsync([activeRow('sess-resync')]));
    const off = mountChatActivityCoordinator();
    try {
      const resync = handlers.get('env:resync');
      expect(resync).toBeDefined();
      resync?.({ data: undefined });
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(listSpy).toHaveBeenCalled();
      expect(isSessionWorking(useChatActivityStore().activity(), 'sess-resync')).toBe(true);
    } finally {
      off();
    }
  });
});

describe('chat activity store: a rejected send', () => {
  it('leaves the running turn working', () => {
    const off = mountChatActivityCoordinator();
    try {
      emitPatch('sess-run');
      handlers.get(CANVAS_EVENT_CHAT_ERROR)?.({
        data: { session_id: 'sess-run', turn_id: '', error: 'busy', rejected: true },
      });
      expect(isSessionWorking(useChatActivityStore().activity(), 'sess-run')).toBe(true);
    } finally {
      off();
    }
  });
});
