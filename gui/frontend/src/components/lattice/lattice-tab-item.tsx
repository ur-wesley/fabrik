import { IconButton } from '../ui/icon-button';
import { useSortable } from '@dnd-kit/solid/sortable';
import { Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { ContextMenuRoot, ContextMenuTrigger } from '../ui/context-menu';
import { DOC_TAB_CLASS, docTabClass } from '../ui/tabs/doc-tab-classes';
import { useLattice, useLatticeRuntime } from './lattice-context';
import { LatticeTabContextMenuContent } from './lattice-tabs-menus';
import type { LatticeTabSortableData, LatticeTabsNode } from './lattice-types';

export interface SortableTabItemProps {
  readonly node: LatticeTabsNode;
  readonly viewId: string;
  readonly index: number;
  readonly active: boolean;
  readonly floatId: string | null;
  readonly parentSplitId: string | null;
}

export function SortableTabItem(props: SortableTabItemProps): JSX.Element {
  const [local] = splitProps(props, [
    'node',
    'viewId',
    'index',
    'active',
    'floatId',
    'parentSplitId',
  ]);
  const lattice = useLattice();
  const runtime = useLatticeRuntime();

  const sortable = useSortable({
    get id() {
      return `lattice-tab:${local.node.id}:${local.viewId}`;
    },
    get index() {
      return local.index;
    },
    get group() {
      return local.node.id;
    },
    get data(): LatticeTabSortableData {
      return {
        kind: 'tab',
        viewId: local.viewId,
        tabsId: local.node.id,
        fromFloatId: local.floatId,
        index: local.index,
      };
    },
  });

  const viewDef = () => runtime.getView(local.viewId);
  const title = () => viewDef()?.title ?? local.viewId;
  const icon = () => viewDef()?.icon ?? 'i-mdi-dock-window';
  const badge = () => viewDef()?.badge?.();
  const isPinned = () => local.node.pinnedTabs?.includes(local.viewId) === true;
  const canClose = () => viewDef()?.closable !== false && !isPinned();

  return (
    <ContextMenuRoot>
      <ContextMenuTrigger
        as="div"
        ref={sortable.ref}
        role="tab"
        tabIndex={local.active ? 0 : -1}
        aria-selected={local.active ? 'true' : 'false'}
        data-lattice-tab={local.viewId}
        data-active={local.active ? 'true' : 'false'}
        onPointerDown={() => lattice.actions.activateTab(local.node.id, local.viewId)}
        onKeyDown={(event: KeyboardEvent) => {
          if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault();
            lattice.actions.activateTab(local.node.id, local.viewId);
          }
        }}
        class={docTabClass(
          local.active,
          cn(
            'group/tab max-w-44 select-none active:scale-[0.98] motion-reduce:transition-none',
            sortable.isDragging() ? 'scale-95 opacity-45' : undefined,
          ),
        )}
      >
        <span class={cn(icon(), 'size-3.5 shrink-0')} aria-hidden="true" />
        <span class="truncate">{title()}</span>
        <Show when={badge() !== undefined}>
          <span class="rounded-pill border border-line bg-panel px-1 text-meta tnum text-muted">
            {badge()}
          </span>
        </Show>
        <Show when={isPinned()}>
          <span class="i-mdi-pin size-3 shrink-0 text-accent-text" aria-hidden="true" />
        </Show>
        <Show when={canClose()}>
          <IconButton
            size="sm"
            icon="i-mdi-close"
            label={`Close ${title()}`}
            type="button"
            onPointerDown={(event) => event.stopPropagation()}
            onClick={(event) => {
              event.stopPropagation();
              lattice.actions.closeView(local.viewId);
            }}
            class={cn(DOC_TAB_CLASS.closeButton, 'active:scale-90 motion-reduce:transition-none')}
          />
        </Show>
      </ContextMenuTrigger>
      <LatticeTabContextMenuContent
        node={local.node}
        viewId={local.viewId}
        floatId={local.floatId}
        parentSplitId={local.parentSplitId}
      />
    </ContextMenuRoot>
  );
}
