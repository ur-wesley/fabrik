import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { setActiveEnvForTest } from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink } from '../../types/canvas';
import { resetRemotePermissionsForTest } from '../environments/use-remote-permissions';
import { ProjectPicker, remoteSuggestInput } from './project-picker';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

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

const flush = async (ms = 80): Promise<void> => {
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

// Kobalte reports role="dialog" or "alertdialog" depending on the run, so accept both.
function dialogEl(): Element | null {
  return (
    Array.from(document.querySelectorAll('[role]')).find((el) =>
      ['dialog', 'alertdialog'].includes(el.getAttribute('role') ?? ''),
    ) ?? null
  );
}

function buttonByText(text: string): HTMLButtonElement | undefined {
  return Array.from(document.querySelectorAll('button')).find(
    (button) => (button.textContent ?? '').trim() === text,
  );
}

const serverInfo = {
  hostname: 'box',
  os: 'linux',
  arch: 'amd64',
  app_version: 'test',
  roots: ['/srv/projects'],
  terminal: true,
};

const browseListing = {
  current_dir: '/srv/projects',
  parent_dir: '',
  roots: ['/srv/projects'],
  entries: [{ path: '/srv/projects/widgets', name: 'widgets', is_git_repo: true }],
};

let invoke: ReturnType<typeof spyOn<typeof EnvironmentService, 'Invoke'>>;
let browseArgs: string[] = [];
let suggestArgs: string[] = [];
let cloneArgs: string[] = [];

// Answers the remote RPCs the picker makes; anything else returns null.
function answerRemote(method: string, argsJSON: string): string {
  if (method === '$server.Permissions') {
    // A work-preset guest: may add projects (clone), so the clone entry is offered.
    return JSON.stringify({
      preset: 'work',
      all_projects: true,
      projects: [],
      caps: ['view', 'chat', 'run', 'edit', 'git_write', 'add_projects'],
      roots: ['/srv/projects'],
      terminal: false,
      device_id: 'dev-1',
      device_name: 'Laptop',
    });
  }
  if (method === 'ServerInfoService.Info') {
    return JSON.stringify(serverInfo);
  }
  if (method === 'ServerInfoService.BrowseDirectories') {
    browseArgs.push(argsJSON);
    return JSON.stringify(browseListing);
  }
  if (method === 'ServerInfoService.SuggestDirectories') {
    suggestArgs.push(argsJSON);
    return JSON.stringify({ base: '', entries: [] });
  }
  if (method === 'ServerInfoService.CloneRepo') {
    cloneArgs.push(argsJSON);
    return JSON.stringify('/srv/projects/widgets');
  }
  return 'null';
}

beforeEach(() => {
  resetRemotePermissionsForTest();
  setActiveEnvForTest('remote-1');
  browseArgs = [];
  suggestArgs = [];
  cloneArgs = [];
  invoke = spyOn(EnvironmentService, 'Invoke');
  invoke.mockImplementation(
    (_env: string, method: string, argsJSON: string) =>
      Promise.resolve(answerRemote(method, argsJSON)) as never,
  );
});

afterEach(async () => {
  activeUnmount?.();
  activeUnmount = null;
  invoke.mockRestore();
  setActiveEnvForTest('local');
  await flush(20);
});

let activeUnmount: (() => void) | null = null;

describe('ProjectPicker on a remote environment', () => {
  test('lists the shared roots in the sidebar and browses them on open', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    expect(browseArgs).toContain(JSON.stringify(['', false]));
    expect(buttonByText('projects')).toBeDefined();
    expect(dialogEl()?.textContent).toContain('widgets');
  });

  test('drills into a shared folder with ServerInfoService.BrowseDirectories', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    document
      .querySelector<HTMLButtonElement>('button[aria-label="Browse inside widgets"]')
      ?.click();
    await flush();

    expect(browseArgs).toContain(JSON.stringify(['/srv/projects/widgets', false]));
  });

  test('hides the OS folder dialog, the explorer link and the OpenCode source', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    expect(document.querySelector('button[aria-label="Select directory"]')).toBeNull();
    expect(buttonByText('From OpenCode')).toBeUndefined();
    expect(buttonByText('Open in File Explorer')).toBeUndefined();
    expect(buttonByText('Clone repository')).toBeDefined();
  });

  test('disables the clone entry for a device without the add projects capability', async () => {
    invoke.mockImplementation((_env: string, method: string, argsJSON: string) => {
      if (method === '$server.Permissions') {
        return Promise.resolve(
          JSON.stringify({
            preset: 'view',
            all_projects: true,
            projects: [],
            caps: ['view'],
            roots: ['/srv/projects'],
            terminal: false,
            device_id: 'dev-1',
            device_name: 'Laptop',
          }),
        ) as never;
      }
      return Promise.resolve(answerRemote(method, argsJSON)) as never;
    });
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    expect(buttonByText('Clone repository')?.disabled).toBe(true);
  });

  test('suggests directories for a typed absolute path', async () => {
    const mounted = mountPicker({ state: { pickerQuery: '/srv/projects/sub' } });
    activeUnmount = mounted.unmount;
    await flush(150);

    expect(suggestArgs).toContain(JSON.stringify(['/srv/projects/sub', 25]));
  });

  test('shows the server suggestion error inline', async () => {
    invoke.mockImplementation((_env: string, method: string, argsJSON: string) => {
      if (method === 'ServerInfoService.SuggestDirectories') {
        return Promise.reject(new Error('enter an absolute path inside a shared folder')) as never;
      }
      return Promise.resolve(answerRemote(method, argsJSON)) as never;
    });
    const mounted = mountPicker({ state: { pickerQuery: '~/x' } });
    activeUnmount = mounted.unmount;
    await flush(150);

    expect(document.body.textContent).toContain('enter an absolute path inside a shared folder');
  });

  test('cloning a repo opens the cloned path as the current project', async () => {
    const chosen: string[] = [];
    const mounted = mountPicker({
      actions: {
        setCurrentRepo: (repo) => {
          chosen.push(repo);
        },
      },
    });
    activeUnmount = mounted.unmount;
    await flush();

    buttonByText('Clone repository')?.click();
    await flush(20);
    const url = document.querySelector<HTMLInputElement>('input[aria-label="Git URL"]');
    if (url === null) throw new Error('clone form not shown');
    url.value = 'https://example.com/org/widgets.git';
    url.dispatchEvent(new Event('input', { bubbles: true }));
    document
      .querySelector('form')
      ?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    await flush(60);

    expect(cloneArgs).toEqual([
      JSON.stringify(['https://example.com/org/widgets.git', '/srv/projects', 'widgets']),
    ]);
    expect(chosen).toEqual(['/srv/projects/widgets']);
  });

  test('surfaces a failed server info lookup and Retry refetches it', async () => {
    let infoCalls = 0;
    invoke.mockImplementation((_env: string, method: string, argsJSON: string) => {
      if (method === 'ServerInfoService.Info') {
        infoCalls += 1;
        return (
          infoCalls === 1
            ? Promise.reject(new Error('server unreachable'))
            : Promise.resolve(JSON.stringify(serverInfo))
        ) as never;
      }
      return Promise.resolve(answerRemote(method, argsJSON)) as never;
    });
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    expect(document.body.textContent).toContain('server unreachable');
    const retry = Array.from(document.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === 'Retry',
    );
    expect(retry).toBeDefined();
    retry?.click();
    await flush(60);

    expect(infoCalls).toBe(2);
    expect(document.body.textContent).not.toContain('server unreachable');
  });

  test('looks up server info on open and retries a failed lookup on reopen', async () => {
    let infoCalls = 0;
    invoke.mockImplementation((_env: string, method: string, argsJSON: string) => {
      if (method === 'ServerInfoService.Info') {
        infoCalls += 1;
        return (
          infoCalls === 1
            ? Promise.reject(new Error('server unreachable'))
            : Promise.resolve(JSON.stringify(serverInfo))
        ) as never;
      }
      return Promise.resolve(answerRemote(method, argsJSON)) as never;
    });
    const mounted = mountPicker({ state: { pickerOpen: false } });
    activeUnmount = mounted.unmount;
    await flush();

    expect(infoCalls).toBe(0);

    mounted.actions.setPicker(true);
    await flush();

    expect(infoCalls).toBe(1);
    expect(document.body.textContent).toContain('server unreachable');

    mounted.actions.setPicker(false);
    await flush(60);
    mounted.actions.setPicker(true);
    await flush();

    expect(infoCalls).toBe(2);
    expect(document.body.textContent).not.toContain('server unreachable');
    expect(buttonByText('projects')).toBeDefined();
  });
});

describe('remoteSuggestInput', () => {
  test('searches a plain name inside the first shared folder', () => {
    expect(remoteSuggestInput('proj', '/srv/projects')).toBe('/srv/projects/proj');
    expect(remoteSuggestInput('  proj ', '/srv/projects/')).toBe('/srv/projects/proj');
    expect(remoteSuggestInput('proj', 'D:\\Work')).toBe('D:\\Work\\proj');
  });

  test('sends absolute and rootless queries as typed', () => {
    expect(remoteSuggestInput('/srv/projects/x', '/srv/projects')).toBe('/srv/projects/x');
    expect(remoteSuggestInput('C:\\Work\\x', '/srv/projects')).toBe('C:\\Work\\x');
    expect(remoteSuggestInput('\\\\server\\share\\x', '/srv/projects')).toBe(
      '\\\\server\\share\\x',
    );
    expect(remoteSuggestInput('proj', '')).toBe('proj');
  });
});
