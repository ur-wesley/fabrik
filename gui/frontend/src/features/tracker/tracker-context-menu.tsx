import { Show, splitProps, type JSX } from 'solid-js';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
} from '../../components/ui/context-menu';

export interface TrackerJobContextMenuProps {
  readonly status: string;
  readonly allowReorder?: boolean;
  readonly busy: boolean;
  readonly hasThoughtChat?: boolean;
  readonly onOpen: () => void;
  readonly onOpenChat?: () => void;
  readonly onMoveUp?: () => void;
  readonly onMoveDown?: () => void;
  readonly onCancel: () => void;
  readonly onRetry: () => void;
  readonly onRemove: () => void;
}

/** Right-click context menu for sequential or parallel queue job rows in Tracker. */
export function TrackerJobContextMenu(props: TrackerJobContextMenuProps): JSX.Element {
  const [local] = splitProps(props, [
    'status',
    'allowReorder',
    'busy',
    'hasThoughtChat',
    'onOpen',
    'onOpenChat',
    'onMoveUp',
    'onMoveDown',
    'onCancel',
    'onRetry',
    'onRemove',
  ]);

  const isActive = (): boolean => local.status === 'running' || local.status === 'queued';
  const isRetryable = (): boolean =>
    local.status === 'failed' || local.status === 'cancelled' || local.status === 'done';

  return (
    <ContextMenuContent>
      <ContextMenuItem iconClass="i-mdi-eye-outline" onSelect={() => local.onOpen()}>
        Open
      </ContextMenuItem>
      <Show when={local.hasThoughtChat && local.onOpenChat !== undefined}>
        <ContextMenuItem iconClass="i-mdi-chat-outline" onSelect={() => local.onOpenChat?.()}>
          Open Chat
        </ContextMenuItem>
      </Show>
      <Show
        when={
          local.allowReorder === true &&
          local.onMoveUp !== undefined &&
          local.onMoveDown !== undefined
        }
      >
        <ContextMenuSeparator />
        <ContextMenuItem
          iconClass="i-mdi-chevron-up"
          disabled={local.status !== 'queued' || local.busy}
          onSelect={() => local.onMoveUp?.()}
        >
          Move Up
        </ContextMenuItem>
        <ContextMenuItem
          iconClass="i-mdi-chevron-down"
          disabled={local.status !== 'queued' || local.busy}
          onSelect={() => local.onMoveDown?.()}
        >
          Move Down
        </ContextMenuItem>
      </Show>
      <Show when={isActive() || isRetryable()}>
        <ContextMenuSeparator />
      </Show>
      <Show when={isActive()}>
        <ContextMenuItem
          variant="destructive"
          iconClass="i-mdi-close"
          onSelect={() => local.onCancel()}
        >
          Cancel
        </ContextMenuItem>
      </Show>
      <Show when={isRetryable()}>
        <ContextMenuItem iconClass="i-mdi-refresh" onSelect={() => local.onRetry()}>
          {local.status === 'done' ? 'Re-run' : 'Retry'}
        </ContextMenuItem>
      </Show>
      <Show when={!isActive()}>
        <ContextMenuSeparator />
        <ContextMenuItem
          variant="destructive"
          iconClass="i-mdi-trash-can-outline"
          onSelect={() => local.onRemove()}
        >
          Remove
        </ContextMenuItem>
      </Show>
    </ContextMenuContent>
  );
}

export interface TrackerBatchContextMenuProps {
  readonly collapsed: boolean;
  readonly hasRetryable: boolean;
  readonly busy: boolean;
  readonly onToggleCollapse: () => void;
  readonly onRetryFailed: () => void;
}

/** Right-click context menu for Tracker batch run headers. */
export function TrackerBatchContextMenu(props: TrackerBatchContextMenuProps): JSX.Element {
  const [local] = splitProps(props, [
    'collapsed',
    'hasRetryable',
    'busy',
    'onToggleCollapse',
    'onRetryFailed',
  ]);

  return (
    <ContextMenuContent>
      <ContextMenuItem
        iconClass={
          local.collapsed ? 'i-mdi-unfold-more-horizontal' : 'i-mdi-unfold-less-horizontal'
        }
        onSelect={() => local.onToggleCollapse()}
      >
        {local.collapsed ? 'Expand' : 'Collapse'}
      </ContextMenuItem>
      <Show when={local.hasRetryable}>
        <ContextMenuItem
          iconClass="i-mdi-refresh"
          disabled={local.busy}
          onSelect={() => local.onRetryFailed()}
        >
          Retry Failed Steps
        </ContextMenuItem>
      </Show>
    </ContextMenuContent>
  );
}
