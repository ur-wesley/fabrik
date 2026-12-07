/**
 * Next triage list: flat prioritized inbox rows, grouped by source.
 * Zero `backdrop-filter`, max one visual containment level.
 */

import { Button } from '../../components/ui/button';
import { Badge } from '../../components/ui/badge';
import { For, Show, createMemo, createSignal, onMount, onCleanup, type JSX } from 'solid-js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { failureClassVariant } from '../../lib/api';
import { cn } from '../../lib/utils';
import { isEditable } from '../../lib/shortcuts';
import { Input } from '../../components/ui/input';
import { SectionLabel } from '../../components/ui/section-label';
import { Listbox, type ListboxGroup } from '../../components/ui/listbox';
import type { TriageKind, TriageRow, TriageSelection } from './triage-model';
import { EmptyState } from '../../components/ui/empty-state';

export interface TriageListProps {
  readonly rows: readonly TriageRow[];
  readonly selectedId: string | null;
  readonly dismissedCount: number;
  readonly active?: boolean;
  readonly onSelect: (id: string) => void;
  readonly onDismiss: (selection: TriageSelection) => void;
  readonly onResetDismissed: () => void;
}

type SourceFilter = TriageKind | 'all';

const SOURCE_FILTERS: readonly { readonly key: SourceFilter; readonly label: string }[] = [
  { key: 'all', label: 'All' },
  { key: 'outcome', label: 'Outcomes' },
  { key: 'decision', label: 'Decisions' },
  { key: 'alert', label: 'Alerts' },
  { key: 'queue', label: 'Gates' },
  { key: 'issue', label: 'Issues' },
  { key: 'improve', label: 'Improve' },
  { key: 'drop', label: 'Drops' },
];

const KIND_META: Record<TriageKind, { readonly label: string; readonly icon: string }> = {
  outcome: { label: 'Outcomes ready for roll-up', icon: 'i-mdi-call-merge' },
  decision: { label: 'Open Decisions', icon: 'i-mdi-scale-balance' },
  alert: { label: 'Escalations & failed runs', icon: 'i-mdi-alert-decagram-outline' },
  queue: { label: 'Verify / Build Gates', icon: 'i-mdi-check-decagram-outline' },
  issue: { label: 'Ready Fabrik Issues', icon: 'i-mdi-checkbox-marked-outline' },
  improve: { label: 'Improve Suggestions', icon: 'i-mdi-wrench-outline' },
  drop: { label: 'Drop Inbox · unsorted', icon: 'i-mdi-tray-arrow-down' },
};

const KIND_ORDER: readonly TriageKind[] = [
  'outcome',
  'decision',
  'alert',
  'queue',
  'issue',
  'improve',
  'drop',
];

function alertFailureClass(row: TriageRow): string | null {
  if (row.selection.kind !== 'alert') return null;
  const failureClass = row.selection.alert.failure_class.trim();
  return failureClass !== '' ? failureClass : null;
}

function rowIcon(kind: TriageKind): string {
  return KIND_META[kind].icon;
}

function matchesFilter(row: TriageRow, source: SourceFilter, query: string): boolean {
  if (source !== 'all' && row.kind !== source) {
    return false;
  }
  const q = query.trim().toLowerCase();
  if (q === '') {
    return true;
  }
  return row.title.toLowerCase().includes(q) || row.detail.toLowerCase().includes(q);
}

