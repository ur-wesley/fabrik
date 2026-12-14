import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasThought, DelegatedTask } from '../../types/canvas';
import { CanvasSwarmPanel, type CanvasSwarmPanelProps } from './canvas-swarm-panel';
import type { BoardSwarmOverview } from './graph-swarm-links';

function makeThought(id: string, title: string): CanvasThought {
  return {
    id,
    board_id: 'b-1',
    kind: 'task',
    title,
    body: '',
    file_refs_json: '[]',
    meta_json: '{}',
    issue_id: null,
    created_at: '',
    updated_at: '',
  };
}

function makeJob(overrides: Partial<CanvasQueueJob> & { readonly id: string }): CanvasQueueJob {
  return {
    board_id: 'b-1',
    repo_path: '/repo',
    thought_id: 'th-1',
    issue_id: '',
    title: 'Build job',
    kind: 'build',
    lane: 'sequential',
    provider: 'opencode',
    model: 'mock-default',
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
    updated_at: '2026-12-14T10:05:00Z',
    step_index: 0,
    wave: 0,
    agent: 'builder',
    session_id: 'cas-job',
    ...overrides,
  };
}

function makeDelegate(overrides: Partial<DelegatedTask> & { readonly id: string }): DelegatedTask {
  return {
    parent_session_id: 'cas-parent',
    parent_turn_id: '',
    child_session_id: 'cas-child',
    board_id: 'b-1',
    agent: 'tester',
    provider: 'opencode',
    model: 'mock-default',
    isolation: 'worktree',
    worktree_path: '/tmp/wt',
    worktree_branch: 'fabrik/child-branch',
    status: 'running',
    summary: 'Verify the increment',
    error_text: '',
    delivered_generation: 0,
    created_at: '2026-12-14T10:00:00Z',
    updated_at: '2026-12-14T10:06:00Z',
    ...overrides,
  };
}

function makeOverview(): BoardSwarmOverview {
  const job = makeJob({ id: 'j-1', title: 'Implement increment' });
  const delegate = makeDelegate({ id: 'd-1' });
  return {
    activeWorkersCount: 2,
    queuedCount: 1,
    failedCount: 0,
    activeSquadsCount: 1,
    runs: [
      {
        id: 'run:run-1',
        runId: 'run-1',
        squadId: 'csq-1',
        squadSlug: 'delivery',
        squadName: 'Delivery Squad',
        thoughtId: 'th-1',
        parentSessionId: 'cas-parent',
        jobs: [job],
        delegates: [delegate],
        activity: [
          {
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
            created_at: '2026-12-14T10:07:00Z',
          },
        ],
        members: [
          {
            id: 'j-1',
            slug: 'builder',
            name: 'Builder',
            role: 'teammate',
            status: 'running',
            source: 'job',
            jobId: 'j-1',
            sessionId: 'cas-job',
            summary: 'Implement increment',
          },
          {
            id: 'd-1',
            slug: 'tester',
            name: 'Tester',
            role: 'teammate',
            status: 'running',
            source: 'delegate',
            taskId: 'd-1',
            sessionId: 'cas-child',
            worktreeBranch: 'fabrik/child-branch',
            summary: 'Verify the increment',
          },
        ],
        activeCount: 2,
        queuedCount: 1,
        failedCount: 0,
        doneCount: 0,
        updatedAt: '2026-12-14T10:06:00Z',
      },
    ],
    delegates: [delegate],
  };
}

