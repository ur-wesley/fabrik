/* oxlint-disable eslint/max-lines -- Thread list owns the Active fleet group, pinned/project/Home sections and hover preview in one lifecycle. */
import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { Portal } from 'solid-js/web';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { TruncateTip } from '../../components/ui/action-tooltip';
import { createConfirmGatePreset } from '../../lib/decision-machine';
import { chatActivityFor } from '../../stores/chat-activity';
import { useChatActivityStore } from '../../stores/chat-activity-store';
import { useNotificationCenter } from '../../stores/notification-center-store';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { ChatSidebar } from './chat-sidebar-shell';
import { CHAT_THREAD_LIST_PANE_ID } from './chat-sidebars';
import { ChatThreadHoverCard } from './chat-thread-hover-card';
import { ChatThreadListHeader } from './chat-thread-list-header';
import { ChatThreadRow } from './chat-thread-row';
import {
  buildNestedThreadRows,
  filterItemsByRootIds,
  partitionNestedSections,
  rootThreadItems,
  threadAncestorIds,
  type NestedThreadGroup,
  type NestedThreadRow,
} from './chat-thread-tree';
import { chatSessionTitle, sessionBuildStatus, type ChatThreadItem } from './chats-types';
import type { ChatViewFilter } from './chats-types';
import type { SessionDiffStat } from '../../types/canvas';
import { useThreadHoverPreview } from './use-thread-hover-preview';
import { EmptyState } from '../../components/ui/empty-state';
import { SkeletonList } from '../../components/ui/skeleton';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export type { ChatViewFilter };

export interface ChatThreadListProps {
  readonly threads: readonly ChatThreadItem[];
  readonly pinnedIds: readonly string[];
  readonly onTogglePin: (sessionId: string) => void;
  readonly nowMs: number;
  readonly selectedSessionId: string | null;
  readonly loading: boolean;
  readonly loadError?: string | null;
  readonly collapsed?: boolean;
  readonly onToggleCollapse?: () => void;
  readonly archivedCount: number;
  readonly activeCount: number;
  readonly buildsCount: number;
  readonly diffStatsBySessionId?: Readonly<Record<string, SessionDiffStat>>;
  readonly viewFilter: ChatViewFilter;
  readonly onViewFilterChange: (filter: ChatViewFilter) => void;
  readonly searchQuery: string;
  readonly onSearchChange: (query: string) => void;
  readonly onArchive: (sessionId: string, archived: boolean) => void;
  readonly onDelete: (sessionId: string) => void;
  readonly onRename: (sessionId: string, title: string) => void | Promise<void>;
  readonly onMoveToProject?: (sessionId: string) => void;
  readonly onStop?: (sessionId: string) => void;
  readonly onClearArchived: () => void;
  readonly onSelect: (boardId: string, sessionId: string) => void;
  readonly onNewThread: () => void;
  readonly onNewHomeThread: () => void;
  readonly onRefresh: () => void;
  readonly onOpenInGraph?: (boardId: string, thoughtId: string) => void;
}

interface GroupedThreadRows {
  readonly group: NestedThreadGroup;
  readonly rows: readonly NestedThreadRow[];
}

function indexOfSelected(threads: readonly ChatThreadItem[], selectedId: string | null): number {
  if (selectedId === null) {
    return -1;
  }
  for (let i = 0; i < threads.length; i += 1) {
    if (threads[i]?.session.id === selectedId) {
      return i;
    }
  }
  return -1;
}

function stepThread(
  threads: readonly ChatThreadItem[],
  selectedId: string | null,
  delta: number,
): ChatThreadItem | null {
  if (threads.length === 0) {
    return null;
  }
  const current = indexOfSelected(threads, selectedId);
  if (current === -1) {
    return threads[delta > 0 ? 0 : threads.length - 1] ?? null;
  }
  return threads[(current + delta + threads.length) % threads.length] ?? null;
}

const HOME_PREVIEW_COUNT = 3;

/**
 * Home (no-project) threads shown under the project threads: a short preview by default,
 * everything while searching or expanded. The selected thread always stays visible.
 */
