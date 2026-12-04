import { describe, expect, test } from 'bun:test';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  computeQueueProgress,
  formatElapsedFromStart,
  formatTokenCount,
  logToStreamEvents,
  resolveJobFailureReason,
  resolveQueueJobTitle,
  shortModelLabel,
} from './queue-progress';

function makeJob(overrides: Partial<CanvasQueueJob>): CanvasQueueJob {
  return {
    id: 'cq-1',
    board_id: 'cb-1',
    repo_path: '/repo',
    thought_id: null,
    issue_id: null,
    title: '',
    kind: 'build',
    lane: 'sequential',
    provider: 'opencode',
    model: 'anthropic/claude-sonnet-4',
    status: 'queued',
    position: 0,
    log_text: '',
    diff_text: '',
    tokens_in: 0,
    tokens_out: 0,
    error_text: '',
    started_at: null,
    finished_at: null,
    created_at: '2026-11-22T20:00:00Z',
    updated_at: '2026-11-22T20:00:00Z',
    step_index: 0,
    wave: 0,
    ...overrides,
  };
}

describe('queue-progress helpers', () => {
  test('shortModelLabel strips vendor prefix and handles empty', () => {
    expect(shortModelLabel('anthropic/claude-sonnet-4')).toBe('claude-sonnet-4');
    expect(shortModelLabel('gpt-5-mini')).toBe('gpt-5-mini');
    expect(shortModelLabel('')).toBe('default');
  });

  test('computeQueueProgress tracks terminal, running, queued, and pct', () => {
    const summary = computeQueueProgress([
      makeJob({ id: 'j1', status: 'done', position: 0 }),
      makeJob({ id: 'j2', status: 'running', position: 1 }),
      makeJob({ id: 'j3', status: 'queued', position: 2 }),
      makeJob({ id: 'j4', status: 'failed', position: 3 }),
    ]);
    expect(summary.total).toBe(4);
    expect(summary.done).toBe(1);
    expect(summary.failed).toBe(1);
    expect(summary.running).toBe(1);
    expect(summary.queued).toBe(1);
    expect(summary.completed).toBe(2);
    expect(summary.activeIndex).toBe(2);
    expect(summary.pct).toBe(50);
  });

  test('formatElapsedFromStart formats seconds and minutes', () => {
    const start = '2026-11-22T20:00:00.000Z';
    expect(formatElapsedFromStart(start, Date.parse('2026-11-22T20:00:14.000Z'))).toBe('14s');
    expect(formatElapsedFromStart(start, Date.parse('2026-11-22T20:02:05.000Z'))).toBe('2m 05s');
    expect(formatElapsedFromStart(null, 1000)).toBe('');
  });

  test('logToStreamEvents parses structured log markers and error text', () => {
    const events = logToStreamEvents(
      makeJob({
        log_text: [
          'thinking: inspecting queue',
          '[tool_start] read_file: queue.go',
          '[tool_end] read_file: 120 lines',
          'Applied change cleanly.',
        ].join('\n'),
        error_text: 'lint failed',
      }),
    );
    expect(events.map((e) => e.kind)).toEqual([
      'thinking',
      'tool_start',
      'tool_end',
      'text',
      'error',
    ]);
    expect(events[1]?.label).toBe('read_file');
    expect(events[1]?.body).toBe('queue.go');
    expect(events[4]?.body).toBe('lint failed');
  });

  test('resolveJobFailureReason prefers error_text, then scans log lines bottom-up', () => {
    expect(
      resolveJobFailureReason(
        makeJob({ status: 'failed', error_text: '  build failed: exit 1  ', log_text: '' }),
      ),
    ).toBe('build failed: exit 1');

    expect(
      resolveJobFailureReason(
        makeJob({
          status: 'failed',
          error_text: '',
          log_text: [
            'starting build',
            'error: first failure',
            'still working',
            'Cancelled: user stopped the run',
          ].join('\n'),
        }),
      ),
    ).toBe('user stopped the run');

    expect(
      resolveJobFailureReason(
        makeJob({
          status: 'failed',
          error_text: '   ',
          log_text: ['starting build', 'Error: compile exploded'].join('\n'),
        }),
      ),
    ).toBe('compile exploded');

    expect(
      resolveJobFailureReason(
        makeJob({ status: 'failed', error_text: '', log_text: 'all good, no markers' }),
      ),
    ).toBe('');
  });

  test('logToStreamEvents does not duplicate error_text when the last error line matches', () => {
    const matching = logToStreamEvents(
      makeJob({
        log_text: ['thinking: inspect', 'error: lint failed'].join('\n'),
        error_text: 'lint failed',
      }),
    );
    expect(matching.filter((event) => event.kind === 'error').length).toBe(1);

    const distinct = logToStreamEvents(
      makeJob({
        log_text: ['error: first failure', 'error: second failure'].join('\n'),
        error_text: 'final failure',
      }),
    );
    expect(distinct.filter((event) => event.kind === 'error').map((event) => event.body)).toEqual([
      'first failure',
      'second failure',
      'final failure',
    ]);
  });

  test('formatTokenCount and resolveQueueJobTitle format compact tokens and readable titles', () => {
    expect(formatTokenCount(0)).toBe('0');
    expect(formatTokenCount(420)).toBe('420');
    expect(formatTokenCount(1460)).toBe('1.5k');
    expect(formatTokenCount(12000)).toBe('12k');
    expect(resolveQueueJobTitle(makeJob({ title: 'Fix stream scroll' }))).toBe('Fix stream scroll');
    expect(
      resolveQueueJobTitle(makeJob({ issue_id: 'f-1' }), { issueTitle: 'Implement auth' }),
    ).toBe('Implement auth');
    expect(resolveQueueJobTitle(makeJob({ repo_path: '/work/fabrik', kind: 'verify' }))).toBe(
      'Verify gates · fabrik',
    );
  });
});
