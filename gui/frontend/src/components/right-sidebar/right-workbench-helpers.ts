import { api } from '../../lib/api';
import { queryClient } from '../../lib/query-client';
import type { WorkbenchTab } from '../../stores/workbench-prefs';
import type { Screen } from '../../types/workspace';

export interface WorkbenchTabItem {
  readonly id: WorkbenchTab;
  readonly label: string;
  readonly icon: string;
}

// Singletons: `allowedTabs` hands these to `<For>` and to Kobalte triggers, so a shared
// identity lets a screen switch with the same tab set keep every trigger mounted.
export const TAB_ITEM_BY_ID: Readonly<Record<WorkbenchTab, WorkbenchTabItem>> = {
  diff: { id: 'diff', label: 'Diff', icon: 'i-mdi-file-compare' },
  terminal: { id: 'terminal', label: 'Terminal', icon: 'i-mdi-console' },
  files: { id: 'files', label: 'Files', icon: 'i-mdi-file-tree-outline' },
  checks: { id: 'checks', label: 'Checks', icon: 'i-mdi-check-circle-outline' },
};

export function formatCompactCount(count: number): string {
  return count > 99 ? '99+' : String(count);
}

/**
 * Working-tree changed-file count for the Diff badge. Cached for 15 s so screen
 * switches between workbench-eligible screens reuse the count instead of firing a
 * fresh `gitGetDiff` IPC on every navigation.
 */
export function fetchWorkingDiffStat(repo: string): Promise<number | null> {
  return queryClient
    .fetchQuery({
      queryKey: ['git', 'working-stat', repo],
      queryFn: async () => {
        const res = await api.gitGetDiff(repo, 'working', false);
        return res.isOk() ? (res.value.files?.length ?? 0) : null;
      },
      staleTime: 15_000,
    })
    .catch(() => null);
}

/**
 * Waits until the active route pane has exited Suspense fallback and finished painting
 * one full frame before kicking off heavy lazy tab bodies like `@pierre/diffs`.
 */
export function scheduleAfterRouteShellPaint(screen: Screen, onReady: () => void): () => void {
  if (typeof window === 'undefined' || typeof window.requestAnimationFrame !== 'function') {
    onReady();
    return () => undefined;
  }
  let raf1 = 0;
  let raf2 = 0;
  let timerId: number | undefined;
  let polls = 0;
  const waitForShell = (): void => {
    const pane =
      typeof document !== 'undefined'
        ? document.querySelector(`[data-screen-pane="${screen}"]`)
        : null;
    const shellStillLoading =
      pane !== null &&
      (pane.classList.contains('hidden') ||
        pane.children.length === 0 ||
        (pane.textContent ?? '').trim() === 'Loading view…');
    if (shellStillLoading && polls < 12) {
      polls += 1;
      raf1 = window.requestAnimationFrame(waitForShell);
      return;
    }
    raf2 = window.requestAnimationFrame(() => {
      timerId = window.setTimeout(onReady, 0);
    });
  };
  raf1 = window.requestAnimationFrame(waitForShell);
  return () => {
    window.cancelAnimationFrame(raf1);
    window.cancelAnimationFrame(raf2);
    if (timerId !== undefined) {
      window.clearTimeout(timerId);
    }
  };
}
