import { createContext } from 'solid-js';
import type { SectionId as SettingsSectionId } from '../../features/settings/settings-ui';
import type { AppEntityRef } from '../../lib/entity-links';
import type { NavEntityTarget } from '../../lib/nav-history';
import type { DiffScope } from '../../stores/diff-prefs';
import type { CanvasDeepLink, CanvasNavPatch } from '../../types/canvas';
import type { LaneKey } from '../../types/issue';
import type { OverviewSubroute, RecentRepo, Screen } from '../../types/workspace';

export interface DiffReviewRequest {
  readonly title?: string;
  readonly diff: string;
  readonly repoPath?: string;
  readonly defaultScope?: DiffScope;
  readonly hasJob?: boolean;
}

export interface ArtifactViewerTarget {
  readonly sessionId: string;
  readonly artifactId: string;
  readonly title: string;
  readonly path: string;
  readonly kind: string;
  readonly scope: string;
  readonly revision: number;
}

export type { NavEntityTarget };

export interface SetCurrentRepoOptions {
  /** False for host/T3-driven switches so they never call EnsureT3Project. */
  readonly ensureT3?: boolean;
}

// Mirrors gui/src/workspace.rs PersistedState: recents capped at 12,
// open tabs capped at 8, plus the selected tab and shared UI prefs.
export const MAX_RECENTS = 12;
export const MAX_TABS = 8;
export const MAX_TAB_SLOT = 8;

export interface AppState {
  readonly currentRepo: string | null;
  readonly recentRepos: readonly RecentRepo[];
  readonly openTabs: readonly string[];
  /** True once the first backend recent-repo merge has completed. */
  readonly reposHydrated?: boolean;
  /** Increments on user-initiated repo picks (tab, picker, hotkey). */
  readonly repoPickSeq?: number;
  readonly canReopenTab?: boolean;
  readonly pickerOpen: boolean;
  readonly pickerQuery: string;
  readonly pickerSelected: number;
  readonly repoInitialized: boolean;
  readonly repoIsGit: boolean;
  readonly initInProgress: boolean;
  readonly memFilterProject: boolean;
  readonly screen: Screen;
  readonly overviewSubroute?: OverviewSubroute;
  readonly settingsSection: SettingsSectionId;
  readonly canvas: CanvasDeepLink;
  readonly searchQuery: string;
  readonly activeLaneFilter: LaneKey | 'all';
  readonly isLoading: boolean;
  readonly error: string | null;
  readonly dropDrawerOpen: boolean;
  readonly commandPaletteOpen: boolean;
  readonly fileViewerRef: string | null;
  readonly artifactViewerTarget: ArtifactViewerTarget | null;
  readonly diffReview?: DiffReviewRequest | null;
  readonly newRootTrigger: number;
  readonly navTarget: NavEntityTarget;
  readonly canGoBack: boolean;
  readonly canGoForward: boolean;
  readonly backLabel: string;
  readonly forwardLabel: string;
}

export interface AppActions {
  readonly setScreen: (screen: Screen) => void;
  readonly setScreenState: (screen: Screen) => void;
  readonly setOverviewSubrouteState?: (subroute: OverviewSubroute) => void;
  readonly openOverview?: (subroute?: OverviewSubroute, wikiSlug?: string) => void;
  readonly setSettingsSectionState: (section: SettingsSectionId) => void;
  readonly openSettings: (section?: SettingsSectionId) => void;
  readonly navigateCanvas: (patch: CanvasNavPatch) => void;
  readonly setCanvasState: (patch: CanvasNavPatch) => void;
  readonly resetCanvas: () => void;
  readonly setCurrentRepo: (repo: string, options?: SetCurrentRepoOptions) => void;
  readonly closeTab: (path: string) => void;
  readonly closeOtherTabs?: (path: string) => void;
  readonly closeTabsToRight?: (path: string) => void;
  readonly closeAllTabs?: () => void;
  readonly reorderTab?: (fromIndex: number, toIndex: number) => void;
  readonly stepTab: (delta: number) => void;
  readonly selectTabSlot: (slot: number) => void;
  readonly reopenTab: () => void;
  readonly setPicker: (open: boolean) => void;
  readonly setPickerQuery: (query: string) => void;
  readonly movePicker: (delta: number) => void;
  readonly setSearchQuery: (query: string) => void;
  readonly setActiveLaneFilter: (filter: LaneKey | 'all') => void;
  readonly setMemFilterProject: (value: boolean) => void;
  readonly toggleMemFilterProject: () => void;
  readonly removeRecentRepo: (path: string) => void;
  readonly clearRecentRepos: () => void;
  /** Adds known projects (e.g. T3 projects) to recents without opening tabs. */
  readonly mergeKnownProjects?: (paths: readonly string[]) => void;
  readonly refreshRepos: () => Promise<void>;
  readonly initProject: () => Promise<void>;
  readonly toggleDropDrawer: () => void;
  readonly setDropDrawerOpen: (open: boolean) => void;
  readonly setDropDrawerOpenState: (open: boolean) => void;
  readonly setCommandPaletteOpen: (open: boolean) => void;
  readonly toggleCommandPalette: () => void;
  readonly requestNewRoot: () => void;
  readonly consumeNewRoot: () => boolean;
  readonly openEntity: (ref: AppEntityRef) => Promise<void>;
  readonly openFileViewer: (fileRef: string) => void;
  readonly closeFileViewer: () => void;
  readonly openArtifactViewer: (target: ArtifactViewerTarget) => void;
  readonly closeArtifactViewer: () => void;
  readonly openDiffReview?: (request: DiffReviewRequest) => void;
  readonly closeDiffReview?: () => void;
  readonly openFileInExternalEditor: (fileRef: string) => Promise<void>;
  readonly revealFileInExplorer: (fileRef: string) => Promise<void>;
  readonly goBack: () => void;
  readonly goForward: () => void;
  readonly recordLocationSnapshot?: () => void;
}

export type AppContextValue = readonly [AppState, AppActions];

export const AppContext = createContext<AppContextValue>();
