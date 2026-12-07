import { untrack, type Accessor } from 'solid-js';
import type { SectionId as SettingsSectionId } from '../../features/settings/settings-sections';
import {
  buildRouterSearch,
  parseRootSearch,
  parseScreenSearch,
  type FabrikRouterSearch,
} from '../../lib/canvas-route-search';
import { formatNavLabel, type NavEntityTarget, type NavSnapshot } from '../../lib/nav-history';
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

export interface NavSnapshotOverrides {
  readonly repo?: string | null;
  readonly screen?: Screen;
  readonly overviewSubroute?: OverviewSubroute;
  readonly settingsSection?: SettingsSectionId;
  readonly canvas?: CanvasDeepLink;
  readonly target?: NavEntityTarget;
  readonly label?: string;
  readonly includeRepoInLabel?: boolean;
}

/** Builds the current nav snapshot, falling back to live app state for omitted fields. */
export function createNavSnapshotBuilder(deps: {
  readonly getCurrentRepo: Accessor<string | null>;
  readonly screen: Accessor<Screen>;
  readonly overviewSubroute: Accessor<OverviewSubroute>;
  readonly settingsSection: Accessor<SettingsSectionId>;
  readonly canvasLink: Accessor<CanvasDeepLink>;
  readonly navTarget: Accessor<NavEntityTarget>;
}): (overrides?: NavSnapshotOverrides) => NavSnapshot {
  return (overrides) => {
    const repo = overrides?.repo !== undefined ? overrides.repo : untrack(deps.getCurrentRepo);
    const nextScreen = overrides?.screen ?? untrack(deps.screen);
    const nextOverviewSubroute = overrides?.overviewSubroute ?? untrack(deps.overviewSubroute);
    const nextSection = overrides?.settingsSection ?? untrack(deps.settingsSection);
    const nextCanvas = overrides?.canvas ?? untrack(deps.canvasLink);
    const nextTarget = overrides?.target ?? untrack(deps.navTarget);
    const label =
      overrides?.label ??
      formatNavLabel(nextScreen, {
        overviewSubroute: nextOverviewSubroute,
        settingsSection: nextSection,
        canvas: nextCanvas,
        repo,
        includeRepo: overrides?.includeRepoInLabel,
      });
    return {
      repo,
      screen: nextScreen,
      overviewSubroute: nextOverviewSubroute,
      settingsSection: nextSection,
      canvas: nextCanvas,
      target: nextTarget,
      label,
    };
  };
}

export function createAppRouteNavigator(deps: {
  readonly getCurrentRepo: Accessor<string | null>;
  readonly dropDrawerOpen: Accessor<boolean>;
  readonly canvasLink: Accessor<CanvasDeepLink>;
  readonly overviewSubroute: Accessor<OverviewSubroute>;
  readonly settingsSection: Accessor<SettingsSectionId>;
}) {
  interface PendingNav {
    readonly seq: number;
    readonly path: string;
    readonly screen: Screen;
    readonly navOpts: RouteNavigateOptions | undefined;
  }

  /** Monotonic guard so a slow, superseded navigation cannot settle the location on stale state. */
  let navSeq = 0;
  let latestNav: PendingNav | undefined;

  /** The pathname a navigation settles on, used to detect that a stale commit won. */
  const targetPathFor = (nextScreen: Screen, navOpts: RouteNavigateOptions | undefined): string => {
    if (nextScreen === 'overview') {
      return overviewPath(navOpts?.overviewSubroute ?? untrack(deps.overviewSubroute));
    }
    if (nextScreen === 'settings') {
      return `/settings/${navOpts?.section ?? untrack(deps.settingsSection)}`;
    }
    return `/${nextScreen}`;
  };

  const runScreenRoute = (
    nextScreen: Screen,
    navOpts: RouteNavigateOptions | undefined,
  ): Promise<void> => {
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

  const navigateScreenRoute = (
    nextScreen: Screen,
    navOpts?: RouteNavigateOptions,
  ): Promise<void> => {
    navSeq += 1;
    const seq = navSeq;
    const path = targetPathFor(nextScreen, navOpts);
    latestNav = { seq, path, screen: nextScreen, navOpts };
    return (async (): Promise<void> => {
      try {
        await runScreenRoute(nextScreen, navOpts);
        const latest = latestNav;
        // Only re-assert when the superseded commit is what the location currently shows and a
        // newer destination differs; a foreign navigation that won in the meantime is left alone.
        const staleWon =
          latest !== undefined &&
          latest.seq !== seq &&
          fabrikRouter.state.location.pathname === path;
        if (latest !== undefined && staleWon && latest.path !== path) {
          // A newer navigation started while this one was in flight. Re-assert it so the
          // superseded commit cannot leave the route (and the synced state) on a stale screen.
          await withRouterSyncMuted(() => runScreenRoute(latest.screen, latest.navOpts));
        }
      } catch {
        // Navigations reject on redirects and aborted matches; RouterLocationSync reconciles.
      }
    })();
  };

  const navigateFabrikRoute = async (
    nextScreen: Screen,
    navOpts?: FabrikRouteNavigateOpts,
  ): Promise<void> => {
    const repo = untrack(deps.getCurrentRepo);
    const dropOpen = untrack(deps.dropDrawerOpen);
    const mergedCanvas = { ...untrack(deps.canvasLink), ...navOpts?.canvasPatch };
    // Awaiting keeps `routerSyncMuted` above zero until TanStack Router's async
    // navigate / microtask match commit has actually landed.
    await withRouterSyncMuted(() =>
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
      }),
    );
  };

  return { navigateScreenRoute, navigateFabrikRoute };
}
