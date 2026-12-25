import { afterEach, describe, expect, it, mock, spyOn } from 'bun:test';
import { EMBED_CONFIG_KEY } from '../../lib/embed';
import { clearChatSurfacePrefForTest, setChatSurfacePref } from '../../lib/t3-chat/settings';
import {
  pendingT3Request,
  registerT3ChatNavigation,
  resetT3ChatStoreForTest,
} from '../../lib/t3-chat/store';
import {
  getActiveEnv,
  resetEnvRuntimeForTest,
  setActiveEnvForTest,
} from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import type { CanvasNavPatch } from '../../types/canvas';
import { resolvedCall } from '../environments/env-test-support';
import { LOCAL_ENV_ID } from '../environments/env-status';
import {
  DESKTOP_OPEN_CHAT_EVENT,
  PENDING_OPEN_CHAT_KEY,
  consumeCliDraft,
  pendingCliDraft,
  startOpenChatListener,
  type OpenChatListenerDeps,
  type OpenChatPayload,
} from './open-chat-handler';

interface Calls {
  readonly repos: string[];
  readonly canvas: CanvasNavPatch[];
  readonly screens: string[];
  switches: number;
}

function fakeDeps(overrides: Partial<OpenChatListenerDeps> = {}): {
  deps: OpenChatListenerDeps;
  calls: Calls;
  listeners: Map<string, (data: unknown) => void>;
} {
  const calls: Calls = { repos: [], canvas: [], screens: [], switches: 0 };
  const listeners = new Map<string, (data: unknown) => void>();
  const deps: OpenChatListenerDeps = {
    ready: () => Promise.resolve([]),
    on: (name, cb) => {
      listeners.set(name, cb);
      return () => listeners.delete(name);
    },
    setCurrentRepo: (repo) => {
      calls.repos.push(repo);
    },
    navigateCanvas: (patch) => {
      calls.canvas.push(patch);
    },
    setScreen: (screen) => {
      calls.screens.push(screen);
    },
    getActiveEnv: () => 'local',
    switchToLocalEnv: () => {
      calls.switches += 1;
    },
    ...overrides,
  };
  return { deps, calls, listeners };
}

const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

const PAYLOAD: OpenChatPayload = {
  repo_path: 'C:\\Arbeit\\fabrik',
  board_id: 'board-1',
  session_id: 'sess-1',
};

