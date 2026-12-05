let routerSyncMuted = 0;

export function muteRouterSync(): void {
  routerSyncMuted += 1;
}

export function unmuteRouterSync(): void {
  routerSyncMuted = Math.max(0, routerSyncMuted - 1);
}

export function isRouterSyncMuted(): boolean {
  return routerSyncMuted > 0;
}

export function withRouterSyncMuted(run: () => void | Promise<unknown>): Promise<void> | void {
  muteRouterSync();
  let result: void | Promise<unknown>;
  try {
    result = run();
  } catch (error) {
    unmuteRouterSync();
    throw error;
  }
  if (result instanceof Promise) {
    return result.then(
      () => {
        unmuteRouterSync();
      },
      () => {
        unmuteRouterSync();
      },
    );
  }
  unmuteRouterSync();
  return undefined;
}
