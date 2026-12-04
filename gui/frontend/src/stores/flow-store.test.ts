import { okAsync } from '@ur-wesley/ts-prelude/result';
import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { api } from '../lib/api';
import { useChatActivityStore } from './chat-activity-store';
import {
  activeFlowCountForRepo,
  activeFlowsByRepo,
  cancelRun,
  resetActiveRunsForTest,
  startRun,
} from './flow-store';

describe('per-repo activity attribution for flows and chats', () => {
  const spies: { mockRestore: () => void }[] = [];

  afterEach(() => {
    for (const spy of spies.splice(0)) {
      spy.mockRestore();
    }
    resetActiveRunsForTest();
    useChatActivityStore().resetForTests();
  });

  test('attributes running flows strictly to the owning repo and clears on cancel', async () => {
    spies.push(
      spyOn(api, 'canvasStartWorkflowRun').mockImplementation((input) =>
        okAsync({
          run: {
            id: 'wr-alpha-1',
            workflow_id: 'wf-1',
            repo_path: input.repo_path,
            trigger_kind: 'manual',
            trigger_ref: '',
            status: 'running',
            current_node_id: 'n1',
            context_json: '{}',
            inputs_json: '{}',
            trigger_payload_json: '{}',
            tokens_in: 0,
            tokens_out: 0,
            created_at: '2026-12-01T12:00:00Z',
            updated_at: '2026-12-01T12:00:00Z',
          },
          workflow: {
            id: 'wf-1',
            slug: 'local-ci-gate',
            title: 'Local CI',
            description: '',
            scope: 'repo',
            enabled: false,
            yaml_path: '',
            created_at: '2026-12-01T12:00:00Z',
            updated_at: '2026-12-01T12:00:00Z',
            definition_json: JSON.stringify({
              id: 'wf-1',
              slug: 'local-ci-gate',
              title: 'Local CI',
              description: '',
              nodes: [],
              edges: [],
            }),
          },
        }),
      ),
      spyOn(api, 'canvasCancelWorkflowRun').mockImplementation(() => okAsync(undefined)),
    );

    const outcome = await startRun('local-ci-gate', 'C:\\Arbeit\\Alpha');
    expect(outcome.ok).toBe(true);
    expect(activeFlowCountForRepo('C:\\Arbeit\\Alpha')).toBe(1);
    expect(activeFlowCountForRepo('c:/arbeit/alpha/')).toBe(1);
    expect(activeFlowCountForRepo('C:\\Arbeit\\Beta')).toBe(0);
    expect(activeFlowsByRepo()).toEqual({ 'c:\\arbeit\\alpha': 1 });

    await cancelRun('wr-alpha-1');
    expect(activeFlowCountForRepo('C:\\Arbeit\\Alpha')).toBe(0);
    expect(activeFlowsByRepo()).toEqual({});
  });

  test('attributes working chats to owning repo only and excludes Home chats', () => {
    const store = useChatActivityStore();
    store.markWorking('sess-alpha', true, 'C:\\Arbeit\\Alpha');
    store.markWorking('sess-home', true, '');

    expect(store.activeChatsByRepo()).toEqual({ 'c:\\arbeit\\alpha': 1 });

    store.markWorking('sess-alpha', false);
    expect(store.activeChatsByRepo()).toEqual({});
  });
});
