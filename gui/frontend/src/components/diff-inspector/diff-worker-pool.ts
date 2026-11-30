import {
  getOrCreateWorkerPoolSingleton,
  terminateWorkerPoolSingleton,
  type WorkerPoolManager,
} from '@pierre/diffs/worker';
import { isDarkTheme } from '../../lib/theme';

let cachedPool: WorkerPoolManager | null = null;
let poolFailed = false;

export function getDiffWorkerPool(): WorkerPoolManager | undefined {
  if (poolFailed || typeof Worker === 'undefined') {
    return undefined;
  }
  if (cachedPool !== null) {
    return cachedPool;
  }
  try {
    cachedPool = getOrCreateWorkerPoolSingleton({
      poolOptions: {
        poolSize: 2,
        mainThreadMaxCharacters: 4000,
        workerFactory: () =>
          new Worker(new URL('./diff-highlight.worker.ts', import.meta.url), {
            type: 'module',
          }),
        onWorkerError: (event) => {
          event.preventDefault?.();
          poolFailed = true;
          cachedPool = null;
          terminateWorkerPoolSingleton();
        },
      },
      highlighterOptions: {
        theme: { light: 'github-light', dark: 'github-dark' },
        lineDiffType: 'word-alt',
      },
    });
    return cachedPool;
  } catch {
    poolFailed = true;
    cachedPool = null;
    return undefined;
  }
}

/** Reactive "app is rendering dark" flag (explicit theme pick or OS when set to System). */
export function createResolvedDark(): () => boolean {
  return isDarkTheme;
}
