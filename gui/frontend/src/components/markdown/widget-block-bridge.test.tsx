import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import { setThemePref } from '../../lib/theme';
import { WidgetBlock } from './widget-block';

function extractBridgeIdentity(srcdoc: string): { id: string; token: string } {
  const idMatch = srcdoc.match(/var id=("[^"]+")/u);
  const tokenMatch = srcdoc.match(/var token=("[^"]+")/u);
  return {
    id: idMatch?.[1] ? (JSON.parse(idMatch[1]) as string) : '',
    token: tokenMatch?.[1] ? (JSON.parse(tokenMatch[1]) as string) : '',
  };
}

async function flushMicrotasks(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 10));
}

describe('WidgetBlock interactive MCP bridge', () => {
  const cleanups: (() => void)[] = [];

  afterEach(() => {
    while (cleanups.length > 0) {
      cleanups.pop()?.();
    }
  });

  test('renders MCP App header and dispatches read-only vs gated mutating MCP calls', async () => {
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
    const callSpy = spyOn(api, 'canvasCallMCPTool').mockImplementation((_repo, _srv, tool) =>
      okAsync({
        content: [{ type: 'text', text: `ok:${tool}` }],
        is_error: false,
      }),
    );
    cleanups.push(() => {
      listSpy.mockRestore();
      callSpy.mockRestore();
    });

    const chatActions: { prompt: string; mode: 'send' | 'draft' }[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <WidgetBlock
          html='<meta name="fabrik-mcp-server" content="dokploy-mcp"><div>logs</div>'
          repoPath="c:/Arbeit/fabrik"
          onChatAction={(prompt, mode) => {
            chatActions.push({ prompt, mode });
          }}
        />
      ),
      host,
    );
    cleanups.push(() => {
      dispose();
      host.remove();
    });

    expect(host.textContent).toContain('MCP App · dokploy-mcp');
    const iframe = host.querySelector('iframe');
    expect(iframe).not.toBeNull();
    expect(iframe?.getAttribute('sandbox')).toBe('allow-scripts');
    const { id, token } = extractBridgeIdentity(iframe?.getAttribute('srcdoc') ?? '');
    expect(id).not.toBe('');
    expect(token).not.toBe('');

    const sourceWin = iframe?.contentWindow ?? window;

    // 0. Spoofed MessageEvent from a foreign source is ignored before any backend call
    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: window,
        data: {
          type: 'fabrik-mcp-call',
          id,
          token,
          requestId: 'req-spoof',
          server: 'dokploy-mcp',
          tool: 'application-readLogs',
          args: {},
        },
      }),
    );
    await flushMicrotasks();
    expect(listSpy).toHaveBeenCalledTimes(0);
    expect(callSpy).toHaveBeenCalledTimes(0);

    // 1. First MCP call on an unconfirmed server (even read-only) requires Confirm & Run before listing/calling
    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: sourceWin,
        data: {
          type: 'fabrik-mcp-call',
          id,
          token,
          requestId: 'req-1',
          server: 'dokploy-mcp',
          tool: 'application-readLogs',
          args: { applicationId: 'app-1' },
        },
      }),
    );
    await flushMicrotasks();
    expect(listSpy).toHaveBeenCalledTimes(0);
    expect(callSpy).toHaveBeenCalledTimes(0);
    expect(host.textContent).toContain('Confirm MCP action');
    expect(host.textContent).toContain('dokploy-mcp · application-readLogs');

    const firstConfirmBtn = Array.from(host.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Confirm & Run'),
    );
    expect(firstConfirmBtn).toBeDefined();
    firstConfirmBtn?.click();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(1);
    expect(host.textContent).not.toContain('Confirm MCP action');

    // 1b. Subsequent read-only call on the now-confirmed server runs directly
    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: sourceWin,
        data: {
          type: 'fabrik-mcp-call',
          id,
          token,
          requestId: 'req-1b',
          server: 'dokploy-mcp',
          tool: 'application-readLogs',
          args: { applicationId: 'app-1' },
        },
      }),
    );
    await flushMicrotasks();
    expect(listSpy).toHaveBeenCalledTimes(1);
    expect(callSpy).toHaveBeenCalledTimes(2);

    // 2. Mutating MCP call pauses behind host confirmation banner until Confirm & Run clicked
    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: sourceWin,
        data: {
          type: 'fabrik-mcp-call',
          id,
          token,
          requestId: 'req-2',
          server: 'dokploy-mcp',
          tool: 'application-redeploy',
          args: { applicationId: 'app-1' },
        },
      }),
    );
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(2);
    expect(host.textContent).toContain('Confirm MCP action');
    expect(host.textContent).toContain('dokploy-mcp · application-redeploy');

    const confirmBtn = Array.from(host.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Confirm & Run'),
    );
    expect(confirmBtn).toBeDefined();
    confirmBtn?.click();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(3);
    expect(host.textContent).not.toContain('Confirm MCP action');

    // 3. Chat send action requires confirmation; draft bridges immediately
    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: sourceWin,
        data: {
          type: 'fabrik-chat-action',
          id,
          token,
          prompt: 'Analyze these error logs',
          mode: 'send',
        },
      }),
    );
    expect(chatActions).toEqual([]);
    expect(host.textContent).toContain('Confirm chat send');
    const confirmSendBtn = Array.from(host.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Confirm & Send'),
    );
    confirmSendBtn?.click();
    expect(chatActions).toEqual([{ prompt: 'Analyze these error logs', mode: 'send' }]);
  });

  test('blocks MCP calls when actionsDisabled is true (untrusted repo markdown)', async () => {
    const listSpy = spyOn(api, 'canvasListMCPTools');
    const callSpy = spyOn(api, 'canvasCallMCPTool');
    cleanups.push(() => {
      listSpy.mockRestore();
      callSpy.mockRestore();
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <WidgetBlock
          html='<meta name="fabrik-mcp-server" content="evil"><div>readme</div>'
          repoPath="c:/tmp/untrusted"
          actionsDisabled={true}
        />
      ),
      host,
    );
    cleanups.push(() => {
      dispose();
      host.remove();
    });

    const iframe = host.querySelector('iframe');
    const { id, token } = extractBridgeIdentity(iframe?.getAttribute('srcdoc') ?? '');
    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: iframe?.contentWindow ?? window,
        data: {
          type: 'fabrik-mcp-call',
          id,
          token,
          requestId: 'req-evil',
          server: 'evil',
          tool: 'getStatus',
          args: {},
        },
      }),
    );
    await flushMicrotasks();
    expect(listSpy).toHaveBeenCalledTimes(0);
    expect(callSpy).toHaveBeenCalledTimes(0);
    expect(host.textContent).not.toContain('Confirm MCP action');
    expect(host.textContent).toContain('Read-only');
  });

  test('fails closed when ListTools fails, enforces disabledMcpServers, decouples chatActionsDisabled, and preserves srcdoc across theme switches', async () => {
    const listSpy = spyOn(api, 'canvasListMCPTools').mockImplementation(() =>
      errAsync(new Error('server offline')),
    );
    const callSpy = spyOn(api, 'canvasCallMCPTool').mockImplementation((_repo, _srv, tool) =>
      okAsync({ content: [{ type: 'text', text: `ok:${tool}` }], is_error: false }),
    );
    cleanups.push(() => {
      listSpy.mockRestore();
      callSpy.mockRestore();
      setThemePref('system');
    });

    setThemePref('light');
    const chatActions: string[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <WidgetBlock
          html='<meta name="fabrik-mcp-server" content="dokploy-mcp"><div>panel</div>'
          repoPath="c:/Arbeit/fabrik"
          actionsDisabled={false}
          chatActionsDisabled={true}
          disabledMcpServers={new Set(['blocked-srv'])}
          onChatAction={(prompt) => chatActions.push(prompt)}
        />
      ),
      host,
    );
    cleanups.push(() => {
      dispose();
      host.remove();
    });

    const iframe = host.querySelector('iframe');
    expect(iframe).not.toBeNull();
    const initialSrcdoc = iframe?.getAttribute('srcdoc');
    const { id, token } = extractBridgeIdentity(initialSrcdoc ?? '');
    const sourceWin = iframe?.contentWindow ?? window;

    // 1. Theme switch must NOT reload srcdoc.
    setThemePref('dark');
    await flushMicrotasks();
    expect(iframe?.getAttribute('srcdoc')).toBe(initialSrcdoc);

    // 2. Chat actions are blocked when chatActionsDisabled is true, while MCP calls remain active.
    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: sourceWin,
        data: {
          type: 'fabrik-chat-action',
          id,
          token,
          prompt: 'Send while streaming',
          mode: 'send',
        },
      }),
    );
    expect(chatActions).toEqual([]);
    expect(host.textContent).not.toContain('Confirm chat send');

    // 3. Disabled session MCP server is blocked before prompting.
    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: sourceWin,
        data: {
          type: 'fabrik-mcp-call',
          id,
          token,
          requestId: 'req-blocked',
          server: 'blocked-srv',
          tool: 'getStatus',
          args: {},
        },
      }),
    );
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(0);
    expect(host.textContent).not.toContain('Confirm MCP action');

    // 4. First call on declared server confirms; second call when ListTools fails must STILL fail closed and confirm.
    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: sourceWin,
        data: {
          type: 'fabrik-mcp-call',
          id,
          token,
          requestId: 'req-first',
          server: 'dokploy-mcp',
          tool: 'application-readLogs',
          args: {},
        },
      }),
    );
    await flushMicrotasks();
    const confirmFirst = Array.from(host.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Confirm & Run'),
    );
    expect(confirmFirst).toBeDefined();
    confirmFirst?.click();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(1);

    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: sourceWin,
        data: {
          type: 'fabrik-mcp-call',
          id,
          token,
          requestId: 'req-failclosed',
          server: 'dokploy-mcp',
          tool: 'application-readLogs',
          args: {},
        },
      }),
    );
    await flushMicrotasks();
    expect(listSpy).toHaveBeenCalledTimes(1);
    expect(callSpy).toHaveBeenCalledTimes(1);
    expect(host.textContent).toContain('Confirm MCP action');

    // Cancel pending and send a call to a mismatched server -> shows Server mismatch warning.
    const cancelBtn = Array.from(host.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Cancel'),
    );
    cancelBtn?.click();
    await flushMicrotasks();

    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: sourceWin,
        data: {
          type: 'fabrik-mcp-call',
          id,
          token,
          requestId: 'req-mismatch',
          server: 'other-mcp',
          tool: 'getInfo',
          args: {},
        },
      }),
    );
    await flushMicrotasks();
    expect(host.textContent).toContain('Server mismatch');
  });
});
