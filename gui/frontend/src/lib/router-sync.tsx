import { useLocation, useParams } from '@tanstack/solid-router';
import { createEffect, on } from 'solid-js';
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

  createEffect(
    on(
      () => [location().pathname, location().searchStr, params().screen, params().section] as const,
      ([pathname, searchStr, rawScreen, rawSection]) => {
        if (isRouterSyncMuted()) {
          return;
        }
        const parsed = parseCanvasSearch(Object.fromEntries(new URLSearchParams(searchStr)));
        const screen = screenFromLocation(pathname, rawScreen, state.screen);
        let changed = false;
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
          const wikiPage = parsed.wikiPage ?? '';
          if (subroute === 'wiki' && wikiPage !== '' && wikiPage !== lastWikiPage) {
            lastWikiPage = wikiPage;
            requestNavigate(wikiPage);
          } else if (wikiPage === '') {
            lastWikiPage = '';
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
        if (changed) {
          actions.recordLocationSnapshot?.();
        }
      },
    ),
  );

  return null;
}
