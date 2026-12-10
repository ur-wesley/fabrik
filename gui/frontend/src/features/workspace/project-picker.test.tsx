import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { api } from '../../lib/api';
import { DesktopService } from '../../lib/api/services.gen';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink } from '../../types/canvas';
import type { DirectoryBrowseResult, DirectorySuggestions } from '../../types/workspace';
import { ProjectPicker } from './project-picker';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

const HOME = 'C:\\Users\\parac';

const QUICK_PLACES = [
  { id: 'home', label: 'Home', path: HOME, icon: 'home' },
  { id: 'place-recent-0', label: 'Arbeit', path: 'C:\\Arbeit', icon: 'folder' },
] as const;

function arbeitResult(showHidden = false): DirectoryBrowseResult {
  return {
    current_dir: 'C:\\Arbeit',
    parent_dir: 'C:\\',
    home_dir: HOME,
    quick_places: [...QUICK_PLACES],
    entries: [
      {
        path: 'C:\\Arbeit\\fabrik',
        name: 'fabrik',
        parent: 'C:\\Arbeit',
        is_fabrik: true,
        is_git: true,
      },
      {
        path: 'C:\\Arbeit\\calplan',
        name: 'calplan',
        parent: 'C:\\Arbeit',
        is_fabrik: false,
        is_git: false,
      },
      ...(showHidden
        ? [
            {
              path: 'C:\\Arbeit\\.cache',
              name: '.cache',
              parent: 'C:\\Arbeit',
              is_fabrik: false,
              is_git: false,
            },
          ]
        : []),
    ],
    is_fabrik: false,
    is_git: false,
  };
}

function calplanResult(): DirectoryBrowseResult {
  return {
    current_dir: 'C:\\Arbeit\\calplan',
    parent_dir: 'C:\\Arbeit',
    home_dir: HOME,
    quick_places: [...QUICK_PLACES],
    entries: [
      {
        path: 'C:\\Arbeit\\calplan\\src',
        name: 'src',
        parent: 'C:\\Arbeit\\calplan',
        is_fabrik: false,
        is_git: false,
      },
    ],
    is_fabrik: true,
    is_git: true,
  };
}

function rootResult(): DirectoryBrowseResult {
  return {
    current_dir: 'C:\\',
    parent_dir: '',
    home_dir: HOME,
    quick_places: [...QUICK_PLACES],
    entries: [
      {
        path: 'C:\\Arbeit',
        name: 'Arbeit',
        parent: 'C:\\',
        is_fabrik: false,
        is_git: false,
      },
    ],
    is_fabrik: false,
    is_git: false,
  };
}

function homeResult(): DirectoryBrowseResult {
  return {
    current_dir: HOME,
    parent_dir: 'C:\\Users',
    home_dir: HOME,
    quick_places: [...QUICK_PLACES],
    entries: [],
    is_fabrik: false,
    is_git: false,
  };
}

function emptySuggestions(): DirectorySuggestions {
  return {
    normalized_input: '',
    base_dir: '',
    exact_exists: false,
    exact_entry: null,
    entries: [],
  };
}

function browseFor(dir: string, showHidden: boolean): DirectoryBrowseResult {
  if (dir === 'C:\\') {
    return rootResult();
  }
  if (dir === 'C:\\Arbeit\\calplan') {
    return calplanResult();
  }
  if (dir === HOME) {
    return homeResult();
  }
  return arbeitResult(showHidden);
}

let browseSpy: ReturnType<typeof spyOn<typeof api, 'browseDirectories'>>;
let suggestSpy: ReturnType<typeof spyOn<typeof api, 'suggestDirectories'>>;
let selectSpy: ReturnType<typeof spyOn<typeof api, 'selectDirectory'>>;
let openCodeSpy: ReturnType<typeof spyOn<typeof api, 'discoverOpenCodeProjects'>>;
let revealSpy: ReturnType<typeof spyOn<typeof DesktopService, 'RevealInExplorer'>>;

beforeEach(() => {
  browseSpy = spyOn(api, 'browseDirectories');
  browseSpy.mockImplementation((dir?: string, showHidden?: boolean) =>
    okAsync(browseFor(dir ?? '', showHidden ?? false)),
  );
  suggestSpy = spyOn(api, 'suggestDirectories');
  suggestSpy.mockImplementation(() => okAsync(emptySuggestions()));
  selectSpy = spyOn(api, 'selectDirectory');
  selectSpy.mockImplementation(() => okAsync(''));
  openCodeSpy = spyOn(api, 'discoverOpenCodeProjects');
  openCodeSpy.mockImplementation(() => okAsync([]));
  revealSpy = spyOn(DesktopService, 'RevealInExplorer');
});

