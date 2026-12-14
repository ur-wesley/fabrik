const MUTATING_TOKENS: ReadonlySet<string> = new Set([
  'delete',
  'remove',
  'drop',
  'kill',
  'stop',
  'start',
  'restart',
  'redeploy',
  'deploy',
  'create',
  'update',
  'save',
  'write',
  'exec',
  'eval',
  'evaluate',
  'prune',
  'clean',
  'cancel',
  'clear',
  'mark',
  'toggle',
  'assign',
  'invite',
  'revoke',
  'activate',
  'deactivate',
  'setup',
  'reset',
  'rebuild',
  'rollback',
  'move',
  'import',
  'test',
  'set',
  'put',
  'post',
  'patch',
  'send',
  'run',
  'push',
  'publish',
  'install',
  'uninstall',
  'close',
  'claim',
  'unclaim',
  'merge',
  'commit',
  'pause',
  'unpause',
  'mute',
  'unmute',
  'broadcast',
  'complete',
  'add',
  'apply',
  'sync',
  'recreate',
  'resync',
  'upload',
  'enable',
  'disable',
  'register',
  'generate',
  'refresh',
  'rename',
  'archive',
  'unarchive',
  'retry',
  'resume',
  'approve',
  'reject',
  'reply',
  'trigger',
  'fire',
  'turn',
]);

const READONLY_TOKENS: ReadonlySet<string> = new Set([
  'get',
  'list',
  'read',
  'search',
  'find',
  'show',
  'status',
  'logs',
  'log',
  'health',
  'overview',
  'preview',
  'inspect',
  'check',
  'count',
  'all',
  'one',
  'info',
  'stats',
  'metrics',
  'describe',
  'explain',
  'query',
  'discover',
  'summary',
  'context',
  'ready',
  'version',
  'history',
  'diff',
  'ping',
]);

/** Splits `application-readLogs` or `mcp__fabrik__issue_claim` into word tokens. */
export function tokenizeToolName(toolName: string): readonly string[] {
  const clean = toolName.trim();
  if (clean === '') {
    return [];
  }
  return clean
    .replace(/([a-z0-9])([A-Z])/gu, '$1 $2')
    .toLowerCase()
    .split(/[-_/.:\s]+/u)
    .filter((token) => token !== '');
}

/**
 * Decides whether an MCP tool may run without a confirmation banner. A tool
 * annotated `read_only` by its server always may; otherwise the name decides,
 * and any mutating token wins over a read-only one.
 */
export function isReadOnlyMCPTool(toolName: string, annotatedReadOnly?: boolean): boolean {
  if (annotatedReadOnly === true) {
    return true;
  }
  const tokens = tokenizeToolName(toolName);
  if (tokens.length === 0) {
    return false;
  }
  if (tokens.some((token) => MUTATING_TOKENS.has(token))) {
    return false;
  }
  return tokens.some((token) => READONLY_TOKENS.has(token));
}

export function formatToolArgsPreview(args: Readonly<Record<string, unknown>>): string {
  if (Object.keys(args).length === 0) {
    return '{}';
  }
  try {
    return JSON.stringify(args, null, 2);
  } catch {
    return '{}';
  }
}
