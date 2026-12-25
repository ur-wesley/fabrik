import {
  createHashHistory,
  createRootRoute,
  createRoute,
  createRouter,
  lazyRouteComponent,
  redirect,
} from '@tanstack/solid-router';
import { AppScreenOutlet } from './app-screen-outlet';
import { OutletErrorScreen, RouterErrorScreen } from './components/router-error-screen';
import {
  DEFAULT_SCREEN,
  STORAGE_ACTIVE_SCREEN_KEY,
  STORAGE_OVERVIEW_SUBROUTE_KEY,
  STORAGE_SETTINGS_SECTION_KEY,
} from './core/constants';
import { readString } from './core/storage';
import { normalizeSettingsSection } from './features/settings/settings-sections';
import { parseRootSearch, parseScreenSearch } from './lib/canvas-route-search';
import { isChatAvailable } from './lib/embed';
import { isScreen, normalizeOverviewSubroute } from './types/workspace';

const rootRoute = createRootRoute({
  validateSearch: parseRootSearch,
  component: lazyRouteComponent(() => import('./app'), 'App'),
});

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  beforeLoad: () => {
    const rawScreen = readString(STORAGE_ACTIVE_SCREEN_KEY, DEFAULT_SCREEN) ?? DEFAULT_SCREEN;
    const stored = isScreen(rawScreen) ? rawScreen : DEFAULT_SCREEN;
    // Embedded hosts bring their own chat: send the saved Chat preference to Overview
    // without writing storage, so the desktop screen preference stays untouched.
    const targetScreen = stored === 'chats' && !isChatAvailable() ? 'overview' : stored;
    if (targetScreen === 'settings') {
      const section = normalizeSettingsSection(
        readString(STORAGE_SETTINGS_SECTION_KEY, 'workspace') ?? 'workspace',
        'workspace',
      );
      throw redirect({
        to: '/settings/$section',
        params: { section },
        replace: true,
      });
    }
    if (targetScreen === 'overview') {
      const subroute = normalizeOverviewSubroute(
        readString(STORAGE_OVERVIEW_SUBROUTE_KEY, 'code') ?? 'code',
        'code',
      );
      if (subroute === 'wiki') {
        throw redirect({ to: '/overview/wiki', replace: true });
      }
      if (subroute === 'git') {
        throw redirect({ to: '/overview/git', replace: true });
      }
      throw redirect({ to: '/overview', replace: true });
    }
    throw redirect({
      to: '/$screen',
      params: { screen: targetScreen },
      replace: true,
    });
  },
});

const appShellRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: 'app-shell',
  validateSearch: parseScreenSearch,
  component: AppScreenOutlet,
  errorComponent: OutletErrorScreen,
});

const screenRoute = createRoute({
  getParentRoute: () => appShellRoute,
  path: '/$screen',
  params: {
    parse: (raw) => {
      const screen = raw.screen;
      if (screen !== undefined && isScreen(screen)) {
        return { screen };
      }
      return { screen: DEFAULT_SCREEN };
    },
    stringify: (params) => ({ screen: params.screen }),
  },
  beforeLoad: ({ params, search }) => {
    if (params.screen === 'chats' && !isChatAvailable()) {
      throw redirect({ to: '/overview', search, replace: true });
    }
    if (params.screen === 'settings') {
      throw redirect({
        to: '/settings/$section',
        params: { section: 'workspace' },
        search,
        replace: true,
      });
    }
  },
});

const overviewIndexRoute = createRoute({
  getParentRoute: () => appShellRoute,
  path: '/overview',
});

const overviewWikiRoute = createRoute({
  getParentRoute: () => appShellRoute,
  path: '/overview/wiki',
});

const overviewGitRoute = createRoute({
  getParentRoute: () => appShellRoute,
  path: '/overview/git',
});

const overviewSectionRoute = createRoute({
  getParentRoute: () => appShellRoute,
  path: '/overview/$section',
  params: {
    parse: (raw) => ({ section: normalizeOverviewSubroute(raw.section) }),
    stringify: (params) => ({ section: params.section }),
  },
  beforeLoad: ({ params, search }) => {
    if (params.section === 'wiki') {
      throw redirect({
        to: '/overview/wiki',
        search,
        replace: true,
      });
    }
    if (params.section === 'git') {
      throw redirect({
        to: '/overview/git',
        search,
        replace: true,
      });
    }
    throw redirect({
      to: '/overview',
      search,
      replace: true,
    });
  },
});

const settingsIndexRoute = createRoute({
  getParentRoute: () => appShellRoute,
  path: '/settings',
  beforeLoad: ({ search }) => {
    throw redirect({
      to: '/settings/$section',
      params: { section: 'workspace' },
      search,
      replace: true,
    });
  },
});

const settingsSectionRoute = createRoute({
  getParentRoute: () => appShellRoute,
  path: '/settings/$section',
  params: {
    parse: (raw) => ({ section: normalizeSettingsSection(raw.section) }),
    stringify: (params) => ({ section: params.section }),
  },
  beforeLoad: ({ location, params, search }) => {
    const segment = location.pathname.split('/').filter(Boolean)[1];
    if (segment !== undefined && segment !== params.section) {
      throw redirect({
        to: '/settings/$section',
        params: { section: params.section },
        search,
        replace: true,
      });
    }
  },
});

// Dev-only UI gallery (`#/gallery`). `import.meta.env.DEV` is a build-time constant, so release
// builds drop this route and its lazy import entirely.
const galleryRoute = import.meta.env.DEV
  ? createRoute({
      getParentRoute: () => rootRoute,
      path: '/gallery',
      component: lazyRouteComponent(() => import('./features/gallery/gallery-view'), 'GalleryView'),
    })
  : undefined;

const routeTree = rootRoute.addChildren([
  indexRoute,
  appShellRoute.addChildren([
    screenRoute,
    overviewIndexRoute,
    overviewWikiRoute,
    overviewGitRoute,
    overviewSectionRoute,
    settingsIndexRoute,
    settingsSectionRoute,
  ]),
  ...(galleryRoute === undefined ? [] : [galleryRoute]),
]);

const hashHistory = createHashHistory();

export const fabrikRouter = createRouter({
  routeTree,
  history: hashHistory,
  defaultPreload: false,
  defaultErrorComponent: RouterErrorScreen,
});

declare module '@tanstack/solid-router' {
  interface Register {
    router: typeof fabrikRouter;
  }
}
