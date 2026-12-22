import { Show, splitProps, type JSX } from 'solid-js';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
} from '../../components/ui/context-menu';

export interface TerminalTabContextMenuProps {
  readonly isActive: boolean;
  readonly canSplit: boolean;
  readonly runningTask: boolean;
  readonly onOpen: () => void;
  readonly onRename: () => void;
  readonly onSplitRight: () => void;
  readonly onSplitDown: () => void;
  readonly onRestart: () => void;
  readonly onInterrupt: () => void;
  readonly onClose: () => void;
  /** Shows "Close Session" (kills the session of an adopted tab). Gated by the terminal permission. */
  readonly showCloseSession?: boolean;
  readonly onCloseSession?: () => void;
}

/** Right-click context menu for a tab inside TerminalTabBar. */
export function TerminalTabContextMenu(props: TerminalTabContextMenuProps): JSX.Element {
  const [local] = splitProps(props, [
    'isActive',
    'canSplit',
    'runningTask',
    'onOpen',
    'onRename',
    'onSplitRight',
    'onSplitDown',
    'onRestart',
    'onInterrupt',
    'onClose',
    'showCloseSession',
    'onCloseSession',
  ]);

  return (
    <ContextMenuContent>
      <ContextMenuItem
        shortcut="F2"
        iconClass="i-mdi-pencil-outline"
        onSelect={() => local.onRename()}
      >
        Rename
      </ContextMenuItem>
      <ContextMenuItem iconClass="i-mdi-console" onSelect={() => local.onOpen()}>
        {local.isActive ? 'Focus Tab' : 'Open Tab'}
      </ContextMenuItem>
      <Show when={local.isActive}>
        <ContextMenuSeparator />
        <ContextMenuItem
          iconClass="i-mdi-view-split-vertical"
          disabled={!local.canSplit}
          onSelect={() => local.onSplitRight()}
        >
          Split Right
        </ContextMenuItem>
        <ContextMenuItem
          iconClass="i-mdi-view-split-horizontal"
          disabled={!local.canSplit}
          onSelect={() => local.onSplitDown()}
        >
          Split Down
        </ContextMenuItem>
        <ContextMenuItem iconClass="i-mdi-refresh" onSelect={() => local.onRestart()}>
          Restart
        </ContextMenuItem>
        <Show when={local.runningTask}>
          <ContextMenuItem
            iconClass="i-mdi-stop-circle-outline"
            onSelect={() => local.onInterrupt()}
          >
            Interrupt
          </ContextMenuItem>
        </Show>
      </Show>
      <ContextMenuSeparator />
      <ContextMenuItem
        variant="destructive"
        iconClass="i-mdi-close"
        onSelect={() => local.onClose()}
      >
        Close Tab
      </ContextMenuItem>
      <Show when={local.showCloseSession === true}>
        <ContextMenuItem
          variant="destructive"
          iconClass="i-mdi-power"
          onSelect={() => local.onCloseSession?.()}
        >
          Close Session
        </ContextMenuItem>
      </Show>
    </ContextMenuContent>
  );
}
