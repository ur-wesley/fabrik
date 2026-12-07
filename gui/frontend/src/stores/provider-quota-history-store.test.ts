import { describe, expect, test } from 'bun:test';
import { createRoot } from 'solid-js';
import type { CanvasQuotaSnapshot } from '../types/canvas';
import {
  createIsolatedProviderQuotaHistoryStore,
  QUOTA_HISTORY_SINCE_HOURS,
  QUOTA_HISTORY_TTL_MS,
} from './provider-quota-history-store';

function snapshot(id: number, providerId: string): CanvasQuotaSnapshot {
  return {
    id,
    provider_id: providerId,
    window_label: '5h',
    percent_left: 50,
    resets_at: '2026-12-06T17:00:00Z',
    window_seconds: 18000,
    captured_at: '2026-12-06T12:00:00Z',
  };
}

const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

describe('createIsolatedProviderQuotaHistoryStore', () => {
  test('fetches lazily, caches within the TTL, and refetches after invalidate', async () => {
    let clock = 1_000_000;
    const calls: Array<{ providerId: string; sinceHours: number }> = [];
    await createRoot(async (dispose) => {
      const store = createIsolatedProviderQuotaHistoryStore({
        now: () => clock,
        fetchHistory: async (providerId, sinceHours) => {
          calls.push({ providerId, sinceHours });
          return [snapshot(calls.length, providerId)];
        },
      });

      expect(store.snapshotsFor('anthropic')).toEqual([]);
      store.ensure('anthropic');
      store.ensure('anthropic');
      await flush();
      expect(calls).toEqual([{ providerId: 'anthropic', sinceHours: QUOTA_HISTORY_SINCE_HOURS }]);
      expect(store.snapshotsFor('anthropic').map((s) => s.id)).toEqual([1]);

      clock += QUOTA_HISTORY_TTL_MS - 1;
      store.ensure('anthropic');
      await flush();
      expect(calls.length).toBe(1);

      store.invalidate();
      expect(store.generation()).toBe(1);
      store.ensure('anthropic');
      await flush();
      expect(calls.length).toBe(2);
      expect(store.snapshotsFor('anthropic').map((s) => s.id)).toEqual([2]);

      clock += QUOTA_HISTORY_TTL_MS + 1;
      store.ensure('anthropic');
      await flush();
      expect(calls.length).toBe(3);
      dispose();
    });
  });

  test('keeps previous snapshots and retries on the next ensure when a fetch fails', async () => {
    let fail = false;
    let calls = 0;
    await createRoot(async (dispose) => {
      const store = createIsolatedProviderQuotaHistoryStore({
        now: () => 0,
        fetchHistory: async (providerId) => {
          calls += 1;
          if (fail) {
            throw new Error('offline');
          }
          return [snapshot(1, providerId)];
        },
      });
      store.ensure('copilot');
      await flush();
      expect(store.snapshotsFor('copilot').length).toBe(1);

      store.invalidate();
      fail = true;
      store.ensure('copilot');
      await flush();
      expect(store.snapshotsFor('copilot').length).toBe(1);

      fail = false;
      store.ensure('copilot');
      await flush();
      expect(calls).toBe(3);
      dispose();
    });
  });
});
