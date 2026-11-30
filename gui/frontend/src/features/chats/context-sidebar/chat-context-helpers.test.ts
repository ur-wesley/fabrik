import { describe, expect, test } from 'bun:test';
import type { CanvasACPSession, CanvasChatMessage, CanvasThought } from '../../../types/canvas';
import {
  collectUnifiedContextFiles,
  estimateMessagesTokens,
  resolveBranchConstraints,
  resolveScopedThoughts,
} from './chat-context-helpers';

const makeThought = (partial: Partial<CanvasThought> & { id: string }): CanvasThought => ({
  id: partial.id,
  board_id: partial.board_id ?? 'b1',
  branch_id: partial.branch_id ?? 'br1',
  kind: partial.kind ?? 'idea',
  title: partial.title ?? partial.id,
  body: partial.body ?? '',
  issue_id: partial.issue_id ?? '',
  issue_repo: partial.issue_repo ?? '',
  file_refs_json: partial.file_refs_json ?? '[]',
  meta_json: partial.meta_json ?? '{}',
  archived_at: '',
  created_at: '2026-11-24T00:00:00Z',
  updated_at: '2026-11-24T00:00:00Z',
});

describe('chat-context-helpers', () => {
  test('resolves multi-thought scope_json and branch constraints', () => {
    const t1 = makeThought({ id: 't1', branch_id: 'br1', file_refs_json: '["src/a.ts"]' });
    const t2 = makeThought({ id: 't2', branch_id: 'br1', file_refs_json: '["src/b.ts"]' });
    const c1 = makeThought({ id: 'c1', kind: 'constraint', branch_id: 'br1', title: 'No deps' });
    const c2 = makeThought({
      id: 'c2',
      kind: 'constraint',
      branch_id: 'br2',
      title: 'Other branch',
    });

    const sess = {
      id: 'cas-1',
      board_id: 'b1',
      provider: 'opencode',
      model: 'claude-sonnet-4',
      scope_json: '["t1","t2"]',
    } as CanvasACPSession;

    const scoped = resolveScopedThoughts(sess, null, [t1, t2, c1, c2]);
    expect(scoped.map((t) => t.id)).toEqual(['t1', 't2']);

    const constraints = resolveBranchConstraints(scoped, [t1, t2, c1, c2]);
    expect(constraints.map((t) => t.id)).toEqual(['c1']);
  });

  test('collects and deduplicates thought refs, @mentions, and attachments', () => {
    const t1 = makeThought({ id: 't1', file_refs_json: '["src/a.ts","src/shared.ts"]' });
    const messages = [
      {
        id: 'm1',
        session_id: 'cas-1',
        role: 'user',
        body: 'Check @src/shared.ts and @src/new.go please',
        attachments_json: JSON.stringify([{ name: 'trace.log' }]),
        created_at: '2026-11-24T00:00:00Z',
      },
    ] as CanvasChatMessage[];

    const files = collectUnifiedContextFiles([t1], messages);
    expect(files).toEqual([
      { path: 'src/a.ts', source: 'thought' },
      { path: 'src/shared.ts', source: 'thought' },
      { path: 'src/new.go', source: 'mention' },
      { path: 'trace.log', source: 'attachment' },
    ]);

    expect(estimateMessagesTokens(messages)).toBe(Math.ceil((messages[0]?.body ?? '').length / 4));
  });
});
