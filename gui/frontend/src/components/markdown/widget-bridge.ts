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

const MUTATING_KEYWORDS = [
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
] as const;

const READONLY_PREFIXES = [
  'get',
  'list',
  'read',
  'search',
  'find',
  'show',
  'status',
  'logs',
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
] as const;

export function isReadOnlyMCPTool(toolName: string, annotatedReadOnly?: boolean): boolean {
  if (annotatedReadOnly === true) {
    return true;
  }
  const lower = toolName.trim().toLowerCase();
  if (lower === '') {
    return false;
  }
  for (const word of MUTATING_KEYWORDS) {
    if (lower.includes(word)) {
      return false;
    }
  }
  const segments = lower.split(/[-_/.]/u).filter((s) => s !== '');
  for (const seg of segments) {
    for (const prefix of READONLY_PREFIXES) {
      if (seg.startsWith(prefix)) {
        return true;
      }
    }
  }
  return false;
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
  return `(function(){var id=${safeId};var token=${safeToken};var seq=0;var pending={};function sendResize(){var h=Math.max(document.documentElement.scrollHeight||0,document.body.scrollHeight||0);window.parent.postMessage({type:"fabrik-widget-resize",id:id,height:h},"*");}window.addEventListener("message",function(ev){var d=ev&&ev.data;if(!d||typeof d!=="object")return;if(d.type!=="fabrik-mcp-result"||d.id!==id||d.token!==token)return;var entry=pending[d.requestId];if(!entry)return;delete pending[d.requestId];if(d.ok){entry.resolve(d.result);}else{entry.reject(new Error(d.error||"MCP call failed"));}});window.fabrik={callTool:function(server,tool,args){return new Promise(function(resolve,reject){if(!server||!tool){reject(new Error("server and tool are required"));return;}seq+=1;var requestId="req-"+seq;pending[requestId]={resolve:resolve,reject:reject};window.parent.postMessage({type:"fabrik-mcp-call",id:id,token:token,requestId:requestId,server:String(server),tool:String(tool),args:args&&typeof args==="object"?args:{}},"*");});},sendMessage:function(prompt,mode){if(!prompt)return;window.parent.postMessage({type:"fabrik-chat-action",id:id,token:token,prompt:String(prompt),mode:mode==="draft"?"draft":"send"},"*");},resize:sendResize};if(typeof ResizeObserver==="function"){new ResizeObserver(sendResize).observe(document.body);}window.addEventListener("load",sendResize);setTimeout(sendResize,40);})();`;
}
