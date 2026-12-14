import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { createSignal } from 'solid-js';
import { createStore } from 'solid-js/store';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { api } from '../../lib/api';
import { emptyNavTarget } from '../../lib/nav-history';
import { emptyCanvasLink, type CanvasACPSession, type CanvasProject } from '../../types/canvas';
import type { RecentRepo } from '../../types/workspace';
import { MoveChatDialog, moveSessionBlockedReason } from './move-chat-dialog';
import {
  peekProjectPickerIntent,
  resetProjectPickerIntentForTest,
} from '../workspace/project-picker-intent';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

const flush = async (ms = 30): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve, ms));
};

function makeSession(overrides: Partial<CanvasACPSession> = {}): CanvasACPSession {
  return {
    id: 'cas-1',
    board_id: 'cb-source',
    provider: 'opencode',
    model: 'mock-default',
    provider_session_id: '',
    scope_json: '[]',
    agent: 'canvas',
    access_mode: 'full',
    title: 'Chat to move',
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
    ...overrides,
  };
}

function createMockAppState(overrides: Partial<AppState> = {}): AppState {
  return {
    currentRepo: 'C:\\Arbeit\\alpha',
    recentRepos: [],
    openTabs: [],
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

function repo(path: string): RecentRepo {
  const name = path.split(/[\\/]/u).pop() ?? path;
  return { path, name, parent: 'C:\\Arbeit' };
}

function project(id: string, title: string, repoPath: string): CanvasProject {
  return {
    id,
    title,
    repo_path: repoPath,
    last_opened_at: '2026-12-14T10:00:00Z',
    created_at: '2026-12-14T10:00:00Z',
  };
}

let host: HTMLDivElement | null = null;
let dispose: (() => void) | null = null;
let listProjectsSpy: ReturnType<typeof spyOn<typeof api, 'canvasListProjects'>>;
let moveSpy: ReturnType<typeof spyOn<typeof api, 'moveChatSessionToProject'>>;

beforeEach(() => {
  resetProjectPickerIntentForTest();
  listProjectsSpy = spyOn(api, 'canvasListProjects').mockImplementation(() => okAsync([]));
  moveSpy = spyOn(api, 'moveChatSessionToProject').mockResolvedValue({
    ok: true,
    session: makeSession(),
    project_id: 'cp-target',
    project_title: 'Beta',
    board_id: 'cb-target',
    repo_path: 'C:\\Arbeit\\beta',
  });
});

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = null;
  host = null;
  listProjectsSpy.mockRestore();
  moveSpy.mockRestore();
  resetProjectPickerIntentForTest();
});

function mountDialog(options: {
  readonly session: CanvasACPSession | null;
  readonly currentRepoPath?: string | null;
  readonly openTabs?: readonly string[];
  readonly recentRepos?: readonly RecentRepo[];
  readonly onOpenChange?: (open: boolean) => void;
  readonly onCreateNewProject?: (session: CanvasACPSession) => void;
  readonly onMoved?: (result: Awaited<ReturnType<typeof api.moveChatSessionToProject>>) => void;
  readonly actions?: Partial<AppActions>;
}): { setOpen: (open: boolean) => void } {
  const [open, setOpen] = createSignal(true);
  host = document.createElement('div');
  document.body.appendChild(host);
  const [state] = createStore<AppState>(
    createMockAppState({
      openTabs: [...(options.openTabs ?? [])],
      recentRepos: [...(options.recentRepos ?? [])],
    }),
  );
  const actions = createMockAppActions(options.actions);
  dispose = render(
    () => (
      <AppContext.Provider value={[state, actions]}>
        <MoveChatDialog
          open={open()}
          onOpenChange={(next) => {
            setOpen(next);
            options.onOpenChange?.(next);
          }}
          session={options.session}
          currentRepoPath={options.currentRepoPath ?? ''}
          onCreateNewProject={options.onCreateNewProject}
          onMoved={options.onMoved}
        />
      </AppContext.Provider>
    ),
    host,
  );
  return { setOpen };
}

function dialogEl(): Element | null {
  return (
    Array.from(document.querySelectorAll('[role]')).find((el) =>
      ['dialog', 'alertdialog'].includes(el.getAttribute('role') ?? ''),
    ) ?? null
  );
}

function buttonByText(text: string): HTMLButtonElement | undefined {
  return Array.from(document.querySelectorAll('button')).find((button) =>
    (button.textContent ?? '').includes(text),
  );
}

