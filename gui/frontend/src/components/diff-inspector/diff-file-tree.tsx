import { diffStatusTone, toneTintClass } from '../../lib/status-tone';
import { For, Show, createEffect, createMemo, createSignal, onCleanup, type JSX } from 'solid-js';
import { FastTip } from '../ui/action-tooltip';
import { ContextMenuRoot, ContextMenuTrigger } from '../ui/context-menu';
import { IconButton } from '../ui/icon-button';
import { buildPrefixOffsets, computeVirtualWindow, offsetForIndex } from '../../lib/virtual-list';
import { repoFileDragAttrs } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { Button } from '../ui/button';
import { RowButton } from '../ui/row-button';
import { Input } from '../ui/input';
import { DiffFileContextMenu } from './diff-file-context-menu';
import type { DiffDocumentFile } from './diff-model';
import { copyClipboard } from './use-diff-inspector';
import { EmptyState } from '../ui/empty-state';

const ROW_GAP_PX = 2;
const ROW_HEIGHT_WITH_DIR_PX = 40;
const ROW_HEIGHT_FLAT_PX = 28;
const TREE_OVERSCAN_PX = 240;

export interface DiffFileTreeProps {
  readonly files: readonly DiffDocumentFile[];
  readonly totalCount: number;
  readonly repoPath?: string;
  readonly filter: string;
  readonly onFilterChange: (next: string) => void;
  readonly activePath: string | null;
  readonly focusedPath: string | null;
  readonly onSelectFile: (path: string) => void;
  readonly onToggleFocusFile: (path: string | null) => void;
  readonly onOpenExternal?: (path: string) => void;
  readonly class?: string;
}

