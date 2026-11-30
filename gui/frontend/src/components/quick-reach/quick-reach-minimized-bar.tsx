import { For, Show, splitProps, type JSX } from 'solid-js';
import type {
  QuickReachItem,
  QuickReachPanelTab,
  QuickReachStack,
  QuickReachStackAction,
} from '../../types/quick-reach';
import { QuickReachMiniItemButton, QuickReachMiniStackButton } from './quick-reach-mini-button';

export interface QuickReachMinimizedBarProps {
  readonly panelTab: QuickReachPanelTab;
  readonly items: readonly QuickReachItem[];
  readonly stacks: readonly QuickReachStack[];
  readonly repoPath: string | null;
  readonly runningStackIds: ReadonlySet<string>;
  readonly actionsForStack: (stackId: string) => readonly QuickReachStackAction[];
  readonly runningCountForStack: (stackId: string) => number;
  readonly canCopyQuickReachItem?: (draggedId: string) => boolean;
  readonly onLaunchItem: (item: QuickReachItem) => void;
  readonly onDropFilesToDir?: (targetDirItem: QuickReachItem, sources: readonly string[]) => void;
  readonly onDropItemToDir?: (draggedId: string, targetDirItem: QuickReachItem) => void;
  readonly onLaunchStack: (stack: QuickReachStack) => void;
  readonly onStopStack: (stack: QuickReachStack) => void;
}

export function QuickReachMinimizedBar(props: QuickReachMinimizedBarProps): JSX.Element {
  const [local] = splitProps(props, [
    'panelTab',
    'items',
    'stacks',
    'repoPath',
    'runningStackIds',
    'actionsForStack',
    'runningCountForStack',
    'canCopyQuickReachItem',
    'onLaunchItem',
    'onDropFilesToDir',
    'onDropItemToDir',
    'onLaunchStack',
    'onStopStack',
  ]);

  const unlinkedStacks = (): readonly QuickReachStack[] => {
    const linkedIds = new Set(local.items.map((it) => it.stack_id).filter((id) => id !== ''));
    return local.stacks.filter((stk) => !linkedIds.has(stk.id));
  };

  const hasElements = (): boolean => local.items.length > 0 || local.stacks.length > 0;

  const renderItems = (): JSX.Element => (
    <For each={local.items}>
      {(item) => (
        <QuickReachMiniItemButton
          item={item}
          repoPath={local.repoPath}
          running={item.stack_id !== '' && local.runningStackIds.has(item.stack_id)}
          canCopyQuickReachItem={local.canCopyQuickReachItem}
          onLaunch={local.onLaunchItem}
          onDropFilesToDir={local.onDropFilesToDir}
          onDropItemToDir={local.onDropItemToDir}
        />
      )}
    </For>
  );

  const renderStacks = (list: readonly QuickReachStack[]): JSX.Element => (
    <For each={list}>
      {(stk) => (
        <QuickReachMiniStackButton
          stack={stk}
          actions={local.actionsForStack(stk.id)}
          runningCount={local.runningCountForStack(stk.id)}
          repoPath={local.repoPath}
          onLaunch={local.onLaunchStack}
          onStop={local.onStopStack}
        />
      )}
    </For>
  );

  return (
    <Show when={hasElements()}>
      <div
        data-testid="quick-reach-minimized-bar"
        onWheel={(e) => {
          if (
            Math.abs(e.deltaY) > Math.abs(e.deltaX) &&
            e.currentTarget.scrollWidth > e.currentTarget.clientWidth
          ) {
            e.preventDefault();
            e.currentTarget.scrollLeft += e.deltaY;
          }
        }}
        class="flex shrink-0 items-center gap-1 overflow-x-auto px-2 py-1 no-scrollbar"
      >
        <Show
          when={local.panelTab === 'shortcuts'}
          fallback={
            <>
              {renderStacks(local.stacks)}
              {renderItems()}
            </>
          }
        >
          <>
            {renderItems()}
            {renderStacks(unlinkedStacks())}
          </>
        </Show>
      </div>
    </Show>
  );
}
