import { CollisionPriority } from '@dnd-kit/abstract';
import { RestrictToVerticalAxis } from '@dnd-kit/abstract/modifiers';
import {
  AutoScroller,
  KeyboardSensor,
  PointerActivationConstraints,
  PointerSensor,
  type Draggable,
  type Droppable,
} from '@dnd-kit/dom';
import { RestrictToElement } from '@dnd-kit/dom/modifiers';
import type { DragDropProviderProps } from '@dnd-kit/solid';
import type {
  QuickReachGroup,
  QuickReachGroupMode,
  QuickReachItem,
  QuickReachReorderMove,
} from '../../types/quick-reach';
import type { QuickReachSection } from './quick-reach-group-list';

const KIND_BUCKETS: readonly {
  readonly kind: string;
  readonly label: string;
  readonly icon: string;
}[] = [
  { kind: 'stack', label: 'Stacks', icon: 'i-mdi-layers-outline' },
  { kind: 'binary', label: 'Binaries & Apps', icon: 'i-mdi-rocket-launch-outline' },
  { kind: 'command', label: 'Commands', icon: 'i-mdi-console' },
  { kind: 'dir', label: 'Folders', icon: 'i-mdi-folder-outline' },
  { kind: 'file', label: 'Files & Docs', icon: 'i-mdi-file-document-outline' },
  { kind: 'image', label: 'Images', icon: 'i-mdi-image-outline' },
  { kind: 'url', label: 'Links', icon: 'i-mdi-web' },
];

export function buildQuickReachSections(opts: {
  readonly groupMode: QuickReachGroupMode;
  readonly items: readonly QuickReachItem[];
  readonly groups: readonly QuickReachGroup[];
}): readonly QuickReachSection[] {
  if (opts.groupMode === 'flat') {
    return [
      {
        id: '__flat__',
        name: '',
        icon: '',
        color: 'default',
        collapsed: false,
        items: opts.items,
        customGroup: null,
      },
    ];
  }
  if (opts.groupMode === 'kind') {
    return KIND_BUCKETS.map((b) => ({
      id: `kind:${b.kind}`,
      name: b.label,
      icon: b.icon,
      color: 'default',
      collapsed: false,
      items: opts.items.filter((it) => it.kind === b.kind),
      customGroup: null,
    })).filter((s) => s.items.length > 0);
  }

  const knownIds = new Set(opts.groups.map((g) => g.id));
  const sections: QuickReachSection[] = opts.groups.map((g) => ({
    id: g.id,
    name: g.name,
    icon: g.icon,
    color: g.color,
    collapsed: g.collapsed,
    items: opts.items.filter((it) => it.group_id === g.id),
    customGroup: g,
  }));
  const ungrouped = opts.items.filter((it) => it.group_id === '' || !knownIds.has(it.group_id));
  if (ungrouped.length > 0 || sections.length === 0) {
    sections.push({
      id: '',
      name: sections.length > 0 ? 'Ungrouped' : '',
      icon: 'i-mdi-tray',
      color: 'default',
      collapsed: false,
      items: ungrouped,
      customGroup: null,
    });
  }
  return sections;
}

const ITEM_ID_PREFIX = 'qr-item:';
const GROUP_ID_PREFIX = 'qr-group:';
const SECTION_ID_PREFIX = 'qr-section:';

export type QuickReachDragEntity =
  | { readonly kind: 'item'; readonly id: string }
  | { readonly kind: 'group'; readonly id: string }
  | { readonly kind: 'section'; readonly groupId: string };

export const QUICK_REACH_SORT_TRANSITION = {
  duration: 180,
  easing: 'cubic-bezier(0.25, 1, 0.5, 1)',
} as const;

export const QUICK_REACH_OVERLAY_DROP_ANIMATION = {
  duration: 150,
  easing: 'cubic-bezier(0.25, 1, 0.5, 1)',
} as const;

export function toItemDndId(itemId: string): string {
  return `${ITEM_ID_PREFIX}${itemId}`;
}

export function fromItemDndId(dndId: unknown): string | null {
  const raw = String(dndId);
  return raw.startsWith(ITEM_ID_PREFIX) ? raw.slice(ITEM_ID_PREFIX.length) : null;
}

export function toGroupDndId(groupId: string): string {
  return `${GROUP_ID_PREFIX}${groupId}`;
}

