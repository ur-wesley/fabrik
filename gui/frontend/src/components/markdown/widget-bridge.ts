export type WidgetHostMessage =
  | {
      readonly kind: 'resize';
      readonly height: number;
    }
  | {
      readonly kind: 'mcp_call';
      readonly requestId: string;
      readonly server: string;
      readonly tool: string;
      readonly args: Readonly<Record<string, unknown>>;
    }
  | {
      readonly kind: 'chat_action';
      readonly prompt: string;
      readonly mode: 'send' | 'draft';
    };

export function generateWidgetBridgeToken(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `tok-${Math.random().toString(36).slice(2)}-${Date.now().toString(36)}`;
}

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

export function tokenizeToolName(toolName: string): readonly string[] {
  const clean = toolName.trim();
  if (clean === '') {
    return [];
  }
  return clean
    .replace(/([a-z0-9])([A-Z])/gu, '$1 $2')
    .toLowerCase()
    .split(/[-_/.:\s]+/u)
    .filter((tok) => tok !== '');
}

export function isReadOnlyMCPTool(toolName: string, annotatedReadOnly?: boolean): boolean {
  if (annotatedReadOnly === true) {
    return true;
  }
  const tokens = tokenizeToolName(toolName);
  if (tokens.length === 0) {
    return false;
  }
  for (const tok of tokens) {
    if (MUTATING_TOKENS.has(tok)) {
      return false;
    }
  }
  for (const tok of tokens) {
    if (READONLY_TOKENS.has(tok)) {
      return true;
    }
  }
  return false;
}

const FALLBACK_DARK_PALETTE: Readonly<Record<string, string>> = {
  '--bg': '#18181b',
  '--surface': '#27272a',
  '--fg': '#f4f4f5',
  '--muted': '#a1a1aa',
  '--border': '#3f3f46',
  '--accent': '#38bdf8',
  '--success': '#4ade80',
  '--warning': '#fbbf24',
  '--danger': '#f87171',
};

const FALLBACK_LIGHT_PALETTE: Readonly<Record<string, string>> = {
  '--bg': '#ffffff',
  '--surface': '#f4f4f5',
  '--fg': '#18181b',
  '--muted': '#71717a',
  '--border': '#e4e4e7',
  '--accent': '#0284c7',
  '--success': '#16a34a',
  '--warning': '#d97706',
  '--danger': '#dc2626',
};

const THEME_VAR_MAP: readonly (readonly [string, string])[] = [
  ['--bg', '--theme-surface'],
  ['--surface', '--cp-card-surface'],
  ['--fg', '--theme-text-primary'],
  ['--muted', '--theme-text-secondary'],
  ['--border', '--theme-border'],
  ['--accent', '--theme-accent'],
  ['--success', '--theme-success'],
  ['--warning', '--theme-warning'],
  ['--danger', '--theme-danger'],
];

export function readHostWidgetPalette(dark: boolean): Readonly<Record<string, string>> {
  const base = { ...(dark ? FALLBACK_DARK_PALETTE : FALLBACK_LIGHT_PALETTE) };
  if (typeof document === 'undefined' || typeof getComputedStyle !== 'function') {
    return base;
  }
  try {
    const computed = getComputedStyle(document.documentElement);
    for (const [widgetVar, hostVar] of THEME_VAR_MAP) {
      const value = computed.getPropertyValue(hostVar).trim();
      if (value !== '') {
        base[widgetVar] = value;
      }
    }
  } catch {
    // Fallback palette applies in headless test environments.
  }
  return base;
}

export function formatWidgetPaletteCSS(palette: Readonly<Record<string, string>>): string {
  return Object.entries(palette)
    .map(([k, v]) => `${k}:${v};`)
    .join('');
}

