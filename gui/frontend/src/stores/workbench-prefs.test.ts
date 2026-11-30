import { describe, expect, test } from 'bun:test';
import {
  WORKBENCH_DEFAULT_WIDTH,
  WORKBENCH_MAX_WIDTH,
  WORKBENCH_MIN_WIDTH,
  clampWorkbenchWidth,
  getWorkbenchScreenPolicy,
  useWorkbenchStore,
} from './workbench-prefs';

describe('workbench-prefs store', () => {
  test('clamps sidebar width within bounds', () => {
    expect(clampWorkbenchWidth(100)).toBe(WORKBENCH_MIN_WIDTH);
    expect(clampWorkbenchWidth(480)).toBe(480);
    expect(clampWorkbenchWidth(2000)).toBe(WORKBENCH_MAX_WIDTH);
    expect(clampWorkbenchWidth(Number.NaN)).toBe(WORKBENCH_DEFAULT_WIDTH);
  });

  test('supports minimize, hideRail, openTab, toggleOpen, and liveJobContext', () => {
    const store = useWorkbenchStore();
    store.openTab('terminal');
    expect(store.prefs().open).toBe(true);
    expect(store.prefs().activeTab).toBe('terminal');

    store.minimize();
    expect(store.prefs().open).toBe(false);
    expect(store.prefs().railVisible).toBe(true);

    store.hideRail();
    expect(store.prefs().open).toBe(false);
    expect(store.prefs().railVisible).toBe(false);

    store.toggleOpen();
    expect(store.prefs().open).toBe(true);
    expect(store.prefs().railVisible).toBe(true);

    store.setWidthPx(520);
    expect(store.prefs().widthPx).toBe(520);
    store.resetWidth();
    expect(store.prefs().widthPx).toBe(WORKBENCH_DEFAULT_WIDTH);

    store.setLiveJobContext({
      repoPath: '/repo',
      jobId: 'cq-1',
      jobTitle: 'Build API',
      jobStatus: 'running',
      jobDiff: 'diff --git a/a.ts b/a.ts',
    });
    expect(store.liveJob().jobId).toBe('cq-1');
    store.setLiveJobContext(null);
    expect(store.liveJob().jobId).toBeNull();
  });

  test('enforces context-specific screen policy and isolates per-screen state', () => {
    expect(getWorkbenchScreenPolicy('tracker').enabled).toBe(true);
    expect(getWorkbenchScreenPolicy('improve').enabled).toBe(true);
    expect(getWorkbenchScreenPolicy('graph').enabled).toBe(false);
    expect(getWorkbenchScreenPolicy('chats').enabled).toBe(false);
    expect(getWorkbenchScreenPolicy('tasks').enabled).toBe(false);
    expect(getWorkbenchScreenPolicy('next').enabled).toBe(false);
    expect(getWorkbenchScreenPolicy('memory').enabled).toBe(false);
    expect(getWorkbenchScreenPolicy('lookup').enabled).toBe(false);
    expect(getWorkbenchScreenPolicy('settings').enabled).toBe(false);

    const store = useWorkbenchStore();
    expect(store.prefsForScreen('tracker').open).toBe(true);
    expect(store.prefsForScreen('tracker').activeTab).toBe('diff');
    expect(store.prefsForScreen('improve').open).toBe(false);
    expect(store.prefsForScreen('improve').railVisible).toBe(false);
    expect(store.prefsForScreen('improve').activeTab).toBe('files');

    store.openTabForScreen('improve', 'checks');
    expect(store.prefsForScreen('improve').open).toBe(true);
    expect(store.prefsForScreen('improve').activeTab).toBe('checks');
    expect(store.prefsForScreen('tracker').activeTab).toBe('diff');

    store.toggleForScreen('graph');
    expect(store.prefsForScreen('graph').open).toBe(false);
    expect(store.prefsForScreen('graph').railVisible).toBe(false);
  });
});
