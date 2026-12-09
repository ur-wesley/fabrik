import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { toast } from 'solid-sonner';
import { EnvironmentService, ShareService } from '../../lib/api/services.gen';
import {
  envView,
  localEnvView,
  makeRemoteActive,
  rejectedCall,
  resetEnvRuntimeForTest,
  resolvedCall,
  shareStateView,
} from './env-test-support';
import {
  applyEnvResync,
  resetEnvironmentsStoreForTest,
  useEnvironmentsStore,
} from './use-environments';

let toastError: ReturnType<typeof spyOn<typeof toast, 'error'>>;

beforeEach(() => {
  resetEnvironmentsStoreForTest();
  toastError = spyOn(toast, 'error').mockImplementation(() => '');
});

afterEach(() => {
  toastError.mockRestore();
  resetEnvironmentsStoreForTest();
});

describe('environments store refresh errors', () => {
  it('keeps the last good list and tells the user when a refresh fails', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView(), envView({ id: 'office', name: 'Office box' })]),
    );
    const store = useEnvironmentsStore();
    await store.refresh();
    expect(store.environments().map((e) => e.id)).toEqual(['local', 'office']);

    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      rejectedCall(new Error('backend unreachable')),
    );
    await store.refresh();

    expect(store.environments().map((e) => e.id)).toEqual(['local', 'office']);
    expect(toastError).toHaveBeenCalledTimes(1);
    expect(String(toastError.mock.calls[0]?.[0])).toContain('backend unreachable');
  });

  it('keeps the last share state and tells the user when the share refresh fails', async () => {
    spyOn(ShareService, 'GetShareState').mockImplementation(() =>
      resolvedCall(shareStateView({ enabled: true, url: 'https://192.168.1.20:7443' })),
    );
    const store = useEnvironmentsStore();
    await store.refreshShare();
    expect(store.shareState()?.enabled).toBe(true);

    spyOn(ShareService, 'GetShareState').mockImplementation(() =>
      rejectedCall(new Error('share service down')),
    );
    await store.refreshShare();

    expect(store.shareState()?.url).toBe('https://192.168.1.20:7443');
    expect(toastError).toHaveBeenCalledTimes(1);
    expect(String(toastError.mock.calls[0]?.[0])).toContain('share service down');
  });
});

describe('environments store refresh coalescing', () => {
  it('shares one in-flight request and toasts a single failure for concurrent refreshes', async () => {
    let rejectList: ((error: Error) => void) | undefined;
    const list = spyOn(EnvironmentService, 'List').mockImplementation(
      () =>
        new Promise((_resolve, reject) => {
          rejectList = reject;
        }) as never,
    );
    list.mockClear();
    const store = useEnvironmentsStore();

    const calls = [store.refresh(), store.refresh(), store.refresh()];
    rejectList?.(new Error('backend unreachable'));
    await Promise.all(calls);

    expect(list).toHaveBeenCalledTimes(1);
    expect(toastError).toHaveBeenCalledTimes(1);
    expect(String(toastError.mock.calls[0]?.[0])).toContain('backend unreachable');
  });

  it('starts a new request once the previous refresh has settled', async () => {
    const list = spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView()]),
    );
    list.mockClear();
    const store = useEnvironmentsStore();

    await store.refresh();
    await store.refresh();

    expect(list).toHaveBeenCalledTimes(2);
  });
});

describe('environments store env:resync', () => {
  it('refreshes the list in place without reloading the window', async () => {
    await makeRemoteActive('office');
    const list = spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView(), envView({ id: 'office', name: 'Office box' })]),
    );
    const reload = spyOn(window.location, 'reload').mockImplementation(() => undefined);
    try {
      const store = useEnvironmentsStore();
      applyEnvResync({ id: 'office', reason: 'stream-gap' });
      await new Promise((resolve) => setTimeout(resolve, 20));

      expect(list).toHaveBeenCalled();
      expect(store.environments().map((e) => e.id)).toEqual(['local', 'office']);
      expect(reload).not.toHaveBeenCalled();
    } finally {
      reload.mockRestore();
      await resetEnvRuntimeForTest();
    }
  });

  it('ignores a resync for another environment', async () => {
    await makeRemoteActive('office');
    const list = spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([localEnvView()]),
    );
    try {
      applyEnvResync({ id: 'elsewhere' });
      applyEnvResync(null);
      await new Promise((resolve) => setTimeout(resolve, 20));

      expect(list).not.toHaveBeenCalled();
    } finally {
      await resetEnvRuntimeForTest();
    }
  });
});
