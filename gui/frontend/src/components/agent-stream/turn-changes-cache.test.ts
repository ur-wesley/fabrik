import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { errAsync, ok, okAsync, ResultAsync, type Result } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import type { CanvasTurnChanges } from '../../lib/api/canvas-chat-turns';
import { invalidateTurnChanges, loadTurnChanges, subscribeTurnChanges } from './turn-changes-cache';

interface RestorableSpy {
  readonly mockRestore: () => void;
}

interface Deferred<T> {
  readonly resultAsync: ResultAsync<T, Error>;
  readonly resolve: (value: Result<T, Error>) => void;
}

/** A read the test can settle later, shaped like the API's `ResultAsync`. */
function deferred<T>(): Deferred<T> {
  let resolve!: (value: Result<T, Error>) => void;
  const promise = new Promise<Result<T, Error>>((settle) => {
    resolve = settle;
  });
  return { resultAsync: new ResultAsync(promise), resolve };
}

const spies: RestorableSpy[] = [];

afterEach(() => {
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
});

function turnChanges(adds: number): CanvasTurnChanges {
  return {
    available: true,
    files: [{ path: 'src/app.ts', status: 'M', adds, dels: 0 }],
    diff: '',
    truncated: false,
    repo_root: '',
  };
}

function turnWithoutCheckpoint(): CanvasTurnChanges {
  return { available: false, files: null, diff: '', truncated: false, repo_root: '' };
}

