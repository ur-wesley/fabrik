import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { Events } from '@wailsio/runtime';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { TeamSquadActivity } from '../../lib/api/team-api';
import { api } from '../../lib/api';
import { resetEnvRuntimeForTest } from '../environments/env-test-support';
import { resetRemotePermissionsForTest } from '../environments/use-remote-permissions';
import { CANVAS_EVENT_DELEGATE_UPDATED, CANVAS_EVENT_QUEUE_UPDATED } from '../../types/canvas';
import { useGraphEvents } from './use-graph-events';

type Handler = (payload: { readonly data?: unknown }) => void;

const handlers = new Map<string, Handler>();
let onSpy: { mockRestore(): void } | undefined;
let listSpy: ReturnType<typeof spyOn<typeof api, 'listSquadActivity'>> | undefined;
let dispose: (() => void) | undefined;
let host: HTMLDivElement | null = null;

const activityRow: TeamSquadActivity = {
  id: 'act-1',
  squad_id: 'csq-1',
  issue_id: '',
  repo_path: '/repo',
  run_id: 'run-1',
  verdict: 'action',
  reason: 'tests pass',
  from_member_id: 'builder',
  to_member_id: 'tester',
  round: 1,
  created_at: '2026-12-14T10:00:00Z',
};

function job(): CanvasQueueJob {
  return {
    id: 'j-1',
    board_id: 'b-1',
    repo_path: '/repo',
    thought_id: '',
    issue_id: '',
    title: 'Job',
    kind: 'build',
    lane: 'sequential',
    provider: 'opencode',
    model: 'mock',
    status: 'running',
    position: 0,
    log_text: '',
    diff_text: '',
    tokens_in: 0,
    tokens_out: 0,
    error_text: '',
    started_at: '',
    finished_at: '',
    created_at: '2026-12-14T10:00:00Z',
    updated_at: '2026-12-14T10:00:00Z',
    step_index: 0,
    wave: 0,
    squad_id: 'csq-1',
    run_id: 'run-1',
  } as unknown as CanvasQueueJob;
}

function mountEvents(squadRows: (readonly TeamSquadActivity[])[]): void {
  const base: Record<string, unknown> = {
    appState: {
      screen: 'graph',
      canvas: { branchId: '', thoughtId: null },
      newRootTrigger: 0,
    },
    consumeNewRoot: () => undefined,
    boardIdProp: () => undefined,
    repoPathProp: () => '/repo',
    initialNodeIdProp: () => null,
    activeBoard: () => 'b-1',
    boardId: () => 'b-1',
    setBoardId: () => undefined,
    setRepoPath: () => undefined,
    repoPath: () => '/repo',
    setSquadActivity: (rows: readonly TeamSquadActivity[]) => {
      squadRows.push(rows);
    },
    thoughts: () => [],
    visibleThoughts: () => [],
    sessions: () => [],
    queueJobs: () => [job()],
    setQueueJobs: () => undefined,
    setBoardDelegates: () => undefined,
    setTeamAgents: () => undefined,
    setTeamSquads: () => undefined,
    setLiveTokens: () => undefined,
    setLivePhases: () => undefined,
    prefs: () => ({}),
    setPrefs: () => undefined,
    rollupId: () => null,
    pan: () => ({ x: 0, y: 0 }),
    zoom: () => 1,
    nodeGeo: { getPos: () => undefined },
    fallbackPos: () => undefined,
    centerOnThought: () => undefined,
    fitToContent: () => undefined,
    placedSnapshot: () => [],
    selectedId: () => null,
    selectedIds: () => new Set<string>(),
    selectedEdgeId: () => null,
    connectMode: () => false,
    rootOpen: () => false,
    interactionMode: () => 'pan',
    resolveBoard: async () => undefined,
    loadBoard: async () => undefined,
    refreshBoard: async () => undefined,
    resetBoardTransientState: () => undefined,
    cancelBoardMachine: () => undefined,
    restoreTabsForBoard: () => undefined,
    selectMultiple: () => undefined,
    setSpacePanning: () => undefined,
    clearSelection: () => undefined,
    deleteEdgeUndo: () => undefined,
    deleteSelectedNodes: () => undefined,
    deleteThoughtUndo: () => undefined,
    openBoardChat: () => undefined,
    handleSelectBranch: () => undefined,
    createThoughtAt: async () => true,
    cleanupViewport: () => undefined,
    setActiveBranchId: () => undefined,
    setRollupTranscript: () => undefined,
    setActivePanelTab: () => undefined,
  };
  const opts = new Proxy(base, {
    get: (target, key: string) => (key in target ? target[key] : () => undefined),
  });
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(() => {
    useGraphEvents(opts as never);
    return <div />;
  }, host);
}

async function settle(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 30));
}

beforeEach(() => {
  resetRemotePermissionsForTest();
  handlers.clear();
  onSpy = spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
    handlers.set(name, cb as Handler);
    return () => undefined;
  });
  listSpy = spyOn(api, 'listSquadActivity').mockImplementation(() => okAsync([activityRow]));
});

afterEach(async () => {
  dispose?.();
  dispose = undefined;
  host?.remove();
  host = null;
  listSpy?.mockRestore();
  onSpy?.mockRestore();
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

describe('useGraphEvents squad activity refresh', () => {
  it('refreshes squad activity on queue and delegate updates for the active board', async () => {
    const squadRows: (readonly TeamSquadActivity[])[] = [];
    mountEvents(squadRows);

    handlers.get(CANVAS_EVENT_QUEUE_UPDATED)?.({
      data: { board_id: 'b-1', job_id: 'j-1', status: 'running' },
    });
    await settle();

    expect(listSpy?.mock.calls).toEqual([['csq-1', '/repo', '', 50]]);
    expect(squadRows).toEqual([[activityRow]]);

    handlers.get(CANVAS_EVENT_DELEGATE_UPDATED)?.({
      data: { board_id: 'b-1', task_id: 'd-1' },
    });
    await settle();

    expect(listSpy?.mock.calls).toHaveLength(2);
    expect(squadRows).toHaveLength(2);
  });

  it('ignores updates for another board', async () => {
    const squadRows: (readonly TeamSquadActivity[])[] = [];
    mountEvents(squadRows);

    handlers.get(CANVAS_EVENT_QUEUE_UPDATED)?.({
      data: { board_id: 'b-2', job_id: 'j-1', status: 'running' },
    });
    await settle();

    expect(listSpy?.mock.calls).toEqual([]);
    expect(squadRows).toEqual([]);
  });
});
