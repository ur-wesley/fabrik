import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { HomeChangeSet } from '../../types/home';
import { ChangeSetCardView } from './change-set-card';

function pendingSet(): HomeChangeSet {
  return {
    id: 'cs_1',
    created_at: '2026-11-29T10:00:00Z',
    status: 'pending',
    changes: [
      { op: 'project.add', summary: 'Add project demo', risk: 'additive', status: 'pending' },
      {
        op: 'settings.set',
        summary: 'Change default model',
        risk: 'change',
        status: 'pending',
      },
    ],
  };
}

function buttonByText(host: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(host.querySelectorAll('button')).find((b) => b.textContent?.trim() === text);
}

describe('ChangeSetCardView', () => {
  test('renders pending change rows with Apply and Discard, and Apply reports the id', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const applied: string[] = [];

    const dispose = render(
      () => (
        <ChangeSetCardView
          pending={[pendingSet()]}
          recent={[]}
          onApply={(id) => applied.push(id)}
          onDiscard={() => {}}
          onUndo={() => {}}
        />
      ),
      host,
    );
    try {
      const card = host.querySelector('[data-testid="change-set-card"]');
      expect(card).not.toBeNull();
      expect(host.textContent).toContain('Proposed changes');
      expect(host.textContent).toContain('Add project demo');
      expect(host.textContent).toContain('Change default model');
      expect(host.textContent).toContain('+');
      expect(host.textContent).toContain('~');

      const applyBtn = buttonByText(host, 'Apply');
      expect(applyBtn).toBeDefined();
      expect(buttonByText(host, 'Discard')).toBeDefined();
      applyBtn?.click();
      expect(applied).toEqual(['cs_1']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('proposed list shows only pending changes; applied ones go under Already applied', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const mixed: HomeChangeSet = {
      id: 'cs_mixed',
      created_at: '2026-11-29T10:00:00Z',
      status: 'pending',
      changes: [
        { op: 'note.add', summary: 'Ran immediately note', risk: 'additive', status: 'applied' },
        { op: 'project.add', summary: 'Staged project', risk: 'additive', status: 'pending' },
      ],
    };

    const dispose = render(
      () => (
        <ChangeSetCardView
          pending={[mixed]}
          recent={[]}
          onApply={() => {}}
          onDiscard={() => {}}
          onUndo={() => {}}
        />
      ),
      host,
    );
    try {
      const proposed = host.querySelector('[data-testid="proposed-changes"]');
      expect(proposed?.textContent).toContain('Staged project');
      expect(proposed?.textContent).not.toContain('Ran immediately note');
      expect(host.textContent).toContain('Already applied');
      expect(host.textContent).toContain('Ran immediately note');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders recent applied sets with Undo and calls onUndo with the id', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const undone: string[] = [];
    const recent: HomeChangeSet = {
      id: 'cs_2',
      created_at: '2026-11-29T10:00:00Z',
      status: 'applied',
      changes: [
        {
          op: 'project.add',
          summary: 'Add project demo',
          risk: 'additive',
          status: 'applied',
          undo: { op: 'project.remove', args: {} },
        },
      ],
    };

    const dispose = render(
      () => (
        <ChangeSetCardView
          pending={[]}
          recent={[recent]}
          onApply={() => {}}
          onDiscard={() => {}}
          onUndo={(id) => undone.push(id)}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Applied');
      expect(host.textContent).toContain('Add project demo');
      buttonByText(host, 'Undo')?.click();
      expect(undone).toEqual(['cs_2']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders nothing when both lists are empty', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <ChangeSetCardView
          pending={[]}
          recent={[]}
          onApply={() => {}}
          onDiscard={() => {}}
          onUndo={() => {}}
        />
      ),
      host,
    );
    try {
      expect(host.querySelector('[data-testid="change-set-card"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
