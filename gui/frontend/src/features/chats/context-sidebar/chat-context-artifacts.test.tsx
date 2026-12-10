import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasChatArtifact } from '../../../types/canvas';
import { ChatContextArtifacts } from './chat-context-artifacts';
import type { ContextArtifactItem } from './chat-artifacts-model';

function persistedArtifact(overrides: Partial<CanvasChatArtifact> = {}): CanvasChatArtifact {
  return {
    id: 'cca-1',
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
}

describe('ChatContextArtifacts', () => {
  test('starts collapsed with a zero summary and reveals the empty state on expand', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatContextArtifacts artifacts={[]} onOpenArtifact={() => {}} />,
      host,
    );
    try {
      expect(host.textContent).toContain('Artifacts');
      expect(host.textContent).toContain('0');
      const trigger = host.querySelector('button[aria-expanded]');
      expect(trigger?.getAttribute('aria-expanded')).toBe('false');
      expect(host.textContent).not.toContain('No artifacts yet');

      (trigger as HTMLButtonElement).click();
      expect(trigger?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent).toContain('No artifacts yet');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders plans walkthroughs diagrams and widgets with badges', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const items: readonly ContextArtifactItem[] = [
      {
        source: 'persisted',
        id: 'cca-plan',
        kind: 'plan',
        title: 'Demo Plan',
        subtitle: '.fabrik/specs/demo-plan.md',
        path: '.fabrik/specs/demo-plan.md',
        scope: 'repo',
        revision: 2,
        requestFeedback: true,
        updatedAt: '2026-12-01T11:00:00Z',
        artifact: persistedArtifact({
          id: 'cca-plan',
          title: 'Demo Plan',
          path: '.fabrik/specs/demo-plan.md',
          revision: 2,
          request_feedback: true,
        }),
      },
      {
        source: 'persisted',
        id: 'cca-walk',
        kind: 'walkthrough',
        title: 'Ship Walkthrough',
        subtitle: 'walkthrough.md',
        path: 'walkthrough.md',
        scope: 'repo',
        revision: 1,
        requestFeedback: false,
        updatedAt: '2026-12-01T10:30:00Z',
        artifact: persistedArtifact({
          id: 'cca-walk',
          kind: 'walkthrough',
          title: 'Ship Walkthrough',
          path: 'walkthrough.md',
        }),
      },
      {
        source: 'inline',
        id: 'inline:t-1:0:diagram',
        kind: 'diagram',
        title: 'Sequence diagram',
        subtitle: 'Mermaid · in chat',
        anchorId: 't-1',
        updatedAt: '2026-12-01T10:20:00Z',
      },
      {
        source: 'inline',
        id: 'inline:t-1:1:widget',
        kind: 'widget',
        title: 'Board Stats',
        subtitle: 'Widget · in chat',
        anchorId: 't-1',
        updatedAt: '2026-12-01T10:21:00Z',
      },
    ];
    const dispose = render(
      () => <ChatContextArtifacts artifacts={items} onOpenArtifact={() => {}} />,
      host,
    );
    try {
      expect(host.textContent).toContain('Artifacts');
      expect(host.textContent).toContain('4');
      expect(host.querySelector('button[aria-expanded]')?.getAttribute('aria-expanded')).toBe(
        'true',
      );
      expect(host.textContent).toContain('Demo Plan');
      expect(host.textContent).toContain('Ship Walkthrough');
      expect(host.textContent).toContain('Sequence diagram');
      expect(host.textContent).toContain('Board Stats');
      expect(host.textContent).toContain('v2');
      expect(host.textContent).toContain('Review');
      expect(host.textContent).toContain('Plan');
      expect(host.textContent).toContain('Walkthrough');
      expect(host.textContent).toContain('Diagram');
      expect(host.textContent).toContain('Widget');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('click invokes onOpenArtifact with the item', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const items: readonly ContextArtifactItem[] = [
      {
        source: 'live',
        id: 'live:ev-1:docs/guide.md',
        kind: 'doc',
        title: 'Guide',
        subtitle: 'docs/guide.md',
        path: 'docs/guide.md',
        requestFeedback: false,
        updatedAt: '2026-12-01T10:00:00Z',
      },
    ];
    const opened: ContextArtifactItem[] = [];
    const dispose = render(
      () => <ChatContextArtifacts artifacts={items} onOpenArtifact={(item) => opened.push(item)} />,
      host,
    );
    try {
      const btn = host.querySelector('ul li button');
      expect(btn).not.toBeNull();
      (btn as HTMLButtonElement).click();
      expect(opened.length).toBe(1);
      expect(opened[0]?.title).toBe('Guide');
    } finally {
      dispose();
      host.remove();
    }
  });
});
