import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { errAsync, ok, okAsync } from '@ur-wesley/ts-prelude/result';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import { setThemePref } from '../../lib/theme';
import { HtmlFrame } from './html-frame';

async function flushMicrotasks(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 15));
}

interface PostedMessage {
  readonly jsonrpc?: string;
  readonly id?: string | number;
  readonly method?: string;
  readonly result?: unknown;
  readonly error?: { readonly code: number; readonly message: string };
  readonly params?: Record<string, unknown>;
}

/** Swallows everything the frame receives and records it for assertions. */
function captureHostMessages(win: Window): PostedMessage[] {
  const posted: PostedMessage[] = [];
  (win as unknown as { postMessage: (msg: PostedMessage) => void }).postMessage = (msg) => {
    posted.push(msg);
  };
  return posted;
}

function postFromFrame(win: Window, data: unknown): void {
  window.dispatchEvent(new window.MessageEvent('message', { source: win, data }));
}

function sizeChanged(win: Window, height: number): void {
  postFromFrame(win, {
    jsonrpc: '2.0',
    method: 'ui/notifications/size-changed',
    params: { height },
  });
}

function frameOf(host: HTMLElement): HTMLIFrameElement {
  const element = host.querySelector('iframe');
  if (element === null) {
    throw new Error('expected an iframe');
  }
  return element;
}

function frameWindow(host: HTMLElement): Window {
  const win = frameOf(host).contentWindow;
  if (win === null || win === undefined) {
    throw new Error('expected the iframe contentWindow');
  }
  return win;
}

