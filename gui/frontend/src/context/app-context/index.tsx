import { createSignal, useContext, type JSX, type ParentProps } from 'solid-js';
import type { LaneKey } from '../../types/issue';
import { loadPersistedWorkspace, resolveInitialSelectedRepo } from '../workspace-persistence';
import { AppContext, type AppActions, type AppContextValue, type AppState } from './types';
import { useAppNavigation } from './use-app-navigation';
import { useAppShortcuts } from './use-app-shortcuts';
import { useWorkspaceTabs, type ChatSessionMovedInfo } from './use-workspace-tabs';

export {
  AppContext,
  type AppActions,
  type AppContextValue,
  type AppState,
  type NavEntityTarget,
  type SetCurrentRepoOptions,
} from './types';

const noopVoid = (): void => undefined;
const noopRepo = (_repo: string): void => undefined;
const noChatSession = (): string | null => null;

export function AppProvider(props: ParentProps): JSX.Element {
  const initial = loadPersistedWorkspace();
  const initialRepo = resolveInitialSelectedRepo(initial);

  const [searchQuery, setSearchQuery] = createSignal<string>('');
  const [activeLaneFilter, setActiveLaneFilter] = createSignal<LaneKey | 'all'>('all');
  const [commandPaletteOpen, setCommandPaletteOpenSignal] = createSignal(false);
  const [newRootTrigger, setNewRootTrigger] = createSignal(0);

  let resetNavForRepoSwitch: () => void = noopVoid;
  let switchRepo: (repo: string) => void = noopRepo;
  let activeChatSessionForTabs: () => string | null = noChatSession;
  let applyMovedChatSelection: (info: ChatSessionMovedInfo) => void = noopVoid;

  const tabs = useWorkspaceTabs({
    initial,
    screen: () => nav.screen(),
    onRepoReset: () => {
      setSearchQuery('');
      setActiveLaneFilter('all');
      resetNavForRepoSwitch();
    },
    onRepoSwitched: (repo) => {
      nav.recordRepoSwitch(repo);
    },
    activeChatSessionId: () => activeChatSessionForTabs(),
    onChatSessionMoved: (info) => {
      applyMovedChatSelection(info);
    },
  });

  const nav = useAppNavigation({
    initialRepo,
    getCurrentRepo: tabs.currentRepo,
    onSwitchRepo: (repo) => switchRepo(repo),
  });

  resetNavForRepoSwitch = nav.resetForRepoSwitch;
  switchRepo = tabs.setCurrentRepo;
  activeChatSessionForTabs = () => nav.canvasLink().sessionId ?? null;
  applyMovedChatSelection = (info) => {
    if (info.boardId === '' && info.sessionId === '') {
      return;
    }
    nav.navigateCanvas({
      boardId: info.boardId !== '' ? info.boardId : undefined,
      sessionId: info.sessionId !== '' ? info.sessionId : undefined,
    });
  };

  const setCommandPaletteOpen = (open: boolean): void => {
    setCommandPaletteOpenSignal(open);
  };

  const toggleCommandPalette = (): void => {
    setCommandPaletteOpenSignal((prev) => !prev);
  };

  const requestNewRoot = (): void => {
    if (nav.screen() !== 'graph') {
      nav.setScreen('graph');
    }
    setNewRootTrigger((prev) => prev + 1);
  };

  const consumeNewRoot = (): boolean => {
    if (newRootTrigger() <= 0) {
      return false;
    }
    setNewRootTrigger(0);
    return true;
  };

  useAppShortcuts({
    currentRepo: tabs.currentRepo,
    screen: nav.screen,
    dropDrawerOpen: nav.dropDrawerOpen,
    canvasLink: nav.canvasLink,
    pickerOpen: tabs.pickerOpen,
    commandPaletteOpen,
    searchQuery,
    navHistory: nav.navHistory,
    setNavHistory: nav.setNavHistory,
    currentRouterSearch: nav.currentRouterSearch,
    navigateScreenRoute: nav.navigateScreenRoute,
    applyNavSnapshot: nav.applyNavSnapshot,
    goBack: nav.goBack,
    goForward: nav.goForward,
    setPicker: tabs.setPicker,
    stepTab: tabs.stepTab,
    closeTab: tabs.closeTab,
    reopenTab: tabs.reopenTab,
    selectTabSlot: tabs.selectTabSlot,
    toggleDropDrawer: nav.toggleDropDrawer,
    toggleCommandPalette,
    setCommandPaletteOpen,
    requestNewRoot,
    setSearchQuery,
    setScreen: nav.setScreen,
    openSettings: nav.openSettings,
  });

  const state: AppState = {
    get currentRepo() {
      return tabs.currentRepo();
    },
    get recentRepos() {
      return tabs.recentRepos();
    },
    get openTabs() {
      return tabs.openTabs();
    },
    get reposHydrated() {
      return tabs.reposHydrated();
    },
    get repoPickSeq() {
      return tabs.repoPickSeq();
    },
    get canReopenTab() {
      return tabs.canReopenTab();
    },
    get pickerOpen() {
      return tabs.pickerOpen();
    },
    get pickerQuery() {
      return tabs.pickerQuery();
    },
    get pickerSelected() {
      return tabs.pickerSelected();
    },
    get repoInitialized() {
      return tabs.repoInitialized();
    },
    get repoIsGit() {
      return tabs.repoIsGit();
    },
    get initInProgress() {
      return tabs.initInProgress();
    },
    get memFilterProject() {
      return tabs.memFilterProject();
    },
    get screen() {
      return nav.screen();
    },
    get overviewSubroute() {
      return nav.overviewSubroute();
    },
    get settingsSection() {
      return nav.settingsSection();
    },
    get canvas() {
      return nav.canvasLink();
    },
    get searchQuery() {
      return searchQuery();
    },
    get activeLaneFilter() {
      return activeLaneFilter();
    },
    get isLoading() {
      return tabs.isLoading();
    },
    get error() {
      return tabs.error();
    },
    get dropDrawerOpen() {
      return nav.dropDrawerOpen();
    },
    get commandPaletteOpen() {
      return commandPaletteOpen();
    },
    get fileViewerRef() {
      return nav.fileViewerRef();
    },
    get artifactViewerTarget() {
      return nav.artifactViewerTarget();
    },
    get diffReview() {
      return nav.diffReview();
    },
    get newRootTrigger() {
      return newRootTrigger();
    },
    get navTarget() {
      return nav.navTarget();
    },
    get canGoBack() {
      return nav.canGoBack();
    },
    get canGoForward() {
      return nav.canGoForward();
    },
    get backLabel() {
      return nav.backLabel();
    },
    get forwardLabel() {
      return nav.forwardLabel();
    },
  };

  const actions: AppActions = {
    setScreen: nav.setScreen,
    setScreenState: nav.setScreenState,
    setOverviewSubrouteState: nav.setOverviewSubrouteState,
    openOverview: nav.openOverview,
    setSettingsSectionState: nav.setSettingsSectionState,
    openSettings: nav.openSettings,
    navigateCanvas: nav.navigateCanvas,
    setCanvasState: nav.setCanvasState,
    resetCanvas: nav.resetCanvas,
    setCurrentRepo: tabs.setCurrentRepo,
    closeTab: tabs.closeTab,
    closeOtherTabs: tabs.closeOtherTabs,
    closeTabsToRight: tabs.closeTabsToRight,
    closeAllTabs: tabs.closeAllTabs,
    reorderTab: tabs.reorderTab,
    stepTab: tabs.stepTab,
    selectTabSlot: tabs.selectTabSlot,
    reopenTab: tabs.reopenTab,
    setPicker: tabs.setPicker,
    setPickerQuery: tabs.setPickerQuery,
    movePicker: tabs.movePicker,
    setSearchQuery,
    setActiveLaneFilter,
    setMemFilterProject: tabs.setMemFilterProject,
    toggleMemFilterProject: tabs.toggleMemFilterProject,
    removeRecentRepo: tabs.removeRecentRepo,
    clearRecentRepos: tabs.clearRecentRepos,
    mergeKnownProjects: tabs.mergeKnownProjects,
    refreshRepos: tabs.refreshRepos,
    initProject: tabs.initProject,
    toggleDropDrawer: nav.toggleDropDrawer,
    setDropDrawerOpen: nav.setDropDrawerOpen,
    setDropDrawerOpenState: nav.setDropDrawerOpenState,
    setCommandPaletteOpen,
    toggleCommandPalette,
    requestNewRoot,
    consumeNewRoot,
    openEntity: nav.openEntity,
    openFileViewer: nav.openFileViewer,
    closeFileViewer: nav.closeFileViewer,
    openArtifactViewer: nav.openArtifactViewer,
    closeArtifactViewer: nav.closeArtifactViewer,
    openDiffReview: nav.openDiffReview,
    closeDiffReview: nav.closeDiffReview,
    openFileInExternalEditor: nav.openFileInExternalEditor,
    revealFileInExplorer: nav.revealFileInExplorer,
    goBack: nav.goBack,
    goForward: nav.goForward,
    recordLocationSnapshot: nav.recordLocationSnapshot,
  };

  const value: AppContextValue = [state, actions] as const;

  return <AppContext.Provider value={value}>{props.children}</AppContext.Provider>;
}

export function useAppContext(): AppContextValue {
  const context = useContext(AppContext);
  if (!context) {
    throw new Error('useAppContext must be used within an AppProvider');
  }
  return context;
}

/**
 * The app context when a provider is above this component, otherwise null. Use it in
 * components that are mounted both inside and outside `<AppProvider>` (tests, isolated
 * previews) and only need the actions when they are available.
 */
export function useOptionalAppContext(): AppContextValue | null {
  return useContext(AppContext) ?? null;
}
