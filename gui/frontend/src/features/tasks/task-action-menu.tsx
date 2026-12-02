import { For, Match, Switch, type Component, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { FastTip } from '../../components/ui/action-tooltip';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
} from '../../components/ui/context-menu';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { cn } from '../../lib/utils';
import type { CanvasThought } from '../../types/canvas';
import type { Issue } from '../../types/issue';
import {
  buildTaskMenuEntries,
  copyIssueIdToClipboard,
  type TaskMenuEntry,
  type TaskTableActions,
} from './task-menu-model';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface TaskMenuProps {
  readonly issue: Issue;
  readonly hasBoard: boolean;
  readonly latestJob?: CanvasQueueJob;
  readonly linkedThought?: CanvasThought;
  readonly onSelect: (id: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly actions: TaskTableActions;
}

export interface TaskActionsButtonProps extends TaskMenuProps {
  readonly onHighlight?: (id: string) => void;
  readonly buttonClass?: string;
}

interface MenuComponentSet {
  readonly Item: Component<{
    readonly variant?: 'default' | 'destructive';
    readonly iconClass?: string;
    readonly shortcut?: string;
    readonly disabled?: boolean;
    readonly onSelect?: () => void;
    readonly children?: JSX.Element;
  }>;
  readonly Separator: Component;
  readonly Sub: Component<{ readonly children?: JSX.Element }>;
  readonly SubTrigger: Component<{
    readonly iconClass?: string;
    readonly children?: JSX.Element;
  }>;
  readonly SubContent: Component<{
    readonly class?: string;
    readonly children?: JSX.Element;
  }>;
}

const CONTEXT_MENU_COMPONENTS: MenuComponentSet = {
  Item: ContextMenuItem,
  Separator: ContextMenuSeparator,
  Sub: ContextMenuSub,
  SubTrigger: ContextMenuSubTrigger,
  SubContent: ContextMenuSubContent,
};

const DROPDOWN_MENU_COMPONENTS: MenuComponentSet = {
  Item: DropdownMenuItem,
  Separator: DropdownMenuSeparator,
  Sub: DropdownMenuSub,
  SubTrigger: DropdownMenuSubTrigger,
  SubContent: DropdownMenuSubContent,
};

function renderTaskMenuEntries(props: TaskMenuProps, components: MenuComponentSet): JSX.Element {
  const perms = useRemotePermissions();
  const entries = (): readonly TaskMenuEntry[] =>
    buildTaskMenuEntries(
      {
        issue: props.issue,
        hasBoard: props.hasBoard,
        latestJob: props.latestJob,
        linkedThought: props.linkedThought,
      },
      {
        onOpen: props.onSelect,
        onCopyId: copyIssueIdToClipboard,
        onOpenJob: props.onOpenJob,
        onOpenThought: props.onOpenThought,
        actions: props.actions,
      },
    );

  return (
    <For each={entries()}>
      {(entry) => (
        <Switch>
          <Match when={entry.kind === 'separator'}>
            <components.Separator />
          </Match>
          <Match when={entry.kind === 'item' ? entry : undefined}>
            {(item) => (
              <components.Item
                variant={item().variant}
                iconClass={item().iconClass}
                shortcut={item().shortcut}
                disabled={item().disabled}
                onSelect={item().onSelect}
              >
                {item().label}
              </components.Item>
            )}
          </Match>
          <Match when={entry.kind === 'submenu' ? entry : undefined}>
            {(submenu) => (
              <components.Sub>
                <components.SubTrigger iconClass={submenu().iconClass}>
                  {submenu().label}
                </components.SubTrigger>
                <components.SubContent class="min-w-44">
                  <For each={submenu().items}>
                    {(opt) => (
                      <components.Item
                        iconClass={opt.current ? 'i-mdi-check' : opt.iconClass}
                        disabled={opt.current || !perms.can(Capability.CapEdit)}
                        onSelect={() => submenu().onSelectStatus(opt.status)}
                      >
                        {opt.label}
                      </components.Item>
                    )}
                  </For>
                </components.SubContent>
              </components.Sub>
            )}
          </Match>
        </Switch>
      )}
    </For>
  );
}

/** Right-click context menu for any task card or table row. */
export function TaskContextMenu(props: TaskMenuProps): JSX.Element {
  return (
    <ContextMenuContent class="min-w-52">
      {renderTaskMenuEntries(props, CONTEXT_MENU_COMPONENTS)}
    </ContextMenuContent>
  );
}

/** Single-click `⋯` dropdown trigger mirroring `TaskContextMenu` without covering card text. */
export function TaskActionsButton(props: TaskActionsButtonProps): JSX.Element {
  return (
    <DropdownMenuRoot placement="bottom-end">
      <FastTip label="Task actions" triggerClass="shrink-0">
        <DropdownMenuTrigger
          type="button"
          aria-label={`Actions for ${props.issue.id}`}
          onPointerDown={(e: PointerEvent) => e.stopPropagation()}
          onClick={(e: MouseEvent) => {
            e.stopPropagation();
            props.onHighlight?.(props.issue.id);
          }}
          class={cn(
            'flex size-5 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-raised hover:text-fg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent data-[expanded]:bg-raised data-[expanded]:text-fg',
            props.buttonClass,
          )}
        >
          <span class="i-mdi-dots-horizontal size-3.5" aria-hidden="true" />
        </DropdownMenuTrigger>
      </FastTip>
      <DropdownMenuContent class="min-w-52">
        {renderTaskMenuEntries(props, DROPDOWN_MENU_COMPONENTS)}
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}