describe('turn changes cache', () => {
  test('a turn without a checkpoint is not memoized', async () => {
    invalidateTurnChanges('cas-cache-0');
    const calls = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnWithoutCheckpoint()),
    );
    spies.push(calls);

    const first = await loadTurnChanges('cas-cache-0', 'm-1');
    const second = await loadTurnChanges('cas-cache-0', 'm-1');

    // A checkpoint can appear after the turn finished, so "nothing to restore" stays stale-prone.
    expect(calls.mock.calls.length).toBe(2);
    expect(first.isOk() && second.isOk()).toBe(true);
  });

  test('a second load of the same turn reuses the first result', async () => {
    invalidateTurnChanges('cas-cache-1');
    const calls = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges(2)),
    );
    spies.push(calls);

    const first = await loadTurnChanges('cas-cache-1', 'm-1');
    const second = await loadTurnChanges('cas-cache-1', 'm-1');

    expect(calls.mock.calls.length).toBe(1);
    expect(calls.mock.calls[0]).toEqual(['cas-cache-1', 'm-1']);
    expect(first.isOk()).toBe(true);
    expect(second.isOk()).toBe(true);
    expect(second.isOk() ? second.value.files?.[0]?.adds : null).toBe(2);
  });

  test('concurrent loads of the same turn share one request', async () => {
    invalidateTurnChanges('cas-cache-2');
    const calls = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges(1)),
    );
    spies.push(calls);

    const [first, second] = await Promise.all([
      loadTurnChanges('cas-cache-2', 'm-1'),
      loadTurnChanges('cas-cache-2', 'm-1'),
    ]);

    expect(calls.mock.calls.length).toBe(1);
    expect(first.isOk() && second.isOk()).toBe(true);
  });

  test('a failed load is not cached', async () => {
    invalidateTurnChanges('cas-cache-3');
    const calls = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      errAsync<CanvasTurnChanges, Error>(new Error('boom')),
    );
    spies.push(calls);

    await loadTurnChanges('cas-cache-3', 'm-1');
    await loadTurnChanges('cas-cache-3', 'm-1');

    expect(calls.mock.calls.length).toBe(2);
  });

  test('invalidate forces the next load to refetch, per turn and per session', async () => {
    invalidateTurnChanges('cas-cache-4');
    let adds = 1;
    const calls = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() =>
      okAsync<CanvasTurnChanges, Error>(turnChanges(adds)),
    );
    spies.push(calls);

    await loadTurnChanges('cas-cache-4', 'm-1');
    await loadTurnChanges('cas-cache-4', 'm-2');
    expect(calls.mock.calls.length).toBe(2);

    adds = 5;
    invalidateTurnChanges('cas-cache-4', 'm-1');
    const afterFileUndo = await loadTurnChanges('cas-cache-4', 'm-1');
    expect(calls.mock.calls.length).toBe(3);
    expect(afterFileUndo.isOk() ? afterFileUndo.value.files?.[0]?.adds : null).toBe(5);
    // The other turn keeps its cached result.
    await loadTurnChanges('cas-cache-4', 'm-2');
    expect(calls.mock.calls.length).toBe(3);

    adds = 9;
    invalidateTurnChanges('cas-cache-4');
    const afterWholeTurnUndo = await loadTurnChanges('cas-cache-4', 'm-1');
    expect(calls.mock.calls.length).toBe(4);
    expect(afterWholeTurnUndo.isOk() ? afterWholeTurnUndo.value.files?.[0]?.adds : null).toBe(9);
    await loadTurnChanges('cas-cache-4', 'm-2');
    expect(calls.mock.calls.length).toBe(5);
  });

  test('subscribers of a key hear about a turn invalidate and a session invalidate', () => {
    invalidateTurnChanges('cas-cache-5');
    const heard: string[] = [];
    const stopOne = subscribeTurnChanges('cas-cache-5', 'm-1', () => heard.push('m-1'));
    const stopTwo = subscribeTurnChanges('cas-cache-5', 'm-2', () => heard.push('m-2'));
    const stopOther = subscribeTurnChanges('cas-cache-other', 'm-1', () => heard.push('other'));

    invalidateTurnChanges('cas-cache-5', 'm-1');
    expect(heard).toEqual(['m-1']);

    invalidateTurnChanges('cas-cache-5');
    expect(heard).toEqual(['m-1', 'm-1', 'm-2']);

    stopOne();
    stopTwo();
    invalidateTurnChanges('cas-cache-5');
    expect(heard).toEqual(['m-1', 'm-1', 'm-2']);

    stopOther();
    invalidateTurnChanges('cas-cache-other');
    expect(heard).toEqual(['m-1', 'm-1', 'm-2']);
  });

  test('a load superseded by an invalidate does not populate the cache', async () => {
    invalidateTurnChanges('cas-cache-6');
    const first = deferred<CanvasTurnChanges>();
    let served = 0;
    const calls = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() => {
      served += 1;
      return served === 1 ? first.resultAsync : okAsync<CanvasTurnChanges, Error>(turnChanges(9));
    });
    spies.push(calls);

    const stale = loadTurnChanges('cas-cache-6', 'm-1');
    invalidateTurnChanges('cas-cache-6', 'm-1');
    const fresh = await loadTurnChanges('cas-cache-6', 'm-1');
    expect(fresh.isOk() ? fresh.value.files?.[0]?.adds : null).toBe(9);

    // The pre-undo response lands after the fresh one and must not win.
    first.resolve(ok<CanvasTurnChanges, Error>(turnChanges(1)));
    await stale;

    const cached = await loadTurnChanges('cas-cache-6', 'm-1');
    expect(calls.mock.calls.length).toBe(2);
    expect(cached.isOk() ? cached.value.files?.[0]?.adds : null).toBe(9);
  });

  test('a stale load does not drop a newer in-flight entry', async () => {
    invalidateTurnChanges('cas-cache-7');
    const first = deferred<CanvasTurnChanges>();
    const second = deferred<CanvasTurnChanges>();
    let served = 0;
    const calls = spyOn(api, 'canvasChatTurnChanges').mockImplementation(() => {
      served += 1;
      if (served === 1) {
        return first.resultAsync;
      }
      if (served === 2) {
        return second.resultAsync;
      }
      return okAsync<CanvasTurnChanges, Error>(turnChanges(0));
    });
    spies.push(calls);

    const stale = loadTurnChanges('cas-cache-7', 'm-1');
    invalidateTurnChanges('cas-cache-7', 'm-1');
    const fresh = loadTurnChanges('cas-cache-7', 'm-1');

    first.resolve(ok<CanvasTurnChanges, Error>(turnChanges(1)));
    await stale;

    // The newer request is still in flight: a third load joins it instead of starting another.
    const joined = loadTurnChanges('cas-cache-7', 'm-1');
    expect(calls.mock.calls.length).toBe(2);

    second.resolve(ok<CanvasTurnChanges, Error>(turnChanges(4)));
    const [freshRes, joinedRes] = await Promise.all([fresh, joined]);
    expect(freshRes.isOk() && joinedRes.isOk()).toBe(true);
    expect(joinedRes.isOk() ? joinedRes.value.files?.[0]?.adds : null).toBe(4);
  });
});
