import {
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  splitProps,
  type JSX,
} from 'solid-js';
import { Events } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import type { RepoFileContent } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { resolveFileIconClass } from '../../lib/file-icons';
import { repoFileDragAttrs } from '../../lib/launcher';
import {
  defaultViewModeForRef,
  hasRichTextPreviewMode,
  isPreviewableBinaryKind,
  resolveFilePreviewKind,
  stripFileRefLineSuffix,
  type PreviewKind,
} from '../../lib/file-preview-kind';
import { isPlainRecord, recordString } from '../../lib/record-utils';
import { cn } from '../../lib/utils';
import type { ArtifactViewerTarget } from '../../context/app-context/types';
import { CANVAS_EVENT_CHAT_ARTIFACTS_CHANGED } from '../../types/canvas';
import {
  artifactAllowsLocalActions,
  artifactBadgeLabel,
  createArtifactViewerLoader,
  type LoadedViewerFile,
} from './artifact-viewer-loader';
import { editorDisplayLabel, getEditorPrefsStore } from '../../stores/editor-prefs';
import { formatCurrentDisplayPath } from '../../stores/path-display-prefs';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { SegmentedControl } from '../ui/segmented-control';
import {
  DEFAULT_SPLIT_WIDTHS,
  SPLIT_MIN_WIDTH,
  SPLIT_WIDE_MAX_WIDTH,
  splitPaneKey,
} from '../../core/constants';
import { DockedPanel, DockedPanelHeader, DockedPanelTitle } from '../layout/docked-panel';
import { RichFileViewer } from './rich-file-viewer';
import { Spinner } from '../ui/spinner';

export interface FileViewerPanelProps {
  readonly fileRef: string | null;
  readonly repoPath: string | null;
  readonly artifactTarget?: ArtifactViewerTarget | null;
  readonly onClose: () => void;
  // Omitted on a remote environment, where the OS explorer and editor belong to another machine.
  readonly onRevealInExplorer?: (fileRef: string) => void | Promise<void>;
  readonly onOpenInEditor?: (fileRef: string) => void | Promise<void>;
}

export type FileViewerDialogProps = FileViewerPanelProps;

type ViewerMode = 'code' | 'preview';

