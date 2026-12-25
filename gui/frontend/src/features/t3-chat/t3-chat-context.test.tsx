import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import { T3ChatContext } from './t3-chat-context';

const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

afterEach(() => {
  // no shared state mutated in these tests
});

describe('T3ChatContext', () => {
  test('a missing thread renders an empty sidebar without an error', async () => {
    const getSession = spyOn(api, 'canvasGetACPSession').mockReturnValue(
      fromPromise(Promise.reject(new Error('thread not found')), (err) =>
        err instanceof Error ? err : new Error(String(err)),
      ),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <T3ChatContext
          threadId="gone-thread"
          repoPath="C:\\Repo"
          active={true}
          collapsed={false}
          onToggleCollapse={() => {}}
        />
      ),
      host,
    );
    try {
      await flush();
      await flush();
      expect(getSession).toHaveBeenCalledWith('gone-thread');
      const empty = host.querySelector('[data-testid="t3-chat-context-empty"]');
      expect(empty).not.toBeNull();
      expect(host.querySelector('[role="alert"]')).toBeNull();
      expect(host.textContent ?? '').not.toContain('thread not found');
    } finally {
      getSession.mockRestore();
      dispose();
      host.remove();
    }
  });
});