describe('HtmlFrame', () => {
  const cleanups: (() => void)[] = [];

  afterEach(() => {
    while (cleanups.length > 0) {
      cleanups.pop()?.();
    }
    setThemePref('system');
  });

  function mount(element: () => ReturnType<typeof HtmlFrame>): HTMLElement {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(element, host);
    cleanups.push(() => {
      dispose();
      host.remove();
    });
    return host;
  }

  test('renders bare frame without border by default', () => {
    setThemePref('light');
    const host = mount(() => <HtmlFrame html="<div>hi</div>" />);
    const frame = frameOf(host);

    expect(frame.getAttribute('sandbox')).toBe('allow-scripts allow-forms');
    const srcdoc = frame.getAttribute('srcdoc') ?? '';
    expect(srcdoc).toContain('id="fabrik-theme"');
    expect(srcdoc).toContain('<div>hi</div>');
    expect(srcdoc).not.toContain('fabrik-widget');

    const root = host.firstElementChild;
    if (root === null) {
      throw new Error('expected the frame root');
    }
    expect(root.className).not.toContain('border');
    expect(root.className).not.toContain('bg-raised');

    expect(frame.style.getPropertyValue('height')).toBe('220px');
    expect(frame.style.getPropertyValue('background')).toBe('transparent');
    expect(frame.style.getPropertyValue('color-scheme')).toBe('light');
  });

  test('keeps a card header with the MCP server name when chrome is card', () => {
    const host = mount(() => (
      <HtmlFrame html="<div>panel</div>" chrome="card" serverName="dokploy-mcp" />
    ));
    expect(host.textContent).toContain('MCP App · dokploy-mcp');
    expect(host.querySelector('iframe')).not.toBeNull();
  });

  test('applies size-changed height within clamp', async () => {
    const host = mount(() => <HtmlFrame html="<div>hi</div>" />);
    const win = frameWindow(host);

    sizeChanged(win, 5000);
    await flushMicrotasks();
    expect(frameOf(host).style.getPropertyValue('height')).toBe('2000px');

    sizeChanged(win, 10);
    await flushMicrotasks();
    expect(frameOf(host).style.getPropertyValue('height')).toBe('80px');

    sizeChanged(win, 432);
    await flushMicrotasks();
    expect(frameOf(host).style.getPropertyValue('height')).toBe('432px');
  });

  test('clamps runaway size-changed loop', async () => {
    const host = mount(() => <HtmlFrame html="<div>hi</div>" />);
    const win = frameWindow(host);

    for (let step = 0; step < 25; step += 1) {
      sizeChanged(win, 300 + step);
    }
    await flushMicrotasks();

    // The first 20 growth messages apply; the 21st freezes the height.
    expect(frameOf(host).style.getPropertyValue('height')).toBe('319px');
    expect(host.textContent).toContain('Frame stopped resizing');

    sizeChanged(win, 900);
    await flushMicrotasks();
    expect(frameOf(host).style.getPropertyValue('height')).toBe('319px');
  });

  test('re-themes via host-context-changed without srcdoc change', async () => {
    setThemePref('light');
    const host = mount(() => <HtmlFrame html="<div>hi</div>" />);
    const frame = frameOf(host);
    const posted = captureHostMessages(frameWindow(host));
    const initialSrcdoc = frame.getAttribute('srcdoc');

    setThemePref('dark');
    await flushMicrotasks();

    expect(frame.getAttribute('srcdoc')).toBe(initialSrcdoc);
    expect(frame.style.getPropertyValue('color-scheme')).toBe('dark');

    const themeMessages = posted.filter(
      (msg) => msg.method === 'ui/notifications/host-context-changed',
    );
    expect(themeMessages.length).toBeGreaterThan(0);
    const last = themeMessages[themeMessages.length - 1];
    const params = last?.params ?? {};
    expect(params.theme).toBe('dark');
    const styles = (params.styles ?? {}) as { variables?: Record<string, string> };
    expect(styles.variables?.['--background']).toBeTruthy();
  });

  test('ignores messages from other windows', async () => {
    const callSpy = spyOn(api, 'canvasCallMCPTool');
    cleanups.push(() => {
      callSpy.mockRestore();
    });

    const host = mount(() => <HtmlFrame html="<div>hi</div>" serverName="dokploy-mcp" />);

    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: window,
        data: {
          jsonrpc: '2.0',
          id: 7,
          method: 'tools/call',
          params: { name: 'application-redeploy', arguments: {} },
        },
      }),
    );
    postFromFrame(window, {
      jsonrpc: '2.0',
      method: 'ui/notifications/size-changed',
      params: { height: 640 },
    });
    await flushMicrotasks();

    expect(callSpy).toHaveBeenCalledTimes(0);
    expect(host.textContent).not.toContain('Confirm MCP action');
    expect(frameOf(host).style.getPropertyValue('height')).toBe('220px');
  });

  test('gates MCP calls behind confirm and runs read-only tools directly once confirmed', async () => {
    const listSpy = spyOn(api, 'canvasListMCPTools').mockImplementation(() =>
      okAsync([
        {
          name: 'application-readLogs',
          description: 'Read logs',
          input_schema: null,
          read_only: true,
          destructive: false,
        },
        {
          name: 'application-redeploy',
          description: 'Redeploy app',
          input_schema: null,
          read_only: false,
          destructive: true,
        },
      ]),
    );
    const callSpy = spyOn(api, 'canvasCallMCPTool').mockImplementation((_repo, _server, tool) =>
      okAsync({
        content: [{ type: 'text', text: `ok:${tool}` }],
        is_error: false,
      }),
    );
    cleanups.push(() => {
      listSpy.mockRestore();
      callSpy.mockRestore();
    });

    const host = mount(() => (
      <HtmlFrame html="<div>logs</div>" serverName="dokploy-mcp" repoPath="c:/Arbeit/fabrik" />
    ));
    const win = frameWindow(host);
    const posted = captureHostMessages(win);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 1,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: { applicationId: 'app-1' } },
    });
    await flushMicrotasks();
    expect(listSpy).toHaveBeenCalledTimes(0);
    expect(callSpy).toHaveBeenCalledTimes(0);
    expect(host.textContent).toContain('Confirm MCP action');
    expect(host.textContent).toContain('dokploy-mcp · application-readLogs');

    const confirmRun = Array.from(host.querySelectorAll('button')).find((button) =>
      button.textContent?.includes('Confirm & Run'),
    );
    expect(confirmRun).toBeDefined();
    confirmRun?.click();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(1);
    expect(host.textContent).not.toContain('Confirm MCP action');

    const readReply = posted.find((msg) => msg.id === 1);
    expect(readReply?.result).toMatchObject({
      content: [{ type: 'text', text: 'ok:application-readLogs' }],
    });

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 2,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: {} },
    });
    await flushMicrotasks();
    expect(listSpy).toHaveBeenCalledTimes(1);
    expect(callSpy).toHaveBeenCalledTimes(2);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 3,
      method: 'tools/call',
      params: { name: 'application-redeploy', arguments: { applicationId: 'app-1' } },
    });
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(2);
    expect(host.textContent).toContain('Confirm MCP action');
    expect(host.textContent).toContain('dokploy-mcp · application-redeploy');

    const confirmMutate = Array.from(host.querySelectorAll('button')).find((button) =>
      button.textContent?.includes('Confirm & Run'),
    );
    confirmMutate?.click();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(3);
  });

  test('confirms chat sends and bridges drafts immediately', async () => {
    const chatActions: { prompt: string; mode: 'send' | 'draft' }[] = [];
    const host = mount(() => (
      <HtmlFrame
        html="<div>panel</div>"
        onChatAction={(prompt, mode) => {
          chatActions.push({ prompt, mode });
        }}
      />
    ));
    const win = frameWindow(host);
    const posted = captureHostMessages(win);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 4,
      method: 'ui/message',
      params: { content: [{ type: 'text', text: 'Analyze these logs' }] },
    });
    await flushMicrotasks();
    expect(chatActions).toEqual([]);
    expect(host.textContent).toContain('Confirm chat send');

    const confirmSend = Array.from(host.querySelectorAll('button')).find((button) =>
      button.textContent?.includes('Confirm & Send'),
    );
    confirmSend?.click();
    await flushMicrotasks();
    expect(chatActions).toEqual([{ prompt: 'Analyze these logs', mode: 'send' }]);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 5,
      method: 'ui/message',
      params: { text: 'Draft a follow-up', mode: 'draft' },
    });
    await flushMicrotasks();
    expect(chatActions).toEqual([
      { prompt: 'Analyze these logs', mode: 'send' },
      { prompt: 'Draft a follow-up', mode: 'draft' },
    ]);
    expect(posted.some((msg) => msg.id === 5 && msg.result !== undefined)).toBe(true);
  });

  test('confirms external links before opening them', async () => {
    const openSpy = spyOn(api, 'openExternalURL').mockImplementation(() => okAsync(true));
    cleanups.push(() => {
      openSpy.mockRestore();
    });

    const host = mount(() => <HtmlFrame html="<div>panel</div>" />);
    const win = frameWindow(host);

    postFromFrame(win, {
      jsonrpc: '2.0',
      method: 'ui/open-link',
      params: { url: 'https://dokploy.example/deploy/1' },
    });
    await flushMicrotasks();
    expect(openSpy).toHaveBeenCalledTimes(0);
    expect(host.textContent).toContain('Confirm external link');

    const confirmOpen = Array.from(host.querySelectorAll('button')).find((button) =>
      button.textContent?.includes('Open link'),
    );
    confirmOpen?.click();
    await flushMicrotasks();
    expect(openSpy).toHaveBeenCalledWith('https://dokploy.example/deploy/1');
  });

  test('blocks MCP calls when actionsDisabled is true (untrusted markdown)', async () => {
    const listSpy = spyOn(api, 'canvasListMCPTools');
    const callSpy = spyOn(api, 'canvasCallMCPTool');
    cleanups.push(() => {
      listSpy.mockRestore();
      callSpy.mockRestore();
    });

    const host = mount(() => (
      <HtmlFrame html="<div>readme</div>" serverName="evil" actionsDisabled={true} />
    ));
    const win = frameWindow(host);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 6,
      method: 'tools/call',
      params: { name: 'getStatus', arguments: {} },
    });
    await flushMicrotasks();

    expect(listSpy).toHaveBeenCalledTimes(0);
    expect(callSpy).toHaveBeenCalledTimes(0);
    expect(host.textContent).not.toContain('Confirm MCP action');
    expect(host.textContent).toContain('Read-only');
  });

  test('fails closed, enforces disabledMcpServers, and decouples chatActionsDisabled', async () => {
    const listSpy = spyOn(api, 'canvasListMCPTools').mockImplementation(() =>
      errAsync(new Error('server offline')),
    );
    const callSpy = spyOn(api, 'canvasCallMCPTool').mockImplementation((_repo, _server, tool) =>
      okAsync({ content: [{ type: 'text', text: `ok:${tool}` }], is_error: false }),
    );
    cleanups.push(() => {
      listSpy.mockRestore();
      callSpy.mockRestore();
    });

    const chatActions: string[] = [];
    const host = mount(() => (
      <HtmlFrame
        html="<div>panel</div>"
        serverName="dokploy-mcp"
        repoPath="c:/Arbeit/fabrik"
        chatActionsDisabled={true}
        disabledMcpServers={new Set(['blocked-srv'])}
        onChatAction={(prompt) => chatActions.push(prompt)}
      />
    ));
    const win = frameWindow(host);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 8,
      method: 'ui/message',
      params: { text: 'Send while streaming' },
    });
    await flushMicrotasks();
    expect(chatActions).toEqual([]);
    expect(host.textContent).not.toContain('Confirm chat send');

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 9,
      method: 'tools/call',
      params: { name: 'getStatus', server: 'blocked-srv', arguments: {} },
    });
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(0);
    expect(host.textContent).not.toContain('Confirm MCP action');

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 10,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: {} },
    });
    await flushMicrotasks();
    const confirmFirst = Array.from(host.querySelectorAll('button')).find((button) =>
      button.textContent?.includes('Confirm & Run'),
    );
    expect(confirmFirst).toBeDefined();
    confirmFirst?.click();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(1);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 11,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: {} },
    });
    await flushMicrotasks();
    expect(listSpy).toHaveBeenCalledTimes(1);
    expect(callSpy).toHaveBeenCalledTimes(1);
    expect(host.textContent).toContain('Confirm MCP action');

    const cancel = Array.from(host.querySelectorAll('button')).find((button) =>
      button.textContent?.includes('Cancel'),
    );
    cancel?.click();
    await flushMicrotasks();

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 12,
      method: 'tools/call',
      params: { name: 'getInfo', server: 'other-mcp', arguments: {} },
    });
    await flushMicrotasks();
    expect(host.textContent).toContain('Server mismatch');
  });

  test('answers ui/initialize with the T3 host context', async () => {
    const host = mount(() => <HtmlFrame html="<div>panel</div>" />);
    const win = frameWindow(host);
    const posted = captureHostMessages(win);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 13,
      method: 'ui/initialize',
      params: { appInfo: { name: 'third-party' } },
    });
    await flushMicrotasks();

    const reply = posted.find((msg) => msg.id === 13);
    expect(reply?.result).toMatchObject({
      hostContext: {
        theme: 'light',
        styles: { variables: { '--background': '#ffffff' } },
      },
    });
  });

  test('shows a skeleton while streaming', () => {
    const host = mount(() => <HtmlFrame html="<div>hi</div>" streaming={true} />);
    expect(host.querySelector('iframe')).toBeNull();
    expect(host.textContent).toContain('Rendering');
  });

  test('keys the read-only tool cache by repoPath', async () => {
    const [repoPath, setRepoPath] = createSignal('c:/repo-a');
    const listSpy = spyOn(api, 'canvasListMCPTools').mockImplementation(() =>
      okAsync([
        {
          name: 'application-readLogs',
          description: 'Read logs',
          input_schema: null,
          read_only: true,
          destructive: false,
        },
      ]),
    );
    const callSpy = spyOn(api, 'canvasCallMCPTool').mockImplementation((_repo, _server, tool) =>
      okAsync({ content: [{ type: 'text', text: `ok:${tool}` }], is_error: false }),
    );
    cleanups.push(() => {
      listSpy.mockRestore();
      callSpy.mockRestore();
    });

    const host = mount(() => (
      <HtmlFrame html="<div>panel</div>" serverName="dokploy-mcp" repoPath={repoPath()} />
    ));
    const win = frameWindow(host);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 20,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: {} },
    });
    await flushMicrotasks();
    Array.from(host.querySelectorAll('button'))
      .find((button) => button.textContent?.includes('Confirm & Run'))
      ?.click();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(1);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 21,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: {} },
    });
    await flushMicrotasks();
    expect(listSpy).toHaveBeenCalledTimes(1);
    expect(listSpy).toHaveBeenLastCalledWith('c:/repo-a', 'dokploy-mcp');
    expect(callSpy).toHaveBeenCalledTimes(2);

    setRepoPath('c:/repo-b');
    await flushMicrotasks();

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 22,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: {} },
    });
    await flushMicrotasks();
    expect(listSpy).toHaveBeenCalledTimes(2);
    expect(listSpy).toHaveBeenLastCalledWith('c:/repo-b', 'dokploy-mcp');
    expect(callSpy).toHaveBeenCalledTimes(3);
  });

  test('matches confirmed servers case-insensitively', async () => {
    const listSpy = spyOn(api, 'canvasListMCPTools').mockImplementation(() =>
      okAsync([
        {
          name: 'application-readLogs',
          description: 'Read logs',
          input_schema: null,
          read_only: true,
          destructive: false,
        },
      ]),
    );
    const callSpy = spyOn(api, 'canvasCallMCPTool').mockImplementation((_repo, _server, tool) =>
      okAsync({ content: [{ type: 'text', text: `ok:${tool}` }], is_error: false }),
    );
    cleanups.push(() => {
      listSpy.mockRestore();
      callSpy.mockRestore();
    });

    const host = mount(() => (
      <HtmlFrame html="<div>panel</div>" serverName="Dokploy-MCP" repoPath="c:/repo" />
    ));
    const win = frameWindow(host);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 30,
      method: 'tools/call',
      params: { name: 'application-readLogs', server: 'DOKPLOY-MCP', arguments: {} },
    });
    await flushMicrotasks();
    Array.from(host.querySelectorAll('button'))
      .find((button) => button.textContent?.includes('Confirm & Run'))
      ?.click();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(1);
    expect(host.textContent).not.toContain('Confirm MCP action');

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 31,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: {} },
    });
    await flushMicrotasks();
    expect(host.textContent).not.toContain('Confirm MCP action');
    expect(listSpy).toHaveBeenCalledTimes(1);
    expect(callSpy).toHaveBeenCalledTimes(2);
  });

  test('re-checks actionsDisabled after the read-only lookup resolves', async () => {
    const [actionsDisabled, setActionsDisabled] = createSignal(false);
    let resolveList: (() => void) | undefined;
    const listSpy = spyOn(api, 'canvasListMCPTools').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveList = () => {
            resolve(
              ok([
                {
                  name: 'application-readLogs',
                  description: 'Read logs',
                  input_schema: null,
                  read_only: true,
                  destructive: false,
                },
              ]),
            );
          };
        }) as never,
    );
    const callSpy = spyOn(api, 'canvasCallMCPTool').mockImplementation((_repo, _server, tool) =>
      okAsync({ content: [{ type: 'text', text: `ok:${tool}` }], is_error: false }),
    );
    cleanups.push(() => {
      listSpy.mockRestore();
      callSpy.mockRestore();
    });

    const host = mount(() => (
      <HtmlFrame
        html="<div>panel</div>"
        serverName="dokploy-mcp"
        repoPath="c:/repo"
        actionsDisabled={actionsDisabled()}
      />
    ));
    const win = frameWindow(host);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 40,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: {} },
    });
    await flushMicrotasks();
    Array.from(host.querySelectorAll('button'))
      .find((button) => button.textContent?.includes('Confirm & Run'))
      ?.click();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(1);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 41,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: {} },
    });
    await flushMicrotasks();
    expect(resolveList).toBeDefined();
    setActionsDisabled(true);
    resolveList?.();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(1);
  });

  test('does not execute or answer a pending call after unmount', async () => {
    let resolveList: (() => void) | undefined;
    const listSpy = spyOn(api, 'canvasListMCPTools').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveList = () => {
            resolve(
              ok([
                {
                  name: 'application-readLogs',
                  description: 'Read logs',
                  input_schema: null,
                  read_only: true,
                  destructive: false,
                },
              ]),
            );
          };
        }) as never,
    );
    const callSpy = spyOn(api, 'canvasCallMCPTool').mockImplementation((_repo, _server, tool) =>
      okAsync({ content: [{ type: 'text', text: `ok:${tool}` }], is_error: false }),
    );
    cleanups.push(() => {
      listSpy.mockRestore();
      callSpy.mockRestore();
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <HtmlFrame html="<div>panel</div>" serverName="dokploy-mcp" repoPath="c:/repo" />,
      host,
    );
    let disposed = false;
    const disposeOnce = (): void => {
      if (disposed) {
        return;
      }
      disposed = true;
      dispose();
    };
    cleanups.push(() => {
      disposeOnce();
      host.remove();
    });
    const win = frameWindow(host);
    const posted = captureHostMessages(win);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 50,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: {} },
    });
    await flushMicrotasks();
    Array.from(host.querySelectorAll('button'))
      .find((button) => button.textContent?.includes('Confirm & Run'))
      ?.click();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(1);

    postFromFrame(win, {
      jsonrpc: '2.0',
      id: 51,
      method: 'tools/call',
      params: { name: 'application-readLogs', arguments: {} },
    });
    await flushMicrotasks();
    expect(resolveList).toBeDefined();
    const postedBeforeUnmount = posted.length;
    disposeOnce();
    resolveList?.();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(1);
    expect(posted.length).toBe(postedBeforeUnmount);
  });

  test('resets resize-loop state when html or heightHint changes', async () => {
    const [html, setHtml] = createSignal('<div>first</div>');
    const [heightHint, setHeightHint] = createSignal(300);
    const host = mount(() => <HtmlFrame html={html()} heightHint={heightHint()} />);
    const win = frameWindow(host);

    for (let step = 0; step < 25; step += 1) {
      sizeChanged(win, 400 + step);
    }
    await flushMicrotasks();
    expect(host.textContent).toContain('Frame stopped resizing');

    setHtml('<div>second</div>');
    await flushMicrotasks();
    expect(host.textContent).not.toContain('Frame stopped resizing');
    expect(frameOf(host).style.getPropertyValue('height')).toBe('300px');
    expect(frameOf(host).getAttribute('srcdoc')).toContain('<div>second</div>');

    const reloadedWin = frameWindow(host);
    sizeChanged(reloadedWin, 520);
    await flushMicrotasks();
    expect(frameOf(host).style.getPropertyValue('height')).toBe('520px');

    for (let step = 0; step < 25; step += 1) {
      sizeChanged(reloadedWin, 600 + step);
    }
    await flushMicrotasks();
    expect(host.textContent).toContain('Frame stopped resizing');

    setHeightHint(350);
    await flushMicrotasks();
    expect(host.textContent).not.toContain('Frame stopped resizing');
    expect(frameOf(host).style.getPropertyValue('height')).toBe('350px');
  });
});