export function DiffFileTree(props: DiffFileTreeProps): JSX.Element {
  const [scrollEl, setScrollEl] = createSignal<HTMLDivElement | null>(null);
  const [scrollTop, setScrollTop] = createSignal(0);
  const [viewportHeight, setViewportHeight] = createSignal(480);

  createEffect(() => {
    const el = scrollEl();
    if (el === null) {
      return;
    }
    setViewportHeight(Math.max(1, el.clientHeight));
    setScrollTop(el.scrollTop);

    let rafId = 0;
    const handleScroll = (): void => {
      if (rafId !== 0) {
        return;
      }
      rafId = window.requestAnimationFrame(() => {
        rafId = 0;
        setScrollTop(el.scrollTop);
      });
    };

    const ro = new ResizeObserver((entries) => {
      const entry = entries[0];
      if (entry !== undefined) {
        setViewportHeight(Math.max(1, entry.contentRect.height));
      }
    });
    ro.observe(el);
    el.addEventListener('scroll', handleScroll, { passive: true });
    onCleanup(() => {
      if (rafId !== 0) {
        window.cancelAnimationFrame(rafId);
      }
      el.removeEventListener('scroll', handleScroll);
      ro.disconnect();
    });
  });

  const offsets = createMemo(() =>
    buildPrefixOffsets(
      props.files.map((f) => (f.dir !== '' ? ROW_HEIGHT_WITH_DIR_PX : ROW_HEIGHT_FLAT_PX)),
      ROW_GAP_PX,
    ),
  );

  const virtualWin = createMemo(() =>
    computeVirtualWindow(offsets(), scrollTop(), viewportHeight(), TREE_OVERSCAN_PX),
  );

  const visibleFiles = createMemo(() => {
    const win = virtualWin();
    if (win.endIndex < win.startIndex) {
      return [];
    }
    return props.files.slice(win.startIndex, win.endIndex + 1);
  });

  // Keep selected/focused file visible when jumping via Prev/Next Hunk or Search.
  createEffect(() => {
    const target = props.focusedPath ?? props.activePath;
    const el = scrollEl();
    if (target === null || el === null) {
      return;
    }
    const idx = props.files.findIndex((f) => f.path === target);
    if (idx < 0) {
      return;
    }
    const offs = offsets();
    const top = offsetForIndex(offs, idx);
    const bottom = offsetForIndex(offs, idx + 1);
    const curTop = el.scrollTop;
    const curBottom = curTop + el.clientHeight;
    if (top < curTop) {
      el.scrollTop = Math.max(0, top - 8);
    } else if (bottom > curBottom && el.clientHeight > 0) {
      el.scrollTop = Math.max(0, bottom - el.clientHeight + 8);
    }
  });

  return (
    <aside
      aria-label="Changed files"
      class={cn(
        'flex h-full min-h-0 w-56 shrink-0 flex-col border-r border-line bg-panel/25',
        props.class,
      )}
    >
      <div class="flex shrink-0 flex-col gap-1.5 border-b border-line p-2">
        <div class="flex items-center justify-between gap-1 text-meta">
          <span class="font-semibold uppercase tracking-wider text-muted">
            Files ({props.files.length}/{props.totalCount})
          </span>
          <Show when={props.focusedPath !== null}>
            <FastTip label="Show all files">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => props.onToggleFocusFile(null)}
                class="px-1.5 font-medium text-accent-text hover:bg-accent-bg"
              >
                Show all
              </Button>
            </FastTip>
          </Show>
        </div>
        <div class="relative">
          <span
            class="i-mdi-magnify pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-muted"
            aria-hidden="true"
          />
          <Input
            value={props.filter}
            onInput={(e) => props.onFilterChange(e.currentTarget.value)}
            placeholder="Filter files…"
            aria-label="Filter changed files"
            class="h-7 pr-6 pl-7 text-body"
          />
          <Show when={props.filter !== ''}>
            <IconButton
              size="sm"
              label="Clear file filter"
              aria-label="Clear file filter"
              onClick={() => props.onFilterChange('')}
              class="absolute top-1/2 right-1 flex size-5 -translate-y-1/2 items-center justify-center rounded-control text-muted hover:text-fg"
            >
              <span class="i-mdi-close size-3.5" aria-hidden="true" />
            </IconButton>
          </Show>
        </div>
      </div>

      <div ref={setScrollEl} class="min-h-0 flex-1 overflow-y-auto p-1.5">
        <Show
          when={props.files.length > 0}
          fallback={<EmptyState variant="compact" title="No matching files" />}
        >
          <ul class="flex flex-col gap-0.5">
            <Show when={virtualWin().topSpacerPx > 0}>
              <li
                aria-hidden="true"
                class="shrink-0 list-none"
                style={{ height: `${virtualWin().topSpacerPx}px` }}
              />
            </Show>
            <For each={visibleFiles()}>
              {(file) => {
                const isSelected = (): boolean =>
                  props.focusedPath === file.path ||
                  (props.focusedPath === null && props.activePath === file.path);
                const isFocused = (): boolean => props.focusedPath === file.path;
                return (
                  <ContextMenuRoot>
                    <ContextMenuTrigger
                      as="li"
                      class="flex shrink-0 items-center gap-1"
                      style={{
                        height: `${file.dir !== '' ? ROW_HEIGHT_WITH_DIR_PX : ROW_HEIGHT_FLAT_PX}px`,
                      }}
                    >
                      <FastTip label={file.path} triggerClass="min-w-0 flex-1">
                        <RowButton
                          {...repoFileDragAttrs(props.repoPath, file.path, false)}
                          onClick={() => props.onSelectFile(file.path)}
                          class={cn(
                            'min-w-0 gap-1.5 px-1.5 py-1 text-body transition-colors',
                            isSelected() ? 'bg-accent/15 text-fg' : 'text-fg hover:bg-panel',
                          )}
                        >
                          <span
                            class={cn(
                              'inline-flex size-4 shrink-0 items-center justify-center rounded-control text-code font-semibold',
                              toneTintClass(diffStatusTone(file.status)),
                            )}
                          >
                            {file.status}
                          </span>
                          <span class="min-w-0 flex-1">
                            <span class="block truncate text-code font-medium text-fg">
                              {file.name}
                            </span>
                            <Show when={file.dir !== ''}>
                              <span class="block truncate text-code text-muted">{file.dir}</span>
                            </Show>
                          </span>
                          <span class="tnum shrink-0 text-code tabular-nums">
                            <Show when={file.additions > 0}>
                              <span class="text-success">+{file.additions}</span>
                            </Show>
                            <Show when={file.deletions > 0}>
                              <span class="ml-1 text-danger">-{file.deletions}</span>
                            </Show>
                          </span>
                        </RowButton>
                      </FastTip>
                      <IconButton
                        size="sm"
                        label={isFocused() ? 'Show all files' : 'Focus only this file'}
                        aria-label={isFocused() ? 'Unfocus file' : `Focus ${file.name}`}
                        onClick={() => props.onToggleFocusFile(isFocused() ? null : file.path)}
                        class={cn(
                          'flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg',
                          isFocused() && 'bg-accent-bg text-accent-text',
                        )}
                      >
                        <span class="i-mdi-target size-3.5" aria-hidden="true" />
                      </IconButton>
                    </ContextMenuTrigger>
                    <DiffFileContextMenu
                      isFocused={isFocused()}
                      hasPatch={file.rawPatch.trim() !== ''}
                      hasOpenExternal={props.onOpenExternal !== undefined}
                      onSelect={() => props.onSelectFile(file.path)}
                      onToggleFocus={() => props.onToggleFocusFile(isFocused() ? null : file.path)}
                      onCopyPath={() => void copyClipboard(file.path, 'Path')}
                      onCopyPatch={() => void copyClipboard(file.rawPatch, 'File patch')}
                      onOpenExternal={
                        props.onOpenExternal === undefined
                          ? undefined
                          : () => props.onOpenExternal?.(file.path)
                      }
                    />
                  </ContextMenuRoot>
                );
              }}
            </For>
            <Show when={virtualWin().bottomSpacerPx > 0}>
              <li
                aria-hidden="true"
                class="shrink-0 list-none"
                style={{ height: `${virtualWin().bottomSpacerPx}px` }}
              />
            </Show>
          </ul>
        </Show>
      </div>
    </aside>
  );
}
