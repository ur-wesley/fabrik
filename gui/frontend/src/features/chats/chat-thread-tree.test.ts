import { describe, expect, it } from 'bun:test';
import type { CanvasACPSession } from '../../types/canvas';
import type { ChatThreadItem } from './chats-types';
import {
  buildNestedThreadRows,
  filterItemsByRootIds,
  partitionNestedSections,
  rootThreadItems,
  threadAncestorIds,
} from './chat-thread-tree';

interface ThreadOpts {
  readonly title?: string;
  readonly parentId?: string;
  readonly threadKind?: string;
  readonly isHome?: boolean;
  readonly boardId?: string;
  readonly boardTitle?: string;
  readonly projectTitle?: string;
}

function thread(id: string, opts: ThreadOpts = {}): ChatThreadItem {
  const boardId = opts.boardId ?? 'b-1';
  return {
    session: {
      id,
      board_id: boardId,
      title: opts.title ?? id,
      created_at: '2026-11-29T10:00:00Z',
      last_message_at: '2026-11-29T10:00:00Z',
      ...(opts.parentId === undefined ? {} : { parent_session_id: opts.parentId }),
      ...(opts.threadKind === undefined ? {} : { thread_kind: opts.threadKind }),
    } as unknown as CanvasACPSession,
    boardId,
    boardTitle: opts.boardTitle ?? 'Main',
    projectId: 'p-1',
    projectTitle: opts.projectTitle ?? 'Fabrik',
    thoughtId: null,
    thoughtTitle: '',
    thoughtKind: 'thread',
    isHome: opts.isHome ?? false,
  };
}

const EMPTY_COLLAPSED: ReadonlySet<string> = new Set();

function idsOf(rows: readonly { readonly item: ChatThreadItem }[]): readonly string[] {
  return rows.map((row) => row.item.session.id);
}

function itemIds(items: readonly ChatThreadItem[]): readonly string[] {
  return items.map((item) => item.session.id);
}

describe('buildNestedThreadRows', () => {
  it('nests direct subagent children under their parent and keeps sibling order', () => {
    const parent = thread('root');
    const childA = thread('child-a', { parentId: 'root', threadKind: 'subagent' });
    const childB = thread('child-b', { parentId: 'root', threadKind: 'subagent' });
    const standalone = thread('other');

    const rows = buildNestedThreadRows([parent, childA, childB, standalone], EMPTY_COLLAPSED);

    expect(idsOf(rows)).toEqual(['root', 'child-a', 'child-b', 'other']);
    expect(rows[0]).toMatchObject({
      depth: 0,
      isSubagent: false,
      childCount: 2,
      directChildCount: 2,
      ancestorIds: [],
    });
    expect(rows[1]).toMatchObject({
      depth: 1,
      isSubagent: true,
      childCount: 0,
      directChildCount: 0,
      ancestorIds: ['root'],
    });
    expect(rows[2]).toMatchObject({ depth: 1, isSubagent: true, ancestorIds: ['root'] });
    expect(rows[3]).toMatchObject({ depth: 0, childCount: 0, ancestorIds: [] });
  });

  it('supports multi-level nesting with total and direct child counts', () => {
    const root = thread('root');
    const child = thread('child', { parentId: 'root', threadKind: 'subagent' });
    const grandchild = thread('grand', { parentId: 'child', threadKind: 'subagent' });

    const rows = buildNestedThreadRows([root, child, grandchild], EMPTY_COLLAPSED);

    expect(idsOf(rows)).toEqual(['root', 'child', 'grand']);
    expect(rows[0]).toMatchObject({ depth: 0, childCount: 2, directChildCount: 1 });
    expect(rows[1]).toMatchObject({
      depth: 1,
      isSubagent: true,
      childCount: 1,
      directChildCount: 1,
      ancestorIds: ['root'],
    });
    expect(rows[2]).toMatchObject({
      depth: 2,
      isSubagent: true,
      childCount: 0,
      directChildCount: 0,
      ancestorIds: ['root', 'child'],
    });
  });

  it('hides collapsed descendants while keeping the collapsed parent counts', () => {
    const root = thread('root');
    const child = thread('child', { parentId: 'root', threadKind: 'subagent' });
    const grandchild = thread('grand', { parentId: 'child', threadKind: 'subagent' });

    const collapsedRoot = buildNestedThreadRows([root, child, grandchild], new Set(['root']));
    expect(idsOf(collapsedRoot)).toEqual(['root']);
    expect(collapsedRoot[0]).toMatchObject({ childCount: 2, directChildCount: 1 });

    const collapsedChild = buildNestedThreadRows([root, child, grandchild], new Set(['child']));
    expect(idsOf(collapsedChild)).toEqual(['root', 'child']);
    expect(collapsedChild[0]).toMatchObject({ childCount: 2, directChildCount: 1 });
  });

  it('breaks parent cycles without dropping or duplicating threads', () => {
    const cycleA = thread('a', { parentId: 'b', threadKind: 'subagent' });
    const cycleB = thread('b', { parentId: 'a', threadKind: 'subagent' });
    const selfParent = thread('self', { parentId: 'self', threadKind: 'subagent' });

    const rows = buildNestedThreadRows([cycleA, cycleB, selfParent], EMPTY_COLLAPSED);
    const ids = idsOf(rows);

    expect(rows).toHaveLength(3);
    expect(ids.toSorted()).toEqual(['a', 'b', 'self']);
    expect(new Set(ids).size).toBe(3);
    expect(rows.find((row) => row.item.session.id === 'self')?.depth).toBe(0);
  });

  it('keeps orphaned subagents at depth 0 tagged as subagents', () => {
    const orphan = thread('orphan', { parentId: 'archived-parent', threadKind: 'subagent' });

    const rows = buildNestedThreadRows([orphan], EMPTY_COLLAPSED);

    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      depth: 0,
      isSubagent: true,
      childCount: 0,
      directChildCount: 0,
      ancestorIds: [],
    });
  });

  it('keeps non-subagent children nested without the subagent flag', () => {
    const root = thread('root');
    const child = thread('child', { parentId: 'root', threadKind: 'discuss' });

    const rows = buildNestedThreadRows([root, child], EMPTY_COLLAPSED);

    expect(rows[1]).toMatchObject({ depth: 1, isSubagent: false, ancestorIds: ['root'] });
  });
});

