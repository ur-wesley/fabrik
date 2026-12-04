import { type JSX, Show, For, createEffect, createMemo, createSignal } from 'solid-js';
import { createInfiniteScroll } from './memory-infinite-scroll';
import { MemoryObservationTable } from './memory-observation-table';
import { Button } from '../../components/ui/button';
import { api } from '../../lib/api';
import { fetchMemoryPage } from '../../lib/queries';
import type { MemKindCount, Observation } from '../../types/memory';
import { toast } from 'solid-sonner';
import { EmptyState } from '../../components/ui/empty-state';
import { Skeleton } from '../../components/ui/skeleton';

const PAGE = 40;

export interface MemoryListPageMeta {
  readonly total: number;
  readonly sessionCount: number;
  readonly kinds: readonly MemKindCount[];
}

export interface MemoryListProps {
  readonly repo: string;
  readonly project: string;
  readonly kind: string;
  readonly query: string;
  readonly revision: number;
  readonly scrollRoot?: Element | null;
  readonly selectedId: string | null;
  readonly onSelect: (obs: Observation) => void;
  readonly onPageMeta: (meta: MemoryListPageMeta) => void;
  readonly onListState: (state: {
    readonly loadedCount: number;
    readonly searching: boolean;
    readonly initialLoading: boolean;
    readonly observations: readonly Observation[];
  }) => void;
}

function ListSkeleton(): JSX.Element {
  return (
    <div class="divide-y divide-card-line" aria-label="Loading observations">
      <For each={[0, 1, 2]}>
        {() => (
          <div class="grid h-9 grid-cols-6 items-center gap-2 px-2">
            <Skeleton variant="block" class="size-1.5 rounded-pill" />
            <Skeleton variant="line" class="h-2 w-12" />
            <Skeleton variant="line" class="h-2 w-10" />
            <Skeleton variant="line" class="h-2 w-2/3" />
            <Skeleton variant="line" class="h-2 w-10" />
            <Skeleton variant="line" class="h-2 w-5" />
          </div>
        )}
      </For>
    </div>
  );
}

function RowSkeleton(): JSX.Element {
  return (
    <div class="grid h-9 grid-cols-6 items-center gap-2 px-2">
      <Skeleton variant="line" class="col-span-6 h-2" />
    </div>
  );
}

function moveIndex(current: number, delta: number, total: number): number {
  if (total <= 0) {
    return 0;
  }
  if (current < 0) {
    return delta > 0 ? 0 : total - 1;
  }
  return (current + delta + total) % total;
}

export function MemoryList(props: MemoryListProps): JSX.Element {
  const [pages, setLoader, { end, error, retry }] = createInfiniteScroll<
    Observation,
    readonly [string, string, string, string, number]
  >(
    async (page) => {
      if (props.repo === '') {
        return [];
      }
      const q = props.query.trim();
      const kind = props.kind;
      if (q !== '') {
        const res = await api.searchMemory(props.repo, q, {
          project: props.project,
          limit: PAGE,
          offset: page * PAGE,
          kind,
        });
        if (res.isErr()) {
          toast.error('Memory search failed: '.concat(res.error.message));
          throw new Error(res.error.message);
        }
        return [...res.value];
      }
      if (page === 0) {
        try {
          const data = await fetchMemoryPage(props.repo, {
            limit: PAGE,
            offset: 0,
            project: props.project,
            kind,
          });
          props.onPageMeta({
            total: data.total,
            sessionCount: data.session_count,
            kinds: data.kinds,
          });
          return [...data.observations];
        } catch (err: unknown) {
          const message = err instanceof Error ? err.message : String(err);
          toast.error('Memory load failed: '.concat(message));
          throw err instanceof Error ? err : new Error(message);
        }
      }
      const res = await api.listMemory(props.repo, {
        limit: PAGE,
        offset: page * PAGE,
        project: props.project,
        kind,
      });
      if (res.isErr()) {
        toast.error('Memory load failed: '.concat(res.error.message));
        throw new Error(res.error.message);
      }
      return [...res.value.observations];
    },
    {
      source: () => [props.repo, props.project, props.kind, props.query, props.revision] as const,
      root: () => props.scrollRoot ?? null,
    },
  );

  const flatObservations = createMemo(() => pages().flatMap((p) => p.content()));

  const firstPage = createMemo(() => pages()[0]);
  const initialLoading = createMemo(() => {
    if (error() !== null) {
      return false;
    }
    const p = firstPage();
    if (p === undefined) {
      return !end();
    }
    return p.fetching() && p.content().length === 0;
  });

  const trailingLoading = createMemo(() => {
    const ps = pages();
    const last = ps[ps.length - 1];
    if (last === undefined) {
      return false;
    }
    return last.fetching();
  });

  const searching = createMemo(() => props.query.trim().length > 0);

  createEffect(() => {
    const p = firstPage();
    const rows = flatObservations();
    props.onListState({
      loadedCount: rows.length,
      searching: searching() && Boolean(p?.fetching()),
      initialLoading: initialLoading(),
      observations: rows,
    });
  });

  const [focusIndex, setFocusIndex] = createSignal(0);

  createEffect(() => {
    const rows = flatObservations();
    const idx = rows.findIndex((o) => o.id === props.selectedId);
    if (idx >= 0) {
      setFocusIndex(idx);
    }
  });

  const focusRow = (delta: number): void => {
    const rows = flatObservations();
    if (rows.length === 0) {
      return;
    }
    const next = moveIndex(focusIndex(), delta, rows.length);
    setFocusIndex(next);
    const target = rows[next];
    if (target !== undefined) {
      props.onSelect(target);
      const el = document.getElementById('mem-row-'.concat(target.id));
      if (el !== null) {
        el.scrollIntoView({ block: 'nearest' });
      }
    }
  };

  return (
    <>
      <Show when={!initialLoading()} fallback={<ListSkeleton />}>
        <Show when={searching() && trailingLoading()}>
          <p class="border-b border-card-line px-2 py-1 text-meta italic">searching…</p>
        </Show>
        <MemoryObservationTable
          observations={flatObservations()}
          selectedId={props.selectedId}
          onSelect={props.onSelect}
          onMoveHighlight={focusRow}
        />
        <Show when={flatObservations().length === 0 && error() === null}>
          <Show
            when={props.query.trim() !== '' || props.kind !== ''}
            fallback={
              <EmptyState
                icon="i-mdi-brain"
                title="No observations yet"
                hint={
                  'Save one with + Save Observation, or `fabrik mem save --title <t> --body <b> --json`.'
                }
              />
            }
          >
            <EmptyState variant="compact" icon="i-mdi-brain" title="No observations match" />
          </Show>
        </Show>
        <Show when={error()}>
          {(errMsg) => (
            <div class="flex items-center justify-between gap-2 border-t border-card-line px-2 py-2 text-body text-danger">
              <span class="truncate">{errMsg()}</span>
              <Button type="button" size="sm" variant="secondary" onClick={retry}>
                Retry
              </Button>
            </div>
          )}
        </Show>
        <Show when={!end() && !initialLoading()}>
          <div ref={setLoader} class="border-t border-card-line">
            <Show when={trailingLoading()}>
              <RowSkeleton />
            </Show>
          </div>
        </Show>
      </Show>
    </>
  );
}