afterEach(async () => {
  activeUnmount?.();
  activeUnmount = null;
  browseSpy.mockRestore();
  suggestSpy.mockRestore();
  selectSpy.mockRestore();
  openCodeSpy.mockRestore();
  revealSpy.mockRestore();
  await flush(20);
});

let activeUnmount: (() => void) | null = null;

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

function buttonByText(text: string): HTMLButtonElement | undefined {
  return Array.from(document.querySelectorAll('button')).find((button) =>
    (button.textContent ?? '').includes(text),
  );
}

// The whole-row click target of a browse/recent row, matched on its leading label.
function rowButton(name: string): HTMLButtonElement | undefined {
  return Array.from(document.querySelectorAll<HTMLButtonElement>('button')).find((button) =>
    (button.textContent ?? '').trim().startsWith(name),
  );
}

// A trailing control of that row (Add/Open, drill-in, remove), which is a sibling of RowButton.
function rowAction(name: string, label: string): HTMLButtonElement | undefined {
  const row = rowButton(name)?.parentElement;
  return Array.from(row?.querySelectorAll('button') ?? []).find(
    (button) => (button.textContent ?? '').trim() === label,
  );
}

function selectedRowText(): string {
  return (document.querySelector('[data-selected="true"]')?.textContent ?? '').trim();
}

// Kobalte reports role="dialog" or "alertdialog" depending on the run, so accept both.
function dialogEl(): Element | null {
  return (
    Array.from(document.querySelectorAll('[role]')).find((el) =>
      ['dialog', 'alertdialog'].includes(el.getAttribute('role') ?? ''),
    ) ?? null
  );
}

