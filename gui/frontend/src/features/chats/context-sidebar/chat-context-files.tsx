import { For, Show, createEffect, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { EntityChip } from '../../../components/entity-links';
import { Badge } from '../../../components/ui/badge';
import { Input } from '../../../components/ui/input';
import { SectionLabel } from '../../../components/ui/section-label';
import { api } from '../../../lib/api';
import { createDebouncedSearchPreset } from '../../../lib/decision-machine';
import { repoFileDragAttrs } from '../../../lib/launcher';
import { cn } from '../../../lib/utils';
import type { CanvasProjectFile } from '../../../types/canvas';
import { IconButton } from '../../../components/ui/icon-button';
import { RowButton } from '../../../components/ui/row-button';
import type { UnifiedContextFile } from './chat-context-helpers';
import { EmptyState } from '../../../components/ui/empty-state';

export interface ChatContextFilesProps {
  readonly boardId: string | null;
  readonly repoPath: string | null;
  readonly files: readonly UnifiedContextFile[];
  readonly onInsertMention?: (filePath: string) => void;
}

function sourceLabel(source: UnifiedContextFile['source']): string {
  if (source === 'thought') {
    return 'node';
  }
  if (source === 'mention') {
    return '@ref';
  }
  return 'file';
}

export function ChatContextFiles(props: ChatContextFilesProps): JSX.Element {
  const [local] = splitProps(props, ['boardId', 'repoPath', 'files', 'onInsertMention']);

  const [adding, setAdding] = createSignal(false);
  const [query, setQuery] = createSignal('');

  const candidateSearch = createDebouncedSearchPreset<
    { readonly boardId: string; readonly repo: string; readonly query: string },
    readonly CanvasProjectFile[]
  >({
    id: 'chat-context-files:search',
    debounceMs: 80,
    initialData: [],
    run: async (input) => {
      const res = await api.canvasListProjectFiles(input.boardId, input.repo, input.query, 20);
      return res.isOk() ? res.value : [];
    },
  });
  const candidates = (): readonly CanvasProjectFile[] => candidateSearch.data();

  createEffect(() => {
    if (!adding()) {
      candidateSearch.clear();
      return;
    }
    const bid = (local.boardId ?? '').trim();
    const repo = (local.repoPath ?? '').trim();
    if (bid === '' && repo === '') {
      candidateSearch.clear();
      return;
    }
    candidateSearch.search({ boardId: bid, repo, query: query().trim() });
  });

  const handleCopyMention = (path: string): void => {
    if (local.onInsertMention !== undefined) {
      local.onInsertMention(path);
      return;
    }
    void navigator.clipboard
      .writeText(`@${path}`)
      .then(() => toast.success(`Copied @${path}`))
      .catch(() => toast.error('Copy failed'));
  };

  return (
    <section aria-label="Context files" class="flex flex-col gap-1.5">
      <div class="flex items-center justify-between gap-1">
        <SectionLabel as="h4">Files &amp; Attachments · {local.files.length}</SectionLabel>
        <IconButton
          label={adding() ? 'Close file search' : 'Find project file to reference'}
          aria-label={adding() ? 'Close file search' : 'Find project file to reference'}
          onClick={() => setAdding((prev) => !prev)}
          class="inline-flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg"
        >
          <span
            class={cn('size-3.5', adding() ? 'i-mdi-close' : 'i-mdi-plus')}
            aria-hidden="true"
          />
        </IconButton>
      </div>

      <Show when={adding()}>
        <div class="flex flex-col gap-1 rounded-card border border-card-line bg-card p-2">
          <Input
            type="text"
            value={query()}
            onInput={(e) => setQuery(e.currentTarget.value)}
            placeholder="Search repo files…"
            aria-label="Search repository files"
            class="h-7 text-code"
          />
          <Show
            when={candidates().length > 0}
            fallback={<EmptyState variant="compact" title="No matching project files" />}
          >
            <ul class="flex max-h-40 flex-col gap-0.5 overflow-y-auto">
              <For each={candidates()}>
                {(item) => (
                  <li>
                    <RowButton
                      type="button"
                      {...repoFileDragAttrs(local.repoPath, item.path, false)}
                      onClick={() => {
                        handleCopyMention(item.path);
                        setAdding(false);
                        setQuery('');
                      }}
                      class="flex w-full cursor-pointer items-center gap-1.5 rounded-control px-1.5 py-1 text-left text-code text-fg hover:bg-panel"
                    >
                      <span
                        class="i-mdi-file-code-outline size-3.5 shrink-0 text-muted"
                        aria-hidden="true"
                      />
                      <span class="min-w-0 flex-1 truncate">{item.path}</span>
                    </RowButton>
                  </li>
                )}
              </For>
            </ul>
          </Show>
        </div>
      </Show>

      <Show
        when={local.files.length > 0}
        fallback={
          <p class="px-1 text-meta">
            No context files yet — mention `@file` in chat or attach files to scoped nodes.
          </p>
        }
      >
        <ul class="flex flex-col gap-1">
          <For each={local.files}>
            {(entry) => (
              <li class="flex items-center justify-between gap-1.5 rounded-card border border-card-line bg-card px-2 py-1">
                <div class="min-w-0 flex-1">
                  <EntityChip
                    entity={{ kind: 'file', id: entry.path }}
                    label={entry.path}
                    class="max-w-full"
                  />
                </div>
                <Badge variant="neutral" class="shrink-0 font-mono">
                  {sourceLabel(entry.source)}
                </Badge>
              </li>
            )}
          </For>
        </ul>
      </Show>
    </section>
  );
}
