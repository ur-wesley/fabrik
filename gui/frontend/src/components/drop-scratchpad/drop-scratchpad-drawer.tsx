import { EmptyState } from '../ui/empty-state';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { REMOTE_DROP_MESSAGE } from '../../lib/local-only';
import {
  createEffect,
  createMemo,
  createSignal,
  For,
  onCleanup,
  onMount,
  Show,
  splitProps,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { createConfirmGatePreset } from '../../lib/decision-machine';
import { createPointerDropBinder, subscribeWailsFilesDropped } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import {
  FABRIK_FOCUS_QUICK_REACH,
  filterByScope,
  normalizeProjectKey,
  sortQuickReachItems,
  useQuickReachStore,
} from '../../stores/quick-reach-store';
import type { DropItem } from '../../types/drop';
import type { QuickReachItem, QuickReachStack } from '../../types/quick-reach';
import { ResizableSplitPane } from '../layout/resizable-split-pane';
import { Sidebar } from '../layout/sidebar';
import { QuickReachCollapsedRail } from '../quick-reach/quick-reach-collapsed-rail';
import { QuickReachCopyConflictDialog } from '../quick-reach/quick-reach-copy-conflict-dialog';
import { QuickReachPanel } from '../quick-reach/quick-reach-panel';
import { FastTip } from '../ui/action-tooltip';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { Textarea } from '../ui/textarea';
import { DropCard } from './drop-card';
import { DropScratchpadFooter } from './drop-scratchpad-footer';
import { DropScratchpadHeader } from './drop-scratchpad-header';
import {
  handleCardDragStart,
  handleCopy,
  handleDragOver,
  readDroppedEntries,
  unsortedCount,
  type DropScratchpadDrawerProps,
} from './drop-scratchpad-helpers';

export {
  FABRIK_DROP_MIME,
  readDroppedEntries,
  type DropScratchpadDrawerProps,
} from './drop-scratchpad-helpers';

/**
 * Global brain-dump side panel. Collapsible 280px rail with quick capture,
 * OS drag-and-drop intake, canvas-draggable cards, AI triage and
 * optimistic delete with Undo toast. Flat scroll rows — glass only in
 * overlay mode (`GlassSurface` inside `Sidebar`).
 */
export function DropScratchpadDrawer(props: DropScratchpadDrawerProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'items',
    'open',
    'overlay',
    'isSorting',
    'class',
    'activeProjectId',
    'activeProjectLabel',
    'projectLabels',
    'repoPath',
    'onOpenInTerminal',
    'onOpenInViewer',
    'onOpenChange',
    'onCreate',
    'onUpdate',
    'onDelete',
    'onRestore',
    'onAutoSort',
    'onDropItems',
    'onSelectDrop',
    'onPromoteToRoot',
    'onClearAll',
  ]);

  const [draft, setDraft] = createSignal('');
  const [query, setQuery] = createSignal('');
  const [editingId, setEditingId] = createSignal<string | null>(null);
  const [scopeToProject, setScopeToProject] = createSignal(false);
  const [pinned, setPinned] = createSignal(true);
  const [narrowViewport, setNarrowViewport] = createSignal(false);
  const quickReach = useQuickReachStore();

  onMount(() => {
    void quickReach.actions.ensureLoaded();
    const onFocusQuickReach = (): void => {
      if (!isOpen()) {
        local.onOpenChange?.(true);
      }
      if (quickReach.state.prefs().quick_reach_collapsed) {
        quickReach.actions.setQuickReachCollapsed(false);
      }
    };
    window.addEventListener(FABRIK_FOCUS_QUICK_REACH, onFocusQuickReach);
    const unsubDrop = subscribeWailsFilesDropped('drop-scratchpad', (payload) => {
      if (!isLocalEnv()) {
        toast.message(REMOTE_DROP_MESSAGE);
        return;
      }
      const bodies = payload.files.map((f) => `@${f}`);
      if (bodies.length > 0) {
        local.onDropItems?.(bodies, 'os-drop', effectiveScopeId());
      }
    });
    onCleanup(() => {
      window.removeEventListener(FABRIK_FOCUS_QUICK_REACH, onFocusQuickReach);
      unsubDrop();
    });
  });

  const clearGate = createConfirmGatePreset<'all'>({
    id: 'drop-scratchpad:clear',
    timeoutMs: 3000,
    onConfirm: () => {
      setQuery('');
      local.onClearAll?.();
    },
  });

  createEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
      return;
    }
    const mq = window.matchMedia('(max-width: 1023px)');
    setNarrowViewport(mq.matches);
    const onChange = (event: MediaQueryListEvent): void => {
      setNarrowViewport(event.matches);
    };
    mq.addEventListener('change', onChange);
    onCleanup(() => mq.removeEventListener('change', onChange));
  });

  createEffect(() => {
    const id = local.activeProjectId ?? '';
    if (id !== '') {
      setScopeToProject(true);
    }
    setQuery('');
    setEditingId(null);
    clearGate.disarm();
  });

  const isOpen = (): boolean => local.open ?? true;
  const useOverlay = (): boolean => local.overlay ?? (!pinned() || narrowViewport());
  const activeId = (): string => local.activeProjectId ?? '';

  const effectiveScopeId = (): string => (scopeToProject() && activeId() !== '' ? activeId() : '');

  const filteredItems = createMemo(() => {
    const q = query().trim().toLowerCase();
    if (q === '') {
      return local.items;
    }
    return local.items.filter(
      (item) => item.body.toLowerCase().includes(q) || item.kind.toLowerCase().includes(q),
    );
  });

  const submitDraft = (): void => {
    const body = draft().trim();
    if (body === '') {
      return;
    }
    local.onCreate?.(body, effectiveScopeId());
    setDraft('');
  };

  const handleDelete = async (item: DropItem): Promise<void> => {
    let deleted = true;
    try {
      deleted = (await local.onDelete?.(item.id)) !== false;
    } catch {
      deleted = false;
    }
    if (!deleted) {
      toast.error('Failed to delete drop');
      return;
    }
    toast('Drop deleted', {
      description: item.body.length > 80 ? `${item.body.slice(0, 80)}…` : item.body,
      duration: 6000,
      action: { label: 'Undo', onClick: () => local.onRestore?.(item) },
    });
  };

  const handleDrop = (event: DragEvent): void => {
    const dt = event.dataTransfer;
    const textData = dt?.getData('text/plain') ?? '';
    const files = dt?.files !== undefined && dt.files !== null ? Array.from(dt.files) : [];
    const hasWailsPathlessFiles =
      files.length > 0 && files.every((f) => Reflect.get(f, 'path') === undefined);
    if (textData.trim() === '' && hasWailsPathlessFiles) {
      event.preventDefault();
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    const scope = effectiveScopeId();
    void readDroppedEntries(textData, files).then((bodies) => {
      if (bodies.length > 0) {
        local.onDropItems?.(bodies, 'os-drop', scope);
      }
    });
  };

  const bindDropPointerTarget = createPointerDropBinder((detail) => {
    const bodies = detail.sources.map((f) => `@${f}`);
    if (bodies.length > 0) {
      local.onDropItems?.(bodies, 'os-drop', effectiveScopeId());
    }
  });

  const startEdit = (item: DropItem): void => {
    setEditingId(item.id);
  };

  const cancelEdit = (): void => {
    setEditingId(null);
  };

  const saveEdit = (item: DropItem, body: string, kind: string, scopedId: string): void => {
    setEditingId(null);
    local.onUpdate?.(item, body, kind, scopedId);
  };

  const toggleScope = (item: DropItem): void => {
    const next = item.project_id.trim() === '' ? activeId() : '';
    local.onUpdate?.(item, item.body, item.kind, next);
  };

  const handleClear = (): void => {
    if (local.onClearAll === undefined) {
      return;
    }
    clearGate.trigger('all');
  };

  const scopeActive = (): boolean => effectiveScopeId() !== '';
  const scopeDisabled = (): boolean => activeId() === '';

  const dropCollapsed = (): boolean => quickReach.state.prefs().drop_collapsed;
  const quickReachCollapsed = (): boolean => quickReach.state.prefs().quick_reach_collapsed;
  const collapsedSplitIndices = createMemo((): readonly number[] => {
    const out: number[] = [];
    if (dropCollapsed()) {
      out.push(0);
    }
    if (quickReachCollapsed()) {
      out.push(1);
    }
    return out;
  });

  const railItems = createMemo((): readonly QuickReachItem[] => {
    const repoKey = normalizeProjectKey(local.repoPath);
    const scoped = filterByScope(quickReach.state.items(), repoKey, 'all');
    const sorted = sortQuickReachItems(scoped, quickReach.state.prefs().sort_mode);
    const pinnedItems = sorted.filter((it) => it.pinned_to_rail);
    const otherItems = sorted.filter((it) => !it.pinned_to_rail);
    return [...pinnedItems, ...otherItems];
  });

  const railStacks = createMemo((): readonly QuickReachStack[] => {
    const repoKey = normalizeProjectKey(local.repoPath);
    const linkedIds = new Set(
      railItems()
        .map((it) => it.stack_id)
        .filter((id) => id !== ''),
    );
    return filterByScope(quickReach.state.stacks(), repoKey, 'all')
      .filter((stk) => !linkedIds.has(stk.id))
      .toSorted((a, b) => a.sort_order - b.sort_order);
  });

  const hasMinimizedQuickReachElements = createMemo((): boolean => {
    const prefs = quickReach.state.prefs();
    const repoKey = normalizeProjectKey(local.repoPath);
    return (
      filterByScope(quickReach.state.items(), repoKey, prefs.scope_filter).length > 0 ||
      filterByScope(quickReach.state.stacks(), repoKey, prefs.scope_filter).length > 0
    );
  });

  const renderDropSection = (): JSX.Element => (
    <div
      ref={bindDropPointerTarget}
      data-file-drop-target="true"
      data-drop-zone="drop-scratchpad"
      onDragOver={handleDragOver}
      onDrop={handleDrop}
      class="flex min-h-0 flex-1 flex-col overflow-hidden"
    >
      <DropScratchpadHeader
        count={unsortedCount(local.items)}
        showPin={!narrowViewport() && local.overlay === undefined}
        pinned={pinned()}
        dropCollapsed={dropCollapsed()}
        isOpen={isOpen()}
        onTogglePin={() => setPinned((prev) => !prev)}
        onToggleDropCollapsed={() => quickReach.actions.setDropCollapsed(!dropCollapsed())}
        onToggleOpen={() => local.onOpenChange?.(!isOpen())}
      />
      <Show when={isOpen() && !dropCollapsed()}>
        <div class="px-2 pb-2 pt-1">
          <Textarea
            value={draft()}
            onInput={(event) => setDraft(event.currentTarget.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
                event.preventDefault();
                submitDraft();
              }
            }}
            rows={2}
            placeholder="Drop a thought… (Shift+Enter for newline)"
            aria-label="Quick capture drop"
            class="min-h-14 resize-y border-line-subtle bg-base/70 py-1.5"
          />
          <div class="mt-1.5 flex items-center">
            <FastTip
              label={scopeDisabled() ? 'Open a project to optionally scope drops' : ''}
              disabled={scopeDisabled()}
            >
              <Button
                variant={scopeActive() ? 'secondary' : 'ghost'}
                size="sm"
                aria-label="Toggle drop project scope"
                aria-pressed={scopeActive()}
                disabled={scopeDisabled()}
                onClick={() => setScopeToProject((prev) => !prev)}
                class={cn(
                  'h-7 gap-1.5 rounded-pill px-2.5',
                  !scopeActive() && 'bg-fg/5 text-muted hover:text-fg',
                )}
              >
                <span
                  class={cn('size-3.5', scopeActive() ? 'i-mdi-folder-outline' : 'i-mdi-earth')}
                  aria-hidden="true"
                />
                <span>
                  {scopeActive()
                    ? `Scoped: ${local.activeProjectLabel ?? 'Project'}`
                    : 'Global (unscoped)'}
                </span>
              </Button>
            </FastTip>
          </div>
        </div>
        <Show when={local.items.length > 0}>
          <div class="flex items-center gap-1.5 border-b border-line-subtle px-2 pb-2">
            <span class="i-mdi-magnify size-4 shrink-0 text-muted" aria-hidden="true" />
            <Input
              type="text"
              value={query()}
              onInput={(event) => setQuery(event.currentTarget.value)}
              placeholder="Filter drops…"
              aria-label="Filter drops"
              class="h-8 border-line-subtle bg-base/70 text-body"
            />
            <Show when={query().trim() !== ''}>
              <FastTip label="Clear filter">
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Clear drop filter"
                  onClick={() => setQuery('')}
                  class="size-8 shrink-0"
                >
                  <span class="i-mdi-close size-4" aria-hidden="true" />
                </Button>
              </FastTip>
            </Show>
          </div>
        </Show>
        <div class="min-h-0 flex-1 overflow-y-auto p-2">
          <Show
            when={local.items.length > 0}
            fallback={
              <EmptyState
                icon="i-mdi-note-text-outline"
                title="No drops yet"
                hint="Capture a thought or drag text here."
              />
            }
          >
            <Show
              when={filteredItems().length > 0}
              fallback={<EmptyState variant="compact" title="No drops match this filter" />}
            >
              <ul class="flex flex-col gap-1.5">
                <For each={filteredItems()}>
                  {(item) => (
                    <DropCard
                      item={item}
                      editing={editingId() === item.id}
                      activeProjectId={local.activeProjectId}
                      activeProjectLabel={local.activeProjectLabel}
                      projectLabels={local.projectLabels}
                      onToggleScope={toggleScope}
                      onStartEdit={startEdit}
                      onSaveEdit={saveEdit}
                      onCancelEdit={cancelEdit}
                      onSelect={(selected) => local.onSelectDrop?.(selected)}
                      onPromote={(promoted) => local.onPromoteToRoot?.(promoted)}
                      onCopy={handleCopy}
                      onDelete={(drop) => void handleDelete(drop)}
                      onDragStart={handleCardDragStart}
                    />
                  )}
                </For>
              </ul>
            </Show>
          </Show>
        </div>
        <DropScratchpadFooter
          isSorting={local.isSorting === true}
          hasItems={local.items.length > 0}
          hasUnsorted={unsortedCount(local.items) > 0}
          hasClearAll={local.onClearAll !== undefined}
          clearArmed={clearGate.isArmed('all')}
          onAutoSort={() => local.onAutoSort?.()}
          onClearAll={handleClear}
        />
      </Show>
    </div>
  );

  const renderPanelBody = (): JSX.Element => (
    <ResizableSplitPane
      direction="vertical"
      defaultSizes={quickReach.state.prefs().sidebar_split_ratio}
      minSizes={[120, 120]}
      collapsedIndices={collapsedSplitIndices()}
      collapsedSizes={['2.5rem', hasMinimizedQuickReachElements() ? '5rem' : '2.5rem']}
      onSizesChange={(sizes) => quickReach.actions.setSidebarSplitSizes(sizes)}
      class="min-h-0 flex-1"
    >
      {renderDropSection()}
      <QuickReachPanel
        repoPath={local.repoPath}
        activeProjectLabel={local.activeProjectLabel}
        collapsed={quickReachCollapsed()}
        showConflictDialog={false}
        onToggleCollapse={() => quickReach.actions.setQuickReachCollapsed(!quickReachCollapsed())}
        onOpenInTerminal={local.onOpenInTerminal}
        onOpenInViewer={local.onOpenInViewer}
      />
    </ResizableSplitPane>
  );

  const renderCollapsedRail = (): JSX.Element => (
    <div
      class={cn(
        'flex h-full w-11 flex-none flex-col items-center gap-2 bg-base py-2',
        useOverlay() ? 'border-r border-line-subtle' : '',
        local.class,
      )}
      {...others}
    >
      <div
        ref={bindDropPointerTarget}
        data-file-drop-target="true"
        data-drop-zone="drop-scratchpad"
        onDragOver={handleDragOver}
        onDrop={handleDrop}
        class="flex flex-col items-center gap-2 rounded-control p-0.5"
      >
        <FastTip label="Expand drop panel" placement="right">
          <Button
            variant="ghost"
            size="icon"
            aria-label="Expand drop panel"
            onClick={() => local.onOpenChange?.(true)}
            class="size-8"
          >
            <span class="i-mdi-chevron-right size-4" aria-hidden="true" />
          </Button>
        </FastTip>
        <span class="rounded-pill bg-fg/8 px-1.5 py-0.5 text-meta font-medium text-muted tnum">
          {unsortedCount(local.items)}
        </span>
      </div>

      <QuickReachCollapsedRail
        items={railItems()}
        stacks={railStacks()}
        repoPath={local.repoPath ?? null}
        onExpandPanel={() => {
          local.onOpenChange?.(true);
          quickReach.actions.setQuickReachCollapsed(false);
        }}
        onOpenInTerminal={local.onOpenInTerminal}
        onOpenInViewer={local.onOpenInViewer}
      />
    </div>
  );

  // Quick Reach launches local apps and drops land on this machine; a remote environment shows neither.
  return (
    <Show when={isLocalEnv()}>
      <Sidebar
        side="left"
        mode={useOverlay() ? 'overlay' : 'docked'}
        open={isOpen()}
        onOpenChange={local.onOpenChange}
        defaultSize={280}
        railWidth={44}
        modal={useOverlay()}
        closeOnEscape={useOverlay()}
        ariaLabel="Drop scratchpad"
        backdropClass="scrim-blur z-50"
        class={cn(useOverlay() ? 'border-r border-pop-line text-pop-fg' : 'bg-sunken', local.class)}
        rail={renderCollapsedRail()}
        {...others}
      >
        {renderPanelBody()}
      </Sidebar>
      <QuickReachCopyConflictDialog
        conflict={quickReach.state.pendingCopyConflict()}
        onResolve={(decision) => void quickReach.actions.resolvePendingCopyConflict(decision)}
      />
    </Show>
  );
}
