import { api } from '../../lib/api';
import { isReadOnlyMCPTool } from './mcp-app-tools';

/**
 * Per-frame cache of MCP tool read-only metadata. Keyed by repo and server so a
 * repoPath change cannot reuse another repo's tool list.
 */
export function createMcpReadOnlyResolver(
  readRepoPath: () => string | null | undefined,
): (server: string, tool: string) => Promise<boolean> {
  const cache = new Map<string, Map<string, boolean>>();
  return async (server, tool) => {
    const repo = (readRepoPath() ?? '').trim();
    const key = `${repo}::${server}`;
    let serverMap = cache.get(key);
    if (serverMap === undefined) {
      const listed = await api.canvasListMCPTools(repo, server);
      if (!listed.isOk()) {
        return false;
      }
      serverMap = new Map<string, boolean>();
      for (const item of listed.value) {
        serverMap.set(item.name, item.read_only === true);
      }
      cache.set(key, serverMap);
    }
    return isReadOnlyMCPTool(tool, serverMap.get(tool));
  };
}
