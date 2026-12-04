import { Show, splitProps, type JSX } from 'solid-js';
import { ContextMenuContent, ContextMenuItem, ContextMenuSeparator } from '../ui/context-menu';

export interface DiffFileContextMenuProps {
  readonly isFocused: boolean;
  readonly hasPatch: boolean;
  readonly hasOpenExternal: boolean;
  readonly onSelect: () => void;
  readonly onToggleFocus: () => void;
  readonly onCopyPath: () => void;
  readonly onCopyPatch: () => void;
  readonly onOpenExternal?: () => void;
}

/** Right-click context menu for changed files in DiffFileTree. */
export function DiffFileContextMenu(props: DiffFileContextMenuProps): JSX.Element {
  const [local] = splitProps(props, [
    'isFocused',
    'hasPatch',
    'hasOpenExternal',
    'onSelect',
    'onToggleFocus',
    'onCopyPath',
    'onCopyPatch',
    'onOpenExternal',
  ]);

  return (
    <ContextMenuContent>
      <ContextMenuItem iconClass="i-mdi-file-eye-outline" onSelect={() => local.onSelect()}>
        Select
      </ContextMenuItem>
      <ContextMenuItem iconClass="i-mdi-target" onSelect={() => local.onToggleFocus()}>
        {local.isFocused ? 'Show All Files' : 'Focus Only This File'}
      </ContextMenuItem>
      <ContextMenuSeparator />
      <ContextMenuItem iconClass="i-mdi-link-variant" onSelect={() => local.onCopyPath()}>
        Copy Path
      </ContextMenuItem>
      <Show when={local.hasPatch}>
        <ContextMenuItem iconClass="i-mdi-content-copy" onSelect={() => local.onCopyPatch()}>
          Copy Patch
        </ContextMenuItem>
      </Show>
      <Show when={local.hasOpenExternal && local.onOpenExternal !== undefined}>
        <ContextMenuSeparator />
        <ContextMenuItem iconClass="i-mdi-open-in-new" onSelect={() => local.onOpenExternal?.()}>
          Open External
        </ContextMenuItem>
      </Show>
    </ContextMenuContent>
  );
}
