import { describe, expect, test } from 'bun:test';
import { formatToolArgsPreview, isReadOnlyMCPTool, tokenizeToolName } from './mcp-app-tools';

describe('mcp-app-tools', () => {
  test('tokenizes tool names on camelCase and separators', () => {
    expect(tokenizeToolName('application-readLogs')).toEqual(['application', 'read', 'logs']);
    expect(tokenizeToolName('mcp__fabrik__issue_claim')).toEqual([
      'mcp',
      'fabrik',
      'issue',
      'claim',
    ]);
    expect(tokenizeToolName('   ')).toEqual([]);
  });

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

  test('formats tool args as a pretty JSON preview', () => {
    expect(formatToolArgsPreview({})).toBe('{}');
    expect(formatToolArgsPreview({ applicationId: 'app-1' })).toBe(
      '{\n  "applicationId": "app-1"\n}',
    );
    const circular: Record<string, unknown> = {};
    circular['self'] = circular;
    expect(formatToolArgsPreview(circular)).toBe('{}');
  });
});