export function fromGroupDndId(dndId: unknown): string | null {
  const raw = String(dndId);
  return raw.startsWith(GROUP_ID_PREFIX) ? raw.slice(GROUP_ID_PREFIX.length) : null;
}

export function toSectionDndId(groupId: string): string {
  return `${SECTION_ID_PREFIX}${groupId}`;
}

export function fromSectionDndId(dndId: unknown): string | null {
  const raw = String(dndId);
  return raw.startsWith(SECTION_ID_PREFIX) ? raw.slice(SECTION_ID_PREFIX.length) : null;
}

export function parseQuickReachDndId(dndId: unknown): QuickReachDragEntity | null {
  const itemId = fromItemDndId(dndId);
  if (itemId !== null) {
    return { kind: 'item', id: itemId };
  }
  const groupId = fromGroupDndId(dndId);
  if (groupId !== null) {
    return { kind: 'group', id: groupId };
  }
  const sectionGroupId = fromSectionDndId(dndId);
  if (sectionGroupId !== null) {
    return { kind: 'section', groupId: sectionGroupId };
  }
  return null;
}

export function createQuickReachSensors() {
  return [
    PointerSensor.configure({
      activationConstraints: [new PointerActivationConstraints.Distance({ value: 5 })],
      preventActivation: (event, source) => {
        const target = event.target;
        if (!(target instanceof Element)) {
          return false;
        }
        if (target.closest('[data-dnd-ignore="true"]') !== null) {
          return true;
        }
        if (target === source.element || target === source.handle) {
          return false;
        }
        if (target.closest('[data-dnd-allow-drag="true"]') !== null) {
          return false;
        }
        const interactive = target.closest(
          'button, a, input, select, textarea, [role="button"], [role="menuitem"]',
        );
        return interactive !== null && interactive !== source.element;
      },
    }),
    KeyboardSensor,
  ];
}

export function createQuickReachModifiers(scrollEl: () => HTMLElement | undefined) {
  return [
    RestrictToVerticalAxis,
    RestrictToElement.configure({ element: () => scrollEl() ?? null }),
  ];
}

export const quickReachDragPlugins: DragDropProviderProps['plugins'] = (defaults) => [
  ...defaults.filter((plugin) => plugin !== AutoScroller),
  AutoScroller.configure({
    threshold: { x: 0, y: 0.2 },
    acceleration: 20,
  }),
];

export const QUICK_REACH_ITEM_COLLISION_PRIORITY = CollisionPriority.High;
export const QUICK_REACH_GROUP_COLLISION_PRIORITY = CollisionPriority.Low;

export function itemDndType(groupMode: QuickReachGroupMode, kind: string): string {
  return groupMode === 'kind' ? `item:${kind}` : 'item';
}

export function effectiveItemGroupId(
  item: Pick<QuickReachItem, 'group_id'>,
  knownGroupIds: ReadonlySet<string>,
): string {
  return item.group_id !== '' && knownGroupIds.has(item.group_id) ? item.group_id : '';
}

function reindexItems(items: readonly QuickReachItem[]): QuickReachItem[] {
  return items.map((it, idx) => (it.sort_order === idx ? it : { ...it, sort_order: idx }));
}

export function shuffleQuickReachItemOverItem(
  items: readonly QuickReachItem[],
  opts: {
    readonly sourceItemId: string;
    readonly targetItemId: string;
    readonly groupMode: QuickReachGroupMode;
    readonly knownGroupIds: ReadonlySet<string>;
  },
): QuickReachItem[] | null {
  if (opts.sourceItemId === opts.targetItemId) {
    return null;
  }
  const sorted = [...items].toSorted((a, b) => a.sort_order - b.sort_order);
  const fromIdx = sorted.findIndex((it) => it.id === opts.sourceItemId);
  const toIdx = sorted.findIndex((it) => it.id === opts.targetItemId);
  if (fromIdx < 0 || toIdx < 0) {
    return null;
  }
  const sourceItem = sorted[fromIdx];
  const targetItem = sorted[toIdx];
  if (sourceItem === undefined || targetItem === undefined) {
    return null;
  }
  if (opts.groupMode === 'kind' && sourceItem.kind !== targetItem.kind) {
    return null;
  }
  const nextGroupId =
    opts.groupMode === 'custom'
      ? effectiveItemGroupId(targetItem, opts.knownGroupIds)
      : sourceItem.group_id;
  if (fromIdx === toIdx && sourceItem.group_id === nextGroupId) {
    return null;
  }
  const next = [...sorted];
  next.splice(fromIdx, 1);
  next.splice(toIdx, 0, { ...sourceItem, group_id: nextGroupId });
  return reindexItems(next);
}

