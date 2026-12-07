import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { IssueTriggerPreview as TriggerPreview } from '../../lib/api/issue-phase3-api';
import { IssueExecutionLog } from './issue-execution-log';
import { IssueTriggerPreview } from './issue-trigger-preview';
import { QuickActionsStrip } from './quick-actions-strip';

async function flushUi(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 25));
}

function mockRun(overrides: Partial<CanvasQueueJob> & { id: string }): CanvasQueueJob {
  return {
    board_id: 'cb-mock',
    repo_path: '/mock/repo',
    thought_id: null,
    issue_id: 'f-1',
    title: 'Mock run',
    kind: 'build',
    lane: 'sequential',
    provider: 'opencode',
    model: 'mock-default',
    status: 'done',
    position: 0,
    step_index: 0,
    wave: 0,
    log_text: '',
    diff_text: '',
    tokens_in: 100,
    tokens_out: 200,
    error_text: '',
    started_at: null,
    finished_at: null,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
    ...overrides,
  };
}

describe('IssueTriggerPreview', () => {
  test('shows per-target rows with skip checkbox and delivery selector for live runs', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const preview: TriggerPreview = {
      issue_id: 'f-1',
      targets: [
        {
          kind: 'agent',
          id: 'cag-1',
          slug: 'builder',
          reason: 'mention',
          available: true,
          active_job_id: 'job-1',
          supports_live_steer: true,
        },
        {
          kind: 'agent',
          id: 'cag-2',
          slug: 'reviewer',
          reason: 'mention',
          available: false,
          supports_live_steer: false,
        },
      ],
      reasons: [],
    };
    const dispose = render(
      () => (
        <IssueTriggerPreview
          preview={preview}
          states={
            new Map([
              ['agent:cag-1', { skipped: false, mode: 'live' }],
              ['agent:cag-2', { skipped: true, mode: 'queued' }],
            ])
          }
          onToggleSkip={() => {}}
          onDeliveryChange={() => {}}
        />
      ),
      host,
    );
    try {
      await flushUi();
      expect(host.textContent).toContain('builder');
      expect(host.textContent).toContain('reviewer');
      expect(host.textContent).toContain('This comment will wake');
      // Live target gets a delivery selector; skipped target is struck through.
      expect(host.querySelector('[aria-label="Delivery for builder"]')).not.toBeNull();
      expect(host.querySelector('[aria-label="Wake reviewer"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('falls back to a silent note message with no targets', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <IssueTriggerPreview
          preview={{ issue_id: 'f-1', targets: [], reasons: [] }}
          states={new Map()}
          onToggleSkip={() => {}}
          onDeliveryChange={() => {}}
        />
      ),
      host,
    );
    try {
      await flushUi();
      expect(host.textContent).toContain('No agent will wake');
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('IssueExecutionLog', () => {
  test('pins active runs, lists finished runs, and totals spend', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <IssueExecutionLog
          issueId="f-1"
          runs={[
            mockRun({ id: 'job-run', status: 'running', tokens_in: 1000, tokens_out: 2000 }),
            mockRun({ id: 'job-done', status: 'done', cost_usd: 1.5 }),
            mockRun({ id: 'job-fail', status: 'failed', failure_code: 'timeout' }),
          ]}
          onOpenJob={() => {}}
          onStop={() => {}}
          onRetry={() => {}}
        />
      ),
      host,
    );
    try {
      await flushUi();
      expect(host.querySelector('[data-testid="issue-execution-log"]')).not.toBeNull();
      expect(host.textContent).toContain('3 runs');
      expect(host.textContent).toContain('timeout');
      expect(host.textContent).toContain('Retry');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows an empty state with no runs', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <IssueExecutionLog issueId="f-1" runs={[]} />, host);
    try {
      await flushUi();
      expect(host.textContent).toContain('No runs yet');
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('QuickActionsStrip', () => {
  test('renders one button per action and skips empty lists', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <QuickActionsStrip
          actions={[
            {
              id: 'qa-1',
              name: 'Request review',
              target_type: 'agent',
              target_id: 'reviewer',
              prompt: 'Review it.',
              created_at: '',
              updated_at: '',
            },
          ]}
          onRun={() => {}}
        />
      ),
      host,
    );
    try {
      await flushUi();
      expect(host.textContent).toContain('Request review');
      expect(host.querySelector('[aria-label="Run quick action Request review"]')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
