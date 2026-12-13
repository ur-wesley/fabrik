import { For, Show, createSignal, splitProps, type JSX } from 'solid-js';
import type { MCPToolInfo } from '../../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { TruncateTip } from '../../../components/ui/action-tooltip';
import { Badge } from '../../../components/ui/badge';
import { Button } from '../../../components/ui/button';
import { IconButton } from '../../../components/ui/icon-button';
import { Spinner } from '../../../components/ui/spinner';
import { Switch } from '../../../components/ui/switch';
import { api } from '../../../lib/api';
import { cn } from '../../../lib/utils';
import type { CanvasChatMCPStatus } from '../../../types/canvas';

export interface ChatContextMCPRowProps {
  readonly item: CanvasChatMCPStatus;
  readonly repoPath: string;
  readonly saving: boolean;
  readonly retrying: boolean;
  readonly anyRetrying: boolean;
  readonly onToggle: (item: CanvasChatMCPStatus, nextEnabled: boolean) => void;
  readonly onRetry: (item: CanvasChatMCPStatus) => void;
}

export function ChatContextMCPRow(props: ChatContextMCPRowProps): JSX.Element {
  const [local] = splitProps(props, [
    'item',
    'repoPath',
    'saving',
    'retrying',
    'anyRetrying',
    'onToggle',
    'onRetry',
  ]);

  const [toolsOpen, setToolsOpen] = createSignal(false);
  const [toolsLoading, setToolsLoading] = createSignal(false);
  const [toolsError, setToolsError] = createSignal<string | null>(null);
  const [toolsList, setToolsList] = createSignal<readonly MCPToolInfo[] | null>(null);

  const toggleToolsPreview = async (): Promise<void> => {
    const next = !toolsOpen();
    setToolsOpen(next);
    if (!next || toolsList() !== null || toolsLoading()) {
      return;
    }
    setToolsLoading(true);
    setToolsError(null);
    const res = await api.canvasListMCPTools(local.repoPath, local.item.name);
    setToolsLoading(false);
    if (!res.isOk()) {
      setToolsError(res.error.message);
      return;
    }
    setToolsList(res.value);
  };

  const isUntrusted = (): boolean => local.item.probe_state === 'untrusted';
  const isDisabledDefault = (): boolean =>
    local.item.probe_state === 'disabled' && local.item.available && !local.item.enabled;

  return (
    <li class="flex flex-col gap-1.5 py-1.5">
      <div class="flex items-center justify-between gap-2">
        <div class="flex min-w-0 flex-1 flex-col gap-0.5">
          <div class="flex items-center gap-1.5">
            <Show when={local.item.overridden}>
              <span class="size-1.5 shrink-0 rounded-pill bg-accent" aria-hidden="true" />
            </Show>
            <TruncateTip
              title={`${local.item.name} (${local.item.source} · ${local.item.transport}${local.item.config_path ? ` · ${local.item.config_path}` : ''})`}
              triggerClass={cn(
                'min-w-0 truncate text-body',
                local.item.available ? 'text-fg' : 'text-muted',
              )}
            >
              {local.item.name}
            </TruncateTip>
          </div>
          <div class="flex flex-wrap items-center gap-1">
            <Badge variant={local.item.overridden ? 'info' : 'neutral'}>{local.item.source}</Badge>
            <span class="text-code text-muted">{local.item.transport}</span>
            <Show when={local.item.repo_local === true}>
              <Badge variant="warning">repo-local</Badge>
            </Show>
            <Show when={local.item.enabled && local.item.available}>
              <Badge variant="neutral">
                {local.item.probe_state === 'ready' ? 'verified' : 'configured'}
              </Badge>
            </Show>
            <Show when={isUntrusted()}>
              <Badge variant="warning">untrusted</Badge>
            </Show>
            <Show when={!local.item.available && !isUntrusted()}>
              <Badge variant="danger">unavailable</Badge>
            </Show>
            <Show when={isDisabledDefault()}>
              <Badge variant="neutral">off in config</Badge>
            </Show>
          </div>
          <Show when={!local.item.available && (local.item.error ?? '') !== ''}>
            <TruncateTip
              title={local.item.error ?? ''}
              triggerClass={cn(
                'truncate text-dense',
                isUntrusted() ? 'text-warning' : 'text-danger',
              )}
            >
              {local.item.error ?? ''}
            </TruncateTip>
          </Show>
        </div>
        <div class="flex shrink-0 items-center gap-1">
          <Show when={isUntrusted()}>
            <Button
              size="sm"
              variant="outline"
              disabled={local.anyRetrying}
              onClick={() => local.onRetry(local.item)}
              class="h-control-sm px-1.5 text-dense"
            >
              <Show when={local.retrying} fallback="Trust & Connect">
                <Spinner size="xs" />
              </Show>
            </Button>
          </Show>
          <Show when={local.item.available}>
            <IconButton
              icon={toolsOpen() ? 'i-mdi-chevron-up' : 'i-mdi-wrench-outline'}
              label={`Inspect tools for ${local.item.name}`}
              size="sm"
              onClick={() => void toggleToolsPreview()}
            />
          </Show>
          <IconButton
            icon={local.retrying ? undefined : 'i-mdi-refresh'}
            label={`Retry MCP server ${local.item.name}`}
            size="sm"
            disabled={local.anyRetrying}
            onClick={() => local.onRetry(local.item)}
          >
            <Show when={local.retrying}>
              <Spinner size="sm" class="text-muted" />
            </Show>
          </IconButton>
          <span
            class="inline-flex shrink-0"
            title={
              !local.item.available
                ? local.item.error || 'MCP server did not pass health check'
                : undefined
            }
          >
            <Switch
              size="sm"
              checked={local.item.enabled && local.item.available}
              disabled={local.saving || !local.item.available}
              aria-label={`Toggle MCP server ${local.item.name}`}
              onChange={(next) => local.onToggle(local.item, next)}
            />
          </span>
        </div>
      </div>

      <Show when={toolsOpen()}>
        <div class="border-l border-line-subtle pl-2 text-dense">
          <Show when={toolsLoading()}>
            <div class="flex items-center gap-1.5 py-1 text-muted">
              <Spinner size="xs" />
              <span>Loading tools…</span>
            </div>
          </Show>
          <Show when={toolsError() !== null}>
            <p class="py-0.5 text-danger">{toolsError() ?? ''}</p>
          </Show>
          <Show when={toolsList()}>
            {(list) => (
              <Show
                when={list().length > 0}
                fallback={<p class="py-0.5 text-muted">No tools advertised</p>}
              >
                <div class="flex max-h-36 flex-col gap-0.5 overflow-y-auto py-0.5">
                  <span class="text-code text-muted">{list().length} tools</span>
                  <For each={list()}>
                    {(tool) => (
                      <div class="flex items-center justify-between gap-1.5 py-0.5">
                        <TruncateTip
                          title={tool.description || tool.name}
                          triggerClass="min-w-0 truncate font-mono text-fg"
                        >
                          {tool.name}
                        </TruncateTip>
                        <div class="flex shrink-0 items-center gap-1">
                          <Show when={(tool.resource_uri ?? '') !== ''}>
                            <Badge variant="info">UI</Badge>
                          </Show>
                          <Badge variant={tool.read_only ? 'success' : 'warning'}>
                            {tool.read_only ? 'read' : 'write'}
                          </Badge>
                        </div>
                      </div>
                    )}
                  </For>
                </div>
              </Show>
            )}
          </Show>
        </div>
      </Show>
    </li>
  );
}
