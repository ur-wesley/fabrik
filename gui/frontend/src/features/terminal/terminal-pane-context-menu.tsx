import { Show, splitProps, type JSX } from 'solid-js';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuRoot,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from '../../components/ui/context-menu';

export interface TerminalPaneContextMenuProps {
  readonly isSplit: boolean;
  readonly canSplit: boolean;
  readonly runningTask: boolean;
  readonly hasSelection: () => boolean;
  readonly onFocusPane: () => void;
  readonly onCopy: () => void;
  readonly onPaste: () => void;
  readonly onFind: () => void;
  readonly onClear: () => void;
  readonly onSplitRight?: () => void;
  readonly onSplitDown?: () => void;
  readonly onToggleSplitDirection?: () => void;
  readonly onSendInterrupt?: () => void;
  readonly onRestart: () => void;
  readonly onClosePane?: () => void;
  readonly children: JSX.Element;
}

export function TerminalPaneContextMenu(props: TerminalPaneContextMenuProps): JSX.Element {
  const [local] = splitProps(props, [
    'isSplit',
    'canSplit',
    'runningTask',
    'hasSelection',
    'onFocusPane',
    'onCopy',
    'onPaste',
    'onFind',
    'onClear',
    'onSplitRight',
    'onSplitDown',
    'onToggleSplitDirection',
    'onSendInterrupt',
    'onRestart',
    'onClosePane',
    'children',
  ]);

  return (
    <ContextMenuRoot>
      <ContextMenuTrigger
        as="div"
        onContextMenu={() => local.onFocusPane()}
        class="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden"
      >
        {local.children}
      </ContextMenuTrigger>
      <ContextMenuContent>
        <ContextMenuItem
          iconClass="i-mdi-content-copy"
          shortcut="Mod+Shift+C"
          disabled={!local.hasSelection()}
          onSelect={local.onCopy}
        >
          Copy
        </ContextMenuItem>
        <ContextMenuItem
          iconClass="i-mdi-content-paste"
          shortcut="Mod+Shift+V"
          onSelect={local.onPaste}
        >
          Paste
        </ContextMenuItem>
        <ContextMenuItem iconClass="i-mdi-magnify" shortcut="Mod+F" onSelect={local.onFind}>
          Find…
        </ContextMenuItem>
        <ContextMenuItem iconClass="i-mdi-eraser" shortcut="Mod+L" onSelect={local.onClear}>
          Clear
        </ContextMenuItem>
        <ContextMenuSeparator />
        <ContextMenuItem
          iconClass="i-mdi-view-split-vertical"
          disabled={!local.canSplit || local.onSplitRight === undefined}
          onSelect={() => local.onSplitRight?.()}
        >
          Split Right
        </ContextMenuItem>
        <ContextMenuItem
          iconClass="i-mdi-view-split-horizontal"
          disabled={!local.canSplit || local.onSplitDown === undefined}
          onSelect={() => local.onSplitDown?.()}
        >
          Split Down
        </ContextMenuItem>
        <Show when={local.isSplit && local.onToggleSplitDirection !== undefined}>
          <ContextMenuItem
            iconClass="i-mdi-rotate-right"
            onSelect={() => local.onToggleSplitDirection?.()}
          >
            Switch Split Orientation
          </ContextMenuItem>
        </Show>
        <ContextMenuSeparator />
        <Show when={local.runningTask && local.onSendInterrupt !== undefined}>
          <ContextMenuItem
            iconClass="i-mdi-stop-circle-outline"
            onSelect={() => local.onSendInterrupt?.()}
          >
            Interrupt
          </ContextMenuItem>
        </Show>
        <ContextMenuItem iconClass="i-mdi-refresh" onSelect={local.onRestart}>
          Restart
        </ContextMenuItem>
        <Show when={local.onClosePane !== undefined}>
          <ContextMenuItem
            variant="destructive"
            iconClass="i-mdi-close"
            shortcut="Mod+Shift+W"
            onSelect={() => local.onClosePane?.()}
          >
            {local.isSplit ? 'Close Pane' : 'Close Tab'}
          </ContextMenuItem>
        </Show>
      </ContextMenuContent>
    </ContextMenuRoot>
  );
}
