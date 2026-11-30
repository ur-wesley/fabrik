import type { DragDropProviderProps } from '@dnd-kit/solid';
import { createSignal, onCleanup } from 'solid-js';
import type { QuickReachStore } from '../../stores/quick-reach-store';
import type { QuickReachGroup, QuickReachItem } from '../../types/quick-reach';
import {
  createQuickReachModifiers,
  createQuickReachSensors,
  effectiveItemGroupId,
  groupsOrderChanged,
  itemsOrderChanged,
  moveQuickReachItemToGroup,
  quickReachDragPlugins,
  resolveOperationEntities,
  shuffleQuickReachGroups,
  shuffleQuickReachItemOverItem,
  toGroupDndId,
  toItemDndId,
  toQuickReachReorderMoves,
} from './quick-reach-dnd';
import { isCopyableQuickReachKind } from './use-quick-reach-dir-drop';

function hasCopyModifier(nativeEvent: Event | undefined): boolean {
  if (nativeEvent === undefined) {
    return false;
  }
  return (
    Reflect.get(nativeEvent, 'ctrlKey') === true || Reflect.get(nativeEvent, 'altKey') === true
  );
}

export function createQuickReachDnd(opts: {
  readonly store: QuickReachStore;
  readonly scrollContainerEl: () => HTMLElement | undefined;
  readonly repoPath?: () => string | null;
}) {
  const [previewItems, setPreviewItems] = createSignal<readonly QuickReachItem[] | null>(null);
  const [previewGroups, setPreviewGroups] = createSignal<readonly QuickReachGroup[] | null>(null);
  const [pendingCollapsedGroupId, setPendingCollapsedGroupId] = createSignal<string | null>(null);
  const [pendingCopyDirItemId, setPendingCopyDirItemId] = createSignal<string | null>(null);

  let dragStartItems: readonly QuickReachItem[] | null = null;
  let dragStartGroups: readonly QuickReachGroup[] | null = null;
  let suppressClick = false;
  let copyModifierHeld = false;
  let resetSuppressTimer: ReturnType<typeof setTimeout> | undefined;

  onCleanup(() => {
    if (resetSuppressTimer !== undefined) {
      clearTimeout(resetSuppressTimer);
    }
  });

  const sensors = createQuickReachSensors();
  const modifiers = createQuickReachModifiers(opts.scrollContainerEl);

  const isClickSuppressed = (): boolean => suppressClick;

  const onDragStart: NonNullable<DragDropProviderProps['onDragStart']> = (event) => {
    if (resetSuppressTimer !== undefined) {
      clearTimeout(resetSuppressTimer);
      resetSuppressTimer = undefined;
    }
    suppressClick = true;
    copyModifierHeld = hasCopyModifier(event.nativeEvent);
    setPendingCollapsedGroupId(null);
    setPendingCopyDirItemId(null);
    dragStartItems = [...opts.store.state.items()].toSorted((a, b) => a.sort_order - b.sort_order);
    dragStartGroups = [...opts.store.state.groups()].toSorted(
      (a, b) => a.sort_order - b.sort_order,
    );
  };

  const resolveCopyTargetDirId = (
    sourceId: string,
    targetId: string,
    items: readonly QuickReachItem[],
  ): string | null => {
    if (!copyModifierHeld) {
      return null;
    }
    const srcItem = items.find((it) => it.id === sourceId);
    const dstItem = items.find((it) => it.id === targetId);
    if (
      dstItem?.kind === 'dir' &&
      srcItem !== undefined &&
      srcItem.id !== dstItem.id &&
      isCopyableQuickReachKind(srcItem.kind)
    ) {
      return dstItem.id;
    }
    return null;
  };

  const onDragMove: NonNullable<DragDropProviderProps['onDragMove']> = (event) => {
    copyModifierHeld = hasCopyModifier(event.nativeEvent);
    if (!copyModifierHeld) {
      if (pendingCopyDirItemId() !== null) {
        setPendingCopyDirItemId(null);
      }
      return;
    }
    const { source, target } = resolveOperationEntities(event.operation);
    if (source?.kind === 'item' && target?.kind === 'item') {
      const currentItems = previewItems() ?? dragStartItems ?? opts.store.state.items();
      setPendingCopyDirItemId(resolveCopyTargetDirId(source.id, target.id, currentItems));
    }
  };

  const onDragOver: NonNullable<DragDropProviderProps['onDragOver']> = (event, manager) => {
    const { status, controller, canceled } = manager.dragOperation;
    if (!status.dragging || canceled || controller === undefined || controller.signal.aborted) {
      return;
    }
    const { source, target } = resolveOperationEntities(event.operation);
    if (source === null || target === null) {
      setPendingCollapsedGroupId(null);
      setPendingCopyDirItemId(null);
      return;
    }

    if (source.kind === 'item') {
      const currentItems =
        previewItems() ??
        dragStartItems ??
        [...opts.store.state.items()].toSorted((a, b) => a.sort_order - b.sort_order);
      const currentGroups = previewGroups() ?? opts.store.state.groups();
      const knownGroupIds = new Set(currentGroups.map((g) => g.id));
      const groupMode = opts.store.state.prefs().group_mode;

      if (target.kind === 'item') {
        setPendingCollapsedGroupId(null);
        const copyTargetDirId = resolveCopyTargetDirId(source.id, target.id, currentItems);
        if (copyTargetDirId !== null) {
          setPendingCopyDirItemId(copyTargetDirId);
          return;
        }
        setPendingCopyDirItemId(null);
        const next = shuffleQuickReachItemOverItem(currentItems, {
          sourceItemId: source.id,
          targetItemId: target.id,
          groupMode,
          knownGroupIds,
        });
        if (next !== null) {
          manager.collisionObserver.disable();
          setPreviewItems(next);
          void manager.actions.setDropTarget(toItemDndId(source.id)).then(() => {
            manager.collisionObserver.enable();
          });
        }
        return;
      }

      if ((target.kind === 'group' || target.kind === 'section') && groupMode === 'custom') {
        setPendingCopyDirItemId(null);
        const targetGroupId = target.kind === 'group' ? target.id : target.groupId;
        const targetGroup =
          target.kind === 'group' ? currentGroups.find((g) => g.id === targetGroupId) : undefined;
        if (targetGroup?.collapsed === true) {
          const sourceItem = currentItems.find((it) => it.id === source.id);
          const alreadyInGroup =
            sourceItem !== undefined &&
            effectiveItemGroupId(sourceItem, knownGroupIds) === targetGroupId;
          setPendingCollapsedGroupId(alreadyInGroup ? null : targetGroupId);
          return;
        }

        setPendingCollapsedGroupId(null);
        const next = moveQuickReachItemToGroup(currentItems, {
          sourceItemId: source.id,
          targetGroupId,
          knownGroupIds,
        });
        if (next !== null) {
          manager.collisionObserver.disable();
          setPreviewItems(next);
          void manager.actions.setDropTarget(toItemDndId(source.id)).then(() => {
            manager.collisionObserver.enable();
          });
        }
      }
      return;
    }

    if (source.kind === 'group' && target.kind === 'group') {
      setPendingCollapsedGroupId(null);
      setPendingCopyDirItemId(null);
      const currentGroups =
        previewGroups() ??
        dragStartGroups ??
        [...opts.store.state.groups()].toSorted((a, b) => a.sort_order - b.sort_order);
      const next = shuffleQuickReachGroups(currentGroups, source.id, target.id);
      if (next !== null) {
        manager.collisionObserver.disable();
        setPreviewGroups(next);
        void manager.actions.setDropTarget(toGroupDndId(source.id)).then(() => {
          manager.collisionObserver.enable();
        });
      }
    }
  };

  const onDragEnd: NonNullable<DragDropProviderProps['onDragEnd']> = (event) => {
    const pendingCollapsed = pendingCollapsedGroupId();
    const pendingCopyDir = pendingCopyDirItemId();
    const copyActive = copyModifierHeld || hasCopyModifier(event.nativeEvent);
    copyModifierHeld = false;
    setPendingCollapsedGroupId(null);
    setPendingCopyDirItemId(null);
    const startItems = dragStartItems;
    const startGroups = dragStartGroups;
    dragStartItems = null;
    dragStartGroups = null;

    if (event.canceled) {
      setPreviewItems(null);
      setPreviewGroups(null);
    } else {
      const { source } = resolveOperationEntities(event.operation);
      if (source?.kind === 'item') {
        if (pendingCopyDir !== null && copyActive) {
          const srcItem = (startItems ?? opts.store.state.items()).find(
            (it) => it.id === source.id,
          );
          setPreviewItems(null);
          if (srcItem !== undefined && srcItem.target.trim() !== '') {
            void opts.store.actions.copyToDirItem(
              pendingCopyDir,
              [srcItem.target],
              opts.repoPath?.() ?? null,
            );
          }
          resetSuppressTimer = setTimeout(() => {
            suppressClick = false;
            resetSuppressTimer = undefined;
          }, 0);
          return;
        }
        let finalItems = previewItems();
        if (pendingCollapsed !== null) {
          const base =
            finalItems ??
            startItems ??
            [...opts.store.state.items()].toSorted((a, b) => a.sort_order - b.sort_order);
          const knownGroupIds = new Set(
            (previewGroups() ?? opts.store.state.groups()).map((g) => g.id),
          );
          finalItems =
            moveQuickReachItemToGroup(base, {
              sourceItemId: source.id,
              targetGroupId: pendingCollapsed,
              knownGroupIds,
            }) ?? finalItems;
        }
        if (
          finalItems !== null &&
          startItems !== null &&
          itemsOrderChanged(startItems, finalItems)
        ) {
          void opts.store.actions.reorderItems(toQuickReachReorderMoves(finalItems));
        }
        setPreviewItems(null);
      } else if (source?.kind === 'group') {
        const finalGroups = previewGroups();
        if (
          finalGroups !== null &&
          startGroups !== null &&
          groupsOrderChanged(startGroups, finalGroups)
        ) {
          void opts.store.actions.reorderGroups(finalGroups.map((g) => g.id));
        }
        setPreviewGroups(null);
      } else {
        setPreviewItems(null);
        setPreviewGroups(null);
      }
    }

    resetSuppressTimer = setTimeout(() => {
      suppressClick = false;
      resetSuppressTimer = undefined;
    }, 0);
  };

  return {
    previewItems,
    previewGroups,
    pendingCollapsedGroupId,
    pendingCopyDirItemId,
    isClickSuppressed,
    sensors,
    modifiers,
    plugins: quickReachDragPlugins,
    onDragStart,
    onDragMove,
    onDragOver,
    onDragEnd,
  };
}
