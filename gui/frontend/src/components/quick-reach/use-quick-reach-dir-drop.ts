import { createSignal, getOwner, onCleanup, onMount } from 'solid-js';
import { toast } from 'solid-sonner';
import { hasNativeWindow } from '../../lib/api';
import {
  createPointerDropBinder,
  extractCopyableSourcesFromDataTransfer,
  FABRIK_NATIVE_DRAG_EVENT,
  isExternalIntakeDrag,
  parseNativeDragHoverEvent,
} from '../../lib/launcher';
import type { QuickReachItem, QuickReachKind } from '../../types/quick-reach';

export const QUICK_REACH_DRAG_MIME = 'application/x-fabrik-quickreach-item';

const COPYABLE_QUICK_REACH_KINDS = new Set<QuickReachKind>(['file', 'image', 'binary', 'dir']);

let activeDraggedItem: { readonly id: string; readonly kind: QuickReachKind } | null = null;

export function isCopyableQuickReachKind(kind: QuickReachKind): boolean {
  return COPYABLE_QUICK_REACH_KINDS.has(kind);
}

export function setActiveDraggedQuickReachItem(item: QuickReachItem | null): void {
  activeDraggedItem = item === null ? null : { id: item.id, kind: item.kind };
}

export function startQuickReachItemDrag(
  event: DragEvent,
  item: QuickReachItem,
  allowReorder: boolean,
): void {
  const canCopy = isCopyableQuickReachKind(item.kind);
  if (!allowReorder && !canCopy) {
    return;
  }
  const dt = event.dataTransfer;
  setActiveDraggedQuickReachItem(item);
  if (dt === null) {
    return;
  }
  dt.setData(QUICK_REACH_DRAG_MIME, item.id);
  if (canCopy && item.target.trim() !== '') {
    dt.setData('text/plain', item.target.trim());
  }
  let effectAllowed: DataTransfer['effectAllowed'] = 'move';
  if (canCopy && allowReorder) {
    effectAllowed = 'copyMove';
  } else if (canCopy) {
    effectAllowed = 'copy';
  }
  dt.effectAllowed = effectAllowed;
}

export interface QuickReachDirDropOptions {
  readonly item: () => QuickReachItem;
  readonly canCopyQuickReachItem?: (draggedId: string) => boolean;
  readonly onDropFilesToDir?: (targetDirItem: QuickReachItem, sources: readonly string[]) => void;
  readonly onDropQuickReachItemToDir?: (draggedId: string, targetDirItem: QuickReachItem) => void;
}

export function createQuickReachDirDropTarget(opts: QuickReachDirDropOptions) {
  const [dirDragActive, setDirDragActive] = createSignal(false);
  let dragDepth = 0;

  const handleNativeHover = (ev: Event): void => {
    const detail = parseNativeDragHoverEvent(ev);
    if (detail?.zone === 'quick-reach-dir' && detail.itemId === opts.item().id) {
      setDirDragActive(true);
    } else {
      dragDepth = 0;
      setDirDragActive(false);
    }
  };

  if (getOwner() !== null && typeof window !== 'undefined') {
    onMount(() => {
      window.addEventListener(FABRIK_NATIVE_DRAG_EVENT, handleNativeHover);
      onCleanup(() => window.removeEventListener(FABRIK_NATIVE_DRAG_EVENT, handleNativeHover));
    });
  }

  const isTargetEnabled = (): boolean =>
    opts.item().kind === 'dir' && opts.onDropFilesToDir !== undefined;

  const canAcceptDrag = (dt: DataTransfer | null): boolean => {
    if (!isTargetEnabled() || dt === null) {
      return false;
    }
    if (dt.types.includes(QUICK_REACH_DRAG_MIME)) {
      if (activeDraggedItem === null) {
        return false;
      }
      return (
        activeDraggedItem.id !== opts.item().id &&
        isCopyableQuickReachKind(activeDraggedItem.kind) &&
        opts.onDropQuickReachItemToDir !== undefined
      );
    }
    return isExternalIntakeDrag(dt);
  };

  const handleDragEnter = (event: DragEvent): void => {
    if (!canAcceptDrag(event.dataTransfer)) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    dragDepth += 1;
    setDirDragActive(true);
  };

  const handleDragOver = (event: DragEvent): void => {
    const dt = event.dataTransfer;
    if (!canAcceptDrag(dt)) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    if (dt !== null) {
      dt.dropEffect = 'copy';
    }
    if (!dirDragActive()) {
      setDirDragActive(true);
    }
  };

  const handleDragLeave = (): void => {
    if (!dirDragActive()) {
      return;
    }
    dragDepth = Math.max(0, dragDepth - 1);
    if (dragDepth === 0) {
      setDirDragActive(false);
    }
  };

  /** Returns true when the drop was consumed by the directory copy target. */
  const handleDrop = (event: DragEvent): boolean => {
    dragDepth = 0;
    setDirDragActive(false);
    const target = opts.item();
    if (target.kind !== 'dir' || opts.onDropFilesToDir === undefined) {
      return false;
    }
    const dt = event.dataTransfer;
    if (dt === null) {
      return false;
    }

    const draggedId = dt.getData(QUICK_REACH_DRAG_MIME).trim();
    if (draggedId !== '') {
      const canCopyDragged =
        opts.canCopyQuickReachItem !== undefined
          ? opts.canCopyQuickReachItem(draggedId)
          : activeDraggedItem !== null &&
            activeDraggedItem.id === draggedId &&
            isCopyableQuickReachKind(activeDraggedItem.kind);
      setActiveDraggedQuickReachItem(null);
      if (draggedId === target.id) {
        return false;
      }
      if (canCopyDragged && opts.onDropQuickReachItemToDir !== undefined) {
        event.preventDefault();
        event.stopPropagation();
        opts.onDropQuickReachItemToDir(draggedId, target);
        return true;
      }
      return false;
    }

    if (!isExternalIntakeDrag(dt)) {
      return false;
    }

    const sources = extractCopyableSourcesFromDataTransfer(dt);
    if (sources.length > 0) {
      event.preventDefault();
      event.stopPropagation();
      opts.onDropFilesToDir(target, sources);
      return true;
    }

    const types = Array.from(dt.types ?? []);
    if (hasNativeWindow() && types.includes('Files')) {
      // Let native OS Files drop bubble to Wails WindowFilesDropped, which resolves
      // attributes from this element's data-drop-zone="quick-reach-dir" & data-item-id.
      event.preventDefault();
      return true;
    }

    event.preventDefault();
    event.stopPropagation();
    toast.error('Only existing files or folders can be copied into a directory');
    return true;
  };

  const bindPointerElement = createPointerDropBinder((detail) => {
    const target = opts.item();
    if (target.kind !== 'dir' || opts.onDropFilesToDir === undefined) {
      return;
    }
    if (detail.draggedQuickReachId !== '') {
      if (detail.draggedQuickReachId === target.id) {
        return;
      }
      const canCopy = opts.canCopyQuickReachItem?.(detail.draggedQuickReachId) ?? true;
      if (canCopy && opts.onDropQuickReachItemToDir !== undefined) {
        opts.onDropQuickReachItemToDir(detail.draggedQuickReachId, target);
      }
      return;
    }
    if (detail.sources.length > 0) {
      opts.onDropFilesToDir(target, detail.sources);
    }
  });

  return {
    dirDragActive,
    bindPointerElement,
    handleDragEnter,
    handleDragOver,
    handleDragLeave,
    handleDrop,
  };
}
