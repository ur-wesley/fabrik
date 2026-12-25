import { Events } from '@wailsio/runtime';
import { createSignal, onCleanup, onMount } from 'solid-js';
import { toast } from 'solid-sonner';
import { hasNativeWindow } from '../../lib/api';
import {
  extractDroppedEntriesFromDataTransfer,
  FABRIK_NATIVE_DRAG_EVENT,
  isExternalIntakeDrag,
  parseNativeDragHoverEvent,
  parseWailsFilesDroppedEvent,
  WAILS_FILES_DROPPED_EVENT,
  type WailsFilesDroppedPayload,
} from '../../lib/launcher';

export interface QuickReachDropZoneOptions {
  readonly zone: string;
  readonly matchPayload?: (payload: WailsFilesDroppedPayload) => boolean;
  readonly onIngestPaths: (
    paths: readonly string[],
    opts: { readonly groupId: string; readonly pinToRail: boolean },
  ) => void;
}

function isInsideDirDropTarget(target: EventTarget | null): boolean {
  return target instanceof Element && target.closest('[data-drop-zone="quick-reach-dir"]') !== null;
}

function readHoverFromTarget(target: EventTarget | null): {
  readonly groupId: string;
  readonly label: string;
} {
  if (!(target instanceof Element)) {
    return { groupId: '', label: '' };
  }
  const groupEl = target.closest<HTMLElement>('[data-drop-zone="quick-reach"][data-group-id]');
  if (groupEl === null) {
    return { groupId: '', label: '' };
  }
  return {
    groupId: groupEl.getAttribute('data-group-id') ?? '',
    label: groupEl.getAttribute('data-drop-label') ?? '',
  };
}

export function createExternalDropZone(opts: QuickReachDropZoneOptions) {
  const [dragActive, setDragActive] = createSignal(false);
  const [hoveredGroupId, setHoveredGroupId] = createSignal('');
  const [hoveredLabel, setHoveredLabel] = createSignal('');

  const clearDragActive = (): void => {
    setDragActive(false);
    setHoveredGroupId('');
    setHoveredLabel('');
  };

  const handleWindowClear = (): void => {
    clearDragActive();
  };

  const handleNativeHover = (ev: Event): void => {
    const detail = parseNativeDragHoverEvent(ev);
    if (
      detail !== null &&
      detail.zone === opts.zone &&
      (opts.matchPayload === undefined ||
        opts.matchPayload({
          zone: detail.zone,
          group_id: detail.groupId,
          item_id: detail.itemId,
          pin_to_rail: detail.pinToRail,
          files: ['_'],
        }))
    ) {
      setDragActive(true);
      setHoveredGroupId(detail.groupId);
      setHoveredLabel(detail.label);
      return;
    }
    if (dragActive()) {
      clearDragActive();
    } else {
      setHoveredGroupId('');
      setHoveredLabel('');
    }
  };

  onMount(() => {
    window.addEventListener('drop', handleWindowClear, true);
    window.addEventListener('dragend', handleWindowClear);
    window.addEventListener('blur', handleWindowClear);
    window.addEventListener(FABRIK_NATIVE_DRAG_EVENT, handleNativeHover);

    let unsubWails: (() => void) | undefined;
    if (hasNativeWindow()) {
      unsubWails = Events.On(WAILS_FILES_DROPPED_EVENT, (ev) => {
        const raw: unknown = Array.isArray(ev.data) ? ev.data[0] : ev.data;
        const payload = parseWailsFilesDroppedEvent(raw);
        if (payload === null) {
          return;
        }
        if (payload.zone !== opts.zone) {
          return;
        }
        if (opts.matchPayload !== undefined && !opts.matchPayload(payload)) {
          return;
        }
        clearDragActive();
        opts.onIngestPaths(payload.files, {
          groupId: payload.group_id,
          pinToRail: payload.pin_to_rail,
        });
      });
    }
    onCleanup(() => {
      window.removeEventListener('drop', handleWindowClear, true);
      window.removeEventListener('dragend', handleWindowClear);
      window.removeEventListener('blur', handleWindowClear);
      window.removeEventListener(FABRIK_NATIVE_DRAG_EVENT, handleNativeHover);
      unsubWails?.();
    });
  });

  const handleDragEnter = (event: DragEvent): void => {
    const dt = event.dataTransfer;
    if (!isExternalIntakeDrag(dt)) {
      return;
    }
    if (isInsideDirDropTarget(event.target)) {
      clearDragActive();
      return;
    }
    event.preventDefault();
    setDragActive(true);
    const hover = readHoverFromTarget(event.target);
    setHoveredGroupId(hover.groupId);
    setHoveredLabel(hover.label);
  };

  const handleDragOver = (event: DragEvent): void => {
    const dt = event.dataTransfer;
    if (!isExternalIntakeDrag(dt)) {
      return;
    }
    if (isInsideDirDropTarget(event.target)) {
      if (dragActive()) {
        clearDragActive();
      }
      return;
    }
    event.preventDefault();
    if (dt !== null) {
      dt.dropEffect = 'copy';
    }
    if (!dragActive()) {
      setDragActive(true);
    }
    const hover = readHoverFromTarget(event.target);
    setHoveredGroupId(hover.groupId);
    setHoveredLabel(hover.label);
  };

  const handleDragLeave = (event: DragEvent): void => {
    if (!dragActive()) {
      return;
    }
    const rel = event.relatedTarget;
    const current = event.currentTarget;
    if (rel instanceof Node && current instanceof Node && current.contains(rel)) {
      return;
    }
    clearDragActive();
  };

  const handleDrop = (event: DragEvent, targetGroupId = '', pinToRail = false): void => {
    clearDragActive();
    const dt = event.dataTransfer;
    if (!isExternalIntakeDrag(dt)) {
      return;
    }
    const directPaths = extractDroppedEntriesFromDataTransfer(dt);
    if (directPaths.length > 0) {
      event.preventDefault();
      event.stopPropagation();
      opts.onIngestPaths(directPaths, { groupId: targetGroupId, pinToRail });
      return;
    }
    const types = dt !== null ? Array.from(dt.types ?? []) : [];
    if (hasNativeWindow() && types.includes('Files')) {
      // Allow the native `Files` drop event to bubble to Wails `@wailsio/runtime`
      // on documentElement, which resolves full OS paths via WebView2 and emits WAILS_FILES_DROPPED_EVENT.
      event.preventDefault();
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    toast.error('Could not read path or URL from dropped item');
  };

  return {
    dragActive,
    hoveredGroupId,
    hoveredLabel,
    clearDragActive,
    handleDragEnter,
    handleDragOver,
    handleDragLeave,
    handleDrop,
  };
}
