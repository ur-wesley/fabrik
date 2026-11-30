import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import type { EdgeActivityState } from './graph-build-links';
import { GraphEdgeLayer } from './graph-edge-layer';
import { createNodeGeometryStore } from './node-geometry-store';

function makeThought(id: string, title: string): CanvasThought {
  return {
    id,
    board_id: 'b-1',
    branch_id: null,
    kind: 'task',
    title,
    body: '',
    issue_id: null,
    issue_repo: null,
    file_refs_json: '[]',
    meta_json: '{}',
    created_at: '2026-11-25T00:00:00Z',
    updated_at: '2026-11-25T00:00:00Z',
  };
}

function makeEdge(id: string, from_id: string, to_id: string, kind = 'leads_to'): CanvasEdge {
  return {
    id,
    board_id: 'b-1',
    from_id,
    to_id,
    kind,
    auto_linked: false,
    confidence: 1,
    created_at: '2026-11-25T00:00:00Z',
  };
}

describe('GraphEdgeLayer active arrows', () => {
  test('renders animated flow paths for running, queued, and chat edges and calm paths for idle edges', () => {
    const nodeGeo = createNodeGeometryStore();
    nodeGeo.batchSetPositions([
      ['a', { x: 0, y: 0 }],
      ['b', { x: 320, y: 0 }],
      ['c', { x: 320, y: 200 }],
      ['d', { x: 320, y: 400 }],
    ]);

    const edges: readonly CanvasEdge[] = [
      makeEdge('e-run', 'a', 'b', 'implements'),
      makeEdge('e-queue', 'a', 'c', 'blocks'),
      makeEdge('e-idle', 'a', 'd', 'leads_to'),
    ];
    const edgeActivity = new Map<string, EdgeActivityState>([
      ['e-run', 'running'],
      ['e-queue', 'queued'],
    ]);
    const thoughtsById = new Map<string, CanvasThought>([
      ['a', makeThought('a', 'Root')],
      ['b', makeThought('b', 'Task B')],
      ['c', makeThought('c', 'Task C')],
      ['d', makeThought('d', 'Task D')],
    ]);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <GraphEdgeLayer
          edges={edges}
          nodeGeo={nodeGeo}
          fallbackPos={() => undefined}
          curved
          edgeActivity={edgeActivity}
          selectedEdgeId={null}
          selectedEdge={null}
          thoughtsById={thoughtsById}
          interactive
          onSelectEdge={() => {}}
          onDeselectEdge={() => {}}
          onDeleteEdge={() => {}}
        />
      ),
      host,
    );
    try {
      const runGroup = host.querySelector('[data-edge-id="e-run"]');
      expect(runGroup?.getAttribute('data-edge-state')).toBe('running');
      expect(runGroup?.querySelector('path.graph-edge-flow.stroke-success')).not.toBeNull();
      expect(runGroup?.querySelectorAll('path').length).toBe(3);

      const queueGroup = host.querySelector('[data-edge-id="e-queue"]');
      expect(queueGroup?.getAttribute('data-edge-state')).toBe('queued');
      expect(queueGroup?.querySelector('path.graph-edge-flow-slow.stroke-warning')).not.toBeNull();

      const idleGroup = host.querySelector('[data-edge-id="e-idle"]');
      expect(idleGroup?.getAttribute('data-edge-state')).toBe('idle');
      expect(idleGroup?.querySelector('path.graph-edge-flow')).toBeNull();
      expect(idleGroup?.querySelectorAll('path').length).toBe(2);
    } finally {
      dispose();
      host.remove();
    }
  });
});
