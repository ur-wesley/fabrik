import { describe, expect, spyOn, test } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { STORAGE_HOME_DISMISSED_CHANGESETS_KEY } from '../../core/constants';
import { removeKey } from '../../core/storage';
import { api } from '../../lib/api';
import type { HomeChangeSet } from '../../types/home';
import { ChangeSetCard, ChangeSetCardView } from './change-set-card';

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
          onDismiss={() => {}}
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
          onDismiss={() => {}}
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

  test('renders recent applied sets with Undo and Dismiss and calls callbacks with the id', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const undone: string[] = [];
    const dismissed: string[] = [];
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
          onDismiss={(id) => dismissed.push(id)}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Applied');
      expect(host.textContent).toContain('Add project demo');
      buttonByText(host, 'Undo')?.click();
      expect(undone).toEqual(['cs_2']);

      const dismissBtn = host.querySelector<HTMLButtonElement>('button[aria-label="Dismiss"]');
      expect(dismissBtn).not.toBeNull();
      dismissBtn?.click();
      expect(dismissed).toEqual(['cs_2']);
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
          onDismiss={() => {}}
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

  test('dismissing a recent Applied card hides it immediately and across remounts', async () => {
    removeKey(STORAGE_HOME_DISMISSED_CHANGESETS_KEY);
    const recent: HomeChangeSet = {
      id: 'cs_quickreach_1',
      created_at: new Date().toISOString(),
      status: 'applied',
      changes: [
        {
          op: 'quickreach.add',
          summary: 'Quick Reach › add "Cursor"',
          risk: 'additive',
          status: 'applied',
          undo: { op: 'quickreach.remove', args: { id: 'qr-1' } },
        },
      ],
    };
    const spy = spyOn(api, 'homeListChangeSets').mockImplementation(() =>
      fromPromise(Promise.resolve([recent]), (e) => e as Error),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose1 = render(() => <ChangeSetCard />, host);
    try {
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(host.querySelector('[data-testid="change-set-card"]')).not.toBeNull();

      const dismissBtn = host.querySelector<HTMLButtonElement>('button[aria-label="Dismiss"]');
      expect(dismissBtn).not.toBeNull();
      dismissBtn?.click();

      expect(host.querySelector('[data-testid="change-set-card"]')).toBeNull();
    } finally {
      dispose1();
      host.remove();
    }

    const host2 = document.createElement('div');
    document.body.appendChild(host2);
    const dispose2 = render(() => <ChangeSetCard />, host2);
    try {
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(host2.querySelector('[data-testid="change-set-card"]')).toBeNull();
    } finally {
      dispose2();
      host2.remove();
      spy.mockRestore();
      removeKey(STORAGE_HOME_DISMISSED_CHANGESETS_KEY);
    }
  });
});
