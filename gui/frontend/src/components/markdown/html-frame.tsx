import {
  createEffect,
  createMemo,
  createSignal,
  on,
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
import { Badge } from '../ui/badge';
import { IconButton } from '../ui/icon-button';
import { Skeleton } from '../ui/skeleton';
import { Spinner } from '../ui/spinner';
import { HtmlFrameConfirmBanner, type PendingFrameAction } from './html-frame-banner';
import { buildHtmlFrameDocument } from './html-frame-document';
import { createMcpReadOnlyResolver } from './html-frame-read-only';
import { buildHtmlFrameTheme } from './html-frame-theme';
import {
  buildMcpAppError,
  buildMcpAppInitializeResult,
  buildMcpAppNotification,
  buildMcpAppResult,
  isSafeExternalHttpUrl,
  parseMcpAppRpcMessage,
  type JsonRpcId,
  type McpAppRpcMessage,
} from './mcp-app-protocol';

export const HTML_FRAME_MIN_HEIGHT_PX = 80;
export const HTML_FRAME_MAX_HEIGHT_PX = 2000;
export const HTML_FRAME_DEFAULT_HEIGHT_PX = 220;

/** Growth events inside this window that trip the resize guard. */
const RUNAWAY_WINDOW_MS = 1000;
const RUNAWAY_GROWTH_LIMIT = 20;

export interface HtmlFrameProps {
  readonly html: string;
  readonly title?: string;
  readonly heightHint?: number;
  readonly chrome?: 'bare' | 'card';
  readonly serverName?: string;
  readonly initialToolInput?: Readonly<Record<string, unknown>>;
  readonly initialToolResult?: unknown;
  readonly streaming?: boolean;
  readonly repoPath?: string | null;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly onChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
  readonly class?: string;
}

type McpCallAction = Extract<PendingFrameAction, { readonly kind: 'mcp_call' }>;
type ToolsCallMessage = Extract<McpAppRpcMessage, { readonly kind: 'tools_call' }>;

function clampHeight(raw: number): number {
  return Math.min(HTML_FRAME_MAX_HEIGHT_PX, Math.max(HTML_FRAME_MIN_HEIGHT_PX, Math.ceil(raw)));
}

function isIncreasingSize(next: number, previous: number): boolean {
  return next > previous;
}

/**
 * A sandboxed, theme-aware, auto-sized frame for agent-authored HTML and MCP-App
 * `ui://` resources. It speaks the MCP-Apps JSON-RPC postMessage protocol only:
 * the page reports its height, asks to open links, sends chat messages and calls
 * MCP tools, and the host answers with JSON-RPC results or a confirm banner.
 */
export function HtmlFrame(props: HtmlFrameProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'html',
    'title',
    'heightHint',
    'chrome',
    'serverName',
    'initialToolInput',
    'initialToolResult',
    'streaming',
    'repoPath',
    'actionsDisabled',
    'chatActionsDisabled',
    'disabledMcpServers',
    'onChatAction',
    'class',
  ]);
  const dark = isDarkTheme;
  const card = (): boolean => local.chrome === 'card';
  const [showSource, setShowSource] = createSignal(false);
  const [expanded, setExpanded] = createSignal(false);
  const [copied, setCopied] = createSignal(false);
  const [frozen, setFrozen] = createSignal(false);
  // The hint only seeds the height: later measurements come from size-changed.
  let initialHeight = clampHeight(untrack(() => local.heightHint) ?? HTML_FRAME_DEFAULT_HEIGHT_PX);
  const [measuredHeight, setMeasuredHeight] = createSignal(initialHeight);
  const [inFlightCount, setInFlightCount] = createSignal(0);
  const [pendingQueue, setPendingQueue] = createSignal<readonly PendingFrameAction[]>([]);
  let iframeRef: HTMLIFrameElement | undefined;
  let lastHeight = initialHeight;
  let disposed = false;
  const growthTimes: number[] = [];
  const resolveToolReadOnly = createMcpReadOnlyResolver(() => local.repoPath);
  const confirmedServers = new Set<string>();
  const actionsDisabledNow = (): boolean => local.actionsDisabled === true;

  onCleanup(() => {
    disposed = true;
  });

  // A new document or height hint starts a fresh resize budget instead of staying frozen.
  createEffect(
    on(
      () => [local.html, local.heightHint] as const,
      () => {
        const next = clampHeight(local.heightHint ?? HTML_FRAME_DEFAULT_HEIGHT_PX);
        initialHeight = next;
        lastHeight = next;
        growthTimes.length = 0;
        setFrozen(false);
        setMeasuredHeight(next);
      },
      { defer: true },
    ),
  );

  const serverName = createMemo((): string | null => (local.serverName ?? '').trim() || null);
  const activePending = createMemo((): PendingFrameAction | null => pendingQueue()[0] ?? null);
  // The srcdoc carries the theme of the moment it was built: re-themes go through
  // host-context-changed so a mounted page keeps its state.
  const initialDark = untrack(() => dark());
  const srcdoc = createMemo((): string =>
    buildHtmlFrameDocument({ html: local.html, theme: buildHtmlFrameTheme(initialDark) }),
  );

  const postToFrame = (message: unknown): void => {
    const target = iframeRef?.contentWindow;
    if (target === null || target === undefined) {
      return;
    }
    target.postMessage(message, '*');
  };

  const ack = (rpcId: JsonRpcId | null, ok: boolean, errorMessage?: string): void => {
    if (rpcId === null) {
      return;
    }
    postToFrame(
      ok
        ? buildMcpAppResult(rpcId, {})
        : buildMcpAppError(rpcId, -32000, errorMessage ?? 'Request cancelled'),
    );
  };

  const enqueue = (action: PendingFrameAction): void => {
    setPendingQueue((prev) => [...prev, action]);
  };

  const isServerMismatch = (server: string): boolean => {
    const expected = serverName();
    return expected !== null && server.trim().toLowerCase() !== expected.toLowerCase();
  };

  const applySize = (rawHeight: number): void => {
    const next = clampHeight(rawHeight);
    const now = Date.now();
    if (isIncreasingSize(next, lastHeight)) {
      growthTimes.push(now);
      while (growthTimes.length > 0 && now - (growthTimes[0] ?? now) > RUNAWAY_WINDOW_MS) {
        growthTimes.shift();
      }
      if (growthTimes.length > RUNAWAY_GROWTH_LIMIT) {
        setFrozen(true);
        return;
      }
    }
    lastHeight = next;
    setMeasuredHeight(next);
  };

  const executeMcpCall = async (call: McpCallAction): Promise<void> => {
    setInFlightCount((count) => count + 1);
    try {
      const repo = (local.repoPath ?? '').trim();
      const res = await api.canvasCallMCPTool(repo, call.server, call.tool, call.args);
      if (disposed) {
        return;
      }
      if (!res.isOk()) {
        postToFrame(buildMcpAppError(call.rpcId, -32000, res.error.message));
        return;
      }
      postToFrame(buildMcpAppResult(call.rpcId, res.value));
    } catch (err) {
      if (disposed) {
        return;
      }
      postToFrame(
        buildMcpAppError(call.rpcId, -32000, err instanceof Error ? err.message : String(err)),
      );
    } finally {
      setInFlightCount((count) => Math.max(0, count - 1));
    }
  };

  const handleChatAction = (
    prompt: string,
    mode: 'send' | 'draft',
    rpcId: JsonRpcId | null,
  ): void => {
    if (
      local.actionsDisabled === true ||
      local.chatActionsDisabled === true ||
      local.onChatAction === undefined
    ) {
      toast.message('Chat actions are unavailable right now');
      ack(rpcId, false, 'Chat actions are unavailable right now');
      return;
    }
    if (mode === 'send') {
      enqueue({ kind: 'chat_send', rpcId, prompt });
      return;
    }
    local.onChatAction(prompt, mode);
    ack(rpcId, true);
  };

  const handleOpenLink = (rpcId: JsonRpcId | null, url: string): void => {
    if (local.actionsDisabled === true || !isSafeExternalHttpUrl(url)) {
      ack(rpcId, false, 'Blocked unsafe or disabled external link');
      return;
    }
    enqueue({ kind: 'open_link', rpcId, url });
  };

  const handleToolsCall = async (msg: ToolsCallMessage): Promise<void> => {
    const server = msg.server ?? serverName() ?? '';
    if (server === '') {
      postToFrame(buildMcpAppError(msg.id, -32602, 'MCP server is unknown for tools/call'));
      return;
    }
    if (actionsDisabledNow()) {
      postToFrame(buildMcpAppError(msg.id, -32000, 'Frame actions are disabled in this view'));
      return;
    }
    if (local.disabledMcpServers?.has(server.toLowerCase()) === true) {
      postToFrame(
        buildMcpAppError(msg.id, -32000, `MCP server "${server}" is disabled for this session`),
      );
      return;
    }
    const call: McpCallAction = {
      kind: 'mcp_call',
      rpcId: msg.id,
      server,
      tool: msg.tool,
      args: msg.args,
    };
    if (isServerMismatch(server) || !confirmedServers.has(server.toLowerCase())) {
      enqueue(call);
      return;
    }
    if (await resolveToolReadOnly(server, msg.tool)) {
      if (!disposed && !actionsDisabledNow()) {
        await executeMcpCall(call);
      }
      return;
    }
    if (!disposed && !actionsDisabledNow()) {
      enqueue(call);
    }
  };

  const postInitialToolContext = (): void => {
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
  };

  const handleRpc = (msg: McpAppRpcMessage): void => {
    if (msg.kind === 'initialize') {
      postToFrame(buildMcpAppInitializeResult(msg.id, dark()));
      return;
    }
    if (msg.kind === 'ping') {
      postToFrame(buildMcpAppResult(msg.id, {}));
      return;
    }
    if (msg.kind === 'initialized') {
      postInitialToolContext();
      return;
    }
    if (msg.kind === 'size_changed') {
      applySize(msg.height);
      return;
    }
    if (msg.kind === 'tools_call') {
      void handleToolsCall(msg);
      return;
    }
    if (msg.kind === 'ui_message') {
      handleChatAction(msg.prompt, msg.mode, msg.id);
      return;
    }
    handleOpenLink(msg.id, msg.url);
  };

  const onHostMessage = (event: MessageEvent): void => {
    const expectedWindow = iframeRef?.contentWindow;
    if (expectedWindow === null || expectedWindow === undefined) {
      return;
    }
    if (event.source !== expectedWindow) {
      return;
    }
    const rpc = parseMcpAppRpcMessage(event.data);
    if (rpc === null) {
      return;
    }
    handleRpc(rpc);
  };

  const confirmPending = (): void => {
    const current = activePending();
    if (current === null) {
      return;
    }
    setPendingQueue((prev) => prev.slice(1));
    if (current.kind === 'chat_send') {
      local.onChatAction?.(current.prompt, 'send');
      ack(current.rpcId, true);
      return;
    }
    if (current.kind === 'open_link') {
      void api.openExternalURL(current.url).then((res) => {
        if (!res.isOk()) {
          toast.error(`Open link failed: ${res.error.message}`);
          ack(current.rpcId, false, res.error.message);
          return;
        }
        ack(current.rpcId, true);
      });
      return;
    }
    if (!isServerMismatch(current.server)) {
      confirmedServers.add(current.server.toLowerCase());
    }
    void executeMcpCall(current);
  };

  const cancelPending = (): void => {
    const current = activePending();
    if (current === null) {
      return;
    }
    setPendingQueue((prev) => prev.slice(1));
    ack(current.rpcId, false, 'Cancelled by user');
  };

  createEffect(() => {
    window.addEventListener('message', onHostMessage);
    onCleanup(() => {
      window.removeEventListener('message', onHostMessage);
    });
  });

  createEffect(() => {
    const theme = buildHtmlFrameTheme(dark());
    postToFrame(
      buildMcpAppNotification('ui/notifications/host-context-changed', {
        theme: theme.appearance,
        styles: { variables: theme.variables },
      }),
    );
  });

  onCleanup(() => {
    const queued = pendingQueue();
    for (const item of queued) {
      ack(item.rpcId, false, 'Frame unmounted');
    }
    if (queued.length > 0) {
      setPendingQueue([]);
    }
  });

  const copySource = (): void => {
    void navigator.clipboard
      .writeText(local.html)
      .then(() => {
        setCopied(true);
        toast('Frame source copied');
        window.setTimeout(() => {
          setCopied(false);
        }, 1500);
      })
      .catch(() => {
        toast('Copy failed');
      });
  };

  const frameHeightPx = (): string =>
    `${(expanded() ? HTML_FRAME_MAX_HEIGHT_PX : measuredHeight()).toString()}px`;

  const frameControls = (): JSX.Element => (
    <>
      <Show when={inFlightCount() > 0}>
        <span class="inline-flex items-center gap-1 rounded-pill border border-accent/30 bg-accent-bg px-1.5 py-px text-code text-accent-text">
          <Spinner size="xs" />
          <span>Running</span>
        </span>
      </Show>
      <IconButton
        size="sm"
        icon="i-mdi-code-tags"
        label={showSource() ? 'Show visual' : 'Show source'}
        active={showSource()}
        onClick={() => {
          setShowSource((visible) => !visible);
        }}
      />
      <IconButton
        size="sm"
        icon={copied() ? 'i-mdi-check' : 'i-mdi-content-copy'}
        label="Copy frame source"
        onClick={copySource}
      />
      <IconButton
        size="sm"
        icon={expanded() ? 'i-mdi-arrow-collapse' : 'i-mdi-arrow-expand'}
        label={expanded() ? 'Compact frame' : 'Expand frame'}
        active={expanded()}
        onClick={() => {
          setExpanded((value) => !value);
        }}
      />
    </>
  );

  return (
    <div
      class={cn(
        'group/frame relative min-w-0',
        card() && 'overflow-hidden rounded-card border border-line bg-raised',
        local.class,
      )}
      {...others}
    >
      <Show when={card()}>
        <div class="flex items-center gap-2 border-b border-line px-2.5 py-1.5">
          <span class="i-mdi-puzzle-outline size-4 shrink-0 text-accent" aria-hidden="true" />
          <span class="min-w-0 flex-1 truncate text-meta font-medium text-muted">
            MCP App · {serverName() ?? ''}
          </span>
          <Show when={local.actionsDisabled === true}>
            <Badge variant="neutral">Read-only</Badge>
          </Show>
          {frameControls()}
        </div>
      </Show>
      <Show when={activePending()}>
        {(pending) => {
          const serverMismatch = (): boolean => {
            const action = pending();
            return action.kind === 'mcp_call' && isServerMismatch(action.server);
          };
          return (
            <HtmlFrameConfirmBanner
              pending={pending()}
              serverMismatch={serverMismatch()}
              onConfirm={confirmPending}
              onCancel={cancelPending}
            />
          );
        }}
      </Show>
      <Show
        when={!showSource()}
        fallback={
          <pre class="overflow-x-auto p-2.5 text-code leading-relaxed text-fg">{local.html}</pre>
        }
      >
        <Show
          when={local.streaming !== true}
          fallback={
            <div class="flex flex-col gap-1.5 p-2">
              <Skeleton variant="block" class="h-55 w-full" />
              <span class="text-meta text-muted">Rendering visual once stream completes…</span>
            </div>
          }
        >
          <iframe
            ref={(el) => {
              iframeRef = el;
            }}
            class="block w-full border-0"
            sandbox="allow-scripts allow-forms"
            srcdoc={srcdoc()}
            style={{
              height: frameHeightPx(),
              'color-scheme': dark() ? 'dark' : 'light',
              background: 'transparent',
            }}
            title={local.title ?? 'Rendered HTML'}
          />
        </Show>
      </Show>
      <Show when={frozen()}>
        <div class="px-2 py-1 text-meta text-muted">Frame stopped resizing</div>
      </Show>
      <Show when={!card()}>
        <div class="pointer-events-none absolute right-2 top-2 flex items-center gap-1 rounded-control bg-raised/80 px-1 py-0.5 opacity-0 transition-fast group-focus-within/frame:pointer-events-auto group-focus-within/frame:opacity-100 group-hover/frame:pointer-events-auto group-hover/frame:opacity-100">
          <Show when={local.actionsDisabled === true}>
            <Badge variant="neutral">Read-only</Badge>
          </Show>
          {frameControls()}
        </div>
      </Show>
    </div>
  );
}
