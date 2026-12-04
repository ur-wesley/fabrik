import { api } from '../../lib/api';
import { buildMcpAppError, buildMcpAppResult, type JsonRpcId } from './mcp-app-protocol';
import {
  buildWidgetBridgeScript,
  formatWidgetPaletteCSS,
  isReadOnlyMCPTool,
  readHostWidgetPalette,
} from './widget-bridge';
import type { PendingWidgetAction } from './widget-block-banner';

export const DEFAULT_HEIGHT_PX = 220;
export const MIN_HEIGHT_PX = 80;
export const MAX_HEIGHT_PX = 720;
export const MAX_EXPANDED_HEIGHT_PX = 960;

export function buildWidgetSrcdoc(
  fragment: string,
  widgetId: string,
  dark: boolean,
  bridgeToken: string = widgetId,
): string {
  const palette = formatWidgetPaletteCSS(readHostWidgetPalette(dark));
  return [
    '<!DOCTYPE html>',
    `<html lang="en" style="color-scheme:${dark ? 'dark' : 'light'}">`,
    '<head>',
    '<meta charset="utf-8">',
    "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data: blob:; font-src data:;\">",
    '<style>',
    `:root{${palette}}`,
    '*{box-sizing:border-box;}',
    'html,body{margin:0;padding:0;background:transparent;color:var(--fg);font-family:system-ui,-apple-system,sans-serif;font-size:13px;line-height:1.45;}',
    'body{padding:10px;}',
    '</style>',
    '</head>',
    '<body>',
    fragment,
    '<script>',
    buildWidgetBridgeScript(widgetId, bridgeToken),
    '</script>',
    '</body>',
    '</html>',
  ].join('\n');
}

export async function resolveMcpToolReadOnly(
  cache: Map<string, Map<string, boolean>>,
  repo: string,
  server: string,
  tool: string,
): Promise<boolean> {
  let serverMap = cache.get(server);
  if (serverMap === undefined) {
    const listed = await api.canvasListMCPTools(repo, server);
    if (!listed.isOk()) {
      return false;
    }
    serverMap = new Map<string, boolean>();
    for (const item of listed.value) {
      serverMap.set(item.name, item.read_only === true);
    }
    cache.set(server, serverMap);
  }
  return isReadOnlyMCPTool(tool, serverMap.get(tool));
}

export function buildWidgetMcpReplyPayload(
  widgetId: string,
  bridgeToken: string,
  call: Pick<
    Extract<PendingWidgetAction, { readonly kind: 'mcp_call' }>,
    'requestId' | 'replyProtocol' | 'rpcId'
  >,
  payload:
    | { readonly ok: true; readonly result: unknown }
    | { readonly ok: false; readonly error: string },
): unknown {
  if (call.replyProtocol === 'jsonrpc' && call.rpcId !== undefined) {
    return payload.ok
      ? buildMcpAppResult(call.rpcId, payload.result)
      : buildMcpAppError(call.rpcId, -32000, payload.error);
  }
  return {
    type: 'fabrik-mcp-result',
    id: widgetId,
    token: bridgeToken,
    requestId: call.requestId,
    ...payload,
  };
}

export function buildOptionalRpcAck(
  rpcId: JsonRpcId | null | undefined,
  ok: boolean,
  errMsg?: string,
): unknown {
  if (rpcId === null || rpcId === undefined) {
    return null;
  }
  return ok
    ? buildMcpAppResult(rpcId, {})
    : buildMcpAppError(rpcId, -32000, errMsg ?? 'Request cancelled');
}
