import { Show, splitProps, type JSX } from 'solid-js';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
} from '../../components/ui/context-menu';

export interface ChatThreadContextMenuProps {
  readonly active: boolean;
  readonly pinned: boolean;
  readonly archived: boolean;
  readonly showStop: boolean;
  readonly confirmingDelete: boolean;
  readonly onOpen: () => void;
  readonly onTogglePin: () => void;
  readonly onRename: () => void;
  readonly onMoveToProject?: () => void;
  readonly onStop?: () => void;
  readonly onToggleArchive: () => void;
  readonly onDelete: () => void;
}

/** Right-click context menu for a thread row in ChatThreadList. */
export function ChatThreadContextMenu(props: ChatThreadContextMenuProps): JSX.Element {
  const [local] = splitProps(props, [
    'active',
    'pinned',
    'archived',
    'showStop',
    'confirmingDelete',
    'onOpen',
    'onTogglePin',
    'onRename',
    'onMoveToProject',
    'onStop',
    'onToggleArchive',
    'onDelete',
  ]);

  return (
    <ContextMenuContent>
      <ContextMenuItem iconClass="i-mdi-forum-outline" onSelect={() => local.onOpen()}>
        {local.active ? 'Focus Thread' : 'Open Thread'}
      </ContextMenuItem>
      <ContextMenuItem
        iconClass={local.pinned ? 'i-mdi-pin-off-outline' : 'i-mdi-pin-outline'}
        onSelect={() => local.onTogglePin()}
      >
        {local.pinned ? 'Unpin' : 'Pin'}
      </ContextMenuItem>
      <ContextMenuItem iconClass="i-mdi-pencil-outline" onSelect={() => local.onRename()}>
        Rename
      </ContextMenuItem>
      <Show when={local.onMoveToProject !== undefined}>
        <ContextMenuItem
          iconClass="i-mdi-folder-move-outline"
          onSelect={() => local.onMoveToProject?.()}
        >
          Move to project…
        </ContextMenuItem>
      </Show>
      <Show when={local.showStop && local.onStop !== undefined}>
        <ContextMenuItem iconClass="i-mdi-stop-circle-outline" onSelect={() => local.onStop?.()}>
          Stop
        </ContextMenuItem>
      </Show>
      <ContextMenuItem
        iconClass={local.archived ? 'i-mdi-archive-arrow-up-outline' : 'i-mdi-archive-outline'}
        onSelect={() => local.onToggleArchive()}
      >
        {local.archived ? 'Restore' : 'Archive'}
      </ContextMenuItem>
      <ContextMenuSeparator />
      <ContextMenuItem
        variant="destructive"
        iconClass="i-mdi-trash-can-outline"
        onSelect={() => local.onDelete()}
      >
        {local.confirmingDelete ? 'Confirm Delete' : 'Delete'}
      </ContextMenuItem>
    </ContextMenuContent>
  );
}
