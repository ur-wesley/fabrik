import { Button } from '../ui/button';
import { For, Show, createEffect, createSignal, onCleanup, splitProps, type JSX } from 'solid-js';
import { decodeBase64ToBytes, inferImageMimeType } from '../../lib/file-preview-kind';
import { cn } from '../../lib/utils';
import { FastTip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';

export type ImageBackdrop = 'checker' | 'light' | 'dark';

export interface ImagePreviewProps {
  readonly path: string;
  readonly mimeType?: string | null;
  readonly dataBase64?: string | null;
  readonly svgSource?: string | null;
  readonly sizeBytes?: number;
  readonly tooLarge?: boolean;
  readonly compact?: boolean;
  readonly onRevealInExplorer?: () => void;
  readonly class?: string;
}

const ZOOM_STEPS = [0.25, 0.5, 0.75, 1, 1.5, 2, 3, 4] as const;

function formatBytesShort(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function ImagePreview(props: ImagePreviewProps): JSX.Element {
  const [local] = splitProps(props, [
    'path',
    'mimeType',
    'dataBase64',
    'svgSource',
    'sizeBytes',
    'tooLarge',
    'compact',
    'onRevealInExplorer',
    'class',
  ]);

  const [zoom, setZoom] = createSignal<'fit' | number>('fit');
  const [backdrop, setBackdrop] = createSignal<ImageBackdrop>('checker');
  const [dimensions, setDimensions] = createSignal<{
    readonly w: number;
    readonly h: number;
  } | null>(null);
  const [loadFailed, setLoadFailed] = createSignal(false);
  const [objectUrl, setObjectUrl] = createSignal<string | null>(null);

  createEffect(() => {
    const svg = local.svgSource;
    const b64 = local.dataBase64;
    const mime = inferImageMimeType(local.path, local.mimeType);
    setDimensions(null);
    setLoadFailed(false);
    setZoom('fit');

    let blob: Blob | null = null;
    if (svg !== undefined && svg !== null && svg !== '') {
      blob = new Blob([svg], { type: 'image/svg+xml' });
    } else if (b64 !== undefined && b64 !== null && b64 !== '') {
      const bytes = decodeBase64ToBytes(b64);
      const copy = new Uint8Array(bytes.byteLength);
      copy.set(bytes);
      blob = new Blob([copy.buffer], { type: mime });
    }

    if (blob === null) {
      setObjectUrl(null);
      return;
    }

    if (typeof URL !== 'undefined' && typeof URL.createObjectURL === 'function') {
      const created = URL.createObjectURL(blob);
      setObjectUrl(created);
      onCleanup(() => {
        URL.revokeObjectURL(created);
      });
      return;
    }

    if (b64 !== undefined && b64 !== null && b64 !== '') {
      setObjectUrl(`data:${mime};base64,${b64}`);
    } else if (svg !== undefined && svg !== null) {
      setObjectUrl(`data:image/svg+xml;utf8,${encodeURIComponent(svg)}`);
    }
  });

  const stepZoom = (dir: -1 | 1): void => {
    const current = zoom();
    const numeric = current === 'fit' ? 1 : current;
    if (dir > 0) {
      const next = ZOOM_STEPS.find((z) => z > numeric + 0.01);
      setZoom(next ?? ZOOM_STEPS[ZOOM_STEPS.length - 1] ?? 1);
    } else {
      const prev = [...ZOOM_STEPS].toReversed().find((z) => z < numeric - 0.01);
      setZoom(prev ?? ZOOM_STEPS[0] ?? 0.25);
    }
  };

  const zoomLabel = (): string => {
    const z = zoom();
    return z === 'fit' ? 'Fit' : `${Math.round(z * 100)}%`;
  };

  const imageStyle = (): JSX.CSSProperties => {
    const z = zoom();
    const dims = dimensions();
    if (z === 'fit') {
      return {
        'max-width': '100%',
        'max-height': '100%',
        width: 'auto',
        height: 'auto',
      };
    }
    if (dims !== null && dims.w > 0 && dims.h > 0) {
      return {
        width: `${Math.round(dims.w * z)}px`,
        height: `${Math.round(dims.h * z)}px`,
        'max-width': 'none',
        'max-height': 'none',
      };
    }
    return {
      transform: `scale(${z})`,
      'transform-origin': 'center center',
    };
  };

  const backdropClass = (): string => {
    const mode = backdrop();
    if (mode === 'light') return 'bg-surface';
    if (mode === 'dark') return 'bg-base';
    return 'preview-checkerboard';
  };

  return (
    <div
      data-testid="image-preview"
      class={cn('flex min-h-0 flex-1 flex-col overflow-hidden bg-base', local.class)}
    >
      <div class="flex h-8 shrink-0 items-center justify-between gap-2 border-b border-line bg-panel/40 px-2.5 text-meta">
        <div class="flex items-center gap-1.5 font-mono text-muted">
          <Show when={dimensions()}>
            {(dims) => (
              <span class="tnum" data-testid="image-dimensions">
                {dims().w} × {dims().h} px
              </span>
            )}
          </Show>
          <Show when={(local.sizeBytes ?? 0) > 0}>
            <span class="tnum hidden sm:inline">· {formatBytesShort(local.sizeBytes ?? 0)}</span>
          </Show>
        </div>

        <div class="flex items-center gap-1.5">
          <div
            role="group"
            aria-label="Image backdrop"
            class="inline-flex items-center rounded-control border border-line bg-base p-0.5"
          >
            <For each={['checker', 'light', 'dark'] as const}>
              {(mode) => (
                <Button
                  variant="ghost"
                  size="sm"
                  type="button"
                  onClick={() => setBackdrop(mode)}
                  class={cn(
                    'cursor-pointer rounded-control px-1.5 py-0.5 text-meta capitalize transition-colors',
                    backdrop() === mode
                      ? 'bg-accent-bg text-accent-text'
                      : 'text-muted hover:text-fg',
                  )}
                >
                  {mode}
                </Button>
              )}
            </For>
          </div>

          <div
            role="group"
            aria-label="Image zoom"
            class="inline-flex items-center divide-x divide-line overflow-hidden rounded-control border border-line bg-base"
          >
            <IconButton
              size="sm"
              label="Zoom out"
              aria-label="Zoom out image"
              onClick={() => stepZoom(-1)}
              class="flex size-6 cursor-pointer items-center justify-center text-muted hover:bg-panel hover:text-fg"
            >
              <span class="i-mdi-minus size-3.5" aria-hidden="true" />
            </IconButton>
            <FastTip label="Fit to viewport" triggerClass="inline-flex">
              <Button
                variant="ghost"
                size="sm"
                type="button"
                onClick={() => setZoom('fit')}
                class={cn(
                  'tnum h-6 min-w-11 cursor-pointer px-1.5 text-code transition-colors hover:bg-panel',
                  zoom() === 'fit' ? 'text-accent-text font-medium' : 'text-fg',
                )}
              >
                {zoomLabel()}
              </Button>
            </FastTip>
            <FastTip label="Actual size (100%)" triggerClass="inline-flex">
              <Button
                variant="ghost"
                size="sm"
                type="button"
                onClick={() => setZoom(1)}
                class={cn(
                  'tnum hidden h-6 cursor-pointer px-1.5 text-code transition-colors hover:bg-panel sm:inline-flex sm:items-center',
                  zoom() === 1 ? 'text-accent-text font-medium' : 'text-muted',
                )}
              >
                1:1
              </Button>
            </FastTip>
            <IconButton
              size="sm"
              label="Zoom in"
              aria-label="Zoom in image"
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
            <span class="i-mdi-image-broken-variant size-7" aria-hidden="true" />
            <p>
              Image exceeds 25 MiB in-app preview limit ({formatBytesShort(local.sizeBytes ?? 0)}).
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
        <Show
          when={!loadFailed() && objectUrl() !== null}
          fallback={
            <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-meta">
              <span class="i-mdi-image-off-outline size-7" aria-hidden="true" />
              <p>Unable to decode image preview.</p>
            </div>
          }
        >
          <div
            class={cn(
              'flex min-h-0 flex-1 items-center justify-center overflow-auto',
              local.compact ? 'p-2' : 'p-4',
              backdropClass(),
            )}
          >
            <img
              src={objectUrl() ?? ''}
              alt={local.path}
              style={imageStyle()}
              onLoad={(ev) => {
                const img = ev.currentTarget;
                if (img.naturalWidth > 0 && img.naturalHeight > 0) {
                  setDimensions({ w: img.naturalWidth, h: img.naturalHeight });
                }
              }}
              onError={() => setLoadFailed(true)}
              class="block rounded-control object-contain shadow-sm"
            />
          </div>
        </Show>
      </Show>
    </div>
  );
}
