import { createMemo, For, Show, splitProps, type JSX } from 'solid-js';
import type { QuickReachGroup, QuickReachGroupMode, QuickReachItem } from '../../types/quick-reach';
import { DroppableStaticSection, SortableCustomGroupSection } from './quick-reach-group-section';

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
  readonly onDropFilesToDir?: (targetDirItem: QuickReachItem, sources: readonly string[]) => void;
  readonly onDropItemToDir?: (draggedId: string, targetDirItem: QuickReachItem) => void;
  readonly onPointerDrop?: (sources: readonly string[], targetGroupId: string) => void;
  readonly onOSDrop: (event: DragEvent, targetGroupId: string) => void;
}

export function QuickReachGroupList(props: QuickReachGroupListProps): JSX.Element {
  const [local] = splitProps(props, [
    'sections',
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
  ]);

  const sectionById = createMemo(
    () => new Map<string, QuickReachSection>(local.sections.map((s) => [s.id, s])),
  );

  const sectionIds = createMemo((): readonly string[] => local.sections.map((s) => s.id));

  const customIndexById = createMemo((): ReadonlyMap<string, number> => {
    const map = new Map<string, number>();
    let idx = 0;
    for (const sec of local.sections) {
      if (sec.customGroup !== null) {
        map.set(sec.id, idx);
        idx += 1;
      }
    }
    return map;
  });

  return (
    <div class="flex flex-col gap-2.5">
      <For each={sectionIds()}>
        {(sectionId) => {
          const section = (): QuickReachSection | undefined => sectionById().get(sectionId);
          return (
            <Show when={section()}>
              {(sec) => (
                <Show
                  when={sec().customGroup !== null}
                  fallback={
                    <DroppableStaticSection
                      section={sec()}
                      groups={local.groups}
                      groupMode={local.groupMode}
                      repoPath={local.repoPath}
                      activeProjectKey={local.activeProjectKey}
                      activeProjectLabel={local.activeProjectLabel}
                      manualSortable={local.manualSortable}
                      pendingDropGroupId={local.pendingDropGroupId}
                      pendingCopyDirItemId={local.pendingCopyDirItemId}
                      isClickSuppressed={local.isClickSuppressed}
                      runningStackIds={local.runningStackIds}
                      canCopyQuickReachItem={local.canCopyQuickReachItem}
                      onToggleGroupCollapsed={local.onToggleGroupCollapsed}
                      onAddItemToGroup={local.onAddItemToGroup}
                      onCustomizeGroup={local.onCustomizeGroup}
                      onDeleteGroup={local.onDeleteGroup}
                      onLaunchItem={local.onLaunchItem}
                      onCustomizeItem={local.onCustomizeItem}
                      onTogglePinRail={local.onTogglePinRail}
                      onToggleScope={local.onToggleScope}
                      onMoveToGroup={local.onMoveToGroup}
                      onMoveItemStep={local.onMoveItemStep}
                      onDeleteItem={local.onDeleteItem}
                      onDropFilesToDir={local.onDropFilesToDir}
                      onDropItemToDir={local.onDropItemToDir}
                      onPointerDrop={local.onPointerDrop}
                      onOSDrop={local.onOSDrop}
                    />
                  }
                >
                  <SortableCustomGroupSection
                    section={sec()}
                    customGroupIndex={customIndexById().get(sectionId) ?? 0}
                    groups={local.groups}
                    groupMode={local.groupMode}
                    repoPath={local.repoPath}
                    activeProjectKey={local.activeProjectKey}
                    activeProjectLabel={local.activeProjectLabel}
                    manualSortable={local.manualSortable}
                    pendingDropGroupId={local.pendingDropGroupId}
                    pendingCopyDirItemId={local.pendingCopyDirItemId}
                    isClickSuppressed={local.isClickSuppressed}
                    runningStackIds={local.runningStackIds}
                    canCopyQuickReachItem={local.canCopyQuickReachItem}
                    onToggleGroupCollapsed={local.onToggleGroupCollapsed}
                    onAddItemToGroup={local.onAddItemToGroup}
                    onCustomizeGroup={local.onCustomizeGroup}
                    onDeleteGroup={local.onDeleteGroup}
                    onLaunchItem={local.onLaunchItem}
                    onCustomizeItem={local.onCustomizeItem}
                    onTogglePinRail={local.onTogglePinRail}
                    onToggleScope={local.onToggleScope}
                    onMoveToGroup={local.onMoveToGroup}
                    onMoveItemStep={local.onMoveItemStep}
                    onDeleteItem={local.onDeleteItem}
                    onDropFilesToDir={local.onDropFilesToDir}
                    onDropItemToDir={local.onDropItemToDir}
                    onPointerDrop={local.onPointerDrop}
                    onOSDrop={local.onOSDrop}
                  />
                </Show>
              )}
            </Show>
          );
        }}
      </For>
    </div>
  );
}
