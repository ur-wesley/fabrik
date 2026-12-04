import { describe, expect, test } from 'bun:test';
import {
  buildWidgetBridgeScript,
  extractDeclaredMcpServer,
  isReadOnlyMCPTool,
  parseWidgetHostMessage,
  readHostWidgetPalette,
} from './widget-bridge';

describe('widget-bridge protocol and safety helpers', () => {
  test('classifies read-only vs mutating MCP tool names using word tokens', () => {
    expect(isReadOnlyMCPTool('application-readLogs')).toBe(true);
    expect(isReadOnlyMCPTool('docker-getContainers')).toBe(true);
    expect(isReadOnlyMCPTool('project-all')).toBe(true);
    expect(isReadOnlyMCPTool('getBookmarkedTemplates')).toBe(true);
    expect(isReadOnlyMCPTool('getLatestVersion')).toBe(true);

    expect(isReadOnlyMCPTool('application-redeploy')).toBe(false);
    expect(isReadOnlyMCPTool('application-stop')).toBe(false);
    expect(isReadOnlyMCPTool('postgres-delete')).toBe(false);
    expect(isReadOnlyMCPTool('user-setProfile')).toBe(false);
    expect(isReadOnlyMCPTool('mail-send')).toBe(false);
    expect(isReadOnlyMCPTool('issue_claim')).toBe(false);
    expect(isReadOnlyMCPTool('issue_close')).toBe(false);
    expect(isReadOnlyMCPTool('allow_origin')).toBe(false);
    expect(isReadOnlyMCPTool('install_plugin')).toBe(false);
    expect(isReadOnlyMCPTool('custom_action', true)).toBe(true);
  });

  test('extracts declared MCP server from meta tag or data attribute', () => {
    expect(
      extractDeclaredMcpServer('<meta name="fabrik-mcp-server" content="dokploy-mcp"><div></div>'),
    ).toBe('dokploy-mcp');
    expect(extractDeclaredMcpServer('<div data-mcp-server="ultitasks-dokploy-mcp"></div>')).toBe(
      'ultitasks-dokploy-mcp',
    );
    expect(extractDeclaredMcpServer('<div>plain widget</div>')).toBeNull();
  });

  test('validates bridge token for MCP call and chat action messages', () => {
    expect(
      parseWidgetHostMessage(
        { type: 'fabrik-widget-resize', id: 'w-1', height: 240 },
        'w-1',
        'tok-1',
      ),
    ).toEqual({ kind: 'resize', height: 240 });

    expect(
      parseWidgetHostMessage(
        {
          type: 'fabrik-mcp-call',
          id: 'w-1',
          token: 'wrong',
          requestId: 'req-1',
          server: 'dokploy-mcp',
          tool: 'application-readLogs',
          args: { applicationId: 'app-1' },
        },
        'w-1',
        'tok-1',
      ),
    ).toBeNull();

    expect(
      parseWidgetHostMessage(
        {
          type: 'fabrik-mcp-call',
          id: 'w-1',
          token: 'tok-1',
          requestId: 'req-1',
          server: 'dokploy-mcp',
          tool: 'application-readLogs',
          args: { applicationId: 'app-1' },
        },
        'w-1',
        'tok-1',
      ),
    ).toEqual({
      kind: 'mcp_call',
      requestId: 'req-1',
      server: 'dokploy-mcp',
      tool: 'application-readLogs',
      args: { applicationId: 'app-1' },
    });

    expect(
      parseWidgetHostMessage(
        {
          type: 'fabrik-chat-action',
          id: 'w-1',
          token: 'tok-1',
          prompt: 'Analyze these error logs',
          mode: 'draft',
        },
        'w-1',
        'tok-1',
      ),
    ).toEqual({
      kind: 'chat_action',
      prompt: 'Analyze these error logs',
      mode: 'draft',
    });
  });

  test('buildWidgetBridgeScript embeds widget id, token, timeout, theme update, and window.fabrik API', () => {
    const script = buildWidgetBridgeScript('w-1', 'tok-xyz');
    expect(script).toContain('window.fabrik=');
    expect(script).toContain('tok-xyz');
    expect(script).toContain('fabrik-mcp-call');
    expect(script).toContain('fabrik-chat-action');
    expect(script).toContain('fabrik-theme-update');
    expect(script).toContain('timed out');

    const lightPalette = readHostWidgetPalette(false);
    const darkPalette = readHostWidgetPalette(true);
    expect(lightPalette['--bg']).toBeTruthy();
    expect(darkPalette['--bg']).toBeTruthy();
    expect(lightPalette['--bg']).not.toBe(darkPalette['--bg']);
  });
});
