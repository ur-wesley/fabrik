import { createMemo, For, Show, type JSX } from 'solid-js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { RowButton } from '../../components/ui/row-button';
import { repoDisplayName } from '../../lib/canvas-project';
import { resolveFileIconClass, ROOT_FOLDER_OPEN_ICON } from '../../lib/file-icons';
import { buildRepoFileRefPayload, FABRIK_FILE_REF_MIME } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import type { RepoDirEntry } from '../../types/workspace';
import { formatBytes, formatRelativeIso, isMarkdownFilename } from './overview-model';
import { OverviewFileContextTarget } from './overview-file-context-target';
import type { OverviewController } from './use-overview-controller';
import { Spinner } from '../../components/ui/spinner';
import { EmptyState } from '../../components/ui/empty-state';

export interface OverviewFileExplorerProps {
  readonly ctrl: OverviewController;
}

export function OverviewFileExplorer(props: OverviewFileExplorerProps): JSX.Element {
  const ov = () => props.ctrl.overview();
  const git = () => ov()?.git;
  const entries = () => props.ctrl.dirListing()?.entries ?? [];

  const breadcrumbs = createMemo(() => {
    const rel = props.ctrl.currentDir();
    if (rel === '') {
      return [];
    }
    const parts = rel.split('/').filter(Boolean);
    return parts.map((name, idx) => ({
      name,
      path: parts.slice(0, idx + 1).join('/'),
    }));
  });

  const handleEntryClick = (entry: RepoDirEntry): void => {
    if (entry.is_dir) {
      props.ctrl.openDir(entry.path);
      return;
    }
    if (isMarkdownFilename(entry.name)) {
      props.ctrl.selectMarkdownFile(entry.path);
      return;
    }
    props.ctrl.handleOpenFile(entry.path);
  };

  return (
    <section aria-label="Repository files" class="overflow-hidden rounded-card surface-card">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line-subtle bg-sunken/50 px-4 py-2 text-meta">
        <div class="flex min-w-0 flex-1 items-center gap-2">
          <Show
            when={git()?.is_git === true && (git()?.head_sha ?? '') !== ''}
            fallback={
              <span class="flex items-center gap-1.5 font-medium text-muted">
                <span class="i-mdi-folder-outline size-4 shrink-0" aria-hidden="true" />
                <span>Repository Files</span>
              </span>
            }
          >
            <span class="inline-flex shrink-0 items-center gap-1 font-mono font-semibold text-accent-text">
              <span class="i-mdi-source-branch size-3.5" aria-hidden="true" />
              {git()?.branch || 'HEAD'}
            </span>
            <span class="text-line" aria-hidden="true">
              ·
            </span>
            <TruncateTooltip
              title={git()?.head_subject ?? ''}
              triggerClass="min-w-0 flex-1 truncate font-medium text-fg"
            >
              {git()?.head_subject || 'Latest commit'}
            </TruncateTooltip>
            <span class="hidden shrink-0 text-muted sm:inline">{git()?.head_author}</span>
            <span class="shrink-0 font-mono text-muted">{git()?.head_sha}</span>
            <span class="tnum hidden shrink-0 text-muted md:inline">{git()?.head_at}</span>
          </Show>
        </div>

        <div class="flex shrink-0 items-center gap-1.5">
          <Show when={(git()?.dirty_files ?? 0) > 0}>
            <FastTip label="Review working tree diff">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => props.ctrl.setReviewDiffOpen(true)}
                class="h-6 px-2 text-meta text-warning hover:text-fg"
              >
                <span class="i-mdi-file-compare size-3.5" aria-hidden="true" />
                <span class="tnum">{git()?.dirty_files} changed</span>
              </Button>
            </FastTip>
          </Show>
          <FastTip
            label="Open command palette to jump to any file"
            kbd={
              useHotkeyPrefs().format('workspace.commandPalette', { emptyAsBlank: true }) ||
              undefined
            }
          >
            <Button
              variant="ghost"
              size="sm"
              onClick={() => props.ctrl.actions.toggleCommandPalette()}
              class="h-6 px-2 text-meta text-muted hover:text-fg"
            >
              <span class="i-mdi-magnify size-3.5" aria-hidden="true" />
              <span>Go to file</span>
            </Button>
          </FastTip>
        </div>
      </div>

      <Show when={props.ctrl.currentDir() !== ''}>
        <div class="flex flex-wrap items-center gap-1 border-b border-line-subtle bg-sunken/30 px-3.5 py-1.5 text-meta">
          <OverviewFileContextTarget
            path=""
            isDir={true}
            ctrl={props.ctrl}
            class="inline-flex shrink-0"
          >
            <RowButton
              onClick={() => props.ctrl.openDir('')}
              class="inline-flex w-auto cursor-pointer gap-1.5 font-mono font-semibold text-accent-text hover:underline"
            >
              <span class={cn(ROOT_FOLDER_OPEN_ICON, 'size-3.5 shrink-0')} aria-hidden="true" />
              <span>{ov()?.name || repoDisplayName(props.ctrl.repo())}</span>
            </RowButton>
          </OverviewFileContextTarget>
          <For each={breadcrumbs()}>
            {(crumb, idx) => (
              <>
                <span class="text-muted" aria-hidden="true">
                  /
                </span>
                <Show
                  when={idx() < breadcrumbs().length - 1}
                  fallback={
                    <OverviewFileContextTarget
                      path={crumb.path}
                      isDir={true}
                      ctrl={props.ctrl}
                      class="inline-flex shrink-0"
                    >
                      <span class="inline-flex items-center gap-1 font-mono font-medium text-fg">
                        <span
                          class={cn(
                            resolveFileIconClass(crumb.name, { isDir: true, isOpen: true }),
                            'size-3.5 shrink-0',
                          )}
                          aria-hidden="true"
                        />
                        <span>{crumb.name}</span>
                      </span>
                    </OverviewFileContextTarget>
                  }
                >
                  <OverviewFileContextTarget
                    path={crumb.path}
                    isDir={true}
                    ctrl={props.ctrl}
                    class="inline-flex shrink-0"
                  >
                    <RowButton
                      onClick={() => props.ctrl.openDir(crumb.path)}
                      class="inline-flex w-auto cursor-pointer font-mono text-accent-text hover:underline"
                    >
                      {crumb.name}
                    </RowButton>
                  </OverviewFileContextTarget>
                </Show>
              </>
            )}
          </For>
        </div>
      </Show>

      <Show
        when={!props.ctrl.dirLoading() || entries().length > 0}
        fallback={
          <div class="flex items-center gap-2 px-4 py-6 text-meta text-muted">
            <Spinner size="md" />
            <span>Loading files…</span>
          </div>
        }
      >
        <Show
          when={entries().length > 0 || props.ctrl.currentDir() !== ''}
          fallback={<EmptyState variant="compact" title="This directory is empty" />}
        >
          <ul class="divide-y divide-line">
            <Show when={props.ctrl.currentDir() !== ''}>
              <li>
                <RowButton
                  onClick={() => props.ctrl.navigateUpDir()}
                  class="gap-2 rounded-none px-3.5 py-1.5 text-code text-accent-text transition-colors hover:bg-panel/60"
                >
                  <span class="i-mdi-arrow-up size-3.5 shrink-0 text-muted" aria-hidden="true" />
                  <span
                    class={cn(
                      resolveFileIconClass('', { isDir: true, isOpen: true }),
                      'size-4 shrink-0',
                    )}
                    aria-hidden="true"
                  />
                  <span>..</span>
                </RowButton>
              </li>
            </Show>
            <For each={entries()}>
              {(entry) => {
                const isActiveDoc = (): boolean =>
                  !entry.is_dir && props.ctrl.activeMdPath() === entry.path;
                return (
                  <li>
                    <OverviewFileContextTarget
                      path={entry.path}
                      isDir={entry.is_dir}
                      isActiveMarkdown={isActiveDoc()}
                      ctrl={props.ctrl}
                    >
                      <RowButton
                        draggable={props.ctrl.repo().trim() !== ''}
                        onDragStart={(e: DragEvent) => {
                          const repo = props.ctrl.repo().trim();
                          if (repo === '' || e.dataTransfer === null) {
                            return;
                          }
                          const payload = buildRepoFileRefPayload(repo, entry.path, entry.is_dir);
                          e.dataTransfer.setData(FABRIK_FILE_REF_MIME, payload);
                          const sep = repo.includes('\\') ? '\\' : '/';
                          const cleanRepo = repo.replace(/[\\/]+$/u, '');
                          const rel = sep === '\\' ? entry.path.replaceAll('/', '\\') : entry.path;
                          e.dataTransfer.setData('text/plain', `${cleanRepo}${sep}${rel}`);
                          e.dataTransfer.effectAllowed = 'copy';
                        }}
                        onClick={() => handleEntryClick(entry)}
                        class={cn(
                          'cursor-pointer gap-2 rounded-none border-l-2 px-3.5 py-1.5 text-body transition-colors hover:bg-panel/60',
                          isActiveDoc()
                            ? 'border-accent bg-panel/70 text-body-strong text-fg'
                            : 'border-transparent',
                        )}
                      >
                        <Show
                          when={entry.is_dir}
                          fallback={<span class="w-3.5 shrink-0" aria-hidden="true" />}
                        >
                          <span
                            class="i-mdi-chevron-right size-3.5 shrink-0 text-muted/70"
                            aria-hidden="true"
                          />
                        </Show>
                        <span
                          class={cn(
                            resolveFileIconClass(entry.name, { isDir: entry.is_dir }),
                            'size-4 shrink-0',
                          )}
                          aria-hidden="true"
                        />
                        <TruncateTooltip
                          title={entry.path}
                          triggerClass={cn(
                            'min-w-0 flex-1 truncate font-mono',
                            entry.is_dir ? 'font-medium text-fg' : 'text-fg/90',
                          )}
                        >
                          {entry.name}
                        </TruncateTooltip>
                        <Show when={!entry.is_dir && entry.language !== ''}>
                          <span class="hidden shrink-0 text-muted sm:inline">{entry.language}</span>
                        </Show>
                        <Show when={!entry.is_dir}>
                          <span class="tnum w-16 shrink-0 text-right font-mono text-muted">
                            {formatBytes(entry.size_bytes)}
                          </span>
                        </Show>
                        <span class="tnum hidden w-20 shrink-0 text-right text-muted md:inline">
                          {formatRelativeIso(entry.modified_at)}
                        </span>
                      </RowButton>
                    </OverviewFileContextTarget>
                  </li>
                );
              }}
            </For>
          </ul>
        </Show>
      </Show>
    </section>
  );
}
