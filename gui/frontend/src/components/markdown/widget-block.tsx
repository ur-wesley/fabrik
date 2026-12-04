import { IconButton } from '../ui/icon-button';
import {
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  Show,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { isDarkTheme } from '../../lib/theme';
import { cn } from '../../lib/utils';
import { FastTip } from '../ui/action-tooltip';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { Spinner } from '../ui/spinner';
import {
  DEFAULT_HEIGHT_PX,
  MAX_EXPANDED_HEIGHT_PX,
  MAX_HEIGHT_PX,
  MIN_HEIGHT_PX,
  buildOptionalRpcAck,
  buildWidgetMcpReplyPayload,
  buildWidgetSrcdoc,
  resolveMcpToolReadOnly,
} from './widget-block-helpers';
import {
  buildMcpAppError,
  buildMcpAppInitializeResult,
  buildMcpAppNotification,
  buildMcpAppResult,
  isSafeExternalHttpUrl,
  parseMcpAppRpcMessage,
  type JsonRpcId,
} from './mcp-app-protocol';
import { WidgetConfirmBanner, type PendingWidgetAction } from './widget-block-banner';
import {
  extractDeclaredMcpServer,
  generateWidgetBridgeToken,
  parseWidgetHostMessage,
  readHostWidgetPalette,
} from './widget-bridge';

export { buildWidgetSrcdoc };

export interface WidgetBlockProps {
  readonly html: string;
  readonly serverName?: string;
  readonly initialToolInput?: Readonly<Record<string, unknown>>;
  readonly initialToolResult?: unknown;
  readonly protocolMode?: 'fabrik' | 'mcp-app' | 'both';
  readonly streaming?: boolean;
  readonly class?: string;
  readonly repoPath?: string | null;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly onChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
}

let widgetCounter = 0;

export function WidgetBlock(props: WidgetBlockProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'html',
    'serverName',
    'initialToolInput',
    'initialToolResult',
    'protocolMode',
    'streaming',
    'class',
    'repoPath',
    'actionsDisabled',
    'chatActionsDisabled',
    'disabledMcpServers',
    'onChatAction',
  ]);
  widgetCounter += 1;
  const widgetId = `fabrik-widget-${widgetCounter.toString()}`;
  const bridgeToken = generateWidgetBridgeToken();

  const [showSource, setShowSource] = createSignal(false);
  const [expanded, setExpanded] = createSignal(false);
  const [copied, setCopied] = createSignal(false);
  const dark = isDarkTheme;
  const [measuredHeight, setMeasuredHeight] = createSignal<number>(DEFAULT_HEIGHT_PX);
  const [inFlightCount, setInFlightCount] = createSignal(0);
  const [pendingQueue, setPendingQueue] = createSignal<readonly PendingWidgetAction[]>([]);
  let iframeRef: HTMLIFrameElement | undefined;
  const readOnlyCache = new Map<string, Map<string, boolean>>();
  const confirmedServers = new Set<string>();

  const declaredServer = createMemo((): string | null => extractDeclaredMcpServer(local.html));
  const effectiveServer = createMemo((): string | null => {
    const explicit = (local.serverName ?? '').trim();
    return explicit !== '' ? explicit : declaredServer();
  });
  const activePending = createMemo((): PendingWidgetAction | null => pendingQueue()[0] ?? null);
  const allowsMcpAppRpc = (): boolean => (local.protocolMode ?? 'both') !== 'fabrik';

  const isServerMismatch = (server: string): boolean => {
    const expected = effectiveServer();
    return expected !== null && server.trim().toLowerCase() !== expected.toLowerCase();
  };

  const postToFrame = (message: unknown): void => {
    const target = iframeRef?.contentWindow;
    if (target === null || target === undefined) {
      return;
    }
    target.postMessage(message, '*');
  };

  const replyToMcpCall = (
    call: Pick<
      Extract<PendingWidgetAction, { readonly kind: 'mcp_call' }>,
      'requestId' | 'replyProtocol' | 'rpcId'
    >,
    payload:
      | { readonly ok: true; readonly result: unknown }
      | { readonly ok: false; readonly error: string },
  ): void => {
    postToFrame(buildWidgetMcpReplyPayload(widgetId, bridgeToken, call, payload));
  };

  const replyRpcOptional = (
    rpcId: JsonRpcId | null | undefined,
    ok: boolean,
    errMsg?: string,
  ): void => {
    const payload = buildOptionalRpcAck(rpcId, ok, errMsg);
    if (payload !== null) {
      postToFrame(payload);
    }
  };

  const resolveToolReadOnly = (server: string, tool: string): Promise<boolean> =>
    resolveMcpToolReadOnly(readOnlyCache, (local.repoPath ?? '').trim(), server, tool);

  const executeMCPCall = async (
    call: Extract<PendingWidgetAction, { readonly kind: 'mcp_call' }>,
  ): Promise<void> => {
    setInFlightCount((count) => count + 1);
    try {
      const repo = (local.repoPath ?? '').trim();
      const res = await api.canvasCallMCPTool(repo, call.server, call.tool, call.args);
      if (!res.isOk()) {
        replyToMcpCall(call, { ok: false, error: res.error.message });
        return;
      }
      replyToMcpCall(call, { ok: true, result: res.value });
    } catch (err) {
      replyToMcpCall(call, {
        ok: false,
        error: err instanceof Error ? err.message : String(err),
      });
    } finally {
      setInFlightCount((count) => Math.max(0, count - 1));
    }
  };

  const handleIncomingMCPCall = async (
    call: Extract<PendingWidgetAction, { readonly kind: 'mcp_call' }>,
  ): Promise<void> => {
    if (local.actionsDisabled === true) {
      replyToMcpCall(call, { ok: false, error: 'Widget actions are disabled in this view' });
      return;
    }
    if (local.disabledMcpServers?.has(call.server.toLowerCase()) === true) {
      replyToMcpCall(call, {
        ok: false,
        error: `MCP server "${call.server}" is disabled for this session`,
      });
      return;
    }
    if (isServerMismatch(call.server) || !confirmedServers.has(call.server)) {
      setPendingQueue((prev) => [...prev, call]);
      return;
    }
    const readOnly = await resolveToolReadOnly(call.server, call.tool);
    if (readOnly) {
      await executeMCPCall(call);
      return;
    }
    setPendingQueue((prev) => [...prev, call]);
  };

  const handleChatAction = (
    prompt: string,
    mode: 'send' | 'draft',
    rpcId?: JsonRpcId | null,
  ): void => {
    if (
      local.actionsDisabled === true ||
      local.chatActionsDisabled === true ||
      local.onChatAction === undefined
    ) {
      toast.message('Chat actions are unavailable right now');
      replyRpcOptional(rpcId, false, 'Chat actions are unavailable right now');
      return;
    }
    if (mode === 'send') {
      setPendingQueue((prev) => [...prev, { kind: 'chat_send', rpcId, prompt }]);
      return;
    }
    local.onChatAction(prompt, mode);
    replyRpcOptional(rpcId, true);
  };

  const confirmPending = (): void => {
    const current = activePending();
    if (current === null) {
      return;
    }
    setPendingQueue((prev) => prev.slice(1));
    if (current.kind === 'chat_send') {
      local.onChatAction?.(current.prompt, 'send');
      replyRpcOptional(current.rpcId, true);
      return;
    }
    if (current.kind === 'open_link') {
      void api.openExternalURL(current.url).then((res) => {
        if (!res.isOk()) {
          toast.error(`Open link failed: ${res.error.message}`);
          replyRpcOptional(current.rpcId, false, res.error.message);
          return;
        }
        replyRpcOptional(current.rpcId, true);
      });
      return;
    }
    if (!isServerMismatch(current.server)) {
      confirmedServers.add(current.server);
    }
    void executeMCPCall(current);
  };

  const cancelPending = (): void => {
    const current = activePending();
    if (current === null) {
      return;
    }
    setPendingQueue((prev) => prev.slice(1));
    if (current.kind === 'mcp_call') {
      replyToMcpCall(current, { ok: false, error: 'Cancelled by user' });
    } else {
      replyRpcOptional(current.rpcId, false, 'Cancelled by user');
    }
  };

  const applyFrameHeight = (rawHeight: number): void => {
    const maxH = expanded() ? MAX_EXPANDED_HEIGHT_PX : MAX_HEIGHT_PX;
    const clamped = Math.min(maxH, Math.max(MIN_HEIGHT_PX, Math.ceil(rawHeight) + 4));
    setMeasuredHeight(clamped);
  };

  const handleMcpAppRpc = (msg: NonNullable<ReturnType<typeof parseMcpAppRpcMessage>>): void => {
    if (msg.kind === 'initialize') {
      postToFrame(buildMcpAppInitializeResult(msg.id, dark()));
      return;
    }
    if (msg.kind === 'ping') {
      postToFrame(buildMcpAppResult(msg.id, {}));
      return;
    }
    if (msg.kind === 'initialized') {
      if (local.initialToolInput !== undefined) {
        postToFrame(
          buildMcpAppNotification('ui/notifications/tool-input', {
            arguments: local.initialToolInput,
          }),
        );
      }
      if (local.initialToolResult !== undefined) {
        postToFrame(
          buildMcpAppNotification('ui/notifications/tool-result', {
            result: local.initialToolResult,
          }),
        );
      }
      return;
    }
    if (msg.kind === 'size_changed') {
      applyFrameHeight(msg.height);
      return;
    }
    if (msg.kind === 'tools_call') {
      const server = msg.server ?? effectiveServer() ?? '';
      if (server === '') {
        postToFrame(buildMcpAppError(msg.id, -32602, 'MCP server is unknown for tools/call'));
        return;
      }
      void handleIncomingMCPCall({
        kind: 'mcp_call',
        requestId: String(msg.id),
        replyProtocol: 'jsonrpc',
        rpcId: msg.id,
        server,
        tool: msg.tool,
        args: msg.args,
      });
      return;
    }
    if (msg.kind === 'ui_message') {
      handleChatAction(msg.prompt, msg.mode, msg.id);
      return;
    }
    if (msg.kind === 'open_link') {
      if (local.actionsDisabled === true || !isSafeExternalHttpUrl(msg.url)) {
        replyRpcOptional(msg.id, false, 'Blocked unsafe or disabled external link');
        return;
      }
      setPendingQueue((prev) => [...prev, { kind: 'open_link', rpcId: msg.id, url: msg.url }]);
    }
  };

  const onHostMessage = (event: MessageEvent): void => {
    const expectedWindow = iframeRef?.contentWindow;
    if (
      expectedWindow === null ||
      expectedWindow === undefined ||
      event.source !== expectedWindow
    ) {
      return;
    }
    if (allowsMcpAppRpc()) {
      const rpc = parseMcpAppRpcMessage(event.data);
      if (rpc !== null) {
        handleMcpAppRpc(rpc);
        return;
      }
    }
    const parsed = parseWidgetHostMessage(event.data, widgetId, bridgeToken);
    if (parsed === null) {
      return;
    }
    if (parsed.kind === 'resize') {
      applyFrameHeight(parsed.height);
      return;
    }
    if (parsed.kind === 'mcp_call') {
      void handleIncomingMCPCall({
        kind: 'mcp_call',
        requestId: parsed.requestId,
        replyProtocol: 'fabrik',
        server: parsed.server,
        tool: parsed.tool,
        args: parsed.args,
      });
      return;
    }
    if (parsed.kind === 'chat_action') {
      handleChatAction(parsed.prompt, parsed.mode);
    }
  };

  createEffect(() => {
    window.addEventListener('message', onHostMessage);
    onCleanup(() => {
      window.removeEventListener('message', onHostMessage);
    });
  });

  createEffect(() => {
    const isDark = dark();
    const vars = readHostWidgetPalette(isDark);
    postToFrame({
      type: 'fabrik-theme-update',
      id: widgetId,
      token: bridgeToken,
      dark: isDark,
      vars,
    });
    if (allowsMcpAppRpc()) {
      postToFrame(
        buildMcpAppNotification('ui/notifications/host-context-changed', {
          theme: isDark ? 'dark' : 'light',
          styles: { variables: vars },
        }),
      );
    }
  });

  onCleanup(() => {
    const queued = pendingQueue();
    if (queued.length > 0) {
      for (const item of queued) {
        if (item.kind === 'mcp_call') {
          replyToMcpCall(item, { ok: false, error: 'Widget unmounted' });
        } else {
          replyRpcOptional(item.rpcId, false, 'Widget unmounted');
        }
      }
      setPendingQueue([]);
    }
  });

  // Read initial theme untracked so runtime theme switches update via postMessage instead of reloading the iframe.
  const initialDark = untrack(() => dark());
  const srcdoc = createMemo((): string =>
    buildWidgetSrcdoc(local.html, widgetId, initialDark, bridgeToken),
  );

  const frameHeightPx = createMemo((): string => {
    const maxH = expanded() ? MAX_EXPANDED_HEIGHT_PX : MAX_HEIGHT_PX;
    const h = expanded() ? Math.max(measuredHeight(), 420) : measuredHeight();
    return `${Math.min(maxH, h).toString()}px`;
  });

  const copySource = (): void => {
    void navigator.clipboard
      .writeText(local.html)
      .then(() => {
        setCopied(true);
        toast('Widget source copied');
        window.setTimeout(() => {
          setCopied(false);
        }, 1500);
      })
      .catch(() => {
        toast('Copy failed');
      });
  };

  return (
    <div
      class={cn('overflow-hidden rounded-card border border-line bg-raised', local.class)}
      {...others}
    >
      <div class="flex items-center gap-2 border-b border-line px-2.5 py-1.5">
        <span
          class={cn(
            'size-4 shrink-0 text-muted',
            effectiveServer() !== null
              ? 'i-mdi-puzzle-outline text-accent'
              : 'i-mdi-widgets-outline',
          )}
          aria-hidden="true"
        />
        <span class="min-w-0 flex-1 truncate text-meta font-medium text-muted">
          {effectiveServer() !== null ? `MCP App · ${effectiveServer() ?? ''}` : 'Visual'}
        </span>
        <Show when={local.actionsDisabled === true}>
          <Badge variant="neutral">Read-only</Badge>
        </Show>
        <Show when={inFlightCount() > 0}>
          <span class="inline-flex items-center gap-1 rounded-pill border border-accent/30 bg-accent-bg px-1.5 py-px text-code text-accent-text">
            <Spinner size="xs" />
            <span>Running</span>
          </span>
        </Show>
        <FastTip label={expanded() ? 'Compact height' : 'Expand height'}>
          <IconButton
            size="sm"
            icon={expanded() ? 'i-mdi-arrow-collapse' : 'i-mdi-arrow-expand'}
            label={expanded() ? 'Compact visual' : 'Expand visual'}
            onClick={() => {
              setExpanded((value) => !value);
            }}
          />
        </FastTip>
        <FastTip label={showSource() ? 'Show visual' : 'Show source'}>
          <Button
            variant="ghost"
            size="sm"
            class="rounded-control px-2 py-1 text-body font-medium text-muted outline-none hover:bg-panel hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
            onClick={() => {
              setShowSource((visible) => !visible);
            }}
            type="button"
          >
            {showSource() ? 'Visual' : 'Source'}
          </Button>
        </FastTip>
        <FastTip label="Copy source">
          <IconButton
            size="sm"
            icon={copied() ? 'i-mdi-check' : 'i-mdi-content-copy'}
            label="Copy widget source"
            onClick={copySource}
          />
        </FastTip>
      </div>
      <Show when={activePending()}>
        {(pending) => {
          const mismatch = (): boolean => {
            const act = pending();
            return act.kind === 'mcp_call' && isServerMismatch(act.server);
          };
          return (
            <WidgetConfirmBanner
              pending={pending()}
              serverMismatch={mismatch()}
              onConfirm={confirmPending}
              onCancel={cancelPending}
            />
          );
        }}
      </Show>
      <Show
        fallback={
          <pre class="overflow-x-auto p-2.5 text-code leading-relaxed text-fg">{local.html}</pre>
        }
        when={!showSource()}
      >
        <Show
          fallback={<div class="p-3 text-meta">Rendering visual once stream completes…</div>}
          when={local.streaming !== true}
        >
          <iframe
            ref={(el) => {
              iframeRef = el;
            }}
            class="block w-full border-0 bg-transparent"
            sandbox="allow-scripts"
            srcdoc={srcdoc()}
            style={{ height: frameHeightPx() }}
            title="Fabrik inline visual"
          />
        </Show>
      </Show>
    </div>
  );
}
