import { fromPromise, type ResultAsync } from '@ur-wesley/ts-prelude/result';
import {
  IssueService,
  MemoryService,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type { CreateIssueInput, Issue, IssueDetail, UpdateIssueInput } from '../../types/issue';
import type {
  CreateMemoryInput,
  MemCheck,
  MemContext,
  MemDiagnostics,
  MemListPage,
  MemStats,
  MemTimeline,
  Observation,
  UpdateMemoryInput,
} from '../../types/memory';
import { notifyIssuesChanged } from '../issue-events';
import {
  normalizeIssue,
  normalizeIssueDetail,
  normalizeMemCheck,
  normalizeMemContext,
  normalizeMemDiagnostics,
  normalizeMemListPage,
  normalizeMemStats,
  normalizeMemTimeline,
} from './issue-memory-normalizers';
import { WORKSPACE_MOCK_HANDLERS } from './mock/mock-workspace';
import { callBackend, callResult, requireNonNull, toApiError } from './runtime';

export function withIssuesChanged<T>(repo: string, run: () => Promise<T>): ResultAsync<T, Error> {
  return fromPromise(
    run().then((value) => {
      notifyIssuesChanged(repo);
      return value;
    }),
    toApiError,
  );
}

export interface ListMemoryOptions {
  readonly limit: number;
  readonly offset: number;
  readonly project?: string;
  readonly kind?: string;
}

export interface SearchMemoryOptions {
  readonly project?: string;
  readonly limit?: number;
  readonly offset?: number;
  readonly kind?: string;
}

export const issuesMemoryApi = {
  listIssues(repo: string): ResultAsync<readonly Issue[], Error> {
    return callResult<readonly Issue[]>(
      async () => ((await IssueService.List(repo)) ?? []).map(normalizeIssue),
      'ListIssues',
      WORKSPACE_MOCK_HANDLERS.ListIssues,
    );
  },

  readyIssues(repo: string): ResultAsync<readonly string[], Error> {
    return callResult<readonly string[]>(
      async () => (await IssueService.Ready(repo)) ?? [],
      'ReadyIssues',
      WORKSPACE_MOCK_HANDLERS.ReadyIssues,
    );
  },

  showIssue(repo: string, id: string): ResultAsync<IssueDetail, Error> {
    return callResult<IssueDetail>(
      async () =>
        normalizeIssueDetail(requireNonNull(await IssueService.Show(repo, id), 'ShowIssue')),
      'ShowIssue',
      WORKSPACE_MOCK_HANDLERS.ShowIssue,
    );
  },

  createIssue(repo: string, input: CreateIssueInput): ResultAsync<Issue, Error> {
    return withIssuesChanged(repo, () =>
      callBackend<Issue>(
        async () =>
          normalizeIssue(
            requireNonNull(
              await IssueService.CreateTicket(repo, {
                title: input.title,
                body: input.body,
                acceptance: input.acceptance,
                kind: input.kind,
                priority: input.priority,
                status: input.status,
                parent_id: input.parent_id,
                labels: input.labels ? [...input.labels] : undefined,
                reporter: input.reporter,
              }),
              'CreateIssue',
            ),
          ),
        'CreateIssue',
      ),
    );
  },

  transitionIssue(
    repo: string,
    id: string,
    status: string,
    opts?: { readonly note?: string; readonly by?: string; readonly force?: boolean },
  ): ResultAsync<Issue, Error> {
    const note = opts?.note ?? '';
    const by = opts?.by ?? '';
    const force = opts?.force ?? false;
    return withIssuesChanged(repo, () =>
      callBackend<Issue>(
        async () =>
          normalizeIssue(
            requireNonNull(
              await IssueService.Transition(repo, id, status, note, by, force),
              'TransitionIssue',
            ),
          ),
        'TransitionIssue',
      ),
    );
  },

  updateIssue(repo: string, id: string, input: UpdateIssueInput): ResultAsync<Issue, Error> {
    return withIssuesChanged(repo, () =>
      callBackend<Issue>(
        async () =>
          normalizeIssue(
            requireNonNull(
              await IssueService.Update(repo, id, {
                title: input.title,
                body: input.body,
                acceptance: input.acceptance,
                priority: input.priority,
                kind: input.kind,
                status: input.status,
                parent_id: input.parent_id,
                clear_parent: input.clear_parent,
                labels: input.labels ? [...input.labels] : undefined,
                assignee: input.assignee,
                clear_assignee: input.clear_assignee,
                reporter: input.reporter,
              }),
              'UpdateIssue',
            ),
          ),
        'UpdateIssue',
      ),
    );
  },

  claimIssue(repo: string, id: string, by = '', force = false): ResultAsync<void, Error> {
    return withIssuesChanged(repo, () =>
      callBackend<void>(() => IssueService.Claim(repo, id, by, force), 'ClaimIssue'),
    );
  },

  unclaimIssue(repo: string, id: string, by = '', force = false): ResultAsync<void, Error> {
    return withIssuesChanged(repo, () =>
      callBackend<void>(() => IssueService.Unclaim(repo, id, by, force), 'UnclaimIssue'),
    );
  },

  closeIssue(
    repo: string,
    id: string,
    reason: string,
    opts?: { readonly by?: string; readonly force?: boolean },
  ): ResultAsync<void, Error> {
    const by = opts?.by ?? '';
    const force = opts?.force ?? false;
    return withIssuesChanged(repo, () =>
      callBackend<void>(() => IssueService.Close(repo, id, reason, by, force), 'CloseIssue'),
    );
  },

  addDependency(
    repo: string,
    blocked: string,
    blocker: string,
    kind = 'blocks',
  ): ResultAsync<void, Error> {
    return withIssuesChanged(repo, () =>
      callBackend<void>(
        () => IssueService.AddDependency(repo, blocked, blocker, kind),
        'AddDependency',
      ),
    );
  },

  addComment(repo: string, id: string, body: string): ResultAsync<void, Error> {
    return callResult<void>(() => IssueService.AddComment(repo, id, body), 'AddComment');
  },

  getMemContext(repo: string): ResultAsync<MemContext, Error> {
    return callResult<MemContext>(
      async () =>
        normalizeMemContext(requireNonNull(await MemoryService.GetContext(repo), 'GetMemContext')),
      'GetMemContext',
      WORKSPACE_MOCK_HANDLERS.GetMemContext,
    );
  },

  listMemory(repo: string, opts: ListMemoryOptions): ResultAsync<MemListPage, Error> {
    const project = opts.project ?? '';
    const kind = opts.kind ?? '';
    return callResult<MemListPage>(
      async () =>
        normalizeMemListPage(
          requireNonNull(
            await MemoryService.List(repo, opts.limit, opts.offset, project, kind),
            'ListMemory',
          ),
        ),
      'ListMemory',
      () => WORKSPACE_MOCK_HANDLERS.ListMemory([repo, opts.limit, opts.offset, project, kind]),
    );
  },

  searchMemory(
    repo: string,
    query: string,
    opts?: SearchMemoryOptions,
  ): ResultAsync<readonly Observation[], Error> {
    const project = opts?.project ?? '';
    const limit = opts?.limit ?? 20;
    const offset = opts?.offset ?? 0;
    const kind = opts?.kind ?? '';
    return callResult<readonly Observation[]>(
      async () => (await MemoryService.Search(repo, query, project, limit, offset, kind)) ?? [],
      'SearchMemory',
    );
  },

  getObservation(repo: string, id: string): ResultAsync<Observation, Error> {
    return callResult<Observation>(
      async () => requireNonNull(await MemoryService.GetObservation(repo, id), 'GetObservation'),
      'GetObservation',
    );
  },

  saveMemory(repo: string, input: CreateMemoryInput): ResultAsync<Observation, Error> {
    return callResult<Observation>(
      async () =>
        requireNonNull(
          await MemoryService.Save(
            repo,
            input.title,
            input.body,
            input.kind,
            input.topic_key ?? '',
            input.symbol_id ?? '',
          ),
          'SaveMemory',
        ),
      'SaveMemory',
    );
  },

  deleteMemory(repo: string, id: string): ResultAsync<void, Error> {
    return callResult<void>(() => MemoryService.Delete(repo, id), 'DeleteMemory');
  },

  memDetail(repo: string, id: string): ResultAsync<Observation, Error> {
    return callResult<Observation>(
      async () => requireNonNull(await MemoryService.Detail(repo, id), 'MemDetail'),
      'MemDetail',
    );
  },

  memTimeline(repo: string, id: string, limit = 5, project = ''): ResultAsync<MemTimeline, Error> {
    return callResult<MemTimeline>(
      async () =>
        normalizeMemTimeline(
          requireNonNull(await MemoryService.Timeline(repo, id, limit, project), 'MemTimeline'),
        ),
      'MemTimeline',
      WORKSPACE_MOCK_HANDLERS.MemTimeline,
    );
  },

  memStats(repo: string): ResultAsync<MemStats, Error> {
    return callResult<MemStats>(
      async () => normalizeMemStats(requireNonNull(await MemoryService.Stats(repo), 'MemStats')),
      'MemStats',
      WORKSPACE_MOCK_HANDLERS.MemStats,
    );
  },

  memCheck(repo: string): ResultAsync<MemCheck, Error> {
    return callResult<MemCheck>(
      async () => normalizeMemCheck(requireNonNull(await MemoryService.Check(repo), 'MemCheck')),
      'MemCheck',
      WORKSPACE_MOCK_HANDLERS.MemCheck,
    );
  },

  memDiagnostics(repo: string): ResultAsync<MemDiagnostics, Error> {
    return callResult<MemDiagnostics>(
      async () =>
        normalizeMemDiagnostics(
          requireNonNull(await MemoryService.Diagnostics(repo), 'MemDiagnostics'),
        ),
      'MemDiagnostics',
      WORKSPACE_MOCK_HANDLERS.MemDiagnostics,
    );
  },

  updateMemory(
    repo: string,
    id: string,
    input: UpdateMemoryInput,
  ): ResultAsync<Observation, Error> {
    return callResult<Observation>(
      async () =>
        requireNonNull(
          await MemoryService.Update(
            repo,
            id,
            input.title ?? '',
            input.body ?? '',
            input.kind ?? '',
            input.topic_key ?? '',
            input.symbol_id ?? '',
          ),
          'UpdateMemory',
        ),
      'UpdateMemory',
    );
  },
};
