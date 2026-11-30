import { createSignal, onCleanup, onMount, Show, type JSX } from 'solid-js';
import { cn } from '../utils';
import {
  FABRIK_POINTER_DROP_EVENT,
  resolveRepoFileDragPath,
  type PointerFileDropDetail,
} from './drop-intake';

const POINTER_DRAG_THRESHOLD_PX = 6;
const BODY_DRAGGING_CLASS = 'fabrik-pointer-dragging';
const TARGET_HIGHLIGHT_ATTR = 'data-pointer-drop-target';

interface DragSourcePayload {
  readonly sources: readonly string[];
  readonly label: string;
  readonly isDir: boolean;
  readonly draggedQuickReachId: string;
}

interface DropHit {
  readonly element: HTMLElement;
  readonly actionLabel: string;
}

export interface PointerDragState {
  readonly x: number;
  readonly y: number;
  readonly label: string;
  readonly isDir: boolean;
  readonly actionLabel: string;
}

function pathBaseName(path: string): string {
  const normalized = path.replace(/[\\/]+$/u, '').replaceAll('\\', '/');
  const last = normalized.split('/').pop() ?? '';
  return last !== '' ? last : path;
}

function isEditableOrIgnoredTarget(el: Element): boolean {
  if (el.closest('input, textarea, select, option, [contenteditable="true"]') !== null) {
    return true;
  }
  if (el.closest('[data-dnd-ignore="true"]') !== null) {
    return true;
  }
  if (el.closest('[data-dnd-sortable="true"]') !== null) {
    return true;
  }
  return false;
}

function resolveDragSourceFromTarget(
  target: EventTarget | null,
  repoPath: string | null | undefined,
): DragSourcePayload | null {
  if (!(target instanceof Element)) {
    return null;
  }
  if (isEditableOrIgnoredTarget(target)) {
    return null;
  }

  const fileEl = target.closest<HTMLElement>('[data-fabrik-drag-abs]');
  if (fileEl !== null) {
    const absPath = (fileEl.getAttribute('data-fabrik-drag-abs') ?? '').trim();
    if (absPath !== '') {
      const isDir = fileEl.getAttribute('data-fabrik-drag-dir') === 'true';
      return {
        sources: [absPath],
        label: pathBaseName(absPath),
        isDir,
        draggedQuickReachId: '',
      };
    }
  }

  const qrCopyEl = target.closest<HTMLElement>('[data-quick-reach-copy-id]');
  if (qrCopyEl !== null) {
    const qrId = (qrCopyEl.getAttribute('data-quick-reach-copy-id') ?? '').trim();
    const rawTarget = (qrCopyEl.getAttribute('data-quick-reach-copy-target') ?? '').trim();
    const isDir = qrCopyEl.getAttribute('data-quick-reach-copy-dir') === 'true';
    const resolved =
      qrId !== '' && rawTarget !== '' ? resolveRepoFileDragPath(repoPath, rawTarget, isDir) : null;
    if (resolved !== null) {
      return {
        sources: [resolved.absPath],
        label: pathBaseName(resolved.absPath),
        isDir,
        draggedQuickReachId: qrId,
      };
    }
  }

  const dropEl = target.closest<HTMLElement>('[data-drop-copy-body]');
  if (dropEl !== null) {
    const rawBody = (dropEl.getAttribute('data-drop-copy-body') ?? '').trim();
    const clean = rawBody.startsWith('@') ? rawBody.slice(1).trim() : rawBody;
    if (clean !== '' && !/^https?:\/\//iu.test(clean)) {
      const resolved = resolveRepoFileDragPath(repoPath, clean, clean.endsWith('/'));
      if (resolved !== null) {
        return {
          sources: [resolved.absPath],
          label: pathBaseName(resolved.absPath),
          isDir: resolved.isDir,
          draggedQuickReachId: '',
        };
      }
    }
  }

  const entityLink = target.closest<HTMLElement>(
    "a.fabrik-entity-link[data-entity-kind='file'][data-entity-id]",
  );
  if (entityLink !== null) {
    const refId = (entityLink.getAttribute('data-entity-id') ?? '').trim();
    const resolved = resolveRepoFileDragPath(repoPath, refId, refId.endsWith('/'));
    if (resolved !== null) {
      return {
        sources: [resolved.absPath],
        label: pathBaseName(resolved.absPath),
        isDir: resolved.isDir,
        draggedQuickReachId: '',
      };
    }
  }

  return null;
}

