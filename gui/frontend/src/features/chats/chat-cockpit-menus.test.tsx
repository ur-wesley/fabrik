import { describe, expect, spyOn, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { errAsync, ok, okAsync, ResultAsync, type Result } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import type { ThreadWorktreeStatus } from '../../types/canvas';
import { ChatShipMenu } from './chat-ship-menu';
import { ChatWorktreeMenu } from './chat-worktree-menu';

function worktreeStatus(overrides: Partial<ThreadWorktreeStatus> = {}): ThreadWorktreeStatus {
  return {
    path: '',
    branch: '',
    base_branch: 'main',
    ahead_count: 0,
    behind_count: 0,
    changed_files: 0,
    dirty: false,
    ...overrides,
  };
}

function deferredStatus() {
  let resolve!: (value: Result<ThreadWorktreeStatus, Error>) => void;
  const promise = new Promise<Result<ThreadWorktreeStatus, Error>>((settle) => {
    resolve = settle;
  });
  return { resultAsync: new ResultAsync(promise), resolve };
}

function flush(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 10));
}

describe('ChatWorktreeMenu', () => {
  test('disables the chip without a thread', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ChatWorktreeMenu boardId={null} sessionId={null} />, host);
    try {
      const trigger = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Thread worktree actions"]',
      );
      expect(trigger).not.toBeNull();
      expect(trigger?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('disables the chip on Home boards without a repo', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatWorktreeMenu boardId="cb-1" sessionId="cas-1" homeMode={true} />,
      host,
    );
    try {
      const trigger = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Thread worktree actions"]',
      );
      expect(trigger).not.toBeNull();
      expect(trigger?.disabled).toBe(true);
      expect(trigger?.textContent).toContain('Worktree');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('ignores a stale worktree status from an earlier thread', async () => {
    const first = deferredStatus();
    const seen: string[] = [];
    const spy = spyOn(api, 'getChatWorktreeStatus').mockImplementation((_boardID, sessionID) => {
      seen.push(sessionID);
      return sessionID === 'cas-1'
        ? first.resultAsync
        : okAsync(worktreeStatus({ path: '/wt/two', branch: 'fabrik/chat-two-a1b2' }));
    });
    const [sessionId, setSessionId] = createSignal<string | null>('cas-1');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ChatWorktreeMenu boardId="cb-1" sessionId={sessionId()} />, host);
    try {
      await flush();
      expect(seen).toEqual(['cas-1']);

      setSessionId('cas-2');
      await flush();
      expect(seen).toEqual(['cas-1', 'cas-2']);
      expect(host.textContent).toContain('two');

      first.resolve(
        ok(
          worktreeStatus({
            path: '/wt/one',
            branch: 'fabrik/chat-one-a1b2',
            dirty: true,
            ahead_count: 5,
          }),
        ),
      );
      await flush();

      const trigger = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Thread worktree actions"]',
      );
      expect(trigger?.textContent).toContain('two');
      expect(trigger?.textContent).not.toContain('one');
      expect(trigger?.textContent).not.toContain('+5');
      expect(host.querySelector('[aria-label="Uncommitted changes"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
      spy.mockRestore();
    }
  });

  test('clears a stale worktree status when the next thread query fails', async () => {
    const spy = spyOn(api, 'getChatWorktreeStatus').mockImplementation((_boardID, sessionID) =>
      sessionID === 'cas-1'
        ? okAsync(worktreeStatus({ path: '/wt/one', branch: 'fabrik/chat-one-a1b2' }))
        : errAsync(new Error('status failed')),
    );
    const [sessionId, setSessionId] = createSignal<string | null>('cas-1');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ChatWorktreeMenu boardId="cb-1" sessionId={sessionId()} />, host);
    try {
      await flush();
      const before = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Thread worktree actions"]',
      );
      expect(before?.textContent).toContain('one');
      expect(before?.textContent).toContain('isolated');

      setSessionId('cas-2');
      await flush();

      const after = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Thread worktree actions"]',
      );
      expect(after?.textContent).toContain('Worktree');
      expect(after?.textContent).not.toContain('one');
      expect(after?.textContent).not.toContain('isolated');
    } finally {
      dispose();
      host.remove();
      spy.mockRestore();
    }
  });
});

describe('ChatShipMenu', () => {
  test('disables the Ship menu without a thread', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ChatShipMenu boardId={null} sessionId={null} />, host);
    try {
      const trigger = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Ship thread work"]',
      );
      expect(trigger).not.toBeNull();
      expect(trigger?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('disables the Ship menu on Home boards without a repo', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatShipMenu boardId="cb-1" sessionId="cas-1" homeMode={true} />,
      host,
    );
    try {
      const trigger = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Ship thread work"]',
      );
      expect(trigger).not.toBeNull();
      expect(trigger?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });
});