function clickButton(host: HTMLElement, label: string): void {
  const button = host.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`);
  if (button === null) {
    throw new Error(`Button not found: ${label}`);
  }
  button.dispatchEvent(new MouseEvent('click', { bubbles: true }));
}

async function flush(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 10));
}

function renderPanel(overrides: Partial<CanvasSwarmPanelProps> = {}): {
  readonly host: HTMLElement;
  readonly dispose: () => void;
} {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const thought = makeThought('th-1', 'Increment task');
  const dispose = render(
    () => (
      <CanvasSwarmPanel
        boardId="b-1"
        overview={makeOverview()}
        selectedThought={thought}
        thoughtsById={new Map([[thought.id, thought]])}
        focusThoughtId={null}
        onFocusThought={() => {}}
        onOpenThread={() => {}}
        {...overrides}
      />
    ),
    host,
  );
  return { host, dispose };
}

describe('CanvasSwarmPanel', () => {
  test('renders board summary, runs, delegated tasks, activity and worktree branch', () => {
    const { host, dispose } = renderPanel();
    try {
      expect(host.querySelector('[data-testid="canvas-swarm-panel"]')).not.toBeNull();
      const text = host.textContent ?? '';
      expect(text).toContain('Swarm board');
      expect(text).toContain('2 active');
      expect(text).toContain('1 queued');
      expect(text).toContain('1 squads');
      expect(text).toContain('Delivery Squad');
      expect(text).toContain('tests pass');
      expect(text).toContain('Builder');
      expect(text).toContain('Delegated tasks');
      expect(text).toContain('tester');
      expect(text).toContain('Verify the increment');
      expect(text).toContain('fabrik/child-branch');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('invokes Focus and Thread callbacks for runs, jobs and delegates', () => {
    const focused: string[] = [];
    const threads: Array<{ readonly sessionId: string; readonly thoughtId?: string }> = [];
    const { host, dispose } = renderPanel({
      onFocusThought: (thoughtId) => focused.push(thoughtId),
      onOpenThread: (sessionId, thoughtId) => threads.push({ sessionId, thoughtId }),
    });
    try {
      clickButton(host, 'Focus Delivery Squad');
      clickButton(host, 'Open thread for Delivery Squad');
      clickButton(host, 'Focus Builder');
      clickButton(host, 'Open thread for Builder');
      clickButton(host, 'Focus tester');
      clickButton(host, 'Open thread for tester');
      expect(focused).toEqual(['th-1', 'th-1', 'th-1']);
      expect(threads).toEqual([
        { sessionId: 'cas-parent', thoughtId: 'th-1' },
        { sessionId: 'cas-job', thoughtId: 'th-1' },
        { sessionId: 'cas-child', thoughtId: 'th-1' },
      ]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('cancel sends delegate and queue-job callbacks', async () => {
    const canceledDelegates: string[] = [];
    const canceledJobs: string[] = [];
    const { host, dispose } = renderPanel({
      onCancelDelegate: async (task) => {
        canceledDelegates.push(task.id);
      },
      onCancelJob: async (job) => {
        canceledJobs.push(job.id);
      },
    });
    try {
      clickButton(host, 'Cancel tester');
      clickButton(host, 'Cancel Builder');
      await flush();
      expect(canceledDelegates).toEqual(['d-1']);
      expect(canceledJobs).toEqual(['j-1']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('inline Steer input sends the message to the linked session', async () => {
    const steered: Array<{ readonly sessionId: string; readonly message: string }> = [];
    const { host, dispose } = renderPanel({
      onSteerSession: async (sessionId, message) => {
        steered.push({ sessionId, message });
      },
    });
    try {
      clickButton(host, 'Steer tester');
      await flush();
      const input = host.querySelector<HTMLInputElement>(
        'input[aria-label="Steer message for tester"]',
      );
      expect(input).not.toBeNull();
      if (input !== null) {
        input.value = 'focus on edge cases';
        input.dispatchEvent(new Event('input', { bubbles: true }));
      }
      const send = Array.from(host.querySelectorAll<HTMLButtonElement>('button')).find(
        (button) => (button.textContent ?? '').trim() === 'Send',
      );
      expect(send).not.toBeUndefined();
      send?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await flush();
      expect(steered).toEqual([{ sessionId: 'cas-child', message: 'focus on edge cases' }]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('uses the shared swarm status mapping for job and delegate rows', () => {
    const base = makeOverview();
    const run = base.runs[0];
    if (run === undefined) {
      throw new Error('missing overview run');
    }
    const job = makeJob({
      id: 'j-2',
      agent: '',
      title: 'In progress job',
      status: 'in_progress',
    });
    const task = makeDelegate({ id: 'd-2', agent: 'reviewer', status: 'interrupted' });
    const { host, dispose } = renderPanel({
      overview: {
        ...base,
        runs: [
          {
            ...run,
            jobs: [job],
            delegates: [task],
            members: [],
            activeCount: 0,
            failedCount: 0,
            doneCount: 0,
          },
        ],
        delegates: [task],
      },
    });
    try {
      expect(host.textContent).toContain('In progress jobrunning');
      expect(host.textContent).toContain('reviewerfailed');
      expect(host.textContent).not.toContain('interrupted');
      expect(host.querySelector('button[aria-label="Steer reviewer"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('steers only the child session and falls back to the parent only for viewing', () => {
    const steered: Array<{ readonly sessionId: string; readonly message: string }> = [];
    const threads: Array<{ readonly sessionId: string; readonly thoughtId?: string }> = [];
    const base = makeOverview();
    const run = base.runs[0];
    if (run === undefined) {
      throw new Error('missing overview run');
    }
    const task = makeDelegate({
      id: 'd-parent-only',
      agent: 'tester',
      child_session_id: '',
      parent_session_id: 'cas-parent',
      status: 'running',
    });
    const job = makeJob({
      id: 'j-parent-only',
      agent: '',
      title: 'Parent-only job',
      session_id: '',
      origin_session_id: 'cas-origin',
      status: 'running',
    });
    const { host, dispose } = renderPanel({
      overview: {
        ...base,
        runs: [
          {
            ...run,
            jobs: [job],
            delegates: [task],
            members: [],
            activeCount: 0,
            failedCount: 0,
          },
        ],
        delegates: [task],
      },
      onOpenThread: (sessionId, thoughtId) => threads.push({ sessionId, thoughtId }),
      onSteerSession: async (sessionId, message) => {
        steered.push({ sessionId, message });
      },
    });
    try {
      expect(host.querySelector('button[aria-label="Steer tester"]')).toBeNull();
      expect(host.querySelector('button[aria-label="Steer Parent-only job"]')).toBeNull();
      clickButton(host, 'Open thread for tester');
      clickButton(host, 'Open thread for Parent-only job');
      expect(threads).toEqual([
        { sessionId: 'cas-parent', thoughtId: 'th-1' },
        { sessionId: 'cas-origin', thoughtId: 'th-1' },
      ]);
      expect(steered).toEqual([]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('clears steer text when closing the steer input', async () => {
    const { host, dispose } = renderPanel();
    try {
      clickButton(host, 'Steer tester');
      await flush();
      const input = host.querySelector<HTMLInputElement>(
        'input[aria-label="Steer message for tester"]',
      );
      expect(input).not.toBeNull();
      if (input !== null) {
        input.value = 'half-written steer';
        input.dispatchEvent(new Event('input', { bubbles: true }));
      }
      clickButton(host, 'Close steer input');
      await flush();
      expect(host.querySelector('input[aria-label="Steer message for tester"]')).toBeNull();

      clickButton(host, 'Steer tester');
      await flush();
      const reopened = host.querySelector<HTMLInputElement>(
        'input[aria-label="Steer message for tester"]',
      );
      expect(reopened?.value ?? '').toBe('');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('resets the open steer input when the board changes', async () => {
    const [boardId, setBoardId] = createSignal('b-1');
    const host = document.createElement('div');
    document.body.appendChild(host);
    const thought = makeThought('th-1', 'Increment task');
    const dispose = render(
      () => (
        <CanvasSwarmPanel
          boardId={boardId()}
          overview={makeOverview()}
          selectedThought={thought}
          thoughtsById={new Map([[thought.id, thought]])}
          focusThoughtId={null}
          onFocusThought={() => {}}
          onOpenThread={() => {}}
        />
      ),
      host,
    );
    try {
      clickButton(host, 'Steer tester');
      await flush();
      const input = host.querySelector<HTMLInputElement>(
        'input[aria-label="Steer message for tester"]',
      );
      if (input !== null) {
        input.value = 'typed steer';
        input.dispatchEvent(new Event('input', { bubbles: true }));
      }

      setBoardId('b-2');
      await flush();

      expect(host.querySelector('input[aria-label="Steer message for tester"]')).toBeNull();
      clickButton(host, 'Steer tester');
      await flush();
      const reopened = host.querySelector<HTMLInputElement>(
        'input[aria-label="Steer message for tester"]',
      );
      expect(reopened?.value ?? '').toBe('');
    } finally {
      dispose();
      host.remove();
    }
  });
});
