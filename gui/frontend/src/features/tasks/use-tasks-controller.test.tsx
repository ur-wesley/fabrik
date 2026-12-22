import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { QueryClientProvider } from '@tanstack/solid-query';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { errAsync, ok, okAsync, ResultAsync, type Result } from '@ur-wesley/ts-prelude/result';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { api } from '../../lib/api';
import { queryClient } from '../../lib/query-client';
import { fabrikKeys } from '../../lib/queries';
import type { CanvasThought } from '../../types/canvas';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { Issue, IssueDetail } from '../../types/issue';
import { EMPTY_TASK_FILTERS, type TaskFilters } from './task-list-model';
import { useTasksController } from './use-tasks-controller';

const activeSpies: { mockRestore: () => void }[] = [];
const disposers: (() => void)[] = [];
let previousRetry: unknown;

beforeEach(() => {
  previousRetry = queryClient.getDefaultOptions().queries?.retry;
  queryClient.setDefaultOptions({
    ...queryClient.getDefaultOptions(),
    queries: {
      ...queryClient.getDefaultOptions().queries,
      retry: false,
    },
  });
});

afterEach(async () => {
  for (const dispose of disposers.splice(0)) {
    dispose();
  }
  for (const spy of activeSpies.splice(0)) {
    spy.mockRestore();
  }
  queryClient.setDefaultOptions({
    ...queryClient.getDefaultOptions(),
    queries: {
      ...queryClient.getDefaultOptions().queries,
      retry: previousRetry as never,
    },
  });
  await queryClient.cancelQueries();
  queryClient.removeQueries({ queryKey: fabrikKeys.all });
  queryClient.removeQueries({ queryKey: fabrikKeys.canvas.all });
});

function flush(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 20));
}

function makeIssue(id: string): Issue {
  return { id, title: id, status: 'open', priority: 2, kind: 'task' };
}

function makeDetail(id: string): IssueDetail {
  return {
    id,
    title: id,
    status: 'open',
    priority: 2,
    kind: 'task',
    blocking: [],
    dependencies: [],
    dependents: [],
  } as unknown as IssueDetail;
}

function mountTasks(initialRepo: string, initialBoard = 'board-1', initialized = true) {
  const [search, setSearchQuery] = createSignal('');
  const [currentRepo, setCurrentRepo] = createSignal<string | null>(initialRepo);
  const [boardId, setBoardId] = createSignal(initialBoard);
  const state = {
    get currentRepo() {
      return currentRepo();
    },
    get screen() {
      return 'tasks';
    },
    get repoInitialized() {
      return initialized;
    },
    get canvas() {
      return { boardId: boardId() };
    },
    get searchQuery() {
      return search();
    },
    get navTarget() {
      return { issueId: null };
    },
  } as unknown as AppState;
  const actions = {
    setSearchQuery,
    navigateCanvas: () => undefined,
    setScreen: () => undefined,
    openEntity: async () => undefined,
    openFileViewer: () => undefined,
  } as unknown as AppActions;
  let controller!: ReturnType<typeof useTasksController>;
  function Harness(): null {
    controller = useTasksController();
    return null;
  }
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <QueryClientProvider client={queryClient}>
        <AppContext.Provider value={[state, actions] as const}>
          <Harness />
        </AppContext.Provider>
      </QueryClientProvider>
    ),
    host,
  );
  disposers.push(() => {
    dispose();
    host.remove();
  });
  return {
    get ctrl() {
      return controller;
    },
    setCurrentRepo,
    setBoardId,
  };
}

function installTasksApiMocks(
  repo: string,
  opts: {
    readonly showIssue?: () => ResultAsync<IssueDetail, Error>;
  } = {},
) {
  activeSpies.push(
    spyOn(api, 'listIssues').mockImplementation((r) =>
      okAsync(r === repo ? [makeIssue('f-1')] : []),
    ),
    spyOn(api, 'readyIssues').mockImplementation(() => okAsync([])),
    spyOn(api, 'showIssue').mockImplementation(() =>
      opts.showIssue === undefined ? okAsync(makeDetail('f-1')) : opts.showIssue(),
    ),
    spyOn(api, 'canvasListProjects').mockImplementation(() =>
      okAsync([{ id: 'proj-1', title: 'Repo', repo_path: repo } as never]),
    ),
    spyOn(api, 'canvasListBoards').mockImplementation((projectId) =>
      okAsync([
        { id: 'board-1', project_id: projectId, name: 'One' } as never,
        { id: 'board-2', project_id: projectId, name: 'Two' } as never,
        { id: 'board-queue-fail', project_id: projectId, name: 'Queue fail' } as never,
        { id: 'board-thought-fail', project_id: projectId, name: 'Thought fail' } as never,
      ]),
    ),
    spyOn(api, 'canvasListQueueJobs').mockImplementation((boardId) =>
      boardId === 'board-queue-fail'
        ? errAsync(new Error('queue offline'))
        : okAsync([] as readonly CanvasQueueJob[]),
    ),
    spyOn(api, 'canvasListThoughts').mockImplementation((boardId) =>
      boardId === 'board-thought-fail'
        ? errAsync(new Error('thoughts offline'))
        : okAsync([] as readonly CanvasThought[]),
    ),
  );
}

