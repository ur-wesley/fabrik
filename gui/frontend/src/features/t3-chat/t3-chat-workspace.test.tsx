import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import {
  STORAGE_T3_CHAT_LAST_PROJECT_KEY,
  STORAGE_T3_CHAT_LAST_THREAD_KEY,
} from '../../core/constants';
import { removeKey } from '../../core/storage';
import { resetEnvRuntimeForTest } from '../../lib/api/env-runtime';
import { chatGateApi, type ChatGateStatusView } from '../../lib/t3-chat/api';
import {
  clearChatSurfacePrefForTest,
  reloadT3ChatSettingsForTest,
  setT3GateState,
} from '../../lib/t3-chat/settings';
import { resetT3ChatStoreForTest } from '../../lib/t3-chat/store';
import { T3ChatWorkspace } from './t3-chat-workspace';

const testWindow = globalThis as unknown as { window: Record<string, unknown> };
const FRAME_URL = 'http://127.0.0.1:4567/embed/login?token=secret-token';

function status(overrides: Partial<ChatGateStatusView> = {}): ChatGateStatusView {
  return { state: 'ready', message: '', t3Version: '', webVersion: '', ...overrides };
}

const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));
const wait = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms));

function mountWorkspace(options: { readyTimeoutMs?: number } = {}) {
  const openedSettings: string[] = [];
  const state = {
    currentRepo: 'C:\\Repo',
    screen: 'chats',
    openTabs: [],
    recentRepos: [],
  } as unknown as AppState;
  const actions = {
    openSettings: (section?: string) => openedSettings.push(section ?? ''),
    setCurrentRepo: () => {},
  } as unknown as AppActions;
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppContext.Provider value={[state, actions] as const}>
        <T3ChatWorkspace active={true} readyTimeoutMs={options.readyTimeoutMs} />
      </AppContext.Provider>
    ),
    host,
  );
  return {
    host,
    openedSettings,
    dispose() {
      dispose();
      host.remove();
    },
  };
}

function byTestId(host: ParentNode, id: string): HTMLElement | null {
  return host.querySelector<HTMLElement>(`[data-testid="${id}"]`);
}

beforeEach(() => {
  Reflect.set(testWindow.window, '_wails', { environment: {} });
  clearChatSurfacePrefForTest();
  removeKey(STORAGE_T3_CHAT_LAST_THREAD_KEY);
  removeKey(STORAGE_T3_CHAT_LAST_PROJECT_KEY);
  reloadT3ChatSettingsForTest();
  resetT3ChatStoreForTest();
});

afterEach(() => {
  Reflect.deleteProperty(testWindow.window, '_wails');
  resetEnvRuntimeForTest();
  setT3GateState(null);
});

