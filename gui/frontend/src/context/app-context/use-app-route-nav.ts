import { untrack, type Accessor } from 'solid-js';
import type { SectionId as SettingsSectionId } from '../../features/settings/settings-ui';
import {
  buildRouterSearch,
  parseRootSearch,
  parseScreenSearch,
  type FabrikRouterSearch,
} from '../../lib/canvas-route-search';
import { withRouterSyncMuted } from '../../lib/router-sync-mute';
import { fabrikRouter } from '../../router';
import type { CanvasDeepLink, CanvasNavPatch } from '../../types/canvas';
import type { OverviewSubroute, Screen } from '../../types/workspace';

export interface RouteNavigateOptions {
  readonly overviewSubroute?: OverviewSubroute;
  readonly section?: SettingsSectionId;
  readonly replace?: boolean;
  readonly search?: FabrikRouterSearch | ((prev: unknown) => FabrikRouterSearch);
}

export interface FabrikRouteNavigateOpts {
  readonly canvasPatch?: CanvasNavPatch;
  readonly section?: SettingsSectionId;
  readonly overviewSubroute?: OverviewSubroute;
  readonly replace?: boolean;
}

export function overviewPath(
  subroute: OverviewSubroute,
): '/overview' | '/overview/wiki' | '/overview/git' {
  if (subroute === 'wiki') {
    return '/overview/wiki';
  }
  if (subroute === 'git') {
    return '/overview/git';
  }
  return '/overview';
}

export function createAppRouteNavigator(deps: {
  readonly getCurrentRepo: Accessor<string | null>;
  readonly dropDrawerOpen: Accessor<boolean>;
  readonly canvasLink: Accessor<CanvasDeepLink>;
  readonly overviewSubroute: Accessor<OverviewSubroute>;
  readonly settingsSection: Accessor<SettingsSectionId>;
}) {
  const navigateScreenRoute = (nextScreen: Screen, navOpts?: RouteNavigateOptions): void => {
    const repo = untrack(deps.getCurrentRepo);
    const dropOpen = untrack(deps.dropDrawerOpen);
    const canvas = untrack(deps.canvasLink);
    const search =
      navOpts?.search ??
      ((prev: unknown) =>
        buildRouterSearch({
          repo,
          dropDrawerOpen: dropOpen,
          canvas,
          screen: nextScreen,
          prev: { ...parseRootSearch(prev), ...parseScreenSearch(prev) },
        }));
    const run = (): Promise<void> => {
      if (nextScreen === 'overview') {
        const targetSubroute = navOpts?.overviewSubroute ?? untrack(deps.overviewSubroute);
        return fabrikRouter.navigate({
          to: overviewPath(targetSubroute),
          replace: navOpts?.replace,
          search,
        });
      }
      if (nextScreen === 'settings') {
        return fabrikRouter.navigate({
          to: '/settings/$section',
          params: { section: navOpts?.section ?? untrack(deps.settingsSection) },
          replace: navOpts?.replace,
          search,
        });
      }
      return fabrikRouter.navigate({
        to: '/$screen',
        params: { screen: nextScreen },
        replace: navOpts?.replace,
        search,
      });
    };
    run().catch(() => undefined);
  };

  const navigateFabrikRoute = (nextScreen: Screen, navOpts?: FabrikRouteNavigateOpts): void => {
    const repo = untrack(deps.getCurrentRepo);
    const dropOpen = untrack(deps.dropDrawerOpen);
    const mergedCanvas = { ...untrack(deps.canvasLink), ...navOpts?.canvasPatch };
    void withRouterSyncMuted(() => {
      navigateScreenRoute(nextScreen, {
        overviewSubroute: navOpts?.overviewSubroute,
        section: navOpts?.section,
        replace: navOpts?.replace ?? true,
        search: (prev) =>
          buildRouterSearch({
            repo,
            dropDrawerOpen: dropOpen,
            canvas: mergedCanvas,
            screen: nextScreen,
            prev: { ...parseRootSearch(prev), ...parseScreenSearch(prev) },
          }),
      });
    });
  };

  return { navigateScreenRoute, navigateFabrikRoute };
}
