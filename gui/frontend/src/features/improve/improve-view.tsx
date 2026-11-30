import { RowButton } from '../../components/ui/row-button';
import { For, Show, type JSX } from 'solid-js';
import { ResizableSplitPane } from '../../components/layout/resizable-split-pane';
import { ActionTipButton, FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { SectionLabel } from '../../components/ui/section-label';
import { cn } from '../../lib/utils';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { ImproveDetailPane } from './improve-detail-pane';
import {
  IMPROVE_FILTERS,
  IMPROVE_STATUS_FILTERS,
  rangeLabel,
  useImproveController,
} from './use-improve-controller';
import { PaneHeader } from '../../components/ui/pane-header';
import { Spinner } from '../../components/ui/spinner';
import { EmptyState } from '../../components/ui/empty-state';

export interface ImproveViewProps {
  readonly boardId?: string;
  readonly repoPath?: string;
}

interface FilterPillProps {
  readonly label: string;
  readonly active: boolean;
  readonly count?: number;
  readonly onSelect: () => void;
}

function FilterPill(props: FilterPillProps): JSX.Element {
  return (
    <FastTip label={`Filter: ${props.label}`}>
      <Button
        variant="outline"
        size="sm"
        onClick={() => props.onSelect()}
        aria-pressed={props.active}
        aria-label={`Filter: ${props.label}`}
        class={cn(
          'inline-flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-pill border px-2.5 text-meta font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-accent',
          props.active
            ? 'border-accent/50 bg-accent-bg text-accent-fg'
            : 'border-line bg-card text-muted hover:text-fg',
        )}
      >
        <span>{props.label}</span>
        <Show when={props.count !== undefined}>
          <span class="tnum">{props.count}</span>
        </Show>
      </Button>
    </FastTip>
  );
}

/**
 * Split-review layout (`/improve`) for async improve suggestions.
 * Left: filterable flat card list. Right: code location + rationale +
 * one-click adopt (root node / Fabrik issue) or optimistic dismiss + undo.
 */
export function ImproveView(props: ImproveViewProps): JSX.Element {
  const ctrl = useImproveController(props);
  const hotkeys = useHotkeyPrefs();
  const toggleWorkbenchLabel = (): string => {
    const kbd = hotkeys.format('workspace.toggleWorkbench', { emptyAsBlank: true });
    return kbd !== '' ? `Toggle Files & Diff Workbench (${kbd})` : 'Toggle Files & Diff Workbench';
  };

  return (
    <div class="flex h-full min-h-0 w-full flex-col bg-base text-fg">
      <PaneHeader divider="subtle">
        <span class="i-mdi-auto-fix size-4 shrink-0 text-muted" aria-hidden="true" />
        <SectionLabel as="h2" class="min-w-0 flex-1 truncate">
          Improve
        </SectionLabel>
        <FastTip label={`${ctrl.statusCounts().open} open`}>
          <Badge variant="neutral" class="tnum hidden sm:inline-flex">
            {ctrl.statusCounts().open} open
          </Badge>
        </FastTip>
        <FastTip label={toggleWorkbenchLabel()}>
          <Button
            variant="outline"
            size="sm"
            onClick={() => ctrl.workbenchStore.toggleForScreen('improve')}
            aria-label={toggleWorkbenchLabel()}
            class={cn(
              'flex h-7 shrink-0 cursor-pointer items-center gap-1 rounded-control border px-2 text-meta font-medium transition-colors',
              ctrl.workbenchStore.prefsForScreen('improve').open
                ? 'border-accent bg-accent-bg text-accent-text'
                : 'border-line bg-panel text-muted hover:text-fg',
            )}
          >
            <span class="i-mdi-dock-right size-3.5" aria-hidden="true" />
            <span>Files & Diff</span>
            <Show when={ctrl.workbenchStore.changedFileCount() > 0}>
              <span class="tnum rounded-pill bg-base px-1 text-code text-muted">
                {ctrl.workbenchStore.changedFileCount() > 99
                  ? '99+'
                  : ctrl.workbenchStore.changedFileCount()}
              </span>
            </Show>
          </Button>
        </FastTip>
        <FastTip label="Scan repository for improve suggestions" disabled={ctrl.scanning()}>
          <Button size="sm" variant="primary" disabled={ctrl.scanning()} onClick={ctrl.handleScan}>
            <Show
              when={ctrl.scanning()}
              fallback={<span class="size-4 i-mdi-magnify" aria-hidden="true" />}
            >
              <Spinner size="md" />
            </Show>
            <span>{ctrl.scanning() ? 'Scanning…' : 'Scan repository'}</span>
          </Button>
        </FastTip>
      </PaneHeader>

      <Show
        when={ctrl.boardId() !== null}
        fallback={
          <EmptyState
            icon="i-mdi-view-dashboard-outline"
            title="No board selected"
            hint="Open a canvas board via Graph first."
            class="flex-1"
          />
        }
      >
        <div class="min-h-0 flex-1">
          <ResizableSplitPane storageKey="improve-split" defaultSizes={[40, 60]} minSize={260}>
            <section
              aria-label="Improve suggestions"
              class="flex h-full min-h-0 flex-col bg-sunken"
            >
              <PaneHeader
                variant="toolbar"
                divider="none"
                class="flex-nowrap gap-1.5 overflow-x-auto px-2"
              >
                <For each={IMPROVE_STATUS_FILTERS}>
                  {(entry) => (
                    <FilterPill
                      label={entry.label}
                      active={ctrl.statusFilter() === entry.id}
                      count={ctrl.statusCountFor(entry.id)}
                      onSelect={() => ctrl.setStatusFilter(entry.id)}
                    />
                  )}
                </For>
              </PaneHeader>
              <PaneHeader
                variant="toolbar"
                divider="none"
                class="flex-nowrap gap-1.5 overflow-x-auto px-2"
              >
                <For each={IMPROVE_FILTERS}>
                  {(entry) => (
                    <FilterPill
                      label={entry.label}
                      active={ctrl.filter() === entry.id}
                      count={
                        entry.id === 'all'
                          ? ctrl.counts().total
                          : (ctrl.counts().byCategory.get(entry.id) ?? 0)
                      }
                      onSelect={() => ctrl.setFilter(entry.id)}
                    />
                  )}
                </For>
              </PaneHeader>
              <PaneHeader variant="toolbar" divider="subtle" class="gap-1.5 px-2">
                <span class="i-mdi-magnify size-4 shrink-0 text-muted" aria-hidden="true" />
                <Input
                  type="text"
                  value={ctrl.search()}
                  onInput={(event) => ctrl.setSearch(event.currentTarget.value)}
                  placeholder="Filter suggestions…"
                  aria-label="Filter suggestions"
                  class="h-8 text-sm"
                />
                <Show when={ctrl.search().trim() !== ''}>
                  <ActionTipButton
                    label="Clear filter"
                    ariaLabel="Clear suggestion filter"
                    onClick={() => ctrl.setSearch('')}
                    class="flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg focus-visible:ring-2 focus-visible:ring-accent"
                  >
                    <span class="i-mdi-close size-4" aria-hidden="true" />
                  </ActionTipButton>
                </Show>
              </PaneHeader>
              <div class="min-h-0 flex-1 overflow-y-auto p-2">
                <Show
                  when={!ctrl.loading()}
                  fallback={<p class="px-1 py-4 text-center text-meta">Loading…</p>}
                >
                  <Show
                    when={ctrl.filtered().length > 0}
                    fallback={
                      <p class="px-1 py-6 text-center text-meta">
                        No suggestions — start a repository scan.
                      </p>
                    }
                  >
                    <ul class="flex flex-col gap-1.5">
                      <For each={ctrl.filtered()}>
                        {(item) => (
                          <li>
                            <RowButton
                              onClick={() => ctrl.setSelectedId(item.id)}
                              aria-pressed={ctrl.selected()?.id === item.id}
                              aria-label={item.title}
                              class={cn(
                                'flex w-full cursor-pointer flex-col gap-1 rounded-card border px-2.5 py-2 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-accent',
                                ctrl.selected()?.id === item.id
                                  ? 'border-accent/50 bg-accent/10'
                                  : 'border-card-line bg-card hover:border-accent/40',
                              )}
                            >
                              <span class="flex items-center gap-1.5">
                                <Badge variant="purple" class="shrink-0 capitalize">
                                  {item.category}
                                </Badge>
                                <TruncateTooltip
                                  title={item.title}
                                  triggerClass="min-w-0 flex-1 truncate text-body-strong text-fg"
                                >
                                  {item.title}
                                </TruncateTooltip>
                              </span>
                              <TruncateTooltip
                                title={rangeLabel(item)}
                                triggerClass="tnum truncate text-code text-muted"
                              >
                                {rangeLabel(item)}
                              </TruncateTooltip>
                            </RowButton>
                          </li>
                        )}
                      </For>
                    </ul>
                  </Show>
                </Show>
              </div>
            </section>

            <ImproveDetailPane
              selected={ctrl.selected()}
              actingId={ctrl.acting()}
              onImport={ctrl.handleImport}
              onDismiss={(item) => void ctrl.handleDismiss(item)}
              onDelete={ctrl.handleDelete}
              onUndoDismiss={(item) => void ctrl.handleUndoDismiss(item)}
            />
          </ResizableSplitPane>
        </div>
      </Show>
    </div>
  );
}
