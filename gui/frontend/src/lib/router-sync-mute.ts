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

export function withRouterSyncMuted(run: () => void): void {
  muteRouterSync();
  try {
    run();
  } finally {
    unmuteRouterSync();
  }
}