describe('MoveChatDialog', () => {
  it('lists open tabs, recents and canvas projects deduplicated and excluding the current repo', async () => {
    listProjectsSpy.mockImplementation(() =>
      okAsync([
        project('cp-alpha', 'Alpha Title', 'C:\\Arbeit\\alpha'),
        project('cp-beta', 'Beta Title', 'C:\\Arbeit\\beta'),
        project('cp-delta', 'Delta Title', 'C:\\Arbeit\\delta'),
      ]),
    );
    mountDialog({
      session: makeSession(),
      currentRepoPath: 'C:\\Arbeit\\alpha',
      openTabs: ['C:\\Arbeit\\alpha', 'C:\\Arbeit\\beta'],
      recentRepos: [repo('C:\\Arbeit\\alpha'), repo('C:\\Arbeit\\beta'), repo('C:\\Arbeit\\gamma')],
    });
    await flush(50);

    const dialog = dialogEl();
    expect(dialog).not.toBeNull();
    expect(dialog?.textContent).toContain('Beta Title');
    expect(dialog?.textContent).toContain('gamma');
    expect(dialog?.textContent).toContain('Delta Title');
    expect(dialog?.textContent).not.toContain('Alpha Title');
    expect(dialog?.textContent?.match(/Beta Title/g)?.length).toBe(1);
  });

  it('filters targets with the search input', async () => {
    mountDialog({
      session: makeSession(),
      currentRepoPath: '',
      openTabs: ['C:\\Arbeit\\beta', 'C:\\Arbeit\\gamma'],
    });
    await flush();

    const input = document.querySelector<HTMLInputElement>('input[aria-label="Filter projects"]');
    if (input === null) throw new Error('no filter input');
    input.value = 'gam';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flush();

    const dialog = dialogEl();
    expect(dialog?.textContent).toContain('gamma');
    expect(dialog?.textContent).not.toContain('beta');
  });

  it('moves the chat into the picked existing project', async () => {
    const moved: unknown[] = [];
    let closed = 0;
    mountDialog({
      session: makeSession(),
      currentRepoPath: '',
      openTabs: ['C:\\Arbeit\\beta'],
      onMoved: (result) => moved.push(result),
      onOpenChange: (open) => {
        if (!open) closed += 1;
      },
    });
    await flush();

    buttonByText('beta')?.click();
    await flush(50);

    expect(moveSpy).toHaveBeenCalledWith('cas-1', 'C:\\Arbeit\\beta', true);
    expect(moved).toHaveLength(1);
    expect(closed).toBe(1);
  });

  it('jumps to creating a new project with move-current-chat checked by default', async () => {
    const openedPicker: boolean[] = [];
    let closed = 0;
    mountDialog({
      session: makeSession(),
      currentRepoPath: '',
      actions: {
        setPicker: (open) => openedPicker.push(open),
      },
      onOpenChange: (open) => {
        if (!open) closed += 1;
      },
    });
    await flush();

    buttonByText('Create new project…')?.click();
    await flush();

    expect(openedPicker).toEqual([true]);
    expect(closed).toBe(1);
    expect(peekProjectPickerIntent()).toEqual({
      mode: 'create',
      activeChatSessionId: 'cas-1',
      moveCurrentChat: true,
    });
  });

  it('uses the explicit create callback when provided', async () => {
    const created: string[] = [];
    mountDialog({
      session: makeSession(),
      currentRepoPath: '',
      onCreateNewProject: (session) => created.push(session.id),
    });
    await flush();

    buttonByText('Create new project…')?.click();
    await flush();

    expect(created).toEqual(['cas-1']);
    expect(peekProjectPickerIntent()?.mode).toBe('create');
  });

  it('shows a blocked explanation and disables moving for archived, worktree and child chats', async () => {
    const blocked = [
      {
        session: makeSession({ archived_at: '2026-12-14T09:00:00Z' }),
        text: 'Archived chats cannot be moved',
      },
      {
        session: makeSession({ worktree_path: 'C:\\repo\\.fabrik\\worktrees\\chat-1' }),
        text: 'active git worktree',
      },
      {
        session: makeSession({ parent_session_id: 'cas-parent' }),
        text: 'Child or subagent threads cannot be moved',
      },
    ];
    expect(moveSessionBlockedReason(blocked[0]?.session ?? null)).toContain('Archived');
    for (const entry of blocked) {
      dispose?.();
      host?.remove();
      dispose = null;
      host = null;
      listProjectsSpy.mockImplementation(() => okAsync([]));
      mountDialog({
        session: entry.session,
        currentRepoPath: '',
        openTabs: ['C:\\Arbeit\\beta'],
      });
      await flush();

      expect(dialogEl()?.textContent).toContain(entry.text);
      expect(buttonByText('Create new project…')?.disabled).toBe(true);
      const target = buttonByText('beta');
      expect(target?.disabled).toBe(true);
    }
  });
});
