import { createEffect, For, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { createPointerDropBinder, launchQuickReachTarget } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { normalizeProjectKey, useQuickReachStore } from '../../stores/quick-reach-store';
import type {
  QuickReachItem,
  QuickReachStack,
  QuickReachStackAction,
} from '../../types/quick-reach';
import { FastTip } from '../ui/action-tooltip';
import { Button } from '../ui/button';
import { QuickReachMiniItemButton, QuickReachMiniStackButton } from './quick-reach-mini-button';
import { isCopyableQuickReachKind } from './use-quick-reach-dir-drop';
import { createExternalDropZone } from './use-quick-reach-drop-zone';

export interface QuickReachCollapsedRailProps {
  readonly items: readonly QuickReachItem[];
  readonly stacks?: readonly QuickReachStack[];
  readonly repoPath: string | null;
  readonly onExpandPanel: () => void;
  readonly onOpenInTerminal?: (opts: {
    readonly title: string;
    readonly command?: string;
    readonly cwd: string;
  }) => void;
  readonly onOpenInViewer?: (fileRef: string) => void;
}

export function QuickReachCollapsedRail(props: QuickReachCollapsedRailProps): JSX.Element {
  const [local] = splitProps(props, [
    'items',
    'stacks',
    'repoPath',
    'onExpandPanel',
    'onOpenInTerminal',
    'onOpenInViewer',
  ]);
  const quickReach = useQuickReachStore();

  createEffect(() => {
    quickReach.actions.setActiveRepoPath(local.repoPath);
  });

  const canCopyQuickReachItem = (draggedId: string): boolean => {
    const it = quickReach.state.items().find((entry) => entry.id === draggedId);
    return it !== undefined && isCopyableQuickReachKind(it.kind);
  };

  const handleDropFilesToDir = (dirItem: QuickReachItem, sources: readonly string[]): void => {
    void quickReach.actions.copyToDirItem(dirItem.id, sources, local.repoPath);
  };

  const handleDropItemToDir = (draggedId: string, dirItem: QuickReachItem): void => {
    const src = quickReach.state.items().find((entry) => entry.id === draggedId);
    if (src !== undefined && src.target.trim() !== '') {
      void quickReach.actions.copyToDirItem(dirItem.id, [src.target], local.repoPath);
    }
  };

  const isStackRunning = (item: QuickReachItem): boolean =>
    item.stack_id !== '' &&
    quickReach.state.running().some((proc) => proc.stack_id === item.stack_id);

  const actionsForStack = (stackId: string): QuickReachStackAction[] =>
    quickReach.state
      .actions()
      .filter((a) => a.stack_id === stackId)
      .toSorted((a, b) => a.sort_order - b.sort_order);

  const runningCountForStack = (stackId: string): number =>
    quickReach.state.running().filter((proc) => proc.stack_id === stackId).length;

  const launchFromRail = (item: QuickReachItem): void => {
    void launchQuickReachTarget(item, {
      repoPath: local.repoPath,
      onOpenInTerminal: local.onOpenInTerminal,
      onOpenInViewer: local.onOpenInViewer,
      onUsed: (id) => quickReach.actions.markItemUsed(id),
    });
  };

  const pinPathsToRail = (paths: readonly string[], groupId: string): void => {
    const scope = quickReach.state.prefs().scope_filter;
    const projectKey = scope === 'project' ? normalizeProjectKey(local.repoPath) : '';
    void quickReach.actions
      .addPaths(paths, { groupId, projectKey, pinnedToRail: true })
      .then((n) => {
        if (n > 0) {
          toast.success(`Pinned ${n} shortcut${n === 1 ? '' : 's'} to rail`);
        } else if (paths.length > 0) {
          toast.info('Already in Quick Reach');
        }
      });
  };

  const dropZone = createExternalDropZone({
    zone: 'quick-reach',
    matchPayload: (p) => p.pin_to_rail,
    onIngestPaths: (paths, opts) => {
      pinPathsToRail(paths, opts.groupId);
    },
  });

  const bindRailPointerDrop = createPointerDropBinder((detail) => {
    dropZone.clearDragActive();
    pinPathsToRail(detail.sources, '');
  });

  return (
    <div
      ref={bindRailPointerDrop}
      data-testid="quick-reach-collapsed-rail"
      data-file-drop-target="true"
      data-drop-zone="quick-reach"
      data-group-id=""
      data-pin-to-rail="true"
      onDragEnter={dropZone.handleDragEnter}
      onDragOver={dropZone.handleDragOver}
      onDragLeave={dropZone.handleDragLeave}
      onDrop={(e) => dropZone.handleDrop(e, '', true)}
      class={cn(
        'flex min-h-0 w-full flex-1 flex-col items-center gap-1 overflow-y-auto px-1 transition-colors',
        dropZone.dragActive()
          ? 'rounded-control bg-accent-bg/20 ring-1 ring-inset ring-accent'
          : '',
      )}
    >
      <div class="my-0.5 h-px w-6 bg-line" aria-hidden="true" />

      <FastTip label="Open Quick Reach panel" placement="right">
        <Button
          variant="ghost"
          size="icon"
          aria-label="Open Quick Reach panel"
          onClick={() => local.onExpandPanel()}
          class="size-8 text-accent-text"
        >
          <span class="i-mdi-lightning-bolt-outline size-4" aria-hidden="true" />
        </Button>
      </FastTip>

      <For each={local.items}>
        {(item) => (
          <QuickReachMiniItemButton
            item={item}
            repoPath={local.repoPath}
            running={isStackRunning(item)}
            class="size-8"
            dotClass="right-1 top-1"
            canCopyQuickReachItem={canCopyQuickReachItem}
            onLaunch={launchFromRail}
            onDropFilesToDir={handleDropFilesToDir}
            onDropItemToDir={handleDropItemToDir}
          />
        )}
      </For>
      <For each={local.stacks ?? []}>
        {(stk) => (
          <QuickReachMiniStackButton
            stack={stk}
            actions={actionsForStack(stk.id)}
            runningCount={runningCountForStack(stk.id)}
            repoPath={local.repoPath}
            class="size-8"
            onLaunch={(s) => void quickReach.actions.launchStack(s.id, local.repoPath)}
            onStop={(s) => void quickReach.actions.stopStack(s.id)}
          />
        )}
      </For>
    </div>
  );
}
