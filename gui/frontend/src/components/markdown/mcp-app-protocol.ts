import { buildHtmlFrameTheme } from './html-frame-theme';

export type JsonRpcId = string | number;

export type McpAppRpcMessage =
  | { readonly kind: 'initialize'; readonly id: JsonRpcId }
  | { readonly kind: 'initialized' }
  | { readonly kind: 'ping'; readonly id: JsonRpcId }
  | { readonly kind: 'size_changed'; readonly height: number }
  | {
      readonly kind: 'tools_call';
      readonly id: JsonRpcId;
      readonly server?: string;
      readonly tool: string;
      readonly args: Readonly<Record<string, unknown>>;
    }
  | {
      readonly kind: 'ui_message';
      readonly id: JsonRpcId | null;
      readonly prompt: string;
      readonly mode: 'send' | 'draft';
    }
  | {
      readonly kind: 'open_link';
      readonly id: JsonRpcId | null;
      readonly url: string;
    };

function isPlainRecord(value: unknown): value is Readonly<Record<string, unknown>> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function readRpcId(value: unknown): JsonRpcId | null {
  if (typeof value === 'string' && value.trim() !== '') {
    return value;
  }
  if (typeof value === 'number' && Number.isFinite(value)) {
    return value;
  }
  return null;
}

export function isSafeExternalHttpUrl(rawUrl: string): boolean {
  try {
    const parsed = new URL(rawUrl.trim());
    return parsed.protocol === 'https:' || parsed.protocol === 'http:';
  } catch {
    return false;
  }
}

function extractMessageText(params: Readonly<Record<string, unknown>>): string {
  if (typeof params.text === 'string' && params.text.trim() !== '') {
    return params.text.trim();
  }
  if (typeof params.prompt === 'string' && params.prompt.trim() !== '') {
    return params.prompt.trim();
  }
  const content = params.content;
  if (!Array.isArray(content)) {
    return '';
  }
  const lines: string[] = [];
  for (const item of content) {
    if (isPlainRecord(item) && item.type === 'text' && typeof item.text === 'string') {
      const text = item.text.trim();
      if (text !== '') {
        lines.push(text);
      }
    }
  }
  return lines.join('\n');
}

export function parseMcpAppRpcMessage(data: unknown): McpAppRpcMessage | null {
  if (!isPlainRecord(data) || data.jsonrpc !== '2.0') {
    return null;
  }
  const method = data.method;
  if (typeof method !== 'string' || method.trim() === '') {
    return null;
  }
  const id = readRpcId(data.id);
  const params = isPlainRecord(data.params) ? data.params : {};

  if (method === 'ui/initialize' && id !== null) {
    return { kind: 'initialize', id };
  }
  if (method === 'ui/notifications/initialized') {
    return { kind: 'initialized' };
  }
  if (method === 'ping' && id !== null) {
    return { kind: 'ping', id };
  }
  if (method === 'ui/notifications/size-changed') {
    const rawHeight = Number(params.height);
    if (!Number.isFinite(rawHeight) || rawHeight <= 0) {
      return null;
    }
    return { kind: 'size_changed', height: rawHeight };
  }
  if (method === 'tools/call' && id !== null) {
    const tool = typeof params.name === 'string' ? params.name.trim() : '';
    if (tool === '') {
      return null;
    }
    const server =
      typeof params.server === 'string' && params.server.trim() !== ''
        ? params.server.trim()
        : undefined;
    const args = isPlainRecord(params.arguments) ? params.arguments : {};
    return { kind: 'tools_call', id, server, tool, args };
  }
  if (method === 'ui/message') {
    const prompt = extractMessageText(params);
    if (prompt === '') {
      return null;
    }
    const mode = params.mode === 'draft' ? 'draft' : 'send';
    return { kind: 'ui_message', id, prompt, mode };
  }
  if (method === 'ui/open-link') {
    const url = typeof params.url === 'string' ? params.url.trim() : '';
    if (url === '') {
      return null;
    }
    return { kind: 'open_link', id, url };
  }
  return null;
}

