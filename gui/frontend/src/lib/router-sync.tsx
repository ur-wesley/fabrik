import { useLocation, useParams } from '@tanstack/solid-router';
import { batch, createEffect, on } from 'solid-js';
import { useAppContext } from '../context/app-context';
import { requestNavigate } from '../features/overview/wiki-ui-store';
import {
  canvasPatchFromSearch,
  dropDrawerFromSearch,
  overviewSubrouteFromPath,
  parseCanvasSearch,
  screenFromLocation,
  settingsSectionFromPath,
} from './canvas-route-search';
import {
  isRouterSyncMuted,
  muteRouterSync,
  unmuteRouterSync,
  withRouterSyncMuted,
} from './router-sync-mute';

export { muteRouterSync, unmuteRouterSync, withRouterSyncMuted };

export function RouterLocationSync(): null {
  const location = useLocation();
  const params = useParams({ strict: false });
  const [state, actions] = useAppContext();
  let lastWikiPage = '';
  let lastSyncedKey = '';

  createEffect(
    on(
      () => [location().pathname, location().searchStr, params().screen, params().section] as const,
      ([pathname, searchStr, rawScreen, rawSection]) => {
        // While a programmatic navigation is still committing, only the side effects that
        // feed back into the router (history recording, wiki deep links) are suppressed.
        // The state itself is still derived from the URL so a foreign location change that
        // lands inside that window is never swallowed.
        const muted = isRouterSyncMuted();
        // `params()` can commit one microtask after `location()` for the same URL; skip the
        // duplicate work (and the duplicate canvas parse) when this exact tuple is already synced.
        const syncKey = [pathname, searchStr, rawScreen ?? '', rawSection ?? ''].join('\0');
        if (syncKey === lastSyncedKey) {
          return;
        }
        lastSyncedKey = syncKey;
        const parsed = parseCanvasSearch(Object.fromEntries(new URLSearchParams(searchStr)));
        const screen = screenFromLocation(pathname, rawScreen, state.screen);
        let changed = false;
        batch(() => {
          if (state.screen !== screen) {
            actions.setScreenState(screen);
            changed = true;
          }
          if (screen === 'overview') {
            const subroute = overviewSubrouteFromPath(
              pathname,
              undefined,
              state.overviewSubroute ?? 'code',
            );
            if ((state.overviewSubroute ?? 'code') !== subroute) {
              actions.setOverviewSubrouteState?.(subroute);
              changed = true;
            }
            // The wiki store navigates too, so its deep link waits for the muted commit.
            if (!muted) {
              const wikiPage = parsed.wikiPage ?? '';
              if (subroute === 'wiki' && wikiPage !== '' && wikiPage !== lastWikiPage) {
                lastWikiPage = wikiPage;
                requestNavigate(wikiPage);
              } else if (wikiPage === '') {
                lastWikiPage = '';
              }
            }
          }
          if (screen === 'settings') {
            const section = settingsSectionFromPath(pathname, rawSection, state.settingsSection);
            if (state.settingsSection !== section) {
              actions.setSettingsSectionState(section);
              changed = true;
            }
          }
          const drop = dropDrawerFromSearch(parsed.drop);
          if (drop !== null && state.dropDrawerOpen !== drop) {
            actions.setDropDrawerOpenState(drop);
          }
          const patch = canvasPatchFromSearch(parsed);
          const needsExitGantt =
            screen === 'graph' && parsed.view !== 'gantt' && state.canvas.sub === 'gantt';
          if (needsExitGantt) {
            actions.setCanvasState({ ...patch, sub: 'viewport' });
            changed = true;
          } else if (Object.keys(patch).length > 0) {
            const canvasChanged =
              (patch.sub !== undefined && patch.sub !== state.canvas.sub) ||
              (patch.projectId !== undefined && patch.projectId !== state.canvas.projectId) ||
              (patch.boardId !== undefined && patch.boardId !== state.canvas.boardId) ||
              (patch.branchId !== undefined && patch.branchId !== state.canvas.branchId) ||
              (patch.thoughtId !== undefined && patch.thoughtId !== state.canvas.thoughtId) ||
              (patch.sessionId !== undefined && patch.sessionId !== state.canvas.sessionId);
            actions.setCanvasState(patch);
            if (canvasChanged) {
              changed = true;
            }
          }
        });
        if (changed && !muted) {
          actions.recordLocationSnapshot?.();
        }
      },
    ),
  );

  return null;
}
