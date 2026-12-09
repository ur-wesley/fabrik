import { DragDropProvider } from '@dnd-kit/solid';
import {
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  onMount,
  Show,
  splitProps,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { createPointerDropBinder, launchQuickReachTarget } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { GlassSurface } from '../ui/glass-surface';
import {
  FABRIK_FOCUS_QUICK_REACH,
  filterByScope,
  normalizeProjectKey,
  sortQuickReachItems,
  useQuickReachStore,
} from '../../stores/quick-reach-store';
import type {
  QuickReachGroup,
  QuickReachItem,
  QuickReachStack,
  QuickReachStackAction,
} from '../../types/quick-reach';
import { WorkspaceLauncherDialog } from '../workspace-launcher/workspace-launcher-dialog';
import { QuickReachControls } from './quick-reach-controls';
import { QuickReachCopyConflictDialog } from './quick-reach-copy-conflict-dialog';
import {
  QuickReachCustomizeDialog,
  type CustomizeDialogTarget,
} from './quick-reach-customize-dialog';
import { QuickReachDragOverlay } from './quick-reach-drag-overlay';
import { QuickReachGroupList, type QuickReachSection } from './quick-reach-group-list';
import { buildQuickReachSections } from './quick-reach-dnd';
import { QuickReachMinimizedBar } from './quick-reach-minimized-bar';
import { QuickReachStacksTab } from './quick-reach-stacks-tab';
import { isCopyableQuickReachKind } from './use-quick-reach-dir-drop';
import { createQuickReachDnd } from './use-quick-reach-dnd';
import { createExternalDropZone } from './use-quick-reach-drop-zone';

export interface QuickReachPanelProps {
  readonly repoPath?: string | null;
  readonly activeProjectLabel?: string | null;
  readonly collapsed?: boolean;
  readonly showConflictDialog?: boolean;
  readonly onToggleCollapse?: () => void;
  readonly onOpenInTerminal?: (opts: {
    readonly title: string;
    readonly command?: string;
    readonly cwd: string;
  }) => void;
  readonly onOpenInViewer?: (fileRef: string) => void;
}

export function QuickReachPanel(props: QuickReachPanelProps): JSX.Element {
  const [local] = splitProps(props, [
    'repoPath',
    'activeProjectLabel',
    'collapsed',
    'showConflictDialog',
    'onToggleCollapse',
    'onOpenInTerminal',
    'onOpenInViewer',
  ]);
  const store = useQuickReachStore();

  const [query, setQuery] = createSignal('');
  const [customizeTarget, setCustomizeTarget] = createSignal<CustomizeDialogTarget | null>(null);
  const [launcherOpen, setLauncherOpen] = createSignal(false);
  const [launcherStackId, setLauncherStackId] = createSignal('');
  const [launcherTab, setLauncherTab] = createSignal<'stacks' | 'logs'>('stacks');
  const [launcherActionId, setLauncherActionId] = createSignal('');
  const [scrollContainerEl, setScrollContainerEl] = createSignal<HTMLDivElement | undefined>(
    undefined,
  );
  const dnd = createQuickReachDnd({
    store,
    scrollContainerEl,
    repoPath: () => local.repoPath ?? null,
  });
  let searchInputRef: HTMLInputElement | undefined;
  const focusSearchInput = (): void => {
    searchInputRef?.focus();
  };

  onMount(() => {
    void store.actions.ensureLoaded();
    window.addEventListener(FABRIK_FOCUS_QUICK_REACH, focusSearchInput);
    onCleanup(() => window.removeEventListener(FABRIK_FOCUS_QUICK_REACH, focusSearchInput));
  });

  createEffect(() => {
    store.actions.setActiveRepoPath(local.repoPath ?? null);
    setQuery('');
  });

  const activeRepoKey = (): string => normalizeProjectKey(local.repoPath);
  const projectLabel = (): string => local.activeProjectLabel ?? 'Project';
  const prefs = () => store.state.prefs();

  const activeItems = (): readonly QuickReachItem[] => dnd.previewItems() ?? store.state.items();
  const activeGroups = (): readonly QuickReachGroup[] =>
    dnd.previewGroups() ?? store.state.groups();

  const scopedUnfilteredItems = createMemo(() => {
    const filtered = filterByScope(activeItems(), activeRepoKey(), prefs().scope_filter);
    return sortQuickReachItems(filtered, prefs().sort_mode);
  });

  const scopedItems = createMemo(() => {
    const base = scopedUnfilteredItems();
    const q = query().trim().toLowerCase();
    if (q === '') {
      return base;
    }
    return base.filter(
      (it) =>
        it.label.toLowerCase().includes(q) ||
        it.target.toLowerCase().includes(q) ||
        it.kind.toLowerCase().includes(q),
    );
  });

  const scopedGroups = createMemo(() =>
    filterByScope(activeGroups(), activeRepoKey(), prefs().scope_filter).toSorted(
      (a, b) => a.sort_order - b.sort_order,
    ),
  );

  const scopedUnfilteredStacks = createMemo(() =>
    filterByScope(store.state.stacks(), activeRepoKey(), prefs().scope_filter).toSorted(
      (a, b) => a.sort_order - b.sort_order,
    ),
  );

  const scopedStacks = createMemo(() => {
    const base = scopedUnfilteredStacks();
    const q = query().trim().toLowerCase();
    if (q === '') {
      return base;
    }
    return base.filter(
      (s) => s.name.toLowerCase().includes(q) || s.description.toLowerCase().includes(q),
    );
  });

  const runningStackIds = createMemo(
    () => new Set(store.state.running().map((proc) => proc.stack_id)),
  );

  const groupedSections = createMemo((): readonly QuickReachSection[] =>
    buildQuickReachSections({
      groupMode: prefs().group_mode,
      items: scopedItems(),
      groups: scopedGroups(),
    }),
  );

  const itemCountsByGroup = createMemo((): ReadonlyMap<string, number> => {
    const map = new Map<string, number>();
    for (const sec of groupedSections()) {
      if (sec.customGroup !== null) {
        map.set(sec.id, sec.items.length);
      }
    }
    return map;
  });

  const handleLaunchItem = (
    item: QuickReachItem,
    actionOverride?: 'default' | 'open' | 'editor' | 'reveal' | 'terminal' | 'viewer',
  ): void => {
    void launchQuickReachTarget(
      item,
      {
        repoPath: local.repoPath ?? null,
        onOpenInTerminal: local.onOpenInTerminal,
        onOpenInViewer: local.onOpenInViewer,
        onUsed: (id) => store.actions.markItemUsed(id),
      },
      actionOverride,
    );
  };

  const ingestDroppedPaths = (
    droppedPaths: readonly string[],
    opts: { readonly groupId: string; readonly pinToRail: boolean },
  ): void => {
    if (droppedPaths.length === 0) {
      return;
    }
    if (prefs().panel_tab !== 'shortcuts') {
      store.actions.setPanelTab('shortcuts');
    }
    const projectKey = prefs().scope_filter === 'project' ? activeRepoKey() : '';
    void store.actions
      .addPaths(droppedPaths, {
        groupId: opts.groupId,
        projectKey,
        pinnedToRail: opts.pinToRail,
      })
      .then((n) => {
        if (n > 0) {
          toast.success(`Added ${n} shortcut${n === 1 ? '' : 's'} to Quick Reach`);
        } else if (droppedPaths.length > 0) {
          toast.info('Already in Quick Reach');
        }
      });
  };

  const dropZone = createExternalDropZone({
    zone: 'quick-reach',
    matchPayload: (p) => !p.pin_to_rail,
    onIngestPaths: ingestDroppedPaths,
  });

  const handleOSDrop = (event: DragEvent, targetGroupId = ''): void => {
    dropZone.handleDrop(event, targetGroupId, false);
  };

  const bindPanelPointerDrop = createPointerDropBinder((detail) => {
    dropZone.clearDragActive();
    ingestDroppedPaths(detail.sources, { groupId: '', pinToRail: false });
  });

  const canCopyQuickReachItem = (draggedId: string): boolean => {
    const it = store.state.items().find((entry) => entry.id === draggedId);
    return it !== undefined && isCopyableQuickReachKind(it.kind);
  };

  const handleDropFilesToDir = (dirItem: QuickReachItem, sources: readonly string[]): void => {
    dropZone.clearDragActive();
    void store.actions.copyToDirItem(dirItem.id, sources, local.repoPath ?? null);
  };

  const handleDropItemToDir = (draggedId: string, dirItem: QuickReachItem): void => {
    dropZone.clearDragActive();
    const src = store.state.items().find((entry) => entry.id === draggedId);
    if (src !== undefined && src.target.trim() !== '') {
      void store.actions.copyToDirItem(dirItem.id, [src.target], local.repoPath ?? null);
    }
  };

  const handleMoveItemStep = (item: QuickReachItem, delta: -1 | 1): void => {
    const list = scopedItems();
    const idx = list.findIndex((it) => it.id === item.id);
    const nextIdx = idx + delta;
    if (idx < 0 || nextIdx < 0 || nextIdx >= list.length) {
      return;
    }
    const copy = [...list];
    const [moved] = copy.splice(idx, 1);
    if (moved === undefined) {
      return;
    }
    copy.splice(nextIdx, 0, moved);
    void store.actions.reorderItems(
      copy.map((it, i) => ({ id: it.id, group_id: it.group_id, sort_order: i })),
    );
  };

  const openStackManager = (
    stack?: QuickReachStack,
    opts?: { readonly tab?: 'stacks' | 'logs'; readonly actionId?: string },
  ): void => {
    setLauncherStackId(stack?.id ?? '');
    setLauncherTab(opts?.tab ?? 'stacks');
    setLauncherActionId(opts?.actionId ?? '');
    setLauncherOpen(true);
  };

  const actionsForStack = (stackId: string): QuickReachStackAction[] =>
    store.state
      .actions()
      .filter((a) => a.stack_id === stackId)
      .toSorted((a, b) => a.sort_order - b.sort_order);

  const runningForStack = (stackId: string) =>
    store.state.running().filter((r) => r.stack_id === stackId);

  const countBadge = (): number =>
    prefs().panel_tab === 'stacks' ? scopedStacks().length : scopedItems().length;

  const hoveredGroupName = (): string => {
    const hoveredId = dropZone.hoveredGroupId();
    if (hoveredId === '') {
      return '';
    }
    const match =
      scopedGroups().find((g) => g.id === hoveredId) ??
      activeGroups().find((g) => g.id === hoveredId);
    return match?.name ?? '';
  };

  const dropBannerText = (): string => {
    const groupName = hoveredGroupName();
    if (groupName !== '') {
      return `Drop to add to ${groupName}`;
    }
    return 'Drop binaries, files, folders, or URLs to add';
  };

  return (
    <section
      ref={bindPanelPointerDrop}
      aria-label="Quick Reach"
      data-file-drop-target="true"
      data-drop-zone="quick-reach"
      data-group-id=""
      onDragEnter={dropZone.handleDragEnter}
      onDragOver={dropZone.handleDragOver}
      onDragLeave={dropZone.handleDragLeave}
      onDrop={(e) => handleOSDrop(e, '')}
      class={cn(
        'flex min-h-0 flex-1 flex-col overflow-hidden bg-sunken transition-colors',
        dropZone.dragActive() ? 'bg-accent-bg/15 ring-2 ring-inset ring-accent/70' : '',
      )}
    >
      <QuickReachControls
        countBadge={countBadge()}
        runningCount={store.state.running().length}
        collapsed={local.collapsed ?? false}
        panelTab={prefs().panel_tab}
        sortMode={prefs().sort_mode}
        groupMode={prefs().group_mode}
        scopeFilter={prefs().scope_filter}
        activeRepoKey={activeRepoKey()}
        projectLabel={projectLabel()}
        query={query()}
        onQueryInput={setQuery}
        onSearchRef={(el) => {
          searchInputRef = el;
        }}
        onPickPaths={(mode) =>
          void store.actions.pickAndAddPaths(mode, {
            projectKey: prefs().scope_filter === 'project' ? activeRepoKey() : '',
            initialDir: local.repoPath ?? '',
          })
        }
        onAddItem={(defaultKind) => setCustomizeTarget({ mode: 'item', defaultKind })}
        onNewGroup={() => setCustomizeTarget({ mode: 'group' })}
        onOpenStackManager={() => openStackManager()}
        onOpenBundle={() => setCustomizeTarget({ mode: 'bundle' })}
        onSetSortMode={(mode) => store.actions.setSortMode(mode)}
        onSetGroupMode={(mode) => store.actions.setGroupMode(mode)}
        onSetPanelTab={(tab) => store.actions.setPanelTab(tab)}
        onSetScopeFilter={(scope) => store.actions.setScopeFilter(scope)}
        onToggleCollapse={local.onToggleCollapse}
      />

      <Show when={(local.collapsed ?? false) && dropZone.dragActive()}>
        <GlassSurface class="pointer-events-none mx-2 mt-2 flex items-center justify-center gap-1.5 border-dashed border-accent px-2.5 py-1.5 text-body font-medium text-accent-text">
          <span class="i-mdi-tray-arrow-down size-4 shrink-0" aria-hidden="true" />
          <span>{dropBannerText()}</span>
        </GlassSurface>
      </Show>

      <Show
        when={!local.collapsed}
        fallback={
          <QuickReachMinimizedBar
            panelTab={prefs().panel_tab}
            items={scopedUnfilteredItems()}
            stacks={scopedUnfilteredStacks()}
            repoPath={local.repoPath ?? null}
            runningStackIds={runningStackIds()}
            actionsForStack={actionsForStack}
            runningCountForStack={(stackId) => runningForStack(stackId).length}
            canCopyQuickReachItem={canCopyQuickReachItem}
            onLaunchItem={(it) => handleLaunchItem(it)}
            onDropFilesToDir={handleDropFilesToDir}
            onDropItemToDir={handleDropItemToDir}
            onLaunchStack={(s) => void store.actions.launchStack(s.id, local.repoPath ?? null)}
            onStopStack={(s) => void store.actions.stopStack(s.id)}
          />
        }
      >
        <div ref={setScrollContainerEl} class="relative min-h-0 flex-1 overflow-y-auto p-2">
          <Show when={dropZone.dragActive()}>
            <GlassSurface class="pointer-events-none absolute inset-x-2 top-2 z-20 flex items-center justify-center gap-1.5 border-dashed border-accent px-2.5 py-1.5 text-body font-medium text-accent-text">
              <span class="i-mdi-tray-arrow-down size-4 shrink-0" aria-hidden="true" />
              <span>{dropBannerText()}</span>
            </GlassSurface>
          </Show>
          <Show
            when={prefs().panel_tab === 'shortcuts'}
            fallback={
              <QuickReachStacksTab
                stacks={scopedStacks()}
                actionsForStack={actionsForStack}
                runningForStack={runningForStack}
                activeProjectKey={activeRepoKey()}
                activeProjectLabel={projectLabel()}
                repoPath={local.repoPath ?? null}
                onLaunchStack={(s) => void store.actions.launchStack(s.id, local.repoPath ?? null)}
                onStopStack={(s) => void store.actions.stopStack(s.id)}
                onStopProcess={(pid) => void store.actions.stopProcess(pid)}
                onLaunchStep={(s, ac) =>
                  void store.actions.launchStackAction(s.id, ac.id, local.repoPath ?? null)
                }
                onInspectStepLogs={(s, ac) => openStackManager(s, { tab: 'logs', actionId: ac.id })}
                onPinToShortcuts={(s) =>
                  void store.actions.pinStackToShortcuts(s).then((it) => {
                    if (it !== null) {
                      toast.success(`Pinned ${s.name} to Shortcuts & Rail`);
                    }
                  })
                }
                onToggleScope={(s) =>
                  void store.actions.upsertStack({
                    ...s,
                    project_key: s.project_key.trim() === '' ? activeRepoKey() : '',
                  })
                }
                onOpenManager={(s) => openStackManager(s)}
                onDuplicateStack={(s) => void store.actions.duplicateStack(s.id)}
                onDeleteStack={(s) => void store.actions.deleteStack(s.id)}
              />
            }
          >
            <Show
              when={scopedItems().length > 0}
              fallback={
                <div class="flex flex-col items-center gap-2 px-2 py-6 text-center text-meta">
                  <span class="i-mdi-drag-variant size-5" aria-hidden="true" />
                  <p>Drop files, binaries, folders, or URLs here — or click + to add.</p>
                </div>
              }
            >
              <DragDropProvider
                sensors={dnd.sensors}
                modifiers={dnd.modifiers}
                plugins={dnd.plugins}
                onDragStart={dnd.onDragStart}
                onDragMove={dnd.onDragMove}
                onDragOver={dnd.onDragOver}
                onDragEnd={dnd.onDragEnd}
              >
                <QuickReachGroupList
                  sections={groupedSections()}
                  groups={scopedGroups()}
                  groupMode={prefs().group_mode}
                  repoPath={local.repoPath ?? null}
                  activeProjectKey={activeRepoKey()}
                  activeProjectLabel={projectLabel()}
                  manualSortable={prefs().sort_mode === 'manual'}
                  pendingDropGroupId={dnd.pendingCollapsedGroupId()}
                  pendingCopyDirItemId={dnd.pendingCopyDirItemId()}
                  isClickSuppressed={dnd.isClickSuppressed}
                  runningStackIds={runningStackIds()}
                  canCopyQuickReachItem={canCopyQuickReachItem}
                  onToggleGroupCollapsed={(gId) => store.actions.toggleGroupCollapsed(gId)}
                  onAddItemToGroup={(gId) =>
                    setCustomizeTarget({ mode: 'item', defaultGroupId: gId })
                  }
                  onCustomizeGroup={(grp: QuickReachGroup) =>
                    setCustomizeTarget({ mode: 'group', group: grp })
                  }
                  onDeleteGroup={(gId) => void store.actions.deleteGroup(gId)}
                  onLaunchItem={handleLaunchItem}
                  onCustomizeItem={(it) => setCustomizeTarget({ mode: 'item', item: it })}
                  onTogglePinRail={(it) =>
                    void store.actions.upsertItem({ ...it, pinned_to_rail: !it.pinned_to_rail })
                  }
                  onToggleScope={(it) =>
                    void store.actions.upsertItem({
                      ...it,
                      project_key: it.project_key.trim() === '' ? activeRepoKey() : '',
                    })
                  }
                  onMoveToGroup={(it, gId) =>
                    void store.actions.upsertItem({ ...it, group_id: gId })
                  }
                  onMoveItemStep={handleMoveItemStep}
                  onDeleteItem={(it) => void store.actions.deleteItem(it.id)}
                  onDropFilesToDir={handleDropFilesToDir}
                  onDropItemToDir={handleDropItemToDir}
                  onPointerDrop={(sources, gId) =>
                    ingestDroppedPaths(sources, { groupId: gId, pinToRail: false })
                  }
                  onOSDrop={handleOSDrop}
                />
                <QuickReachDragOverlay
                  items={scopedItems()}
                  groups={scopedGroups()}
                  itemCountsByGroup={itemCountsByGroup()}
                  repoPath={local.repoPath ?? null}
                  activeProjectLabel={projectLabel()}
                />
              </DragDropProvider>
              <div class="mt-2 flex items-center justify-center gap-1.5 rounded-card border border-dashed border-line-subtle px-2 py-2 text-center text-meta">
                <span class="i-mdi-tray-arrow-down size-4 shrink-0" aria-hidden="true" />
                <span>Drop binaries, files, folders, or URLs</span>
              </div>
            </Show>
          </Show>
        </div>
      </Show>

      <QuickReachCustomizeDialog
        target={customizeTarget()}
        activeProjectKey={activeRepoKey()}
        activeProjectLabel={projectLabel()}
        onClose={() => setCustomizeTarget(null)}
      />

      <WorkspaceLauncherDialog
        open={launcherOpen()}
        initialStackId={launcherStackId()}
        initialTab={launcherTab()}
        initialActionId={launcherActionId()}
        activeProjectKey={activeRepoKey()}
        activeProjectLabel={projectLabel()}
        repoPath={local.repoPath ?? null}
        onClose={() => setLauncherOpen(false)}
      />

      <Show when={local.showConflictDialog !== false}>
        <QuickReachCopyConflictDialog
          conflict={store.state.pendingCopyConflict()}
          onResolve={(decision) => void store.actions.resolvePendingCopyConflict(decision)}
        />
      </Show>
    </section>
  );
}
