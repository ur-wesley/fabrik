import { describe, expect, test } from 'bun:test';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import type { CanvasTodoItem } from '../../types/canvas';
import {
  applyTodosEvent,
  EMPTY_CHAT_TODOS,
  finishTodos,
  normalizeTodoItems,
  summarizeTodos,
  todosFromHistory,
} from './chat-todos';

function todo(overrides: Partial<CanvasTodoItem> = {}): CanvasTodoItem {
  return {
    id: 't-1',
    content: 'Write tests',
    active_form: 'Writing tests',
    status: 'pending',
    priority: 'high',
    ...overrides,
  };
}

function streamEvent(overrides: Partial<AgentStreamEvent> = {}): AgentStreamEvent {
  return {
    id: 'ev-1',
    kind: 'text',
    body: 'hello',
    ...overrides,
  };
}

describe('normalizeTodoItems', () => {
  test('normalizes pending, in_progress and completed while preserving fields', () => {
    const out = normalizeTodoItems([
      todo({ id: 'a', content: 'First', status: 'pending', priority: 'low' }),
      todo({ id: 'b', content: 'Second', active_form: 'Doing second', status: 'in_progress' }),
      todo({ id: 'c', content: 'Third', status: 'completed', cancelled: true }),
    ]);
    expect(out).toHaveLength(3);
    expect(out[0]?.status).toBe('pending');
    expect(out[1]?.status).toBe('in_progress');
    expect(out[1]?.activeForm).toBe('Doing second');
    expect(out[2]?.status).toBe('completed');
    expect(out[2]?.cancelled).toBe(true);
    expect(out[0]?.priority).toBe('low');
  });

  test('skips empty content and maps unknown status to pending', () => {
    const out = normalizeTodoItems([
      todo({ content: '   ' }),
      todo({ content: 'Keep me', status: 'weird' }),
    ]);
    expect(out).toHaveLength(1);
    expect(out[0]?.content).toBe('Keep me');
    expect(out[0]?.status).toBe('pending');
  });

  test('returns empty for nullish input', () => {
    expect(normalizeTodoItems(null)).toEqual([]);
    expect(normalizeTodoItems(undefined)).toEqual([]);
  });
});

describe('applyTodosEvent', () => {
  test('replaces items on the active turn', () => {
    const first = applyTodosEvent(EMPTY_CHAT_TODOS, 'turn-1', [todo({ content: 'One' })]);
    expect(first.turnId).toBe('turn-1');
    expect(first.items).toHaveLength(1);
    const second = applyTodosEvent(first, 'turn-1', [
      todo({ content: 'One' }),
      todo({ content: 'Two', status: 'completed' }),
    ]);
    expect(second.items).toHaveLength(2);
    expect(second.finished).toBe(false);
  });

  test('ignores late events for a finished turn', () => {
    const active = applyTodosEvent(EMPTY_CHAT_TODOS, 'turn-1', [todo({ content: 'One' })]);
    const finished = finishTodos(active, 'turn-1');
    const late = applyTodosEvent(finished, 'turn-1', [todo({ content: 'Late' })]);
    expect(late).toBe(finished);
    expect(late.items[0]?.content).toBe('One');
  });

  test('resets on a new turn id and clears on explicit empty array', () => {
    const active = applyTodosEvent(EMPTY_CHAT_TODOS, 'turn-1', [todo({ content: 'One' })]);
    const reset = applyTodosEvent(active, 'turn-2', [todo({ content: 'Fresh' })]);
    expect(reset.turnId).toBe('turn-2');
    expect(reset.items[0]?.content).toBe('Fresh');
    const cleared = applyTodosEvent(reset, 'turn-2', []);
    expect(cleared.items).toEqual([]);
    expect(cleared.turnId).toBe('turn-2');
  });

  test('keeps previous state for nullish payloads', () => {
    const active = applyTodosEvent(EMPTY_CHAT_TODOS, 'turn-1', [todo({ content: 'One' })]);
    expect(applyTodosEvent(active, 'turn-1', null)).toBe(active);
    expect(applyTodosEvent(active, 'turn-1', undefined)).toBe(active);
  });
});

describe('finishTodos', () => {
  test('marks finished and keeps mismatched turns untouched', () => {
    const active = applyTodosEvent(EMPTY_CHAT_TODOS, 'turn-1', [todo({ content: 'One' })]);
    const done = finishTodos(active, 'turn-1');
    expect(done.finished).toBe(true);
    expect(finishTodos(active, 'turn-2')).toBe(active);
  });
});

describe('todosFromHistory', () => {
  test('hydrates the latest turn todos with finished flag', () => {
    const events: readonly AgentStreamEvent[] = [
      streamEvent({ id: 'u1', kind: 'text', label: 'You', role: 'user', body: 'Go' }),
      streamEvent({ id: 't1', kind: 'todos', todos: [todo({ content: 'A' })] }),
    ];
    const live = todosFromHistory(events, true);
    expect(live.items).toHaveLength(1);
    expect(live.finished).toBe(false);
    const done = todosFromHistory(events, false);
    expect(done.finished).toBe(true);
    expect(done.turnId).toBe('history');
  });

  test('returns empty when a newer user turn has no todos yet while streaming', () => {
    const events: readonly AgentStreamEvent[] = [
      streamEvent({ id: 'u1', kind: 'text', label: 'You', role: 'user', body: 'First' }),
      streamEvent({ id: 't1', kind: 'todos', todos: [todo({ content: 'A' })] }),
      streamEvent({ id: 'u2', kind: 'text', label: 'You', role: 'user', body: 'Second' }),
    ];
    expect(todosFromHistory(events, true)).toEqual(EMPTY_CHAT_TODOS);
    expect(todosFromHistory(events, false)).toEqual(EMPTY_CHAT_TODOS);
  });

  test('preserves cancelled items from history', () => {
    const events: readonly AgentStreamEvent[] = [
      streamEvent({
        id: 't1',
        kind: 'todos',
        todos: [todo({ content: 'Old', status: 'completed', cancelled: true })],
      }),
    ];
    const state = todosFromHistory(events, false);
    expect(state.items[0]?.cancelled).toBe(true);
  });
});

describe('summarizeTodos', () => {
  test('counts done and picks the active label', () => {
    const summary = summarizeTodos([
      { content: 'One', status: 'completed' },
      { content: 'Two', status: 'in_progress', activeForm: 'Doing two' },
      { content: 'Three', status: 'pending' },
    ]);
    expect(summary.done).toBe(1);
    expect(summary.total).toBe(3);
    expect(summary.activeLabel).toBe('Doing two');
  });

  test('falls back to content and null when nothing is active', () => {
    expect(summarizeTodos([{ content: 'Plain', status: 'in_progress' }]).activeLabel).toBe('Plain');
    expect(summarizeTodos([{ content: 'Done', status: 'completed' }]).activeLabel).toBe(null);
  });
});
