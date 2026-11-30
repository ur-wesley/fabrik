import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { api } from '../lib/api';
import { resetCliStatusStoreForTest, useCliStatusStore } from './cli-status-store';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

describe('cli-status-store', () => {
  beforeEach(() => {
    resetCliStatusStoreForTest();
  });

  afterEach(() => {
    resetCliStatusStoreForTest();
  });

  it('tracks missing status, installs CLI, and updates appVersion', async () => {
    const sCheck = spyOn(api, 'checkCLI').mockImplementation(() =>
      okResult({
        status: 'missing',
        gui_version: '2.1.0',
        cli_version: '',
        resolved_path: '',
        source: 'missing',
        supports_mcp: false,
        supports_snapshot: false,
        managed_install_path: '~/.fabrik/bin/fabrik',
        custom_path: '',
        attempted_paths: ['FABRIK_BIN=(unset)'],
        error: 'not found',
      }),
    );
    const sInstall = spyOn(api, 'installOrUpdateCLI').mockImplementation(() =>
      okResult({
        status: 'ok',
        gui_version: '2.1.0',
        cli_version: '2.1.0',
        resolved_path: '~/.fabrik/bin/fabrik',
        source: 'managed',
        supports_mcp: true,
        supports_snapshot: true,
        managed_install_path: '~/.fabrik/bin/fabrik',
        custom_path: '',
        attempted_paths: ['~/.fabrik/bin/fabrik'],
      }),
    );

    try {
      const store = useCliStatusStore();
      await store.check();
      expect(store.status()?.status).toBe('missing');
      expect(store.needsAttention()).toBe(true);
      expect(store.appVersion()).toBe('2.1.0');

      store.dismiss();
      expect(store.dismissed()).toBe(true);

      await store.installOrUpdate();
      expect(store.status()?.status).toBe('ok');
      expect(store.needsAttention()).toBe(false);
      expect(store.dismissed()).toBe(false);
    } finally {
      sCheck.mockRestore();
      sInstall.mockRestore();
    }
  });
});
