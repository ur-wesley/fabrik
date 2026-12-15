import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { ok, okAsync, ResultAsync, type Result } from '@ur-wesley/ts-prelude/result';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { api } from '../../lib/api';
import { queryClient } from '../../lib/query-client';
import { fabrikKeys } from '../../lib/queries';
import type { MemCheck, MemStats, MemTimeline, Observation } from '../../types/memory';
import { useMemoryController, type MemoryController } from './use-memory-controller';

const activeSpies: { mockRestore: () => void }[] = [];
const disposers: (() => void)[] = [];

afterEach(async () => {
  for (const dispose of disposers.splice(0)) {
    dispose();
  }
  for (const spy of activeSpies.splice(0)) {
    spy.mockRestore();
  }
  await queryClient.cancelQueries({ queryKey: fabrikKeys.memory.all });
  queryClient.removeQueries({ queryKey: fabrikKeys.memory.all });
});

function flush(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 10));
}

function deferred<T>() {
  let resolve!: (value: Result<T, Error>) => void;
  const promise = new Promise<Result<T, Error>>((settle) => {
    resolve = settle;
  });
  return { resultAsync: new ResultAsync(promise), resolve };
}

function observation(id: string): Observation {
  return { id, title: id, body: '', kind: 'discovery' } as Observation;
}

function mountMemory(initialRepo: string | null) {
  const [currentRepo, setCurrentRepo] = createSignal<string | null>(initialRepo);
  const state = {
    get currentRepo() {
      return currentRepo();
    },
    get screen() {
      return 'memory';
    },
    get navTarget() {
      return { observationId: null };
    },
    get searchQuery() {
      return '';
    },
    get memFilterProject() {
      return false;
    },
    repoInitialized: true,
  } as unknown as AppState;
  const actions = {
    setSearchQuery: () => undefined,
    setMemFilterProject: () => undefined,
  } as unknown as AppActions;
  let controller!: MemoryController;
  function Harness(): null {
    controller = useMemoryController();
    return null;
  }
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppContext.Provider value={[state, actions] as const}>
        <Harness />
      </AppContext.Provider>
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
  };
}

describe('useMemoryController loading resets', () => {
  test('repo switch resets detailLoading and diagnosticsLoading and ignores stale results', async () => {
    const detailPending = deferred<Observation>();
    const timelinePending = deferred<MemTimeline>();
    const checkPending = deferred<MemCheck>();
    const statsPending = deferred<MemStats>();
    activeSpies.push(
      spyOn(api, 'memDetail').mockImplementation(() => detailPending.resultAsync),
      spyOn(api, 'memTimeline').mockImplementation(() => timelinePending.resultAsync),
      spyOn(api, 'memCheck').mockImplementation(() => checkPending.resultAsync),
      spyOn(api, 'memStats').mockImplementation(() => statsPending.resultAsync),
    );
    const h = mountMemory('C:\\repo-a');
    await flush();

    h.ctrl.toggleDiagnostics();
    expect(h.ctrl.diagnosticsLoading()).toBe(true);
    h.ctrl.selectObservation(observation('obs-1'));
    expect(h.ctrl.detailLoading()).toBe(true);

    h.setCurrentRepo('C:\\repo-b');
    await flush();
    expect(h.ctrl.detailLoading()).toBe(false);
    expect(h.ctrl.diagnosticsLoading()).toBe(false);

    detailPending.resolve(ok(observation('obs-1')));
    timelinePending.resolve(ok({ id: 'obs-1', before: [], after: [] }));
    checkPending.resolve(ok({} as MemCheck));
    statsPending.resolve(ok({} as MemStats));
    await flush();

    expect(h.ctrl.detail()).toBeNull();
    expect(h.ctrl.detailLoading()).toBe(false);
    expect(h.ctrl.diagnosticsLoading()).toBe(false);
    expect(h.ctrl.check()).toBeNull();
    expect(h.ctrl.stats()).toBeNull();
  });

  test('repo switch clears diagnostics check and stats as well as loading flags', async () => {
    activeSpies.push(
      spyOn(api, 'memCheck').mockImplementation(() => okAsync({} as MemCheck)),
      spyOn(api, 'memStats').mockImplementation(() => okAsync({} as MemStats)),
    );
    const h = mountMemory('C:\\repo-diag-a');
    await flush();

    h.ctrl.toggleDiagnostics();
    await flush();
    expect(h.ctrl.check()).not.toBeNull();
    expect(h.ctrl.stats()).not.toBeNull();

    h.setCurrentRepo('C:\\repo-diag-b');
    await flush();
    expect(h.ctrl.check()).toBeNull();
    expect(h.ctrl.stats()).toBeNull();
  });

  test('closeDetail resets detailLoading and a late response cannot reopen the detail', async () => {
    const detailPending = deferred<Observation>();
    const timelinePending = deferred<MemTimeline>();
    activeSpies.push(
      spyOn(api, 'memDetail').mockImplementation(() => detailPending.resultAsync),
      spyOn(api, 'memTimeline').mockImplementation(() => timelinePending.resultAsync),
    );
    const h = mountMemory('C:\\repo-a');
    await flush();

    h.ctrl.selectObservation(observation('obs-close'));
    expect(h.ctrl.detailLoading()).toBe(true);
    h.ctrl.closeDetail();
    expect(h.ctrl.selectedId()).toBeNull();
    expect(h.ctrl.detailLoading()).toBe(false);

    detailPending.resolve(ok(observation('obs-close')));
    timelinePending.resolve(ok({ id: 'obs-close', before: [], after: [] }));
    await flush();

    expect(h.ctrl.detail()).toBeNull();
    expect(h.ctrl.detailLoading()).toBe(false);
  });

  test('a stale selection completion leaves the newer selection loading until it settles', async () => {
    const first = deferred<Observation>();
    const second = deferred<Observation>();
    activeSpies.push(
      spyOn(api, 'memDetail').mockImplementation((_repo, id) =>
        id === 'obs-a' ? first.resultAsync : second.resultAsync,
      ),
      spyOn(api, 'memTimeline').mockImplementation(() =>
        okAsync({ id: 'x', before: [], after: [] }),
      ),
    );
    const h = mountMemory('C:\\repo-a');
    await flush();

    h.ctrl.selectObservation(observation('obs-a'));
    h.ctrl.selectObservation(observation('obs-b'));
    expect(h.ctrl.detailLoading()).toBe(true);

    first.resolve(ok(observation('obs-a')));
    await flush();
    expect(h.ctrl.detailLoading()).toBe(true);
    expect(h.ctrl.detail()?.title).toBe('obs-b');

    second.resolve(ok(observation('obs-b')));
    await flush();
    expect(h.ctrl.detailLoading()).toBe(false);
    expect(h.ctrl.detail()?.title).toBe('obs-b');
  });
});