describe('tree helpers', () => {
  it('finds roots, ancestors and root-filtered items', () => {
    const rootA = thread('root-a');
    const childA = thread('child-a', { parentId: 'root-a', threadKind: 'subagent' });
    const grandA = thread('grand-a', { parentId: 'child-a', threadKind: 'subagent' });
    const rootB = thread('root-b');
    const items = [rootA, childA, grandA, rootB];

    expect(itemIds(rootThreadItems(items))).toEqual(['root-a', 'root-b']);
    expect(threadAncestorIds(items, 'grand-a')).toEqual(['root-a', 'child-a']);
    expect(threadAncestorIds(items, 'child-a')).toEqual(['root-a']);
    expect(threadAncestorIds(items, 'root-a')).toEqual([]);
    expect(threadAncestorIds(items, null)).toEqual([]);
    expect(itemIds(filterItemsByRootIds(items, new Set(['root-b'])))).toEqual(['root-b']);
    expect(itemIds(filterItemsByRootIds(items, new Set(['root-a'])))).toEqual([
      'root-a',
      'child-a',
      'grand-a',
    ]);
  });
});

describe('partitionNestedSections', () => {
  it('pulls the root parent into Active with nested children when a subagent is active', () => {
    const root = thread('root');
    const child = thread('child', { parentId: 'root', threadKind: 'subagent' });
    const sections = partitionNestedSections([root, child], {
      viewFilter: 'active',
      pinnedIds: new Set(),
      isAttentionThread: (item) => item.session.id === 'child',
    });

    expect(itemIds(sections.activeItems)).toEqual(['root', 'child']);
    expect(itemIds(sections.pinnedItems)).toEqual([]);
    expect(sections.groups).toHaveLength(0);
    expect(itemIds(sections.homeItems)).toEqual([]);
    expect(itemIds(sections.nonHomeItems)).toEqual([]);
  });

  it('keeps idle children of an active parent in Active', () => {
    const root = thread('root');
    const child = thread('child', { parentId: 'root', threadKind: 'subagent' });
    const sections = partitionNestedSections([root, child], {
      viewFilter: 'active',
      pinnedIds: new Set(),
      isAttentionThread: (item) => item.session.id === 'root',
    });

    expect(itemIds(sections.activeItems)).toEqual(['root', 'child']);
    expect(itemIds(sections.nonHomeItems)).toEqual([]);
  });

  it('keeps children attached to a pinned root in Pinned', () => {
    const root = thread('root');
    const child = thread('child', { parentId: 'root', threadKind: 'subagent', isHome: true });
    const sections = partitionNestedSections([root, child], {
      viewFilter: 'active',
      pinnedIds: new Set(['root']),
      isAttentionThread: () => false,
    });

    expect(itemIds(sections.pinnedItems)).toEqual(['root', 'child']);
    expect(itemIds(sections.nonHomeItems)).toEqual(['root', 'child']);
    expect(sections.groups).toHaveLength(0);
    expect(itemIds(sections.homeItems)).toEqual([]);
  });

  it('keeps children attached to a Home root in Home', () => {
    const root = thread('home-root', { isHome: true });
    const child = thread('home-child', {
      parentId: 'home-root',
      threadKind: 'subagent',
      boardId: 'b-other',
    });
    const sections = partitionNestedSections([root, child], {
      viewFilter: 'active',
      pinnedIds: new Set(),
      isAttentionThread: () => false,
    });

    expect(itemIds(sections.homeItems)).toEqual(['home-root', 'home-child']);
    expect(itemIds(sections.nonHomeItems)).toEqual([]);
    expect(sections.groups).toHaveLength(0);
  });

  it("keeps children in their root's project board group even across board ids", () => {
    const root = thread('root', { boardId: 'b-main', boardTitle: 'Main' });
    const child = thread('child', {
      parentId: 'root',
      threadKind: 'subagent',
      boardId: 'b-child',
      boardTitle: 'Elsewhere',
    });
    const sections = partitionNestedSections([root, child], {
      viewFilter: 'active',
      pinnedIds: new Set(),
      isAttentionThread: () => false,
    });

    expect(sections.groups).toHaveLength(1);
    expect(sections.groups[0]?.boardId).toBe('b-main');
    expect(itemIds(sections.groups[0]?.items ?? [])).toEqual(['root', 'child']);
    expect(itemIds(sections.nonHomeItems)).toEqual(['root', 'child']);
  });

  it('does not pull attention threads into Active in the archived view', () => {
    const root = thread('root');
    const child = thread('child', { parentId: 'root', threadKind: 'subagent' });
    const sections = partitionNestedSections([root, child], {
      viewFilter: 'archived',
      pinnedIds: new Set(),
      isAttentionThread: () => true,
    });

    expect(itemIds(sections.activeItems)).toEqual([]);
    expect(sections.groups).toHaveLength(1);
    expect(itemIds(sections.groups[0]?.items ?? [])).toEqual(['root', 'child']);
  });
});
