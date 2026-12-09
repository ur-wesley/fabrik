import { SortableKeyboardPlugin } from '@dnd-kit/dom/sortable';
import { useDroppable } from '@dnd-kit/solid';
import { useSortable } from '@dnd-kit/solid/sortable';
import { createSignal, For, onCleanup, onMount, Show, splitProps, type JSX } from 'solid-js';
import {
  createPointerDropBinder,
  FABRIK_NATIVE_DRAG_EVENT,
  isExternalIntakeDrag,
  parseNativeDragHoverEvent,
  resolveAccentClasses,
} from '../../lib/launcher';
import { cn } from '../../lib/utils';
import type { QuickReachGroup, QuickReachGroupMode, QuickReachItem } from '../../types/quick-reach';
import { Button } from '../ui/button';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../ui/dropdown-menu';
import { RowButton } from '../ui/row-button';
import {
  QUICK_REACH_GROUP_COLLISION_PRIORITY,
  QUICK_REACH_SORT_TRANSITION,
  toGroupDndId,
  toSectionDndId,
} from './quick-reach-dnd';
import type { QuickReachGroupListProps, QuickReachSection } from './quick-reach-group-list';
import { QuickReachMiniItemButton } from './quick-reach-mini-button';
import { QuickReachRow } from './quick-reach-row';

export interface SectionCommonProps {
  readonly section: QuickReachSection;
  readonly groups: readonly QuickReachGroup[];
  readonly groupMode: QuickReachGroupMode;
  readonly repoPath: string | null;
  readonly activeProjectKey: string;
  readonly activeProjectLabel: string;
  readonly manualSortable: boolean;
  readonly pendingDropGroupId?: string | null;
  readonly pendingCopyDirItemId?: string | null;
  readonly isClickSuppressed?: () => boolean;
  readonly runningStackIds?: ReadonlySet<string>;
  readonly canCopyQuickReachItem?: (draggedId: string) => boolean;
  readonly onToggleGroupCollapsed: (groupId: string) => void;
  readonly onAddItemToGroup: (groupId: string) => void;
  readonly onCustomizeGroup: (group: QuickReachGroup) => void;
  readonly onDeleteGroup: (groupId: string) => void;
  readonly onLaunchItem: QuickReachGroupListProps['onLaunchItem'];
  readonly onCustomizeItem: (item: QuickReachItem) => void;
  readonly onTogglePinRail: (item: QuickReachItem) => void;
  readonly onToggleScope: (item: QuickReachItem) => void;
  readonly onMoveToGroup: (item: QuickReachItem, groupId: string) => void;
  readonly onMoveItemStep: (item: QuickReachItem, delta: -1 | 1) => void;
  readonly onDeleteItem: (item: QuickReachItem) => void;
  readonly onDropFilesToDir?: (targetDirItem: QuickReachItem, sources: readonly string[]) => void;
  readonly onDropItemToDir?: (draggedId: string, targetDirItem: QuickReachItem) => void;
  readonly onPointerDrop?: (sources: readonly string[], targetGroupId: string) => void;
  readonly onOSDrop: (event: DragEvent, targetGroupId: string) => void;
}

