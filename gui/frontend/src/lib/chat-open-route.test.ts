import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { toast } from 'solid-sonner';
import { routeChatOpen, routeNewChat } from './chat-open-route';
import { resetEnvRuntimeForTest, setActiveEnvForTest } from './api/env-runtime';
import { T3ChatBridge } from './t3-chat/bridge';
import {
  clearChatSurfacePrefForTest,
  reloadT3ChatSettingsForTest,
  setChatSurfacePref,
  setT3GateState,
} from './t3-chat/settings';
import {
  pendingT3Request,
  registerT3ChatBridge,
  registerT3ChatNavigation,
  resetT3ChatStoreForTest,
  t3SelectedThreadId,
} from './t3-chat/store';
import { EMBED_CONFIG_KEY } from './embed';

const testWindow = globalThis as unknown as { window: Record<string, unknown> };

function setEmbedded(embedded: boolean): void {
  if (embedded) {
    Reflect.set(testWindow.window, EMBED_CONFIG_KEY, {
      host: 't3',
      v: 1,
      parentOrigins: ['t3code://app'],
    });
  } else {
    Reflect.deleteProperty(testWindow.window, EMBED_CONFIG_KEY);
  }
}

function enableT3() {
  Reflect.set(testWindow.window, '_wails', { environment: {} });
  setActiveEnvForTest('local');
  setChatSurfacePref('t3');
}

afterEach(() => {
  setEmbedded(false);
  Reflect.deleteProperty(testWindow.window, '_wails');
  resetEnvRuntimeForTest();
  clearChatSurfacePrefForTest();
  reloadT3ChatSettingsForTest();
  registerT3ChatBridge(null);
  registerT3ChatNavigation(null);
  resetT3ChatStoreForTest();
  setT3GateState(null);
});

describe('routeChatOpen', () => {
  test('not embedded: runs today’s navigation and posts nothing', () => {
    setEmbedded(false);
    const post = spyOn(window, 'postMessage').mockImplementation(() => undefined);
    let navigated = 0;
    try {
      const outcome = routeChatOpen({
        threadId: 'thread-1',
        navigate: () => {
          navigated += 1;
        },
      });
      expect(outcome).toBe('navigated');
      expect(navigated).toBe(1);
      expect(post).not.toHaveBeenCalled();
    } finally {
      post.mockRestore();
    }
  });

  test('embedded with a thread id: asks the host to open it and stays put', () => {
    setEmbedded(true);
    const post = spyOn(window, 'postMessage').mockImplementation(() => undefined);
    let navigated = 0;
    try {
      const outcome = routeChatOpen({
        threadId: 'thread-42',
        navigate: () => {
          navigated += 1;
        },
      });
      expect(outcome).toBe('opened-in-host');
      expect(navigated).toBe(0);
      expect(post).toHaveBeenCalledWith(
        { source: 'fabrik', v: 1, type: 'open-thread', threadId: 'thread-42' },
        't3code://app',
      );
    } finally {
      post.mockRestore();
    }
  });

  test('embedded without a thread id: stays, never navigates, and can toast', () => {
    setEmbedded(true);
    const post = spyOn(window, 'postMessage').mockImplementation(() => undefined);
    const message = spyOn(toast, 'message').mockImplementation(() => '');
    let navigated = 0;
    try {
      const outcome = routeChatOpen({
        threadId: null,
        navigate: () => {
          navigated += 1;
        },
        stayMessage: 'Work started',
      });
      expect(outcome).toBe('stayed');
      expect(navigated).toBe(0);
      expect(post).not.toHaveBeenCalled();
      expect(message).toHaveBeenCalledWith('Work started');
    } finally {
      post.mockRestore();
      message.mockRestore();
    }
  });
});

describe('routeChatOpen with T3 chat active', () => {
  test('goes to the chats screen and queues open-thread, never posting to a parent', () => {
    enableT3();
    const post = spyOn(window, 'postMessage').mockImplementation(() => undefined);
    const navigated: string[] = [];
    registerT3ChatNavigation(() => navigated.push('chats'));
    let classicNavigate = 0;
    try {
      const outcome = routeChatOpen({
        threadId: 'thread-42',
        navigate: () => {
          classicNavigate += 1;
        },
      });
      expect(outcome).toBe('opened-in-t3');
      expect(navigated).toEqual(['chats']);
      expect(classicNavigate).toBe(0);
      expect(pendingT3Request()).toEqual({ type: 'open-thread', threadId: 'thread-42' });
      expect(t3SelectedThreadId()).toBe('thread-42');
      expect(post).not.toHaveBeenCalled();
    } finally {
      post.mockRestore();
    }
  });

  test('keeps only the latest pending request before the frame is ready', () => {
    enableT3();
    registerT3ChatNavigation(() => {});
    routeChatOpen({ threadId: 'thread-1', navigate: () => {} });
    routeChatOpen({ threadId: 'thread-2', navigate: () => {} });
    expect(pendingT3Request()).toEqual({ type: 'open-thread', threadId: 'thread-2' });
  });

  test('pending request is sent when the bridge becomes ready', () => {
    enableT3();
    registerT3ChatNavigation(() => {});
    routeChatOpen({ threadId: 'thread-9', navigate: () => {} });
    const sent: { message: unknown; targetOrigin: string }[] = [];
    const target = {
      postMessage: (message: unknown, targetOrigin: string) => {
        sent.push({ message, targetOrigin });
      },
    };
    const bridge = new T3ChatBridge();
    bridge.attach(target, 'http://127.0.0.1:4567/embed/login?token=x');
    registerT3ChatBridge(bridge);
    expect(bridge.pendingRequest()).toEqual({ type: 'open-thread', threadId: 'thread-9' });
    bridge.handleMessage({
      data: { source: 't3-chat', v: 1, type: 'ready' },
      origin: 'http://127.0.0.1:4567',
      source: target,
    });
    expect(sent.map((entry) => entry.message)).toContainEqual({
      source: 'fabrik-host',
      v: 1,
      type: 'open-thread',
      threadId: 'thread-9',
    });
  });

  test('new chat sends new-thread with the project path', () => {
    enableT3();
    const navigated: string[] = [];
    registerT3ChatNavigation(() => navigated.push('chats'));
    const outcome = routeNewChat({ projectPath: 'C:\\Repo', navigate: () => {} });
    expect(outcome).toBe('opened-in-t3');
    expect(navigated).toEqual(['chats']);
    expect(pendingT3Request()).toEqual({ type: 'new-thread', projectPath: 'C:\\Repo' });
  });

  test('remote environments fall back to the classic navigation', () => {
    Reflect.set(testWindow.window, '_wails', { environment: {} });
    setActiveEnvForTest('remote-box');
    setChatSurfacePref('t3');
    let classicNavigate = 0;
    const outcome = routeChatOpen({
      threadId: 'thread-42',
      navigate: () => {
        classicNavigate += 1;
      },
    });
    expect(outcome).toBe('navigated');
    expect(classicNavigate).toBe(1);
    expect(pendingT3Request()).toBeNull();
  });
});
