import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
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
  });
});