export function visibleHomeThreads(
  items: readonly ChatThreadItem[],
  opts: {
    readonly expanded: boolean;
    readonly searching: boolean;
    readonly selectedSessionId: string | null;
  },
): readonly ChatThreadItem[] {
  const roots = rootThreadItems(items);
  if (opts.expanded || opts.searching || roots.length <= HOME_PREVIEW_COUNT) {
    return items;
  }
  const visibleRootIds = new Set(roots.slice(0, HOME_PREVIEW_COUNT).map((root) => root.session.id));
  if (
    opts.selectedSessionId !== null &&
    items.some((item) => item.session.id === opts.selectedSessionId)
  ) {
    const ancestors = threadAncestorIds(items, opts.selectedSessionId);
    const rootId = ancestors[0] ?? opts.selectedSessionId;
    visibleRootIds.add(rootId);
  }
  return filterItemsByRootIds(items, visibleRootIds);
}

function emptyTitle(searchQuery: string, viewFilter: ChatViewFilter): string {
  if (searchQuery !== '') {
    return 'No threads matching filter';
  }
  if (viewFilter === 'archived') {
    return 'No archived threads';
  }
  if (viewFilter === 'builds') {
    return 'No build threads yet';
  }
  return 'No active threads — start a new thread above';
}

function homeEmptyTitle(searchQuery: string, viewFilter: ChatViewFilter): string {
  return searchQuery !== '' || viewFilter === 'archived'
    ? 'No matching Home chats'
    : 'No Home chats yet';
}

function projectEmptyTitle(searchQuery: string, viewFilter: ChatViewFilter): string {
  if (searchQuery !== '') {
    return 'No matching project threads';
  }
  if (viewFilter === 'archived') {
    return 'No archived project threads';
  }
  if (viewFilter === 'builds') {
    return 'No build threads in this project yet';
  }
  return 'No project threads yet';
}

