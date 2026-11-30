import { createEffect, createSignal, onCleanup, onMount } from 'solid-js';
import { api, isMockData, onMockChange } from './api';
import { createAsyncDecisionPreset } from './decision-machine';
import { FABRIK_ISSUES_CHANGED } from './issue-events';
import { isClosedIssueStatus } from '../features/tasks/task-model';

/** Single poll interval (ms) for the issue-count store status (footer + settings). */
export const STORE_POLL_MS = 15000;

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

/** Local "updated HH:MM:SS" label (egui parity: no LiveStatus endpoint yet). */
export function storeNowLabel(nowMs = Date.now()): string {
  const d = new Date(nowMs);
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
}

function readEventDetail(event: Event): string | null {
  if ('detail' in event && typeof event.detail === 'string') {
    return event.detail;
  }
  return null;
}

export interface StoreStatus {
  readonly issueCount: () => number | null;
  readonly polling: () => boolean;
  readonly polledAt: () => string | null;
  readonly stale: () => boolean;
  readonly mock: () => boolean;
  readonly live: () => boolean;
  readonly refresh: (repo: string) => Promise<void>;
}

/**
 * Single source for issue-store polling (footer-bar + settings-view parity).
 *
 * Uses `createAsyncDecisionPreset` so overlapping interval polls are coalesced,
 * stale responses from prior repos are dropped, and failed polls retain the
 * last cached count flagged as `stale`.
 */
export function createStoreStatus(getRepo: () => string | null): StoreStatus {
  const [mock, setMock] = createSignal(isMockData());

  const pollMachine = createAsyncDecisionPreset<string, number>({
    id: 'store-status-poll',
    run: async (repo) => {
      const res = await api.listIssues(repo);
      if (!res.isOk()) {
        throw res.error;
      }
      return res.value.filter((issue) => !isClosedIssueStatus(issue.status)).length;
    },
  });

  const polling = (): boolean =>
    pollMachine.status() === 'loading' || pollMachine.status() === 'revalidating';

  const refresh = async (repo: string): Promise<void> => {
    if (repo === '') {
      return;
    }
    if (polling() && pollMachine.context().input === repo) {
      return;
    }
    pollMachine.send({ type: 'LOAD', input: repo });
    await pollMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  const handleIssuesChanged = (event: Event): void => {
    const repo = getRepo();
    const detail = readEventDetail(event);
    if (repo === null || repo === '' || detail !== repo) {
      return;
    }
    pollMachine.send({ type: 'LOAD', input: repo });
  };

  onMount(() => {
    const unsub = onMockChange((v: boolean): void => {
      setMock(v);
    });
    window.addEventListener(FABRIK_ISSUES_CHANGED, handleIssuesChanged);
    onCleanup(() => {
      unsub();
      window.removeEventListener(FABRIK_ISSUES_CHANGED, handleIssuesChanged);
    });
  });

  createEffect(() => {
    const repo = getRepo();
    if (repo === null || repo === '') {
      pollMachine.send({ type: 'RESET' });
      return;
    }
    pollMachine.send({ type: 'LOAD', input: repo });
    const timer = setInterval(() => {
      if (!polling()) {
        pollMachine.send({ type: 'LOAD', input: repo });
      }
    }, STORE_POLL_MS);
    onCleanup(() => clearInterval(timer));
  });

  const issueCount = (): number | null => pollMachine.context().data;
  const polledAt = (): string | null => {
    const ts = pollMachine.context().lastLoadedAt;
    return ts === null ? null : storeNowLabel(ts);
  };
  const stale = (): boolean =>
    (pollMachine.status() === 'degraded' || pollMachine.status() === 'error') &&
    issueCount() !== null;
  const live = (): boolean => !mock();

  return { issueCount, polling, polledAt, stale, mock, live, refresh };
}