function elementsAtPoint(x: number, y: number): Element[] {
  if (typeof document.elementsFromPoint === 'function') {
    return document.elementsFromPoint(x, y);
  }
  const single =
    typeof document.elementFromPoint === 'function' ? document.elementFromPoint(x, y) : null;
  return single !== null ? [single] : [];
}

function findDropHit(
  clientX: number,
  clientY: number,
  draggedQuickReachId: string,
  getElements?: (x: number, y: number) => readonly Element[],
): DropHit | null {
  const stack =
    getElements !== undefined ? getElements(clientX, clientY) : elementsAtPoint(clientX, clientY);
  let fallbackQuickReach: DropHit | null = null;
  let fallbackComposer: DropHit | null = null;
  let fallbackDrop: DropHit | null = null;

  for (const el of stack) {
    if (!(el instanceof HTMLElement)) {
      continue;
    }
    const dirTarget = el.closest<HTMLElement>('[data-drop-zone="quick-reach-dir"][data-item-id]');
    if (dirTarget !== null) {
      const targetId = (dirTarget.getAttribute('data-item-id') ?? '').trim();
      if (targetId !== '' && targetId !== draggedQuickReachId) {
        const dirName = (dirTarget.getAttribute('data-drop-label') ?? '').trim() || 'folder';
        return { element: dirTarget, actionLabel: `Copy to ${dirName}` };
      }
    }

    if (fallbackQuickReach === null) {
      const qrGroup = el.closest<HTMLElement>('[data-drop-zone="quick-reach"][data-group-id]');
      if (qrGroup !== null) {
        const isRail = qrGroup.getAttribute('data-pin-to-rail') === 'true';
        fallbackQuickReach = {
          element: qrGroup,
          actionLabel: isRail ? 'Pin to Rail' : 'Add to Quick Reach',
        };
      }
    }

    if (fallbackDrop === null) {
      const dropBox = el.closest<HTMLElement>('[data-drop-zone="drop-scratchpad"]');
      if (dropBox !== null) {
        fallbackDrop = { element: dropBox, actionLabel: 'Send to Drop' };
      }
    }

    if (fallbackComposer === null) {
      const composerBox = el.closest<HTMLElement>('[data-drop-zone="chat-composer"]');
      if (composerBox !== null) {
        fallbackComposer = { element: composerBox, actionLabel: 'Mention in Chat' };
      }
    }
  }

  return fallbackQuickReach ?? fallbackComposer ?? fallbackDrop;
}

function stopSingleClick(ev: MouseEvent): void {
  ev.preventDefault();
  ev.stopPropagation();
  ev.stopImmediatePropagation();
}

/**
 * Installs document/window listeners that turn pointer drags on marked files, folders,
 * entity links, Quick Reach items, and Drop cards into in-app drops. Returns cleanup callback.
 */
