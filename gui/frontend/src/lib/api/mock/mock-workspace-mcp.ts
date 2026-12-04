import type { MCPHostRegistration } from '../../../types/workspace';
import { strArg } from './helpers';

export function buildMockMCPHostStatus(args: readonly unknown[]): readonly MCPHostRegistration[] {
  const repo = strArg(args, 0, '');
  return [
    {
      app: 'cursor',
      label: 'Cursor',
      config_path: 'C:\\Users\\demo\\.cursor\\mcp.json',
      registered: true,
      command: 'fabrik',
      scope: repo !== '' ? 'global + repo' : 'global',
    },
    {
      app: 'opencode',
      label: 'OpenCode',
      config_path: repo !== '' ? `${repo}\\opencode.json` : 'opencode.json',
      registered: false,
      scope: 'repo',
      error: repo === '' ? 'Select a repository to inspect or register opencode.json' : undefined,
    },
    {
      app: 'pi',
      label: 'Pi',
      config_path: 'C:\\Users\\demo\\.pi\\agent\\mcp.json',
      registered: false,
      scope: 'global',
    },
    {
      app: 'antigravity',
      label: 'Antigravity',
      config_path: 'C:\\Users\\demo\\.gemini\\antigravity\\mcp.json',
      registered: true,
      command: 'fabrik',
      scope: 'global',
    },
    {
      app: 'gemini',
      label: 'Gemini',
      config_path: 'C:\\Users\\demo\\.gemini\\settings.json',
      registered: false,
      scope: 'global',
    },
    {
      app: 'deepseek',
      label: 'DeepSeek Harness',
      config_path: 'C:\\Users\\demo\\.dsh\\profiles\\default\\cordis.patch.yml',
      registered: false,
      scope: 'global',
    },
  ];
}

export function buildMockRegisterFabrikMCP(
  args: readonly unknown[],
): readonly MCPHostRegistration[] {
  const selected = Array.isArray(args[0]) ? args[0].map(String) : [];
  const repo = strArg(args, 1, '');
  const selectedSet = new Set(selected);
  return [
    {
      app: 'cursor',
      label: 'Cursor',
      config_path: 'C:\\Users\\demo\\.cursor\\mcp.json',
      registered: true,
      command: 'fabrik',
      scope: repo !== '' ? 'global + repo' : 'global',
    },
    {
      app: 'opencode',
      label: 'OpenCode',
      config_path: repo !== '' ? `${repo}\\opencode.json` : 'opencode.json',
      registered: selectedSet.has('opencode'),
      command: selectedSet.has('opencode') ? 'fabrik mcp' : undefined,
      scope: 'repo',
    },
    {
      app: 'pi',
      label: 'Pi',
      config_path: 'C:\\Users\\demo\\.pi\\agent\\mcp.json',
      registered: selectedSet.has('pi'),
      command: selectedSet.has('pi') ? 'fabrik' : undefined,
      scope: 'global',
    },
    {
      app: 'antigravity',
      label: 'Antigravity',
      config_path: 'C:\\Users\\demo\\.gemini\\antigravity\\mcp.json',
      registered: true,
      command: 'fabrik',
      scope: 'global',
    },
    {
      app: 'gemini',
      label: 'Gemini',
      config_path: 'C:\\Users\\demo\\.gemini\\settings.json',
      registered: selectedSet.has('gemini'),
      command: selectedSet.has('gemini') ? 'fabrik' : undefined,
      scope: 'global',
    },
    {
      app: 'deepseek',
      label: 'DeepSeek Harness',
      config_path: 'C:\\Users\\demo\\.dsh\\profiles\\default\\cordis.patch.yml',
      registered: selectedSet.has('deepseek'),
      command: selectedSet.has('deepseek') ? 'fabrik' : undefined,
      scope: 'global',
    },
  ];
}
