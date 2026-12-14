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
        id: 2,
        method: 'ui/open-link',
        params: { url: 'https://dokploy.example/logs' },
      }),
    ).toEqual({ kind: 'open_link', id: 2, url: 'https://dokploy.example/logs' });

    expect(isSafeExternalHttpUrl('https://example.com/app')).toBe(true);
    expect(isSafeExternalHttpUrl('http://localhost:3000')).toBe(true);
    expect(isSafeExternalHttpUrl('javascript:alert(1)')).toBe(false);
    expect(isSafeExternalHttpUrl('file:///etc/passwd')).toBe(false);
  });

  test('accepts fire-and-forget notification envelopes from the frame bootstrap', () => {
    expect(
      parseMcpAppRpcMessage({
        jsonrpc: '2.0',
        method: 'ui/notifications/size-changed',
        params: { height: 312 },
      }),
    ).toEqual({ kind: 'size_changed', height: 312 });

    expect(
      parseMcpAppRpcMessage({
        jsonrpc: '2.0',
        method: 'ui/open-link',
        params: { url: 'https://example.com/docs' },
      }),
    ).toEqual({ kind: 'open_link', id: null, url: 'https://example.com/docs' });

    expect(
      parseMcpAppRpcMessage({
        jsonrpc: '2.0',
        method: 'ui/message',
        params: { content: [{ type: 'text', text: 'Explain this chart' }] },
      }),
    ).toEqual({ kind: 'ui_message', id: null, prompt: 'Explain this chart', mode: 'send' });

    expect(
      parseMcpAppRpcMessage({ jsonrpc: '2.0', method: 'ui/notifications/initialized' }),
    ).toEqual({ kind: 'initialized' });

    // A request that expects a reply is unusable without an id.
    expect(parseMcpAppRpcMessage({ jsonrpc: '2.0', method: 'ui/initialize' })).toBeNull();
    expect(
      parseMcpAppRpcMessage({ jsonrpc: '2.0', method: 'fabrik/notifications/keydown' }),
    ).toBeNull();
  });

  test('answers ui/initialize with the T3 theme contract', () => {
    const init = buildMcpAppInitializeResult(1, true);
    expect(init.id).toBe(1);
    expect(init.result.hostContext.theme).toBe('dark');
    const variables = init.result.hostContext.styles.variables;
    expect(variables['--background']).toBe('#18181b');
    expect(variables['--foreground']).toBe('#f4f4f5');
    expect(variables['--radius']).toBe('0.5rem');
    expect('--bg' in variables).toBe(false);
    expect('--fg' in variables).toBe(false);
  });

  test('McpAppResourceBlock loads ui:// HTML via canvasReadMCPResource and renders HtmlFrame', async () => {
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
    expect(iframe?.getAttribute('sandbox')).toBe('allow-scripts allow-forms');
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