function SectionBody(
  props: SectionCommonProps & {
    readonly sectionRef: (el: HTMLDivElement) => void;
    readonly headerRef?: (el: HTMLDivElement) => void;
    readonly isGhost: boolean;
    readonly isDragging: boolean;
  },
): JSX.Element {
  const [local] = splitProps(props, [
    'section',
    'groups',
    'groupMode',
    'repoPath',
    'activeProjectKey',
    'activeProjectLabel',
    'manualSortable',
    'pendingDropGroupId',
    'pendingCopyDirItemId',
    'isClickSuppressed',
    'runningStackIds',
    'canCopyQuickReachItem',
    'onToggleGroupCollapsed',
    'onAddItemToGroup',
    'onCustomizeGroup',
    'onDeleteGroup',
    'onLaunchItem',
    'onCustomizeItem',
    'onTogglePinRail',
    'onToggleScope',
    'onMoveToGroup',
    'onMoveItemStep',
    'onDeleteItem',
    'onDropFilesToDir',
    'onDropItemToDir',
    'onPointerDrop',
    'onOSDrop',
    'sectionRef',
    'headerRef',
    'isGhost',
    'isDragging',
  ]);
  const [externalHover, setExternalHover] = createSignal(false);

  const isCustom = (): boolean => local.section.customGroup !== null;
  const handleNativeHover = (ev: Event): void => {
    const detail = parseNativeDragHoverEvent(ev);
    if (isCustom() && detail?.zone === 'quick-reach' && detail.groupId === local.section.id) {
      setExternalHover(true);
    } else {
      setExternalHover(false);
    }
  };
  onMount(() => {
    window.addEventListener(FABRIK_NATIVE_DRAG_EVENT, handleNativeHover);
    onCleanup(() => window.removeEventListener(FABRIK_NATIVE_DRAG_EVENT, handleNativeHover));
  });
  const bindGroupPointerDrop = createPointerDropBinder((detail) => {
    if (isCustom() && local.section.id !== '') {
      local.onPointerDrop?.(detail.sources, local.section.id);
    }
  });
  const accent = (): ReturnType<typeof resolveAccentClasses> =>
    resolveAccentClasses(local.section.color);
  const isDropHighlighted = (): boolean =>
    (isCustom() && local.section.id !== '' && externalHover()) ||
    (local.pendingDropGroupId !== undefined &&
      local.pendingDropGroupId !== null &&
      local.pendingDropGroupId === local.section.id);

  return (
    <div
      ref={(el) => {
        local.sectionRef(el);
        bindGroupPointerDrop(el);
      }}
      data-quick-reach-group={isCustom() ? local.section.id : undefined}
      data-dragging={local.isDragging ? 'true' : undefined}
      data-ghost={local.isGhost ? 'true' : undefined}
      data-drop-target={isDropHighlighted() ? 'true' : undefined}
      data-file-drop-target={isCustom() ? 'true' : undefined}
      data-drop-zone={isCustom() ? 'quick-reach' : undefined}
      data-group-id={isCustom() ? local.section.id : undefined}
      data-drop-label={isCustom() ? local.section.name : undefined}
      onDragOver={(e) => {
        if (isCustom() && isExternalIntakeDrag(e.dataTransfer)) {
          e.preventDefault();
          if (e.dataTransfer !== null) {
            e.dataTransfer.dropEffect = 'copy';
          }
          if (local.section.id !== '') {
            setExternalHover(true);
          }
        }
      }}
      onDragLeave={(e) => {
        const rel = e.relatedTarget;
        if (!(rel instanceof Node) || !e.currentTarget.contains(rel)) {
          setExternalHover(false);
        }
      }}
      onDrop={(e) => {
        setExternalHover(false);
        local.onOSDrop(e, isCustom() ? local.section.id : '');
      }}
      class={cn(
        'flex flex-col gap-1 rounded-card transition-colors',
        local.isGhost ? 'border border-dashed border-accent/60 bg-accent/10 opacity-50' : '',
        !local.isGhost && isDropHighlighted() ? 'bg-accent-bg/15 ring-1 ring-accent/70' : '',
      )}
    >
      <Show when={local.section.name !== ''}>
        <div
          ref={local.headerRef}
          tabIndex={isCustom() && local.manualSortable ? 0 : undefined}
          class={cn(
            'group/grp flex items-center gap-1 px-1 select-none',
            isCustom() && local.manualSortable && !local.isGhost
              ? 'cursor-grab active:cursor-grabbing'
              : '',
          )}
        >
          <Show when={isCustom() && local.manualSortable}>
            <span
              class="i-mdi-drag-vertical size-3.5 shrink-0 text-muted/40 transition-colors group-hover/grp:text-muted"
              aria-hidden="true"
            />
          </Show>
          <RowButton
            data-dnd-allow-drag={isCustom() && local.manualSortable ? 'true' : undefined}
            onClick={() => {
              if (local.isClickSuppressed?.() === true) {
                return;
              }
              if (local.section.customGroup !== null) {
                local.onToggleGroupCollapsed(local.section.customGroup.id);
              }
            }}
            class="min-w-0 flex-1 gap-1.5 py-0.5 text-label hover:text-fg"
          >
            <Show when={isCustom()}>
              <span
                class={cn(
                  'size-3.5 shrink-0',
                  local.section.collapsed ? 'i-mdi-chevron-right' : 'i-mdi-chevron-down',
                )}
                aria-hidden="true"
              />
            </Show>
            <span
              class={cn(local.section.icon || 'i-mdi-folder-outline', 'size-3.5 shrink-0')}
              aria-hidden="true"
            />
            <Show when={local.section.color !== 'default'}>
              <span class={cn('size-1.5 shrink-0 rounded-pill', accent().dotClass)} />
            </Show>
            <span class="truncate">{local.section.name}</span>
            <span class="tnum text-muted">({local.section.items.length})</span>
          </RowButton>
          <Show when={local.section.customGroup}>
            {(grp) => (
              <div data-dnd-ignore="true" onPointerDown={(e) => e.stopPropagation()}>
                <DropdownMenuRoot>
                  <DropdownMenuTrigger
                    as={Button}
                    variant="ghost"
                    size="icon"
                    aria-label={`Group options for ${grp().name}`}
                    class="size-5"
                  >
                    <span class="i-mdi-dots-horizontal size-3.5" aria-hidden="true" />
                  </DropdownMenuTrigger>
                  <DropdownMenuContent>
                    <DropdownMenuItem
                      iconClass="i-mdi-plus"
                      onSelect={() => local.onAddItemToGroup(grp().id)}
                    >
                      Add Item Here…
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      iconClass="i-mdi-tune"
                      onSelect={() => local.onCustomizeGroup(grp())}
                    >
                      Customize Group…
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      variant="destructive"
                      iconClass="i-mdi-trash-can-outline"
                      onSelect={() => local.onDeleteGroup(grp().id)}
                    >
                      Delete Group
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenuRoot>
              </div>
            )}
          </Show>
        </div>
      </Show>

      <Show
        when={!local.section.collapsed}
        fallback={
          <Show when={local.section.items.length > 0}>
            <div
              data-testid={`quick-reach-group-minimized-${local.section.id}`}
              class="flex flex-wrap items-center gap-1 px-1 pb-0.5"
            >
              <For each={local.section.items.map((it) => it.id)}>
                {(itemId) => {
                  const item = (): QuickReachItem | undefined =>
                    local.section.items.find((it) => it.id === itemId);
                  return (
                    <Show when={item()}>
                      {(it) => (
                        <QuickReachMiniItemButton
                          item={it()}
                          repoPath={local.repoPath}
                          running={
                            it().stack_id !== '' &&
                            local.runningStackIds?.has(it().stack_id) === true
                          }
                          canCopyQuickReachItem={local.canCopyQuickReachItem}
                          onLaunch={(target) => local.onLaunchItem(target)}
                          onDropFilesToDir={local.onDropFilesToDir}
                          onDropItemToDir={local.onDropItemToDir}
                        />
                      )}
                    </Show>
                  );
                }}
              </For>
            </div>
          </Show>
        }
      >
        <ul class="flex flex-col gap-1">
          <For each={local.section.items.map((it) => it.id)}>
            {(itemId, index) => {
              const item = (): QuickReachItem | undefined =>
                local.section.items.find((it) => it.id === itemId);
              return (
                <Show when={item()}>
                  {(it) => (
                    <QuickReachRow
                      item={it()}
                      index={index()}
                      sectionId={local.section.id}
                      groupMode={local.groupMode}
                      groups={local.groups}
                      repoPath={local.repoPath}
                      activeProjectKey={local.activeProjectKey}
                      activeProjectLabel={local.activeProjectLabel}
                      manualSortable={local.manualSortable}
                      pendingCopyTarget={local.pendingCopyDirItemId === itemId}
                      isClickSuppressed={local.isClickSuppressed}
                      canCopyQuickReachItem={local.canCopyQuickReachItem}
                      onLaunch={local.onLaunchItem}
                      onCustomize={local.onCustomizeItem}
                      onTogglePinRail={local.onTogglePinRail}
                      onToggleScope={local.onToggleScope}
                      onMoveToGroup={local.onMoveToGroup}
                      onMoveStep={local.onMoveItemStep}
                      onDelete={local.onDeleteItem}
                      onDropFilesToDir={local.onDropFilesToDir}
                      onDropItemToDir={local.onDropItemToDir}
                    />
                  )}
                </Show>
              );
            }}
          </For>
        </ul>
      </Show>
    </div>
  );
}

