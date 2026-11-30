import { createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import { isExternalIntakeDrag, resolveAccentClasses } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import type { QuickReachGroup, QuickReachItem } from '../../types/quick-reach';
import { Button } from '../ui/button';
import { RowButton } from '../ui/row-button';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../ui/dropdown-menu';
import { QUICK_REACH_DRAG_MIME, QuickReachRow } from './quick-reach-row';
import { QuickReachMiniItemButton } from './quick-reach-mini-button';

export const GROUP_DRAG_MIME = 'application/x-fabrik-quickreach-group';

export interface QuickReachSection {
  readonly id: string;
  readonly name: string;
  readonly icon: string;
  readonly color: string;
  readonly collapsed: boolean;
  readonly items: readonly QuickReachItem[];
  readonly customGroup: QuickReachGroup | null;
}

export interface QuickReachGroupListProps {
  readonly sections: readonly QuickReachSection[];
  readonly groups: readonly QuickReachGroup[];
  readonly repoPath: string | null;
  readonly activeProjectKey: string;
  readonly activeProjectLabel: string;
  readonly manualSortable: boolean;
  readonly runningStackIds?: ReadonlySet<string>;
  readonly onToggleGroupCollapsed: (groupId: string) => void;
  readonly onAddItemToGroup: (groupId: string) => void;
  readonly onCustomizeGroup: (group: QuickReachGroup) => void;
  readonly onDeleteGroup: (groupId: string) => void;
  readonly onLaunchItem: (
    item: QuickReachItem,
    actionOverride?: 'default' | 'open' | 'editor' | 'reveal' | 'terminal' | 'viewer',
  ) => void;
  readonly onCustomizeItem: (item: QuickReachItem) => void;
  readonly onTogglePinRail: (item: QuickReachItem) => void;
  readonly onToggleScope: (item: QuickReachItem) => void;
  readonly onMoveToGroup: (item: QuickReachItem, groupId: string) => void;
  readonly onMoveItemStep: (item: QuickReachItem, delta: -1 | 1) => void;
  readonly onDeleteItem: (item: QuickReachItem) => void;
  readonly onDropItemOnRow: (draggedId: string, targetItem: QuickReachItem) => void;
  readonly onDropItemOnGroup: (draggedId: string, targetGroupId: string) => void;
  readonly onDropGroupOnGroup: (dragGroupId: string, targetGroupId: string) => void;
  readonly onOSDrop: (event: DragEvent, targetGroupId: string) => void;
}

export function QuickReachGroupList(props: QuickReachGroupListProps): JSX.Element {
  const [local] = splitProps(props, [
    'sections',
    'groups',
    'repoPath',
    'activeProjectKey',
    'activeProjectLabel',
    'manualSortable',
    'runningStackIds',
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
    'onDropItemOnRow',
    'onDropItemOnGroup',
    'onDropGroupOnGroup',
    'onOSDrop',
  ]);
  const [dragHoverGroupId, setDragHoverGroupId] = createSignal('');

  return (
    <div class="flex flex-col gap-2.5">
      <For each={local.sections}>
        {(section) => {
          const accent = () => resolveAccentClasses(section.color);
          const isCustom = () => section.customGroup !== null;
          const isDropHighlighted = () =>
            isCustom() && section.id !== '' && dragHoverGroupId() === section.id;
          return (
            <div
              data-file-drop-target={isCustom() ? 'true' : undefined}
              data-drop-zone={isCustom() ? 'quick-reach' : undefined}
              data-group-id={isCustom() ? section.id : undefined}
              onDragOver={(e) => {
                const isInternalReorder =
                  isCustom() &&
                  (e.dataTransfer?.types.includes(QUICK_REACH_DRAG_MIME) === true ||
                    e.dataTransfer?.types.includes(GROUP_DRAG_MIME) === true);
                const isExternal = isCustom() && isExternalIntakeDrag(e.dataTransfer);
                if (isInternalReorder || isExternal) {
                  e.preventDefault();
                  if (e.dataTransfer !== null) {
                    e.dataTransfer.dropEffect = isExternal ? 'copy' : 'move';
                  }
                  if (section.id !== '') {
                    setDragHoverGroupId(section.id);
                  }
                }
              }}
              onDragLeave={(e) => {
                const rel = e.relatedTarget;
                if (!(rel instanceof Node) || !e.currentTarget.contains(rel)) {
                  setDragHoverGroupId('');
                }
              }}
              onDrop={(e) => {
                setDragHoverGroupId('');
                const draggedGroup = e.dataTransfer?.getData(GROUP_DRAG_MIME) ?? '';
                if (draggedGroup !== '' && section.customGroup !== null) {
                  e.preventDefault();
                  e.stopPropagation();
                  local.onDropGroupOnGroup(draggedGroup, section.customGroup.id);
                  return;
                }
                const draggedItem = e.dataTransfer?.getData(QUICK_REACH_DRAG_MIME) ?? '';
                if (draggedItem !== '' && isCustom()) {
                  e.preventDefault();
                  e.stopPropagation();
                  local.onDropItemOnGroup(draggedItem, section.id);
                  return;
                }
                local.onOSDrop(e, isCustom() ? section.id : '');
              }}
              class={cn(
                'flex flex-col gap-1 rounded-card transition-colors',
                isDropHighlighted() ? 'bg-accent-bg/15 ring-1 ring-accent/70' : '',
              )}
            >
              <Show when={section.name !== ''}>
                <div
                  draggable={isCustom() && local.manualSortable}
                  onDragStart={(e) => {
                    if (section.customGroup !== null) {
                      e.dataTransfer?.setData(GROUP_DRAG_MIME, section.customGroup.id);
                    }
                  }}
                  class="flex items-center gap-1 px-1"
                >
                  <RowButton
                    onClick={() => {
                      if (section.customGroup !== null) {
                        local.onToggleGroupCollapsed(section.customGroup.id);
                      }
                    }}
                    class="min-w-0 flex-1 gap-1.5 py-0.5 text-label hover:text-fg"
                  >
                    <Show when={isCustom()}>
                      <span
                        class={cn(
                          'size-3.5 shrink-0',
                          section.collapsed ? 'i-mdi-chevron-right' : 'i-mdi-chevron-down',
                        )}
                        aria-hidden="true"
                      />
                    </Show>
                    <span
                      class={cn(section.icon || 'i-mdi-folder-outline', 'size-3.5 shrink-0')}
                      aria-hidden="true"
                    />
                    <Show when={section.color !== 'default'}>
                      <span class={cn('size-1.5 shrink-0 rounded-pill', accent().dotClass)} />
                    </Show>
                    <span class="truncate">{section.name}</span>
                    <span class="tnum text-muted">({section.items.length})</span>
                  </RowButton>
                  <Show when={section.customGroup}>
                    {(grp) => (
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
                    )}
                  </Show>
                </div>
              </Show>

              <Show
                when={!section.collapsed}
                fallback={
                  <Show when={section.items.length > 0}>
                    <div
                      data-testid={`quick-reach-group-minimized-${section.id}`}
                      class="flex flex-wrap items-center gap-1 px-1 pb-0.5"
                    >
                      <For each={section.items}>
                        {(item) => (
                          <QuickReachMiniItemButton
                            item={item}
                            repoPath={local.repoPath}
                            running={
                              item.stack_id !== '' &&
                              local.runningStackIds?.has(item.stack_id) === true
                            }
                            onLaunch={(it) => local.onLaunchItem(it)}
                          />
                        )}
                      </For>
                    </div>
                  </Show>
                }
              >
                <ul class="flex flex-col gap-1">
                  <For each={section.items}>
                    {(item) => (
                      <QuickReachRow
                        item={item}
                        groups={local.groups}
                        repoPath={local.repoPath}
                        activeProjectKey={local.activeProjectKey}
                        activeProjectLabel={local.activeProjectLabel}
                        manualSortable={local.manualSortable}
                        onLaunch={local.onLaunchItem}
                        onCustomize={local.onCustomizeItem}
                        onTogglePinRail={local.onTogglePinRail}
                        onToggleScope={local.onToggleScope}
                        onMoveToGroup={local.onMoveToGroup}
                        onMoveStep={local.onMoveItemStep}
                        onDelete={local.onDeleteItem}
                        onDropOnRow={local.onDropItemOnRow}
                      />
                    )}
                  </For>
                </ul>
              </Show>
            </div>
          );
        }}
      </For>
    </div>
  );
}
