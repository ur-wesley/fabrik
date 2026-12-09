import { Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { IconButton } from '../../components/ui/icon-button';
import { PaneHeader } from '../../components/ui/pane-header';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { SectionLabel } from '../../components/ui/section-label';
import { TruncateTip } from '../../components/ui/action-tooltip';
import type { createConfirmGatePreset } from '../../lib/decision-machine';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { ChatSidebarToggle } from './chat-sidebar-shell';
import { CHAT_THREAD_LIST_PANE_ID } from './chat-sidebars';
import type { ChatViewFilter } from './chat-thread-list';
import { Spinner } from '../../components/ui/spinner';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface ChatThreadListHeaderProps {
  readonly threadCount: number;
  readonly loading: boolean;
  readonly loadError?: string | null;
  readonly searchQuery: string;
  readonly viewFilter: ChatViewFilter;
  readonly activeCount: number;
  readonly buildsCount: number;
  readonly archivedCount: number;
  readonly clearArchivedGate: ReturnType<typeof createConfirmGatePreset<'clear'>>;
  readonly hasCollapseToggle: boolean;
  readonly onToggleCollapse?: () => void;
  readonly onRefresh: () => void;
  readonly onNewThread: () => void;
  readonly onSearchChange: (query: string) => void;
  readonly onViewFilterChange: (filter: ChatViewFilter) => void;
  readonly onFilterKeyDown: (event: KeyboardEvent) => void;
}

/**
 * Top bar, search filter input, Active/Archived tabs, and Clear Archived gate for ChatThreadList.
 */
export function ChatThreadListHeader(props: ChatThreadListHeaderProps): JSX.Element {
  const perms = useRemotePermissions();
  const showClearArchived = (): boolean =>
    props.viewFilter === 'archived' && props.archivedCount > 0;
  const confirmingClear = (): boolean => props.clearArchivedGate.isArmed('clear');

  return (
    <div class="shrink-0 border-b border-line-subtle">
      <PaneHeader
        divider="none"
        leading={<span class="i-mdi-forum-outline size-4 shrink-0 text-muted" aria-hidden="true" />}
        actions={
          <>
            <IconButton
              icon={props.loading ? undefined : 'i-mdi-refresh'}
              label={props.loading ? 'Refreshing threads…' : 'Refresh threads'}
              disabled={props.loading}
              onClick={() => props.onRefresh()}
            >
              <Show when={props.loading}>
                <Spinner size="sm" />
              </Show>
            </IconButton>
            <IconButton
              icon="i-mdi-plus"
              label="Start new thread"
              disabled={!perms.can(Capability.CapChat)}
              title={perms.deniedTitle(Capability.CapChat)}
              onClick={() => props.onNewThread()}
            />
            <Show when={props.hasCollapseToggle}>
              <ChatSidebarToggle
                collapsed={false}
                side="left"
                paneId={CHAT_THREAD_LIST_PANE_ID}
                expandLabel="Expand thread list"
                collapseLabel="Collapse thread list"
                shortcut={
                  useHotkeyPrefs().format('workspace.toggleChatThreads', { emptyAsBlank: true }) ||
                  undefined
                }
                variant="header"
                onToggle={props.onToggleCollapse}
              />
            </Show>
          </>
        }
      >
        <SectionLabel class="min-w-0 flex-1 truncate">Threads</SectionLabel>
        <span class="shrink-0 text-code text-muted tabular-nums">{props.threadCount}</span>
      </PaneHeader>
      <div class="flex shrink-0 flex-col gap-1.5 px-2.5 pb-2 pt-0.5">
        <div class="relative">
          <span
            class="i-mdi-magnify pointer-events-none absolute left-2 top-1/2 size-3.5 -translate-y-1/2 text-muted"
            aria-hidden="true"
          />
          <FormField
            label="Filter threads"
            for="chat-thread-filter"
            labelClass="sr-only"
            class="contents"
          >
            <Input
              id="chat-thread-filter"
              data-search-input
              type="search"
              value={props.searchQuery}
              aria-label="Filter threads"
              placeholder="Filter threads…"
              onInput={(event) => props.onSearchChange(event.currentTarget.value)}
              onKeyDown={(event) => props.onFilterKeyDown(event)}
              class="h-7 border-line-subtle bg-base/70 pl-7 pr-7 text-body"
            />
          </FormField>
          <Show when={props.searchQuery !== ''}>
            <IconButton
              size="sm"
              icon="i-mdi-close"
              label="Clear filter"
              aria-label="Clear thread filter"
              onClick={() => props.onSearchChange('')}
              class="absolute right-1 top-1/2 -translate-y-1/2"
            />
          </Show>
        </div>
        <div class="flex items-center gap-1.5">
          <SegmentedControl
            size="sm"
            fullWidth
            class="min-w-0"
            aria-label="Thread visibility"
            value={props.viewFilter}
            onChange={(next) => {
              if (next === 'active' || next === 'builds' || next === 'archived') {
                props.onViewFilterChange(next);
              }
            }}
            options={[
              {
                value: 'active',
                label: (
                  <span class="inline-flex items-center gap-1.5">
                    <span>All</span>
                    <span class="text-code text-muted tabular-nums">{props.activeCount}</span>
                  </span>
                ),
              },
              {
                value: 'builds',
                label: (
                  <span class="inline-flex items-center gap-1.5">
                    <span>Builds</span>
                    <span class="text-code text-muted tabular-nums">{props.buildsCount}</span>
                  </span>
                ),
              },
              {
                value: 'archived',
                label: (
                  <span class="inline-flex items-center gap-1.5">
                    <span>Archived</span>
                    <span class="text-code text-muted tabular-nums">{props.archivedCount}</span>
                  </span>
                ),
              },
            ]}
          />
          <Show when={showClearArchived()}>
            <Show
              when={!confirmingClear()}
              fallback={
                <Button
                  variant="danger"
                  size="sm"
                  aria-label="Confirm clear archived threads"
                  onClick={() => props.clearArchivedGate.trigger('clear')}
                  onBlur={() => props.clearArchivedGate.disarm()}
                  onKeyDown={(event) => {
                    if (event.key === 'Escape') {
                      event.preventDefault();
                      props.clearArchivedGate.disarm();
                    }
                  }}
                >
                  Confirm
                </Button>
              }
            >
              <IconButton
                icon="i-mdi-trash-can-outline"
                label="Clear all archived threads"
                onClick={() => props.clearArchivedGate.arm('clear')}
                class="size-auto h-control-md gap-1 px-2"
              >
                <span class="text-meta">Clear</span>
              </IconButton>
            </Show>
          </Show>
        </div>
        <Show when={(props.loadError ?? null) !== null}>
          <p class="min-w-0 truncate text-meta text-danger" role="alert">
            <TruncateTip title={props.loadError ?? ''} triggerClass="block truncate">
              {props.loadError ?? ''}
            </TruncateTip>
          </p>
        </Show>
      </div>
    </div>
  );
}
