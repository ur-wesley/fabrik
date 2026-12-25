/* oxlint-disable eslint/max-lines -- navigation owns fabrik:// chat routing into the T3 frame. */
import { batch, createEffect, createSignal, on, untrack, type Accessor } from 'solid-js';
import {
  DEFAULT_DROP_OPEN,
  DEFAULT_SCREEN,
  STORAGE_ACTIVE_SCREEN_KEY,
  STORAGE_DROP_OPEN_KEY,
  STORAGE_OVERVIEW_SUBROUTE_KEY,
  STORAGE_SETTINGS_SECTION_KEY,
} from '../../core/constants';
import { readBoolean, readString, writeBoolean, writeString } from '../../core/storage';
import { requestNavigate } from '../../features/overview/wiki-ui-store';
import {
  normalizeSettingsSection,
  type SectionId as SettingsSectionId,
} from '../../features/settings/settings-sections';
import {
  buildRouterSearch,
  overviewSubrouteFromPath,
  parseCanvasSearch,
  parseRootSearch,
  parseScreenSearch,
  screenFromLocation,
  settingsSectionFromPath,
} from '../../lib/canvas-route-search';
import type { AppEntityRef } from '../../lib/entity-links';
import { isEmbedded, restrictScreenForHost } from '../../lib/embed';
import {
  backNavSnapshot,
  canNavBack,
  canNavForward,
  emptyNavTarget,
  formatNavLabel,
  forwardNavSnapshot,
  initialNavHistory,
  navBack,
  navForward,
  pushNavSnapshot,
  replaceTopNavSnapshot,
  type NavEntityTarget,
  type NavHistoryState,
  type NavSnapshot,
} from '../../lib/nav-history';
import {
  openChatEntityInT3,
  planEntityNavigation,
  resolveThoughtBoard,
} from '../../lib/open-entity';
import { withRouterSyncMuted } from '../../lib/router-sync-mute';
import { fabrikRouter } from '../../router';
import { emptyCanvasLink, type CanvasDeepLink, type CanvasNavPatch } from '../../types/canvas';
import {
  isScreen,
  normalizeOverviewSubroute,
  type OverviewSubroute,
  type Screen,
} from '../../types/workspace';
import { scopedStorageKey } from '../workspace-persistence';
import { useAppFileOps } from './use-app-file-ops';
import { createAppRouteNavigator, createNavSnapshotBuilder } from './use-app-route-nav';

export interface UseAppNavigationOptions {
  readonly initialRepo: string | null;
  readonly getCurrentRepo: Accessor<string | null>;
  readonly onSwitchRepo: (repo: string) => void;
}

function currentRouterSearch(): ReturnType<typeof parseCanvasSearch> {
  return parseCanvasSearch(fabrikRouter.state.location.search);
}

/** Frozen singleton so clearing an already-empty target never allocates or re-notifies. */
const EMPTY_NAV_TARGET: NavEntityTarget = Object.freeze(emptyNavTarget());

function isNavTargetEmpty(target: NavEntityTarget): boolean {
  return Object.values(target).every((value) => value === null);
}

const persistString =
  (key: string) =>
  (value: string): void =>
    writeString(key, value);

// Embedded mode skips the screen write so it never overwrites the saved desktop preference.
function persistActiveScreen(value: Screen): void {
  if (!isEmbedded()) writeString(STORAGE_ACTIVE_SCREEN_KEY, value);
}
// Read and written through the scoped key at call time: the Drop drawer state of a remote never
// mixes with this machine's, and an in-place environment switch picks up the new key.
const dropOpenStorageKey = (): string => scopedStorageKey(STORAGE_DROP_OPEN_KEY);
const persistDropOpen = (value: boolean): void => writeBoolean(dropOpenStorageKey(), value);