export function attachPointerFileDrag(opts: {
  readonly getRepoPath: () => string | null | undefined;
  readonly getElementsAtPoint?: (x: number, y: number) => readonly Element[];
  readonly onStateChange?: (state: PointerDragState | null) => void;
}): () => void {
  let candidate: {
    readonly source: DragSourcePayload;
    readonly startX: number;
    readonly startY: number;
    active: boolean;
    hit: DropHit | null;
  } | null = null;
  let clearClickSuppressTimer: number | undefined;

  const setHoveredTarget = (next: HTMLElement | null): void => {
    const prev = candidate?.hit?.element ?? null;
    if (prev !== null && prev !== next) {
      prev.removeAttribute(TARGET_HIGHLIGHT_ATTR);
    }
    if (next !== null) {
      next.setAttribute(TARGET_HIGHLIGHT_ATTR, 'true');
    }
  };

  const cleanupDrag = (): void => {
    if (candidate?.hit !== null && candidate?.hit !== undefined) {
      candidate.hit.element.removeAttribute(TARGET_HIGHLIGHT_ATTR);
    }
    document.body.classList.remove(BODY_DRAGGING_CLASS);
    opts.onStateChange?.(null);
    candidate = null;
  };

  const suppressNextClick = (): void => {
    if (clearClickSuppressTimer !== undefined) {
      window.clearTimeout(clearClickSuppressTimer);
    }
    window.removeEventListener('click', stopSingleClick, { capture: true });
    window.addEventListener('click', stopSingleClick, { capture: true, once: true });
    clearClickSuppressTimer = window.setTimeout(() => {
      clearClickSuppressTimer = undefined;
      window.removeEventListener('click', stopSingleClick, { capture: true });
    }, 0);
  };

  const onPointerMove = (event: PointerEvent): void => {
    if (candidate === null) {
      return;
    }
    if ((event.buttons & 1) === 0 && event.buttons !== 0) {
      cleanupDrag();
      return;
    }
    if (!candidate.active) {
      const dist = Math.hypot(event.clientX - candidate.startX, event.clientY - candidate.startY);
      if (dist < POINTER_DRAG_THRESHOLD_PX) {
        return;
      }
      candidate.active = true;
      document.body.classList.add(BODY_DRAGGING_CLASS);
      window.getSelection()?.removeAllRanges();
    }

    const hit = findDropHit(
      event.clientX,
      event.clientY,
      candidate.source.draggedQuickReachId,
      opts.getElementsAtPoint,
    );
    setHoveredTarget(hit?.element ?? null);
    candidate.hit = hit;
    opts.onStateChange?.({
      x: event.clientX,
      y: event.clientY,
      label: candidate.source.label,
      isDir: candidate.source.isDir,
      actionLabel: hit?.actionLabel ?? '',
    });
  };

  const onPointerUp = (event: PointerEvent): void => {
    const current = candidate;
    if (current === null) {
      return;
    }
    const wasActive = current.active;
    const hit = wasActive
      ? findDropHit(
          event.clientX,
          event.clientY,
          current.source.draggedQuickReachId,
          opts.getElementsAtPoint,
        )
      : null;
    cleanupDrag();
    if (!wasActive) {
      return;
    }
    suppressNextClick();
    if (hit !== null) {
      const detail: PointerFileDropDetail = {
        sources: current.source.sources,
        isDir: current.source.isDir,
        draggedQuickReachId: current.source.draggedQuickReachId,
      };
      hit.element.dispatchEvent(new CustomEvent(FABRIK_POINTER_DROP_EVENT, { detail }));
    }
  };

  const onPointerCancel = (): void => {
    cleanupDrag();
  };

  const onPointerDown = (event: PointerEvent): void => {
    if (event.button !== 0 || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) {
      return;
    }
    const source = resolveDragSourceFromTarget(event.target, opts.getRepoPath());
    if (source === null) {
      return;
    }
    candidate = {
      source,
      startX: event.clientX,
      startY: event.clientY,
      active: false,
      hit: null,
    };
  };

  const onNativeDragStart = (event: DragEvent): void => {
    if (resolveDragSourceFromTarget(event.target, opts.getRepoPath()) !== null) {
      event.preventDefault();
    }
  };

  document.addEventListener('pointerdown', onPointerDown, true);
  document.addEventListener('dragstart', onNativeDragStart, true);
  window.addEventListener('pointermove', onPointerMove, true);
  window.addEventListener('pointerup', onPointerUp, true);
  window.addEventListener('pointercancel', onPointerCancel, true);
  window.addEventListener('blur', onPointerCancel);

  return () => {
    cleanupDrag();
    if (clearClickSuppressTimer !== undefined) {
      window.clearTimeout(clearClickSuppressTimer);
      clearClickSuppressTimer = undefined;
    }
    window.removeEventListener('click', stopSingleClick, { capture: true });
    document.removeEventListener('pointerdown', onPointerDown, true);
    document.removeEventListener('dragstart', onNativeDragStart, true);
    window.removeEventListener('pointermove', onPointerMove, true);
    window.removeEventListener('pointerup', onPointerUp, true);
    window.removeEventListener('pointercancel', onPointerCancel, true);
    window.removeEventListener('blur', onPointerCancel);
  };
}

