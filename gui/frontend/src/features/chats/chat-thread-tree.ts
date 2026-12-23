import {
  isSubagentThread,
  sessionParentId,
  type ChatThreadItem,
  type ChatViewFilter,
} from './chats-types';

export interface NestedThreadRow {
  readonly item: ChatThreadItem;
  /** 0 = root, 1 = child, 2 = grandchild; rows cap visual indentation at depth 2. */
  readonly depth: number;
  readonly isSubagent: boolean;
  /** Total direct and nested children attached beneath this row. */
  readonly childCount: number;
  readonly directChildCount: number;
  /** Root-to-parent session ids above this row. */
  readonly ancestorIds: readonly string[];
}

export interface NestedThreadGroup {
  readonly boardId: string;
  readonly boardTitle: string;
  readonly projectTitle: string;
  readonly items: readonly ChatThreadItem[];
}

export interface PartitionNestedSectionsOptions {
  readonly viewFilter: ChatViewFilter;
  readonly pinnedIds: ReadonlySet<string>;
  readonly isAttentionThread: (item: ChatThreadItem) => boolean;
}

export interface NestedThreadSections {
  /** Whole trees with at least one attention thread (or a root already in attention). */
  readonly activeItems: readonly ChatThreadItem[];
  /** Pinned non-Home trees, including their nested subagents. */
  readonly pinnedItems: readonly ChatThreadItem[];
  /** Unpinned non-Home trees grouped under their root's board. */
  readonly groups: readonly NestedThreadGroup[];
  /** Home trees, including their nested subagents. */
  readonly homeItems: readonly ChatThreadItem[];
  /** Every non-Home item outside Active (pinned + project groups). */
  readonly nonHomeItems: readonly ChatThreadItem[];
}

interface ThreadTreeIndex {
  readonly items: readonly ChatThreadItem[];
  readonly byId: ReadonlyMap<string, ChatThreadItem>;
  readonly parentOfId: ReadonlyMap<string, string>;
  readonly rootOfId: ReadonlyMap<string, string>;
  readonly childrenOfId: ReadonlyMap<string, readonly ChatThreadItem[]>;
  readonly roots: readonly ChatThreadItem[];
  readonly descendantCountById: ReadonlyMap<string, number>;
}

/**
 * Pure tree index for the visible chat thread list. Threads attach to their
 * `parent_session_id` only when that parent is present in `items`; orphans and
 * cycles fall back to roots so no item is dropped or duplicated.
 */
function indexThreadTree(items: readonly ChatThreadItem[]): ThreadTreeIndex {
  const uniqueItems: ChatThreadItem[] = [];
  const byId = new Map<string, ChatThreadItem>();
  for (const item of items) {
    const id = item.session.id;
    if (byId.has(id)) {
      continue;
    }
    byId.set(id, item);
    uniqueItems.push(item);
  }

  const parentOfId = new Map<string, string>();
  for (const item of uniqueItems) {
    const id = item.session.id;
    const parentId = sessionParentId(item.session);
    if (parentId !== '' && parentId !== id && byId.has(parentId)) {
      parentOfId.set(id, parentId);
    }
  }

  // Break every cycle by detaching the link that closes it, leaving a forest.
  for (const id of byId.keys()) {
    const seen = new Set<string>();
    let current: string | undefined = id;
    while (current !== undefined && !seen.has(current)) {
      seen.add(current);
      const parent = parentOfId.get(current);
      if (parent === undefined) {
        break;
      }
      if (seen.has(parent)) {
        parentOfId.delete(current);
        break;
      }
      current = parent;
    }
  }

  const childrenOfId = new Map<string, ChatThreadItem[]>();
  const roots: ChatThreadItem[] = [];
  for (const item of uniqueItems) {
    const id = item.session.id;
    const parent = parentOfId.get(id);
    if (parent === undefined) {
      roots.push(item);
      continue;
    }
    const siblings = childrenOfId.get(parent);
    if (siblings === undefined) {
      childrenOfId.set(parent, [item]);
    } else {
      siblings.push(item);
    }
  }

  const rootOfId = new Map<string, string>();
  const stack: Array<{ readonly item: ChatThreadItem; readonly rootId: string }> = [];
  for (const root of roots) {
    stack.push({ item: root, rootId: root.session.id });
  }
  while (stack.length > 0) {
    const entry = stack.pop();
    if (entry === undefined) {
      continue;
    }
    const id = entry.item.session.id;
    if (rootOfId.has(id)) {
      continue;
    }
    rootOfId.set(id, entry.rootId);
    for (const child of childrenOfId.get(id) ?? []) {
      stack.push({ item: child, rootId: entry.rootId });
    }
  }

  const descendantCountById = new Map<string, number>();
  const countDescendants = (id: string): number => {
    const cached = descendantCountById.get(id);
    if (cached !== undefined) {
      return cached;
    }
    let total = 0;
    for (const child of childrenOfId.get(id) ?? []) {
      total += 1 + countDescendants(child.session.id);
    }
    descendantCountById.set(id, total);
    return total;
  };
  for (const item of uniqueItems) {
    countDescendants(item.session.id);
  }

  return {
    items: uniqueItems,
    byId,
    parentOfId,
    rootOfId,
    childrenOfId,
    roots,
    descendantCountById,
  };
}

/**
 * Depth-first flattened rows for one section. Children follow their parent in
 * the same section; collapsed parents stay visible while their descendants are
 * skipped. `ancestorIds` always lists the full chain, even when a parent above
 * is collapsed.
 */
