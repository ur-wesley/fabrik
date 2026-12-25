import { createEffect, createSignal, onCleanup, onMount, untrack } from 'solid-js';
import { useAppContext } from '../context/app-context';
import {
  isEmbedded,
  matchKnownProject,
  sendEmbedProject,
  startEmbedBridge,
  type EmbedBridgeOptions,
} from '../lib/embed';
import { repoPathKey } from '../lib/repo';
import { applySessionTheme } from '../lib/theme';

export interface EmbedBridgeState {
  /** Message for an unknown host project path; null when there is nothing to show. */
  readonly notice: () => string | null;
  readonly dismissNotice: () => void;
}

export interface EmbedBridgeDeps {
  /** Test seam; defaults to the real postMessage bridge. */
  readonly start?: (options: EmbedBridgeOptions) => () => void;
}

/**
 * Wires the T3 embed message bridge to the app: applies the host theme for this
 * session only and switches projects only when the host path is already known
 * to Fabrik. Unknown paths change nothing except a dismissible notice.
 *
 * Theme and project arrive as separate fields, so a theme-only update never
 * touches the project. A project path that arrives before the backend repo
 * merge (hydration) is held and decided once; a manual pick drops it, a new
 * host path replaces it, and a null path clears it and the notice.
 */
export function useEmbedBridge(deps: EmbedBridgeDeps = {}): EmbedBridgeState {
  const [state, actions] = useAppContext();
  const [notice, setNotice] = createSignal<string | null>(null);
  let pendingPath: string | null = null;
  let applyingHostProject = false;
  let lastPickSeq = state.repoPickSeq ?? 0;
  let observedRepoKey = repoPathKey(state.currentRepo ?? '');
  // Missing hydration state (partial test mocks) behaves as already hydrated.
  const isHydrated = (): boolean => state.reposHydrated !== false;

  const knownPaths = (): readonly string[] => [
    ...(state.currentRepo === null ? [] : [state.currentRepo]),
    ...state.openTabs,
    ...state.recentRepos.map((repo) => repo.path),
  ];

  const decideProject = (requested: string): void => {
    const matched = matchKnownProject(requested, knownPaths());
    if (matched === null) {
      setNotice(`T3 project is not known to Fabrik: ${requested}`);
      return;
    }
    setNotice(null);
    if (repoPathKey(matched) !== repoPathKey(state.currentRepo ?? '')) {
      // Solid may run the pick-watcher effect before this function resumes; the flag
      // ensures our own host-driven switch is never mistaken for a user pick.
      applyingHostProject = true;
      try {
        actions.setCurrentRepo(matched, { ensureT3: false });
      } finally {
        applyingHostProject = false;
      }
      // Our own switch may bump the pick counter and changes currentRepo;
      // remember both so it is not mistaken for a manual pick.
      lastPickSeq = state.repoPickSeq ?? lastPickSeq;
      observedRepoKey = repoPathKey(state.currentRepo ?? '');
    }
  };

  onMount(() => {
    if (!isEmbedded()) {
      return;
    }
    const start = deps.start ?? startEmbedBridge;
    const stop = start({
      onContext: (update) => {
        if (update.theme !== undefined) {
          applySessionTheme(update.theme);
        }
        if (!('projectPath' in update)) {
          return;
        }
        const requested = update.projectPath ?? null;
        if (requested === null) {
          pendingPath = null;
          setNotice(null);
          return;
        }
        if (!isHydrated()) {
          pendingPath = requested;
          setNotice(null);
          return;
        }
        pendingPath = null;
        decideProject(requested);
      },
    });
    onCleanup(stop);
  });

  // A manual project pick while hydration is pending drops the pending path.
  createEffect(() => {
    const seq = state.repoPickSeq;
    if (seq !== undefined) {
      if (seq === lastPickSeq) {
        return;
      }
      lastPickSeq = seq;
      pendingPath = null;
      if (applyingHostProject) {
        return;
      }
      const picked = state.currentRepo ?? '';
      if (picked !== '') {
        sendEmbedProject(picked);
      }
      return;
    }
    // Fallback for partial state mocks without the pick counter.
    const key = repoPathKey(state.currentRepo ?? '');
    if (key === observedRepoKey) {
      return;
    }
    observedRepoKey = key;
    pendingPath = null;
    if (applyingHostProject) {
      return;
    }
    const picked = state.currentRepo ?? '';
    if (picked !== '') {
      sendEmbedProject(picked);
    }
  });

  // Hydration finished: decide a held path exactly once.
  createEffect(() => {
    if (!isHydrated()) {
      return;
    }
    const pending = pendingPath;
    if (pending === null) {
      return;
    }
    pendingPath = null;
    untrack(() => decideProject(pending));
  });

  return {
    notice,
    dismissNotice: () => setNotice(null),
  };
}
