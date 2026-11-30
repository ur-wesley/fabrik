import { IconButton } from '../ui/icon-button';
import {
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  Show,
  splitProps,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { isDarkTheme } from '../../lib/theme';
import { cn } from '../../lib/utils';
import { FastTip } from '../ui/action-tooltip';
import { Button } from '../ui/button';
import {
  buildWidgetBridgeScript,
  extractDeclaredMcpServer,
  formatToolArgsPreview,
  generateWidgetBridgeToken,
  isReadOnlyMCPTool,
  parseWidgetHostMessage,
} from './widget-bridge';
import { Spinner } from '../ui/spinner';

export interface WidgetBlockProps {
  readonly html: string;
  readonly streaming?: boolean;
  readonly class?: string;
  readonly repoPath?: string | null;
  readonly actionsDisabled?: boolean;
  readonly onChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
}

interface PendingMCPAction {
  readonly requestId: string;
  readonly server: string;
  readonly tool: string;
  readonly args: Readonly<Record<string, unknown>>;
}

const DEFAULT_HEIGHT_PX = 220;
const MIN_HEIGHT_PX = 80;
const MAX_HEIGHT_PX = 720;
const MAX_EXPANDED_HEIGHT_PX = 960;

let widgetCounter = 0;

export function buildWidgetSrcdoc(
  fragment: string,
  widgetId: string,
  dark: boolean,
  bridgeToken: string = widgetId,
): string {
  const palette = dark
    ? '--bg:#18181b;--surface:#27272a;--fg:#f4f4f5;--muted:#a1a1aa;--border:#3f3f46;--accent:#38bdf8;--success:#4ade80;--warning:#fbbf24;--danger:#f87171;'
    : '--bg:#ffffff;--surface:#f4f4f5;--fg:#18181b;--muted:#71717a;--border:#e4e4e7;--accent:#0284c7;--success:#16a34a;--warning:#d97706;--danger:#dc2626;';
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

export function WidgetBlock(props: WidgetBlockProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'html',
    'streaming',
    'class',
    'repoPath',
    'actionsDisabled',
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
  const [pendingQueue, setPendingQueue] = createSignal<readonly PendingMCPAction[]>([]);
  let iframeRef: HTMLIFrameElement | undefined;
  const readOnlyCache = new Map<string, Map<string, boolean>>();

  const declaredServer = createMemo((): string | null => extractDeclaredMcpServer(local.html));
  const activePending = createMemo((): PendingMCPAction | null => pendingQueue()[0] ?? null);

  const replyToWidget = (
    requestId: string,
    payload:
      | { readonly ok: true; readonly result: unknown }
      | { readonly ok: false; readonly error: string },
  ): void => {
    const target = iframeRef?.contentWindow;
    if (target === null || target === undefined) {
      return;
    }
    target.postMessage(
      {
        type: 'fabrik-mcp-result',
        id: widgetId,
        token: bridgeToken,
        requestId,
        ...payload,
      },
      '*',
    );
  };

  const resolveToolReadOnly = async (server: string, tool: string): Promise<boolean> => {
    let serverMap = readOnlyCache.get(server);
    if (serverMap === undefined) {
      const repo = (local.repoPath ?? '').trim();
      const listed = await api.canvasListMCPTools(repo, server);
      if (listed.isOk()) {
        serverMap = new Map<string, boolean>();
        for (const item of listed.value) {
          serverMap.set(item.name, item.read_only === true);
        }
        readOnlyCache.set(server, serverMap);
      }
    }
    const annotated = serverMap?.get(tool);
    return isReadOnlyMCPTool(tool, annotated);
  };

  const executeMCPCall = async (call: PendingMCPAction): Promise<void> => {
    setInFlightCount((count) => count + 1);
    try {
      const repo = (local.repoPath ?? '').trim();
      const res = await api.canvasCallMCPTool(repo, call.server, call.tool, call.args);
      if (!res.isOk()) {
        replyToWidget(call.requestId, { ok: false, error: res.error.message });
        return;
      }
      replyToWidget(call.requestId, { ok: true, result: res.value });
    } catch (err) {
      replyToWidget(call.requestId, {
        ok: false,
        error: err instanceof Error ? err.message : String(err),
      });
    } finally {
      setInFlightCount((count) => Math.max(0, count - 1));
    }
  };

  const handleIncomingMCPCall = async (call: PendingMCPAction): Promise<void> => {
    if (local.actionsDisabled === true) {
      replyToWidget(call.requestId, {
        ok: false,
        error: 'Actions are temporarily disabled while the chat is busy',
      });
      return;
    }
    const readOnly = await resolveToolReadOnly(call.server, call.tool);
    if (readOnly) {
      await executeMCPCall(call);
      return;
    }
    setPendingQueue((prev) => [...prev, call]);
  };

  const confirmPending = (): void => {
    const current = activePending();
    if (current === null) {
      return;
    }
    setPendingQueue((prev) => prev.slice(1));
    void executeMCPCall(current);
  };

  const cancelPending = (): void => {
    const current = activePending();
    if (current === null) {
      return;
    }
    setPendingQueue((prev) => prev.slice(1));
    replyToWidget(current.requestId, { ok: false, error: 'Cancelled by user' });
  };

  const onHostMessage = (event: MessageEvent): void => {
    const parsed = parseWidgetHostMessage(event.data, widgetId, bridgeToken);
    if (parsed === null) {
      return;
    }
    if (parsed.kind === 'resize') {
      const maxH = expanded() ? MAX_EXPANDED_HEIGHT_PX : MAX_HEIGHT_PX;
      const clamped = Math.min(maxH, Math.max(MIN_HEIGHT_PX, Math.ceil(parsed.height) + 4));
      setMeasuredHeight(clamped);
      return;
    }
    if (parsed.kind === 'mcp_call') {
      void handleIncomingMCPCall({
        requestId: parsed.requestId,
        server: parsed.server,
        tool: parsed.tool,
        args: parsed.args,
      });
      return;
    }
    if (parsed.kind === 'chat_action') {
      if (local.actionsDisabled === true || local.onChatAction === undefined) {
        toast.message('Chat actions are unavailable right now');
        return;
      }
      local.onChatAction(parsed.prompt, parsed.mode);
    }
  };

  createEffect(() => {
    window.addEventListener('message', onHostMessage);
    onCleanup(() => {
      window.removeEventListener('message', onHostMessage);
    });
  });

  const srcdoc = createMemo((): string =>
    buildWidgetSrcdoc(local.html, widgetId, dark(), bridgeToken),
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
            declaredServer() !== null
              ? 'i-mdi-puzzle-outline text-accent'
              : 'i-mdi-widgets-outline',
          )}
          aria-hidden="true"
        />
        <span class="min-w-0 flex-1 truncate text-meta font-medium text-muted">
          {declaredServer() !== null ? `MCP App · ${declaredServer() ?? ''}` : 'Visual'}
        </span>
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
        {(pending) => (
          <div
            role="alert"
            class="flex flex-col gap-2 border-b border-warning/30 bg-warning-bg px-3 py-2 text-meta"
          >
            <div class="flex flex-wrap items-center gap-2">
              <span
                class="i-mdi-shield-alert-outline size-4 shrink-0 text-warning"
                aria-hidden="true"
              />
              <span class="min-w-0 flex-1 font-medium text-fg">
                Confirm MCP action:{' '}
                <span class="font-mono">
                  {pending().server} · {pending().tool}
                </span>
              </span>
              <div class="flex items-center gap-1.5">
                <Button size="sm" variant="outline" onClick={cancelPending}>
                  Cancel
                </Button>
                <Button size="sm" variant="primary" onClick={confirmPending}>
                  Confirm &amp; Run
                </Button>
              </div>
            </div>
            <Show when={Object.keys(pending().args).length > 0}>
              <pre class="max-h-28 overflow-auto rounded-control border border-line bg-panel px-2 py-1 text-code text-fg">
                {formatToolArgsPreview(pending().args)}
              </pre>
            </Show>
          </div>
        )}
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
