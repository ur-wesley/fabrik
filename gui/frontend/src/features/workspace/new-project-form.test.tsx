import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { toast } from 'solid-sonner';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { api } from '../../lib/api';
import { setActiveEnvForTest } from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink, type CanvasACPSession } from '../../types/canvas';
import type { CreateWorkspaceProjectResult, MoveChatSessionResult } from '../../types/workspace';
import { NewProjectForm, projectPathPreview, validateProjectName } from './new-project-form';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

const flush = async (ms = 30): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve, ms));
};

function makeSession(id = 'cas-1'): CanvasACPSession {
  return {
    id,
    board_id: 'cb-1',
    provider: 'opencode',
    model: 'mock-default',
    provider_session_id: '',
    scope_json: '[]',
    agent: 'canvas',
    access_mode: 'full',
    title: 'Chat',
    message_count: 0,
    queue_paused: false,
    replay_pending: false,
    auto_continue: true,
    auto_continue_count: 0,
    tokens_in: 0,
    tokens_out: 0,
    reasoning_tokens: 0,
    cache_read_tokens: 0,
    cache_write_tokens: 0,
    cost_usd: 0,
    last_context_tokens: 0,
    last_input_tokens: 0,
    last_output_tokens: 0,
    last_reasoning_tokens: 0,
    last_cache_read_tokens: 0,
    last_cache_write_tokens: 0,
    tools_config_json: '{}',
    archived_at: '',
    created_at: '2026-12-14T10:00:00Z',
    last_message_at: '2026-12-14T10:00:00Z',
  };
}

