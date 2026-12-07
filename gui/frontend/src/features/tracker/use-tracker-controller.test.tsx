import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AppProvider, useAppContext } from '../../context/app-context';
import { useQueueStore } from '../../stores/queue-store';
import { createTrackerController } from './use-tracker-controller';

let host: HTMLElement | undefined;
let dispose: (() => void) | undefined;

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = undefined;
  host = undefined;
});

function Harness() {
  // The controller only hydrates while its screen is visible, so mount it on Tracker.
  const [, actions] = useAppContext();
  actions.setScreenState('tracker');
  createTrackerController({ boardId: 'cb-empty-loop', repoPath: '/tmp/repo-tracker-loop' });
  return <div data-testid="tracker-controller-harness" />;
}

function mountController(): void {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(
    () => (
      <AppProvider>
        <Harness />
      </AppProvider>
    ),
    host,
  );
}

describe('use-tracker-controller queue load', () => {
  test('loading a board with 0 jobs calls refresh once and does not loop', async () => {
    const store = useQueueStore();
    store.actions.setBoardId(null);
    store.actions.setJobs([]);
    store.actions.clearLiveForBoardSwitch();

    let refreshCalls = 0;
    const originalRefresh = store.actions.refresh;
    const mutableActions = store.actions as unknown as {
      refresh: typeof store.actions.refresh;
    };
    mutableActions.refresh = (async (_bid: string) => {
      refreshCalls += 1;
      store.actions.setJobs([]);
    }) as typeof store.actions.refresh;

    try {
      mountController();
      await new Promise((r) => setTimeout(r, 100));
      expect(refreshCalls).toBe(1);

      // Simulate SQLite persist arriving with a new empty-array reference.
      store.actions.setJobs([]);
      await new Promise((r) => setTimeout(r, 100));
      expect(refreshCalls).toBe(1);
    } finally {
      mutableActions.refresh = originalRefresh;
      store.actions.setBoardId(null);
      store.actions.setJobs([]);
    }
  });
});
