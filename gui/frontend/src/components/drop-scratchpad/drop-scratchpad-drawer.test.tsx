import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import {
  removeSharedTriageSuggestion,
  setSharedTriageSuggestions,
  sharedTriageSuggestionsForBoard,
} from '../../stores/drop-store';
import type { DropItem } from '../../types/drop';
import { DropCard } from './drop-card';
import { DropScratchpadDrawer, readDroppedEntries } from './drop-scratchpad-drawer';

function makeDropItem(overrides: Partial<DropItem> = {}): DropItem {
  return {
    id: 'dp-1',
    project_id: 'proj-1',
    board_id: 'b-1',
    body: 'Verify edge routing',
    kind: 'note',
    source: 'user',
    tags_json: '[]',
    status: 'unsorted',
    target_thought_id: '',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

describe('Drop shared triage store', () => {
  test('stores, scopes by board, and removes consumed triage suggestions', () => {
    setSharedTriageSuggestions('b-1', [
      {
        drop_item_id: 'dp-1',
        action: 'create',
        target_thought_id: '',
        target_branch_id: '',
        group_with: [],
        rationale: 'Test',
        confidence: 0.9,
      },
    ]);
    expect(sharedTriageSuggestionsForBoard('b-1')).toHaveLength(1);
    expect(sharedTriageSuggestionsForBoard('b-2')).toHaveLength(0);

    removeSharedTriageSuggestion('dp-1');
    expect(sharedTriageSuggestionsForBoard('b-1')).toHaveLength(0);
  });
});

describe('DropCard and DropScratchpadDrawer UX', () => {
  test('DropCard keeps body uncluttered with a 3-dot actions menu and supports multi-line text', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let edits = 0;
    const item = makeDropItem({ body: 'First line\nSecond line' });

    const dispose = render(
      () => (
        <ul>
          <DropCard
            item={item}
            editing={false}
            onToggleScope={() => {}}
            onStartEdit={() => (edits += 1)}
            onSaveEdit={() => {}}
            onCancelEdit={() => {}}
            onSelect={() => {}}
            onPromote={() => {}}
            onCopy={() => {}}
            onDelete={() => {}}
            onDragStart={() => {}}
          />
        </ul>
      ),
      host,
    );
    try {
      const editBtn = host.querySelector<HTMLButtonElement>('button[aria-label="Edit drop dp-1"]');
      const menuBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Actions for drop dp-1"]',
      );
      expect(editBtn).not.toBeNull();
      expect(menuBtn).not.toBeNull();
      // Inline copy/delete/promote buttons are moved to the 3-dot & context menus.
      expect(host.querySelector('button[aria-label="Copy drop dp-1"]')).toBeNull();
      expect(host.querySelector('button[aria-label="Delete drop dp-1"]')).toBeNull();
      expect(host.querySelector('button[aria-label="Send drop dp-1 to Graph"]')).toBeNull();
      expect(host.textContent).toContain('First line\nSecond line');

      editBtn?.click();
      expect(edits).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('Clear button hides when 0 unsorted items exist and pin toggles overlay mode', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const triagedOnly = [makeDropItem({ status: 'triaged' })];

    const dispose = render(
      () => <DropScratchpadDrawer items={triagedOnly} open={true} onClearAll={() => {}} />,
      host,
    );
    try {
      const clearBtn = host.querySelector('button[aria-label="Clear all drops"]');
      expect(clearBtn).toBeNull();

      const pinBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Float drop drawer"]',
      );
      expect(pinBtn).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('readDroppedEntries preserves desktop file paths and small text file contents', async () => {
    const textFile = new File(['hello constraint'], 'notes.md', { type: 'text/markdown' });
    const desktopFile = new File(['binary'], 'spec.pdf', { type: 'application/pdf' });
    Reflect.set(desktopFile, 'path', 'C:\\repo\\docs\\spec.pdf');

    const entries = await readDroppedEntries('  inline thought  ', [textFile, desktopFile]);
    expect(entries).toEqual([
      'inline thought',
      '[notes.md]\nhello constraint',
      '@C:\\repo\\docs\\spec.pdf',
    ]);
  });

  test('quick capture uses Textarea where Enter submits and Shift+Enter keeps newline', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const created: string[] = [];

    const dispose = render(
      () => (
        <DropScratchpadDrawer
          items={[]}
          open={true}
          onCreate={(body) => {
            created.push(body);
          }}
        />
      ),
      host,
    );
    try {
      const textarea = host.querySelector<HTMLTextAreaElement>(
        'textarea[aria-label="Quick capture drop"]',
      );
      expect(textarea).not.toBeNull();
      if (textarea !== null) {
        textarea.value = 'Line 1\nLine 2';
        textarea.dispatchEvent(new window.Event('input', { bubbles: true }));

        textarea.dispatchEvent(
          new window.KeyboardEvent('keydown', { key: 'Enter', shiftKey: true, bubbles: true }),
        );
        expect(created).toEqual([]);

        textarea.dispatchEvent(
          new window.KeyboardEvent('keydown', { key: 'Enter', shiftKey: false, bubbles: true }),
        );
        expect(created).toEqual(['Line 1\nLine 2']);
      }
    } finally {
      dispose();
      host.remove();
    }
  });
});
