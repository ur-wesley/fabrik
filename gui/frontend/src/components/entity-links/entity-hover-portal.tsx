import {
  createContext,
  createEffect,
  createSignal,
  onCleanup,
  onMount,
  Show,
  type JSX,
  type ParentProps,
} from 'solid-js';
import { localOnly } from '../../lib/local-only';
import { Portal } from 'solid-js/web';
import { useAppContext } from '../../context/app-context';
import { loadEntityPreview, type EntityPreview } from '../../lib/entity-cache';
import type { AppEntityRef } from '../../lib/entity-links';
import { parseEntityId, parseFabrikUri, parseFileRef } from '../../lib/entity-links';
import { startRepoFileDrag } from '../../lib/launcher';
import { GlassSurface } from '../ui/glass-surface';
import { EntityPreviewBody } from './entity-preview-body';

function resolveEventElement(target: EventTarget | null): Element | null {
  if (target instanceof Element) {
    return target;
  }
  if (target instanceof Node) {
    return target.parentElement;
  }
  return null;
}

function normalizeEntityKind(raw: string): AppEntityRef['kind'] {
  if (raw === 'session' || raw === 'chat') {
    return 'chat';
  }
  if (
    raw === 'issue' ||
    raw === 'observation' ||
    raw === 'thought' ||
    raw === 'branch' ||
    raw === 'queue' ||
    raw === 'outcome' ||
    raw === 'drop' ||
    raw === 'symbol' ||
    raw === 'board' ||
    raw === 'project' ||
    raw === 'edge' ||
    raw === 'agent'
  ) {
    return raw;
  }
  return 'file';
}

function refFromAnchor(element: HTMLElement): AppEntityRef | null {
  const uri = element.getAttribute('href') ?? '';
  if (uri.startsWith('fabrik://')) {
    const parsed = parseFabrikUri(uri);
    if (parsed !== null) {
      return parsed;
    }
  }
  const kind = element.getAttribute('data-entity-kind') ?? '';
  const id = element.getAttribute('data-entity-id') ?? '';
  if (kind === 'file' && id !== '') {
    return parseFileRef(id) ?? { kind: 'file', id };
  }
  if (kind !== '' && id !== '') {
    return { kind: normalizeEntityKind(kind), id };
  }
  const raw = id || element.textContent?.trim() || '';
  if (raw.includes('/') || raw.includes('.')) {
    const fileRef = parseFileRef(raw);
    if (fileRef !== null) {
      return fileRef;
    }
  }
  return parseEntityId(raw);
}

const VIEWPORT_MARGIN_PX = 8;
const FALLBACK_PREVIEW_WIDTH_PX = 360;
const FALLBACK_PREVIEW_HEIGHT_PX = 240;

export interface HoverPortalSize {
  readonly width: number;
  readonly height: number;
}

export function computeHoverPortalPosition(
  anchorRect: Pick<DOMRect, 'top' | 'bottom' | 'left'>,
  portalSize: HoverPortalSize | null,
  viewport: HoverPortalSize,
): { readonly top: number; readonly left: number } {
  const width =
    portalSize !== null && portalSize.width > 0 ? portalSize.width : FALLBACK_PREVIEW_WIDTH_PX;
  const height =
    portalSize !== null && portalSize.height > 0 ? portalSize.height : FALLBACK_PREVIEW_HEIGHT_PX;
  let top = anchorRect.bottom + VIEWPORT_MARGIN_PX;
  if (top + height > viewport.height - VIEWPORT_MARGIN_PX) {
    const above = anchorRect.top - height - VIEWPORT_MARGIN_PX;
    if (above >= VIEWPORT_MARGIN_PX || anchorRect.top > viewport.height - anchorRect.bottom) {
      top = above;
    }
  }
  top = Math.min(
    Math.max(VIEWPORT_MARGIN_PX, top),
    Math.max(VIEWPORT_MARGIN_PX, viewport.height - height - VIEWPORT_MARGIN_PX),
  );
  const left = Math.min(
    Math.max(VIEWPORT_MARGIN_PX, anchorRect.left),
    Math.max(VIEWPORT_MARGIN_PX, viewport.width - width - VIEWPORT_MARGIN_PX),
  );
  return { top, left };
}

