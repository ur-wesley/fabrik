import {
  For,
  Match,
  Show,
  Switch,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  type JSX,
} from 'solid-js';
import type { FilePreview } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  decodeBase64ToBytes,
  inferImageMimeType,
  resolveFilePreviewKind,
} from '../../lib/file-preview-kind';
import { parseTabularData } from '../../lib/tabular-parse';
import { splitPreviewLines } from './entity-preview-format';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../ui/table';

function FileImageHoverPreview(props: {
  readonly detail: FilePreview;
  readonly svgSource?: string;
}): JSX.Element {
  const [url, setUrl] = createSignal<string | null>(null);
  const [failed, setFailed] = createSignal(false);

  createEffect(() => {
    const svg = props.svgSource;
    const b64 = props.detail.preview_base64 ?? '';
    const mime = inferImageMimeType(props.detail.path, props.detail.mime_type);
    setFailed(false);

    let blob: Blob | null = null;
    if (svg !== undefined && svg !== '') {
      blob = new Blob([svg], { type: 'image/svg+xml' });
    } else if (b64 !== '') {
      const bytes = decodeBase64ToBytes(b64);
      const copy = new Uint8Array(bytes.byteLength);
      copy.set(bytes);
      blob = new Blob([copy.buffer], { type: mime });
    }

    if (blob === null) {
      setUrl(null);
      return;
    }
    if (typeof URL !== 'undefined' && typeof URL.createObjectURL === 'function') {
      const created = URL.createObjectURL(blob);
      setUrl(created);
      onCleanup(() => URL.revokeObjectURL(created));
      return;
    }
    if (b64 !== '') {
      setUrl(`data:${mime};base64,${b64}`);
    } else if (svg !== undefined) {
      setUrl(`data:image/svg+xml;utf8,${encodeURIComponent(svg)}`);
    }
  });

  return (
    <Show
      when={!failed() && url() !== null}
      fallback={
        <div class="flex items-center gap-2 rounded-control border border-line bg-panel px-3 py-2 text-meta">
          <span class="i-catppuccin-image size-5 shrink-0" aria-hidden="true" />
          <span>Image file — click Open to inspect full resolution.</span>
        </div>
      }
    >
      <div class="preview-checkerboard flex max-h-[210px] items-center justify-center overflow-hidden rounded-control border border-line p-2">
        <img
          src={url() ?? ''}
          alt={props.detail.path}
          onError={() => setFailed(true)}
          class="max-h-[190px] max-w-full rounded-control object-contain"
        />
      </div>
    </Show>
  );
}

function FileCsvHoverPreview(props: {
  readonly detail: FilePreview;
  readonly fallback: JSX.Element;
}): JSX.Element {
  const parsed = createMemo(() => {
    const rawText = splitPreviewLines(props.detail.snippet ?? '', props.detail.start_line ?? 1)
      .map((entry) => entry.code)
      .join('\n');
    return parseTabularData(rawText, {
      path: props.detail.path,
      truncated: props.detail.truncated,
    });
  });

  const visibleCols = () => parsed().headers.slice(0, 5);
  const visibleRows = () => parsed().rows.slice(0, 6);
  const extraCols = () => Math.max(0, parsed().headers.length - 5);
  const extraRows = () => Math.max(0, parsed().rows.length - 6);

  return (
    <Show when={parsed().headers.length > 0} fallback={props.fallback}>
      <div
        data-testid="hover-csv-preview"
        class="overflow-hidden rounded-control border border-line bg-panel text-meta"
      >
        <div class="max-h-[220px] overflow-auto">
          <Table class="w-full border-collapse text-left text-code">
            <TableHeader class="bg-raised">
              <TableRow>
                <For each={visibleCols()}>
                  {(col) => (
                    <TableHead class="border-r border-b border-line px-2 py-1 font-semibold text-fg last:border-r-0">
                      {col}
                    </TableHead>
                  )}
                </For>
              </TableRow>
            </TableHeader>
            <TableBody class="divide-y divide-line">
              <For each={visibleRows()}>
                {(row) => (
                  <TableRow>
                    <For each={visibleCols()}>
                      {(_, idx) => (
                        <TableCell class="max-w-28 truncate border-r border-line px-2 py-1 text-fg last:border-r-0">
                          {row[idx()] ?? ''}
                        </TableCell>
                      )}
                    </For>
                  </TableRow>
                )}
              </For>
            </TableBody>
          </Table>
        </div>
        <Show when={extraCols() > 0 || extraRows() > 0 || props.detail.truncated}>
          <div class="border-t border-line bg-base/60 px-2 py-1 text-meta">
            <Show when={extraCols() > 0}>+{extraCols()} more columns · </Show>
            <Show when={extraRows() > 0}>+{extraRows()} more rows · </Show>
            Click Open for full table
          </div>
        </Show>
      </div>
    </Show>
  );
}

export function FileHoverBody(props: {
  readonly detail: FilePreview;
  readonly codeFallback: JSX.Element;
}): JSX.Element {
  const kind = () =>
    resolveFilePreviewKind(props.detail.path, {
      previewKind: props.detail.preview_kind,
      mimeType: props.detail.mime_type,
      binary: props.detail.binary,
    });

  const rawTextFromSnippet = () =>
    splitPreviewLines(props.detail.snippet ?? '', props.detail.start_line ?? 1)
      .map((entry) => entry.code)
      .join('\n');

  return (
    <Switch fallback={props.codeFallback}>
      <Match when={kind() === 'image'}>
        <FileImageHoverPreview detail={props.detail} />
      </Match>
      <Match when={kind() === 'svg' && !props.detail.truncated}>
        <FileImageHoverPreview detail={props.detail} svgSource={rawTextFromSnippet()} />
      </Match>
      <Match when={kind() === 'pdf'}>
        <div
          data-testid="hover-pdf-preview"
          class="flex items-center gap-2.5 rounded-control border border-line bg-panel px-3 py-2.5 text-meta"
        >
          <span class="i-catppuccin-pdf size-6 shrink-0" aria-hidden="true" />
          <div class="min-w-0 flex-1">
            <p class="font-medium text-fg">PDF document</p>
            <p class="text-meta">Click Open to view pages and zoom.</p>
          </div>
        </div>
      </Match>
      <Match when={kind() === 'csv' || kind() === 'tsv'}>
        <FileCsvHoverPreview detail={props.detail} fallback={props.codeFallback} />
      </Match>
    </Switch>
  );
}
