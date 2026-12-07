import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { BuildRunCard } from './build-run-card';
import type { BuildRunJob } from './build-run-helpers';

function job(overrides: Partial<BuildRunJob> = {}): BuildRunJob {
  return {
    id: 'job-1',
    title: 'Build feature cards',
    kind: 'build',
    status: 'running',
    board_id: 'board-1',
    repo_path: '/repo',
    lane: 'sequential',
    provider: 'opencode',
    model: 'big',
    error_text: '',
    log_text: '',
    diff_text: '@@ -1 +1 @@',
    created_at: '2026-12-06T10:00:00Z',
    updated_at: '2026-12-06T10:01:00Z',
    started_at: '2026-12-06T10:00:10Z',
    finished_at: null,
    wave: 1,
    step_index: 0,
    tokens_in: 1200,
    tokens_out: 800,
    position: 0,
    ...overrides,
  };
}

afterEach(() => {
  document.body.innerHTML = '';
});

describe('BuildRunCard', () => {
  test('renders progress, job rows and the first error line', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const jobs = [
      job({ id: 'job-1', status: 'done', finished_at: '2026-12-06T10:02:10Z' }),
      job({
        id: 'job-2',
        title: 'Verify build',
        status: 'failed',
        error_text: 'tests failed\nmore lines',
      }),
    ];
    const dispose = render(
      () => <BuildRunCard boardId="board-1" sessionId="s-1" jobs={jobs} />,
      host,
    );
    try {
      expect(host.querySelector('[data-testid="build-run-card"]')).not.toBeNull();
      expect(host.textContent ?? '').toContain('1/2 done');
      expect(host.textContent ?? '').toContain('1 failed');
      expect(host.textContent ?? '').toContain('Build feature cards');
      expect(host.textContent ?? '').toContain('Verify build');
      expect(host.textContent ?? '').toContain('tests failed');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('invokes pause, cancel, retry, inspect and auto-continue callbacks', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const calls: string[] = [];
    const jobs = [
      job({ id: 'job-1', status: 'running', phase: 'build' }),
      job({ id: 'job-2', title: 'Verify build', status: 'failed', error_text: 'boom' }),
    ];
    const dispose = render(
      () => (
        <BuildRunCard
          boardId="board-1"
          sessionId="s-1"
          jobs={jobs}
          autoContinue
          autoContinueCount={2}
          onPause={() => {
            calls.push('pause');
          }}
          onResume={() => {
            calls.push('resume');
          }}
          onCancel={() => {
            calls.push('cancel');
          }}
          onRetryFailed={() => {
            calls.push('retry');
          }}
          onInspectDiff={(jobId) => {
            calls.push(`diff:${jobId}`);
          }}
          onAutoContinueChange={(next) => {
            calls.push(`auto:${next ? 'on' : 'off'}`);
          }}
        />
      ),
      host,
    );
    try {
      expect(host.textContent ?? '').toContain('build');
      expect(host.textContent ?? '').toContain('2/3');
      const buttons = [...host.querySelectorAll('button')];
      const byLabel = (label: string): HTMLButtonElement => {
        const found = buttons.find((button) => (button.textContent ?? '').includes(label));
        if (found === undefined) {
          throw new Error(`Missing button: ${label}`);
        }
        return found as HTMLButtonElement;
      };
      const clickAndSettle = async (label: string): Promise<void> => {
        byLabel(label).click();
        await new Promise((resolve) => setTimeout(resolve, 0));
        await new Promise((resolve) => setTimeout(resolve, 0));
      };
      await clickAndSettle('Pause');
      await clickAndSettle('Cancel');
      await clickAndSettle('Retry failed');
      await clickAndSettle('Auto-continue');
      const diffButtons = [...host.querySelectorAll('button')].filter(
        (button) => button.getAttribute('aria-label')?.startsWith('Inspect diff') === true,
      );
      expect(diffButtons.length).toBe(2);
      (diffButtons[0] as HTMLButtonElement).click();
      expect(calls).toEqual(['pause', 'cancel', 'retry', 'auto:off', 'diff:job-1']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders nothing when the thread has no runs', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <BuildRunCard boardId="board-1" sessionId="s-1" jobs={[]} />,
      host,
    );
    try {
      expect(host.querySelector('[data-testid="build-run-card"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
