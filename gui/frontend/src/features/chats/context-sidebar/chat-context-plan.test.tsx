import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasEdge, CanvasThought } from '../../../types/canvas';
import { deriveThreadBuildState, type ThreadBuildState } from '../build-flow/build-flow-model';
import { ChatContextPlan } from './chat-context-plan';

function thought(id: string, title: string, kind = 'task'): CanvasThought {
  return {
    id,
    board_id: 'b1',
    kind,
    title,
    body: '',
    meta_json: '',
    created_at: '',
    updated_at: '',
  } as unknown as CanvasThought;
}

function emptyState(): ThreadBuildState {
  return deriveThreadBuildState({
    rootId: null,
    thoughts: [],
    edges: [],
    jobs: [],
    pendingPatchCount: 0,
  });
}

describe('ChatContextPlan component', () => {
  test('shows the empty state and disables actions when there is no root', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatContextPlan state={emptyState()} onOpenThought={() => {}} onOpenGantt={() => {}} />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('No plan yet. Type /plan or ask the agent to draft one.');
      const buttons = Array.from(host.querySelectorAll('button'));
      const canvasBtn = buttons.find((b) => b.textContent?.includes('Show on Canvas'));
      const ganttBtn = buttons.find((b) => b.textContent?.includes('Gantt'));
      expect(canvasBtn?.disabled).toBe(true);
      expect(ganttBtn?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders subtree rows root first and opens a thought on click', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const opened: string[] = [];
    const edges = [
      { id: 'e1', from_id: 'root', to_id: 'child', kind: 'leads_to' },
    ] as unknown as readonly CanvasEdge[];
    const state = deriveThreadBuildState({
      rootId: 'root',
      thoughts: [thought('root', 'Plan root', 'spec'), thought('child', 'Build the thing')],
      edges,
      jobs: [],
      pendingPatchCount: 0,
    });
    const dispose = render(
      () => (
        <ChatContextPlan
          state={state}
          onOpenThought={(id) => opened.push(id)}
          onOpenGantt={() => {}}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).not.toContain('No plan yet');
      const rows = Array.from(host.querySelectorAll('ul li'));
      expect(rows.length).toBe(2);
      expect(rows[0]?.textContent).toContain('Plan root');
      expect(rows[1]?.textContent).toContain('Build the thing');
      const childBtn = rows[1]?.querySelector('button');
      childBtn?.click();
      expect(opened).toEqual(['child']);
    } finally {
      dispose();
      host.remove();
    }
  });
});