export function extractDeclaredMcpServer(html: string): string | null {
  const metaMatch = html.match(
    /<meta\b[^>]*name=["']fabrik-mcp-server["'][^>]*content=["']([^"']+)["'][^>]*>/iu,
  );
  if (metaMatch?.[1] !== undefined && metaMatch[1].trim() !== '') {
    return metaMatch[1].trim();
  }
  const reverseMetaMatch = html.match(
    /<meta\b[^>]*content=["']([^"']+)["'][^>]*name=["']fabrik-mcp-server["'][^>]*>/iu,
  );
  if (reverseMetaMatch?.[1] !== undefined && reverseMetaMatch[1].trim() !== '') {
    return reverseMetaMatch[1].trim();
  }
  const attrMatch = html.match(/data-mcp-server=["']([^"']+)["']/iu);
  if (attrMatch?.[1] !== undefined && attrMatch[1].trim() !== '') {
    return attrMatch[1].trim();
  }
  return null;
}

function isPlainRecord(value: unknown): value is Readonly<Record<string, unknown>> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

export function parseWidgetHostMessage(
  data: unknown,
  expectedId: string,
  expectedToken?: string,
): WidgetHostMessage | null {
  if (!isPlainRecord(data)) {
    return null;
  }
  const typeVal = data.type;
  const idVal = data.id;
  if (idVal !== expectedId) {
    return null;
  }
  if (typeVal === 'fabrik-widget-resize') {
    const rawHeight = Number(data.height);
    if (!Number.isFinite(rawHeight) || rawHeight <= 0) {
      return null;
    }
    return { kind: 'resize', height: rawHeight };
  }
  if (expectedToken !== undefined && data.token !== expectedToken) {
    return null;
  }
  if (typeVal === 'fabrik-mcp-call') {
    const requestId = data.requestId;
    const server = data.server;
    const tool = data.tool;
    const rawArgs = data.args;
    if (
      typeof requestId !== 'string' ||
      requestId.trim() === '' ||
      typeof server !== 'string' ||
      server.trim() === '' ||
      typeof tool !== 'string' ||
      tool.trim() === ''
    ) {
      return null;
    }
    const args: Readonly<Record<string, unknown>> = isPlainRecord(rawArgs) ? rawArgs : {};
    return {
      kind: 'mcp_call',
      requestId: requestId.trim(),
      server: server.trim(),
      tool: tool.trim(),
      args,
    };
  }
  if (typeVal === 'fabrik-chat-action') {
    const prompt = data.prompt;
    if (typeof prompt !== 'string' || prompt.trim() === '') {
      return null;
    }
    const rawMode = data.mode;
    const mode = rawMode === 'draft' ? 'draft' : 'send';
    return { kind: 'chat_action', prompt: prompt.trim(), mode };
  }
  return null;
}

export function formatToolArgsPreview(args: Readonly<Record<string, unknown>>): string {
  const keys = Object.keys(args);
  if (keys.length === 0) {
    return '{}';
  }
  try {
    return JSON.stringify(args, null, 2);
  } catch {
    return '{}';
  }
}

export function buildWidgetBridgeScript(widgetId: string, bridgeToken: string): string {
  const safeId = JSON.stringify(widgetId);
  const safeToken = JSON.stringify(bridgeToken);
  return `(function(){var id=${safeId};var token=${safeToken};var seq=0;var pending={};var CALL_TIMEOUT_MS=45000;function sendResize(){var h=Math.max(document.documentElement.scrollHeight||0,document.body.scrollHeight||0);window.parent.postMessage({type:"fabrik-widget-resize",id:id,height:h},"*");}function applyTheme(d){if(typeof d.dark==="boolean"){document.documentElement.style.colorScheme=d.dark?"dark":"light";}if(d.vars&&typeof d.vars==="object"){var root=document.documentElement.style;for(var k in d.vars){if(Object.prototype.hasOwnProperty.call(d.vars,k)){root.setProperty(k,String(d.vars[k]));}}}}window.addEventListener("message",function(ev){var d=ev&&ev.data;if(!d||typeof d!=="object"||d.id!==id||d.token!==token)return;if(d.type==="fabrik-theme-update"){applyTheme(d);return;}if(d.type!=="fabrik-mcp-result")return;var entry=pending[d.requestId];if(!entry)return;clearTimeout(entry.timer);delete pending[d.requestId];if(d.ok){entry.resolve(d.result);}else{entry.reject(new Error(d.error||"MCP call failed"));}});window.fabrik={callTool:function(server,tool,args){return new Promise(function(resolve,reject){if(!server||!tool){reject(new Error("server and tool are required"));return;}seq+=1;var requestId="req-"+seq;var timer=setTimeout(function(){var entry=pending[requestId];if(!entry)return;delete pending[requestId];entry.reject(new Error("MCP call timed out after 45s"));},CALL_TIMEOUT_MS);pending[requestId]={resolve:resolve,reject:reject,timer:timer};window.parent.postMessage({type:"fabrik-mcp-call",id:id,token:token,requestId:requestId,server:String(server),tool:String(tool),args:args&&typeof args==="object"?args:{}},"*");});},sendMessage:function(prompt,mode){if(!prompt)return;window.parent.postMessage({type:"fabrik-chat-action",id:id,token:token,prompt:String(prompt),mode:mode==="draft"?"draft":"send"},"*");},resize:sendResize};if(typeof ResizeObserver==="function"){new ResizeObserver(sendResize).observe(document.body);}window.addEventListener("load",sendResize);setTimeout(sendResize,40);})();`;
}
