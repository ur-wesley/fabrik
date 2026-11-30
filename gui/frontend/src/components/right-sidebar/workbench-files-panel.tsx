import { Button } from '../ui/button';
import { RowButton } from '../ui/row-button';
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
import type { CanvasProjectFile } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { FileStat as GitDiffFileStat } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/gitdiff/models';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset, createDebouncedSearchPreset } from '../../lib/decision-machine';
import { isPreviewableBinaryKind, resolveFilePreviewKind } from '../../lib/file-preview-kind';
import { repoFileDragAttrs } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { buildPrefixOffsets, computeVirtualWindow } from '../../lib/virtual-list';
import { diffStatusTone, toneTintClass } from '../../lib/status-tone';
import type { DiffFileStatus } from '../diff-inspector/diff-model';
import { ResizableSplitPane } from '../layout/resizable-split-pane';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { Input } from '../ui/input';
import { WorkbenchFilePreviewPane, type LoadedPreviewState } from './workbench-file-preview-pane';
import { Spinner } from '../ui/spinner';

export interface WorkbenchFilesPanelProps {
  readonly repoPath: string | null;
  readonly onOpenFile?: (fileRef: string) => void;
  readonly onRevealInExplorer?: (fileRef: string) => void;
  readonly onOpenInEditor?: (fileRef: string) => void;
  readonly class?: string;
}

type FilesFilterMode = 'all' | 'changed';

const ROW_HEIGHT_PX = 28;
const LIST_OVERSCAN_PX = 240;

function toDiffFileStatus(raw: string): DiffFileStatus {
  const ch = raw.trim().slice(0, 1).toUpperCase();
  if (ch === 'A' || ch === 'M' || ch === 'D' || ch === 'R' || ch === '?') {
    return ch;
  }
  return 'M';
}

