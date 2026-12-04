import { afterEach, beforeEach, describe, expect, mock, test } from 'bun:test';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink } from '../../types/canvas';
import type { DirectorySuggestions } from '../../types/workspace';
import { ProjectPicker } from './project-picker';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

let selectDirectoryMock: (initialDir: string) => Promise<string> = async () => '';
let suggestDirectoriesMock: (
  input: string,
  fallbackRoot: string,
  limit: number,
) => Promise<DirectorySuggestions> = async (input) => ({
  normalized_input: input,
  base_dir: '',
  exact_exists: false,
  exact_entry: null,
  entries: [],
});

void mock.module('../../../bindings/github.com/ur-wesley/fabrik/gui/index.js', () => {
  const workspaceService = {
    SelectDirectory: (initialDir: string) => selectDirectoryMock(initialDir),
    SuggestDirectories: (input: string, fallbackRoot: string, limit: number) =>
      suggestDirectoriesMock(input, fallbackRoot, limit),
    GetRecentRepos: async () => [],
    DiscoverRepos: async () => [],
    IsFabrikRepo: async () => true,
    IsGitRepo: async () => true,
    InitProject: async () => '{}',
    LiveStatus: async () => ({ live: false, last_ok: '', repo: '' }),
    NormalizeRepoPath: async (p: string) => p,
  };
  const proxy = new Proxy(
    {},
    {
      get(_target, serviceName) {
        if (serviceName === 'WorkspaceService') {
          return workspaceService;
        }
        return {};
      },
    },
  );
  return {
    CanvasService: proxy,
    ChatService: proxy,
    DesktopService: proxy,
    GitService: proxy,
    GraphService: proxy,
    IssueService: proxy,
    MemoryService: proxy,
    SchedulerService: proxy,
    TerminalService: proxy,
    WorkflowService: proxy,
    WorkspaceService: workspaceService,
  };
});

function createMockAppState(overrides: Partial<AppState> = {}): AppState {
  return {
    currentRepo: 'C:\\Arbeit\\fabrik',
    recentRepos: [],
    openTabs: ['C:\\Arbeit\\fabrik'],
    pickerOpen: true,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    memFilterProject: true,
    screen: 'graph',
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
    ...overrides,
  };
}

function createMockAppActions(
  setState: (patch: Partial<AppState>) => void,
  overrides: Partial<AppActions> = {},
): AppActions {
  return {
    setScreen: noop,
    setScreenState: noop,
    setSettingsSectionState: noop,
    openSettings: noop,
    navigateCanvas: noop,
    setCanvasState: noop,
    resetCanvas: noop,
    setCurrentRepo: (repo) => {
      setState({ currentRepo: repo, pickerOpen: false });
    },
    closeTab: noop,
    stepTab: noop,
    selectTabSlot: noop,
    reopenTab: noop,
    setPicker: (open) => {
      setState({ pickerOpen: open });
    },
    setPickerQuery: (query) => {
      setState({ pickerQuery: query });
    },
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

const flush = async (ms = 120): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve, ms));
};

function mountPicker(options?: {
  readonly state?: Partial<AppState>;
  readonly actions?: Partial<AppActions>;
}) {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const [state, setState] = createStore<AppState>(createMockAppState(options?.state));
  const actions = createMockAppActions(setState, options?.actions);
  const dispose = render(
    () => (
      <AppContext.Provider value={[state, actions]}>
        <ProjectPicker />
      </AppContext.Provider>
    ),
    host,
  );
  return {
    state,
    actions,
    unmount: () => {
      dispose();
      host.remove();
    },
  };
}