export function moveQuickReachItemToGroup(
  items: readonly QuickReachItem[],
  opts: {
    readonly sourceItemId: string;
    readonly targetGroupId: string;
    readonly knownGroupIds: ReadonlySet<string>;
  },
): QuickReachItem[] | null {
  const sorted = [...items].toSorted((a, b) => a.sort_order - b.sort_order);
  const fromIdx = sorted.findIndex((it) => it.id === opts.sourceItemId);
  if (fromIdx < 0) {
    return null;
  }
  const sourceItem = sorted[fromIdx];
  if (sourceItem === undefined) {
    return null;
  }
  const currentGroupId = effectiveItemGroupId(sourceItem, opts.knownGroupIds);
  if (currentGroupId === opts.targetGroupId && sourceItem.group_id === opts.targetGroupId) {
    return null;
  }
  const next = [...sorted];
  next.splice(fromIdx, 1);
  let insertIdx = -1;
  for (let i = next.length - 1; i >= 0; i -= 1) {
    const candidate = next[i];
    if (
      candidate !== undefined &&
      effectiveItemGroupId(candidate, opts.knownGroupIds) === opts.targetGroupId
    ) {
      insertIdx = i + 1;
      break;
    }
  }
  const updated: QuickReachItem = { ...sourceItem, group_id: opts.targetGroupId };
  if (insertIdx >= 0) {
    next.splice(insertIdx, 0, updated);
  } else {
    next.push(updated);
  }
  return reindexItems(next);
}

export function shuffleQuickReachGroups(
  groups: readonly QuickReachGroup[],
  sourceGroupId: string,
  targetGroupId: string,
): QuickReachGroup[] | null {
  if (sourceGroupId === targetGroupId) {
    return null;
  }
  const sorted = [...groups].toSorted((a, b) => a.sort_order - b.sort_order);
  const fromIdx = sorted.findIndex((g) => g.id === sourceGroupId);
  const toIdx = sorted.findIndex((g) => g.id === targetGroupId);
  if (fromIdx < 0 || toIdx < 0 || fromIdx === toIdx) {
    return null;
  }
  const next = [...sorted];
  const [moved] = next.splice(fromIdx, 1);
  if (moved === undefined) {
    return null;
  }
  next.splice(toIdx, 0, moved);
  return next.map((g, idx) => (g.sort_order === idx ? g : { ...g, sort_order: idx }));
}

export function itemsOrderChanged(
  before: readonly QuickReachItem[],
  after: readonly QuickReachItem[],
): boolean {
  if (before.length !== after.length) {
    return true;
  }
  for (let i = 0; i < before.length; i += 1) {
    const a = before[i];
    const b = after[i];
    if (a === undefined || b === undefined || a.id !== b.id || a.group_id !== b.group_id) {
      return true;
    }
  }
  return false;
}

export function groupsOrderChanged(
  before: readonly QuickReachGroup[],
  after: readonly QuickReachGroup[],
): boolean {
  if (before.length !== after.length) {
    return true;
  }
  for (let i = 0; i < before.length; i += 1) {
    if (before[i]?.id !== after[i]?.id) {
      return true;
    }
  }
  return false;
}

export function toQuickReachReorderMoves(
  items: readonly QuickReachItem[],
): QuickReachReorderMove[] {
  return items.map((it, idx) => ({
    id: it.id,
    group_id: it.group_id,
    sort_order: idx,
  }));
}

export function resolveOperationEntities(operation: {
  readonly source: Draggable | null;
  readonly target: Droppable | null;
}): {
  readonly source: QuickReachDragEntity | null;
  readonly target: QuickReachDragEntity | null;
} {
  return {
    source: operation.source !== null ? parseQuickReachDndId(operation.source.id) : null,
    target: operation.target !== null ? parseQuickReachDndId(operation.target.id) : null,
  };
}
