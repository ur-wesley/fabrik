import { describe, expect, it, spyOn } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../../../lib/api';
import type { CanvasEdge, CanvasThought } from '../../../types/canvas';
import { useThreadBuildFlow } from './use-thread-build-flow';

function thought(id: string, kind = 'task'): CanvasThought {
  return {
    id,
    board_id: 'b1',
    kind,
    title: id,
    body: '',
    meta_json: '',
    created_at: '',
    updated_at: '',
  } as unknown as CanvasThought;
}

const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

describe('useThreadBuildFlow', () => {
  it('loads canvas data and derives the build state from the session scope', async () => {
    const spies = [
      spyOn(api, 'canvasListThoughts').mockImplementation(
        () => okAsync([thought('root', 'task'), thought('child', 'task')]) as never,
      ),
      spyOn(api, 'canvasListEdges').mockImplementation(
        () =>
          okAsync([
            { id: 'e1', from_id: 'root', to_id: 'child', kind: 'leads_to' },
          ] as unknown as readonly CanvasEdge[]) as never,
      ),
      spyOn(api, 'canvasListQueueJobs').mockImplementation(() => okAsync([]) as never),
      spyOn(api, 'canvasGetACPSession').mockImplementation(
        () => okAsync({ id: 's1', board_id: 'b1', scope_json: '["root"]' }) as never,
      ),
    ];

    try {
      await createRoot(async (dispose) => {
        const [board] = createSignal<string | null>('b1');
        const [session] = createSignal<string | null>('s1');
        const flow = useThreadBuildFlow({
          boardId: board,
          sessionId: session,
          pendingPatchCount: () => 0,
        });
        await flush();
        await flush();
        expect(flow.loading()).toBe(false);
        expect(flow.thoughts().length).toBe(2);
        expect(flow.edges().length).toBe(1);
        expect(flow.state().rootId).toBe('root');
        expect(flow.state().taskCount).toBe(1);
        expect(flow.state().stage).toBe('build');
        dispose();
      });
    } finally {
      for (const spy of spies) {
        spy.mockRestore();
      }
    }
  });

  it('drops the previous session scope when the session is cleared', async () => {
    const spies = [
      spyOn(api, 'canvasListThoughts').mockImplementation(
        () => okAsync([thought('root', 'task'), thought('child', 'task')]) as never,
      ),
      spyOn(api, 'canvasListEdges').mockImplementation(
        () =>
          okAsync([
            { id: 'e1', from_id: 'root', to_id: 'child', kind: 'leads_to' },
          ] as unknown as readonly CanvasEdge[]) as never,
      ),
      spyOn(api, 'canvasListQueueJobs').mockImplementation(() => okAsync([]) as never),
      spyOn(api, 'canvasGetACPSession').mockImplementation(
        () => okAsync({ id: 's1', board_id: 'b1', scope_json: '["root"]' }) as never,
      ),
    ];

    try {
      await createRoot(async (dispose) => {
        const [board] = createSignal<string | null>('b1');
        const [session, setSession] = createSignal<string | null>('s1');
        const flow = useThreadBuildFlow({
          boardId: board,
          sessionId: session,
          pendingPatchCount: () => 0,
        });
        await flush();
        expect(flow.state().rootId).toBe('root');

        setSession(null);
        await flush();
        expect(flow.state().rootId).toBeNull();
        expect(flow.state().subtree.length).toBe(0);
        dispose();
      });
    } finally {
      for (const spy of spies) {
        spy.mockRestore();
      }
    }
  });

  it('keeps the scope root while a same-session refresh is in flight', async () => {
    const realSetTimeout = globalThis.setTimeout;
    let releaseRefresh: (() => void) | undefined;
    let refreshCalls = 0;
    const spies = [
      spyOn(api, 'canvasListThoughts').mockImplementation(() => {
        refreshCalls += 1;
        if (refreshCalls === 1) {
          return okAsync([thought('root', 'task'), thought('child', 'task')]) as never;
        }
        // The refresh stays in flight until released.
        return new Promise((resolve) => {
          releaseRefresh = () => resolve(okAsync([thought('root', 'task')]));
        }) as never;
      }),
      spyOn(api, 'canvasListEdges').mockImplementation(() => okAsync([]) as never),
      spyOn(api, 'canvasListQueueJobs').mockImplementation(() => okAsync([]) as never),
      spyOn(api, 'canvasGetACPSession').mockImplementation(
        () => okAsync({ id: 's1', board_id: 'b1', scope_json: '["root"]' }) as never,
      ),
    ];

    try {
      await createRoot(async (dispose) => {
        const [board] = createSignal<string | null>('b1');
        const [session] = createSignal<string | null>('s1');
        const flow = useThreadBuildFlow({
          boardId: board,
          sessionId: session,
          pendingPatchCount: () => 0,
        });
        await flush();
        expect(flow.state().rootId).toBe('root');

        window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
        // Past the refresh debounce; the reload is now awaiting canvasListThoughts.
        await new Promise((resolve) => realSetTimeout(resolve, 300));
        expect(refreshCalls).toBe(2);
        expect(flow.loading()).toBe(true);
        expect(flow.state().rootId).toBe('root');
        expect(flow.state().subtree.length).toBeGreaterThan(0);

        releaseRefresh?.();
        await flush();
        await flush();
        expect(flow.loading()).toBe(false);
        expect(flow.state().rootId).toBe('root');
        dispose();
      });
    } finally {
      for (const spy of spies) {
        spy.mockRestore();
      }
    }
  });

  it('returns an empty shape state when there is no board', () => {
    createRoot((dispose) => {
      const flow = useThreadBuildFlow({
        boardId: () => null,
        sessionId: () => null,
        pendingPatchCount: () => 0,
      });
      expect(flow.state().stage).toBe('shape');
      expect(flow.state().subtree.length).toBe(0);
      dispose();
    });
  });
});