export const EntityPortalProvidedContext = createContext(false);

export interface EntityHoverPortalProps extends ParentProps {
  readonly getContainer?: () => HTMLElement | undefined;
}

export function EntityHoverPortal(props: EntityHoverPortalProps): JSX.Element {
  const [state, actions] = useAppContext();
  const [anchor, setAnchor] = createSignal<HTMLElement | null>(null);
  const [preview, setPreview] = createSignal<EntityPreview | null>(null);
  const [ref, setRef] = createSignal<AppEntityRef | null>(null);
  const [loading, setLoading] = createSignal(false);
  const [portalSize, setPortalSize] = createSignal<HoverPortalSize | null>(null);
  const [portalEl, setPortalEl] = createSignal<HTMLElement | undefined>(undefined);
  let closeTimer: number | undefined;
  let openTimer: number | undefined;

  const clearTimers = (): void => {
    if (openTimer !== undefined) {
      window.clearTimeout(openTimer);
      openTimer = undefined;
    }
    if (closeTimer !== undefined) {
      window.clearTimeout(closeTimer);
      closeTimer = undefined;
    }
  };

  onCleanup(clearTimers);

  createEffect(() => {
    const current = ref();
    if (current === null) {
      setPreview(null);
      setLoading(false);
      return;
    }
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    setLoading(true);
    void loadEntityPreview(current, state.currentRepo)
      .then((p) => {
        if (!cancelled) {
          setPreview(p);
          setLoading(false);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setPreview(null);
          setLoading(false);
        }
      });
  });

  const inScope = (node: EventTarget | null): boolean => {
    const root = props.getContainer?.() ?? document.body;
    return node instanceof Node && root.contains(node);
  };

  const onOver = (event: MouseEvent): void => {
    if (!inScope(event.target)) {
      return;
    }
    const target = event.target;
    if (!(target instanceof HTMLElement)) {
      return;
    }
    const link = target.closest<HTMLElement>('a[data-entity-id], a.fabrik-entity-link');
    if (link === null) {
      return;
    }
    clearTimers();
    openTimer = window.setTimeout(() => {
      const parsed = refFromAnchor(link);
      if (parsed === null) {
        return;
      }
      setRef(parsed);
      setAnchor(link);
    }, 250);
  };

  const onOut = (event: MouseEvent): void => {
    if (!inScope(event.target)) {
      return;
    }
    const target = event.target;
    const link =
      target instanceof HTMLElement
        ? target.closest<HTMLElement>('a[data-entity-id], a.fabrik-entity-link')
        : null;
    if (link === null) {
      return;
    }
    const related = event.relatedTarget;
    if (related instanceof Node && link.contains(related)) {
      return;
    }
    if (related instanceof HTMLElement && related.closest('[data-entity-hover-portal]')) {
      return;
    }
    clearTimers();
    closeTimer = window.setTimeout(() => {
      setAnchor(null);
      setRef(null);
    }, 160);
  };

  const onClick = (event: MouseEvent): void => {
    if (!inScope(event.target)) {
      return;
    }
    const target = event.target;
    if (!(target instanceof HTMLElement)) {
      return;
    }
    const link = target.closest<HTMLElement>('a[data-entity-id], a.fabrik-entity-link');
    if (link === null) {
      return;
    }
    event.preventDefault();
    const parsed = refFromAnchor(link);
    if (parsed !== null) {
      void actions.openEntity(parsed);
    }
  };

  const onDragStart = (event: DragEvent): void => {
    if (!inScope(event.target)) {
      return;
    }
    const element = resolveEventElement(event.target);
    if (element === null) {
      return;
    }
    const link = element.closest<HTMLElement>('a[data-entity-id], a.fabrik-entity-link');
    if (link === null) {
      return;
    }
    const parsed = refFromAnchor(link);
    if (parsed !== null && parsed.kind === 'file') {
      clearTimers();
      setAnchor(null);
      setRef(null);
      startRepoFileDrag(event, state.currentRepo, parsed.id, parsed.id.trim().endsWith('/'));
    }
  };

  onMount(() => {
    document.addEventListener('mouseover', onOver);
    document.addEventListener('mouseout', onOut);
    document.addEventListener('click', onClick, true);
    document.addEventListener('dragstart', onDragStart);
    onCleanup(() => {
      document.removeEventListener('mouseover', onOver);
      document.removeEventListener('mouseout', onOut);
      document.removeEventListener('click', onClick, true);
      document.removeEventListener('dragstart', onDragStart);
    });
  });

  const measurePortal = (el: HTMLElement | undefined): void => {
    if (el === undefined) {
      return;
    }
    const rect = el.getBoundingClientRect();
    const width = Math.ceil(rect.width);
    const height = Math.ceil(rect.height);
    if (width <= 0 && height <= 0) {
      return;
    }
    setPortalSize((prev) =>
      prev !== null && prev.width === width && prev.height === height ? prev : { width, height },
    );
  };

  createEffect(() => {
    if (anchor() === null || ref() === null) {
      setPortalEl(undefined);
      setPortalSize(null);
      return;
    }
    const el = portalEl();
    if (el === undefined) {
      return;
    }
    void preview();
    void loading();
    measurePortal(el);
    queueMicrotask(() => measurePortal(el));
    if (typeof ResizeObserver === 'function') {
      const observer = new ResizeObserver(() => measurePortal(el));
      observer.observe(el);
      onCleanup(() => observer.disconnect());
    }
  });

  const style = (): string | undefined => {
    const el = anchor();
    if (el === null) {
      return undefined;
    }
    const pos = computeHoverPortalPosition(el.getBoundingClientRect(), portalSize(), {
      width: window.innerWidth,
      height: window.innerHeight,
    });
    return `top:${pos.top}px;left:${pos.left}px`;
  };

  return (
    <EntityPortalProvidedContext.Provider value={true}>
      {props.children}
      <Show when={anchor() !== null && ref() !== null}>
        <Show when={ref()}>
          {(currentRef) => (
            <Portal>
              <GlassSurface
                ref={(el) => setPortalEl(el)}
                data-entity-hover-portal
                class="pointer-events-auto fixed z-50 max-w-[min(600px,92vw)] text-fg"
                style={style()}
                onMouseEnter={() => clearTimers()}
                onMouseLeave={() => {
                  const sel = window.getSelection();
                  if (sel !== null && !sel.isCollapsed) {
                    return;
                  }
                  clearTimers();
                  closeTimer = window.setTimeout(() => {
                    setAnchor(null);
                    setRef(null);
                  }, 160);
                }}
              >
                <EntityPreviewBody
                  entity={currentRef()}
                  preview={preview()}
                  loading={loading()}
                  onOpen={() => {
                    const current = ref();
                    if (current !== null) {
                      void actions.openEntity(current);
                    }
                    setAnchor(null);
                    setRef(null);
                  }}
                  onRevealInExplorer={localOnly(() => {
                    const current = ref();
                    if (current !== null && current.kind === 'file') {
                      void actions.revealFileInExplorer(current.id);
                    }
                    setAnchor(null);
                    setRef(null);
                  })}
                  onOpenInEditor={localOnly(() => {
                    const current = ref();
                    if (current !== null && current.kind === 'file') {
                      void actions.openFileInExternalEditor(current.id);
                    }
                    setAnchor(null);
                    setRef(null);
                  })}
                />
              </GlassSurface>
            </Portal>
          )}
        </Show>
      </Show>
    </EntityPortalProvidedContext.Provider>
  );
}
