import { Match, Show, Suspense, Switch, lazy, splitProps, type JSX } from 'solid-js';
import type { PreviewKind } from '../../lib/file-preview-kind';
import { RichMarkdown } from '../markdown/rich-markdown';
import { ImagePreview } from './image-preview';
import { JsonPreview } from './json-preview';
import { TabularPreview } from './tabular-preview';
import { VirtualizedCodeViewer } from './virtualized-code-viewer';
import { Spinner } from '../ui/spinner';

const LazyPdfPreview = lazy(() => import('./pdf-preview').then((m) => ({ default: m.PdfPreview })));

export interface RichFileViewerProps {
  readonly path: string;
  readonly repoPath?: string | null;
  readonly previewKind: PreviewKind;
  readonly viewMode: 'preview' | 'code';
  readonly mimeType?: string | null;
  readonly contents: string;
  readonly sizeBytes?: number;
  readonly truncated?: boolean;
  readonly binary?: boolean;
  readonly binaryLoading?: boolean;
  readonly binaryError?: string | null;
  readonly binaryBase64?: string | null;
  readonly binaryTooLarge?: boolean;
  readonly focusLine?: number;
  readonly cachePrefix?: string;
  readonly showMinimap?: boolean;
  readonly compact?: boolean;
  readonly onSelectLine?: (line: number) => void;
  readonly onOpenAtLine?: (path: string, line: number) => void;
  readonly onRevealInExplorer?: () => void;
}

function formatBytesFallback(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function RichFileViewer(props: RichFileViewerProps): JSX.Element {
  const [local] = splitProps(props, [
    'path',
    'repoPath',
    'previewKind',
    'viewMode',
    'mimeType',
    'contents',
    'sizeBytes',
    'truncated',
    'binary',
    'binaryLoading',
    'binaryError',
    'binaryBase64',
    'binaryTooLarge',
    'focusLine',
    'cachePrefix',
    'showMinimap',
    'compact',
    'onSelectLine',
    'onOpenAtLine',
    'onRevealInExplorer',
  ]);

  const isBinaryMedia = (): boolean => local.previewKind === 'image' || local.previewKind === 'pdf';

  return (
    <Switch
      fallback={
        <Show
          when={local.contents !== ''}
          fallback={
            <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-body text-muted">
              <span class="i-mdi-file-outline size-7" aria-hidden="true" />
              <p>Empty file (0 B)</p>
            </div>
          }
        >
          <Switch
            fallback={
              <VirtualizedCodeViewer
                path={local.path}
                contents={local.contents}
                focusLine={local.focusLine}
                cachePrefix={local.cachePrefix}
                showMinimap={local.showMinimap}
                onSelectLine={local.onSelectLine}
                onOpenAtLine={local.onOpenAtLine}
              />
            }
          >
            <Match when={local.viewMode === 'preview' && local.previewKind === 'markdown'}>
              <div
                class={
                  local.compact
                    ? 'min-h-0 flex-1 overflow-y-auto px-3 py-2.5 select-text'
                    : 'min-h-0 flex-1 overflow-y-auto px-6 py-4 select-text'
                }
              >
                <RichMarkdown
                  source={local.contents}
                  repoPath={local.repoPath}
                  allowWidgetActions={false}
                />
              </div>
            </Match>

            <Match when={local.viewMode === 'preview' && local.previewKind === 'svg'}>
              <ImagePreview
                path={local.path}
                mimeType="image/svg+xml"
                svgSource={local.contents}
                sizeBytes={local.sizeBytes}
                compact={local.compact}
                onRevealInExplorer={local.onRevealInExplorer}
              />
            </Match>

            <Match
              when={
                local.viewMode === 'preview' &&
                (local.previewKind === 'csv' || local.previewKind === 'tsv')
              }
            >
              <TabularPreview
                path={local.path}
                contents={local.contents}
                truncated={local.truncated}
                compact={local.compact}
              />
            </Match>

            <Match
              when={
                local.viewMode === 'preview' &&
                (local.previewKind === 'json' || local.previewKind === 'jsonl')
              }
            >
              <JsonPreview
                path={local.path}
                contents={local.contents}
                mode={local.previewKind === 'jsonl' ? 'jsonl' : 'json'}
                truncated={local.truncated}
                compact={local.compact}
              />
            </Match>
          </Switch>
        </Show>
      }
    >
      <Match when={isBinaryMedia()}>
        <Show
          when={local.binaryLoading !== true}
          fallback={
            <div class="flex flex-1 items-center justify-center gap-2 p-6 text-meta">
              <Spinner size="md" />
              <span>Loading {local.previewKind === 'pdf' ? 'PDF' : 'image'}…</span>
            </div>
          }
        >
          <Show
            when={local.binaryError === null || local.binaryError === undefined}
            fallback={
              <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-body text-danger">
                <span class="i-mdi-alert-circle-outline size-6" aria-hidden="true" />
                <p>{local.binaryError}</p>
              </div>
            }
          >
            <Show
              when={local.previewKind === 'pdf'}
              fallback={
                <ImagePreview
                  path={local.path}
                  mimeType={local.mimeType}
                  dataBase64={local.binaryBase64}
                  sizeBytes={local.sizeBytes}
                  tooLarge={local.binaryTooLarge}
                  compact={local.compact}
                  onRevealInExplorer={local.onRevealInExplorer}
                />
              }
            >
              <Suspense
                fallback={
                  <div class="flex flex-1 items-center justify-center gap-2 p-6 text-meta">
                    <Spinner size="md" />
                    <span>Loading PDF viewer…</span>
                  </div>
                }
              >
                <LazyPdfPreview
                  path={local.path}
                  dataBase64={local.binaryBase64}
                  sizeBytes={local.sizeBytes}
                  tooLarge={local.binaryTooLarge}
                  compact={local.compact}
                  onRevealInExplorer={local.onRevealInExplorer}
                />
              </Suspense>
            </Show>
          </Show>
        </Show>
      </Match>

      <Match when={local.binary === true}>
        <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-body text-muted">
          <span class="i-mdi-file-lock-outline size-7" aria-hidden="true" />
          <p>
            Binary file
            <Show when={(local.sizeBytes ?? 0) > 0}>
              {' '}
              ({formatBytesFallback(local.sizeBytes ?? 0)})
            </Show>{' '}
            cannot be displayed.
          </p>
        </div>
      </Match>
    </Switch>
  );
}
