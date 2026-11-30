import { describe, expect, spyOn, test } from 'bun:test';
import { createRoot } from 'solid-js';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import { createGraphBoardMachine } from './graph-board-machine';

describe('createGraphBoardMachine', () => {
  test('resolves refreshBoard and resolveForRepo cleanly when SolidJS root disposes mid-flight', async () => {
    let releaseThoughts!: () => void;
    let releaseProjects!: () => void;

    const spies = [
      spyOn(api, 'canvasListThoughts').mockImplementation(
        () =>
          new Promise((resolve) => {
            releaseThoughts = () => resolve(okAsync([]) as never);
          }) as never,
      ),
      spyOn(api, 'canvasListEdges').mockImplementation(() => okAsync([]) as never),
      spyOn(api, 'canvasListLayout').mockImplementation(() => okAsync([]) as never),
      spyOn(api, 'canvasListQueueJobs').mockImplementation(() => okAsync([]) as never),
      spyOn(api, 'canvasListBranches').mockImplementation(() => okAsync([]) as never),
      spyOn(api, 'canvasListACPSessions').mockImplementation(() => okAsync([]) as never),
      spyOn(api, 'canvasListOutcomes').mockImplementation(() => okAsync([]) as never),
      spyOn(api, 'listIssues').mockImplementation(() => okAsync([]) as never),
      spyOn(api, 'canvasListProjects').mockImplementation(
        () =>
          new Promise((resolve) => {
            releaseProjects = () => resolve(okAsync([]) as never);
          }) as never,
      ),
    ];

    try {
      let machine!: ReturnType<typeof createGraphBoardMachine>;
      const stopRoot = createRoot((dispose) => {
        machine = createGraphBoardMachine({
          getRepoPath: () => '/repo/test',
          onBoardResolved: () => undefined,
          onBoardMissing: () => undefined,
          onBoardLoaded: () => undefined,
          onBoardError: () => undefined,
        });
        return dispose;
      });

      const refreshPromise = machine.refreshBoard('board-1');
      const resolvePromise = machine.resolveForRepo('/repo/test');

      // Unmount / cleanNode while both machines are loading.
      stopRoot();

      expect(await refreshPromise).toBeUndefined();
      expect(await resolvePromise).toBeUndefined();

      // Post-dispose calls while machine status remains loading also resolve cleanly.
      expect(await machine.refreshBoard('board-1')).toBeUndefined();
      expect(await machine.resolveForRepo('/repo/test')).toBeUndefined();

      releaseThoughts?.();
      releaseProjects?.();
    } finally {
      for (const spy of spies) {
        spy.mockRestore();
      }
    }
  });
});
