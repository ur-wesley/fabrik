import { afterEach, describe, expect, it } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasChatQueueItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { ChatQueueChips, type ChatQueueChipsProps } from './chat-queue-chips';

function item(
  id: string,
  body: string,
  position = 1,
  extra: Partial<CanvasChatQueueItem> = {},
): CanvasChatQueueItem {
  return {
    id,
    session_id: 's-1',
    body,
    attachments_json: '',
    source: 'user',
    position,
    created_at: '2026-01-01T00:00:00Z',
    ...extra,
  };
}

interface ChipCalls {
  readonly edit: [string, string][];
  readonly remove: string[];
  readonly steer: string[];
  resume: number;
}

let container: HTMLDivElement | undefined;
let dispose: (() => void) | undefined;

function mount(overrides: Partial<ChatQueueChipsProps> = {}): {
  readonly el: HTMLDivElement;
  readonly calls: ChipCalls;
} {
  const calls: ChipCalls = { edit: [], remove: [], steer: [], resume: 0 };
  const props: ChatQueueChipsProps = {
    items: [],
    paused: false,
    running: false,
    onEdit: (queueID, text) => {
      calls.edit.push([queueID, text]);
    },
    onRemove: (queueID) => {
      calls.remove.push(queueID);
    },
    onSteer: (queueID) => {
      calls.steer.push(queueID);
    },
    onResume: () => {
      calls.resume += 1;
    },
    ...overrides,
  };
  container = document.createElement('div');
  document.body.appendChild(container);
  dispose = render(() => <ChatQueueChips {...props} />, container);
  return { el: container, calls };
}

