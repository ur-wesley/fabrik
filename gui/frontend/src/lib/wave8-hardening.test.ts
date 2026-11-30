import { describe, expect, test } from 'bun:test';
import { createRoot } from 'solid-js';
import type { CanvasProviderUsageReport } from '../types/canvas';
import { chatPinsKey, getPinned, togglePinned } from '../features/chats/chats-types';
import { createIsolatedProviderUsageStore } from '../stores/provider-usage-store';

function makeReport(
  checkedAt: string,
  quotaProviders: CanvasProviderUsageReport['quota_providers'] = [],
): CanvasProviderUsageReport {
  return {
    checked_at: checkedAt,
    providers: [],
    quota_providers: quotaProviders,
  };
}

describe('Wave 8 hardening', () => {
  test('provider-usage-store coalesces non-forced refreshes and drops stale forced loads', async () => {
    let resolveFirst!: (val: CanvasProviderUsageReport) => void;
    let resolveSecond!: (val: CanvasProviderUsageReport) => void;
    let call = 0;

    await createRoot(async (dispose) => {
      const store = createIsolatedProviderUsageStore({
        fetchUsage: () => {
          call += 1;
          return new Promise((resolve) => {
            if (call === 1) {
              resolveFirst = resolve;
            } else {
              resolveSecond = resolve;
            }
          });
        },
      });

      const p1 = store.refresh(false, true);
      const coalesced = store.refresh(false, true);
      expect(call).toBe(1);

      const p2 = store.refresh(true, false);
      expect(call).toBe(2);

      resolveSecond(makeReport('fresh-200'));
      await Promise.all([p1, coalesced, p2]);
      expect(store.report()?.checked_at).toBe('fresh-200');

      resolveFirst(makeReport('stale-999'));
      await Promise.resolve();
      expect(store.report()?.checked_at).toBe('fresh-200');
      dispose();
    });
  });

  test('chat pins migrate legacy storage arrays safely and recover from corrupt JSON', () => {
    const projectId = 'wave8-pins-proj';
    const key = chatPinsKey(projectId);
    localStorage.setItem(key, JSON.stringify(['s-1', 's-1', '', 's-2']));
    expect(getPinned(projectId)).toEqual(['s-1', 's-2']);

    localStorage.setItem(key, '{bad json');
    expect(getPinned(projectId)).toEqual([]);

    expect(togglePinned(projectId, 's-3')).toEqual(['s-3']);
    expect(getPinned(projectId)).toEqual(['s-3']);
    localStorage.removeItem(key);
  });
});