function createMockAppState(overrides: Partial<AppState> = {}): AppState {
  return {
    currentRepo: 'C:\\Arbeit\\fabrik',
    recentRepos: [],
    openTabs: ['C:\\Arbeit\\fabrik'],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    memFilterProject: true,
    screen: 'chats',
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

function createMockAppActions(overrides: Partial<AppActions> = {}): AppActions {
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

let host: HTMLDivElement | null = null;
let dispose: (() => void) | null = null;

function mountForm(options: {
  readonly remote?: boolean;
  readonly roots?: readonly string[];
  readonly defaultParentDir?: string;
  readonly initialName?: string;
  readonly activeChatSessionId?: string | null;
  readonly initialMoveCurrentChat?: boolean;
  readonly onCreated?: (result: CreateWorkspaceProjectResult) => void;
  readonly onCancel?: () => void;
  readonly actions?: Partial<AppActions>;
}): void {
  host = document.createElement('div');
  document.body.appendChild(host);
  const [state] = createStore<AppState>(createMockAppState());
  const actions = createMockAppActions(options.actions);
  dispose = render(
    () => (
      <AppContext.Provider value={[state, actions]}>
        <NewProjectForm
          remote={options.remote ?? false}
          roots={options.roots ?? []}
          defaultParentDir={options.defaultParentDir}
          initialName={options.initialName}
          activeChatSessionId={options.activeChatSessionId}
          initialMoveCurrentChat={options.initialMoveCurrentChat}
          onCreated={options.onCreated ?? noop}
          onCancel={options.onCancel ?? noop}
        />
      </AppContext.Provider>
    ),
    host,
  );
}

function input(label: string): HTMLInputElement {
  const el = document.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`);
  if (el === null) throw new Error(`no input ${label}`);
  return el;
}

function type(el: HTMLInputElement, value: string): void {
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

function submit(): void {
  const form = document.querySelector('form');
  if (form === null) throw new Error('no form');
  form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
}

function checkboxByLabel(text: string): HTMLInputElement | null {
  const labels = Array.from(document.querySelectorAll('label'));
  const label = labels.find((entry) => (entry.textContent ?? '').includes(text));
  return label?.querySelector<HTMLInputElement>('input[type="checkbox"]') ?? null;
}

let defaultDirSpy: ReturnType<typeof spyOn<typeof api, 'defaultProjectsDir'>>;
let selectDirSpy: ReturnType<typeof spyOn<typeof api, 'selectDirectory'>>;
let createSpy: ReturnType<typeof spyOn<typeof api, 'createProject'>>;
let moveSpy: ReturnType<typeof spyOn<typeof api, 'moveChatSessionToProject'>>;
let invoke: ReturnType<typeof spyOn<typeof EnvironmentService, 'Invoke'>>;

beforeEach(() => {
  setActiveEnvForTest('local');
  defaultDirSpy = spyOn(api, 'defaultProjectsDir').mockImplementation(() =>
    Promise.resolve('C:\\Projects'),
  );
  selectDirSpy = spyOn(api, 'selectDirectory').mockImplementation(() => okAsync('C:\\Chosen'));
  createSpy = spyOn(api, 'createProject');
  moveSpy = spyOn(api, 'moveChatSessionToProject');
  invoke = spyOn(EnvironmentService, 'Invoke');
});

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = null;
  host = null;
  defaultDirSpy.mockRestore();
  selectDirSpy.mockRestore();
  createSpy.mockRestore();
  moveSpy.mockRestore();
  invoke.mockRestore();
  setActiveEnvForTest('local');
});

function createdResult(
  overrides: Partial<CreateWorkspaceProjectResult> = {},
): CreateWorkspaceProjectResult {
  return {
    path: 'C:\\Projects\\my-app',
    title: 'My App',
    project_id: 'cp-1',
    board_id: 'cb-1',
    git_initialized: true,
    fabrik_initialized: true,
    ...overrides,
  };
}

describe('validateProjectName', () => {
  it('accepts plain single folder names', () => {
    for (const name of ['my-app', 'Project_1', 'alpha.beta', '123', 'COM10']) {
      expect(validateProjectName(name)).toBeNull();
    }
  });

  it('rejects empty, path, reserved, whitespace and control names', () => {
    for (const name of [
      '',
      '.',
      '..',
      'bad/name',
      'bad\\name',
      'two words',
      'CON',
      'con.txt',
      'COM9',
      'LPT1.md',
      'a:b',
      'a*b',
      'tab\tname',
      'trailing.',
      '-dash',
    ]) {
      expect(validateProjectName(name)).not.toBeNull();
    }
  });

  it('previews the full path with the parent separator style', () => {
    expect(projectPathPreview('C:\\Projects', 'my-app')).toBe('C:\\Projects\\my-app');
    expect(projectPathPreview('/srv/projects/', 'my-app')).toBe('/srv/projects/my-app');
    expect(projectPathPreview('', 'my-app')).toBe('my-app');
  });
});

describe('NewProjectForm locally', () => {
  it('pre-fills the default parent, checks Git/Fabrik by default and previews the path', async () => {
    mountForm({ initialName: 'my-app' });
    await flush();

    expect(input('Parent folder').value).toBe('C:\\Projects');
    expect(input('Project name').value).toBe('my-app');
    expect(checkboxByLabel('Initialize Git repository')?.checked).toBe(true);
    expect(checkboxByLabel('Initialize Fabrik')?.checked).toBe(true);
    expect(checkboxByLabel('Move current chat into this project')).toBeNull();
    expect(document.querySelector('[data-testid="new-project-path"]')?.textContent).toBe(
      'C:\\Projects\\my-app',
    );
  });

  it('shows live inline validation for an invalid project name and does not submit', async () => {
    mountForm({ initialName: 'bad/name' });
    await flush();

    expect(document.body.textContent).toContain('single folder name');
    submit();
    await flush();

    expect(createSpy).not.toHaveBeenCalled();
  });

  it('creates the project, switches to it and moves the active chat when checked', async () => {
    const created: CreateWorkspaceProjectResult[] = [];
    const chosen: string[] = [];
    const navigated: unknown[] = [];
    createSpy.mockResolvedValue(
      createdResult({ warnings: ['git identity not set'], path: 'C:\\Work\\my-app' }),
    );
    const moved: MoveChatSessionResult = {
      ok: true,
      session: makeSession('cas-1'),
      project_id: 'cp-1',
      project_title: 'My App',
      board_id: 'cb-target',
      repo_path: 'C:\\Work\\my-app',
    };
    moveSpy.mockResolvedValue(moved);
    mountForm({
      defaultParentDir: 'C:\\Work',
      initialName: 'my-app',
      activeChatSessionId: 'cas-1',
      initialMoveCurrentChat: true,
      onCreated: (result) => created.push(result),
      actions: {
        setCurrentRepo: (repo) => chosen.push(repo),
        navigateCanvas: (patch) => navigated.push(patch),
      },
    });
    await flush();

    expect(checkboxByLabel('Move current chat into this project')?.checked).toBe(true);
    type(input('Display title'), 'My App');
    submit();
    await flush(50);

    expect(createSpy).toHaveBeenCalledWith({
      name: 'my-app',
      parentDir: 'C:\\Work',
      title: 'My App',
      gitInit: true,
      fabrikInit: true,
    });
    expect(chosen).toEqual(['C:\\Work\\my-app']);
    expect(moveSpy).toHaveBeenCalledWith('cas-1', 'C:\\Work\\my-app', true);
    expect(created).toHaveLength(1);
    expect(navigated).toEqual([{ boardId: 'cb-target', sessionId: 'cas-1' }]);
  });

  it('passes disabled initializers as false when the checkboxes are unchecked', async () => {
    createSpy.mockResolvedValue(createdResult());
    mountForm({ initialName: 'plain' });
    await flush();
    const git = checkboxByLabel('Initialize Git repository');
    const fabrik = checkboxByLabel('Initialize Fabrik');
    git?.click();
    fabrik?.click();
    submit();
    await flush(50);

    expect(createSpy).toHaveBeenCalledWith({
      name: 'plain',
      parentDir: 'C:\\Projects',
      title: 'plain',
      gitInit: false,
      fabrikInit: false,
    });
  });

  it('shows the submit error inline', async () => {
    createSpy.mockRejectedValue(new Error('destination already exists'));
    mountForm({ initialName: 'my-app' });
    await flush();
    submit();
    await flush(50);

    expect(document.body.textContent).toContain('destination already exists');
  });

  it('lets the parent field be cleared and replaced instead of restoring the default', async () => {
    mountForm({ initialName: 'my-app' });
    await flush();

    const parentInput = input('Parent folder');
    expect(parentInput.value).toBe('C:\\Projects');
    type(parentInput, '');
    await flush(10);
    expect(input('Parent folder').value).toBe('');
    expect(document.querySelector('[data-testid="new-project-path"]')?.textContent).toBe('my-app');

    type(input('Parent folder'), 'D:\\Work');
    await flush(10);
    expect(input('Parent folder').value).toBe('D:\\Work');
    expect(document.querySelector('[data-testid="new-project-path"]')?.textContent).toBe(
      'D:\\Work\\my-app',
    );
  });

  it('opens the parent folder chooser with Mod+O', async () => {
    mountForm({ initialName: 'my-app' });
    await flush();

    const event = new KeyboardEvent('keydown', {
      key: 'o',
      ctrlKey: true,
      bubbles: true,
      cancelable: true,
    });
    window.dispatchEvent(event);
    await flush(20);

    expect(event.defaultPrevented).toBe(true);
    expect(selectDirSpy).toHaveBeenCalledWith('C:\\Projects');
    expect(input('Parent folder').value).toBe('C:\\Chosen');
  });

  it('toasts instead of navigating when the chat move is deferred until the turn ends', async () => {
    const navigated: unknown[] = [];
    const toastInfo = spyOn(toast, 'info').mockImplementation(() => '');
    createSpy.mockResolvedValue(createdResult({ title: 'My App' }));
    moveSpy.mockResolvedValue({
      ok: true,
      session: makeSession('cas-1'),
      project_id: 'cp-1',
      project_title: 'My App',
      board_id: 'cb-target',
      repo_path: 'C:\\Projects\\my-app',
      deferred: true,
    });
    try {
      mountForm({
        initialName: 'my-app',
        activeChatSessionId: 'cas-1',
        initialMoveCurrentChat: true,
        actions: {
          navigateCanvas: (patch) => navigated.push(patch),
        },
      });
      await flush();
      submit();
      await flush(50);

      expect(toastInfo).toHaveBeenCalledWith(
        'Created project My App; chat will move when the current turn finishes',
      );
      expect(navigated).toEqual([]);
    } finally {
      toastInfo.mockRestore();
    }
  });

  it('toasts when the chat move returns ok=false', async () => {
    const navigated: unknown[] = [];
    const toastError = spyOn(toast, 'error').mockImplementation(() => '');
    createSpy.mockResolvedValue(createdResult({ title: 'My App' }));
    moveSpy.mockResolvedValue({
      ok: false,
      session: makeSession('cas-1'),
      project_id: 'cp-1',
      project_title: 'My App',
      board_id: 'cb-target',
      repo_path: 'C:\\Projects\\my-app',
    });
    try {
      mountForm({
        initialName: 'my-app',
        activeChatSessionId: 'cas-1',
        initialMoveCurrentChat: true,
        actions: {
          navigateCanvas: (patch) => navigated.push(patch),
        },
      });
      await flush();
      submit();
      await flush(50);

      expect(toastError).toHaveBeenCalledWith(
        'Created project My App, but moving the chat failed.',
      );
      expect(navigated).toEqual([]);
    } finally {
      toastError.mockRestore();
    }
  });

  it('cancels post-submit side effects when the form unmounts mid-create', async () => {
    const created: CreateWorkspaceProjectResult[] = [];
    const chosen: string[] = [];
    const navigated: unknown[] = [];
    const { promise, resolve } = Promise.withResolvers<CreateWorkspaceProjectResult>();
    createSpy.mockReturnValue(promise);
    mountForm({
      initialName: 'my-app',
      activeChatSessionId: 'cas-1',
      initialMoveCurrentChat: true,
      onCreated: (result) => created.push(result),
      actions: {
        setCurrentRepo: (repo) => chosen.push(repo),
        navigateCanvas: (patch) => navigated.push(patch),
      },
    });
    await flush();
    submit();
    await flush(10);
    dispose?.();
    dispose = null;
    host?.remove();
    host = null;

    resolve(createdResult());
    await flush(30);

    expect(created).toEqual([]);
    expect(chosen).toEqual([]);
    expect(moveSpy).not.toHaveBeenCalled();
    expect(navigated).toEqual([]);
  });
});

describe('NewProjectForm on a remote machine', () => {
  it('routes creation through ServerInfoService.CreateProject inside the first shared root', async () => {
    setActiveEnvForTest('remote-1');
    invoke.mockImplementation((_env: string, method: string) => {
      if (method === 'ServerInfoService.CreateProject') {
        return Promise.resolve(
          JSON.stringify({
            path: '/srv/projects/remote-app',
            title: 'remote-app',
            project_id: 'cp-r',
            board_id: 'cb-r',
            git_initialized: true,
            fabrik_initialized: true,
          }),
        ) as never;
      }
      return Promise.resolve('null') as never;
    });
    const chosen: string[] = [];
    mountForm({
      remote: true,
      roots: ['/srv/projects', '/srv/other'],
      initialName: 'remote-app',
      actions: {
        setCurrentRepo: (repo) => chosen.push(repo),
      },
    });
    await flush();

    expect(createSpy).not.toHaveBeenCalled();
    submit();
    await flush(50);

    expect(invoke).toHaveBeenCalledWith(
      'remote-1',
      'ServerInfoService.CreateProject',
      JSON.stringify(['remote-app', '/srv/projects', 'remote-app', true, true]),
    );
    expect(chosen).toEqual(['/srv/projects/remote-app']);
  });

  it('disables the form with an explanation while no server roots are available', () => {
    mountForm({ remote: true, roots: [] });
    expect(document.body.textContent).toContain('Server folders are not available yet');
    const create = Array.from(document.querySelectorAll('button')).find(
      (button) => (button.textContent ?? '').trim() === 'Create project',
    );
    expect(create?.disabled).toBe(true);
    expect(document.querySelector('fieldset')?.disabled).toBe(true);
  });
});
