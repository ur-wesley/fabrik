import { beforeEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import {
  pushMockLogForTest,
  resetMockQuickReachDB,
  setMockRunningForTest,
} from '../../lib/api/mock/mock-quick-reach';
import { resetQuickReachStoreForTest, useQuickReachStore } from '../../stores/quick-reach-store';
import { WorkspaceLauncherActionsTab } from './workspace-launcher-actions-tab';
import { WorkspaceLauncherLogsTab } from './workspace-launcher-logs-tab';

async function flushMicrotasks(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 15));
}

async function waitUntil(cond: () => boolean, timeoutMs = 3000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  while (!cond()) {
    if (Date.now() > deadline) {
      throw new Error('waitUntil timed out');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

describe('WorkspaceLauncherActionsTab stack editor', () => {
  beforeEach(() => {
    localStorage.clear();
    resetMockQuickReachDB();
    resetQuickReachStoreForTest();
  });

  test('discovers inline CLI commands, preserves defaults, and saves CLI step cleanly', async () => {
    const store = useQuickReachStore();
    await store.actions.ensureLoaded();
    const firstStackId = store.state.stacks()[0]?.id ?? '';
    expect(firstStackId).not.toBe('');

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <WorkspaceLauncherActionsTab
          stacks={store.state.stacks()}
          selectedStackId={firstStackId}
          activeProjectKey="c:/arbeit/fabrik"
          activeProjectLabel="fabrik"
          repoPath="C:\\Arbeit\\fabrik"
          onSelectStack={() => {}}
        />
      ),
      host,
    );
    try {
      await flushMicrotasks();
      const targetInput = host.querySelector<HTMLInputElement>('input[aria-label="Action target"]');
      const nameInput = host.querySelector<HTMLInputElement>(
        'input[aria-label="Action step name"]',
      );
      expect(targetInput).not.toBeNull();
      expect(nameInput).not.toBeNull();

      if (nameInput !== null) {
        nameInput.value = 'logger';
        nameInput.dispatchEvent(new window.Event('input', { bubbles: true }));
      }
      if (targetInput !== null) {
        targetInput.value = 'bun run dev';
        targetInput.dispatchEvent(new window.Event('input', { bubbles: true }));
      }
      await flushMicrotasks();

      const testBtn = Array.from(host.querySelectorAll('button')).find(
        (b) => b.textContent?.trim() === 'Test',
      );
      expect(testBtn).toBeDefined();
      testBtn?.click();
      await flushMicrotasks();

      expect(host.textContent).toContain('Mock found: bun run dev');

      const addStepBtn = Array.from(host.querySelectorAll('button')).find(
        (b) => b.textContent?.trim() === 'Add Step',
      );
      expect(addStepBtn).toBeDefined();
      addStepBtn?.click();
      await flushMicrotasks();

      const savedAction = store.state.actions().find((a) => a.name === 'logger');
      expect(savedAction).toBeDefined();
      expect(savedAction?.detached).toBe(false);
      expect(savedAction?.track_process).toBe(true);
      expect(localStorage.length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('WorkspaceLauncherLogsTab filters captured logs per individual app', async () => {
    const store = useQuickReachStore();
    await store.actions.ensureLoaded();
    const stackId = store.state.stacks()[0]?.id ?? '';
    const act1 = await store.actions.upsertStackAction({
      stack_id: stackId,
      name: 'HEDAS-API.exe',
      action_type: 'binary',
      config_json: JSON.stringify({ target: 'C:\\Apps\\HEDAS-API.exe' }),
    });
    const act2 = await store.actions.upsertStackAction({
      stack_id: stackId,
      name: 'logger',
      action_type: 'cli',
      config_json: JSON.stringify({ target: 'bun run dev' }),
    });
    expect(act1).not.toBeNull();
    expect(act2).not.toBeNull();
    if (act1 !== null && act2 !== null) {
      await store.actions.launchStackAction(stackId, act1.id, 'C:\\Arbeit\\fabrik');
      await store.actions.launchStackAction(stackId, act2.id, 'C:\\Arbeit\\fabrik');
    }

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <WorkspaceLauncherLogsTab selectedStackId={stackId} repoPath="C:\\Arbeit\\fabrik" />,
      host,
    );
    try {
      await waitUntil(
        () =>
          (host.textContent ?? '').includes('Mock started HEDAS-API.exe') &&
          (host.textContent ?? '').includes('Mock started logger'),
      );
      expect(host.textContent).toContain('Mock started HEDAS-API.exe');
      expect(host.textContent).toContain('Mock started logger');

      const loggerPill = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('logger'),
      );
      expect(loggerPill).toBeDefined();
      loggerPill?.click();
      await waitUntil(() => !(host.textContent ?? '').includes('Mock started HEDAS-API.exe'));

      expect(host.textContent).toContain('Mock started logger');
      expect(host.textContent).not.toContain('Mock started HEDAS-API.exe');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders ANSI logs without escape boxes and surfaces exposed listening ports', async () => {
    const store = useQuickReachStore();
    await store.actions.ensureLoaded();
    const stackId = store.state.stacks()[0]?.id ?? '';
    const act = await store.actions.upsertStackAction({
      stack_id: stackId,
      name: 'logger',
      action_type: 'cli',
      config_json: JSON.stringify({ target: 'bun run dev' }),
    });
    expect(act).not.toBeNull();
    if (act === null) {
      return;
    }

    pushMockLogForTest({
      run_id: `run-${stackId}`,
      stack_id: stackId,
      action_id: act.id,
      level: 'info',
      message:
        '\u001b[32m\u001b[1mVITE\u001b[22m v8.2.1\u001b[39m  \u001b[36mhttp://localhost:\u001b[1m8888\u001b[22m/\u001b[39m',
      timestamp: '2026-11-26T17:08:58Z',
    });
    pushMockLogForTest({
      run_id: `run-${stackId}`,
      stack_id: stackId,
      action_id: act.id,
      level: 'info',
      message: '\u001b[2K\u001b[1G',
      timestamp: '2026-11-26T17:08:58Z',
    });
    setMockRunningForTest([
      {
        id: '111328-1',
        stack_id: stackId,
        action_id: act.id,
        action_name: 'logger',
        pid: 111328,
        run_id: `run-${stackId}`,
        command: 'bun.exe',
        working_dir: 'C:\\Arbeit\\LogReceiver\\LogCollector',
        started_at: '2026-11-26T17:08:30Z',
        status: 'running',
        ports: [
          {
            port: 8888,
            protocol: 'tcp',
            address: '0.0.0.0',
            pid: 111328,
            url: 'http://localhost:8888',
          },
        ],
      },
    ]);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <WorkspaceLauncherLogsTab
          selectedStackId={stackId}
          initialActionId={act.id}
          repoPath="C:\\Arbeit\\fabrik"
        />
      ),
      host,
    );
    try {
      await waitUntil(
        () =>
          (host.textContent ?? '').includes('VITE v8.2.1') &&
          (host.textContent ?? '').includes('PID 111328'),
      );
      expect(host.textContent).toContain('VITE v8.2.1');
      expect(host.textContent).toContain('http://localhost:8888/');
      expect(host.textContent).not.toContain('\u001b');
      expect(host.textContent).not.toContain('[32m');
      expect(host.textContent).toContain(':8888');
      expect(host.textContent).toContain('PID 111328');
    } finally {
      dispose();
      host.remove();
    }
  });
});