export function SortableCustomGroupSection(
  props: SectionCommonProps & { readonly customGroupIndex: number },
): JSX.Element {
  const [local, others] = splitProps(props, ['customGroupIndex']);
  const sortable = useSortable({
    get id() {
      return toGroupDndId(others.section.id);
    },
    get index() {
      return local.customGroupIndex;
    },
    group: 'quick-reach-groups',
    type: 'group',
    accept: ['group', 'item'],
    collisionPriority: QUICK_REACH_GROUP_COLLISION_PRIORITY,
    get disabled() {
      return !others.manualSortable;
    },
    plugins: [SortableKeyboardPlugin],
    transition: QUICK_REACH_SORT_TRANSITION,
    get data() {
      return {
        kind: 'group',
        groupId: others.section.id,
        index: local.customGroupIndex,
      };
    },
  });

  const isGhost = (): boolean => sortable.isDragging() || sortable.isDropping();

  return (
    <SectionBody
      {...others}
      sectionRef={sortable.ref}
      headerRef={sortable.handleRef}
      isGhost={isGhost()}
      isDragging={sortable.isDragging()}
    />
  );
}

export function DroppableStaticSection(props: SectionCommonProps): JSX.Element {
  const droppable = useDroppable({
    get id() {
      return toSectionDndId(props.section.id);
    },
    type: 'section',
    accept: 'item',
    collisionPriority: QUICK_REACH_GROUP_COLLISION_PRIORITY,
    get disabled() {
      return !props.manualSortable || props.groupMode !== 'custom';
    },
    get data() {
      return {
        kind: 'section',
        groupId: props.section.id,
      };
    },
  });

  return <SectionBody {...props} sectionRef={droppable.ref} isGhost={false} isDragging={false} />;
}