export function parsePointerFileDropDetail(event: Event): PointerFileDropDetail | null {
  if (!(event instanceof CustomEvent)) {
    return null;
  }
  const detail: unknown = event.detail;
  if (typeof detail !== 'object' || detail === null || Array.isArray(detail)) {
    return null;
  }
  const entries = new Map<string, unknown>(Object.entries(detail));
  const sourcesRaw = entries.get('sources');
  if (!Array.isArray(sourcesRaw)) {
    return null;
  }
  const sources = sourcesRaw.filter((s): s is string => typeof s === 'string' && s.trim() !== '');
  if (sources.length === 0) {
    return null;
  }
  const isDir = entries.get('isDir') === true;
  const draggedRaw = entries.get('draggedQuickReachId');
  const draggedQuickReachId = typeof draggedRaw === 'string' ? draggedRaw : '';
  return { sources, isDir, draggedQuickReachId };
}

/** Binds a reusable FABRIK_POINTER_DROP_EVENT listener on a DOM drop zone element. */
export function createPointerDropBinder(
  onDrop: (detail: PointerFileDropDetail) => void,
): (el: HTMLElement | undefined) => void {
  let boundEl: HTMLElement | undefined;
  const listener = (event: Event): void => {
    const detail = parsePointerFileDropDetail(event);
    if (detail === null) {
      return;
    }
    event.stopPropagation();
    onDrop(detail);
  };
  onCleanup(() => {
    boundEl?.removeEventListener(FABRIK_POINTER_DROP_EVENT, listener);
    boundEl = undefined;
  });
  return (el: HTMLElement | undefined): void => {
    if (boundEl === el) {
      return;
    }
    boundEl?.removeEventListener(FABRIK_POINTER_DROP_EVENT, listener);
    boundEl = el;
    boundEl?.addEventListener(FABRIK_POINTER_DROP_EVENT, listener);
  };
}

export function PointerFileDragOverlay(props: {
  readonly getRepoPath: () => string | null | undefined;
  readonly getElementsAtPoint?: (x: number, y: number) => readonly Element[];
}): JSX.Element {
  const [drag, setDrag] = createSignal<PointerDragState | null>(null);

  onMount(() => {
    const detach = attachPointerFileDrag({
      getRepoPath: () => props.getRepoPath(),
      getElementsAtPoint: props.getElementsAtPoint,
      onStateChange: setDrag,
    });
    onCleanup(detach);
  });

  return (
    <Show when={drag()}>
      {(state) => (
        <div
          aria-hidden="true"
          style={{
            left: `${state().x + 14}px`,
            top: `${state().y + 14}px`,
          }}
          class={cn(
            'surface-floating pointer-events-none fixed z-50 flex max-w-72 items-center gap-1.5 rounded-floating border px-2.5 py-1.5 text-meta shadow-sm select-none',
            state().actionLabel !== ''
              ? 'border-accent bg-base text-accent-text'
              : 'border-line bg-base text-fg',
          )}
        >
          <span
            class={cn(
              state().isDir ? 'i-mdi-folder-outline text-warning' : 'i-mdi-file-outline text-muted',
              'size-3.5 shrink-0',
            )}
          />
          <span class="min-w-0 truncate font-mono font-medium">{state().label}</span>
          <Show when={state().actionLabel !== ''}>
            <span class="shrink-0 text-accent-text">→ {state().actionLabel}</span>
          </Show>
        </div>
      )}
    </Show>
  );
}
