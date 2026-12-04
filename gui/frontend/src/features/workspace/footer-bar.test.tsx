import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import type { ConnectedDevice } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { EnvironmentService } from '../../lib/api/services.gen';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink } from '../../types/canvas';
import {
  localEnvView,
  resetEnvRuntimeForTest,
  resolvedCall,
  shareStateView,
} from '../environments/env-test-support';
import {
  resetEnvironmentsStoreForTest,
  useEnvironmentsStore,
} from '../environments/use-environments';
import { FooterBar } from './footer-bar';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

const laptop: ConnectedDevice = {
  device_id: 'dev-a',
  name: 'Laptop',
  ip: '10.0.0.2',
  since: '2026-12-02T10:00:00Z',
};

function createMockAppState(): AppState {
  return {
    currentRepo: null,
    recentRepos: [],
    openTabs: [],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    memFilterProject: false,
    screen: 'overview',
    settingsSection: 'workspace',
    canvas: emptyCanvasLink(),
    searchQuery: '',
    activeLaneFilter: 'all',
    isLoading: false,
    error: null,
    dropDrawerOpen: false,
    commandPaletteOpen: false,
    fileViewerRef: null,
    artifactViewerTarget: null,
    newRootTrigger: 0,
    navTarget: emptyNavTarget(),
    canGoBack: false,
    canGoForward: false,
    backLabel: '',
    forwardLabel: '',
  };
}

function createMockAppActions(): AppActions {
  return {
    setScreen: noop,
    setScreenState: noop,
    setSettingsSectionState: noop,
    openSettings: noop,
    navigateCanvas: noop,
    setCanvasState: noop,
    resetCanvas: noop,
    setCurrentRepo: noop,
    closeTab: noop,
    stepTab: noop,
    selectTabSlot: noop,
    reopenTab: noop,
    setPicker: noop,
    setPickerQuery: noop,
    movePicker: noop,
    setSearchQuery: noop,
    setActiveLaneFilter: noop,
    setMemFilterProject: noop,
    toggleMemFilterProject: noop,
    removeRecentRepo: noop,
    clearRecentRepos: noop,
    refreshRepos: noopAsync,
    initProject: noopAsync,
    toggleDropDrawer: noop,
    setDropDrawerOpen: noop,
    setDropDrawerOpenState: noop,
    setCommandPaletteOpen: noop,
    toggleCommandPalette: noop,
    requestNewRoot: noop,
    consumeNewRoot: () => false,
    openEntity: noopAsync,
    openFileViewer: noop,
    closeFileViewer: noop,
    openArtifactViewer: noop,
    closeArtifactViewer: noop,
    openFileInExternalEditor: noopAsync,
    revealFileInExplorer: noopAsync,
    goBack: noop,
    goForward: noop,
  };
}

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

function mountFooter(): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const [state] = createStore<AppState>(createMockAppState());
  const dispose = render(
    () => (
      <AppContext.Provider value={[state, createMockAppActions()]}>
        <FooterBar repoPath="" issueCount={0} />
      </AppContext.Provider>
    ),
    host,
  );
  return { host, dispose };
}

describe('FooterBar left edge', () => {
  beforeEach(() => {
    resetEnvironmentsStoreForTest();
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView({ active: true })]),
    );
  });

  afterEach(async () => {
    resetEnvironmentsStoreForTest();
    await resetEnvRuntimeForTest();
  });

  it('renders the environment switcher as the leftmost footer item', async () => {
    await useEnvironmentsStore().refresh();
    const { host, dispose } = mountFooter();
    try {
      await flush();
      const footer = host.querySelector<HTMLElement>('[data-testid="footer-bar"]');
      expect(footer?.firstElementChild?.getAttribute('data-testid')).toBe('env-switcher');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('places the connected-devices indicator right after the switcher and before the live dot', async () => {
    await useEnvironmentsStore().refresh();
    useEnvironmentsStore().setShareState(
      shareStateView({ enabled: true, running: true, connected: [laptop] }),
    );
    const { host, dispose } = mountFooter();
    try {
      await flush();
      const switcher = host.querySelector('[data-testid="env-switcher"]');
      const devices = host.querySelector('[data-testid="connected-devices"]');
      const liveDot = host.querySelector('[data-testid="footer-live-dot"]');
      expect(switcher).not.toBeNull();
      expect(devices).not.toBeNull();
      expect(liveDot).not.toBeNull();
      if (switcher === null || devices === null || liveDot === null) {
        return;
      }
      expect(
        switcher.compareDocumentPosition(devices) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
      expect(
        devices.compareDocumentPosition(liveDot) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    } finally {
      dispose();
      host.remove();
    }
  });
});
