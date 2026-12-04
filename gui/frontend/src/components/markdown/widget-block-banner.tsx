import { Show, type JSX } from 'solid-js';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import type { JsonRpcId } from './mcp-app-protocol';
import { formatToolArgsPreview } from './widget-bridge';

export type PendingWidgetAction =
  | {
      readonly kind: 'mcp_call';
      readonly requestId: string;
      readonly replyProtocol: 'fabrik' | 'jsonrpc';
      readonly rpcId?: JsonRpcId;
      readonly server: string;
      readonly tool: string;
      readonly args: Readonly<Record<string, unknown>>;
    }
  | {
      readonly kind: 'chat_send';
      readonly rpcId?: JsonRpcId | null;
      readonly prompt: string;
    }
  | {
      readonly kind: 'open_link';
      readonly rpcId?: JsonRpcId | null;
      readonly url: string;
    };

export interface WidgetConfirmBannerProps {
  readonly pending: PendingWidgetAction;
  readonly serverMismatch: boolean;
  readonly onConfirm: () => void;
  readonly onCancel: () => void;
}

export function WidgetConfirmBanner(props: WidgetConfirmBannerProps): JSX.Element {
  const detailText = (): string => {
    const item = props.pending;
    if (item.kind === 'mcp_call') {
      return Object.keys(item.args).length > 0 ? formatToolArgsPreview(item.args) : '';
    }
    if (item.kind === 'open_link') {
      return item.url;
    }
    return item.prompt;
  };

  const confirmLabel = (): string => {
    if (props.pending.kind === 'chat_send') {
      return 'Confirm & Send';
    }
    if (props.pending.kind === 'open_link') {
      return 'Open link';
    }
    return 'Confirm & Run';
  };

  return (
    <div
      role="alert"
      class="flex flex-col gap-2 border-b border-warning/30 bg-warning-bg px-3 py-2 text-meta"
    >
      <div class="flex flex-wrap items-center gap-2">
        <span class="i-mdi-shield-alert-outline size-4 shrink-0 text-warning" aria-hidden="true" />
        <span class="min-w-0 flex-1 font-medium text-fg">
          <Show
            when={props.pending.kind === 'mcp_call'}
            fallback={
              <span>
                {props.pending.kind === 'open_link' ? 'Confirm external link' : 'Confirm chat send'}
              </span>
            }
          >
            Confirm MCP action:{' '}
            <span class="font-mono">
              {props.pending.kind === 'mcp_call'
                ? `${props.pending.server} · ${props.pending.tool}`
                : ''}
            </span>
            <Show when={props.serverMismatch}>
              <Badge variant="warning" class="ml-1.5">
                Server mismatch
              </Badge>
            </Show>
          </Show>
        </span>
        <div class="flex items-center gap-1.5">
          <Button size="sm" variant="outline" onClick={() => props.onCancel()}>
            Cancel
          </Button>
          <Button size="sm" variant="primary" onClick={() => props.onConfirm()}>
            {confirmLabel()}
          </Button>
        </div>
      </div>
      <Show when={detailText() !== ''}>
        <pre class="max-h-28 overflow-auto rounded-control border border-line bg-panel px-2 py-1 text-code text-fg">
          {detailText()}
        </pre>
      </Show>
    </div>
  );
}
