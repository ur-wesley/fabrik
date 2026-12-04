import { Show, createEffect, splitProps, type JSX } from 'solid-js';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { ErrorFallback } from '../ui/error-fallback';
import { Skeleton } from '../ui/skeleton';
import { WidgetBlock } from './widget-block';

export interface McpAppResourceBlockProps {
  readonly server: string;
  readonly uri: string;
  readonly repoPath?: string | null;
  readonly initialToolInput?: Readonly<Record<string, unknown>>;
  readonly initialToolResult?: unknown;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly onChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
  readonly class?: string;
}

export function McpAppResourceBlock(props: McpAppResourceBlockProps): JSX.Element {
  const [local] = splitProps(props, [
    'server',
    'uri',
    'repoPath',
    'initialToolInput',
    'initialToolResult',
    'actionsDisabled',
    'chatActionsDisabled',
    'disabledMcpServers',
    'onChatAction',
    'class',
  ]);

  const resourceMachine = createAsyncDecisionPreset<
    { readonly repoPath: string; readonly server: string; readonly uri: string },
    string
  >({
    id: 'mcp-app-resource:load',
    run: async ({ repoPath, server, uri }) => {
      const res = await api.canvasReadMCPResource(repoPath, server, uri);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      const html = (res.value.text ?? '').trim();
      if (html === '') {
        throw new Error(`Resource ${uri} returned empty content`);
      }
      return html;
    },
  });

  const loadResource = (force = false): void => {
    resourceMachine.send({
      type: 'LOAD',
      input: {
        repoPath: (local.repoPath ?? '').trim(),
        server: local.server.trim(),
        uri: local.uri.trim(),
      },
      force,
    });
  };

  createEffect(() => {
    loadResource(false);
  });

  const html = (): string | null => resourceMachine.context().data;
  const err = (): string | null => resourceMachine.context().error;
  const loading = (): boolean =>
    resourceMachine.status() === 'loading' || resourceMachine.status() === 'revalidating';

  return (
    <Show
      when={html()}
      fallback={
        <Show
          when={err() !== null && !loading()}
          fallback={<Skeleton variant="block" class="h-36 w-full" />}
        >
          <ErrorFallback
            variant="compact"
            title={`MCP App (${local.server})`}
            message={err() ?? 'Failed to load MCP resource'}
            onRetry={() => loadResource(true)}
            class={local.class}
          />
        </Show>
      }
    >
      {(content) => (
        <WidgetBlock
          html={content()}
          serverName={local.server}
          initialToolInput={local.initialToolInput}
          initialToolResult={local.initialToolResult}
          protocolMode="both"
          repoPath={local.repoPath}
          actionsDisabled={local.actionsDisabled}
          chatActionsDisabled={local.chatActionsDisabled}
          disabledMcpServers={local.disabledMcpServers}
          onChatAction={local.onChatAction}
          class={local.class}
        />
      )}
    </Show>
  );
}
