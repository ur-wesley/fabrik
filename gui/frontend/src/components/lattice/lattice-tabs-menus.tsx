import { For, Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { FastTip } from '../ui/action-tooltip';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
} from '../ui/context-menu';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '../ui/dropdown-menu';
import { useLattice, useLatticeRuntime } from './lattice-context';
import type { LatticeDockEdge, LatticeTabsNode } from './lattice-types';

export interface LatticePanelMenuProps {
  readonly node: LatticeTabsNode;
  readonly viewId: string;
  readonly floatId: string | null;
  readonly parentSplitId: string | null;
}

const SPLIT_EDGE_ACTIONS: readonly {
  readonly edge: LatticeDockEdge;
  readonly label: string;
  readonly icon: string;
}[] = [
  { edge: 'right', label: 'Split right', icon: 'i-mdi-dock-right' },
  { edge: 'left', label: 'Split left', icon: 'i-mdi-dock-left' },
  { edge: 'bottom', label: 'Split down', icon: 'i-mdi-dock-bottom' },
  { edge: 'top', label: 'Split up', icon: 'i-mdi-dock-top' },
];

function useTabMenuActions(
  getProps: () => {
    readonly node: LatticeTabsNode;
    readonly viewId: string | null;
    readonly floatId: string | null;
    readonly parentSplitId: string | null;
  },
) {
  const lattice = useLattice();
  const runtime = useLatticeRuntime();

  const viewDef = () => {
    const id = getProps().viewId;
    return id !== null ? runtime.getView(id) : undefined;
  };
  const isPinned = () => {
    const id = getProps().viewId;
    return id !== null && getProps().node.pinnedTabs?.includes(id) === true;
  };
  const canClose = () => getProps().viewId !== null && viewDef()?.closable !== false && !isPinned();
  const canPin = () => getProps().viewId !== null && viewDef()?.pinnable !== false;

  const splitWithSelf = (edge: LatticeDockEdge): void => {
    const id = getProps().viewId;
    if (id !== null) {
      lattice.actions.splitPanelWithView(getProps().node.id, id, edge);
    }
  };

  return {
    lattice,
    isPinned,
    canClose,
    canPin,
    splitWithSelf,
  };
}

export function LatticeTabContextMenuContent(props: LatticePanelMenuProps): JSX.Element {
  const [local] = splitProps(props, ['node', 'viewId', 'floatId', 'parentSplitId']);
  const model = useTabMenuActions(() => local);

  return (
    <ContextMenuContent>
      <Show when={local.floatId === null}>
        <ContextMenuItem onSelect={() => model.lattice.actions.zoomInto(local.node.id)}>
          <span class="i-mdi-magnify-plus-outline mr-2 size-4 text-muted" aria-hidden="true" />
          Zoom panel
        </ContextMenuItem>
        <Show when={local.parentSplitId}>
          {(parentId) => (
            <ContextMenuItem onSelect={() => model.lattice.actions.zoomInto(parentId())}>
              <span class="i-mdi-arrow-expand-all mr-2 size-4 text-muted" aria-hidden="true" />
              Zoom parent split
            </ContextMenuItem>
          )}
        </Show>
        <ContextMenuSeparator />
      </Show>

      <ContextMenuSub>
        <ContextMenuSubTrigger>
          <span class="i-mdi-view-split-vertical mr-2 size-4 text-muted" aria-hidden="true" />
          Split tab…
        </ContextMenuSubTrigger>
        <ContextMenuSubContent>
          <For each={SPLIT_EDGE_ACTIONS}>
            {(item) => (
              <ContextMenuItem onSelect={() => model.splitWithSelf(item.edge)}>
                <span class={cn(item.icon, 'mr-2 size-4 text-muted')} aria-hidden="true" />
                {item.label}
              </ContextMenuItem>
            )}
          </For>
        </ContextMenuSubContent>
      </ContextMenuSub>

      <ContextMenuItem onSelect={() => model.lattice.actions.floatView(local.viewId)}>
        <span
          class="i-mdi-picture-in-picture-top-right mr-2 size-4 text-muted"
          aria-hidden="true"
        />
        Float tab
      </ContextMenuItem>
      <Show when={local.floatId === null && local.node.tabs.length > 1}>
        <ContextMenuItem onSelect={() => model.lattice.actions.floatNode(local.node.id)}>
          <span class="i-mdi-dock-window mr-2 size-4 text-muted" aria-hidden="true" />
          Float panel group
        </ContextMenuItem>
      </Show>

      <ContextMenuSeparator />

      <Show when={model.canPin()}>
        <ContextMenuItem
          onSelect={() => model.lattice.actions.togglePinTab(local.node.id, local.viewId)}
        >
          <span
            class={
              model.isPinned()
                ? 'i-mdi-pin-off-outline mr-2 size-4 text-muted'
                : 'i-mdi-pin-outline mr-2 size-4 text-muted'
            }
            aria-hidden="true"
          />
          {model.isPinned() ? 'Unpin tab' : 'Pin tab'}
        </ContextMenuItem>
      </Show>

      <ContextMenuItem onSelect={() => model.lattice.actions.hideView(local.viewId)}>
        <span class="i-mdi-eye-off-outline mr-2 size-4 text-muted" aria-hidden="true" />
        Hide (keep alive)
      </ContextMenuItem>

      <Show when={model.canClose()}>
        <ContextMenuItem
          variant="destructive"
          onSelect={() => model.lattice.actions.closeView(local.viewId)}
        >
          <span class="i-mdi-close mr-2 size-4" aria-hidden="true" />
          Close tab
        </ContextMenuItem>
      </Show>
    </ContextMenuContent>
  );
}

