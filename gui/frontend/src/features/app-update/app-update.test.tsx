import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import type { JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import {
  emitMockAppUpdateProgress,
  resetMockAppUpdateForTest,
} from '../../lib/api/mock/mock-app-update';
import { useChatActivityStore } from '../../stores/chat-activity-store';
import { resetActiveRunsForTest } from '../../stores/flow-store-active-runs';
import {
  canInstallAppUpdate,
  resetAppUpdatesStoreForTest,
  setAppUpdateStatusForTest,
  shouldShowAppUpdateBanner,
  useAppUpdatesStore,
} from '../../stores/app-updates-store';
import type { AppUpdatePhase, AppUpdateProgress, AppUpdateStatus } from '../../types/workspace';
import { AppUpdateBanner } from './app-update-banner';
import { AppUpdateInstallDialog } from './app-update-install-dialog';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function makeStatus(overrides?: Partial<AppUpdateStatus>): AppUpdateStatus {
  return {
    status: 'update_available',
    current_version: '3.2.1',
    latest_version: '3.3.0',
    update_available: true,
    release_url: 'https://example.invalid/releases/v3.3.0',
    download_url: 'https://example.invalid/download',
    checked_at: '2026-12-06T00:00:00.000Z',
    can_self_update: true,
    ...overrides,
  };
}

function makeProgress(overrides?: Partial<AppUpdateProgress>): AppUpdateProgress {
  return {
    phase: 'idle',
    percent: 0,
    bytes_done: 0,
    bytes_total: 0,
    ...overrides,
  };
}

function mountHost(view: () => JSX.Element): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function byTestId(testId: string): HTMLElement | null {
  return document.body.querySelector<HTMLElement>(`[data-testid="${testId}"]`);
}

describe('app update pure rules', () => {
  it('offers Install only for an available, self-updatable, supported install', () => {
    expect(canInstallAppUpdate(makeStatus(), 'available')).toBe(true);
    expect(canInstallAppUpdate(makeStatus({ can_self_update: false }), 'available')).toBe(false);
    expect(canInstallAppUpdate(makeStatus(), 'unsupported')).toBe(false);
    expect(canInstallAppUpdate(makeStatus({ update_available: false }), 'idle')).toBe(false);
    expect(canInstallAppUpdate(null, 'idle')).toBe(false);
  });

  it('shows the banner for a newer release unless that exact version was dismissed', () => {
    expect(shouldShowAppUpdateBanner(makeStatus(), null)).toBe(true);
    expect(shouldShowAppUpdateBanner(makeStatus(), '3.3.0')).toBe(false);
    expect(shouldShowAppUpdateBanner(makeStatus(), '3.2.9')).toBe(true);
    expect(shouldShowAppUpdateBanner(makeStatus({ update_available: false }), null)).toBe(false);
  });
});

describe('updatesStore progress events', () => {
  beforeEach(() => {
    resetAppUpdatesStoreForTest();
    resetMockAppUpdateForTest();
    emitMockAppUpdateProgress(makeProgress());
  });

  afterEach(() => {
    resetAppUpdatesStoreForTest();
    resetMockAppUpdateForTest();
    emitMockAppUpdateProgress(makeProgress());
  });

  it('follows downloading, verifying, and ready transitions from progress events', () => {
    const store = useAppUpdatesStore();

    emitMockAppUpdateProgress(makeProgress({ phase: 'downloading', percent: 42, bytes_done: 10 }));
    expect(store.appUpdateProgress().phase).toBe('downloading');
    expect(store.appUpdateProgress().percent).toBe(42);

    emitMockAppUpdateProgress(makeProgress({ phase: 'verifying', percent: 100 }));
    expect(store.appUpdateProgress().phase).toBe('verifying');

    emitMockAppUpdateProgress(makeProgress({ phase: 'ready', percent: 100 }));
    expect(store.appUpdateProgress().phase).toBe('ready');
  });

  it('records a failed start as an error state with the message', async () => {
    const sDownload = spyOn(api, 'downloadAppUpdate').mockImplementation(() =>
      fromPromise(Promise.reject(new Error('not ready')), (err) =>
        err instanceof Error ? err : new Error(String(err)),
      ),
    );
    try {
      const message = await useAppUpdatesStore().startDownload();
      expect(message).toBe('not ready');
      expect(useAppUpdatesStore().appUpdateProgress().phase).toBe('error');
      expect(useAppUpdatesStore().appUpdateProgress().error).toBe('not ready');
    } finally {
      sDownload.mockRestore();
    }
  });
});

describe('AppUpdateBanner', () => {
  beforeEach(() => {
    resetAppUpdatesStoreForTest();
    setAppUpdateStatusForTest(makeStatus());
  });

  afterEach(() => {
    resetAppUpdatesStoreForTest();
    setAppUpdateStatusForTest(null);
    document.body.innerHTML = '';
  });

  it('hides after dismiss and shows again for a newer version', () => {
    const { dispose } = mountHost(() => <AppUpdateBanner />);
    try {
      expect(byTestId('app-update-banner')).not.toBeNull();

      byTestId('app-update-dismiss')?.click();
      expect(byTestId('app-update-banner')).toBeNull();

      setAppUpdateStatusForTest(makeStatus({ latest_version: '3.4.0' }));
      expect(byTestId('app-update-banner')).not.toBeNull();
    } finally {
      dispose();
    }
  });

  it('hides Install and shows Download when the install cannot self-update', () => {
    setAppUpdateStatusForTest(
      makeStatus({ can_self_update: false, unsupported_reason: 'Installed via a package manager' }),
    );
    const { dispose } = mountHost(() => <AppUpdateBanner />);
    try {
      expect(byTestId('app-update-install')).toBeNull();
      expect(byTestId('app-update-download')).not.toBeNull();
      expect(document.body.textContent).toContain('Installed via a package manager');
    } finally {
      dispose();
    }
  });

  it('hides Install when the backend reports the install as unsupported', () => {
    emitMockAppUpdateProgress(
      makeProgress({ phase: 'unsupported', unsupported_reason: 'Dev build' }),
    );
    const { dispose } = mountHost(() => <AppUpdateBanner />);
    try {
      expect(byTestId('app-update-install')).toBeNull();
      expect(byTestId('app-update-download')).not.toBeNull();
    } finally {
      dispose();
      emitMockAppUpdateProgress(makeProgress());
    }
  });
});

describe('AppUpdateInstallDialog', () => {
  beforeEach(() => {
    // Other test files share these stores and may leave runs behind.
    useChatActivityStore().resetForTests();
    resetActiveRunsForTest();
    resetAppUpdatesStoreForTest();
    resetMockAppUpdateForTest();
    setAppUpdateStatusForTest(makeStatus());
  });

  afterEach(() => {
    resetAppUpdatesStoreForTest();
    resetMockAppUpdateForTest();
    setAppUpdateStatusForTest(null);
    emitMockAppUpdateProgress(makeProgress());
    document.body.innerHTML = '';
  });

  it('renders the download percent while downloading', () => {
    emitMockAppUpdateProgress(makeProgress({ phase: 'downloading', percent: 42 }));
    const sState = spyOn(api, 'getAppUpdateState').mockImplementation(() =>
      okResult(makeProgress({ phase: 'downloading', percent: 42 })),
    );
    const { dispose } = mountHost(() => <AppUpdateInstallDialog />);
    try {
      useAppUpdatesStore().openInstallDialog();
      expect(document.body.textContent).toContain('Downloading… 42%');
    } finally {
      sState.mockRestore();
      dispose();
    }
  });

  it('warns about active agent runs before a restart', () => {
    const chats = useChatActivityStore();
    chats.markWorking('sess-update-test', true, '/repo/update-test');
    emitMockAppUpdateProgress(makeProgress({ phase: 'ready', percent: 100 }));
    const sState = spyOn(api, 'getAppUpdateState').mockImplementation(() =>
      okResult(makeProgress({ phase: 'ready', percent: 100 })),
    );
    const { dispose } = mountHost(() => <AppUpdateInstallDialog />);
    try {
      useAppUpdatesStore().openInstallDialog();
      expect(byTestId('app-update-active-runs')?.textContent).toContain(
        '1 agent run in progress will be interrupted.',
      );
      expect(byTestId('app-update-restart')).not.toBeNull();
    } finally {
      sState.mockRestore();
      dispose();
      chats.markWorking('sess-update-test', false, '/repo/update-test');
    }
  });

  it('shows the error with a Retry action', () => {
    const phase: AppUpdatePhase = 'error';
    emitMockAppUpdateProgress(makeProgress({ phase, error: 'checksum mismatch' }));
    const sState = spyOn(api, 'getAppUpdateState').mockImplementation(() =>
      okResult(makeProgress({ phase, error: 'checksum mismatch' })),
    );
    const { dispose } = mountHost(() => <AppUpdateInstallDialog />);
    try {
      useAppUpdatesStore().openInstallDialog();
      expect(byTestId('app-update-error')?.textContent).toBe('checksum mismatch');
      expect(byTestId('app-update-retry')).not.toBeNull();
    } finally {
      sState.mockRestore();
      dispose();
    }
  });
});
