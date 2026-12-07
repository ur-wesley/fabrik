import { type JSX, For, lazy, Show, Suspense } from 'solid-js';
import { cn } from '../../lib/utils';
import { Button } from '../../components/ui/button';
import { Checkbox } from '../../components/ui/checkbox';
import { FastTip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { MemoryList } from './memory-list';
import { useMemoryController } from './use-memory-controller';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

// The editor carries `@tanstack/solid-form` and the detail pane `RichMarkdown`,
// so both stay out of the `/memory` initial chunk.
const LazyMemoryEditorPanel = lazy(() =>
  import('./create-memory-modal').then((m) => ({ default: m.MemoryEditorPanel })),
);
const LazyMemoryDetail = lazy(() =>
  import('./memory-detail').then((m) => ({ default: m.MemoryDetail })),
);

export interface MemoryViewProps {
  readonly createModalOpen: boolean;
  readonly onOpenChangeCreateModal: (open: boolean) => void;
}

export function MemoryView(props: MemoryViewProps): JSX.Element {
  const perms = useRemotePermissions();
  const ctrl = useMemoryController();

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-base">
      <div class="flex h-8 shrink-0 items-center justify-between gap-2 border-b border-line-subtle px-2">
        <div class="flex min-w-0 items-center gap-1 overflow-x-auto">
          <FastTip label="All observations" triggerClass="shrink-0">
            <Button
              size="sm"
              variant={ctrl.kindFilter() === null ? 'primary' : 'ghost'}
              onClick={() => ctrl.setKindFilter(null)}
              class="h-6 shrink-0"
            >
              All ({ctrl.totalCount()})
            </Button>
          </FastTip>
          <For each={ctrl.kindCounts()}>
            {(entry) => (
              <FastTip label={`Filter: ${entry.kind}`} triggerClass="shrink-0">
                <Button
                  size="sm"
                  variant={ctrl.kindFilter() === entry.kind ? 'primary' : 'ghost'}
                  onClick={() =>
                    ctrl.setKindFilter(ctrl.kindFilter() === entry.kind ? null : entry.kind)
                  }
                  class="h-6 shrink-0 capitalize"
                >
                  {entry.kind} ({entry.count})
                </Button>
              </FastTip>
            )}
          </For>
        </div>

        <div class="flex shrink-0 items-center gap-1.5">
          <div class="relative">
            <span
              class="i-mdi-magnify pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-muted"
              aria-hidden="true"
            />
            <Input
              data-search-input
              value={ctrl.searchQuery()}
              onInput={(event) => ctrl.setSearchQuery(event.currentTarget.value)}
              placeholder="Filter memory…"
              aria-label="Filter memory"
              class="h-6 w-44 pr-7 pl-7 text-body"
            />
            <Show when={ctrl.searchQuery() !== ''}>
              <IconButton
                label="Clear search"
                aria-label="Clear search"
                onClick={ctrl.clearSearch}
                class="absolute top-1/2 right-1 flex size-5 -translate-y-1/2 cursor-pointer items-center justify-center rounded-control text-muted hover:text-fg"
              >
                <span class="i-mdi-close size-3.5" aria-hidden="true" />
              </IconButton>
            </Show>
          </div>
          <div class="flex items-center gap-1.5 text-meta select-none">
            <Checkbox
              size="sm"
              checked={ctrl.memFilterProject()}
              disabled={!ctrl.isFabrikRepo() || ctrl.repo() === ''}
              onChange={(checked) => ctrl.setMemFilterProject(checked)}
              aria-label="Filter to current project"
              label="this project"
            />
            <Show when={ctrl.repo() !== ''}>
              <span class="font-mono text-fg">{ctrl.projectLabel()}</span>
            </Show>
          </div>
          <FastTip label="Toggle diagnostics">
            <Button
              size="sm"
              variant={ctrl.diagnosticsOpen() ? 'primary' : 'ghost'}
              onClick={ctrl.toggleDiagnostics}
              class="h-6"
            >
              <span class="i-mdi-heart-pulse size-4" aria-hidden="true" />
              <span>Diagnostics</span>
            </Button>
          </FastTip>
          <FastTip label="Save observation">
            <Button
              size="sm"
              variant="primary"
              disabled={!perms.can(Capability.CapEdit)}
              title={perms.deniedTitle(Capability.CapEdit)}
              onClick={() => {
                ctrl.setEditing(null);
                props.onOpenChangeCreateModal(true);
              }}
              class="h-6"
            >
              <span class="i-mdi-plus size-4" aria-hidden="true" />
              <span>Save Observation</span>
            </Button>
          </FastTip>
        </div>
      </div>

      <Show when={!ctrl.isFabrikRepo() && ctrl.repo() !== ''}>
        <p class="h-5 shrink-0 truncate px-2 text-meta italic">
          Current repo is not a Fabrik repo — project filter is unavailable, showing global memory.
        </p>
      </Show>

      <Show when={ctrl.diagnosticsOpen()}>
        <div class="shrink-0 border-b border-card-line px-2 py-1">
          <Show
            when={!ctrl.diagnosticsLoading()}
            fallback={<p class="text-meta italic">loading diagnostics…</p>}
          >
            <p class="truncate text-code text-muted">
              <Show when={ctrl.check()}>
                {(c) => (
                  <span>
                    db {c().memory_path || c().memory} · schema {c().schema_memory} ·{' '}
                    {c().observations} obs · {c().sessions} sessions
                  </span>
                )}
              </Show>
              <Show when={ctrl.check() !== null && ctrl.stats() !== null}>
                <span> · </span>
              </Show>
              <Show
                when={ctrl.stats()}
                fallback={
                  <span>
                    totals {ctrl.totalCount()} obs · {ctrl.sessionCount()} sessions
                  </span>
                }
              >
                {(s) => (
                  <span>
                    totals {s().observation_count} obs · {s().session_count} sessions ·{' '}
                    {s().projects.length} projects
                  </span>
                )}
              </Show>
            </p>
          </Show>
        </div>
      </Show>

      <div class="flex min-h-0 flex-1 overflow-hidden">
        <div
          ref={ctrl.setScrollRoot}
          class="min-h-0 w-[360px] shrink-0 overflow-y-auto border-r border-line-subtle bg-sunken"
        >
          <div
            class={cn(
              'grid h-7 shrink-0 items-center gap-2 border-b border-line-subtle px-2',
              'grid-cols-[10px_64px_56px_minmax(0,1fr)_72px_28px]',
            )}
          >
            <span aria-hidden="true" />
            <span class="truncate text-label">kind</span>
            <span class="truncate text-label">id</span>
            <span class="truncate text-label">title</span>
            <span class="truncate text-label">project</span>
            <span class="truncate text-right text-label">len</span>
          </div>
          <Show when={ctrl.repo() !== ''}>
            <MemoryList
              repo={ctrl.repo()}
              project={ctrl.projectScope()}
              kind={ctrl.kindScope()}
              query={ctrl.debouncedQuery()}
              revision={ctrl.listRevision()}
              scrollRoot={ctrl.scrollRoot()}
              selectedId={ctrl.selectedId()}
              onSelect={ctrl.selectObservation}
              onPageMeta={ctrl.handlePageMeta}
              onListState={ctrl.handleListState}
            />
          </Show>
          <Show when={ctrl.repo() === ''}>
            <div class="flex h-48 flex-col items-center justify-center gap-1 px-2 text-center text-muted">
              <p class="text-meta">Select a repo to load memory.</p>
            </div>
          </Show>
        </div>

        <div class="min-h-0 flex-1 overflow-y-auto surface-workspace px-2">
          <Show
            when={ctrl.detail()}
            fallback={
              <div class="flex h-full min-h-48 flex-col items-center justify-center gap-1 text-muted">
                <span class="i-mdi-text-box-search-outline size-8 opacity-60" aria-hidden="true" />
                <p class="text-meta">Select an observation to inspect it.</p>
              </div>
            }
          >
            {(obs) => (
              <Suspense>
                <LazyMemoryDetail
                  obs={obs()}
                  detailLoading={ctrl.detailLoading()}
                  timeline={ctrl.timeline()}
                  timelineGap={ctrl.timelineGap()}
                  timelineFallback={ctrl.timelineFallback()}
                  totalCount={ctrl.totalCount()}
                  sessionCount={ctrl.sessionCount()}
                  deleteConfirm={ctrl.deleteConfirm()}
                  writeBusy={ctrl.writeBusy()}
                  writeError={ctrl.writeError()}
                  onClose={ctrl.closeDetail}
                  onEdit={() => {
                    props.onOpenChangeCreateModal(false);
                    ctrl.setEditing(obs());
                  }}
                  onDeleteRequest={() => ctrl.setDeleteConfirm(obs().id)}
                  onDeleteCancel={() => ctrl.setDeleteConfirm(null)}
                  onDeleteConfirm={() => void ctrl.handleDelete(obs().id)}
                  onSelectObservation={ctrl.selectObservation}
                />
              </Suspense>
            )}
          </Show>
        </div>
      </div>

      <p class="h-5 shrink-0 truncate border-t border-card-line px-2 text-code text-muted">
        {ctrl.totalCount()} observations · {ctrl.sessionCount()} sessions
        <Show when={ctrl.searchActive()}>
          {' '}
          · search: {ctrl.loadedCount()} shown
          <Show when={ctrl.listSearching()}> · searching…</Show>
        </Show>
      </p>

      <Show when={props.createModalOpen || ctrl.editing() !== null}>
        <Suspense>
          <LazyMemoryEditorPanel
            open={props.createModalOpen || ctrl.editing() !== null}
            onOpenChange={(open) => {
              if (!open) {
                if (ctrl.editing() !== null) {
                  ctrl.setEditing(null);
                } else {
                  props.onOpenChangeCreateModal(false);
                }
              }
            }}
            onSubmit={ctrl.handleCreate}
            onUpdate={ctrl.handleUpdate}
            editing={ctrl.editing()}
            repoReady={ctrl.editing() !== null ? ctrl.repo() !== '' : undefined}
          />
        </Suspense>
      </Show>
    </div>
  );
}