export interface LatticePanelOverflowButtonProps {
  readonly node: LatticeTabsNode;
  readonly activeViewId: string | null;
  readonly floatId: string | null;
  readonly parentSplitId: string | null;
}

export function LatticePanelOverflowButton(props: LatticePanelOverflowButtonProps): JSX.Element {
  const [local] = splitProps(props, ['node', 'activeViewId', 'floatId', 'parentSplitId']);
  const model = useTabMenuActions(() => ({
    node: local.node,
    viewId: local.activeViewId,
    floatId: local.floatId,
    parentSplitId: local.parentSplitId,
  }));

  return (
    <DropdownMenuRoot>
      <FastTip label="Panel actions">
        <DropdownMenuTrigger
          as="button"
          type="button"
          aria-label="Panel actions"
          class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
        >
          <span class="i-mdi-dots-horizontal size-4" aria-hidden="true" />
        </DropdownMenuTrigger>
      </FastTip>
      <DropdownMenuContent>
        <Show when={local.floatId === null}>
          <DropdownMenuItem onSelect={() => model.lattice.actions.zoomInto(local.node.id)}>
            <span class="i-mdi-magnify-plus-outline mr-2 size-4 text-muted" aria-hidden="true" />
            Zoom panel
          </DropdownMenuItem>
          <Show when={local.parentSplitId}>
            {(parentId) => (
              <DropdownMenuItem onSelect={() => model.lattice.actions.zoomInto(parentId())}>
                <span class="i-mdi-arrow-expand-all mr-2 size-4 text-muted" aria-hidden="true" />
                Zoom parent split
              </DropdownMenuItem>
            )}
          </Show>
        </Show>

        <Show when={local.activeViewId}>
          {(vid) => (
            <>
              <DropdownMenuSub>
                <DropdownMenuSubTrigger>
                  <span
                    class="i-mdi-view-split-vertical mr-2 size-4 text-muted"
                    aria-hidden="true"
                  />
                  Split active tab…
                </DropdownMenuSubTrigger>
                <DropdownMenuSubContent>
                  <For each={SPLIT_EDGE_ACTIONS}>
                    {(item) => (
                      <DropdownMenuItem onSelect={() => model.splitWithSelf(item.edge)}>
                        <span class={cn(item.icon, 'mr-2 size-4 text-muted')} aria-hidden="true" />
                        {item.label}
                      </DropdownMenuItem>
                    )}
                  </For>
                </DropdownMenuSubContent>
              </DropdownMenuSub>

              <DropdownMenuItem onSelect={() => model.lattice.actions.floatView(vid())}>
                <span
                  class="i-mdi-picture-in-picture-top-right mr-2 size-4 text-muted"
                  aria-hidden="true"
                />
                Float active tab
              </DropdownMenuItem>

              <Show when={model.canPin()}>
                <DropdownMenuItem
                  onSelect={() => model.lattice.actions.togglePinTab(local.node.id, vid())}
                >
                  <span
                    class={
                      model.isPinned()
                        ? 'i-mdi-pin-off-outline mr-2 size-4 text-muted'
                        : 'i-mdi-pin-outline mr-2 size-4 text-muted'
                    }
                    aria-hidden="true"
                  />
                  {model.isPinned() ? 'Unpin active tab' : 'Pin active tab'}
                </DropdownMenuItem>
              </Show>

              <DropdownMenuSeparator />
              <DropdownMenuItem onSelect={() => model.lattice.actions.hideView(vid())}>
                <span class="i-mdi-eye-off-outline mr-2 size-4 text-muted" aria-hidden="true" />
                Hide active tab (keep alive)
              </DropdownMenuItem>
              <Show when={model.canClose()}>
                <DropdownMenuItem
                  variant="destructive"
                  onSelect={() => model.lattice.actions.closeView(vid())}
                >
                  <span class="i-mdi-close mr-2 size-4" aria-hidden="true" />
                  Close active tab
                </DropdownMenuItem>
              </Show>
            </>
          )}
        </Show>

        <Show when={local.floatId === null}>
          <DropdownMenuItem onSelect={() => model.lattice.actions.floatNode(local.node.id)}>
            <span class="i-mdi-dock-window mr-2 size-4 text-muted" aria-hidden="true" />
            Float entire panel
          </DropdownMenuItem>
        </Show>
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}
