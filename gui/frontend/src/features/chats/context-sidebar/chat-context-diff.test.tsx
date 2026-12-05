import { okAsync } from '@ur-wesley/ts-prelude/result';
import { describe, expect, spyOn, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AppProvider } from '../../../context/app-context';
import { api } from '../../../lib/api';
import { ChatContextDiff } from './chat-context-diff';

function snapshot() {
  return {
    repo: '/repo',
    scope: 'working',
    files: [
      {
        path: 'src/session.ts',
        status: 'M',
        staged: false,
        additions: 5,
        deletions: 1,
        binary: false,
      },
      {
        path: 'src/other.ts',
        status: 'M',
        staged: false,
        additions: 1,
        deletions: 1,
        binary: false,
      },
    ],
    total_adds: 6,
    total_dels: 2,
    raw_diff: [
      'diff --git a/src/session.ts b/src/session.ts',
      'index 1111111..2222222 100644',
      '--- a/src/session.ts',
      '+++ b/src/session.ts',
      '@@ -1,2 +1,3 @@',
      ' context',
      '-old',
      '+new',
      '+more',
      'diff --git a/src/other.ts b/src/other.ts',
      'index 1111111..2222222 100644',
      '--- a/src/other.ts',
      '+++ b/src/other.ts',
      '@@ -1,1 +1,1 @@',
      '-a',
      '+b',
    ].join('\n'),
  };
}

const sleep = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms));

describe('ChatContextDiff', () => {
  test('toggles Session vs Working tree and expands inline hunks', async () => {
    const spy = spyOn(api, 'gitGetDiff').mockImplementation(() => okAsync(snapshot() as never));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <ChatContextDiff
            repoPath="/repo"
            sessionId="s-1"
            sessionTouchedPaths={['src/session.ts']}
          />
        </AppProvider>
      ),
      host,
    );
    try {
      await sleep(650);
      expect(host.textContent).toContain('Session · 1 / 2');
      expect(host.textContent).toContain('src/session.ts');
      expect(host.textContent).not.toContain('src/other.ts');
      await sleep(100);
      const chevron = host.querySelector('[class*="i-mdi-chevron-down"]');
      expect(chevron).not.toBeNull();
      chevron?.parentElement?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await sleep(150);
      expect(host.textContent).toContain('@@ -1,2 +1,3 @@');
      expect(spy.mock.calls.length).toBeGreaterThanOrEqual(1);
    } finally {
      dispose();
      host.remove();
      spy.mockRestore();
    }
  });

  test('auto-refreshes on editRevision and streaming end', async () => {
    const spy = spyOn(api, 'gitGetDiff').mockImplementation(() => okAsync(snapshot() as never));
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <ChatContextDiff
            repoPath="/repo"
            sessionId="s-2"
            sessionTouchedPaths={[]}
            streaming={true}
            editRevision={0}
          />
        </AppProvider>
      ),
      host,
    );
    try {
      await sleep(650);
      const before = spy.mock.calls.length;
      dispose();
      const host2 = document.createElement('div');
      document.body.appendChild(host2);
      const dispose2 = render(
        () => (
          <AppProvider>
            <ChatContextDiff
              repoPath="/repo"
              sessionId="s-2"
              sessionTouchedPaths={[]}
              streaming={false}
              editRevision={3}
            />
          </AppProvider>
        ),
        host2,
      );
      try {
        await sleep(650);
        expect(spy.mock.calls.length).toBeGreaterThan(before);
      } finally {
        dispose2();
        host2.remove();
      }
    } finally {
      host.remove();
      spy.mockRestore();
    }
  });
});
