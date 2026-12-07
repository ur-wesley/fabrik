import { afterEach, describe, expect, it } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasChatQueueItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { ChatQueueChips, type ChatQueueChipsProps } from './chat-queue-chips';

function item(id: string, body: string, position = 1): CanvasChatQueueItem {
  return {
    id,
    session_id: 's-1',
    body,
    attachments_json: '',
    source: 'user',
    position,
    created_at: '2026-01-01T00:00:00Z',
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

  it('renders one chip per item with the first 80 characters and its actions', () => {
    const long = 'a'.repeat(120);
    const { el } = mount({ items: [item('q-1', 'first message'), item('q-2', long, 2)] });

    const chips = el.querySelectorAll('[role="listitem"]');
    expect(chips.length).toBe(2);
    expect(chips[0]?.textContent).toContain('first message');
    expect(chips[1]?.textContent).toContain('a'.repeat(80));
    expect(chips[1]?.textContent).not.toContain('a'.repeat(81));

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
    const resume = Array.from(el.querySelectorAll('button')).find(
      (entry) => entry.textContent?.trim() === 'Resume',
    );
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
    expect(
      Array.from(el.querySelectorAll('button')).some(
        (entry) => entry.textContent?.trim() === 'Resume',
      ),
    ).toBe(false);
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

  it('edits an item with Enter and cancels with Escape', () => {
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
});
