import { describe, expect, test } from 'bun:test';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import {
  computeGroupDragPositions,
  computeSelectionCapabilities,
  findIntersectingThoughtIds,
  normalizeRect,
  rectsIntersect,
} from './graph-selection';

function makeThought(id: string, kind: string, issueId: string | null = null): CanvasThought {
  return {
    id,
    board_id: 'b-1',
    kind,
    title: `${kind} ${id}`,
    body: '',
    file_refs_json: '[]',
    meta_json: '{}',
    issue_id: issueId,
    created_at: '',
    updated_at: '',
  };
}

function makeEdge(from: string, to: string, kind = 'leads_to'): CanvasEdge {
  return {
    id: `edge-${from}-${to}`,
    board_id: 'b-1',
    from_id: from,
    to_id: to,
    kind,
    created_at: '',
    confidence: 1,
    auto_linked: false,
  };
}

describe('graph-selection geometry', () => {
  test('normalizeRect handles all four drag quadrants', () => {
    expect(normalizeRect({ x: 10, y: 20 }, { x: 110, y: 120 })).toEqual({
      x: 10,
      y: 20,
      width: 100,
      height: 100,
    });
    expect(normalizeRect({ x: 110, y: 120 }, { x: 10, y: 20 })).toEqual({
      x: 10,
      y: 20,
      width: 100,
      height: 100,
    });
    expect(normalizeRect({ x: 110, y: 20 }, { x: 10, y: 120 })).toEqual({
      x: 10,
      y: 20,
      width: 100,
      height: 100,
    });
  });

  test('rectsIntersect detects overlaps, touching edges, and disjoint bounds', () => {
    const a = { x: 0, y: 0, width: 100, height: 80 };
    expect(rectsIntersect(a, { x: 50, y: 40, width: 40, height: 40 })).toBe(true);
    expect(rectsIntersect(a, { x: 100, y: 80, width: 20, height: 20 })).toBe(true);
    expect(rectsIntersect(a, { x: 101, y: 0, width: 20, height: 20 })).toBe(false);
    expect(rectsIntersect(a, { x: 0, y: 81, width: 20, height: 20 })).toBe(false);
  });

  test('findIntersectingThoughtIds returns all overlapping card IDs', () => {
    const thoughts = [makeThought('a', 'idea'), makeThought('b', 'task'), makeThought('c', 'note')];
    const rects = new Map([
      ['a', { x: 0, y: 0, width: 240, height: 120 }],
      ['b', { x: 300, y: 0, width: 240, height: 120 }],
      ['c', { x: 700, y: 400, width: 240, height: 120 }],
    ]);
    const hits = findIntersectingThoughtIds(
      { x: 100, y: 40, width: 260, height: 50 },
      thoughts,
      (id) => rects.get(id) ?? { x: 0, y: 0, width: 0, height: 0 },
    );
    expect(hits).toEqual(['a', 'b']);
  });

  test('computeGroupDragPositions snaps lead node and preserves relative offsets', () => {
    const origins = new Map([
      ['lead', { x: 100, y: 100 }],
      ['peer', { x: 355, y: 215 }],
    ]);
    const next = computeGroupDragPositions({
      leadId: 'lead',
      activeIds: ['lead', 'peer'],
      origins,
      rawDelta: { x: 26, y: -14 },
      snap: (pos) => ({ x: Math.round(pos.x / 24) * 24, y: Math.round(pos.y / 24) * 24 }),
    });
    expect(next.get('lead')).toEqual({ x: 120, y: 96 });
    expect(next.get('peer')).toEqual({ x: 375, y: 211 });
  });
});

describe('computeSelectionCapabilities', () => {
  test('computes per-action eligibility and commonKind for mixed and uniform selections', () => {
    const thIdea = makeThought('th-idea', 'idea');
    const thFeature = makeThought('th-feat', 'feature');
    const thTaskUnlinked = makeThought('th-task-1', 'task', null);
    const thTaskLinked = makeThought('th-task-2', 'task', 'FAB-12');
    const thFoldedParent = makeThought('th-parent', 'spec');
    const thChild = makeThought('th-child', 'task');

    const thoughts = [thIdea, thFeature, thTaskUnlinked, thTaskLinked, thFoldedParent, thChild];
    const byId = new Map(thoughts.map((t) => [t.id, t] as const));
    const edges = [makeEdge('th-feat', 'th-child'), makeEdge('th-parent', 'th-child')];

    const mixed = computeSelectionCapabilities({
      ids: ['th-idea', 'th-feat', 'th-task-1', 'th-task-2', 'th-parent'],
      thoughtsById: byId,
      thoughts,
      edges,
      collapsedRootIds: new Set(['th-parent']),
    });
    expect(mixed.count).toBe(5);
    expect(mixed.commonKind).toBeNull();
    expect(mixed.formableFeatureIds).toEqual(['th-idea']);
    expect(mixed.materializableIds).toEqual(['th-feat', 'th-task-1', 'th-parent']);
    expect(mixed.buildableIds).toEqual([
      'th-idea',
      'th-feat',
      'th-task-1',
      'th-task-2',
      'th-parent',
    ]);
    expect(mixed.verifiableIds).toEqual([
      'th-idea',
      'th-feat',
      'th-task-1',
      'th-task-2',
      'th-parent',
    ]);
    expect(mixed.foldableIds).toEqual(['th-feat']);
    expect(mixed.unfoldableIds).toEqual(['th-parent']);

    const uniform = computeSelectionCapabilities({
      ids: ['th-task-1', 'th-task-2'],
      thoughtsById: byId,
      thoughts,
      edges,
      collapsedRootIds: new Set(),
    });
    expect(uniform.commonKind).toBe('task');
  });
});
