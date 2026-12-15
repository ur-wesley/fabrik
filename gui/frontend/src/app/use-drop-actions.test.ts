import { describe, expect, test } from 'bun:test';
import { createRoot } from 'solid-js';
import { useDropActions } from './use-drop-actions';

describe('useDropActions delete', () => {
  test('handleDeleteDrop awaits dropStore.actions.remove and returns its result', async () => {
    const removed: string[] = [];
    let settle!: (ok: boolean) => void;
    const remove = (id: string): Promise<boolean> => {
      removed.push(id);
      return new Promise<boolean>((resolve) => {
        settle = resolve;
      });
    };
    let actions!: ReturnType<typeof useDropActions>;
    const dispose = createRoot((disposeRoot) => {
      actions = useDropActions({
        actions: {} as never,
        dropStore: {
          state: { items: () => [], loading: () => false, error: () => null, open: () => false },
          actions: { remove },
        } as never,
        graphStore: {} as never,
        activeBoardId: () => null,
        setActiveBoardId: () => undefined,
        activeProjectId: () => null,
      });
      return disposeRoot;
    });
    try {
      const pending = actions.handleDeleteDrop('dp-1');
      expect(removed).toEqual(['dp-1']);
      settle(false);
      expect(await pending).toBe(false);
    } finally {
      dispose();
    }
  });
});
