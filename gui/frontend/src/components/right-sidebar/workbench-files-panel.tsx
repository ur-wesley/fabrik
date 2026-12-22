import { matchingChangedFiles, FILE_LIMIT } from './workbench-files-model';
import { createWorkbenchRead, WorkbenchWarning } from './workbench-checks-read';
import { Button } from '../ui/button';
import { RowButton } from '../ui/row-button';
import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  on,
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

  const repo = createMemo(() => (local.repoPath ?? '').trim());
  const search = createMemo(() => query().trim());
  const listScope = createMemo(() =>
    repo() && search() === debouncedQuery() ? { repo: repo(), query: search() } : null,
  );
  const list = createWorkbenchRead('workbench-files:list', listScope, async (target) => {
    const result = await api.canvasListProjectFiles('', target.repo, target.query, FILE_LIMIT);
    if (result.isErr()) throw result.error;
    return result.value;
  });
  const git = createWorkbenchRead(
    'workbench-files:git',
    createMemo(() => repo() || null),
    async (r) => {
      const result = await api.gitGetDiff(r, 'working', false);
      if (result.isErr()) throw result.error;
      return Object.fromEntries((result.value.files ?? []).map((stat) => [stat.path, stat]));
    },
  );
  const changedStats = (): Readonly<Record<string, GitDiffFileStat>> => git.data() ?? {};
  const active = () => (filterMode() === 'all' ? list : git);
  const pending = () => filterMode() === 'all' && search() !== debouncedQuery();
  const loadingList = () => pending() || list.loading() || git.loading();
  const refreshFiles = () => {
    list.refresh();
    git.refresh();
  };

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

  const loadingFile = (): boolean =>
    fileMachine.status() === 'loading' || fileMachine.status() === 'revalidating';
  const fileError = (): string | null => fileMachine.context().error;
  const preview = (): LoadedPreviewState | null => fileMachine.context().data;

  createEffect(() => queryDebouncer.search(query()));
  createEffect(
    on([repo, search, filterMode], () => {
      fileMachine.send({ type: 'RESET' });
      setSelectedPath(null);
      setListScrollTop(0);
      if (listScrollRef) listScrollRef.scrollTop = 0;
    }),
  );

  const changedList = createMemo(() => matchingChangedFiles(Object.keys(changedStats()), search()));

  const displayFiles = createMemo((): readonly CanvasProjectFile[] =>
    filterMode() === 'changed' ? changedList() : (list.data() ?? []),
  );

  createEffect(
    on(displayFiles, (rows) => {
      const path = selectedPath();
      if (path !== null && !rows.some((row) => row.path === path)) {
        fileMachine.send({ type: 'RESET' });
        setSelectedPath(null);
      }
    }),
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
    fileMachine.send({ type: 'RESET' });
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

        <div class="flex flex-wrap items-center gap-1 text-meta">
          <FastTip label="Show all files" triggerClass="inline-flex shrink-0">
            <Button
              variant="ghost"
              size="sm"
              type="button"
              aria-pressed={filterMode() === 'all'}
              onClick={() => setFilterMode('all')}
              class={cn(
                'cursor-pointer rounded-control px-2 py-0.5 font-medium transition-colors',
                filterMode() === 'all'
                  ? 'bg-accent-bg text-accent-text'
                  : 'text-muted hover:bg-panel hover:text-fg',
              )}
            >
              All
              <Show when={list.data()}>
                {(files) => ' · ' + files().length + (files().length >= FILE_LIMIT ? ' shown' : '')}
              </Show>
            </Button>
          </FastTip>
          <FastTip label="Show changed files" triggerClass="inline-flex shrink-0">
            <Button
              variant="ghost"
              size="sm"
              type="button"
              aria-pressed={filterMode() === 'changed'}
              onClick={() => setFilterMode('changed')}
              class={cn(
                'cursor-pointer rounded-control px-2 py-0.5 font-medium transition-colors',
                filterMode() === 'changed'
                  ? 'bg-accent-bg text-accent-text'
                  : 'text-muted hover:bg-panel hover:text-fg',
              )}
            >
              Changed
              <Show when={git.data()}>
                {' · ' + changedList().length + (search() ? ' of ' + changedCount() : '')}
              </Show>
            </Button>
          </FastTip>
        </div>
        <Show when={list.failed()}>
          <WorkbenchWarning
            message={
              list.data()
                ? 'File list update failed · Showing previous results'
                : 'Couldn’t load files'
            }
            action="Retry"
            retry={list.refresh}
          />
        </Show>
        <Show when={git.failed()}>
          <WorkbenchWarning
            message={
              git.data()
                ? 'Git update failed · Showing previous changes'
                : 'Changed files unavailable'
            }
            action="Retry Git"
            retry={git.refresh}
          />
        </Show>
        <Show when={filterMode() === 'all' && (list.data()?.length ?? 0) >= FILE_LIMIT}>
          <span class="text-meta">Showing first {FILE_LIMIT} · Refine search</span>
        </Show>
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
                <div
                  role="status"
                  class="flex flex-col items-center gap-2 px-3 py-4 text-center text-meta wrap-anywhere"
                >
                  <Show when={pending() || active().loading()}>Loading files…</Show>
                  <Show
                    when={
                      !pending() &&
                      !active().loading() &&
                      !active().failed() &&
                      active().data() !== null
                    }
                  >
                    <Show
                      when={search()}
                      fallback={
                        <Show when={filterMode() === 'changed'} fallback="No files">
                          No changed files
                          <Button variant="outline" size="sm" onClick={() => setFilterMode('all')}>
                            Show all files
                          </Button>
                        </Show>
                      }
                    >
                      No files match “{search()}”
                      <Button variant="outline" size="sm" onClick={() => setQuery('')}>
                        Clear search
                      </Button>
                    </Show>
                  </Show>
                </div>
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
