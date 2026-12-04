import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import {
  buildMcpAppInitializeResult,
  extractMCPAppResourceRef,
  isSafeExternalHttpUrl,
  parseMcpAppRpcMessage,
} from './mcp-app-protocol';
import { McpAppResourceBlock } from './mcp-app-resource-block';
import { WidgetBlock } from './widget-block';

async function flushMicrotasks(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 15));
}

describe('MCP Apps JSON-RPC 2.0 protocol & ui:// resource rendering', () => {
  const cleanups: (() => void)[] = [];

  afterEach(() => {
    while (cleanups.length > 0) {
      cleanups.pop()?.();
    }
  });

  test('parses standard MCP Apps JSON-RPC 2.0 requests and validates external URLs', () => {
    expect(
      parseMcpAppRpcMessage({
        jsonrpc: '2.0',
        id: 1,
        method: 'ui/initialize',
        params: { appInfo: { name: 'demo' } },
      }),
    ).toEqual({ kind: 'initialize', id: 1 });

    expect(
      parseMcpAppRpcMessage({
        jsonrpc: '2.0',
        id: 'c1',
        method: 'tools/call',
        params: { name: 'docker-getContainers', arguments: { all: true } },
      }),
    ).toEqual({
      kind: 'tools_call',
      id: 'c1',
      tool: 'docker-getContainers',
      server: undefined,
      args: { all: true },
    });

    expect(
      parseMcpAppRpcMessage({
        jsonrpc: '2.0',
        method: 'ui/notifications/size-changed',
        params: { height: 340 },
      }),
    ).toEqual({ kind: 'size_changed', height: 340 });

    expect(
      parseMcpAppRpcMessage({
        jsonrpc: '2.0',
        id: 2,
        method: 'ui/open-link',
        params: { url: 'https://dokploy.example/logs' },
      }),
    ).toEqual({ kind: 'open_link', id: 2, url: 'https://dokploy.example/logs' });

    const init = buildMcpAppInitializeResult(1, true);
    expect(init.id).toBe(1);
    expect(init.result.hostContext.theme).toBe('dark');

    expect(isSafeExternalHttpUrl('https://example.com/app')).toBe(true);
    expect(isSafeExternalHttpUrl('http://localhost:3000')).toBe(true);
    expect(isSafeExternalHttpUrl('javascript:alert(1)')).toBe(false);
    expect(isSafeExternalHttpUrl('file:///etc/passwd')).toBe(false);
  });

  test('WidgetBlock routes JSON-RPC tools/call and ui/open-link through confirmation gates', async () => {
    const listSpy = spyOn(api, 'canvasListMCPTools').mockImplementation(() =>
      okAsync([
        {
          name: 'docker-getContainers',
          description: 'List containers',
          input_schema: null,
          read_only: true,
          destructive: false,
        },
      ]),
    );
    const callSpy = spyOn(api, 'canvasCallMCPTool').mockImplementation(() =>
      okAsync({ content: [{ type: 'text', text: '[]' }], is_error: false }),
    );
    const openSpy = spyOn(api, 'openExternalURL').mockImplementation(() => okAsync(true));
    cleanups.push(() => {
      listSpy.mockRestore();
      callSpy.mockRestore();
      openSpy.mockRestore();
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <WidgetBlock
          html="<div>native mcp app</div>"
          serverName="dokploy-mcp"
          repoPath="c:/Arbeit/fabrik"
          protocolMode="both"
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
    const sourceWin = iframe?.contentWindow ?? window;

    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: sourceWin,
        data: {
          jsonrpc: '2.0',
          id: 10,
          method: 'tools/call',
          params: { name: 'docker-getContainers', arguments: {} },
        },
      }),
    );
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(0);
    expect(host.textContent).toContain('Confirm MCP action');
    expect(host.textContent).toContain('dokploy-mcp · docker-getContainers');

    const confirmRun = Array.from(host.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Confirm & Run'),
    );
    confirmRun?.click();
    await flushMicrotasks();
    expect(callSpy).toHaveBeenCalledTimes(1);

    window.dispatchEvent(
      new window.MessageEvent('message', {
        source: sourceWin,
        data: {
          jsonrpc: '2.0',
          id: 11,
          method: 'ui/open-link',
          params: { url: 'https://dokploy.example/deploy/1' },
        },
      }),
    );
    await flushMicrotasks();
    expect(openSpy).toHaveBeenCalledTimes(0);
    expect(host.textContent).toContain('Confirm external link');
    const confirmOpen = Array.from(host.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Open link'),
    );
    confirmOpen?.click();
    await flushMicrotasks();
    expect(openSpy).toHaveBeenCalledWith('https://dokploy.example/deploy/1');
  });

  test('McpAppResourceBlock loads ui:// HTML via canvasReadMCPResource and renders WidgetBlock', async () => {
    const readSpy = spyOn(api, 'canvasReadMCPResource').mockImplementation(() =>
      okAsync({
        uri: 'ui://dokploy/logs.html',
        mime_type: 'text/html;profile=mcp-app',
        text: '<div id="logs">Live logs app</div>',
      }),
    );
    cleanups.push(() => {
      readSpy.mockRestore();
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <McpAppResourceBlock
          server="dokploy-mcp"
          uri="ui://dokploy/logs.html"
          repoPath="c:/Arbeit/fabrik"
        />
      ),
      host,
    );
    cleanups.push(() => {
      dispose();
      host.remove();
    });

    await flushMicrotasks();
    expect(readSpy).toHaveBeenCalledWith(
      'c:/Arbeit/fabrik',
      'dokploy-mcp',
      'ui://dokploy/logs.html',
    );
    expect(host.textContent).toContain('MCP App · dokploy-mcp');
    const iframe = host.querySelector('iframe');
    expect(iframe?.getAttribute('srcdoc')).toContain('Live logs app');
  });

  test('extractMCPAppResourceRef detects ui:// resource URIs from tool output JSON', () => {
    expect(
      extractMCPAppResourceRef({
        tool: 'mcp_call_tool',
        outputBody: JSON.stringify({
          server: 'dokploy-mcp',
          resource_uri: 'ui://dokploy/logs.html',
          content: [{ type: 'text', text: 'ok' }],
        }),
      }),
    ).toMatchObject({
      server: 'dokploy-mcp',
      uri: 'ui://dokploy/logs.html',
    });

    expect(
      extractMCPAppResourceRef({
        tool: 'mcp__linear__view_issue',
        outputBody: JSON.stringify({
          _meta: { ui: { resourceUri: 'ui://linear/issue.html' } },
        }),
      }),
    ).toMatchObject({
      server: 'linear',
      uri: 'ui://linear/issue.html',
    });

    expect(extractMCPAppResourceRef({ tool: 'read', outputBody: 'plain text' })).toBeNull();
  });
});