export function WorkbenchFilesPanel(props: WorkbenchFilesPanelProps): JSX.Element {
  const [local] = splitProps(props, [
    'repoPath',
    'onOpenFile',
    'onRevealInExplorer',
    'onOpenInEditor',
    'class',
  ]);

  const [filterMode, setFilterMode] = createSignal<FilesFilterMode>('all');
  const [query, setQuery] = createSignal('');
  const [selectedPath, setSelectedPath] = createSignal<string | null>(null);

  const [listScrollTop, setListScrollTop] = createSignal(0);
  const [listViewportHeight, setListViewportHeight] = createSignal(260);
  let listScrollRef: HTMLDivElement | undefined;

  const queryDebouncer = createDebouncedSearchPreset<string, string>({
    id: 'workbench-files:query',
    debounceMs: 150,
    initialData: '',
    run: async (q) => q.trim(),
  });
  const debouncedQuery = (): string => queryDebouncer.data();

  const listMachine = createAsyncDecisionPreset<
    { readonly repo: string; readonly query: string },
    {
      readonly files: readonly CanvasProjectFile[];
      readonly changedStats: Readonly<Record<string, GitDiffFileStat>>;
    }
  >({
    id: 'workbench-files:list',
    run: async (target) => {
      const [filesRes, diffRes] = await Promise.all([
        api.canvasListProjectFiles('', target.repo, target.query, 500),
        api.gitGetDiff(target.repo, 'working', false),
      ]);
      const filesList = filesRes.isOk() ? filesRes.value : [];
      const statsMap: Record<string, GitDiffFileStat> = {};
      if (diffRes.isOk()) {
        for (const stat of diffRes.value.files ?? []) {
          statsMap[stat.path] = stat;
        }
      }
      return { files: filesList, changedStats: statsMap };
    },
  });

  const fileMachine = createAsyncDecisionPreset<
    { readonly repo: string; readonly path: string },
    LoadedPreviewState
  >({
    id: 'workbench-files:preview',
    run: async (target) => {
      const buildBinaryState = async (
        filePath: string,
        sizeBytes: number,
        mimeType?: string,
        hintKind?: string,
      ): Promise<LoadedPreviewState> => {
        const kind = resolveFilePreviewKind(filePath, {
          previewKind: hintKind,
          mimeType,
          binary: true,
        });
        if (!isPreviewableBinaryKind(kind)) {
          return {
            path: filePath,
            contents: '',
            truncated: false,
            binary: true,
            lineCount: 0,
            sizeBytes,
            mimeType,
            previewKind: kind,
          };
        }
        const binRes = await api.readRepoBinaryFile(target.repo, filePath);
        if (binRes.isOk()) {
          const b = binRes.value;
          return {
            path: b.path !== '' ? b.path : filePath,
            contents: '',
            truncated: false,
            binary: true,
            lineCount: 0,
            sizeBytes: b.size_bytes,
            mimeType: b.mime_type,
            previewKind: resolveFilePreviewKind(b.path || filePath, {
              previewKind: b.preview_kind,
              mimeType: b.mime_type,
              binary: true,
            }),
            binaryBase64: b.data_base64,
            binaryTooLarge: b.too_large,
          };
        }
        return {
          path: filePath,
          contents: '',
          truncated: false,
          binary: true,
          lineCount: 0,
          sizeBytes,
          mimeType,
          previewKind: kind,
          binaryError: binRes.error.message,
        };
      };

      const extKind = resolveFilePreviewKind(target.path);
      if (isPreviewableBinaryKind(extKind)) {
        return buildBinaryState(target.path, 0, undefined, extKind);
      }

      const pairRes = await api.gitGetFilePair(target.repo, target.path, 'working');
      if (pairRes.isOk()) {
        const pair = pairRes.value;
        if (pair.binary) {
          return buildBinaryState(target.path, 0);
        }
        const content = pair.new_content !== '' ? pair.new_content : pair.old_content;
        if (content !== '' || !pair.too_large) {
          return {
            path: target.path,
            contents: content,
            truncated: pair.too_large,
            binary: false,
            lineCount: content === '' ? 0 : content.split('\n').length,
            previewKind: resolveFilePreviewKind(target.path),
          };
        }
      }

      const fallbackRes = await api.readRepoFile(target.repo, target.path);
      if (fallbackRes.isOk()) {
        const file = fallbackRes.value;
        const resolvedPath = file.path !== '' ? file.path : target.path;
        if (file.binary) {
          return buildBinaryState(resolvedPath, file.size_bytes, file.mime_type, file.preview_kind);
        }
        return {
          path: resolvedPath,
          contents: file.content,
          truncated: file.truncated,
          binary: false,
          lineCount: file.line_count,
          sizeBytes: file.size_bytes,
          mimeType: file.mime_type,
          previewKind: resolveFilePreviewKind(resolvedPath, {
            previewKind: file.preview_kind,
            mimeType: file.mime_type,
            binary: false,
          }),
        };
      }
      throw new Error(fallbackRes.error.message);
    },
  });

  const files = (): readonly CanvasProjectFile[] => listMachine.context().data?.files ?? [];
  const changedStats = (): Readonly<Record<string, GitDiffFileStat>> =>
    listMachine.context().data?.changedStats ?? {};
  const loadingList = (): boolean =>
    listMachine.status() === 'loading' || listMachine.status() === 'revalidating';
  const loadingFile = (): boolean =>
    fileMachine.status() === 'loading' || fileMachine.status() === 'revalidating';
  const fileError = (): string | null => fileMachine.context().error;
  const preview = (): LoadedPreviewState | null => fileMachine.context().data;

  const repo = (): string => (local.repoPath ?? '').trim();

  createEffect(() => {
    queryDebouncer.search(query());
  });

  const refreshFiles = (): void => {
    const r = repo();
    if (r === '') {
      listMachine.send({ type: 'RESET' });
      return;
    }
    listMachine.send({ type: 'LOAD', input: { repo: r, query: debouncedQuery() } });
  };

  createEffect(() => {
    const r = repo();
    void debouncedQuery();
    if (r === '') {
      fileMachine.send({ type: 'RESET' });
      setSelectedPath(null);
    }
    refreshFiles();
  });

  const changedList = createMemo((): readonly CanvasProjectFile[] => {
    const stats = changedStats();
    const q = debouncedQuery().toLowerCase();
    return Object.values(stats)
      .filter((stat) => q === '' || stat.path.toLowerCase().includes(q))
      .toSorted((a, b) => a.path.localeCompare(b.path))
      .map((stat) => {
        const idx = stat.path.lastIndexOf('/');
        return {
          path: stat.path,
          dir: idx >= 0 ? stat.path.slice(0, idx) : '',
          name: idx >= 0 ? stat.path.slice(idx + 1) : stat.path,
        };
      });
  });

  const displayFiles = createMemo((): readonly CanvasProjectFile[] =>
    filterMode() === 'changed' ? changedList() : files(),
  );

  const offsets = createMemo(() => buildPrefixOffsets(displayFiles().map(() => ROW_HEIGHT_PX)));

  const virtualWindow = createMemo(() =>
    computeVirtualWindow(offsets(), listScrollTop(), listViewportHeight(), LIST_OVERSCAN_PX),
  );

  const windowedFiles = createMemo(() => {
    const win = virtualWindow();
    if (win.endIndex < win.startIndex) {
      return [];
    }
    return displayFiles().slice(win.startIndex, win.endIndex + 1);
  });

  const loadFileContents = (path: string): void => {
    const r = repo();
    if (r === '' || path === '') {
      return;
    }
    setSelectedPath(path);
    fileMachine.send({ type: 'LOAD', input: { repo: r, path } });
  };

  onMount(() => {
    if (listScrollRef === undefined) {
      return;
    }
    setListViewportHeight(Math.max(120, listScrollRef.clientHeight));
    const ro = new ResizeObserver((entries) => {
      const h = entries[0]?.contentRect.height ?? listScrollRef?.clientHeight ?? 260;
      setListViewportHeight(Math.max(120, h));
    });
    ro.observe(listScrollRef);
    onCleanup(() => ro.disconnect());
  });

  const changedCount = (): number => Object.keys(changedStats()).length;

  return (
    <div class={cn('flex min-h-0 flex-1 flex-col overflow-hidden bg-base', local.class)}>
      <div class="flex shrink-0 flex-col gap-1.5 border-b border-line px-2.5 py-2">
        <div class="flex items-center gap-1.5">
          <Input
            type="search"
            value={query()}
            onInput={(e) => setQuery(e.currentTarget.value)}
            placeholder="Filter workspace files..."
            aria-label="Filter workspace files"
            class="h-7 flex-1 text-body"
          />
          <IconButton
            label="Refresh files"
            aria-label="Refresh files"
            onClick={() => refreshFiles()}
            class="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
          >
            <Show
              when={loadingList()}
              fallback={<span class="i-mdi-refresh size-3.5" aria-hidden="true" />}
            >
              <Spinner size="sm" />
            </Show>
          </IconButton>
        </div>

        <div class="flex items-center gap-1 text-meta">
          <FastTip label="Show all files" triggerClass="inline-flex shrink-0">
            <Button
              variant="ghost"
              size="sm"
              type="button"
              onClick={() => {
                setFilterMode('all');
                setListScrollTop(0);
                if (listScrollRef !== undefined) {
                  listScrollRef.scrollTop = 0;
                }
              }}
              class={cn(
                'cursor-pointer rounded-control px-2 py-0.5 font-medium transition-colors',
                filterMode() === 'all'
                  ? 'bg-accent-bg text-accent-text'
                  : 'text-muted hover:bg-panel hover:text-fg',
              )}
            >
              All ({files().length})
            </Button>
          </FastTip>
          <FastTip label="Show changed files" triggerClass="inline-flex shrink-0">
            <Button
              variant="ghost"
              size="sm"
              type="button"
              onClick={() => {
                setFilterMode('changed');
                setListScrollTop(0);
                if (listScrollRef !== undefined) {
                  listScrollRef.scrollTop = 0;
                }
              }}
              class={cn(
                'cursor-pointer rounded-control px-2 py-0.5 font-medium transition-colors',
                filterMode() === 'changed'
                  ? 'bg-accent-bg text-accent-text'
                  : 'text-muted hover:bg-panel hover:text-fg',
              )}
            >
              Changed ({changedCount()})
            </Button>
          </FastTip>
        </div>
      </div>

      <Show
        when={repo() !== ''}
        fallback={
          <div class="flex flex-1 flex-col items-center justify-center gap-2 p-4 text-center text-meta">
            <span class="i-mdi-folder-outline size-5" aria-hidden="true" />
            <span>Open a project to browse repository files</span>
          </div>
        }
      >
        <ResizableSplitPane
          direction="vertical"
          storageKey="workbench-files-split"
          defaultSizes={[42, 58]}
          minSizes={[110, 140]}
          class="min-h-0 flex-1"
        >
          <div
            ref={(el) => {
              listScrollRef = el;
            }}
            onScroll={(e) => setListScrollTop(e.currentTarget.scrollTop)}
            class="min-h-0 overflow-y-auto bg-base"
          >
            <Show
              when={displayFiles().length > 0}
              fallback={
                <p class="px-3 py-6 text-center text-meta">
                  {loadingList() ? 'Loading files…' : 'No matching files'}
                </p>
              }
            >
              <div style={{ height: `${virtualWindow().topSpacerPx}px` }} />
              <For each={windowedFiles()}>
                {(entry) => {
                  const stat = (): GitDiffFileStat | undefined => changedStats()[entry.path];
                  const isSelected = (): boolean => selectedPath() === entry.path;
                  return (
                    <RowButton
                      {...repoFileDragAttrs(repo(), entry.path, false)}
                      onClick={() => loadFileContents(entry.path)}
                      style={{ height: `${ROW_HEIGHT_PX}px` }}
                      class={cn(
                        'flex w-full min-w-0 flex-1 cursor-pointer items-center gap-2 border-l-2 px-2.5 text-left text-body transition-colors',
                        isSelected()
                          ? 'border-accent bg-accent-bg/40 text-fg'
                          : 'border-transparent text-muted hover:bg-panel/60 hover:text-fg',
                      )}
                    >
                      <span class="i-mdi-file-code-outline size-3.5 shrink-0" aria-hidden="true" />
                      <TruncateTooltip
                        title={entry.path}
                        triggerClass="min-w-0 flex-1 truncate font-mono text-fg"
                      >
                        {entry.name}
                      </TruncateTooltip>
                      <Show when={entry.dir !== ''}>
                        <span class="hidden max-w-28 truncate text-meta  sm:inline">
                          {entry.dir}
                        </span>
                      </Show>
                      <Show when={stat()}>
                        {(st) => (
                          <span
                            class={cn(
                              'shrink-0 rounded-control border px-1 text-code uppercase',
                              toneTintClass(diffStatusTone(toDiffFileStatus(st().status))),
                            )}
                          >
                            {st().status.slice(0, 1)}
                          </span>
                        )}
                      </Show>
                    </RowButton>
                  );
                }}
              </For>
              <div style={{ height: `${virtualWindow().bottomSpacerPx}px` }} />
            </Show>
          </div>

          <WorkbenchFilePreviewPane
            repoPath={local.repoPath}
            selectedPath={selectedPath()}
            preview={preview()}
            loadingFile={loadingFile()}
            fileError={fileError()}
            onOpenFile={local.onOpenFile}
            onRevealInExplorer={local.onRevealInExplorer}
            onOpenInEditor={local.onOpenInEditor}
          />
        </ResizableSplitPane>
      </Show>
    </div>
  );
}
