import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ChatTodoChecklist } from './chat-todo-checklist';
import type { ChatTodosState } from './chat-todos';

function activeState(): ChatTodosState {
  return {
    turnId: 'turn-1',
    finished: false,
    items: [
      { content: 'First task', status: 'pending' },
      { content: 'Second task', status: 'in_progress', activeForm: 'Doing second' },
      { content: 'Third task', status: 'completed' },
    ],
  };
}

describe('ChatTodoChecklist', () => {
  test('renders nothing when empty', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatTodoChecklist state={{ turnId: null, items: [], finished: false }} />,
      host,
    );
    try {
      expect(host.textContent?.trim() ?? '').toBe('');
      expect(host.querySelector('button')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('starts collapsed to one compact row with activeForm label and expands on click', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ChatTodoChecklist state={activeState()} />, host);
    try {
      expect(host.textContent).toContain('Doing second');
      expect(host.textContent).toContain('1/3');
      const trigger = host.querySelector('button');
      expect(trigger?.getAttribute('aria-expanded')).toBe('false');
      expect(host.querySelectorAll('ul li').length).toBe(0);

      trigger?.click();
      expect(trigger?.getAttribute('aria-expanded')).toBe('true');
      const items = Array.from(host.querySelectorAll('ul li'));
      expect(items.length).toBe(3);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('collapses to done/total done when finished', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const finished: ChatTodosState = {
      turnId: 'turn-1',
      finished: true,
      items: [
        { content: 'One', status: 'completed' },
        { content: 'Two', status: 'completed' },
      ],
    };
    const dispose = render(() => <ChatTodoChecklist state={finished} />, host);
    try {
      const summary = host.querySelector('[data-testid="todo-summary"]');
      expect(summary).not.toBeNull();
      expect(summary?.textContent).toContain('2/2 done');
      expect(host.textContent).toContain('Tasks');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('expands on click when finished', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const finished: ChatTodosState = {
      turnId: 'turn-1',
      finished: true,
      items: [
        { content: 'One', status: 'completed' },
        { content: 'Two', status: 'pending' },
      ],
    };
    const dispose = render(() => <ChatTodoChecklist state={finished} />, host);
    try {
      const trigger = host.querySelector('button');
      expect(trigger).not.toBeNull();
      trigger?.click();
      const items = Array.from(host.querySelectorAll('ul li'));
      expect(items.length).toBe(2);
      expect(host.textContent).toContain('One');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders cancelled items with strikethrough', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const state: ChatTodosState = {
      turnId: 'turn-1',
      finished: false,
      items: [{ content: 'Dropped', status: 'completed', cancelled: true }],
    };
    const dispose = render(() => <ChatTodoChecklist state={state} />, host);
    try {
      host.querySelector('button')?.click();
      expect(host.textContent).toContain('Dropped');
      const struck = host.querySelector('.line-through');
      expect(struck).not.toBeNull();
      expect(struck?.textContent).toContain('Dropped');
    } finally {
      dispose();
      host.remove();
    }
  });
});
