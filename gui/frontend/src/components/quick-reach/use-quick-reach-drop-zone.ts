import { Events } from '@wailsio/runtime';
import { createSignal, onCleanup, onMount } from 'solid-js';
import { toast } from 'solid-sonner';
import { isWailsRuntime } from '../../lib/api';
import {
  extractDroppedEntriesFromDataTransfer,
  isExternalIntakeDrag,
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

export function createExternalDropZone(opts: QuickReachDropZoneOptions) {
  const [dragActive, setDragActive] = createSignal(false);
  let dragDepth = 0;

  onMount(() => {
    if (!isWailsRuntime()) {
      return;
    }
    const unsub = Events.On(WAILS_FILES_DROPPED_EVENT, (ev) => {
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
      setDragActive(false);
      dragDepth = 0;
      opts.onIngestPaths(payload.files, {
        groupId: payload.group_id,
        pinToRail: payload.pin_to_rail,
      });
    });
    onCleanup(() => unsub());
  });

  const clearDragActive = (): void => {
    dragDepth = 0;
    setDragActive(false);
  };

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
    dragDepth += 1;
    setDragActive(true);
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
  };

  const handleDragLeave = (event: DragEvent): void => {
    if (!dragActive()) {
      return;
    }
    if (!isExternalIntakeDrag(event.dataTransfer)) {
      return;
    }
    dragDepth = Math.max(0, dragDepth - 1);
    if (dragDepth === 0) {
      setDragActive(false);
    }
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
    if (isWailsRuntime() && types.includes('Files')) {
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
    clearDragActive,
    handleDragEnter,
    handleDragOver,
    handleDragLeave,
    handleDrop,
  };
}