describe('T3ChatWorkspace states', () => {
  test('loading while Status is pending', async () => {
    const s = spyOn(chatGateApi, 'status').mockImplementation(() => new Promise(() => {}));
    const h = mountWorkspace();
    try {
      await flush();
      expect(byTestId(h.host, 't3-chat-loading')).not.toBeNull();
    } finally {
      s.mockRestore();
      h.dispose();
    }
  });

  test('no-web-build explains the folder setting and opens T3 engine settings', async () => {
    const s = spyOn(chatGateApi, 'status').mockResolvedValue(
      status({ state: 'no-web-build', message: 'No web build found' }),
    );
    const h = mountWorkspace();
    try {
      await flush();
      expect(byTestId(h.host, 't3-chat-no-web-build')?.textContent).toContain('No web build found');
      expect(byTestId(h.host, 't3-chat-no-web-build')?.textContent).toContain('apps/web/dist');
      byTestId(h.host, 't3-chat-open-settings')?.click();
      expect(h.openedSettings).toEqual(['provider']);
      expect(byTestId(h.host, 't3-chat-frame')).toBeNull();
    } finally {
      s.mockRestore();
      h.dispose();
    }
  });

  test('t3-not-installed links to the existing install settings', async () => {
    const s = spyOn(chatGateApi, 'status').mockResolvedValue(
      status({ state: 't3-not-installed', message: 'T3 Code is not installed' }),
    );
    const h = mountWorkspace();
    try {
      await flush();
      expect(byTestId(h.host, 't3-chat-not-installed')?.textContent).toContain(
        'T3 Code is not installed',
      );
      byTestId(h.host, 't3-chat-open-install')?.click();
      expect(h.openedSettings).toEqual(['provider']);
    } finally {
      s.mockRestore();
      h.dispose();
    }
  });

  test('t3-stopped starts T3 by itself and offers Start after a failure', async () => {
    const s = spyOn(chatGateApi, 'status').mockResolvedValue(
      status({ state: 't3-stopped', message: 'T3 Code is stopped' }),
    );
    const frame = spyOn(chatGateApi, 'frameURL').mockResolvedValueOnce(null);
    frame.mockResolvedValue(FRAME_URL);
    const h = mountWorkspace();
    try {
      await flush();
      await flush();
      expect(frame).toHaveBeenCalledTimes(1);
      expect(byTestId(h.host, 't3-chat-stopped')).not.toBeNull();
      byTestId(h.host, 't3-chat-start')?.click();
      await flush();
      expect(frame).toHaveBeenCalledTimes(2);
      const iframe = byTestId(h.host, 't3-chat-frame') as HTMLIFrameElement | null;
      expect(iframe).not.toBeNull();
      expect(iframe?.getAttribute('src')).toBe(FRAME_URL);
    } finally {
      s.mockRestore();
      frame.mockRestore();
      h.dispose();
    }
  });

  test('ready renders the iframe with the contract attributes and no sandbox', async () => {
    const s = spyOn(chatGateApi, 'status').mockResolvedValue(status());
    const frame = spyOn(chatGateApi, 'frameURL').mockResolvedValue(FRAME_URL);
    const h = mountWorkspace();
    try {
      await flush();
      await flush();
      expect(frame).toHaveBeenCalledTimes(1);
      const iframe = byTestId(h.host, 't3-chat-frame') as HTMLIFrameElement | null;
      expect(iframe).not.toBeNull();
      expect(iframe?.getAttribute('src')).toBe(FRAME_URL);
      expect(iframe?.getAttribute('allow')).toBe('clipboard-read; clipboard-write; microphone');
      expect(iframe?.getAttribute('referrerpolicy')).toBe('no-referrer');
      expect(iframe?.hasAttribute('sandbox')).toBe(false);
      // The one-time secret URL is only in the iframe src, never rendered as text.
      expect(h.host.textContent).not.toContain('secret-token');
    } finally {
      s.mockRestore();
      frame.mockRestore();
      h.dispose();
    }
  });

  test('version-mismatch shows a small notice above a working frame', async () => {
    const s = spyOn(chatGateApi, 'status').mockResolvedValue(
      status({
        state: 'version-mismatch',
        message: 'T3 version differs from the web build',
        t3Version: '1.2.0',
        webVersion: '1.1.0',
      }),
    );
    const frame = spyOn(chatGateApi, 'frameURL').mockResolvedValue(FRAME_URL);
    const h = mountWorkspace();
    try {
      await flush();
      await flush();
      const notice = byTestId(h.host, 't3-chat-version-notice');
      expect(notice?.textContent).toContain('T3 version differs from the web build');
      expect(byTestId(h.host, 't3-chat-frame')).not.toBeNull();
    } finally {
      s.mockRestore();
      frame.mockRestore();
      h.dispose();
    }
  });

  test('error shows Retry, which refreshes Status', async () => {
    const s = spyOn(chatGateApi, 'status').mockResolvedValue(
      status({ state: 'error', message: 'Gate crashed' }),
    );
    const h = mountWorkspace();
    try {
      await flush();
      expect(byTestId(h.host, 't3-chat-error')?.textContent).toContain('Gate crashed');
      const before = s.mock.calls.length;
      byTestId(h.host, 't3-chat-retry')?.click();
      await flush();
      expect(s.mock.calls.length).toBeGreaterThan(before);
    } finally {
      s.mockRestore();
      h.dispose();
    }
  });

  test('shows Retry when ready does not arrive in time and recovers on a late ready', async () => {
    const s = spyOn(chatGateApi, 'status').mockResolvedValue(status());
    const frame = spyOn(chatGateApi, 'frameURL').mockResolvedValue(FRAME_URL);
    const h = mountWorkspace({ readyTimeoutMs: 15 });
    try {
      await flush();
      await flush();
      const iframe = byTestId(h.host, 't3-chat-frame') as HTMLIFrameElement | null;
      if (iframe?.contentWindow == null) {
        // happy-dom iframes have no contentWindow; covered by the pure screen-state tests.
        return;
      }
      await wait(30);
      expect(byTestId(h.host, 't3-chat-frame-retry')).not.toBeNull();
      const fakeWindow = iframe.contentWindow;
      const readyEvent = new MessageEvent('message', {
        data: { source: 't3-chat', v: 1, type: 'ready' },
        origin: 'http://127.0.0.1:4567',
        source: fakeWindow as unknown as MessageEventSource,
      });
      window.dispatchEvent(readyEvent);
      await flush();
      expect(byTestId(h.host, 't3-chat-frame-retry')).toBeNull();
    } finally {
      s.mockRestore();
      frame.mockRestore();
      h.dispose();
    }
  });
});