describe('open chat handler', () => {
  afterEach(() => {
    mock.restore();
    resetEnvRuntimeForTest();
    consumeCliDraft();
    window.sessionStorage.removeItem(PENDING_OPEN_CHAT_KEY);
    Reflect.deleteProperty(window, EMBED_CONFIG_KEY);
  });

  it('drains queued payloads on startup, then applies live desktop:open-chat events', async () => {
    const queued: OpenChatPayload = { ...PAYLOAD, draft_prompt: 'queued prompt' };
    const ready = mock(() => Promise.resolve([queued]));
    const { deps, calls, listeners } = fakeDeps({ ready });

    startOpenChatListener(deps);
    await flush();

    expect(ready).toHaveBeenCalledTimes(1);
    expect(calls.repos).toEqual(['C:\\Arbeit\\fabrik']);
    expect(calls.canvas).toEqual([{ boardId: 'board-1', sessionId: 'sess-1' }]);
    expect(calls.screens).toEqual(['chats']);
    expect(pendingCliDraft()).toEqual({
      boardId: 'board-1',
      sessionId: 'sess-1',
      prompt: 'queued prompt',
      provider: '',
      model: '',
      agent: '',
    });

    listeners.get(DESKTOP_OPEN_CHAT_EVENT)?.({
      repo_path: 'C:\\Arbeit\\other',
      board_id: 'board-2',
      session_id: 'sess-2',
    });
    expect(calls.repos).toEqual(['C:\\Arbeit\\fabrik', 'C:\\Arbeit\\other']);
    expect(calls.canvas).toEqual([
      { boardId: 'board-1', sessionId: 'sess-1' },
      { boardId: 'board-2', sessionId: 'sess-2' },
    ]);
    expect(calls.screens).toEqual(['chats', 'chats']);
  });

  it('skips current repo switching for a blank repo path and clears missing ids to null', async () => {
    const { deps, calls, listeners } = fakeDeps();
    startOpenChatListener(deps);
    await flush();

    listeners.get(DESKTOP_OPEN_CHAT_EVENT)?.({
      repo_path: '   ',
      board_id: '',
    });

    expect(calls.repos).toEqual([]);
    expect(calls.canvas).toEqual([{ boardId: null, sessionId: null }]);
    expect(calls.screens).toEqual(['chats']);
  });

  it('embedded: opens the T3 thread and stays on the current screen', async () => {
    Reflect.set(window, EMBED_CONFIG_KEY, {
      host: 't3',
      v: 1,
      parentOrigins: ['t3code://app'],
    });
    const post = spyOn(window, 'postMessage').mockImplementation(() => undefined);
    try {
      const { deps, calls, listeners } = fakeDeps();
      startOpenChatListener(deps);
      await flush();

      listeners.get(DESKTOP_OPEN_CHAT_EVENT)?.(PAYLOAD);

      expect(calls.repos).toEqual(['C:\\Arbeit\\fabrik']);
      expect(calls.canvas).toEqual([]);
      expect(calls.screens).toEqual([]);
      expect(post).toHaveBeenCalledWith(
        { source: 'fabrik', v: 1, type: 'open-thread', threadId: 'sess-1' },
        't3code://app',
      );
    } finally {
      post.mockRestore();
    }
  });

  it('leaves the draft empty when no draft fields are given', async () => {
    const { deps, listeners } = fakeDeps();
    startOpenChatListener(deps);
    await flush();

    listeners.get(DESKTOP_OPEN_CHAT_EVENT)?.(PAYLOAD);

    expect(pendingCliDraft()).toBeNull();
  });

  it('publishes a draft prefill once, with empty provider and model left to composer defaults', async () => {
    const { deps, listeners } = fakeDeps();
    startOpenChatListener(deps);
    await flush();

    listeners.get(DESKTOP_OPEN_CHAT_EVENT)?.({
      ...PAYLOAD,
      session_id: undefined,
      draft_prompt: '  explain this  ',
    });

    expect(pendingCliDraft()).toEqual({
      boardId: 'board-1',
      sessionId: null,
      prompt: '  explain this  ',
      provider: '',
      model: '',
      agent: '',
    });
    expect(consumeCliDraft()).toEqual({
      boardId: 'board-1',
      sessionId: null,
      prompt: '  explain this  ',
      provider: '',
      model: '',
      agent: '',
    });
    expect(pendingCliDraft()).toBeNull();
    expect(consumeCliDraft()).toBeNull();
  });

  it('carries an explicit provider, model and agent through the draft prefill', async () => {
    const { deps, listeners } = fakeDeps();
    startOpenChatListener(deps);
    await flush();

    listeners.get(DESKTOP_OPEN_CHAT_EVENT)?.({
      ...PAYLOAD,
      draft_prompt: 'plan this',
      draft_provider: 'claude',
      draft_model: 'claude-sonnet',
      draft_agent: 'architect',
    });

    expect(pendingCliDraft()).toEqual({
      boardId: 'board-1',
      sessionId: 'sess-1',
      prompt: 'plan this',
      provider: 'claude',
      model: 'claude-sonnet',
      agent: 'architect',
    });
  });

  it('stashes the request and switches to local while a remote env is active, then drains on the next local start', async () => {
    setActiveEnvForTest('remote-env');
    const setActive = spyOn(EnvironmentService, 'SetActive').mockImplementation(() =>
      resolvedCall(undefined),
    );
    const first = fakeDeps({
      getActiveEnv,
      switchToLocalEnv: () => EnvironmentService.SetActive(LOCAL_ENV_ID),
    });
    const stopFirst = startOpenChatListener(first.deps);
    await flush();

    first.listeners.get(DESKTOP_OPEN_CHAT_EVENT)?.({
      ...PAYLOAD,
      draft_prompt: 'hello',
    });
    await flush();

    expect(first.calls.repos).toEqual([]);
    expect(first.calls.canvas).toEqual([]);
    expect(first.calls.screens).toEqual([]);
    expect(pendingCliDraft()).toBeNull();
    expect(setActive).toHaveBeenCalledTimes(1);
    expect(setActive).toHaveBeenCalledWith(LOCAL_ENV_ID);
    const stored = JSON.parse(
      window.sessionStorage.getItem(PENDING_OPEN_CHAT_KEY) ?? 'null',
    ) as unknown;
    expect(stored).toMatchObject({ ...PAYLOAD, draft_prompt: 'hello' });
    stopFirst();

    // A start that is still on the remote env leaves the stash alone.
    const remoteAgain = fakeDeps({ getActiveEnv });
    const stopRemote = startOpenChatListener(remoteAgain.deps);
    await flush();
    expect(remoteAgain.calls.canvas).toEqual([]);
    expect(window.sessionStorage.getItem(PENDING_OPEN_CHAT_KEY)).not.toBeNull();
    stopRemote();

    // Once the app comes up on local, the stashed request applies once and is removed.
    setActiveEnvForTest('local');
    const second = fakeDeps({ getActiveEnv });
    const stopSecond = startOpenChatListener(second.deps);
    await flush();

    expect(second.calls.repos).toEqual(['C:\\Arbeit\\fabrik']);
    expect(second.calls.canvas).toEqual([{ boardId: 'board-1', sessionId: 'sess-1' }]);
    expect(second.calls.screens).toEqual(['chats']);
    expect(pendingCliDraft()).toEqual({
      boardId: 'board-1',
      sessionId: 'sess-1',
      prompt: 'hello',
      provider: '',
      model: '',
      agent: '',
    });
    expect(window.sessionStorage.getItem(PENDING_OPEN_CHAT_KEY)).toBeNull();
    expect(second.calls.switches).toBe(0);
    stopSecond();
  });
});

describe('open chat handler with T3 chat active', () => {
  it('opens the session id in the T3 frame through routeChatOpen', async () => {
    Reflect.set(window as unknown as Record<string, unknown>, '_wails', { environment: {} });
    setActiveEnvForTest('local');
    setChatSurfacePref('t3');
    resetT3ChatStoreForTest();
    const navigated: string[] = [];
    registerT3ChatNavigation(() => navigated.push('chats'));
    const { deps, listeners } = fakeDeps();
    try {
      startOpenChatListener(deps);
      await flush();
      listeners.get(DESKTOP_OPEN_CHAT_EVENT)?.({
        repo_path: 'C:/Arbeit/fabrik',
        board_id: 'b',
        session_id: 'thread-9',
      });
      await flush();
      expect(pendingT3Request()).toEqual({ type: 'open-thread', threadId: 'thread-9' });
      expect(navigated).toEqual(['chats']);
    } finally {
      registerT3ChatNavigation(null);
      resetT3ChatStoreForTest();
      clearChatSurfacePrefForTest();
      resetEnvRuntimeForTest();
      Reflect.deleteProperty(window as unknown as Record<string, unknown>, '_wails');
    }
  });
});
