import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import type { CanvasConfigPublic } from '../../types/canvas';
import { createDefaultCanvasConfig } from './settings-config-schema';
import { resetSettingsConfigStoreForTest, useSettingsConfigStore } from './settings-config-store';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function withOpencodeAccess(
  base: CanvasConfigPublic,
  access: 'all' | 'allowlist',
  enabled: string[],
): CanvasConfigPublic {
  const providers = base.acp.providers ?? {};
  const opencode = providers.opencode;
  if (opencode === undefined) {
    throw new Error('fixture: opencode provider missing from default config');
  }
  return {
    ...base,
    acp: {
      ...base.acp,
      providers: {
        ...providers,
        opencode: {
          ...opencode,
          env: opencode.env ?? null,
          model_access: access,
          enabled_models: enabled,
        },
      },
    },
  };
}

describe('settings-config-store persistAcp', () => {
  beforeEach(() => {
    resetSettingsConfigStoreForTest();
  });

  afterEach(() => {
    resetSettingsConfigStoreForTest();
  });

  test('save uses the backend config, not a stale cache, as the base', async () => {
    const staleCache = withOpencodeAccess(createDefaultCanvasConfig(), 'all', []);
    const backend = withOpencodeAccess(createDefaultCanvasConfig(), 'allowlist', ['m1']);

    const getSpy = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(staleCache));
    const saveSpy = spyOn(api, 'canvasSaveConfig').mockImplementation((req) =>
      okResult({
        ...backend,
        acp: { ...backend.acp, timeout_seconds: req.config.acp.timeout_seconds },
      }),
    );

    try {
      const store = useSettingsConfigStore();
      // Populate the cache with the stale config.
      await store.refreshConfig();
      expect(store.config().acp.providers?.opencode?.model_access).toBe('all');

      // Backend changes on its own after the cache was loaded.
      getSpy.mockImplementation(() => okResult(backend));

      await store.persistAcp((acp) => ({ ...acp, timeout_seconds: 300 }));

      expect(saveSpy).toHaveBeenCalledTimes(1);
      const sent = saveSpy.mock.calls[0]?.[0];
      expect(sent?.config.acp.timeout_seconds).toBe(300);
      expect(sent?.config.acp.providers?.opencode?.model_access).toBe('allowlist');
      expect(sent?.config.acp.providers?.opencode?.enabled_models).toEqual(['m1']);
    } finally {
      getSpy.mockRestore();
      saveSpy.mockRestore();
    }
  });

  test('save persists the failover chain and toggle through the full request shape', async () => {
    const backend = createDefaultCanvasConfig();
    const getSpy = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(backend));
    const saveSpy = spyOn(api, 'canvasSaveConfig').mockImplementation((req) =>
      okResult({ ...backend, acp: { ...backend.acp, ...req.config.acp } }),
    );

    try {
      const store = useSettingsConfigStore();
      await store.refreshConfig();

      await store.persistAcp((acp) => ({
        ...acp,
        failover_chain: ['claude', 'cursor:composer-1'],
        auto_failover: false,
      }));

      expect(saveSpy).toHaveBeenCalledTimes(1);
      const sent = saveSpy.mock.calls[0]?.[0];
      expect(sent?.config.acp.failover_chain).toEqual(['claude', 'cursor:composer-1']);
      expect(sent?.config.acp.auto_failover).toBe(false);
      expect(store.config().acp.failover_chain).toEqual(['claude', 'cursor:composer-1']);
      expect(store.config().acp.auto_failover).toBe(false);
    } finally {
      getSpy.mockRestore();
      saveSpy.mockRestore();
    }
  });
});
