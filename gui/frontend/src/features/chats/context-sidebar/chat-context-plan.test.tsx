import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasChatArtifact, CanvasEdge, CanvasThought } from '../../../types/canvas';
import { deriveThreadBuildState, type ThreadBuildState } from '../build-flow/build-flow-model';
import type { ContextArtifactItem } from './chat-artifacts-model';
import { ChatContextPlan } from './chat-context-plan';

function planDoc(id: string, overrides: Partial<CanvasChatArtifact> = {}): ContextArtifactItem {
  const artifact: CanvasChatArtifact = {
    id,
    session_id: 'cas-1',
    message_id: 'm-1',
    kind: 'plan',
    title: 'Demo Plan',
    summary: '',
    path: '.fabrik/specs/demo-plan.md',
    abs_path: '/repo/.fabrik/specs/demo-plan.md',
    scope: 'repo',
    mime_type: 'text/markdown',
    request_feedback: false,
    revision: 1,
    created_at: '2026-12-01T10:00:00Z',
    updated_at: '2026-12-01T10:00:00Z',
    ...overrides,
  };
  return {
    source: 'persisted',
    id: artifact.id,
    kind: 'plan',
    title: artifact.title,
    subtitle: artifact.path,
    path: artifact.path,
    scope: artifact.scope,
    revision: artifact.revision,
    requestFeedback: artifact.request_feedback,
    updatedAt: artifact.updated_at,
    artifact,
  };
}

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
      // Empty plan starts collapsed; the trigger reveals the empty state.
      const trigger = host.querySelector('button[aria-expanded]');
      expect(trigger?.getAttribute('aria-expanded')).toBe('false');
      expect(host.textContent).not.toContain('No plan yet');
      (trigger as HTMLButtonElement).click();
      expect(trigger?.getAttribute('aria-expanded')).toBe('true');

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

  test('renders linked plan documents alongside Canvas nodes', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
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
    const opened: ContextArtifactItem[] = [];
    const dispose = render(
      () => (
        <ChatContextPlan
          state={state}
          onOpenThought={() => {}}
          onOpenGantt={() => {}}
          planArtifacts={[planDoc('cca-plan')]}
          onOpenArtifact={(item) => opened.push(item)}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Plan documents');
      expect(host.textContent).toContain('Demo Plan');
      expect(host.textContent).toContain('Plan root');
      expect(host.textContent).not.toContain('No plan yet');
      const docBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Demo Plan'),
      );
      docBtn?.click();
      expect(opened.length).toBe(1);
      expect(opened[0]?.title).toBe('Demo Plan');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders plan documents without Canvas nodes and hides the empty state', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatContextPlan
          state={emptyState()}
          onOpenThought={() => {}}
          onOpenGantt={() => {}}
          planArtifacts={[
            planDoc('cca-v2', { revision: 2, request_feedback: true, title: 'Spec V2' }),
          ]}
          onOpenArtifact={() => {}}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Plan documents');
      expect(host.textContent).toContain('Spec V2');
      expect(host.textContent).toContain('v2');
      expect(host.textContent).toContain('Review');
      expect(host.textContent).not.toContain('No plan yet');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders Agent tasks section when agentTodos provided', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatContextPlan
          state={emptyState()}
          onOpenThought={() => {}}
          onOpenGantt={() => {}}
          agentTodos={[
            { content: 'First', status: 'pending' },
            { content: 'Second', status: 'in_progress', activeForm: 'Doing second' },
            { content: 'Dropped', status: 'completed', cancelled: true },
          ]}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Agent tasks');
      expect(host.textContent).toContain('Doing second');
      expect(host.textContent).toContain('Dropped');
      expect(host.textContent).not.toContain('No plan yet');
      const struck = host.querySelector('.line-through');
      expect(struck).not.toBeNull();
      expect(struck?.textContent).toContain('Dropped');
    } finally {
      dispose();
      host.remove();
    }
  });
});