export function buildNestedThreadRows(
  items: readonly ChatThreadItem[],
  collapsedParentIds: ReadonlySet<string>,
): readonly NestedThreadRow[] {
  const index = indexThreadTree(items);
  const rows: NestedThreadRow[] = [];
  const visited = new Set<string>();

  const walk = (item: ChatThreadItem, depth: number, ancestorIds: readonly string[]): void => {
    const id = item.session.id;
    if (visited.has(id)) {
      return;
    }
    visited.add(id);
    rows.push({
      item,
      depth,
      isSubagent: isSubagentThread(item.session),
      childCount: index.descendantCountById.get(id) ?? 0,
      directChildCount: index.childrenOfId.get(id)?.length ?? 0,
      ancestorIds,
    });
    if (collapsedParentIds.has(id)) {
      return;
    }
    for (const child of index.childrenOfId.get(id) ?? []) {
      walk(child, depth + 1, [...ancestorIds, id]);
    }
  };

  for (const root of index.roots) {
    walk(root, 0, []);
  }
  return rows;
}

/** Root threads (items without a present parent) in input order. */
export function rootThreadItems(items: readonly ChatThreadItem[]): readonly ChatThreadItem[] {
  return indexThreadTree(items).roots;
}

/** Root-to-parent session ids above `sessionId`, or `[]` for a root/unknown id. */
export function threadAncestorIds(
  items: readonly ChatThreadItem[],
  sessionId: string | null,
): readonly string[] {
  if (sessionId === null) {
    return [];
  }
  const index = indexThreadTree(items);
  if (!index.byId.has(sessionId)) {
    return [];
  }
  const chain: string[] = [];
  const seen = new Set<string>([sessionId]);
  let current = index.parentOfId.get(sessionId);
  while (current !== undefined && !seen.has(current)) {
    seen.add(current);
    chain.push(current);
    current = index.parentOfId.get(current);
  }
  return chain.toReversed();
}

/** Keep only items whose root belongs to `rootIds`, preserving input order. */
export function filterItemsByRootIds(
  items: readonly ChatThreadItem[],
  rootIds: ReadonlySet<string>,
): readonly ChatThreadItem[] {
  const index = indexThreadTree(items);
  return index.items.filter((item) => {
    const rootId = index.rootOfId.get(item.session.id);
    return rootId !== undefined && rootIds.has(rootId);
  });
}

/**
 * Assign whole thread trees to sections by their root, so nested subagents stay
 * attached to their parent in Active, Pinned, project board groups, or Home.
 * An attention thread anywhere in a tree brings its root (and siblings) into
 * Active.
 */
export function partitionNestedSections(
  items: readonly ChatThreadItem[],
  opts: PartitionNestedSectionsOptions,
): NestedThreadSections {
  const index = indexThreadTree(items);
  const rootItemById = new Map(index.roots.map((root) => [root.session.id, root]));

  const attentionRoots = new Set<string>();
  if (opts.viewFilter !== 'archived') {
    for (const item of index.items) {
      if (!opts.isAttentionThread(item)) {
        continue;
      }
      const rootId = index.rootOfId.get(item.session.id);
      if (rootId !== undefined) {
        attentionRoots.add(rootId);
      }
    }
  }

  type SectionKey = 'active' | 'pinned' | 'unpinned' | 'home';
  const sectionByRoot = new Map<string, SectionKey>();
  for (const root of index.roots) {
    const rootId = root.session.id;
    if (attentionRoots.has(rootId)) {
      sectionByRoot.set(rootId, 'active');
    } else if (root.isHome) {
      sectionByRoot.set(rootId, 'home');
    } else if (opts.pinnedIds.has(rootId)) {
      sectionByRoot.set(rootId, 'pinned');
    } else {
      sectionByRoot.set(rootId, 'unpinned');
    }
  }

  const activeItems: ChatThreadItem[] = [];
  const pinnedItems: ChatThreadItem[] = [];
  const homeItems: ChatThreadItem[] = [];
  const nonHomeItems: ChatThreadItem[] = [];
  const groupsByBoard = new Map<
    string,
    {
      readonly boardId: string;
      readonly boardTitle: string;
      readonly projectTitle: string;
      readonly items: ChatThreadItem[];
    }
  >();

  for (const root of index.roots) {
    if (sectionByRoot.get(root.session.id) !== 'unpinned') {
      continue;
    }
    if (!groupsByBoard.has(root.boardId)) {
      groupsByBoard.set(root.boardId, {
        boardId: root.boardId,
        boardTitle: root.boardTitle,
        projectTitle: root.projectTitle,
        items: [],
      });
    }
  }

  for (const item of index.items) {
    const rootId = index.rootOfId.get(item.session.id);
    if (rootId === undefined) {
      continue;
    }
    const section = sectionByRoot.get(rootId);
    if (section === undefined) {
      continue;
    }
    if (section === 'active') {
      activeItems.push(item);
      continue;
    }
    if (section === 'home') {
      homeItems.push(item);
      continue;
    }
    nonHomeItems.push(item);
    if (section === 'pinned') {
      pinnedItems.push(item);
      continue;
    }
    const root = rootItemById.get(rootId);
    if (root === undefined) {
      continue;
    }
    const group = groupsByBoard.get(root.boardId);
    if (group !== undefined) {
      group.items.push(item);
    }
  }

  return {
    activeItems,
    pinnedItems,
    groups: [...groupsByBoard.values()],
    homeItems,
    nonHomeItems,
  };
}