describe('useTasksController board changes and load errors', () => {
  test('an uninitialized repository needs setup instead of an indefinite loading state', () => {
    const { ctrl } = mountTasks('C:/repo/not-initialized', '', false);
    expect(ctrl.repoActive()).toBe(false);
    expect(ctrl.initialLoading()).toBe(false);
    expect(ctrl.issueLoadFailed()).toBe(false);
  });

  test('initial load resolves and clearing every filter restores results in the chosen view', async () => {
    const repo = 'C:/repo/tasks-clear';
    installTasksApiMocks(repo);
    const { ctrl } = mountTasks(repo);
    expect(ctrl.initialLoading()).toBe(true);
    await flush();
    expect(ctrl.initialLoading()).toBe(false);
    const view = ctrl.view();
    ctrl.actions.setSearchQuery('missing');
    ctrl.setFilters({
      lanes: new Set(['done']),
      priorities: new Set([1]),
      labels: new Set(['missing']),
      tiers: new Set(['agent']),
    });
    expect(ctrl.filtered()).toHaveLength(0);
    ctrl.clearAllFilters();
    expect(ctrl.filters()).toEqual(EMPTY_TASK_FILTERS);
    expect(ctrl.searchQuery()).toBe('');
    expect(ctrl.view()).toBe(view);
    expect(ctrl.filtered()).toHaveLength(1);
  });

  test('changing the canvas board preserves filters, selection, and the open detail modal', async () => {
    const repo = 'C:/repo/tasks-board-switch';
    installTasksApiMocks(repo);
    const h = mountTasks(repo);
    await flush();

    const filters: TaskFilters = {
      ...EMPTY_TASK_FILTERS,
      priorities: new Set([1]),
    };
    h.ctrl.setFilters(filters);
    await h.ctrl.handleSelectIssue('f-1');
    await flush();
    expect(h.ctrl.selectedId()).toBe('f-1');
    expect(h.ctrl.detailOpen()).toBe(true);
    expect(h.ctrl.detail()?.id).toBe('f-1');

    h.setBoardId('board-2');
    await flush();

    expect(h.ctrl.filters()).toBe(filters);
    expect(h.ctrl.selectedId()).toBe('f-1');
    expect(h.ctrl.detailOpen()).toBe(true);
    expect(h.ctrl.detail()?.id).toBe('f-1');
    expect(h.ctrl.boardCtx()?.boardId).toBe('board-2');
  });

  test('a repo switch still resets task filters and selection', async () => {
    const repo = 'C:/repo/tasks-repo-switch';
    installTasksApiMocks(repo);
    const h = mountTasks(repo);
    await flush();

    const filters: TaskFilters = { ...EMPTY_TASK_FILTERS, priorities: new Set([1]) };
    h.ctrl.setFilters(filters);
    await h.ctrl.handleSelectIssue('f-1');
    await flush();

    h.setCurrentRepo('C:/repo/tasks-repo-switch-2');
    await flush();

    expect(h.ctrl.filters()).toEqual(EMPTY_TASK_FILTERS);
    expect(h.ctrl.selectedId()).toBeNull();
    expect(h.ctrl.detailOpen()).toBe(false);
  });

  test('queue load failures surface through boardLoadError and loadError', async () => {
    const repo = 'C:/repo/tasks-queue-error';
    installTasksApiMocks(repo);
    const h = mountTasks(repo);
    await flush();

    h.setBoardId('board-queue-fail');
    await flush();

    expect(h.ctrl.boardLoadError()).toContain('queue offline');
    expect(h.ctrl.loadError()).toContain('queue offline');
  });

  test('thought load failures surface through boardLoadError and loadError', async () => {
    const repo = 'C:/repo/tasks-thought-error';
    installTasksApiMocks(repo);
    const h = mountTasks(repo);
    await flush();

    h.setBoardId('board-thought-fail');
    await flush();

    expect(h.ctrl.boardLoadError()).toContain('thoughts offline');
    expect(h.ctrl.loadError()).toContain('thoughts offline');
  });

  test('a stale issue detail load from the previous repo cannot reopen the modal after a repo switch', async () => {
    const repo = 'C:/repo/tasks-detail-race-old';
    let resolveDetail!: (value: Result<IssueDetail, Error>) => void;
    const pendingDetail = new ResultAsync<IssueDetail, Error>(
      new Promise((resolve) => {
        resolveDetail = resolve;
      }),
    );
    installTasksApiMocks(repo, { showIssue: () => pendingDetail });
    const h = mountTasks(repo);
    await flush();

    const selection = h.ctrl.handleSelectIssue('f-1');
    await flush();
    h.setCurrentRepo('C:/repo/tasks-detail-race-new');
    await flush();

    resolveDetail(ok(makeDetail('f-1')));
    await selection;
    await flush();

    expect(h.ctrl.detail()).toBeNull();
    expect(h.ctrl.detailOpen()).toBe(false);
    expect(h.ctrl.loading()).toBe(false);
  });
});