export function ChatThreadList(props: ChatThreadListProps): JSX.Element {
  const perms = useRemotePermissions();
  const notificationCenter = useNotificationCenter();
  const [local] = splitProps(props, [
    'threads',
    'pinnedIds',
    'onTogglePin',
    'nowMs',
    'selectedSessionId',
    'loading',
    'loadError',
    'collapsed',
    'onToggleCollapse',
    'archivedCount',
    'activeCount',
    'buildsCount',
    'diffStatsBySessionId',
    'viewFilter',
    'onViewFilterChange',
    'searchQuery',
    'onSearchChange',
    'onArchive',
    'onDelete',
    'onRename',
    'onMoveToProject',
    'onStop',
    'onClearArchived',
    'onSelect',
    'onNewThread',
    'onNewHomeThread',
    'onRefresh',
    'onOpenInGraph',
  ]);

  const deleteThreadGate = createConfirmGatePreset({
    id: 'chat-thread-delete',
    timeoutMs: 3000,
    onConfirm: (sessionId: string) => local.onDelete(sessionId),
  });
  const clearArchivedGate = createConfirmGatePreset<'clear'>({
    id: 'chat-thread-clear-archived',
    timeoutMs: 3000,
    onConfirm: () => local.onClearArchived(),
  });
  const pendingDeleteId = (): string | null => deleteThreadGate.armedKey();
  const [renamingId, setRenamingId] = createSignal<string | null>(null);
  const [renameDraft, setRenameDraft] = createSignal('');
  const hover = useThreadHoverPreview(() => local.threads);
  const { activity } = useChatActivityStore();

  const pinnedSet = createMemo<ReadonlySet<string>>(() => new Set(local.pinnedIds));
  const isAttentionThread = (item: ChatThreadItem): boolean => {
    const live = chatActivityFor(activity(), item.session.id);
    if (live === 'working' || live === 'input') {
      return true;
    }
    if (sessionBuildStatus(item.session) === 'needs_input') {
      return true;
    }
    return notificationCenter.sessionAttention(item.session.id) === 'inputRequired';
  };
  const sections = createMemo(() =>
    partitionNestedSections(local.threads, {
      viewFilter: local.viewFilter,
      pinnedIds: pinnedSet(),
      isAttentionThread,
    }),
  );
  const activeItems = createMemo<readonly ChatThreadItem[]>(() => sections().activeItems);
  const pinnedItems = createMemo<readonly ChatThreadItem[]>(() => sections().pinnedItems);
  const groups = createMemo<readonly NestedThreadGroup[]>(() => sections().groups);
  const homeItems = createMemo<readonly ChatThreadItem[]>(() => sections().homeItems);
  const nonHomeItems = createMemo<readonly ChatThreadItem[]>(() => sections().nonHomeItems);
  const [collapsedParents, setCollapsedParents] = createSignal<ReadonlySet<string>>(
    new Set<string>(),
  );
  const [homeExpanded, setHomeExpanded] = createSignal(false);
  const visibleHomeItems = createMemo<readonly ChatThreadItem[]>(() =>
    visibleHomeThreads(homeItems(), {
      expanded: homeExpanded(),
      searching: local.searchQuery !== '',
      selectedSessionId: local.selectedSessionId,
    }),
  );
  const homeRootCount = createMemo<number>(() => rootThreadItems(homeItems()).length);
  const visibleHomeRootCount = createMemo<number>(() => rootThreadItems(visibleHomeItems()).length);
  const hiddenHomeCount = createMemo<number>(() => homeRootCount() - visibleHomeRootCount());
  const projectTitle = createMemo<string>(() => nonHomeItems()[0]?.projectTitle ?? 'Project');

  const toggleChildren = (sessionId: string): void => {
    setCollapsedParents((prev) => {
      const next = new Set(prev);
      if (next.has(sessionId)) {
        next.delete(sessionId);
      } else {
        next.add(sessionId);
      }
      return next;
    });
  };

  createEffect(() => {
    const selectedId = local.selectedSessionId;
    if (selectedId === null) {
      return;
    }
    const ancestorIds = threadAncestorIds(local.threads, selectedId);
    if (ancestorIds.length === 0) {
      return;
    }
    setCollapsedParents((prev) => {
      if (!ancestorIds.some((id) => prev.has(id))) {
        return prev;
      }
      const next = new Set(prev);
      for (const id of ancestorIds) {
        next.delete(id);
      }
      return next;
    });
  });

  const activeRows = createMemo<readonly NestedThreadRow[]>(() =>
    buildNestedThreadRows(activeItems(), collapsedParents()),
  );
  const pinnedRows = createMemo<readonly NestedThreadRow[]>(() =>
    buildNestedThreadRows(pinnedItems(), collapsedParents()),
  );
  const groupedRows = createMemo<readonly GroupedThreadRows[]>(() =>
    groups().map((group) => ({
      group,
      rows: buildNestedThreadRows(group.items, collapsedParents()),
    })),
  );
  const homeRows = createMemo<readonly NestedThreadRow[]>(() =>
    buildNestedThreadRows(visibleHomeItems(), collapsedParents()),
  );
  // Keyboard order matches the rendered visible tree order: active, pinned, board groups, then Home.
  const displayOrder = createMemo<readonly ChatThreadItem[]>(() => [
    ...activeRows().map((row) => row.item),
    ...pinnedRows().map((row) => row.item),
    ...groupedRows().flatMap((entry) => entry.rows.map((row) => row.item)),
    ...homeRows().map((row) => row.item),
  ]);

  const startRename = (item: ChatThreadItem): void => {
    deleteThreadGate.disarm();
    setRenamingId(item.session.id);
    setRenameDraft(chatSessionTitle(item));
  };

  const cancelRename = (): void => {
    setRenamingId(null);
    setRenameDraft('');
  };

  const commitRename = (sessionId: string): void => {
    const title = renameDraft().trim();
    setRenamingId(null);
    setRenameDraft('');
    if (title !== '') {
      void local.onRename(sessionId, title);
    }
  };

  const renderThreadRow = (row: NestedThreadRow): JSX.Element => {
    const item = row.item;
    return (
      <ChatThreadRow
        item={item}
        nestDepth={row.depth}
        isSubagent={row.isSubagent}
        childCount={row.childCount}
        childrenExpanded={!collapsedParents().has(item.session.id)}
        onToggleChildren={toggleChildren}
        activity={activity()}
        active={local.selectedSessionId === item.session.id}
        pinned={pinnedSet().has(item.session.id)}
        confirmingDelete={pendingDeleteId() === item.session.id}
        editing={renamingId() === item.session.id}
        renameDraft={renameDraft()}
        nowMs={local.nowMs}
        canStop={local.onStop !== undefined}
        diffStat={local.diffStatsBySessionId?.[item.session.id]}
        onArmHover={hover.armHoverPreview}
        onDismissHover={hover.dismissHoverPreview}
        onSelect={local.onSelect}
        onOpenInGraph={local.onOpenInGraph}
        onMoveToProject={local.onMoveToProject}
        onStop={local.onStop}
        onTogglePin={local.onTogglePin}
        onStartRename={startRename}
        onRenameDraftChange={setRenameDraft}
        onCommitRename={commitRename}
        onCancelRename={cancelRename}
        onArchive={local.onArchive}
        onArmDelete={(id) => deleteThreadGate.arm(id)}
        onClearDelete={() => deleteThreadGate.disarm()}
        onConfirmDelete={local.onDelete}
      />
    );
  };

  const selectStep = (delta: number): void => {
    const next = stepThread(displayOrder(), local.selectedSessionId, delta);
    if (next !== null) {
      deleteThreadGate.disarm();
      local.onSelect(next.boardId, next.session.id);
    }
  };

  const handleNavKeyDown = (event: KeyboardEvent): void => {
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      selectStep(1);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      selectStep(-1);
    }
  };

  return (
    <ChatSidebar
      side="left"
      collapsed={local.collapsed === true}
      onToggle={local.onToggleCollapse}
      paneId={CHAT_THREAD_LIST_PANE_ID}
      expandLabel="Expand thread list"
      collapseLabel="Collapse thread list"
      shortcut={
        useHotkeyPrefs().format('workspace.toggleChatThreads', { emptyAsBlank: true }) || undefined
      }
      railIcon="i-mdi-forum-outline"
      railActions={
        <IconButton
          icon="i-mdi-plus"
          label="Start new thread"
          disabled={!perms.can(Capability.CapChat)}
          title={perms.deniedTitle(Capability.CapChat)}
          onClick={() => local.onNewThread()}
          class="size-8"
        />
      }
    >
      <ChatThreadListHeader
        threadCount={local.threads.length}
        loading={local.loading}
        loadError={local.loadError}
        searchQuery={local.searchQuery}
        viewFilter={local.viewFilter}
        activeCount={local.activeCount}
        buildsCount={local.buildsCount}
        archivedCount={local.archivedCount}
        clearArchivedGate={clearArchivedGate}
        hasCollapseToggle={local.onToggleCollapse !== undefined}
        onToggleCollapse={local.onToggleCollapse}
        onRefresh={local.onRefresh}
        onNewThread={local.onNewThread}
        onSearchChange={local.onSearchChange}
        onViewFilterChange={local.onViewFilterChange}
        onFilterKeyDown={handleNavKeyDown}
      />
      <div
        class="min-h-0 flex-1 overflow-y-auto p-2"
        onKeyDown={(event) => handleNavKeyDown(event)}
      >
        <Show
          when={!local.loading}
          fallback={<SkeletonList count={3} variant="row" label="Loading threads" />}
        >
          <div class="flex flex-col gap-3">
            <Show when={activeItems().length > 0}>
              <section aria-label="Active" class="flex flex-col gap-0.5">
                <p class="flex items-center gap-1.5 truncate px-2 pb-0.5 pt-1 text-meta">
                  <span
                    class="size-1.5 shrink-0 animate-pulse rounded-pill bg-success"
                    aria-hidden="true"
                  />
                  <span>Active</span>
                  <span class="text-code tabular-nums">{activeItems().length}</span>
                </p>
                <ul aria-label="Active threads" class="flex flex-col gap-0.5">
                  <For each={activeRows()}>{(row) => renderThreadRow(row)}</For>
                </ul>
              </section>
            </Show>
            <Show
              when={local.threads.length > 0}
              fallback={
                <div class="rounded-card border border-card-line bg-card px-3 py-6 text-center">
                  <EmptyState
                    class="p-0"
                    icon="i-mdi-forum-outline"
                    title={emptyTitle(local.searchQuery, local.viewFilter)}
                  />
                  <Show when={local.searchQuery !== ''}>
                    <p class="mt-1 min-w-0 truncate text-meta">
                      <TruncateTip
                        title={`No threads matching "${local.searchQuery}"`}
                        triggerClass="block truncate"
                      >
                        {`No threads matching "${local.searchQuery}"`}
                      </TruncateTip>
                    </p>
                    <Button
                      variant="outline"
                      size="sm"
                      class="mt-2"
                      onClick={() => local.onSearchChange('')}
                    >
                      Clear filter
                    </Button>
                  </Show>
                </div>
              }
            >
              <section aria-label={projectTitle()} class="flex flex-col gap-0.5">
                <div class="flex min-w-0 items-center gap-1 pb-0.5 pl-2 pr-1 pt-1 text-meta">
                  <span class="i-mdi-folder-outline size-3 shrink-0" aria-hidden="true" />
                  <span class="min-w-0 flex-1 truncate">{projectTitle()}</span>
                  <span class="font-mono tabular-nums">{nonHomeItems().length}</span>
                  <IconButton
                    size="sm"
                    icon="i-mdi-plus"
                    label="New project thread"
                    disabled={!perms.can(Capability.CapChat)}
                    title={perms.deniedTitle(Capability.CapChat)}
                    onClick={() => local.onNewThread()}
                  />
                </div>
                <Show
                  when={nonHomeItems().length > 0}
                  fallback={
                    <p class="px-2 py-1 text-meta text-muted">
                      {projectEmptyTitle(local.searchQuery, local.viewFilter)}
                    </p>
                  }
                >
                  <Show when={pinnedItems().length > 0}>
                    <section aria-label="Pinned threads" class="flex flex-col gap-0.5">
                      <p class="flex items-center gap-1 truncate px-2 pb-0.5 pt-1 text-meta">
                        <span class="i-mdi-pin size-3 shrink-0" aria-hidden="true" />
                        <span>Pinned</span>
                        <span class="font-mono tabular-nums">{pinnedItems().length}</span>
                      </p>
                      <ul aria-label="Pinned threads" class="flex flex-col gap-0.5">
                        <For each={pinnedRows()}>{(row) => renderThreadRow(row)}</For>
                      </ul>
                    </section>
                  </Show>
                  <For each={groupedRows()}>
                    {(entry) => (
                      <section aria-label={entry.group.boardTitle} class="flex flex-col gap-0.5">
                        <Show when={groupedRows().length > 1}>
                          <p class="min-w-0 px-2 pb-0.5 pt-1 text-meta">
                            <TruncateTip
                              title={`${entry.group.boardTitle} · ${entry.group.projectTitle}`}
                              triggerClass="block truncate"
                            >
                              <>
                                <span>{entry.group.boardTitle}</span>
                                <span aria-hidden="true"> · </span>
                                <span>{entry.group.projectTitle}</span>
                              </>
                            </TruncateTip>
                          </p>
                        </Show>
                        <ul aria-label="Chat threads" class="flex flex-col gap-0.5">
                          <For each={entry.rows}>{(row) => renderThreadRow(row)}</For>
                        </ul>
                      </section>
                    )}
                  </For>
                </Show>
              </section>
            </Show>
            <section aria-label="Home" class="flex flex-col gap-0.5 border-t border-line pt-2">
              <div class="flex min-w-0 items-center gap-1 pb-0.5 pl-2 pr-1 pt-1 text-meta">
                <span class="i-mdi-home-outline size-3 shrink-0" aria-hidden="true" />
                <span class="min-w-0 flex-1 truncate">Home</span>
                <span class="font-mono tabular-nums">{homeItems().length}</span>
                <IconButton
                  size="sm"
                  icon="i-mdi-plus"
                  label="New Home chat"
                  onClick={() => local.onNewHomeThread()}
                />
              </div>
              <Show
                when={homeItems().length > 0}
                fallback={
                  <p class="px-2 py-1 text-meta text-muted">
                    {homeEmptyTitle(local.searchQuery, local.viewFilter)}
                  </p>
                }
              >
                <ul aria-label="Home chats" class="flex flex-col gap-0.5">
                  <For each={homeRows()}>{(row) => renderThreadRow(row)}</For>
                </ul>
                <Show when={homeRootCount() > HOME_PREVIEW_COUNT && local.searchQuery === ''}>
                  <Button
                    variant="ghost"
                    size="sm"
                    class="h-7 justify-start px-2 text-meta text-muted"
                    onClick={() => setHomeExpanded((prev) => !prev)}
                  >
                    {hiddenHomeCount() > 0 ? `Show ${hiddenHomeCount()} more` : 'Show less'}
                  </Button>
                </Show>
              </Show>
            </section>
          </div>
        </Show>
      </div>
      <Show when={hover.hoveredId() !== renamingId() ? hover.hoveredItem() : undefined}>
        {(item) => (
          <Portal>
            <ChatThreadHoverCard
              item={item()}
              activity={activity()}
              pinned={pinnedSet().has(item().session.id)}
              nowMs={local.nowMs}
              flipLeft={hover.hoverFlipLeft()}
              raiseAbove={hover.hoverRaiseAbove()}
              style={hover.hoverCardStyle()}
            />
          </Portal>
        )}
      </Show>
    </ChatSidebar>
  );
}