export function useAppNavigation(opts: UseAppNavigationOptions) {
  const initialScreen = (() => {
    const pathname = fabrikRouter.state.location.pathname;
    const raw = readString(STORAGE_ACTIVE_SCREEN_KEY, DEFAULT_SCREEN) ?? DEFAULT_SCREEN;
    const fallback = isScreen(raw) ? raw : DEFAULT_SCREEN;
    return restrictScreenForHost(screenFromLocation(pathname, undefined, fallback));
  })();
  const initialOverviewSubroute = overviewSubrouteFromPath(
    fabrikRouter.state.location.pathname,
    undefined,
    normalizeOverviewSubroute(readString(STORAGE_OVERVIEW_SUBROUTE_KEY, 'code') ?? 'code', 'code'),
  );
  const initialSettingsSection = settingsSectionFromPath(
    fabrikRouter.state.location.pathname,
    undefined,
    normalizeSettingsSection(
      readString(STORAGE_SETTINGS_SECTION_KEY, 'workspace') ?? 'workspace',
      'workspace',
    ),
  );

  const [screen, setScreenSignal] = createSignal<Screen>(initialScreen);
  const [overviewSubroute, setOverviewSubrouteSignal] =
    createSignal<OverviewSubroute>(initialOverviewSubroute);
  const [settingsSection, setSettingsSectionSignal] =
    createSignal<SettingsSectionId>(initialSettingsSection);
  const [canvasLink, setCanvasLink] = createSignal<CanvasDeepLink>(emptyCanvasLink());
  const [dropDrawerOpen, setDropDrawerOpenSignal] = createSignal<boolean>(
    readBoolean(dropOpenStorageKey(), DEFAULT_DROP_OPEN),
  );
  const fileOps = useAppFileOps(opts.getCurrentRepo);
  const [navTarget, setNavTargetSignal] = createSignal<NavEntityTarget>(emptyNavTarget());
  const [navHistory, setNavHistory] = createSignal<NavHistoryState>(
    initialNavHistory(opts.initialRepo, initialScreen, {
      overviewSubroute: initialOverviewSubroute,
      settingsSection: initialSettingsSection,
      label: formatNavLabel(initialScreen, {
        overviewSubroute: initialOverviewSubroute,
        settingsSection: initialSettingsSection,
      }),
    }),
  );

  const { navigateScreenRoute, navigateFabrikRoute } = createAppRouteNavigator({
    getCurrentRepo: opts.getCurrentRepo,
    dropDrawerOpen,
    canvasLink,
    overviewSubroute,
    settingsSection,
  });

  let sameTurnNavActive = false;
  let restoringSnapshot = false;

  const buildCurrentSnapshot = createNavSnapshotBuilder({
    getCurrentRepo: opts.getCurrentRepo,
    screen,
    overviewSubroute,
    settingsSection,
    canvasLink,
    navTarget,
  });

  const recordNavSnapshot = (snap: NavSnapshot): void => {
    if (sameTurnNavActive) {
      setNavHistory((prev) => replaceTopNavSnapshot(prev, snap));
      return;
    }
    const prev = navHistory();
    const next = pushNavSnapshot(prev, snap);
    if (next === prev) {
      return;
    }
    setNavHistory(next);
    sameTurnNavActive = true;
    queueMicrotask(() => {
      sameTurnNavActive = false;
    });
  };

  const setScreenState = (next: Screen): void => {
    const target = restrictScreenForHost(next);
    if (screen() !== target) {
      setScreenSignal(target);
    }
  };

  const setOverviewSubrouteState = (next: OverviewSubroute): void => {
    if (overviewSubroute() !== next) {
      setOverviewSubrouteSignal(next);
    }
  };

  const setSettingsSectionState = (next: SettingsSectionId): void => {
    if (settingsSection() !== next) {
      setSettingsSectionSignal(next);
    }
  };

  const clearNavTarget = (): void => {
    if (!isNavTargetEmpty(untrack(navTarget))) {
      setNavTargetSignal(EMPTY_NAV_TARGET);
    }
  };

  const setScreen = (next: Screen): void => {
    const target = restrictScreenForHost(next);
    const subroute = untrack(overviewSubroute);
    const section = untrack(settingsSection);
    batch(() => {
      clearNavTarget();
      setScreenState(target);
      recordNavSnapshot(
        buildCurrentSnapshot({
          screen: target,
          overviewSubroute: subroute,
          settingsSection: section,
          target: EMPTY_NAV_TARGET,
        }),
      );
    });
    void navigateFabrikRoute(target, {
      section: target === 'settings' ? section : undefined,
      overviewSubroute: target === 'overview' ? subroute : undefined,
    });
  };

  const openOverview = (subroute?: OverviewSubroute, wikiSlug?: string): void => {
    const target = subroute ?? untrack(overviewSubroute);
    batch(() => {
      clearNavTarget();
      setOverviewSubrouteState(target);
      setScreenState('overview');
      recordNavSnapshot(
        buildCurrentSnapshot({
          screen: 'overview',
          overviewSubroute: target,
          target: EMPTY_NAV_TARGET,
        }),
      );
    });
    if (target === 'wiki' && wikiSlug !== undefined && wikiSlug !== '') {
      requestNavigate(wikiSlug);
    }
    void navigateFabrikRoute('overview', { overviewSubroute: target });
  };

  const openSettings = (section?: SettingsSectionId): void => {
    const target = section ?? untrack(settingsSection);
    batch(() => {
      clearNavTarget();
      setSettingsSectionState(target);
      setScreenState('settings');
      recordNavSnapshot(
        buildCurrentSnapshot({
          screen: 'settings',
          settingsSection: target,
          target: EMPTY_NAV_TARGET,
        }),
      );
    });
    void navigateFabrikRoute('settings', { section: target });
  };

  const setDropDrawerOpenState = (open: boolean): void => {
    if (dropDrawerOpen() !== open) {
      setDropDrawerOpenSignal(open);
    }
  };

  const setDropDrawerOpen = (open: boolean): void => {
    setDropDrawerOpenState(open);
    const activeScreen = untrack(screen);
    const repo = untrack(opts.getCurrentRepo);
    const canvas = untrack(canvasLink);
    void withRouterSyncMuted(() =>
      navigateScreenRoute(activeScreen, {
        search: (prev) =>
          buildRouterSearch({
            repo,
            dropDrawerOpen: open,
            canvas,
            screen: activeScreen,
            prev: { ...parseRootSearch(prev), ...parseScreenSearch(prev) },
          }),
      }),
    );
  };

  const toggleDropDrawer = (): void => {
    // Delegate so the `?drop=` search param is rewritten with the new state; otherwise
    // RouterLocationSync would immediately revert the flipped signal.
    setDropDrawerOpen(!untrack(dropDrawerOpen));
  };

  const setCanvasState = (patch: CanvasNavPatch): boolean => {
    const prev = canvasLink();
    const next = { ...prev, ...patch };
    if (
      prev.sub === next.sub &&
      prev.projectId === next.projectId &&
      prev.boardId === next.boardId &&
      prev.branchId === next.branchId &&
      prev.thoughtId === next.thoughtId &&
      prev.sessionId === next.sessionId
    ) {
      return false;
    }
    setCanvasLink(next);
    return true;
  };

  const navigateCanvas = (patch: CanvasNavPatch): void => {
    const next = { ...untrack(canvasLink), ...patch };
    const changed = setCanvasState(patch);
    if (!changed) {
      return;
    }
    const activeScreen = untrack(screen);
    const repo = untrack(opts.getCurrentRepo);
    const dropOpen = untrack(dropDrawerOpen);
    recordNavSnapshot(
      buildCurrentSnapshot({
        screen: activeScreen,
        canvas: next,
      }),
    );
    void withRouterSyncMuted(() =>
      navigateScreenRoute(activeScreen, {
        replace: true,
        search: (prev) =>
          buildRouterSearch({
            repo,
            dropDrawerOpen: dropOpen,
            canvas: next,
            screen: activeScreen,
            prev: { ...parseRootSearch(prev), ...parseScreenSearch(prev) },
          }),
      }),
    );
  };

  const resetCanvas = (): void => {
    setCanvasLink(emptyCanvasLink());
  };

  const syncRouterToSnapshot = (snap: NavSnapshot): Promise<void> | void => {
    const dropOpen = untrack(dropDrawerOpen);
    const searchObj = buildRouterSearch({
      repo: snap.repo,
      dropDrawerOpen: dropOpen,
      canvas: snap.canvas,
      screen: snap.screen,
      prev: currentRouterSearch(),
    });
    return withRouterSyncMuted(() =>
      navigateScreenRoute(snap.screen, {
        overviewSubroute: snap.overviewSubroute,
        section: snap.settingsSection,
        replace: true,
        search: searchObj,
      }),
    );
  };

  const applyNavSnapshot = (snap: NavSnapshot): void => {
    if (snap.repo !== null && snap.repo !== '' && snap.repo !== opts.getCurrentRepo()) {
      restoringSnapshot = true;
      try {
        opts.onSwitchRepo(snap.repo);
      } finally {
        restoringSnapshot = false;
      }
    }
    batch(() => {
      const target = snap.target;
      if (isNavTargetEmpty(target)) clearNavTarget();
      else setNavTargetSignal(target);
      if (snap.screen === 'overview' && snap.overviewSubroute !== undefined) {
        setOverviewSubrouteState(snap.overviewSubroute);
      }
      if (snap.screen === 'settings' && snap.settingsSection !== undefined) {
        setSettingsSectionState(snap.settingsSection);
      }
      setScreenState(snap.screen);
      setCanvasLink(snap.canvas);
    });
  };

  const pushHistorySnapshot = (snap: NavSnapshot): void => {
    batch(() => {
      sameTurnNavActive = false;
      setNavHistory((prev) => pushNavSnapshot(prev, snap));
      applyNavSnapshot(snap);
    });
    void syncRouterToSnapshot(snap);
  };

  const openEntity = async (ref: AppEntityRef): Promise<void> => {
    if (ref.kind === 'agent') {
      return;
    }
    if (ref.kind === 'file') {
      fileOps.openFileViewer(ref.id);
      return;
    }
    const canvas = canvasLink();
    let plan = planEntityNavigation(ref, canvas);
    if (ref.kind === 'thought') {
      const boardId = await resolveThoughtBoard(ref.id);
      if (boardId !== null && boardId !== '') {
        plan = {
          ...plan,
          canvasPatch: {
            ...plan.canvasPatch,
            sub: 'viewport',
            boardId,
            thoughtId: ref.id,
          },
        };
      }
    }
    const snap: NavSnapshot = {
      repo: opts.getCurrentRepo(),
      screen: plan.screen,
      settingsSection: untrack(settingsSection),
      canvas: { ...canvas, ...plan.canvasPatch },
      target: plan.target,
      label: plan.label,
    };
    if (ref.kind === 'drop') {
      // Open before the router sync below so the `?drop=open` search is part of that single
      // navigation instead of a second, duplicate `fabrikRouter.navigate` call afterwards.
      setDropDrawerOpenState(true);
    }
    if (ref.kind === 'chat') {
      openChatEntityInT3(ref.id);
    }
    pushHistorySnapshot(snap);
  };

  const recordRepoSwitch = (repo: string | null): void => {
    if (restoringSnapshot) {
      return;
    }
    const activeScreen = untrack(screen);
    const subroute = untrack(overviewSubroute);
    const section = untrack(settingsSection);
    const snap = buildCurrentSnapshot({
      repo,
      screen: activeScreen,
      overviewSubroute: subroute,
      settingsSection: section,
      canvas: emptyCanvasLink(),
      target: EMPTY_NAV_TARGET,
      includeRepoInLabel: true,
    });
    recordNavSnapshot(snap);
    void navigateFabrikRoute(activeScreen, {
      section: activeScreen === 'settings' ? section : undefined,
      overviewSubroute: activeScreen === 'overview' ? subroute : undefined,
    });
  };

  const recordLocationSnapshot = (): void => {
    recordNavSnapshot(buildCurrentSnapshot());
  };

  const goBack = (): void => {
    const back = navBack(navHistory());
    if (back === null) {
      return;
    }
    const entry = back.entries[back.index];
    if (entry === undefined) {
      return;
    }
    sameTurnNavActive = false;
    setNavHistory(back);
    applyNavSnapshot(entry);
    void syncRouterToSnapshot(entry);
  };

  const goForward = (): void => {
    const fwd = navForward(navHistory());
    if (fwd === null) {
      return;
    }
    const entry = fwd.entries[fwd.index];
    if (entry === undefined) {
      return;
    }
    sameTurnNavActive = false;
    setNavHistory(fwd);
    applyNavSnapshot(entry);
    void syncRouterToSnapshot(entry);
  };

  const resetForRepoSwitch = (): void => {
    batch(() => {
      setCanvasLink(emptyCanvasLink());
      clearNavTarget();
      fileOps.setFileViewerRefSignal(null);
      fileOps.setArtifactViewerTargetSignal(null);
    });
  };

  // Persist active screen, subroutes & Drop drawer open state to SQLite gui_state;
  // deferred so the initial boot does not write hydrated values straight back.
  createEffect(on(screen, persistActiveScreen, { defer: true }));
  createEffect(on(overviewSubroute, persistString(STORAGE_OVERVIEW_SUBROUTE_KEY), { defer: true }));
  createEffect(on(settingsSection, persistString(STORAGE_SETTINGS_SECTION_KEY), { defer: true }));
  createEffect(on(dropDrawerOpen, persistDropOpen, { defer: true }));

  return {
    screen,
    overviewSubroute,
    settingsSection,
    canvasLink,
    dropDrawerOpen,
    fileViewerRef: fileOps.fileViewerRef,
    artifactViewerTarget: fileOps.artifactViewerTarget,
    diffReview: fileOps.diffReview,
    navTarget,
    canGoBack: () => canNavBack(navHistory()),
    canGoForward: () => canNavForward(navHistory()),
    backLabel: () => backNavSnapshot(navHistory())?.label ?? '',
    forwardLabel: () => forwardNavSnapshot(navHistory())?.label ?? '',
    navHistory,
    setNavHistory,
    currentRouterSearch,
    navigateScreenRoute,
    applyNavSnapshot,
    setScreen,
    setScreenState,
    setOverviewSubrouteState,
    openOverview,
    setSettingsSectionState,
    openSettings,
    navigateCanvas,
    setCanvasState,
    resetCanvas,
    toggleDropDrawer,
    setDropDrawerOpen,
    setDropDrawerOpenState,
    openEntity,
    openFileViewer: fileOps.openFileViewer,
    closeFileViewer: fileOps.closeFileViewer,
    openArtifactViewer: fileOps.openArtifactViewer,
    closeArtifactViewer: fileOps.closeArtifactViewer,
    openDiffReview: fileOps.openDiffReview,
    closeDiffReview: fileOps.closeDiffReview,
    openFileInExternalEditor: fileOps.openFileInExternalEditor,
    revealFileInExplorer: fileOps.revealFileInExplorer,
    goBack,
    goForward,
    recordRepoSwitch,
    recordLocationSnapshot,
    resetForRepoSwitch,
  };
}
