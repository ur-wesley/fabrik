import { Button } from '../ui/button';
import { Show, createEffect, createMemo, createSignal, type JSX } from 'solid-js';
import {
  hasRichTextPreviewMode,
  resolveFilePreviewKind,
  type PreviewKind,
} from '../../lib/file-preview-kind';
import { repoFileDragAttrs } from '../../lib/launcher';
import { cn, trackSignals } from '../../lib/utils';
import { RichFileViewer } from '../file-viewer/rich-file-viewer';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { Spinner } from '../ui/spinner';

export interface LoadedPreviewState {
  readonly path: string;
  readonly contents: string;
  readonly truncated: boolean;
  readonly binary: boolean;
  readonly lineCount: number;
  readonly sizeBytes?: number;
  readonly mimeType?: string;
  readonly previewKind?: PreviewKind;
  readonly binaryBase64?: string | null;
  readonly binaryTooLarge?: boolean;
  readonly binaryError?: string | null;
}

export interface WorkbenchFilePreviewPaneProps {
  readonly repoPath?: string | null;
  readonly selectedPath: string | null;
  readonly preview: LoadedPreviewState | null;
  readonly loadingFile: boolean;
  readonly fileError: string | null;
  readonly onOpenFile?: (fileRef: string) => void;
  readonly onRevealInExplorer?: (fileRef: string) => void;
  readonly onOpenInEditor?: (fileRef: string) => void;
}

export function WorkbenchFilePreviewPane(props: WorkbenchFilePreviewPaneProps): JSX.Element {
  const [viewMode, setViewMode] = createSignal<'preview' | 'code'>('preview');

  const resolvedKind = createMemo((): PreviewKind => {
    const pv = props.preview;
    const p = pv?.path ?? props.selectedPath ?? '';
    return resolveFilePreviewKind(p, {
      previewKind: pv?.previewKind,
      mimeType: pv?.mimeType,
      binary: pv?.binary,
    });
  });

  createEffect(() => {
    trackSignals(props.selectedPath);
    setViewMode(hasRichTextPreviewMode(resolvedKind()) ? 'preview' : 'code');
  });

  const showModeToggle = (): boolean => {
    const pv = props.preview;
    return pv !== null && !pv.binary && hasRichTextPreviewMode(resolvedKind());
  };

  return (
    <div class="flex min-h-0 flex-col overflow-hidden border-t border-line bg-base">
      <Show
        when={props.selectedPath}
        fallback={
          <div class="flex flex-1 flex-col items-center justify-center gap-1.5 p-4 text-center text-meta">
            <span class="i-mdi-file-eye-outline size-5" aria-hidden="true" />
            <span>Select a file above for virtualized preview</span>
          </div>
        }
      >
        {(path) => (
          <>
            <div class="flex h-8 shrink-0 items-center gap-2 border-b border-card-line bg-panel/40 px-2.5">
              <div
                {...repoFileDragAttrs(props.repoPath, path(), false)}
                class="flex min-w-0 flex-1 items-center"
              >
                <TruncateTooltip
                  title={path()}
                  triggerClass="min-w-0 flex-1 truncate text-code text-fg"
                >
                  {path()}
                </TruncateTooltip>
              </div>
              <Show when={props.preview}>
                {(pv) => (
                  <Show when={!pv().binary}>
                    <span class="tnum shrink-0 text-code text-muted">{pv().lineCount}L</span>
                  </Show>
                )}
              </Show>
              <Show when={showModeToggle()}>
                <div
                  role="group"
                  aria-label="Preview view mode"
                  class="inline-flex shrink-0 items-center rounded-control border border-line bg-base p-0.5"
                >
                  <Button
                    variant="ghost"
                    size="sm"
                    type="button"
                    onClick={() => setViewMode('code')}
                    class={cn(
                      'cursor-pointer rounded-control px-1.5 py-0.5 text-meta font-medium transition-colors',
                      viewMode() === 'code'
                        ? 'bg-accent-bg text-accent-text'
                        : 'text-muted hover:text-fg',
                    )}
                  >
                    Code
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    type="button"
                    onClick={() => setViewMode('preview')}
                    class={cn(
                      'cursor-pointer rounded-control px-1.5 py-0.5 text-meta font-medium transition-colors',
                      viewMode() === 'preview'
                        ? 'bg-accent-bg text-accent-text'
                        : 'text-muted hover:text-fg',
                    )}
                  >
                    Preview
                  </Button>
                </div>
              </Show>
              <div
                role="group"
                aria-label="Preview file actions"
                class="surface-toolbar inline-flex shrink-0 items-center divide-x divide-line overflow-hidden rounded-control border border-line"
              >
                <Show when={props.onOpenFile !== undefined}>
                  <FastTip label="Open full read-only view" triggerClass="inline-flex shrink-0">
                    <Button
                      variant="ghost"
                      size="sm"
                      type="button"
                      onClick={() => props.onOpenFile?.(path())}
                      class="flex h-6 cursor-pointer items-center gap-1 px-2 text-body font-medium text-fg transition-colors hover:bg-panel"
                    >
                      <span class="i-mdi-file-eye-outline size-3.5" aria-hidden="true" />
                      <span>Open</span>
                    </Button>
                  </FastTip>
                </Show>
                <Show when={props.onRevealInExplorer !== undefined}>
                  <IconButton
                    label="Reveal in Explorer"
                    aria-label={`Reveal ${path()} in Explorer`}
                    onClick={() => props.onRevealInExplorer?.(path())}
                    class="flex size-6 shrink-0 cursor-pointer items-center justify-center text-muted transition-colors hover:bg-panel hover:text-fg"
                  >
                    <span class="i-mdi-folder-open-outline size-3.5" aria-hidden="true" />
                  </IconButton>
                </Show>
                <Show when={props.onOpenInEditor !== undefined}>
                  <IconButton
                    label="Open in Code Editor"
                    aria-label={`Open ${path()} in Code Editor`}
                    onClick={() => props.onOpenInEditor?.(path())}
                    class="flex size-6 shrink-0 cursor-pointer items-center justify-center text-muted transition-colors hover:bg-panel hover:text-fg"
                  >
                    <span class="i-mdi-open-in-new size-3.5" aria-hidden="true" />
                  </IconButton>
                </Show>
              </div>
            </div>

            <Show when={props.loadingFile}>
              <div class="flex flex-1 items-center justify-center gap-2 p-4 text-meta">
                <Spinner size="md" />
                <span>Loading file…</span>
              </div>
            </Show>

            <Show when={!props.loadingFile && props.fileError !== null}>
              <div class="p-3 text-body text-danger">{props.fileError}</div>
            </Show>

            <Show when={!props.loadingFile && props.preview}>
              {(pv) => (
                <RichFileViewer
                  path={pv().path}
                  previewKind={resolvedKind()}
                  viewMode={viewMode()}
                  mimeType={pv().mimeType}
                  contents={pv().contents}
                  sizeBytes={pv().sizeBytes}
                  truncated={pv().truncated}
                  binary={pv().binary}
                  binaryError={pv().binaryError}
                  binaryBase64={pv().binaryBase64}
                  binaryTooLarge={pv().binaryTooLarge}
                  cachePrefix="wb-file"
                  compact={true}
                  onOpenAtLine={(filePath, line) => props.onOpenFile?.(`${filePath}:${line}`)}
                  onRevealInExplorer={
                    props.onRevealInExplorer !== undefined
                      ? () => props.onRevealInExplorer?.(path())
                      : undefined
                  }
                />
              )}
            </Show>
          </>
        )}
      </Show>
    </div>
  );
}