function inputByLabel(label: string): HTMLInputElement | null {
  return document.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`);
}

function pressKey(el: Element, key: string, init?: KeyboardEventInit): void {
  el.dispatchEvent(
    new window.KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init }),
  );
}

describe('ProjectPicker', () => {
  test('browses the folder above the current project on open', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    expect(browseSpy).toHaveBeenCalledWith('C:\\Arbeit', false);
    const dialog = dialogEl();
    expect(dialog).not.toBeNull();
    expect(dialog?.textContent).toContain('fabrik');
    expect(dialog?.textContent).toContain('calplan');
    expect(inputByLabel('Filter projects')?.value).toBe('C:/Arbeit/');
  });

  test('the footer hint bar draws key icons instead of raw key names', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    const dialog = dialogEl();
    const icons = Array.from(
      dialog?.querySelectorAll(
        '.i-mdi-arrow-up, .i-mdi-arrow-down, .i-mdi-arrow-left, .i-mdi-arrow-right, .i-mdi-keyboard-return',
      ) ?? [],
    );
    expect(icons.length).toBeGreaterThanOrEqual(5);
    expect(icons.every((icon) => icon.getAttribute('aria-hidden') === 'true')).toBe(true);
    expect(dialog?.textContent).not.toContain('ArrowUp');
    expect(dialog?.textContent).not.toContain('→');
  });

  test('the Recent sidebar item switches to open tabs and recent projects', async () => {
    const mounted = mountPicker({
      state: {
        recentRepos: [{ path: 'C:\\Arbeit\\calplan', name: 'calplan', parent: 'C:\\Arbeit' }],
      },
    });
    activeUnmount = mounted.unmount;
    await flush();

    buttonByText('Recent')?.click();
    await flush(20);

    const dialog = dialogEl();
    expect(dialog?.textContent).toContain('Open tabs');
    expect(dialog?.textContent).toContain('Recent');
    expect(dialog?.textContent).toContain('calplan');
  });

  test('the Recent pane still opens the highlighted project on Enter', async () => {
    const chosen: string[] = [];
    const mounted = mountPicker({
      state: {
        recentRepos: [{ path: 'C:\\Arbeit\\calplan', name: 'calplan', parent: 'C:\\Arbeit' }],
      },
      actions: {
        setCurrentRepo: (repo) => {
          chosen.push(repo);
        },
      },
    });
    activeUnmount = mounted.unmount;
    await flush();

    buttonByText('Recent')?.click();
    await flush(20);
    const input = inputByLabel('Filter projects');
    if (input === null) throw new Error('no input');
    pressKey(input, 'Enter');
    await flush(20);

    expect(chosen).toEqual(['C:\\Arbeit\\fabrik']);
  });

  test('a quick place navigates the right pane into that folder', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    buttonByText('Home')?.click();
    await flush();

    expect(browseSpy).toHaveBeenCalledWith(HOME, false);
    expect(inputByLabel('Filter projects')?.value).toBe('C:/Users/parac/');
  });

  test('the hidden-folder toggle reloads the folder with hidden entries', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    document
      .querySelector<HTMLButtonElement>('button[aria-label="Toggle hidden folders"]')
      ?.click();
    await flush();

    expect(browseSpy).toHaveBeenCalledWith('C:\\Arbeit', true);
    expect(dialogEl()?.textContent).toContain('.cache');
  });

  test('the parent-folder button walks up one level', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    document.querySelector<HTMLButtonElement>('button[aria-label="Parent folder"]')?.click();
    await flush();

    expect(browseSpy).toHaveBeenCalledWith('C:\\', false);
    expect(inputByLabel('Filter projects')?.value).toBe('C:/');
  });

  test('the chevron drills into a folder and leaves its path in the field', async () => {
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

    document
      .querySelector<HTMLButtonElement>('button[aria-label="Browse inside calplan"]')
      ?.click();
    await flush();

    expect(browseSpy).toHaveBeenCalledWith('C:\\Arbeit\\calplan', false);
    expect(mounted.state.pickerQuery).toBe('');
    expect(inputByLabel('Filter projects')?.value).toBe('C:/Arbeit/calplan/');
    expect(dialogEl()?.textContent).toContain('src');
    expect(chosen).toEqual([]);
  });

  test('clicking a folder row in browse mode drills into it instead of opening it', async () => {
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

    rowButton('calplan')?.click();
    await flush();

    expect(browseSpy).toHaveBeenCalledWith('C:\\Arbeit\\calplan', false);
    expect(inputByLabel('Filter projects')?.value).toBe('C:/Arbeit/calplan/');
    expect(dialogEl()?.textContent).toContain('src');
    expect(chosen).toEqual([]);
    expect(mounted.state.pickerOpen).toBe(true);
  });

  test('Enter on the highlighted folder drills into it instead of opening it', async () => {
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

    const input = inputByLabel('Filter projects');
    if (input === null) throw new Error('no input');
    pressKey(input, 'ArrowDown');
    await flush(20);
    pressKey(input, 'Enter');
    await flush();

    expect(browseSpy).toHaveBeenCalledWith('C:\\Arbeit\\calplan', false);
    expect(chosen).toEqual([]);
    expect(dialogEl()?.textContent).toContain('src');
  });

  test('ArrowRight drills in and ArrowLeft walks back with the folder we left highlighted', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    const input = inputByLabel('Filter projects');
    if (input === null) throw new Error('no input');
    pressKey(input, 'ArrowDown');
    await flush(20);
    expect(selectedRowText()).toContain('calplan');

    pressKey(input, 'ArrowRight');
    await flush();

    expect(browseSpy).toHaveBeenCalledWith('C:\\Arbeit\\calplan', false);
    expect(inputByLabel('Filter projects')?.value).toBe('C:/Arbeit/calplan/');
    expect(selectedRowText()).toContain('src');

    pressKey(input, 'ArrowLeft');
    await flush();

    expect(browseSpy).toHaveBeenCalledWith('C:\\Arbeit', false);
    expect(inputByLabel('Filter projects')?.value).toBe('C:/Arbeit/');
    expect(selectedRowText()).toContain('calplan');
  });

  test('the arrow keys respect the caret while a folder filter is typed', async () => {
    const mounted = mountPicker({ state: { pickerQuery: 'ca' } });
    activeUnmount = mounted.unmount;
    await flush();

    const input = inputByLabel('Filter projects');
    if (input === null) throw new Error('no input');
    input.setSelectionRange(0, 0);

    // Caret at the start: Right is a plain text caret move, Left goes back.
    pressKey(input, 'ArrowRight');
    await flush();
    expect(browseSpy).not.toHaveBeenCalledWith('C:\\Arbeit\\calplan', false);
    expect(mounted.state.pickerQuery).toBe('ca');

    pressKey(input, 'ArrowLeft');
    await flush();
    expect(browseSpy).toHaveBeenCalledWith('C:\\', false);
  });

  test('Ctrl+Enter adds the browsed folder, the footer CTA target', async () => {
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

    const input = inputByLabel('Filter projects');
    if (input === null) throw new Error('no input');
    pressKey(input, 'Enter', { ctrlKey: true });
    await flush(20);

    expect(chosen).toEqual(['C:\\Arbeit']);

    document
      .querySelector<HTMLButtonElement>('button[aria-label="Browse inside calplan"]')
      ?.click();
    await flush();
    pressKey(inputByLabel('Filter projects') ?? input, 'Enter', { ctrlKey: true });
    await flush(20);

    expect(chosen).toEqual(['C:\\Arbeit', 'C:\\Arbeit\\calplan']);
  });

  test('the row Add action opens that folder without drilling in', async () => {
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

    expect(rowAction('fabrik', 'Open')).toBeDefined();
    expect(rowAction('calplan', 'Add')).toBeDefined();

    rowAction('calplan', 'Add')?.click();
    await flush();

    expect(chosen).toEqual(['C:\\Arbeit\\calplan']);
    expect(inputByLabel('Filter projects')?.value).toBe('C:/Arbeit/');
  });

  test('Tab completes the highlighted folder and enters it', async () => {
    suggestSpy.mockImplementation(() =>
      okAsync({
        normalized_input: 'C:\\Arbeit\\cal',
        base_dir: 'C:\\Arbeit',
        exact_exists: false,
        exact_entry: null,
        entries: [
          {
            path: 'C:\\Arbeit\\calplan',
            name: 'calplan',
            parent: 'C:\\Arbeit',
            is_fabrik: false,
            is_git: false,
          },
        ],
      }),
    );
    const mounted = mountPicker({ state: { pickerQuery: 'c:/arbeit/cal' } });
    activeUnmount = mounted.unmount;
    await flush(150);

    const input = inputByLabel('Filter projects');
    if (input === null) throw new Error('no input');
    pressKey(input, 'Tab');
    await flush();

    expect(mounted.state.pickerQuery).toBe('');
    expect(inputByLabel('Filter projects')?.value).toBe('C:/Arbeit/calplan/');
    expect(browseSpy).toHaveBeenCalledWith('C:\\Arbeit\\calplan', false);
  });

  test('typing a plain name filters the current folder', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    const input = inputByLabel('Filter projects');
    if (input === null) throw new Error('no input');
    input.value = 'cal';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush(20);

    const dialog = dialogEl();
    expect(dialog?.textContent).toContain('calplan');
    expect(dialog?.textContent).not.toContain('fabrik');
  });

  test('the footer CTA opens the browsed folder as a project', async () => {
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

    buttonByText('Add "Arbeit"')?.click();
    await flush(20);

    expect(chosen).toEqual(['C:\\Arbeit']);
  });

  test('Open in File Explorer reveals the browsed folder', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    buttonByText('Open in File Explorer')?.click();
    await flush(20);

    expect(revealSpy).toHaveBeenCalledWith('C:\\Arbeit');
  });

  test('the OS folder dialog opens the chosen folder', async () => {
    const chosen: string[] = [];
    selectSpy.mockImplementation(() => okAsync('C:\\Arbeit\\calplan'));
    const mounted = mountPicker({
      actions: {
        setCurrentRepo: (repo) => {
          chosen.push(repo);
        },
      },
    });
    activeUnmount = mounted.unmount;
    await flush();

    const browseBtn = document.querySelector<HTMLButtonElement>(
      'button[aria-label="Select directory"]',
    );
    expect(browseBtn).not.toBeNull();
    browseBtn?.click();
    await flush();

    expect(selectSpy).toHaveBeenCalledWith('C:\\Arbeit');
    expect(chosen).toEqual(['C:\\Arbeit\\calplan']);
  });

  test('From OpenCode lists the projects OpenCode knows about', async () => {
    const chosen: string[] = [];
    openCodeSpy.mockImplementation(() =>
      okAsync([
        {
          path: 'C:\\Arbeit\\calplan',
          name: 'calplan',
          parent: 'C:\\Arbeit',
          vcs: 'git',
          updated_at: 2,
          is_fabrik: false,
          is_git: true,
        },
        {
          path: 'C:\\Arbeit\\calplan-notes',
          name: 'calplan-notes',
          parent: 'C:\\Arbeit',
          updated_at: 1,
          is_fabrik: false,
          is_git: false,
        },
      ]),
    );
    const mounted = mountPicker({
      actions: {
        setCurrentRepo: (repo) => {
          chosen.push(repo);
        },
      },
    });
    activeUnmount = mounted.unmount;
    await flush();

    buttonByText('From OpenCode')?.click();
    await flush(150);

    const dialog = dialogEl();
    expect(dialog?.textContent).toContain('calplan-notes');
    expect(dialog?.textContent).toContain('git');

    const row = Array.from(document.querySelectorAll('button')).find((button) =>
      (button.textContent ?? '').includes('calplan-notes'),
    );
    row?.click();
    await flush(20);

    expect(chosen).toEqual(['C:\\Arbeit\\calplan-notes']);
  });

  test('Clone repository opens the form with the browsed folder as parent', async () => {
    const mounted = mountPicker();
    activeUnmount = mounted.unmount;
    await flush();

    buttonByText('Clone repository')?.click();
    await flush(20);

    expect(inputByLabel('Git URL')).not.toBeNull();
    expect(inputByLabel('Parent folder')?.value).toBe('C:\\Arbeit');
  });
});
