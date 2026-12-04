import { Button } from '../ui/button';
import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  onMount,
  splitProps,
  type JSX,
} from 'solid-js';
import { getDocumentProxy, registerImageDecoders } from 'unpdf';
import { decodeBase64ToBytes } from '../../lib/file-preview-kind';
import { cn } from '../../lib/utils';
import { FastTip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { Input } from '../ui/input';
import { Spinner } from '../ui/spinner';

type PdfDoc = Awaited<ReturnType<typeof getDocumentProxy>>;

export interface PdfPreviewProps {
  readonly path: string;
  readonly dataBase64?: string | null;
  readonly sizeBytes?: number;
  readonly tooLarge?: boolean;
  readonly compact?: boolean;
  readonly onRevealInExplorer?: () => void;
  readonly class?: string;
}

const PDF_ZOOM_STEPS = [0.5, 0.75, 1, 1.25, 1.5, 2, 2.5] as const;

let decodersRegistered = false;
function ensurePdfDecoders(): void {
  if (!decodersRegistered) {
    decodersRegistered = true;
    registerImageDecoders();
  }
}

function destroyPdfDoc(doc: PdfDoc): void {
  const destroyFn: unknown = Reflect.get(doc, 'destroy');
  if (typeof destroyFn === 'function') {
    void Reflect.apply(destroyFn, doc, []);
    return;
  }
  const cleanupFn: unknown = Reflect.get(doc, 'cleanup');
  if (typeof cleanupFn === 'function') {
    void Reflect.apply(cleanupFn, doc, []);
  }
}

function formatBytesShort(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

function PdfPageTile(props: {
  readonly doc: PdfDoc;
  readonly pageNumber: number;
  readonly scale: number;
  readonly scrollRoot: HTMLDivElement | undefined;
  readonly onRegisterRef: (page: number, el: HTMLDivElement) => void;
}): JSX.Element {
  let hostEl: HTMLDivElement | undefined;
  let canvasEl: HTMLCanvasElement | undefined;
  const [visible, setVisible] = createSignal(false);
  const [pageRatio, setPageRatio] = createSignal(1.294);
  const [renderError, setRenderError] = createSignal<string | null>(null);

  onMount(() => {
    if (hostEl === undefined) {
      return;
    }
    props.onRegisterRef(props.pageNumber, hostEl);
    if (typeof IntersectionObserver === 'undefined') {
      setVisible(true);
      return;
    }
    const observer = new IntersectionObserver(
      (entries) => {
        const isIntersecting = entries.some((e) => e.isIntersecting);
        setVisible(isIntersecting);
        if (!isIntersecting && canvasEl !== undefined) {
          // Release WebView2 2D canvas backing texture when off-screen.
          canvasEl.width = 0;
          canvasEl.height = 0;
        }
      },
      { root: props.scrollRoot ?? null, rootMargin: '800px 0px' },
    );
    observer.observe(hostEl);
    onCleanup(() => {
      observer.disconnect();
      if (canvasEl !== undefined) {
        canvasEl.width = 0;
        canvasEl.height = 0;
      }
    });
  });

  createEffect(() => {
    const isVis = visible();
    const scale = props.scale;
    const doc = props.doc;
    const pageNo = props.pageNumber;
    const canvas = canvasEl;
    if (!isVis || canvas === undefined || scale <= 0) {
      return;
    }

    let cancelled = false;
    let activeTask: { cancel: () => void; promise: Promise<void> } | null = null;
    onCleanup(() => {
      cancelled = true;
      try {
        activeTask?.cancel();
      } catch {
        // Ignore cancellation errors on unmount.
      }
    });

    void doc
      .getPage(pageNo)
      .then(async (page) => {
        if (cancelled) {
          return;
        }
        const baseViewport = page.getViewport({ scale: 1 });
        if (baseViewport.width > 0 && baseViewport.height > 0) {
          setPageRatio(baseViewport.height / baseViewport.width);
        }
        const dpr = typeof window !== 'undefined' ? Math.min(window.devicePixelRatio || 1, 2.5) : 1;
        const cssViewport = page.getViewport({ scale });
        const renderViewport = page.getViewport({ scale: scale * dpr });

        canvas.width = Math.max(1, Math.floor(renderViewport.width));
        canvas.height = Math.max(1, Math.floor(renderViewport.height));
        canvas.style.width = `${Math.floor(cssViewport.width)}px`;
        canvas.style.height = `${Math.floor(cssViewport.height)}px`;

        const ctx = canvas.getContext('2d');
        if (ctx === null) {
          return;
        }
        setRenderError(null);
        const task = page.render({
          canvas,
          canvasContext: ctx,
          viewport: renderViewport,
        });
        activeTask = task;
        await task.promise;
      })
      .catch((err: unknown) => {
        if (cancelled) {
          return;
        }
        const name = err instanceof Error ? err.name : '';
        if (name === 'RenderingCancelledException') {
          return;
        }
        setRenderError(err instanceof Error ? err.message : 'Failed to render page');
      });
  });

  const placeholderWidth = () => Math.max(220, Math.round(612 * props.scale));
  const placeholderHeight = () => Math.round(placeholderWidth() * pageRatio());

  return (
    <div
      ref={(el) => {
        hostEl = el;
      }}
      data-pdf-page={props.pageNumber}
      style={{
        'min-width': `${placeholderWidth()}px`,
        'min-height': `${placeholderHeight()}px`,
      }}
      class="relative flex flex-col items-center justify-center rounded-control border border-line bg-white shadow-sm"
    >
      <Show
        when={renderError() === null}
        fallback={
          <p class="p-4 text-body text-danger">
            Page {props.pageNumber}: {renderError()}
          </p>
        }
      >
        <canvas
          ref={(el) => {
            canvasEl = el;
          }}
          class="block rounded-control"
        />
      </Show>
      <span class="tnum pointer-events-none absolute right-2 bottom-1.5 rounded-control border border-line bg-panel px-1.5 py-0.5 text-code text-muted">
        {props.pageNumber}
      </span>
    </div>
  );
}

export function PdfPreview(props: PdfPreviewProps): JSX.Element {
  const [local] = splitProps(props, [
    'path',
    'dataBase64',
    'sizeBytes',
    'tooLarge',
    'compact',
    'onRevealInExplorer',
    'class',
  ]);

  let scrollRef: HTMLDivElement | undefined;
  const pageElements = new Map<number, HTMLDivElement>();

  const [doc, setDoc] = createSignal<PdfDoc | null>(null);
  const [numPages, setNumPages] = createSignal(0);
  const [currentPage, setCurrentPage] = createSignal(1);
  const [pageInput, setPageInput] = createSignal('1');
  const [loading, setLoading] = createSignal(false);
  const [error, setError] = createSignal<string | null>(null);
  const [zoomMode, setZoomMode] = createSignal<'fit' | number>('fit');
  const [containerWidth, setContainerWidth] = createSignal(640);
  const [firstPageWidth, setFirstPageWidth] = createSignal(612);

  onMount(() => {
    if (scrollRef === undefined || typeof ResizeObserver === 'undefined') {
      return;
    }
    setContainerWidth(Math.max(240, scrollRef.clientWidth));
    const ro = new ResizeObserver((entries) => {
      const w = entries[0]?.contentRect.width ?? scrollRef?.clientWidth ?? 640;
      setContainerWidth(Math.max(240, w));
    });
    ro.observe(scrollRef);
    onCleanup(() => ro.disconnect());
  });

  createEffect(() => {
    const b64 = local.dataBase64;
    const tooLarge = local.tooLarge === true;
    pageElements.clear();
    setDoc(null);
    setNumPages(0);
    setCurrentPage(1);
    setPageInput('1');
    setError(null);

    if (tooLarge || b64 === undefined || b64 === null || b64 === '') {
      setLoading(false);
      return;
    }

    let cancelled = false;
    let loadedDoc: PdfDoc | null = null;
    setLoading(true);
    ensurePdfDecoders();

    onCleanup(() => {
      cancelled = true;
      if (loadedDoc !== null) {
        destroyPdfDoc(loadedDoc);
        loadedDoc = null;
      }
    });

    const bytes = decodeBase64ToBytes(b64);
    void getDocumentProxy(bytes)
      .then(async (proxy) => {
        if (cancelled) {
          destroyPdfDoc(proxy);
          return;
        }
        loadedDoc = proxy;
        setDoc(proxy);
        setNumPages(proxy.numPages);
        try {
          const p1 = await proxy.getPage(1);
          if (!cancelled) {
            const vp = p1.getViewport({ scale: 1 });
            if (vp.width > 0) {
              setFirstPageWidth(vp.width);
            }
          }
        } catch {
          // Keep default page width fallback.
        }
        if (!cancelled) {
          setLoading(false);
        }
      })
      .catch((err: unknown) => {
        if (cancelled) {
          return;
        }
        setLoading(false);
        setError(err instanceof Error ? err.message : 'Unable to parse PDF document');
      });
  });

  const effectiveScale = createMemo(() => {
    const mode = zoomMode();
    if (mode !== 'fit') {
      return mode;
    }
    const pad = local.compact ? 24 : 48;
    const avail = Math.max(200, containerWidth() - pad);
    const fit = avail / Math.max(200, firstPageWidth());
    return Math.min(2, Math.max(0.4, fit));
  });

  const pageNumbers = createMemo(() => Array.from({ length: numPages() }, (_, idx) => idx + 1));

  const stepZoom = (dir: -1 | 1): void => {
    const current = effectiveScale();
    if (dir > 0) {
      const next = PDF_ZOOM_STEPS.find((z) => z > current + 0.04);
      setZoomMode(next ?? PDF_ZOOM_STEPS[PDF_ZOOM_STEPS.length - 1] ?? 1);
    } else {
      const prev = [...PDF_ZOOM_STEPS].toReversed().find((z) => z < current - 0.04);
      setZoomMode(prev ?? PDF_ZOOM_STEPS[0] ?? 0.5);
    }
  };

  const jumpToPage = (target: number): void => {
    const total = numPages();
    if (total <= 0) {
      return;
    }
    const clamped = Math.min(Math.max(1, target), total);
    setCurrentPage(clamped);
    setPageInput(String(clamped));
    const el = pageElements.get(clamped);
    el?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };

  const syncVisiblePageFromScroll = (): void => {
    if (scrollRef === undefined || pageElements.size === 0) {
      return;
    }
    const top = scrollRef.scrollTop + 40;
    let bestPage = 1;
    for (const [pageNo, el] of pageElements.entries()) {
      if (el.offsetTop <= top) {
        bestPage = Math.max(bestPage, pageNo);
      }
    }
    setCurrentPage(bestPage);
    setPageInput(String(bestPage));
  };

  return (
    <div
      data-testid="pdf-preview"
      class={cn('flex min-h-0 flex-1 flex-col overflow-hidden bg-base', local.class)}
    >
      <div class="flex h-8 shrink-0 items-center justify-between gap-2 border-b border-line bg-panel/40 px-2.5 text-meta">
        <div class="flex items-center gap-1">
          <IconButton
            size="sm"
            label="Previous page"
            aria-label="Previous PDF page"
            disabled={currentPage() <= 1 || numPages() === 0}
            onClick={() => jumpToPage(currentPage() - 1)}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-40"
          >
            <span class="i-mdi-chevron-up size-4" aria-hidden="true" />
          </IconButton>

          <form
            onSubmit={(ev) => {
              ev.preventDefault();
              const parsed = Number.parseInt(pageInput(), 10);
              if (!Number.isNaN(parsed)) {
                jumpToPage(parsed);
              }
            }}
            class="inline-flex items-center gap-1 text-code"
          >
            <Input
              size="sm"
              type="text"
              inputmode="numeric"
              aria-label="PDF page number"
              value={pageInput()}
              onInput={(ev) => setPageInput(ev.currentTarget.value)}
              onBlur={() => {
                const parsed = Number.parseInt(pageInput(), 10);
                if (!Number.isNaN(parsed)) {
                  jumpToPage(parsed);
                } else {
                  setPageInput(String(currentPage()));
                }
              }}
              class="tnum h-5 w-9 rounded-control border border-field-line bg-field px-1 text-center text-body text-field-fg outline-none focus:border-accent"
            />
            <span class="tnum text-muted">/ {numPages() || '—'}</span>
          </form>

          <IconButton
            size="sm"
            label="Next page"
            aria-label="Next PDF page"
            disabled={currentPage() >= numPages() || numPages() === 0}
            onClick={() => jumpToPage(currentPage() + 1)}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-40"
          >
            <span class="i-mdi-chevron-down size-4" aria-hidden="true" />
          </IconButton>
        </div>

        <div class="flex items-center gap-1.5">
          <Show when={(local.sizeBytes ?? 0) > 0}>
            <span class="tnum hidden font-mono text-muted sm:inline">
              {formatBytesShort(local.sizeBytes ?? 0)}
            </span>
          </Show>
          <div
            role="group"
            aria-label="PDF zoom"
            class="inline-flex items-center divide-x divide-line overflow-hidden rounded-control border border-line bg-base"
          >
            <IconButton
              size="sm"
              label="Zoom out"
              aria-label="Zoom out PDF"
              onClick={() => stepZoom(-1)}
              class="flex size-6 cursor-pointer items-center justify-center text-muted hover:bg-panel hover:text-fg"
            >
              <span class="i-mdi-minus size-3.5" aria-hidden="true" />
            </IconButton>
            <FastTip label="Fit page width" triggerClass="inline-flex">
              <Button
                variant="ghost"
                size="sm"
                type="button"
                onClick={() => setZoomMode('fit')}
                class={cn(
                  'tnum h-6 min-w-12 cursor-pointer px-1.5 text-code transition-colors hover:bg-panel',
                  zoomMode() === 'fit' ? 'font-medium text-accent-text' : 'text-fg',
                )}
              >
                {zoomMode() === 'fit' ? 'Fit' : `${Math.round(effectiveScale() * 100)}%`}
              </Button>
            </FastTip>
            <IconButton
              size="sm"
              label="Zoom in"
              aria-label="Zoom in PDF"
              onClick={() => stepZoom(1)}
              class="flex size-6 cursor-pointer items-center justify-center text-muted hover:bg-panel hover:text-fg"
            >
              <span class="i-mdi-plus size-3.5" aria-hidden="true" />
            </IconButton>
          </div>
        </div>
      </div>

      <Show
        when={local.tooLarge !== true}
        fallback={
          <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-meta">
            <span class="i-mdi-file-pdf-box size-8" aria-hidden="true" />
            <p>
              PDF exceeds 25 MiB in-app preview limit ({formatBytesShort(local.sizeBytes ?? 0)}).
            </p>
            <Show when={local.onRevealInExplorer !== undefined}>
              <Button
                variant="ghost"
                size="sm"
                type="button"
                onClick={() => local.onRevealInExplorer?.()}
                class="cursor-pointer rounded-control border border-line bg-panel px-2.5 py-1 text-body font-medium text-fg hover:bg-raised"
              >
                Reveal in Explorer
              </Button>
            </Show>
          </div>
        }
      >
        <Show when={loading()}>
          <div class="flex flex-1 items-center justify-center gap-2 p-6 text-meta">
            <Spinner size="md" />
            <span>Rendering PDF…</span>
          </div>
        </Show>

        <Show when={!loading() && error() !== null}>
          <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-body text-danger">
            <span class="i-mdi-alert-circle-outline size-6" aria-hidden="true" />
            <p>{error()}</p>
          </div>
        </Show>

        <Show when={!loading() && error() === null && doc()}>
          {(loaded) => (
            <div
              ref={(el) => {
                scrollRef = el;
              }}
              onScroll={syncVisiblePageFromScroll}
              class={cn(
                'flex min-h-0 flex-1 flex-col items-center gap-3 overflow-auto bg-panel/30',
                local.compact ? 'p-2' : 'p-4',
              )}
            >
              <For each={pageNumbers()}>
                {(pageNo) => (
                  <PdfPageTile
                    doc={loaded()}
                    pageNumber={pageNo}
                    scale={effectiveScale()}
                    scrollRoot={scrollRef}
                    onRegisterRef={(n, el) => {
                      pageElements.set(n, el);
                    }}
                  />
                )}
              </For>
            </div>
          )}
        </Show>
      </Show>
    </div>
  );
}
