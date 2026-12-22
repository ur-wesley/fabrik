import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import type { DelegatedTask } from '../../types/canvas/control-plane';
import { DelegatedThreadCard } from './delegated-thread-card';

function finishCollapseAnimation(host: HTMLElement): void {
  const body = host.querySelector('[data-testid="delegated-thread-body"]');
  if (body !== null && body.hasAttribute('data-closed')) {
    const ev = new Event('animationend');
    Object.defineProperty(ev, 'animationName', { value: '' });
    body.dispatchEvent(ev);
  }
}

function task(overrides: Partial<DelegatedTask> = {}): DelegatedTask {
  return {
    id: 'task-1',
    parent_session_id: 'parent-1',
    child_session_id: 'child-1',
    board_id: 'board-1',
    agent: 'builder',
    provider: 'opencode',
    model: 'big',
    isolation: 'shared',
    status: 'running',
    summary: 'Building the feature cards.',
    delivered_generation: 0,
    created_at: '2026-12-06T10:00:00Z',
    updated_at: '2026-12-06T10:01:00Z',
    ...overrides,
  };
}

afterEach(() => {
  document.body.innerHTML = '';
});

describe('DelegatedThreadCard', () => {
  test('renders status, provider pill, isolation badge and activity', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const tasks = [
      task(),
      task({
        id: 'task-2',
        agent: 'researcher',
        provider: 'claude',
        model: 'sonnet',
        isolation: 'worktree',
        worktree_path: '/repo/.fabrik/worktrees/chat-abc',
        status: 'failed',
        summary: '',
        error_text: 'Child turn failed.',
      }),
    ];
    const dispose = render(
      () => <DelegatedThreadCard boardId="board-1" parentSessionId="parent-1" tasks={tasks} />,
      host,
    );
    try {
      expect(host.querySelector('[data-testid="delegated-thread-card"]')).not.toBeNull();
      expect(host.textContent ?? '').toContain('builder');
      expect(host.textContent ?? '').toContain('opencode · big');
      expect(host.textContent ?? '').toContain('Shared');
      expect(host.textContent ?? '').toContain('Worktree');
      expect(host.textContent ?? '').toContain('running');
      expect(host.textContent ?? '').toContain('failed');
      expect(host.textContent ?? '').toContain('Building the feature cards.');
      expect(host.textContent ?? '').toContain('Child turn failed.');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('invokes inspect and calls cancelChatDelegate for running tasks', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const seen: DelegatedTask[] = [];
    let cancelled = '';
    const cancelSpy = spyOn(api, 'cancelChatDelegate').mockImplementation(
      (_boardId: string, taskId: string) => {
        cancelled = taskId;
        return okAsync(undefined);
      },
    );
    const dispose = render(
      () => (
        <DelegatedThreadCard
          boardId="board-1"
          parentSessionId="parent-1"
          tasks={[task()]}
          onInspect={(entry) => {
            seen.push(entry);
          }}
        />
      ),
      host,
    );
    try {
      const inspect = host.querySelector('button[aria-label="Inspect delegated task builder"]');
      expect(inspect).not.toBeNull();
      (inspect as HTMLButtonElement).click();
      expect(seen.map((entry) => entry.id)).toEqual(['task-1']);
      const cancel = host.querySelector('button[aria-label="Cancel delegated task builder"]');
      expect(cancel).not.toBeNull();
      (cancel as HTMLButtonElement).click();
      await new Promise((resolve) => setTimeout(resolve, 0));
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(cancelled).toBe('task-1');
    } finally {
      dispose();
      host.remove();
      cancelSpy.mockRestore();
    }
  });

  test('minimizes and expands with summary counts, agent glyph avatar, and elapsed timer', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const createdTenSecAgo = new Date(Date.now() - 10_000).toISOString();
    const tasks = [
      task({ id: 't-run', created_at: createdTenSecAgo, status: 'running', agent: 'builder' }),
      task({ id: 't-done', status: 'done', agent: 'researcher', summary: 'Finished scan.' }),
      task({ id: 't-fail', status: 'failed', agent: 'reviewer', error_text: 'Boom' }),
    ];
    const dispose = render(
      () => <DelegatedThreadCard boardId="board-1" parentSessionId="parent-1" tasks={tasks} />,
      host,
    );
    try {
      expect(host.textContent ?? '').toContain('1 running');
      expect(host.textContent ?? '').toContain('1 done');
      expect(host.textContent ?? '').toContain('1 failed');
      expect(host.textContent ?? '').toMatch(/\d+s/);
      expect(host.querySelector('[data-agent-glyph]')).not.toBeNull();

      const toggle = host.querySelector<HTMLButtonElement>(
        '[data-testid="delegated-thread-toggle"]',
      );
      expect(toggle?.getAttribute('aria-expanded')).toBe('true');
      toggle?.click();
      expect(toggle?.getAttribute('aria-expanded')).toBe('false');
      finishCollapseAnimation(host);
      expect(host.querySelector('[data-testid="delegated-thread-body"]')).toBeNull();
      expect(host.textContent ?? '').toContain('1 running');
      expect(host.textContent ?? '').not.toContain('Finished scan.');

      toggle?.click();
      expect(toggle?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent ?? '').toContain('Finished scan.');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('clears stale delegated tasks immediately when parentSessionId changes', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const listSpy = spyOn(api, 'listChatDelegates').mockImplementation((_bid, sid) => {
      if (sid === 'parent-1') {
        return okAsync([task({ id: 't-1', summary: 'Parent one work' })]);
      }
      return okAsync([]);
    });
    const [sessionId, setSessionId] = createSignal('parent-1');
    const dispose = render(
      () => <DelegatedThreadCard boardId="board-1" parentSessionId={sessionId()} />,
      host,
    );
    try {
      await new Promise((resolve) => setTimeout(resolve, 0));
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(host.textContent ?? '').toContain('Parent one work');

      setSessionId('parent-2');
      expect(host.querySelector('[data-testid="delegated-thread-card"]')).toBeNull();
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(host.querySelector('[data-testid="delegated-thread-card"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
      listSpy.mockRestore();
    }
  });
});