export function TriageList(props: TriageListProps): JSX.Element {
  const [source, setSource] = createSignal<SourceFilter>('all');
  const [query, setQuery] = createSignal('');

  const visible = createMemo(() =>
    props.rows.filter((row) => matchesFilter(row, source(), query())),
  );

  const groups = createMemo((): ListboxGroup<TriageRow, TriageKind>[] =>
    KIND_ORDER.map((kind) => ({
      key: kind,
      label: KIND_META[kind].label,
      options: visible().filter((row) => row.kind === kind),
    })),
  );

  const clearFilter = (): void => {
    setQuery('');
  };

  const moveSelection = (delta: number): void => {
    const list = visible();
    if (list.length === 0) {
      return;
    }
    const current = list.findIndex((row) => row.id === props.selectedId);
    const fallback = delta > 0 ? 0 : list.length - 1;
    const next = current < 0 ? fallback : (current + delta + list.length) % list.length;
    const item = list[next];
    if (item !== undefined) {
      props.onSelect(item.id);
      const el = document.getElementById('triage-row-'.concat(item.id));
      if (el !== null) {
        el.scrollIntoView({ block: 'nearest' });
        // Keep keyboard focus on the selected option when focus is already inside the list.
        if (document.activeElement?.getAttribute('role') === 'option') {
          el.focus({ preventScroll: true });
        }
      }
    }
  };

  const deleteSelected = (): void => {
    const id = props.selectedId;
    if (id === null) {
      return;
    }
    const row = visible().find((r) => r.id === id);
    if (row !== undefined) {
      props.onDismiss(row.selection);
    }
  };

  const handleKey = (event: KeyboardEvent): void => {
    if (props.active === false || event.defaultPrevented) {
      return;
    }
    if (event.ctrlKey || event.metaKey || event.altKey || isEditable(event.target)) {
      return;
    }
    const key = event.key;
    if (key === 'j' || key === 'J' || key === 'ArrowDown') {
      event.preventDefault();
      moveSelection(1);
      return;
    }
    if (key === 'k' || key === 'K' || key === 'ArrowUp') {
      event.preventDefault();
      moveSelection(-1);
      return;
    }
    if (key === 'Delete' || key === 'Backspace') {
      event.preventDefault();
      deleteSelected();
    }
  };

  onMount(() => {
    window.addEventListener('keydown', handleKey);
    onCleanup(() => {
      window.removeEventListener('keydown', handleKey);
    });
  });

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div class="flex shrink-0 flex-wrap items-center gap-1 border-b border-line px-2 py-1.5">
        <div class="flex items-center gap-1" role="group" aria-label="Source filter">
          <For each={SOURCE_FILTERS}>
            {(entry) => (
              <FastTip label={`Filter: ${entry.label}`}>
                <Button
                  variant="outline"
                  size="sm"
                  aria-pressed={source() === entry.key}
                  aria-label={`Filter: ${entry.label}`}
                  onClick={() => setSource(entry.key)}
                  class={cn(
                    'h-6 cursor-pointer rounded-pill border px-2 text-dense transition-colors',
                    source() === entry.key
                      ? 'border-accent bg-accent-bg text-accent-fg'
                      : 'border-line text-muted hover:text-fg',
                  )}
                >
                  {entry.label}
                </Button>
              </FastTip>
            )}
          </For>
        </div>
        <div class="relative ml-auto">
          <span
            class="i-mdi-magnify pointer-events-none absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-muted"
            aria-hidden="true"
          />
          <Input
            value={query()}
            onInput={(event) => setQuery(event.currentTarget.value)}
            placeholder="Filter inbox…"
            aria-label="Filter inbox"
            class="h-6 w-36 pr-7 pl-7 text-body"
          />
          <Show when={query() !== ''}>
            <IconButton
              label="Clear filter"
              aria-label="Clear filter"
              onClick={clearFilter}
              class="absolute top-1/2 right-1 flex size-5 -translate-y-1/2 cursor-pointer items-center justify-center rounded-control text-muted hover:text-fg"
            >
              <span class="i-mdi-close size-3.5" aria-hidden="true" />
            </IconButton>
          </Show>
        </div>
        <Show when={props.dismissedCount > 0}>
          <FastTip label="Show dismissed issues again">
            <Button
              variant="outline"
              size="sm"
              onClick={() => props.onResetDismissed?.()}
              aria-label="Show dismissed issues again"
              class="h-6 cursor-pointer rounded-pill border border-line px-2 text-meta hover:text-fg"
            >
              Reset dismissed ({props.dismissedCount})
            </Button>
          </FastTip>
        </Show>
      </div>
      <Show
        when={visible().length > 0}
        fallback={
          <EmptyState
            icon="i-mdi-inbox-outline"
            title="Inbox empty"
            hint="Nothing awaiting triage."
            class="flex-1"
          />
        }
      >
        <Listbox<TriageRow, TriageKind>
          groups={groups()}
          optionValue={(row) => row.id}
          optionTextValue={(row) => row.title}
          value={props.selectedId}
          onChange={(id) => props.onSelect(id)}
          itemId={(row) => 'triage-row-'.concat(row.id)}
          selectOnFocus
          typeahead={false}
          aria-label="Triage inbox"
          class="flex min-h-0 flex-1 flex-col overflow-y-auto"
          itemClass="w-full items-start gap-2 rounded-none border-b border-l-2 border-line border-l-transparent px-2.5 py-2 text-left hover:bg-raised/60 data-[highlighted]:bg-raised/60 data-[selected]:border-l-accent data-[selected]:bg-accent/10 data-[selected]:font-medium"
          renderGroupHeader={(kind, label) => (
            <div class="sticky top-0 z-[1] flex h-7 shrink-0 items-center gap-1.5 border-b border-line bg-base px-2.5">
              <span class={cn(KIND_META[kind].icon, 'size-3.5 text-muted')} aria-hidden="true" />
              <SectionLabel class="flex-1 truncate">{label}</SectionLabel>
              <span class="text-meta tabular-nums">
                {groups().find((group) => group.key === kind)?.options.length ?? 0}
              </span>
            </div>
          )}
          renderItem={(row) => (
            <>
              <span
                class={cn(rowIcon(row.kind), 'mt-0.5 size-4 shrink-0 text-muted')}
                aria-hidden="true"
              />
              <span class="min-w-0 flex-1">
                <span class="flex min-w-0 items-center gap-1.5">
                  <TruncateTooltip
                    title={row.title}
                    triggerClass="block min-w-0 flex-1 truncate text-body-strong text-fg"
                  >
                    {row.title}
                  </TruncateTooltip>
                  <Show when={alertFailureClass(row)}>
                    {(failureClass) => (
                      <Badge
                        variant={failureClassVariant(failureClass())}
                        class="shrink-0 capitalize"
                      >
                        {failureClass()}
                      </Badge>
                    )}
                  </Show>
                </span>
                <TruncateTooltip
                  title={row.detail}
                  triggerClass="mt-0.5 block truncate text-code text-muted"
                >
                  {row.detail}
                </TruncateTooltip>
              </span>
            </>
          )}
        />
      </Show>
    </div>
  );
}
