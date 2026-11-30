import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { HomeService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type { ChangeSet as RawChangeSet } from '../../../bindings/github.com/ur-wesley/fabrik/cli/homeapi/models';
import type { HomeChangeSet, HomeChangeStatus, HomeRisk } from '../../types/home';
import { HOME_MOCK_HANDLERS } from './mock/mock-home';
import { callResult, requireNonNull } from './runtime';

// Go string enums arrive as plain strings; narrow them to the UI's literal unions.
function toHomeRisk(raw: string): HomeRisk {
  switch (raw) {
    case 'read':
    case 'additive':
    case 'change':
    case 'destructive':
      return raw;
    default:
      return 'change';
  }
}

function toHomeChangeStatus(raw: string): HomeChangeStatus {
  switch (raw) {
    case 'pending':
    case 'applied':
    case 'discarded':
    case 'failed':
    case 'undone':
      return raw;
    default:
      return 'pending';
  }
}

function normalizeSet(raw: RawChangeSet): HomeChangeSet {
  return {
    id: raw.id,
    created_at: raw.created_at,
    status: raw.status,
    changes: (raw.changes ?? []).map((c) => ({
      ...c,
      risk: toHomeRisk(c.risk),
      status: toHomeChangeStatus(c.status),
    })),
  };
}

export const homeApi = {
  homeListChangeSets(status: string): ResultAsync<readonly HomeChangeSet[], Error> {
    return callResult<readonly HomeChangeSet[]>(
      async () => ((await HomeService.ListChangeSets(status)) ?? []).map(normalizeSet),
      'Home.ListChangeSets',
      () => HOME_MOCK_HANDLERS.ListChangeSets(status),
    );
  },

  homeApplyChangeSet(id: string): ResultAsync<HomeChangeSet, Error> {
    return callResult<HomeChangeSet>(
      async () =>
        normalizeSet(requireNonNull(await HomeService.ApplyChangeSet(id), 'Home.ApplyChangeSet')),
      'Home.ApplyChangeSet',
      () => HOME_MOCK_HANDLERS.ApplyChangeSet(id),
    );
  },

  homeDiscardChangeSet(id: string): ResultAsync<HomeChangeSet, Error> {
    return callResult<HomeChangeSet>(
      async () =>
        normalizeSet(
          requireNonNull(await HomeService.DiscardChangeSet(id), 'Home.DiscardChangeSet'),
        ),
      'Home.DiscardChangeSet',
      () => HOME_MOCK_HANDLERS.DiscardChangeSet(id),
    );
  },

  homeUndoChangeSet(id: string): ResultAsync<HomeChangeSet, Error> {
    return callResult<HomeChangeSet>(
      async () =>
        normalizeSet(requireNonNull(await HomeService.UndoChangeSet(id), 'Home.UndoChangeSet')),
      'Home.UndoChangeSet',
      () => HOME_MOCK_HANDLERS.UndoChangeSet(id),
    );
  },
};
