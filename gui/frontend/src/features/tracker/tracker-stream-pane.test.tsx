import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { AppProvider } from '../../context/app-context';
import type { JobDependencyState } from './tracker-model';
import { TrackerStreamPane, type TrackerStreamPaneProps } from './tracker-stream-pane';

let host: HTMLElement | undefined;
let dispose: (() => void) | undefined;

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = undefined;
  host = undefined;
});

function makeJob(overrides: Partial<CanvasQueueJob>): CanvasQueueJob {
  return {
    id: 'cq-1',
    board_id: 'cb-1',
    repo_path: '/repo',
    thought_id: null,
    issue_id: null,
    title: 'Test Job',
    kind: 'build',
    lane: 'sequential',
    provider: 'opencode',
    model: 'mock',
    status: 'failed',
    position: 0,
    log_text: '',
    diff_text: '',
    tokens_in: 0,
    tokens_out: 0,
    error_text: '',
    started_at: null,
    finished_at: null,
    created_at: '2026-11-24T10:00:00Z',
    updated_at: '2026-11-24T10:00:00Z',
    step_index: 0,
    wave: 0,
    ...overrides,
  };
}

function makeProps(
  selectedJob: CanvasQueueJob,
  overrides: Partial<TrackerStreamPaneProps> = {},
): TrackerStreamPaneProps {
  return {
    selectedJob,
    selectedDepState: null,
    allJobs: [selectedJob],
    showPreRunPreview: false,
    streamEvents: [],
    selectedTokens: 0,
    providerOptions: [],
    modelsForProvider: () => [],
    busy: false,
    onSelectJob: () => undefined,
    onOpenIssue: () => undefined,
    onOpenThought: () => undefined,
    onOpenGantt: () => undefined,
    onCancelJob: () => undefined,
    onCopyLogs: () => undefined,
    onRetryJob: () => undefined,
    onContinueAfterJob: () => undefined,
    onUpdateModel: async () => undefined,
    onUpdateOrchestration: async () => undefined,
    onRunQueue: () => undefined,
    ...overrides,
  };
}

function mount(props: TrackerStreamPaneProps): HTMLElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(
    () => (
      <AppProvider>
        <TrackerStreamPane {...props} />
      </AppProvider>
    ),
    host,
  );
  return host;
}

function buttonLabels(root: HTMLElement): string[] {
  return Array.from(root.querySelectorAll('button')).map((button) =>
    (button.textContent ?? '').trim(),
  );
}

describe('TrackerStreamPane failure banner', () => {
  test('failed job shows the full error text with danger styling and a Copy error action', () => {
    const job = makeJob({
      status: 'failed',
      error_text: 'build failed: exit 1\nstack trace line 2',
    });
    const root = mount(makeProps(job));

    expect(root.textContent).toContain('stack trace line 2');
    expect(root.querySelector('[class*="bg-danger-bg"]')).not.toBeNull();
    expect(root.querySelector('pre')?.textContent).toContain('stack trace line 2');
    expect(buttonLabels(root)).toContain('Copy error');
    expect(buttonLabels(root)).toContain('Retry step');
  });

  test('failed job without a recorded reason shows the explicit fallback', () => {
    const root = mount(makeProps(makeJob({ status: 'failed', error_text: '', log_text: '' })));

    expect(root.textContent).toContain('Job failed with no error details recorded.');
    expect(buttonLabels(root)).not.toContain('Copy error');
  });

  test('cancelled job with a reason uses warning styling and still lists the reason', () => {
    const root = mount(
      makeProps(
        makeJob({
          status: 'cancelled',
          error_text: '',
          log_text: 'cancelled: user stopped the run',
        }),
      ),
    );

    expect(root.textContent).toContain('user stopped the run');
    expect(root.querySelector('[class*="bg-warning-bg"]')).not.toBeNull();
    expect(root.querySelector('[class*="bg-danger-bg"]')).toBeNull();
    expect(buttonLabels(root)).toContain('Copy error');
  });

  test('failed job blocking downstream shows the count and Skip & continue', () => {
    const root = mount(
      makeProps(makeJob({ status: 'failed', error_text: 'compile failed' }), {
        allJobs: [
          makeJob({ id: 'cq-1', status: 'failed', error_text: 'compile failed' }),
          makeJob({ id: 'cq-2', status: 'failed', blocked_by_job_id: 'cq-1' }),
        ],
      }),
    );

    expect(root.textContent).toContain('compile failed');
    expect(root.textContent).toContain('Blocks 1 downstream step');
    expect(buttonLabels(root)).toContain('Skip & continue');
  });

  test('blocked failure offers View Blocker and Continue from here', () => {
    const job = makeJob({
      id: 'cq-blocked',
      status: 'failed',
      error_text: 'blocked: upstream failed',
      blocked_by_job_id: 'cq-up',
    });
    const blocker = makeJob({ id: 'cq-up', status: 'failed', error_text: 'upstream failed' });
    const deps: JobDependencyState = {
      blockers: [blocker],
      missingBlockerIds: [],
      waitingOn: [],
      blockedBy: blocker,
      isBlockedFailure: true,
    };
    const root = mount(
      makeProps(job, {
        selectedDepState: deps,
        allJobs: [job, blocker],
      }),
    );

    expect(root.textContent).toContain('blocked: upstream failed');
    expect(buttonLabels(root)).toContain('View Blocker');
    expect(buttonLabels(root)).toContain('Continue from here');
    expect(root.querySelector('[class*="bg-danger-bg"]')).not.toBeNull();
  });
});