function button(el: HTMLElement, label: string): HTMLButtonElement | null {
  return el.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`);
}

function buttonByText(el: HTMLElement, label: string): HTMLButtonElement | undefined {
  return Array.from(el.querySelectorAll('button')).find(
    (entry) => entry.textContent?.trim() === label,
  );
}

function setInputValue(el: HTMLInputElement, value: string): void {
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

afterEach(() => {
  dispose?.();
  dispose = undefined;
  container?.remove();
  container = undefined;
});

describe('ChatQueueChips', () => {
  it('renders nothing for an empty queue', () => {
    const { el } = mount({ items: [] });
    expect(el.querySelector('[role="listitem"]')).toBeNull();
    expect(el.textContent?.trim() ?? '').toBe('');
  });

  it('renders one chip per item with a readable preview and its actions', () => {
    const long = 'a'.repeat(120);
    const { el } = mount({ items: [item('q-1', 'first message'), item('q-2', long, 2)] });

    const chips = el.querySelectorAll('[role="listitem"]');
    expect(chips.length).toBe(2);
    expect(chips[0]?.textContent).toContain('first message');
    expect(chips[1]?.textContent).toContain(long);
    expect(chips[1]?.querySelector('p')?.classList.contains('line-clamp-2')).toBe(true);

    expect(el.querySelectorAll('button[aria-label="Edit queued message"]').length).toBe(2);
    expect(el.querySelectorAll('button[aria-label="Remove queued message"]').length).toBe(2);
    expect(el.querySelectorAll('button[aria-label="Send now"]').length).toBe(2);
  });

  it('shows the paused count and a Resume button when the queue stopped while idle', () => {
    const { el, calls } = mount({
      items: [item('q-1', 'one'), item('q-2', 'two', 2)],
      paused: true,
      running: false,
    });

    expect(el.textContent).toContain('2 queued');
    const resume = buttonByText(el, 'Resume');
    expect(resume).not.toBeUndefined();
    resume?.click();
    expect(calls.resume).toBe(1);
  });

  it('hides the paused notice while a turn is running', () => {
    const { el } = mount({
      items: [item('q-1', 'one'), item('q-2', 'two', 2)],
      paused: true,
      running: true,
    });

    expect(el.textContent).not.toContain('2 queued');
    expect(buttonByText(el, 'Resume')).toBeUndefined();
  });

  it('sends an item now through onSteer', () => {
    const { el, calls } = mount({
      items: [item('q-1', 'one'), item('q-2', 'two', 2)],
      running: true,
    });

    const steerButtons = el.querySelectorAll<HTMLButtonElement>('button[aria-label="Send now"]');
    steerButtons[1]?.click();
    expect(calls.steer).toEqual(['q-2']);
  });

  it('removes an item through onRemove', () => {
    const { el, calls } = mount({ items: [item('q-1', 'one')] });

    button(el, 'Remove queued message')?.click();
    expect(calls.remove).toEqual(['q-1']);
  });

  it('edits an item with Enter and cancels with Escape when inline editing is used', () => {
    const { el, calls } = mount({ items: [item('q-1', 'first draft')] });

    button(el, 'Edit queued message')?.click();
    const input = el.querySelector<HTMLInputElement>('input');
    expect(input).not.toBeNull();
    expect(input?.value).toBe('first draft');

    setInputValue(input as HTMLInputElement, 'first draft edited');
    input?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    expect(calls.edit).toEqual([['q-1', 'first draft edited']]);
    expect(el.querySelector('input')).toBeNull();

    button(el, 'Edit queued message')?.click();
    const again = el.querySelector<HTMLInputElement>('input');
    setInputValue(again as HTMLInputElement, 'discard me');
    again?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(calls.edit.length).toBe(1);
    expect(el.querySelector('input')).toBeNull();
    expect(el.textContent).toContain('first draft');
  });

  it('shows continuation and attachment badges', () => {
    const { el } = mount({
      items: [
        item('auto-1', 'auto', 1, { source: 'continuation' }),
        item('q-1', 'with files', 2, {
          attachments_json: '[{"name":"a.png"},{"name":"b.txt"}]',
        }),
        item('q-2', 'one file', 3, { attachments_json: '[{"name":"a.png"}]' }),
      ],
    });

    expect(el.textContent).toContain('Auto-continue');
    expect(el.textContent).toContain('2 attachments');
    expect(el.textContent).toContain('1 attachment');
    expect(el.querySelectorAll('button[aria-label="Edit queued message"]').length).toBe(2);
  });

  it('folds the stack to three rows and toggles the rest', () => {
    const items = [1, 2, 3, 4, 5].map((position) =>
      item(`q-${position}`, `message ${position}`, position),
    );
    const { el } = mount({ items });

    expect(el.querySelectorAll('[role="listitem"]').length).toBe(3);
    buttonByText(el, 'Show 2 more queued')?.click();
    expect(el.querySelectorAll('[role="listitem"]').length).toBe(5);
    buttonByText(el, 'Show fewer')?.click();
    expect(el.querySelectorAll('[role="listitem"]').length).toBe(3);
  });

  it('reorders items up and down', () => {
    const reorders: [string, string][] = [];
    const items = [item('q-1', 'one', 1), item('q-2', 'two', 2), item('q-3', 'three', 3)];
    const { el } = mount({
      items,
      onReorder: (queueID, beforeQueueID) => reorders.push([queueID, beforeQueueID]),
    });

    const rows = el.querySelectorAll('[role="listitem"]');
    const firstUp = rows[0]?.querySelector<HTMLButtonElement>(
      'button[aria-label="Move queued message up"]',
    );
    expect(firstUp?.disabled).toBe(true);
    rows[0]
      ?.querySelector<HTMLButtonElement>('button[aria-label="Move queued message down"]')
      ?.click();
    rows[1]
      ?.querySelector<HTMLButtonElement>('button[aria-label="Move queued message up"]')
      ?.click();
    expect(reorders).toEqual([
      ['q-1', 'q-3'],
      ['q-2', 'q-1'],
    ]);
    const lastDown = rows[2]?.querySelector<HTMLButtonElement>(
      'button[aria-label="Move queued message down"]',
    );
    expect(lastDown?.disabled).toBe(true);
  });

  it('hands a queued message to composer editing when onBeginEdit is provided', () => {
    const began: string[] = [];
    let cancels = 0;
    const { el } = mount({
      items: [item('q-1', 'first'), item('q-2', 'second', 2)],
      onBeginEdit: (entry) => {
        began.push(entry.id);
      },
      editingQueueId: 'q-2',
      onCancelEdit: () => {
        cancels += 1;
      },
    });

    expect(el.textContent).toContain('Editing in composer');
    expect(el.querySelectorAll('button[aria-label="Edit queued message"]').length).toBe(1);
    buttonByText(el, 'Cancel')?.click();
    expect(cancels).toBe(1);

    dispose?.();
    container?.remove();
    const second = mount({
      items: [item('q-1', 'first')],
      onBeginEdit: (entry) => {
        began.push(entry.id);
      },
    });
    button(second.el, 'Edit queued message')?.click();
    expect(began).toEqual(['q-1']);
    expect(second.calls.edit).toEqual([]);
  });

  it('disables edit and explains why while a prompt blocks editing', () => {
    const { el } = mount({
      items: [item('q-1', 'one')],
      editBlockedReason: 'Answer the pending prompt to edit queued messages',
    });

    const edit = button(el, 'Edit queued message');
    expect(edit?.disabled).toBe(true);
  });

  it('flips the steer icon between steer and send states', () => {
    const steer = mount({
      items: [item('q-1', 'one')],
      running: true,
      canSteer: true,
    });
    expect(steer.el.querySelector('.i-mdi-subdirectory-arrow-right')).not.toBeNull();
    expect(steer.el.querySelector('.i-mdi-arrow-up')).toBeNull();
    dispose?.();
    container?.remove();

    const slash = mount({
      items: [item('q-1', '/compact')],
      running: true,
      canSteer: true,
    });
    expect(slash.el.querySelector('.i-mdi-arrow-up')).not.toBeNull();
    expect(slash.el.querySelector('.i-mdi-subdirectory-arrow-right')).toBeNull();
    dispose?.();
    container?.remove();

    const idle = mount({
      items: [item('q-1', 'one')],
      running: false,
      canSteer: true,
    });
    expect(idle.el.querySelector('.i-mdi-arrow-up')).not.toBeNull();
    expect(idle.el.querySelector('.i-mdi-subdirectory-arrow-right')).toBeNull();
  });
});
