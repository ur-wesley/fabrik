import { describe, expect, test } from 'bun:test';
import { createRoot } from 'solid-js';
import { createSerializedSaveMachine } from './providers-machines';

describe('createSerializedSaveMachine', () => {
  test('executes concurrent enqueued saves strictly sequentially in FIFO order and surfaces errors', async () => {
    const order: string[] = [];
    let releaseFirst!: () => void;

    await createRoot(async (dispose) => {
      const queue = createSerializedSaveMachine('test:save-queue');
      expect(queue.saving()).toBe(false);

      const p1 = queue.enqueue(
        () =>
          new Promise<void>((resolve) => {
            order.push('start-1');
            releaseFirst = () => {
              order.push('end-1');
              resolve();
            };
          }),
      );
      const p2 = queue.enqueue(async () => {
        order.push('start-2');
        order.push('end-2');
      });

      expect(queue.saving()).toBe(true);
      expect(order).toEqual(['start-1']);

      releaseFirst();
      const results = await Promise.all([p1, p2]);

      expect(results).toEqual([true, true]);
      expect(order).toEqual(['start-1', 'end-1', 'start-2', 'end-2']);
      expect(queue.saving()).toBe(false);
      expect(queue.error()).toBeNull();

      const failedOk = await queue.enqueue(async () => {
        throw new Error('save rejected');
      });
      expect(failedOk).toBe(false);
      expect(queue.error()).toBe('save rejected');
      expect(queue.saving()).toBe(false);
      dispose();
    });
  });
});
