import { describe, expect, it } from 'bun:test';
import type { CanvasEdge } from '../../types/canvas';
import { collectIsolatedPathIds } from './use-graph-derivations';

function makeEdge(fromId: string, toId: string, kind = 'leads_to'): CanvasEdge {
  return {
    id: `${fromId}-${toId}`,
    board_id: 'cb-1',
    from_id: fromId,
    to_id: toId,
    kind,
    auto_linked: false,
    confidence: 1,
    created_at: '2026-01-01T00:00:00Z',
  };
}

describe('collectIsolatedPathIds', () => {
  it('collects multi-hop ancestors and descendants while excluding sibling branches and disconnected nodes', () => {
    // root -> spec -> task -> build -> verify
    // root -> siblingSpec -> siblingTask (excluded when isolating "task")
    // isolatedA -> isolatedB (excluded)
    const edges: readonly CanvasEdge[] = [
      makeEdge('root', 'spec'),
      makeEdge('spec', 'task'),
      makeEdge('task', 'build'),
      makeEdge('build', 'verify'),
      makeEdge('root', 'sibling-spec'),
      makeEdge('sibling-spec', 'sibling-task'),
      makeEdge('isolated-a', 'isolated-b'),
    ];

    const isolated = collectIsolatedPathIds('task', edges);
    expect([...isolated].toSorted()).toEqual(['build', 'root', 'spec', 'task', 'verify']);
  });

  it('handles converging multi-parent ancestors and branching descendants without infinite loops on cycles', () => {
    const edges: readonly CanvasEdge[] = [
      makeEdge('constraint-1', 'mid'),
      makeEdge('root-1', 'mid'),
      makeEdge('mid', 'leaf-a'),
      makeEdge('mid', 'leaf-b'),
      makeEdge('leaf-a', 'mid'),
    ];

    const isolated = collectIsolatedPathIds('mid', edges);
    expect([...isolated].toSorted()).toEqual(['constraint-1', 'leaf-a', 'leaf-b', 'mid', 'root-1']);
  });

  it('returns only the center node when it has no connected edges', () => {
    const isolated = collectIsolatedPathIds('lonely', [makeEdge('a', 'b')]);
    expect([...isolated]).toEqual(['lonely']);
  });
});
