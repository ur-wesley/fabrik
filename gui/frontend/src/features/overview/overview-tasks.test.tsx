import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { api } from '../../lib/api';
import { buildMockProjectOverview } from '../../lib/api/mock/mock-workspace-overview';
import { emptyNavTarget } from '../../lib/nav-history';
import { queryClient } from '../../lib/query-client';
import { useTerminalStore } from '../../stores/terminal-store';
import { emptyCanvasLink } from '../../types/canvas';
import type { RepoTaskItem } from '../../types/workspace';
import { clearOverviewCache } from './overview-cache';
import {
  buildTaskShellCommand,
  filterRepoTasks,
  resolveTaskWorkingDir,
  summarizeTaskRunners,
} from './overview-model';
import { OverviewView } from './overview-view';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

function createState(): AppState {
  return {
    currentRepo: 'C:\\Arbeit\\fabrik',
    recentRepos: [{ path: 'C:\\Arbeit\\fabrik', name: 'fabrik', parent: 'C:\\Arbeit' }],
    openTabs: ['C:\\Arbeit\\fabrik'],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    memFilterProject: true,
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

function createActions(overrides: Partial<AppActions> = {}): AppActions {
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
    ...overrides,
  };
}

async function flush(): Promise<void> {
  for (let i = 0; i < 6; i++) {
    await new Promise((r) => setTimeout(r, 10));
  }
}

describe('overview task discovery helpers', () => {
  const sampleTasks: readonly RepoTaskItem[] = [
    {
      id: 'mise:.:check',
      name: 'check',
      runner: 'mise',
      runner_bin: 'mise',
      runner_available: true,
      command: 'mise run check',
      raw_command: 'depends: cli:check',
      description: 'Run verification',
      source_file: 'mise.toml',
      working_dir: '',
      category: 'lint',
    },
    {
      id: 'bun:gui/frontend:guard',
      name: 'guard',
      runner: 'bun',
      runner_bin: 'bun',
      runner_available: true,
      command: 'bun run guard',
      raw_command: 'bun scripts/class-guard.ts src',
      description: '',
      source_file: 'gui/frontend/package.json',
      working_dir: 'gui/frontend',
      category: 'lint',
    },
    {
      id: 'dotnet:.:dotnet build',
      name: 'dotnet build',
      runner: 'dotnet',
      runner_bin: 'dotnet',
      runner_available: false,
      command: 'dotnet build',
      raw_command: 'dotnet build',
      description: 'Build .NET solution',
      source_file: 'App.sln',
      working_dir: '',
      category: 'build',
    },
  ];

  it('summarizes runners and filters by runner and query', () => {
    const summaries = summarizeTaskRunners(sampleTasks);
    expect(summaries.map((s) => `${s.runner}:${s.count}`)).toEqual(['mise:1', 'bun:1', 'dotnet:1']);

    expect(filterRepoTasks(sampleTasks, 'bun', '')).toHaveLength(1);
    expect(filterRepoTasks(sampleTasks, 'all', 'frontend')).toHaveLength(1);
    expect(filterRepoTasks(sampleTasks, 'all', 'dotnet')).toHaveLength(1);
  });

  it('builds shell command and working directory for root and subproject tasks', () => {
    expect(buildTaskShellCommand(sampleTasks[0] as RepoTaskItem)).toBe('mise run check');
    expect(buildTaskShellCommand(sampleTasks[1] as RepoTaskItem)).toBe(
      'cd gui/frontend && bun run guard',
    );
    expect(resolveTaskWorkingDir('C:\\Arbeit\\fabrik', sampleTasks[1] as RepoTaskItem)).toBe(
      'C:\\Arbeit\\fabrik\\gui\\frontend',
    );
  });
});

describe('OverviewTasksCard integration in OverviewView', () => {
  beforeEach(() => {
    clearOverviewCache();
    queryClient.clear();
  });

  afterEach(() => {
    clearOverviewCache();
    queryClient.clear();
  });

  it('filters tasks, opens source manifest, and runs tasks in terminal dock with workingDir', async () => {
    const openedEntities: string[] = [];
    const terminalStore = useTerminalStore();
    const openDockSpy = spyOn(terminalStore, 'openDock').mockResolvedValue();
    const createTabSpy = spyOn(terminalStore, 'createTab').mockResolvedValue(null);

    const mockOverview = buildMockProjectOverview(
      ['C:\\Arbeit\\fabrik'],
      createState().recentRepos,
    );
    const ovSpy = spyOn(api, 'projectOverview').mockImplementation(() =>
      fromPromise(Promise.resolve(mockOverview), (err) =>
        err instanceof Error ? err : new Error(String(err)),
      ),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const [state] = createStore<AppState>(createState());
    const actions = createActions({
      openEntity: async (ref) => {
        openedEntities.push(`${ref.kind}:${ref.id}`);
      },
    });

    const dispose = render(
      () => (
        <AppContext.Provider value={[state, actions]}>
          <OverviewView />
        </AppContext.Provider>
      ),
      host,
    );

    try {
      await flush();
      const card = host.querySelector('[aria-label="Runnable tasks"]');
      expect(card).not.toBeNull();
      expect(card?.textContent).toContain('cli:test');
      expect(card?.textContent).toContain('guard');

      const bunFilter = Array.from(
        host.querySelectorAll<HTMLButtonElement>('[aria-label="Filter tasks by runner"] button'),
      ).find((b) => b.textContent?.includes('bun'));
      expect(bunFilter).toBeDefined();
      bunFilter?.click();
      await flush();
      expect(card?.textContent).not.toContain('cli:test');
      expect(card?.textContent).toContain('guard');

      const runGuardBtn = card?.querySelector<HTMLButtonElement>('button[aria-label="Run guard"]');
      expect(runGuardBtn).toBeDefined();
      runGuardBtn?.click();
      await flush();

      expect(openDockSpy).toHaveBeenCalledWith('C:\\Arbeit\\fabrik');
      expect(createTabSpy).toHaveBeenCalledWith('C:\\Arbeit\\fabrik', {
        title: 'guard',
        command: 'bun run guard',
        workingDir: 'C:\\Arbeit\\fabrik\\gui\\frontend',
      });

      const manifestBtn = Array.from(
        card?.querySelectorAll<HTMLButtonElement>('button') ?? [],
      ).find((b) => b.textContent?.trim() === 'gui/frontend/package.json');
      manifestBtn?.click();
      await flush();
      expect(openedEntities).toContain('file:gui/frontend/package.json');
    } finally {
      ovSpy.mockRestore();
      openDockSpy.mockRestore();
      createTabSpy.mockRestore();
      dispose();
      host.remove();
    }
  });
});
