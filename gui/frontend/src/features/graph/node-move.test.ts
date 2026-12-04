import { describe, expect, test } from 'bun:test';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import type { CanvasEdge } from '../../types/canvas';
import { nodeMoveLabels, nodeMoveRefusal, resolveNodeMoveSelection } from './node-move';

function makeEdge(from: string, to: string): CanvasEdge {
  return {
    id: `edge-${from}-${to}`,
    board_id: 'b-1',
    from_id: from,
    to_id: to,
    kind: 'parent',
    created_at: '',
    confidence: 1,
    auto_linked: false,
  };
}

function makeJob(thoughtId: string): CanvasQueueJob {
  return { thought_id: thoughtId } as CanvasQueueJob;
}

describe('resolveNodeMoveSelection', () => {
  test('single node keeps just its own subtree', () => {
    const edges = [makeEdge('th-a', 'th-a1'), makeEdge('th-a1', 'th-a2')];
    const selection = resolveNodeMoveSelection(edges, 'th-a', new Set<string>());
    expect(selection.nodeIds).toEqual(['th-a']);
    expect(selection.subtreeIds).toEqual(['th-a', 'th-a1', 'th-a2']);
    expect(selection.multi).toBe(false);
  });

  test('multi-selection unions selected roots and excludes outsiders', () => {
    const edges = [
      makeEdge('th-a', 'th-a1'),
      makeEdge('th-b', 'th-b1'),
      makeEdge('th-outside', 'th-far'),
    ];
    const selected = new Set(['th-a', 'th-b', 'th-c']);
    const selection = resolveNodeMoveSelection(edges, 'th-b', selected);
    expect(selection.nodeIds).toEqual(['th-a', 'th-b', 'th-c']);
    expect(selection.subtreeIds).toEqual(['th-a', 'th-a1', 'th-b', 'th-b1', 'th-c']);
    expect(selection.subtreeIds).not.toContain('th-outside');
    expect(selection.subtreeIds).not.toContain('th-far');
    expect(selection.multi).toBe(true);
  });

  test('right-click outside the selection falls back to the clicked node', () => {
    const edges = [makeEdge('th-a', 'th-a1')];
    const selected = new Set(['th-other-1', 'th-other-2']);
    const selection = resolveNodeMoveSelection(edges, 'th-a', selected);
    expect(selection.nodeIds).toEqual(['th-a']);
    expect(selection.subtreeIds).toEqual(['th-a', 'th-a1']);
    expect(selection.multi).toBe(false);
  });
});

describe('nodeMoveLabels', () => {
  test('single selection uses singular labels', () => {
    const labels = nodeMoveLabels({ nodeIds: ['th-a'], subtreeIds: ['th-a'], multi: false });
    expect(labels.node).toBe('Move node to project');
    expect(labels.subtree).toBe('Move subtree to project');
  });

  test('multi selection counts selected roots', () => {
    const labels = nodeMoveLabels({
      nodeIds: ['th-a', 'th-b', 'th-c'],
      subtreeIds: ['th-a', 'th-b', 'th-c', 'th-a1'],
      multi: true,
    });
    expect(labels.node).toBe('Move 3 nodes to project');
    expect(labels.subtree).toBe('Move 3 subtrees to project');
  });
});

describe('nodeMoveRefusal', () => {
  test('names the issue id for a single linked node', () => {
    const thoughts = [{ id: 'th-a', issue_id: 'f-123' }];
    expect(nodeMoveRefusal(thoughts, [], ['th-a'])).toBe('Already linked to issue f-123');
  });

  test('counts multiple linked nodes', () => {
    const thoughts = [
      { id: 'th-a', issue_id: 'f-1' },
      { id: 'th-b', issue_id: 'f-2' },
      { id: 'th-c', issue_id: '' },
    ];
    expect(nodeMoveRefusal(thoughts, [], ['th-a', 'th-b', 'th-c'])).toBe(
      '2 nodes are linked to issues',
    );
  });

  test('ignores nodes outside the moved ids and empty issue ids', () => {
    const thoughts = [
      { id: 'th-a', issue_id: '' },
      { id: 'th-b', issue_id: null },
      { id: 'th-outside', issue_id: 'f-9' },
    ];
    expect(nodeMoveRefusal(thoughts, [], ['th-a', 'th-b'])).toBeNull();
  });

  test('refuses when a queued build references a moved node', () => {
    const thoughts = [{ id: 'th-a', issue_id: null }];
    const jobs = [makeJob('th-a')];
    expect(nodeMoveRefusal(thoughts, jobs, ['th-a'])).toBe('A queued build references this node');
  });

  test('ignores jobs for nodes outside the moved ids', () => {
    const thoughts = [{ id: 'th-a', issue_id: null }];
    const jobs = [makeJob('th-outside')];
    expect(nodeMoveRefusal(thoughts, jobs, ['th-a'])).toBeNull();
  });
});