describe('ProjectPicker', () => {
  let activeUnmount: (() => void) | null = null;

  beforeEach(() => {
    selectDirectoryMock = async () => '';
    suggestDirectoriesMock = async (input) => ({
      normalized_input: input,
      base_dir: '',
      exact_exists: false,
      exact_entry: null,
      entries: [],
    });
  });

  afterEach(async () => {
    activeUnmount?.();
    activeUnmount = null;
    await flush(20);
  });

  test('renders select directory button and opens chosen folder from OS dialog', async () => {
    const chosen: string[] = [];
    const seenInitial: string[] = [];
    selectDirectoryMock = async (initialDir) => {
      seenInitial.push(initialDir);
      return 'C:\\Arbeit\\calplan';
    };

    const mounted = mountPicker({
      actions: {
        setCurrentRepo: (repo) => {
          chosen.push(repo);
        },
      },
    });
    activeUnmount = mounted.unmount;
    await flush(30);

    const browseBtn = document.querySelector<HTMLButtonElement>(
      'button[aria-label="Select directory"]',
    );
    expect(browseBtn).not.toBeNull();
    browseBtn?.click();
    await flush(30);

    expect(seenInitial).toEqual(['C:\\Arbeit\\fabrik']);
    expect(chosen).toEqual(['C:\\Arbeit\\calplan']);
  });

  test('autocompletes directories based on typed cross-platform input without malformed open label', async () => {
    suggestDirectoriesMock = async () => ({
      normalized_input: 'C:\\arbeit',
      base_dir: 'C:\\arbeit',
      exact_exists: true,
      exact_entry: {
        path: 'C:\\arbeit',
        name: 'arbeit',
        parent: 'C:\\',
        is_fabrik: false,
        is_git: false,
      },
      entries: [
        {
          path: 'C:\\arbeit\\calplan',
          name: 'calplan',
          parent: 'C:\\arbeit',
          is_fabrik: true,
          is_git: true,
        },
        {
          path: 'C:\\arbeit\\notes',
          name: 'notes',
          parent: 'C:\\arbeit',
          is_fabrik: false,
          is_git: false,
        },
      ],
    });

    const mounted = mountPicker({
      state: { pickerQuery: 'c:/arbeit/' },
    });
    activeUnmount = mounted.unmount;
    await flush(140);

    const dialog = document.querySelector('[role="dialog"]');
    expect(dialog).not.toBeNull();
    const text = dialog?.textContent ?? '';
    expect(text).not.toContain('open c:/arbeit/');
    expect(text).toContain('calplan');
    expect(text).toContain('notes');
    expect(text).toContain('fabrik');
  });

  test('Tab autocompletes highlighted directory into input with trailing separator and drill-in button works', async () => {
    suggestDirectoriesMock = async (input) => {
      if (input.toLowerCase().includes('calplan')) {
        return {
          normalized_input: 'C:\\Arbeit\\calplan',
          base_dir: 'C:\\Arbeit\\calplan',
          exact_exists: true,
          exact_entry: {
            path: 'C:\\Arbeit\\calplan',
            name: 'calplan',
            parent: 'C:\\Arbeit',
            is_fabrik: true,
            is_git: true,
          },
          entries: [],
        };
      }
      return {
        normalized_input: 'C:\\Arbeit\\cal',
        base_dir: 'C:\\Arbeit',
        exact_exists: false,
        exact_entry: null,
        entries: [
          {
            path: 'C:\\Arbeit\\calplan',
            name: 'calplan',
            parent: 'C:\\Arbeit',
            is_fabrik: true,
            is_git: true,
          },
        ],
      };
    };

    const mounted = mountPicker({
      state: { pickerQuery: 'c:/arbeit/cal' },
    });
    activeUnmount = mounted.unmount;
    await flush(140);

    const drillBtn = document.querySelector<HTMLButtonElement>(
      'button[aria-label="Browse inside calplan"]',
    );
    expect(drillBtn).not.toBeNull();
    drillBtn?.click();
    await flush(30);
    expect(mounted.state.pickerQuery).toBe('C:\\Arbeit\\calplan\\');
    expect(mounted.state.pickerOpen).toBe(true);
  });

  test('Tab key on input autocompletes highlighted directory', async () => {
    suggestDirectoriesMock = async () => ({
      normalized_input: 'C:\\Arbeit\\cal',
      base_dir: 'C:\\Arbeit',
      exact_exists: false,
      exact_entry: null,
      entries: [
        {
          path: 'C:\\Arbeit\\calplan',
          name: 'calplan',
          parent: 'C:\\Arbeit',
          is_fabrik: true,
          is_git: true,
        },
      ],
    });

    const mounted = mountPicker({
      state: { pickerQuery: 'c:/arbeit/cal' },
    });
    activeUnmount = mounted.unmount;
    await flush(140);

    const input = document.querySelector<HTMLInputElement>('input[aria-label="Filter projects"]');
    expect(input).not.toBeNull();
    input?.dispatchEvent(
      new window.KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }),
    );
    await flush(30);
    expect(mounted.state.pickerQuery).toBe('C:\\Arbeit\\calplan\\');
  });
});