function formatBytes(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)} KB`;
  }
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

function currentEditorLabel(): string {
  return editorDisplayLabel(getEditorPrefsStore().prefs().preset);
}

export function FileViewerPanel(props: FileViewerPanelProps): JSX.Element {
  const [local] = splitProps(props, [
    'fileRef',
    'repoPath',
    'artifactTarget',
    'onClose',
    'onRevealInExplorer',
    'onOpenInEditor',
  ]);

  const [initialFocusLine, setInitialFocusLine] = createSignal(0);
  const [selectedLine, setSelectedLine] = createSignal(0);
  const [copied, setCopied] = createSignal(false);
  const [viewMode, setViewMode] = createSignal<ViewerMode>('code');

  const fileMachine = createAsyncDecisionPreset<
    { readonly repo: string; readonly ref: string },
    LoadedViewerFile
  >({
    id: 'file-viewer:read',
    run: async (target) => {
      const res = await api.readRepoFile(target.repo, target.ref);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      const loaded = res.value;
      const kind = resolveFilePreviewKind(loaded.path || target.ref, {
        previewKind: loaded.preview_kind,
        mimeType: loaded.mime_type,
        binary: loaded.binary,
      });
      if (loaded.exists && !loaded.is_dir && loaded.binary && isPreviewableBinaryKind(kind)) {
        const binRes = await api.readRepoBinaryFile(target.repo, target.ref);
        if (binRes.isOk()) {
          return { file: loaded, binary: binRes.value, binaryError: null };
        }
        return { file: loaded, binary: null, binaryError: binRes.error.message };
      }
      return { file: loaded, binary: null, binaryError: null };
    },
  });

  const artifactMachine = createArtifactViewerLoader();

  const artifactTarget = (): ArtifactViewerTarget | null => local.artifactTarget ?? null;
  const isArtifactMode = (): boolean => artifactTarget() !== null;
  const open = (): boolean =>
    isArtifactMode() || (local.fileRef !== null && local.fileRef.trim() !== '');
  const canShow = (): boolean => isArtifactMode() || repo() !== '';
  const repo = (): string => (local.repoPath ?? '').trim();

  createEffect(() => {
    const target = artifactTarget();
    const ref = local.fileRef;
    const r = repo();
    setCopied(false);
    if (target !== null) {
      fileMachine.send({ type: 'RESET' });
      setInitialFocusLine(0);
      setSelectedLine(0);
      setViewMode(defaultViewModeForRef(resolveFilePreviewKind(target.path), 0));
      artifactMachine.send({
        type: 'LOAD',
        input: { sessionId: target.sessionId, artifactId: target.artifactId },
      });
      return;
    }
    artifactMachine.send({ type: 'RESET' });
    const cleanRef = stripFileRefLineSuffix(ref ?? '');
    const lineMatch = /:(\d+)(?::\d+)?$/u.exec((ref ?? '').trim());
    const refLine = lineMatch !== null ? Number.parseInt(lineMatch[1] ?? '0', 10) : 0;
    const initialKind = resolveFilePreviewKind(cleanRef);
    setViewMode(defaultViewModeForRef(initialKind, refLine));
    if (ref === null || ref.trim() === '' || r === '') {
      setInitialFocusLine(0);
      setSelectedLine(0);
      fileMachine.send({ type: 'RESET' });
      return;
    }
    setInitialFocusLine(0);
    setSelectedLine(0);
    fileMachine.send({ type: 'LOAD', input: { repo: r, ref } });
  });

  // While an artifact is open, reload it when the same session records new artifacts.
  createEffect(() => {
    const target = artifactTarget();
    if (target === null) {
      return;
    }
    const sessionId = target.sessionId;
    const artifactId = target.artifactId;
    let off: (() => void) | undefined;
    try {
      off = Events.On(CANVAS_EVENT_CHAT_ARTIFACTS_CHANGED, (ev: { data?: unknown }) => {
        const sid = isPlainRecord(ev.data) ? recordString(ev.data, 'session_id') : '';
        if (sid !== '' && sid === sessionId) {
          artifactMachine.send({ type: 'LOAD', input: { sessionId, artifactId } });
        }
      });
    } catch {
      // Outside the Wails runtime there is no event bridge to subscribe to.
    }
    onCleanup(() => {
      off?.();
    });
  });

  const loadedState = (): LoadedViewerFile | null =>
    isArtifactMode() ? artifactMachine.context().data : fileMachine.context().data;
  const file = (): RepoFileContent | null => loadedState()?.file ?? null;
  const loading = (): boolean => {
    const status = isArtifactMode() ? artifactMachine.status() : fileMachine.status();
    return status === 'loading' || status === 'revalidating';
  };
  const loadError = (): string | null =>
    isArtifactMode() ? artifactMachine.context().error : fileMachine.context().error;

  createEffect(() => {
    const f = file();
    if (f !== null && f.focus_line > 0 && initialFocusLine() === 0) {
      setInitialFocusLine(f.focus_line);
      setSelectedLine(f.focus_line);
    }
  });

  const displayPath = (): string => {
    const target = artifactTarget();
    if (target !== null) {
      return formatCurrentDisplayPath(target.path);
    }
    const f = file();
    if (f !== null && f.path !== '') {
      return formatCurrentDisplayPath(f.path);
    }
    return formatCurrentDisplayPath(stripFileRefLineSuffix(local.fileRef ?? ''));
  };

  const headerTitle = (): string => {
    const target = artifactTarget();
    if (target !== null) {
      const title = target.title.trim();
      return title !== '' ? title : displayPath() || 'File Viewer';
    }
    return displayPath() || 'File Viewer';
  };

  const artifactBadgeText = (): string => {
    const target = artifactTarget();
    return target === null ? '' : artifactBadgeLabel(target);
  };

  // Explorer and Code Editor act on repo files on this machine: hide them for
  // external artifacts, where the path lives outside any open repository.
  const showLocalFileActions = (): boolean => artifactAllowsLocalActions(artifactTarget(), repo());

  const effectiveFocusLine = (): number => {
    const sel = selectedLine();
    if (sel > 0) {
      return sel;
    }
    return file()?.focus_line ?? 0;
  };

  const targetRefWithLine = (): string => {
    const path = displayPath();
    const line = effectiveFocusLine();
    if (path === '') {
      return local.fileRef ?? '';
    }
    return line > 0 ? `${path}:${line}` : path;
  };

  const previewKind = createMemo((): PreviewKind => {
    const f = file();
    if (f === null) {
      return resolveFilePreviewKind(displayPath());
    }
    return resolveFilePreviewKind(f.path || displayPath(), {
      previewKind: f.preview_kind,
      mimeType: f.mime_type,
      binary: f.binary,
    });
  });

  const showModeToggle = createMemo(() => {
    const f = file();
    return (
      f !== null && f.exists && !f.is_dir && !f.binary && hasRichTextPreviewMode(previewKind())
    );
  });

  const handleCopyPath = (): void => {
    const path = displayPath();
    if (path === '') {
      return;
    }
    void navigator.clipboard
      .writeText(path)
      .then(() => {
        setCopied(true);
        toast.success('Path copied');
        globalThis.setTimeout(() => setCopied(false), 1200);
      })
      .catch(() => {
        toast.error('Copy failed');
      });
  };

  return (
    <DockedPanel
      open={open()}
      onClose={local.onClose}
      variant="peek"
      ariaLabel={headerTitle()}
      defaultSize={DEFAULT_SPLIT_WIDTHS['file-viewer'] ?? 680}
      minSize={SPLIT_MIN_WIDTH}
      maxSize={SPLIT_WIDE_MAX_WIDTH}
      storageKey={splitPaneKey('file-viewer')}
      data-testid="file-viewer-panel"
    >
      <DockedPanelHeader onClose={local.onClose} closeLabel="Close file viewer" class="px-3 py-2">
        <div
          {...repoFileDragAttrs(repo(), displayPath(), file()?.is_dir === true)}
          class="flex min-w-0 flex-wrap items-center gap-2"
        >
          <span
            class={cn(
              resolveFileIconClass(displayPath(), { isDir: file()?.is_dir === true }),
              'size-4 shrink-0',
            )}
            aria-hidden="true"
          />
          <Show when={isArtifactMode()}>
            <Badge variant="info" class="shrink-0">
              {artifactBadgeText()}
            </Badge>
          </Show>
          <DockedPanelTitle class="min-w-0 flex-1 truncate font-mono">
            <TruncateTooltip title={displayPath()} triggerClass="truncate">
              {headerTitle()}
            </TruncateTooltip>
          </DockedPanelTitle>

          <Show when={effectiveFocusLine() > 0}>
            <Badge variant="info" class="tnum shrink-0 text-code">
              L{effectiveFocusLine()}
            </Badge>
          </Show>

          <Badge variant="neutral" class="shrink-0 text-body">
            Read-only
          </Badge>

          <Show when={file()}>
            {(f) => (
              <>
                <Show when={f().language !== '' && !f().is_dir}>
                  <Badge variant="neutral" class="hidden shrink-0 text-code sm:inline-flex">
                    {f().language}
                  </Badge>
                </Show>
                <Show when={f().exists && !f().is_dir}>
                  <span class="tnum hidden shrink-0 text-code text-muted md:inline">
                    {f().binary
                      ? formatBytes(f().size_bytes)
                      : `${f().line_count}L · ${formatBytes(f().size_bytes)}`}
                  </span>
                </Show>
              </>
            )}
          </Show>

          <Show when={showModeToggle()}>
            <SegmentedControl
              size="sm"
              aria-label="File view mode"
              options={[
                { value: 'code', label: 'Code' },
                { value: 'preview', label: 'Preview' },
              ]}
              value={viewMode()}
              onChange={(value) => {
                if (value === 'code' || value === 'preview') {
                  setViewMode(value);
                }
              }}
            />
          </Show>

          <div
            role="group"
            aria-label="File actions"
            data-testid="file-viewer-action-group"
            class="surface-toolbar inline-flex shrink-0 items-center divide-x divide-line overflow-hidden rounded-control border border-line"
          >
            <IconButton
              label={copied() ? 'Copied' : 'Copy path'}
              aria-label="Copy file path"
              onClick={handleCopyPath}
              class="flex h-7 cursor-pointer items-center gap-1 px-2.5 text-body font-medium text-fg transition-colors hover:bg-panel"
            >
              <span
                class={cn('size-3.5', copied() ? 'i-mdi-check text-success' : 'i-mdi-content-copy')}
                aria-hidden="true"
              />
              <span class="hidden sm:inline">{copied() ? 'Copied' : 'Copy'}</span>
            </IconButton>

            <Show when={local.onRevealInExplorer !== undefined && showLocalFileActions()}>
              <FastTip label="Reveal in OS Explorer" triggerClass="inline-flex shrink-0">
                <Button
                  variant="ghost"
                  size="sm"
                  data-testid="file-viewer-explorer-btn"
                  onClick={() =>
                    void local.onRevealInExplorer?.(displayPath() || (local.fileRef ?? ''))
                  }
                  class="gap-1.5 px-2.5 text-body font-medium text-fg"
                >
                  <span class="i-mdi-folder-open-outline size-3.5" aria-hidden="true" />
                  <span>Explorer</span>
                </Button>
              </FastTip>
            </Show>

            <Show when={local.onOpenInEditor !== undefined && showLocalFileActions()}>
              <FastTip
                label={`Open in ${currentEditorLabel()}`}
                triggerClass="inline-flex shrink-0"
              >
                <Button
                  variant="ghost"
                  size="sm"
                  data-testid="file-viewer-editor-btn"
                  onClick={() => void local.onOpenInEditor?.(targetRefWithLine())}
                  class="gap-1.5 bg-accent/15 px-2.5 text-body font-medium text-accent-text hover:bg-accent/25"
                >
                  <span class="i-mdi-open-in-new size-3.5" aria-hidden="true" />
                  <span>Code Editor</span>
                </Button>
              </FastTip>
            </Show>
          </div>
        </div>
      </DockedPanelHeader>

      <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
        <Show when={!canShow()}>
          <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-body text-muted">
            <span class="i-mdi-folder-outline size-7" aria-hidden="true" />
            <p>Open a repository to preview files.</p>
          </div>
        </Show>

        <Show when={canShow() && loading()}>
          <div class="flex flex-1 items-center justify-center gap-2 p-6 text-body text-muted">
            <Spinner size="md" />
            <span>Loading file…</span>
          </div>
        </Show>

        <Show when={canShow() && !loading() && loadError() !== null}>
          <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center">
            <span class="i-mdi-alert-circle-outline size-6 text-danger" aria-hidden="true" />
            <p class="text-body text-danger">{loadError()}</p>
          </div>
        </Show>

        <Show when={canShow() && !loading() && loadError() === null && file()}>
          {(f) => (
            <>
              <Show when={f().truncated}>
                <div class="flex shrink-0 items-center gap-2 border-b border-line bg-warning-bg px-4 py-1.5 text-body text-warning">
                  <span class="i-mdi-information-outline size-4 shrink-0" aria-hidden="true" />
                  <span>
                    Showing first 2 MiB of {formatBytes(f().size_bytes)} in read-only mode. Open in
                    Code Editor for the full file.
                  </span>
                </div>
              </Show>

              <Show
                when={f().exists}
                fallback={
                  <div class="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-body text-muted">
                    <span class="i-mdi-file-remove-outline size-7" aria-hidden="true" />
                    <p>File not found on disk: {f().path}</p>
                  </div>
                }
              >
                <Show
                  when={!f().is_dir}
                  fallback={
                    <div class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center text-body text-muted">
                      <span class="i-mdi-folder-outline size-7" aria-hidden="true" />
                      <p>Directory: {f().path}</p>
                      <Show when={local.onRevealInExplorer !== undefined && showLocalFileActions()}>
                        <Button
                          variant="secondary"
                          size="sm"
                          onClick={() => void local.onRevealInExplorer?.(f().path)}
                        >
                          <span class="i-mdi-folder-open-outline size-4" aria-hidden="true" />
                          <span>Open in Explorer</span>
                        </Button>
                      </Show>
                    </div>
                  }
                >
                  <RichFileViewer
                    path={f().path}
                    repoPath={local.repoPath}
                    previewKind={previewKind()}
                    viewMode={viewMode()}
                    mimeType={loadedState()?.binary?.mime_type ?? f().mime_type}
                    contents={f().content}
                    sizeBytes={loadedState()?.binary?.size_bytes ?? f().size_bytes}
                    truncated={f().truncated}
                    binary={f().binary}
                    binaryError={loadedState()?.binaryError ?? null}
                    binaryBase64={loadedState()?.binary?.data_base64 ?? null}
                    binaryTooLarge={loadedState()?.binary?.too_large ?? false}
                    focusLine={initialFocusLine()}
                    cachePrefix="modal-file"
                    showMinimap={true}
                    onSelectLine={(line) => setSelectedLine(line)}
                    onRevealInExplorer={
                      local.onRevealInExplorer === undefined || !showLocalFileActions()
                        ? undefined
                        : () =>
                            void local.onRevealInExplorer?.(displayPath() || (local.fileRef ?? ''))
                    }
                  />
                </Show>
              </Show>
            </>
          )}
        </Show>
      </div>
    </DockedPanel>
  );
}

export const FileViewerDialog = FileViewerPanel;
