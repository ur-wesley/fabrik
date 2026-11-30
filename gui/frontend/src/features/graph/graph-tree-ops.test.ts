import { describe, expect, it } from 'bun:test';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import {
  collectSubtreeIds,
  computeHiddenByFold,
  hasActiveChildren,
  recommendedPostBuildState,
} from './graph-tree-ops';

function makeThought(id: string, archivedAt = ''): CanvasThought {
  return {
    id,
    board_id: 'cb-1',
    branch_id: null,
    kind: 'task',
    title: id,
    body: '',
    issue_id: null,
    issue_repo: null,
    file_refs_json: '[]',
    meta_json: '{}',
    archived_at: archivedAt,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  };
}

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

function makeJob(id: string, status: string, finishedAt = ''): CanvasQueueJob {
  return {
    id,
    board_id: 'cb-1',
    repo_path: '/repo',
    thought_id: 't1',
    issue_id: '',
    title: 'build it',
    kind: 'build',
    lane: 'sequential',
    provider: 'opencode',
    model: 'claude',
    status,
    position: 0,
    log_text: '',
    diff_text: '',
    tokens_in: 0,
    tokens_out: 0,
    error_text: '',
    started_at: '2026-01-01T00:00:00Z',
    finished_at: finishedAt,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: finishedAt !== '' ? finishedAt : '2026-01-01T00:00:00Z',
    step_index: 0,
    wave: 0,
  };
}

describe('graph-tree-ops', () => {
  it('collects BFS subtree while ignoring rollup/context and cycles', () => {
    const edges = [
      makeEdge('root', 'a', 'leads_to'),
      makeEdge('a', 'b', 'implements'),
      makeEdge('b', 'a', 'blocks'),
      makeEdge('b', 'up', 'rollup'),
      makeEdge('ctx', 'a', 'context'),
      makeEdge('root', 'c', 'branch_of'),
    ];
    expect(collectSubtreeIds(edges, 'root')).toEqual(['root', 'a', 'c', 'b']);
    expect(collectSubtreeIds(edges, ' ')).toEqual([]);
  });

  it('computes hidden descendants and per-root counts ignoring archived nodes', () => {
    const thoughts = [
      makeThought('root'),
      makeThought('a'),
      makeThought('b'),
      makeThought('arch', '2026-01-02T00:00:00Z'),
    ];
    const edges = [makeEdge('root', 'a'), makeEdge('a', 'b'), makeEdge('a', 'arch')];
    const { hiddenIds, foldedCountByRoot } = computeHiddenByFold(
      thoughts,
      edges,
      new Set(['root']),
    );
    expect([...hiddenIds].toSorted()).toEqual(['a', 'b']);
    expect(foldedCountByRoot.get('root')).toBe(2);
    expect(hasActiveChildren('root', thoughts, edges)).toBe(true);
    expect(hasActiveChildren('b', thoughts, edges)).toBe(false);
  });

  it('determines recommended post-build state from jobs', () => {
    expect(recommendedPostBuildState([])).toBe('none');
    expect(
      recommendedPostBuildState([
        makeJob('1', 'done', '2026-01-01T01:00:00Z'),
        makeJob('2', 'running'),
      ]),
    ).toBe('none');
    expect(
      recommendedPostBuildState([
        makeJob('1', 'failed', '2026-01-01T01:00:00Z'),
        makeJob('2', 'done', '2026-01-01T02:00:00Z'),
      ]),
    ).toBe('done');
    expect(
      recommendedPostBuildState([
        makeJob('1', 'done', '2026-01-01T01:00:00Z'),
        makeJob('2', 'failed', '2026-01-01T02:00:00Z'),
      ]),
    ).toBe('failed');
    expect(recommendedPostBuildState([makeJob('1', 'cancelled', '2026-01-01T02:00:00Z')])).toBe(
      'failed',
    );
  });
});