export function buildMcpAppInitializeResult(id: JsonRpcId, dark: boolean) {
  const theme = buildHtmlFrameTheme(dark);
  return {
    jsonrpc: '2.0' as const,
    id,
    result: {
      protocolVersion: '2026-01-26',
      hostInfo: { name: 'Fabrik', version: '3.0.0' },
      hostCapabilities: {
        openLinks: {},
        serverTools: {},
        logging: {},
      },
      hostContext: {
        theme: theme.appearance,
        styles: {
          variables: theme.variables,
        },
      },
    },
  };
}

export function buildMcpAppResult(id: JsonRpcId, result: unknown) {
  return { jsonrpc: '2.0' as const, id, result };
}

export function buildMcpAppError(id: JsonRpcId, code: number, message: string) {
  return { jsonrpc: '2.0' as const, id, error: { code, message } };
}

export function buildMcpAppNotification(method: string, params: Readonly<Record<string, unknown>>) {
  return { jsonrpc: '2.0' as const, method, params };
}

export interface McpAppStepResourceRef {
  readonly server: string;
  readonly uri: string;
  readonly toolInput?: Readonly<Record<string, unknown>>;
  readonly toolResult?: unknown;
}

function readUiUriFromRecord(rec: Readonly<Record<string, unknown>>): string | null {
  if (typeof rec.resource_uri === 'string' && rec.resource_uri.startsWith('ui://')) {
    return rec.resource_uri;
  }
  let meta: Record<string, unknown> | null = null;
  if (isPlainRecord(rec['_meta'])) {
    meta = rec['_meta'];
  } else if (isPlainRecord(rec.meta)) {
    meta = rec.meta;
  }
  if (meta !== null) {
    if (
      isPlainRecord(meta.ui) &&
      typeof meta.ui.resourceUri === 'string' &&
      meta.ui.resourceUri.startsWith('ui://')
    ) {
      return meta.ui.resourceUri;
    }
    if (typeof meta['ui/resourceUri'] === 'string' && meta['ui/resourceUri'].startsWith('ui://')) {
      return meta['ui/resourceUri'];
    }
  }
  const content = rec.content;
  if (Array.isArray(content)) {
    for (const item of content) {
      if (!isPlainRecord(item)) {
        continue;
      }
      if (typeof item.uri === 'string' && item.uri.startsWith('ui://')) {
        return item.uri;
      }
      if (
        isPlainRecord(item.resource) &&
        typeof item.resource.uri === 'string' &&
        item.resource.uri.startsWith('ui://')
      ) {
        return item.resource.uri;
      }
    }
  }
  return null;
}

function parseServerFromToolIdentity(tool?: string, label?: string): string | null {
  for (const raw of [tool ?? '', label ?? '']) {
    const clean = raw.trim();
    const dbl = clean.match(/^mcp__([^_]+(?:-[^_]+)*)__/iu);
    if (dbl?.[1]) {
      return dbl[1];
    }
    const colon = clean.match(/^mcp:([^:\s]+)[:/]/iu);
    if (colon?.[1]) {
      return colon[1];
    }
  }
  return null;
}

export function extractMCPAppResourceRef(step: {
  readonly tool?: string;
  readonly label?: string;
  readonly body?: string;
  readonly outputBody?: string;
}): McpAppStepResourceRef | null {
  const rawOutput =
    (step.outputBody !== undefined && step.outputBody !== '' ? step.outputBody : step.body) ?? '';
  const trimmed = rawOutput.trim();
  if (!trimmed.includes('ui://')) {
    return null;
  }
  let parsed: unknown = null;
  if (trimmed.startsWith('{')) {
    try {
      parsed = JSON.parse(trimmed);
    } catch {
      parsed = null;
    }
  }
  if (isPlainRecord(parsed)) {
    const uri = readUiUriFromRecord(parsed);
    if (uri !== null) {
      const server =
        (typeof parsed.server === 'string' && parsed.server.trim() !== ''
          ? parsed.server.trim()
          : null) ?? parseServerFromToolIdentity(step.tool, step.label);
      if (server !== null) {
        return { server, uri, toolResult: parsed };
      }
    }
  }
  return null;
}
