import { describe, expect, test } from 'bun:test';
import { createRoot } from 'solid-js';
import { createLookupMachines } from './lookup-machines';

describe('createLookupMachines', () => {
  test('smartMachine tracks debouncing state on SEARCH and cancels cleanly on CLEAR', () => {
    createRoot((dispose) => {
      const m = createLookupMachines({ onSnapshotError: () => undefined });
      m.smartMachine.send({
        type: 'SEARCH',
        params: { repo: '/repo-a', query: 'foo', budget: 4000, nodes: 40, snip: false },
      });
      expect(m.smartMachine.status()).toBe('debouncing');

      m.smartMachine.send({ type: 'CLEAR' });
      expect(m.smartMachine.status()).toBe('idle');
      expect(m.smartMachine.context().params).toBeNull();
      dispose();
    });
  });

  test('resetAll aborts in-flight inspect tasks and resets all loading states', async () => {
    let observedSignal: AbortSignal | null = null;
    let releaseTask!: () => void;

    await createRoot(async (dispose) => {
      const m = createLookupMachines({ onSnapshotError: () => undefined });
      m.inspectMachine.send({
        type: 'LOAD',
        input: (signal) =>
          new Promise<void>((resolve) => {
            observedSignal = signal;
            releaseTask = resolve;
          }),
      });

      expect(m.inspectMachine.status()).toBe('loading');
      expect(observedSignal?.aborted).toBe(false);

      m.resetAll();
      expect(observedSignal?.aborted).toBe(true);
      expect(m.inspectMachine.status()).toBe('idle');

      releaseTask();
      await Promise.resolve();
      dispose();
    });
  });
});
